# ARCHITECTURE.md — APVS

> **Статус:** Все компоненты готовы и проверены вместе: Go API (все три HTTP-эндпоинта, SQLite, storage, RabbitMQ publisher/consumer), C++ worker (участник 2) и frontend (участник 3). Compose поднимает пять сервисов, `docker compose up --build --scale worker=3` проходит, пачка из 100 файлов обрабатывается без потерь. Все замечания ревью Critical/Major исправлены (см. `REVIEW.md` §5).
>
> **Последнее обновление:** 2026-12-12.

## 1. Назначение

Сервис пакетной обработки изображений. Пользователь загружает пачку файлов, выбирает фильтр (`grayscale`, `blur`, `invert`) и получает обработанные картинки и время работы.

Параллелизм двухуровневый:

- между сервисами — RabbitMQ распределяет задачи между копиями C++ worker;
- внутри worker — строки изображения обрабатываются через OpenMP.

Go-часть отвечает за приём файлов, хранение задач, постановку в очередь и сбор результатов.

## 2. Компоненты

```mermaid
flowchart LR
    FE["Frontend<br/>:3000"]
    API["Go API<br/>:8080"]
    MQ[("RabbitMQ<br/>:5672 / :15672")]
    W["C++ workers<br/>1..N"]
    DATA[("/data")]
    DB[("SQLite<br/>/data/db.sqlite")]

    FE -->|"HTTP REST"| API
    API -->|"image_tasks"| MQ
    MQ -->|"image_tasks"| W
    W -->|"image_results"| MQ
    MQ -->|"image_results"| API
    API --- DB
    API --- DATA
    W --- DATA
```

- **Frontend** — форма загрузки, таблица задач, просмотр картинок.
- **Go API** — HTTP, валидация, SQLite, публикация задач, консьюмер результатов.
- **RabbitMQ** — две durable-очереди: `image_tasks`, `image_results`.
- **C++ worker** — забирает задачи, применяет фильтр, пишет результат.
- **`/data`** — общий том: `input/`, `output/`, `db.sqlite`.

## 3. Потоки данных

> Go-часть реализована целиком: загрузка и публикация задач, чтение задач и картинок, сбор результатов. Потоки обработки у C++ worker описаны как контракт, но выполняются в чужом сервисе.

### 3.0 Health-check (реализовано)

1. Любой клиент вызывает `GET /healthz`.
2. Middleware генерирует `X-Request-ID`, пишет структурированный лог запроса и ловит паники.
3. Handler проверяет БД через `PingContext` с таймаутом 2 с.
4. Если БД доступна — `200 {"status":"ok"}`; если нет — `503 {"status":"unavailable"}`. Детали ошибки клиенту не отдаются, только логируются.

### 3.1 Загрузка пачки (реализовано)

1. Frontend отправляет `POST /api/upload` с полем `filter` **до** повторяющегося поля `files`.
2. Handler проверяет семафор `MAX_CONCURRENT_UPLOADS` (по умолчанию 2; лишние запросы получают `503`), сбрасывает дедлайны чтения/записи через `http.ResponseController`, ограничивает тело запроса через `http.MaxBytesReader` (`MAX_BATCH_BYTES`), открывает `MultipartReader` и передаёт его в `service.BatchService`; файлы не буферизуются целиком в памяти.
3. `filter` валидируется сразу при чтении части. Файл, пришедший раньше фильтра, отклоняется `400`, поэтому невалидная пачка не пишется на диск.
4. Для каждой части `files` генерируется `task_id`, содержимое проверяется по заголовку (`image.DecodeConfig`), лимиту пикселей и размеру, затем пишется в temp-файл, полностью декодируется для проверки целостности и атомарно переименовывается в `/data/input/{task_id}.{jpg|png}` с правами `0644`. `.jpeg` нормализуется в `.jpg`.
5. При любой ошибке (формат, размер файла или пачки, число файлов, фильтр, порядок полей, битый multipart) уже сохранённые файлы удаляются.
6. Все задачи пачки вставляются в SQLite одной транзакцией со статусом `pending` и общим `batch_id`. Время `created_at` увеличивается на наносекунду на задачу, чтобы порядок в пачке был стабильным.
7. Задачи последовательно публикуются в `image_tasks` с publisher confirm. Мьютекс удерживается только на время записи в канал, ожидание `Ack` идёт вне его. Если публикация не удалась, текущая и все оставшиеся задачи помечаются `failed` без повторных попыток подключения к брокеру; статус пишется в контексте, отвязанном от запроса, чтобы обрыв клиента не оставил задачи в `pending`.
8. При успехе API отвечает `200 {"batch_id":"...","count":N}`. Если хотя бы одна задача не опубликована — `503` с `batch_id` уже созданной пачки, чтобы клиент мог опросить задачи, попавшие в очередь.

### 3.2 Обработка

1. C++ worker получает сообщение из `image_tasks` (prefetch = 1, manual ack).
2. Читает `input_path`, применяет фильтр, пишет JPEG в `output_path` (`/data/output/{task_id}.jpg`).
3. Замеряет только обработку через `std::chrono`.
4. Публикует результат в `image_results` и ждёт подтверждения брокера.
5. Только после этого делает `ack` исходной задачи. При ошибке публикует `status: "failed"` и всё равно делает `ack`.

### 3.3 Сбор результата (реализовано)

1. Go-консьюмер читает `image_results` (prefetch из `RABBITMQ_RESULT_PREFETCH`, по умолчанию 10; manual ack).
2. `service.ResultApplier` обновляет задачу в SQLite: `status`, `worker_id`, `duration_ms`, `error`, `updated_at`.
3. Обновление идемпотентно: только `pending → done|failed`; если строка не изменилась, задача перечитывается, чтобы отличить дубликат от неизвестного `task_id`.
4. После успешной записи — `ack`. При временной ошибке БД — `nack(requeue=true)` и выход из цикла подписки: `Run` применяет exponential backoff и переподписывается, а закрытие канала возвращает остальные доставки в очередь. Блокирующего `time.Sleep` в цикле доставок нет. Битый JSON или невалидный статус — `nack(requeue=false)`. При shutdown сообщение не подтверждается и возвращается в очередь.

### 3.4 Задачи и картинки (реализовано)

1. Frontend раз в секунду вызывает `GET /api/tasks?batch_id=...`.
2. `service.TaskService` читает задачи из SQLite: все или только выбранной пачки, в порядке `created_at ASC, task_id ASC`.
3. Пока есть `pending`, polling продолжается. `worker_id`, `duration_ms`, `error` отдаются как `null`, пока задача не завершена.
4. По клику открываются `GET /api/images/input/{task_id}` и `GET /api/images/output/{task_id}`.
5. Handler сначала проверяет, что `task_id` есть в БД, затем просит `storage` найти файл: вход — `.jpg` или `.png`, выход — только `.jpg`. Отдача идёт через `http.ServeFile`, поэтому работают `Content-Type`, `Range` и кэш-заголовки.
6. Неизвестный `task_id`, неизвестный `type` или отсутствующий файл дают `404`; внутренняя ошибка диска — `500` без деталей.

### 3.5 CORS

`corsMiddleware` добавляет `Access-Control-Allow-Origin` только для origin из `CORS_ALLOWED_ORIGINS` (по умолчанию `http://localhost:3000`) и отвечает `204` на preflight `OPTIONS` до роутера. Wildcard `*` запрещён валидацией конфига, поэтому `Vary: Origin` выставляется всегда. В compose фронтенд ходит в API через свой nginx (`/api/` → `api:8080`), то есть same-origin, и CORS в этом сценарии не участвует.

## 4. Карта пакетов

| Путь | Ответственность | Зависимости | Статус |
| --- | --- | --- | --- |
| `cmd/api` | composition root, DI, запуск HTTP, открытие БД, миграции, storage, RabbitMQ, graceful shutdown | `config`, `httpapi`, `repository/sqlite`, `storage`, `service`, `broker/rabbitmq` | реализовано |
| `internal/config` | чтение и валидация env: HTTP, логи, shutdown, `DATA_DIR`, `DB_PATH`, лимиты | stdlib | реализовано |
| `internal/domain` | `Task`, `Result`, `Filter`, `Status`, sentinel-ошибки, валидация | stdlib | реализовано |
| `internal/httpapi` | router, handlers health/upload/tasks/images, CORS, middleware, JSON-ответы | `domain`, `service` | реализовано |
| `internal/service` | сценарии upload/list/get image/apply result | `domain`, интерфейсы repository/broker/storage | реализовано |
| `internal/repository/sqlite` | `database/sql`, миграции, `TaskRepository` | `domain`, `migrations` | реализовано |
| `internal/broker/rabbitmq` | connector/reconnect, topology, publisher confirms, consumer с manual Ack | `domain`, `amqp091-go` | реализовано |
| `internal/storage` | проверка JPEG/PNG, безопасные пути, атомарная запись в `/data` | stdlib | реализовано |
| `migrations` | SQL-схема, embed | — | реализовано |
| `Dockerfile` | multi-stage сборка статического бинарника, alpine-runtime, uid 10001, healthcheck | `go.mod` | реализовано |
| `docker-compose.yml` | `rabbitmq` + `api` + `worker` + `frontend`, healthcheck, общий том `data`, RabbitMQ config | `Dockerfile`, `frontend/Dockerfile`, `worker/Dockerfile` | реализовано |
| `frontend/Dockerfile` | multi-stage: Node собирает Vite-бандл, nginx отдаёт статику | `frontend/package-lock.json` | реализовано |
| `frontend/nginx.conf` | SPA-fallback, порт 80, прокси `/api/` и `/healthz` на `api:8080` | — | реализовано |
| `worker/` | C++17 + OpenMP консьюмер `image_tasks`, фильтры, JPEG, publish результатов | `worker/third_party`, `librabbitmq` | реализовано |
| `deploy/rabbitmq/rabbitmq.conf` | разрешает `guest/guest` с compose-сети (курсовой сценарий) | — | реализовано |
| `.env.example` | документированные переменные API для compose и локального запуска | — | реализовано |

Правило: `httpapi` не ходит в БД и RabbitMQ напрямую; всё через `service`. `domain` не импортирует внутренние пакеты.

### Что уже работает

- `go run ./cmd/api` поднимает HTTP-сервер на `:8080` (или `HTTP_ADDR`).
- `GET /healthz` → `200 {"status":"ok"}`; если БД недоступна — `503 {"status":"unavailable"}`.
- JSON-логи с UTC-временем, `request_id`, методом, путём, статусом и длительностью.
- Panic в handler'е не роняет процесс: логируется стек, клиент получает `500`.
- `SIGINT`/`SIGTERM` → `http.Server.Shutdown` с таймаутом `SHUTDOWN_TIMEOUT`, затем остановка консьюмера с отдельным бюджетом и явное закрытие SQLite → publisher → connector. Консьюмер дожидается на всех путях выхода, включая падение `ListenAndServe`.
- SQLite открывается при старте, миграции применяются через таблицу `schema_migrations` и записываются в одной транзакции с изменениями; WAL + `busy_timeout=5000`, одно соединение (`SetMaxOpenConns(1)`) для курсового объёма записи.
- `storage` создаёт `input/` и `output/`, проверяет JPEG/PNG по заголовку и полным декодированием, ограничивает изображение 50 млн пикселей, нормализует `.jpeg → .jpg`, атомарно пишет входной файл с правами `0644` и отвергает небезопасные `task_id`.
- `POST /api/upload` принимает JPEG/PNG при `filter` перед `files`, ограничивает число файлов, размер файла и суммарный размер пачки, сохраняет входные файлы, создаёт пачку в SQLite и публикует задачи; при ошибке откатывает файлы, при недоступном брокере отвечает `503` с `batch_id`, помечает задачи `failed` и удаляет их входные файлы.
- `GET /api/tasks` отдаёт задачи с фильтром по `batch_id`, пагинацией `limit`/`offset` (1000 по умолчанию, 5000 максимум), `null` для незавершённых полей, `created_at`/`updated_at` в RFC3339 и пустой массив `[]` вместо `null`.
- `GET /api/images/{type}/{task_id}` отдаёт входную или выходную картинку только для известного `task_id`, поддерживает `Range`; для `pending`/`failed` без файла — `404`.
- CORS настраивается через `CORS_ALLOWED_ORIGINS`; preflight обрабатывается до роутера.
- RabbitMQ: `Connector` держит одно соединение и пересоединяется по требованию; dial выполняется без мьютекса, publisher и consumer работают на отдельных каналах.
- Publisher публикует задачи в `image_tasks` как persistent JSON с `MessageId = task_id` и ждёт `Ack` брокера (publisher confirm); вызывается из upload. Мьютекс удерживается только на время записи в канал, ожидание подтверждения идёт вне его, поэтому медленный брокер не сериализует загрузки. При первой ошибке публикации оставшиеся задачи пачки не пытаются подключиться к брокеру повторно.
- Consumer читает `image_results` с prefetch, применяет результат к SQLite и только потом делает `Ack`; битый JSON/статус публикуется в `image_results.dlq` и уходит в `Nack(requeue=false)`; временная ошибка БД — в `Nack(requeue=true)` с последующей переподпиской и backoff. Повторные временные сбои одной задачи ограничены счётчиком (5 по умолчанию), после порога результат уходит в DLQ.
- Reconnect backoff (`1s…30s` с jitter) сбрасывается только после 10 успешных `Ack`, а не после одной доставки.
- Consumer переживает недоступность брокера: пересоздаёт соединение/канал, заново объявляет очереди и делает backoff с jitter.
- API стартует даже без RabbitMQ: ошибка начального подключения логируется, консьюмер продолжает ретраить.
- Конфиг валидируется при старте: неизвестный `LOG_LEVEL`, некорректный `SHUTDOWN_TIMEOUT`, неположительные лимиты, `MAX_BATCH_BYTES < MAX_UPLOAD_BYTES`, превышение потолков `MAX_UPLOAD_BYTES` (1 ГиБ), `MAX_FILES_PER_BATCH` (10000), `MAX_BATCH_BYTES` (8 ГиБ), `MAX_CONCURRENT_UPLOADS` (16), `RABBITMQ_RESULT_PREFETCH` (100), `CORS_ALLOWED_ORIGINS=*` или AMQP URL с чужим scheme не дают серверу запуститься. Ошибка разбора `RABBITMQ_URL` не печатает исходный URL с паролем. Относительные `DATA_DIR`/`DB_PATH` дают предупреждение в лог.
- `docker compose up --build` поднимает RabbitMQ, API, worker и frontend: RabbitMQ ждёт healthcheck, API — healthy-брокера и одноразовый `data-init`, который выставляет владельца тома `data`, только если он ещё не `10001`; worker ждёт брокера и `data-init`, frontend — healthy API. Порты RabbitMQ и API опубликованы только на `127.0.0.1`, у API `stop_grace_period: 20s`.
- `worker/` — C++17 + OpenMP: читает `image_tasks` с `prefetch=1`, применяет фильтр по строкам, пишет `/data/output/{task_id}.jpg` атомарно, публикует результат с confirm и только потом делает `ack`; при ошибке публикует `failed` и всё равно подтверждает задачу. Работает под uid 10001 и с read-only rootfs, поэтому может писать в общий том.
- Worker масштабируется репликами без правок compose: `docker compose up --build --scale worker=3`. `worker_id` = hostname контейнера, поэтому в таблице видно, кто обработал задачу.
- `frontend/` собирается отдельным образом: Node собирает Vite-бандл, nginx отдаёт SPA на 80 (наружу `127.0.0.1:3000`) с fallback на `index.html` и проксирует `/api/` и `/healthz` на `api:8080`. В прод-сборке `VITE_API_URL=/api`, поэтому браузер работает с одним origin, а MSW в бандл не попадает.
- API-контейнер работает non-root (uid 10001), с read-only root filesystem, `tmpfs` для `/tmp`, без Linux capabilities и с `no-new-privileges`.
- Healthcheck API задан только в compose (не в образе), чтобы не держать два расходящихся интервала. Образы закреплены по минорной версии, digest-пиннинг не используется.
- Неизвестный путь и неверный метод отвечают `404`/`405` в JSON (`{"error": "..."}`), как и остальные ошибки.

## 5. Контракты (кратко)

Полные контракты — в `AGENTS.md`, раздел 6. Здесь только карта.

| Контракт | Ключевое |
| --- | --- |
| `POST /api/upload` | multipart: `filter` до `files`; лимиты на файл, пачку и параллелизм; ответ `{batch_id, count}`, `503` может содержать `batch_id` |
| `GET /api/tasks?batch_id=&limit=&offset=` | массив задач; `pending`/`done`/`failed`; `created_at`/`updated_at`; пагинация |
| `GET /api/images/{type}/{task_id}` | `input`/`output`, правильный `Content-Type`, `404` если нет |
| `image_tasks` | `task_id`, `filter`, `input_path`, `output_path` |
| `image_results` | `task_id`, `status`, `worker_id`, `duration_ms`, `error` |
| SQLite `tasks` | `task_id` PK, `batch_id`, `filename`, `filter`, `status`, worker/время/ошибка, timestamps |
| `/data` | `input/{task_id}.{jpg|png}`, `output/{task_id}.jpg`, `db.sqlite` |

## 6. Надёжность и отказы

Реализованы graceful shutdown HTTP, защита от паники, откат частично сохранённой пачки, SQLite с WAL и идемпотентными миграциями, Go-сторона RabbitMQ (publisher confirms, ручной Ack консьюмера, реконнект) и compose для API с RabbitMQ. Остаются цепочки, зависящие от C++ worker и frontend.

- **Частичная пачка (реализовано).** Если сохранение, вставка или валидация пачки падает, уже записанные входные файлы удаляются; клиент получает `400`/`413`/`500` без внутренних деталей.
- **Переполнение диска (реализовано).** Суммарный размер пачки ограничен `MAX_BATCH_BYTES` (по умолчанию 2 ГиБ), одновременно принимается не больше `MAX_CONCURRENT_UPLOADS` загрузок (по умолчанию 2). Это ограничивает объём, который может занять пачка до отката.
- **Брокер недоступен при upload (реализовано).** Первая же ошибка публикации помечает текущую и оставшиеся задачи `failed`, клиент получает `503` с `batch_id` уже созданной пачки; это не даёт пачке из 200 файлов превратиться в 200 таймаутов dial и позволяет опросить частично выполненные задачи.
- **RabbitMQ at-least-once (реализовано на стороне Go).** Результаты могут прийти повторно; обновление идёт только из `pending`, дубликаты логируются и подтверждаются.
- **Ack после side effect (Go — реализовано, C++ — план).** Go подтверждает результат только после записи в SQLite. C++ worker подтверждает задачу только после подтверждения публикации результата.
- **Poison messages (реализовано).** Битый JSON и неизвестный/нетерминальный статус не возвращаются в очередь: `Nack(false, false)`.
- **Reconnect (реализовано).** `Connector` пересоздаёт соединение, publisher — канал с topology при ошибке публикации, consumer — канал и подписку в цикле с exponential backoff и jitter (1–30 с).
- **Graceful shutdown (реализовано).** `signal.NotifyContext` → остановка HTTP (`srv.Shutdown`) → остановка консьюмера и ожидание in-flight → закрытие RabbitMQ → закрытие SQLite. При отмене консьюмера неподтверждённые сообщения возвращаются брокером. Compose шлёт `SIGTERM`, `SHUTDOWN_TIMEOUT` ограничивает ожидание.
- **Перезапуск контейнеров (реализовано).** `restart: unless-stopped` у API и RabbitMQ; healthcheck API проверяет БД через `/healthz`, healthcheck RabbitMQ — `rabbitmq-diagnostics -q ping`.
- **Права на общий том (реализовано).** Одноразовый `data-init` выполняет `chown -R 10001:10001 /data`, после чего API стартует non-root и может писать SQLite, `input/` и `output/`.
- **Падение worker (план).** Неподтверждённая задача возвращается брокером другой копии.
- **Падение API (план).** Задачи остаются в SQLite; после рестарта консьюмер продолжает собирать результаты. Задачи, опубликованные до падения, не теряются.
- **SQLite (реализовано).** WAL + `busy_timeout=5000`; одно соединение сериализует запись и чтение, что исключает `SQLITE_BUSY` при курсовом объёме. Обновление результата идёт только `pending → done|failed`, дубликаты возвращают `updated=false`.

## 7. Решения и ограничения

- **Локальный module path `apvs`.** На этапе курсового проект не публикуется; позже можно заменить на `github.com/<user>/apvs` одной командой и обновить импорты.
- **Go 1.27 + stdlib `net/http`.** Роутинг Go 1.22+ (`GET /healthz`), без внешнего фреймворка; меньше зависимостей и проще Docker-образ.
- **`log/slog` + JSON, время в UTC.** Логи машинно-читаемые; `request_id` связывает запись запроса с ответом.
- **Валидация изображений по содержимому.** `storage` сначала читает заголовок через `image.DecodeConfig`, проверяет лимит 50 млн пикселей, затем пишет файл в temp, полностью декодирует его и атомарно переименовывает. Полный декод ловит усечённые файлы с валидным заголовком, а лимит пикселей не даёт decompression bomb дойти до аллокации памяти.
- **Потоковая загрузка без буферизации пачки.** Multipart читается часть за частью, каждый файл сразу пишется на диск; тело запроса ограничено `MAX_BATCH_BYTES + 1 МиБ`, а суммарный размер сохраняемых файлов — `MAX_BATCH_BYTES`. Память не растёт с размером пачки.
- **`filter` должен идти до `files`.** Это позволяет проверить фильтр до записи файлов и не тратить диск на заведомо невалидную пачку. Требование зафиксировано в `AGENTS.md` §6.2 и проверяется тестом.
- **Отдача картинок через `http.ServeFile`.** Даёт корректный `Content-Type`, `Range` и кэш-заголовки без ручного копирования файла. Путь всегда строится на сервере из проверенного `task_id`, а не приходит из URL.
- **Фиксированная точность времени в БД.** `created_at`/`updated_at` хранятся как RFC3339 в UTC с ровно 9 знаками наносекунд, чтобы сортировка строк совпадала с хронологией.
- **Одно соединение SQLite.** `SetMaxOpenConns(1)` убирает `SQLITE_BUSY` и гонки записи; для 100 задач и одного API это быстрее, чем бороться с блокировками.
- **Одно соединение RabbitMQ, отдельные каналы.** `amqp.Channel` не потокобезопасен, поэтому publisher и consumer открывают свои каналы. Publisher сериализует запись в канал мьютексом, но ждёт `Ack` вне него: несколько подтверждений могут быть в полёте одновременно.
- **Ленивое подключение к RabbitMQ.** API не падает, если брокер ещё не поднялся: начальная проверка topology только логирует ошибку, консьюмер ретраит в фоне, upload вернёт `503`. Это удобно локально и не мешает compose ждать healthy.
- **Интеграционные тесты RabbitMQ — за `//go:build integration`.** Обычные `go test` не требуют брокера; тесты с тегом запускаются против отдельного RabbitMQ, чтобы не конкурировать с рабочими консьюмерами.
- **Output всегда JPEG.** C++ worker пишет `/data/output/{task_id}.jpg` независимо от формата входа; это упрощает контракт и отдачу файлов. Входной `.jpeg` нормализуется в `.jpg`.
- **Имя файла = `task_id`.** Исходное имя хранится только в БД, чтобы исключить path traversal и коллизии.
- **Без exchange.** Используется default exchange, routing key = имя очереди; этого достаточно для двух очередей.
- **Без auth, нескольких API, Kubernetes, outbox и сложных retry.** По ТЗ не входит.
- **`modernc.org/sqlite`.** Pure Go, простой статический Docker-образ без CGO.
- **Один экземпляр API.** Генерация `batch_id` и работа с SQLite рассчитаны на один процесс; горизонтальное масштабирование API не требуется.
- **Multi-stage Docker + Alpine.** Сборка идёт в `golang:1.27-alpine`, в runtime попадает только статический бинарник, `ca-certificates` и BusyBox `wget` для healthcheck. Образ меньше, чем с CGO и компилятором.
- **Non-root и read-only rootfs.** API работает под uid 10001, корневая ФС только для чтения, запись — в том `data` и `tmpfs /tmp`. Это ловит случайную запись в образ и соответствует требованию AGENTS.
- **`data-init` вместо root-entrypoint.** Отдельный одноразовый контейнер выставляет владельца named volume, а не запускает API от root с последующим сбросом привилегий. API-контейнер всё время non-root.
- **`guest/guest` с отключённым loopback.** RabbitMQ по умолчанию пускает `guest` только с localhost, а API и worker подключаются из других контейнеров. Для курсового в `rabbitmq.conf` стоит `loopback_users.guest = false`; для продакшна так делать нельзя.
- **Порты.** API `8080` доступен на хосте; RabbitMQ `5672`/`15672` опубликованы только на `127.0.0.1`, чтобы `guest/guest` не был доступен из сети курса. Внутри compose сервисы ходят по именам `api` и `rabbitmq`.
- **`.env` не обязателен.** Compose подставляет значения по умолчанию через `${VAR:-default}`, поэтому `docker compose up --build` работает на чистой машине; `.env.example` нужен только для переопределений.

## 8. Как запускать и проверять

### Локально без Docker

```bash
go run ./cmd/api
curl -i http://localhost:8080/healthz
```

По умолчанию данные пишутся в `./data` (`DATA_DIR`, `DB_PATH`, `MAX_UPLOAD_BYTES`, `MAX_FILES_PER_BATCH`, `MAX_BATCH_BYTES`, `MAX_CONCURRENT_UPLOADS`). При старте создаются `./data/input`, `./data/output` и `./data/db.sqlite` с применёнными миграциями.

RabbitMQ берётся из `RABBITMQ_URL` (по умолчанию `amqp://guest:guest@localhost:5672/`), prefetch результатов — `RABBITMQ_RESULT_PREFETCH` (по умолчанию 10), разрешённые origin — `CORS_ALLOWED_ORIGINS` (по умолчанию `http://localhost:3000`). Если брокер недоступен, API всё равно стартует: в логах будет `rabbitmq not ready, will retry`, консьюмер продолжит переподключаться, а upload ответит `503`.

Ожидаемый ответ health: `200 OK`, `{"status":"ok"}`, заголовок `X-Request-Id`. Если БД недоступна — `503` и `{"status":"unavailable"}`.

Ручной сценарий без worker (задачи останутся `pending`, если брокер есть, или станут `failed`, если его нет):

```bash
curl -F "filter=grayscale" -F "files=@testdata/cat.jpg" http://localhost:8080/api/upload
curl "http://localhost:8080/api/tasks?batch_id=<batch_id>"
curl -o /tmp/in.jpg "http://localhost:8080/api/images/input/<task_id>"
curl -o /tmp/out.jpg "http://localhost:8080/api/images/output/<task_id>"
```

Проверки:

```bash
gofmt -l .
go vet ./...
go test ./...
go test -race ./...
go vet -tags integration ./...
docker compose config
```

Интеграционные тесты RabbitMQ (нужен запущенный брокер):

```bash
RABBITMQ_URL=amqp://guest:guest@localhost:5672/ \
  go test -tags integration ./internal/broker/rabbitmq -count=1
```

Тесты используют реальные очереди `image_tasks`/`image_results`, поэтому запускайте их против отдельного брокера, а не против compose с рабочим API и worker'ами.

`make check` выполняет `gofmt`-проверку, `go vet` и тесты. `make run` — запуск API.

### Docker Compose

```bash
cp .env.example .env   # optional, defaults already work
docker compose config
docker compose up --build
```

Порты: API `8080`, frontend `3000` (nginx слушает 80 внутри контейнера); RabbitMQ `5672` и management UI `15672` — только на `127.0.0.1`. `data-init` должен завершиться с кодом `0`, после чего стартует `api`. Данные лежат в named volume `apvs_data`; `docker compose down -v` удаляет их вместе с очередями.

Если RabbitMQ поднялся раньше API, `depends_on: service_healthy` гарантирует, что API стартует после брокера. API всё равно умеет стартовать при недоступном брокере, поэтому healthcheck не блокирует его навсегда.

Все пять сервисов (`rabbitmq`, `data-init`, `api`, `worker`, `frontend`) уже в `docker-compose.yml`, ничего доклеивать не нужно. Worker монтирует тот же том `data` в `/data`, фронтенд том не монтирует; масштабирование — `docker compose up --build --scale worker=3`.

### Smoke в compose

```bash
curl -i http://localhost:8080/healthz
curl -F "filter=grayscale" -F "files=@testdata/cat.jpg" http://localhost:8080/api/upload
curl "http://localhost:8080/api/tasks?batch_id=<batch_id>"
curl -o /tmp/in.jpg "http://localhost:8080/api/images/input/<task_id>"
```

Без worker задачи останутся `pending`; это ожидаемо. Management UI: `http://localhost:15672`, `guest/guest`.

Полный стек и 100 файлов:

```bash
docker compose up --build --scale worker=3
curl -F "filter=grayscale" -F "files=@testdata/cat.jpg" http://localhost:3000/api/upload
```

Загружать можно и через UI на `http://localhost:3000`: nginx проксирует `/api/` в API, поэтому браузер работает с одним origin.

## 9. Журнал изменений

- **2026-12-05** — создан каркас workspace: скилы `idiomatic-go`, `rabbitmq-concurrency`, `architecture-docs`, агент `go-architect`, `AGENTS.md`, baseline `ARCHITECTURE.md`.
- **2026-12-05** — этап 0: инициализирован модуль `apvs`, добавлены `cmd/api`, `internal/config`, `internal/domain`, `internal/httpapi`; реализованы `GET /healthz`, JSON-логи, request ID, recover-middleware и graceful shutdown.
- **2026-12-05** — этап 1: добавлены `internal/storage`, `internal/repository/sqlite`, `migrations`; реализованы проверка JPEG/PNG, атомарная запись в `/data`, SQLite с WAL и миграциями, `TaskRepository` (create/get/list/apply result), health-check БД.
- **2026-12-05** — этап 2: добавлены `internal/broker/rabbitmq` и `service.ResultApplier`; реализованы durable-очереди, publisher confirms, консьюмер результатов с ручным Ack/Nack, идемпотентное применение результатов, реконнект с backoff и integration-тесты за build-тегом.
- **2026-12-05** — этап 3: добавлены `service.BatchService`, `service.TaskService`, HTTP handlers `upload/tasks/images`, CORS, `MarkFailed` в репозитории; реализованы потоковая загрузка с откатом, публикация пачки, список задач, отдача картинок с `Range` и end-to-end тесты поверх реальной SQLite и storage.
- **2026-12-05** — этап 4: добавлены `Dockerfile`, `.dockerignore`, `.env.example`, `docker-compose.yml`, `deploy/rabbitmq/rabbitmq.conf` и `testdata/cat.jpg`; API собирается статически и работает non-root с read-only rootfs, RabbitMQ и API имеют healthcheck, том `data` общий, права выставляет `data-init`. `worker`/`frontend` подключаются участниками 2 и 3.
- **2026-12-11** — `frontend/` вендорен в репозиторий и добавлен в compose: Vite-бандл собирается в Node-стадии, nginx отдаёт SPA на `127.0.0.1:3000` и проксирует `/api/` на `api:8080`. Проверено end-to-end: загрузка через UI, polling задач, применение результата, сравнение input/output; `docker compose config` и Go-проверки зелёные.
- **2026-12-12** — `worker/` (C++17 + OpenMP, rabbitmq-c) влит fast-forward'ом и добавлен в корневой compose. Проверено: юнит-тесты, все три фильтра по пикселям, PNG-вход → JPEG-выход, пачка 100 файлов на одной и трёх репликах без потерь, возврат задачи после убийства воркера, poison-сообщения, `SIGTERM`, полный стек через браузер.
- **2026-12-06** — исправлены Critical/Major из `REVIEW.md`: права `0644` и полный декод входных файлов, лимит 50 млн пикселей, таблица `schema_migrations`, publisher confirm вне мьютекса, dial без мьютекса, консьюмер без `time.Sleep` (backoff через переподписку), `filter` до `files`, суммарный лимит пачки, `503` с `batch_id`, сброс HTTP-дедлайнов для upload, семафор загрузок, `RABBITMQ_URL` без утечки пароля, порты RabbitMQ на loopback.
