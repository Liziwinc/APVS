# AGENTS.md — проект APVS

## 1. Что это за проект

Курсовой проект по АПВС: распределённая система параллельной обработки изображений. Пользователь загружает пачку картинок, выбирает фильтр (`grayscale`, `blur`, `invert`) и получает обработанные файлы вместе со временем работы.

Главная идея — двухуровневый параллелизм:

1. Между сервисами: RabbitMQ раздаёт задачи нескольким копиям C++ worker.
2. Внутри worker: строки изображения обрабатываются в несколько потоков через OpenMP.

Полное техническое задание — в `TZ.md`. Этот файл фиксирует правила работы агентов и жёсткие контракты, которые нельзя менять молча.

## 2. Наша роль и границы

Мы делаем часть **участника 1** — Go API Gateway и оркестратор:

- HTTP API на три эндпоинта;
- приём и валидация файлов, сохранение в `/data/input`;
- SQLite: задачи, статусы, результаты;
- публикация задач в `image_tasks`;
- отдельная горутина-консьюмер `image_results`;
- `docker-compose.yml`, общий том, healthcheck RabbitMQ.

Чужие зоны:

- `worker/` — C++17/20 + OpenMP (участник 2). Не реализуем без просьбы.
- `frontend/` — React/Vue/HTML+JS (участник 3). Не реализуем без просьбы.

Мы обязаны соблюдать контракты с этими компонентами и помогать с интеграцией, но не переписывать чужой код.

## 3. Источники истины

Порядок приоритета:

1. `TZ.md` — требования преподавателя.
2. `AGENTS.md` — правила проекта и контракты.
3. `ARCHITECTURE.md` — as-built описание реализации.
4. Код и конфиги.

Если источники расходятся — покажи расхождение пользователю и предложи решение. Не меняй контракт без подтверждения. `TZ.md` не редактируется.

## 4. Целевая структура репозитория

```text
.
├── AGENTS.md
├── ARCHITECTURE.md
├── TZ.md
├── go.mod
├── go.sum
├── cmd/
│   └── api/
│       └── main.go
├── internal/
│   ├── config/
│   ├── domain/
│   ├── httpapi/
│   ├── service/
│   ├── repository/
│   │   └── sqlite/
│   ├── broker/
│   │   └── rabbitmq/
│   └── storage/
├── migrations/
│   └── 001_init.sql
├── Dockerfile
├── docker-compose.yml
├── .env.example
├── Makefile
├── worker/          # участник 2, не наш код
└── frontend/        # участник 3, не наш код
```

Правила:

- `cmd/api/main.go` — только composition root: конфиг, DI, запуск, graceful shutdown.
- Бизнес-логика — в `internal/`.
- Направление зависимостей: `httpapi → service → repository / broker / storage`, `domain` не зависит ни от чего.
- Интерфейсы объявляются на стороне потребителя.
- Не создавай `pkg/` и лишние слои, пока они не нужны.

## 5. Архитектура

```mermaid
flowchart LR
    FE["Frontend<br/>порт 3000"]
    API["Go API<br/>HTTP + SQLite<br/>порт 8080"]
    MQ[("RabbitMQ<br/>5672 / 15672")]
    W1["C++ worker 1"]
    W2["C++ worker 2"]
    W3["C++ worker 3"]
    DATA[("/data<br/>input, output, db.sqlite")]

    FE -->|"REST"| API
    API -->|"image_tasks"| MQ
    MQ --> W1
    MQ --> W2
    MQ --> W3
    W1 -->|"image_results"| MQ
    W2 -->|"image_results"| MQ
    W3 -->|"image_results"| MQ
    MQ -->|"image_results"| API
    API --- DATA
    W1 --- DATA
    W2 --- DATA
    W3 --- DATA
```

Картинки через брокер не ходят: в сообщении только пути. Сами файлы лежат в общем томе `data`, примонтированном в `api` и `worker` как `/data`.

## 6. Жёсткие контракты

### 6.1 Общий том `/data`

```text
/data
├── input/
│   ├── {task_id}.jpg
│   └── {task_id}.png
├── output/
│   └── {task_id}.jpg
└── db.sqlite
```

- `task_id` генерируется API на сервере (криптографически случайная hex-строка). Формат непрозрачен для фронтенда и worker.
- Входной файл: `/data/input/{task_id}.{ext}`, где `ext` — `jpg` или `png`. Загруженный `.jpeg` нормализуется в `.jpg` (тот же формат).
- Выходной файл: **всегда** `/data/output/{task_id}.jpg`. Worker кодирует результат в JPEG независимо от формата входа.
- Исходное имя файла пользователя в путь **не попадает**. Оно хранится только в БД в поле `filename`.
- API и worker монтируют один и тот же том `/data`. Frontend том не монтирует.
- API не отдаёт файлы по произвольному пути: только по `task_id`, который есть в БД.

### 6.2 HTTP API

Базовый URL: `http://localhost:8080`. Ответы — `application/json`, кроме отдачи изображений. CORS разрешён с адреса фронтенда (`http://localhost:3000` по умолчанию, конфигурируется).

#### `POST /api/upload`

`multipart/form-data`:

- `files` — одна или несколько картинок (повторяющееся поле);
- `filter` — `grayscale`, `blur` или `invert`.

Поле `filter` должно передаваться **до первого поля `files`**: сервис валидирует фильтр до записи файлов на диск и отвечает `400`, если файл пришёл раньше фильтра.

Ограничения:

- форматы: JPEG (`jpg`, `jpeg`) и PNG;
- до 20 МиБ на файл;
- суммарный размер пачки — конфигурируемый (`MAX_BATCH_BYTES`), по умолчанию 2 ГиБ; превышение — `413`;
- одновременно принимается не более `MAX_CONCURRENT_UPLOADS` загрузок (по умолчанию 2), остальные получают `503`;
- формат проверяется по содержимому (сигнатура/декодирование), а не только по расширению;
- количество файлов в пачке — конфигурируемое, по умолчанию 200.

Успешный ответ `200`:

```json
{"batch_id": "b-2026-12-04-01", "count": 10}
```

- `batch_id` — уникальный идентификатор пачки. Формат примера не является частью контракта; фронтенд считает строку непрозрачной.
- `count` — количество принятых файлов.

Поведение:

1. Сначала валидируется вся пачка (фильтр, количество, формат, размер каждого файла).
2. Файлы сохраняются в `/data/input` с именами по `task_id`.
3. Задачи вставляются в SQLite со статусом `pending` (в транзакции).
4. Каждая задача публикуется в `image_tasks` с publisher confirm.
5. Если публикация задачи не удалась, задача помечается `failed` с текстом ошибки, чтобы не зависнуть в `pending`; API возвращает `503`, если опубликовать не удалось хотя бы одну задачу.
6. При ошибке сохранения/вставки уже сохранённые файлы удаляются, клиенту возвращается `500`.

Ошибки — JSON `{"error": "..."}` без внутренних деталей:

- `400` — нет файлов, неизвестный фильтр, битый/неподдерживаемый файл, файл пришёл раньше фильтра;
- `413` — превышен размер файла или суммарный размер пачки;
- `503` — RabbitMQ недоступен, задачу не удалось поставить, исчерпан лимит одновременных загрузок. При частичном сбое публикации тело дополнительно содержит `batch_id` уже созданной пачки: `{"error": "...", "batch_id": "..."}`, чтобы клиент мог опросить задачи, которые успели попасть в очередь;
- `500` — внутренняя ошибка.

#### `GET /api/tasks?batch_id=...&limit=...&offset=...`

- Без `batch_id` — все задачи.
- С `batch_id` — только задачи этой пачки.
- Порядок: `created_at ASC`, затем `task_id ASC` (стабильный для polling).
- Пагинация: `limit` (по умолчанию 1000, максимум 5000, значение `0` недопустимо) и `offset` (по умолчанию 0). Некорректные значения — `400`.
- Ответ ограничен `limit` записями; для постраничного обхода клиент увеличивает `offset`.

Ответ `200`:

```json
[
  {
    "task_id": "a1b2c3d4",
    "batch_id": "b-2026-12-04-01",
    "filename": "cat.jpg",
    "filter": "grayscale",
    "status": "done",
    "worker_id": "cpp-worker-2",
    "duration_ms": 38,
    "error": null,
    "created_at": "2026-12-04T09:15:02.123456789Z",
    "updated_at": "2026-12-04T09:15:02.161234567Z"
  }
]
```

- `status`: `pending`, `done`, `failed`.
- `worker_id` и `duration_ms` — `null`, пока задача не завершена.
- `error` — `null`, кроме `failed`; текст ошибки worker обрезается до 1024 рун.
- `filename` — исходное имя файла пользователя (фронтенд обязан экранировать при выводе).
- `created_at`, `updated_at` — UTC, RFC3339 с наносекундами; `updated_at` меняется при переходе в `done`/`failed`.

#### Ошибки HTTP

Все ошибки — `application/json` вида `{"error": "..."}` (включая `404` и `405` от маршрутизатора).

#### `GET /api/images/{type}/{task_id}`

- `type`: `input` или `output`.
- `task_id` должен существовать в БД; иначе `404` (даже если файл случайно есть на диске).
- `input` ищется как `/data/input/{task_id}.jpg` или `/data/input/{task_id}.png`.
- `output` ищется как `/data/output/{task_id}.jpg`; для `pending`/`failed` файла обычно нет → `404`.
- Отдаётся с правильным `Content-Type`; поддержка `Range` и кэша — через `http.ServeContent`/`http.ServeFile`.

#### Служебный endpoint

`GET /healthz` — `200 {"status":"ok"}`, если процесс жив и БД отвечает. Используется для healthcheck в compose; не входит в контракт фронтенда.

### 6.3 RabbitMQ

- Очереди: `image_tasks`, `image_results` и `image_results.dlq`, все `durable`.
- Poison-результаты (`image_results`) публикуются в `image_results.dlq` перед `Nack(false,false)` и остаются для разбора. Аргументы `x-dead-letter-*` у основной очереди не меняются, чтобы не ломать уже созданные очереди.
- Сообщения `persistent`, подтверждение ручное (`autoAck=false`).
- Exchange — default (`""`), routing key = имя очереди.
- Publisher confirms включены; API ждёт `Ack` брокера перед тем, как считать задачу поставленной.
- `Content-Type: application/json`, `MessageId = task_id`, `Timestamp = now UTC`.

#### `image_tasks` (Go → C++ worker)

```json
{
  "task_id": "a1b2c3d4",
  "filter": "grayscale",
  "input_path": "/data/input/a1b2c3d4.jpg",
  "output_path": "/data/output/a1b2c3d4.jpg"
}
```

Ровно эти четыре поля. `batch_id` и `filename` в сообщение не кладутся — worker они не нужны.

#### `image_results` (C++ worker → Go)

```json
{
  "task_id": "a1b2c3d4",
  "status": "done",
  "worker_id": "cpp-worker-1",
  "duration_ms": 38,
  "error": null
}
```

- `status`: `done` или `failed` (в результатах не бывает `pending`).
- `worker_id` — `hostname` контейнера worker.
- `duration_ms` — только время обработки, без чтения/записи файла (считает C++ worker).
- `error` — `null` при `done`, текст при `failed`.

#### Порядок подтверждений

C++ worker: обработать → опубликовать результат → дождаться подтверждения брокера → `ack` исходной задачи. Если обработка упала — опубликовать `status: "failed"` с текстом ошибки и всё равно сделать `ack`, иначе задача будет крутиться в очереди вечно.

Go API: применить результат к SQLite → только потом `ack` сообщения результата. Повторная доставка не должна ломать задачу: обновление идёт только из `pending` в `done`/`failed`, дубликаты логируются и подтверждаются.

#### Обработка ошибок в Go-консьюмере

| Ситуация | Действие |
| --- | --- |
| Результат применён к БД | `Ack(false)` |
| Дубликат (задача уже `done`/`failed`) | `Ack(false)` + лог |
| Битый JSON / неизвестный статус | `Nack(false, false)` (poison, без requeue) |
| Задача не найдена | `Ack(false)` + warn |
| Временная ошибка SQLite | `Nack(false, true)` + лог/backoff |
| Shutdown | не ack; закрытие канала вернёт сообщение в очередь |

`prefetch` для `image_results` — 10–20 (конфигурируемо). Для `image_tasks` в C++ worker по ТЗ — `prefetch_count = 1`.

### 6.4 SQLite

Файл: `/data/db.sqlite`. Драйвер: `modernc.org/sqlite` (pure Go, без CGO). Режим WAL, `busy_timeout`.

Схема (контракт из ТЗ, плюс индексы):

```sql
CREATE TABLE IF NOT EXISTS tasks (
  task_id     TEXT PRIMARY KEY,
  batch_id    TEXT NOT NULL,
  filename    TEXT NOT NULL,
  filter      TEXT NOT NULL,
  status      TEXT NOT NULL,
  worker_id   TEXT,
  duration_ms INTEGER,
  error       TEXT,
  created_at  TEXT NOT NULL,
  updated_at  TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_tasks_batch_id ON tasks(batch_id);
CREATE INDEX IF NOT EXISTS idx_tasks_status ON tasks(status);
CREATE INDEX IF NOT EXISTS idx_tasks_created_at ON tasks(created_at);
```

- `status`: `pending`, `done`, `failed`.
- `created_at`, `updated_at` — UTC в RFC3339 с фиксированной точностью наносекунд (стабильная сортировка строк).
- `worker_id`, `duration_ms`, `error` — `NULL`, пока задача не завершена.
- Отдельной колонки с расширением нет: входной файл ищется по `task_id` среди `.jpg`/`.png`, выходной всегда `.jpg`.
- Миграции идемпотентны и применяются при старте API (embed `migrations/`).
- Все запросы параметризованные. Для нескольких изменений — транзакция.

### 6.5 Фильтры

Единые формулы для всех участников:

- `grayscale`: яркость `0.299R + 0.587G + 0.114B`.
- `blur`: box blur 5×5.
- `invert`: `255 - value` по каждому каналу.

## 7. Docker Compose

Всё поднимается командой `docker compose up --build`.

| Сервис | Образ/сборка | Порты | Том | Зависимости |
| --- | --- | --- | --- | --- |
| `rabbitmq` | `rabbitmq:4-management-alpine` | `127.0.0.1:5672`, `127.0.0.1:15672` | `rabbitmq_data` | — |
| `api` | `build: .` (Dockerfile в корне) | `127.0.0.1:8080` | `data:/data` | `rabbitmq` healthy |
| `worker` | `build: ./worker` (участник 2) | — | `data:/data` | `rabbitmq` healthy |
| `frontend` | `build: ./frontend` (участник 3) | `3000` | — | `api` |

Требования:

- Healthcheck RabbitMQ: `rabbitmq-diagnostics -q ping`.
- API ждёт healthy RabbitMQ, worker — тоже.
- Общий named volume `data` монтируется в `api` и `worker` как `/data`.
- Масштабирование worker: `docker compose up --build --scale worker=3` (не фиксируй `replicas` в compose, чтобы не конфликтовать с `--scale`).
- Management UI: `http://localhost:15672` (локально `guest`/`guest`; для продакшна это не годится, но в курсовом не требуется).
- `guest/guest` — только для локального compose. В `deploy/rabbitmq/rabbitmq.conf` включён loopback-доступ только потому, что порты опубликованы на `127.0.0.1`; в продакшне нужен отдельный пользователь с паролем из секрета.
- Порты RabbitMQ публикуются только на `127.0.0.1`, чтобы `guest/guest` не был доступен из сети курса. API тоже слушает `127.0.0.1:8080`.
- Образы закреплены по минорной версии (`alpine:3.22`, `golang:1.27-alpine`, `rabbitmq:4-management-alpine`); digest-пиннинг в курсовом не используется, версия обновляется вручную с повторным smoke.
- `data-init` делает `chown` только если владелец тома ещё не `10001`, чтобы не обходить весь том при каждом старте.
- API получает `stop_grace_period: 20s`, чтобы graceful shutdown (`SHUTDOWN_TIMEOUT` + закрытие RabbitMQ и БД) успел завершиться до `SIGKILL`.
- API-контейнер — non-root, multi-stage build, статический бинарник.
- `docker compose config` должен проходить без ошибок.

### Переменные окружения API

| Переменная | Пример | Назначение |
| --- | --- | --- |
| `HTTP_ADDR` | `:8080` | адрес HTTP-сервера |
| `DATA_DIR` | `/data` | корень общего тома |
| `DB_PATH` | `/data/db.sqlite` | файл SQLite |
| `RABBITMQ_URL` | `amqp://guest:guest@rabbitmq:5672/` | подключение к брокеру |
| `RABBITMQ_RESULT_PREFETCH` | `10` | prefetch консьюмера результатов (максимум 100) |
| `CORS_ALLOWED_ORIGINS` | `http://localhost:3000` | разрешённые origin через запятую; `*` запрещён |
| `LOG_LEVEL` | `info` | уровень `log/slog` |
| `MAX_UPLOAD_BYTES` | `20971520` | лимит на файл (20 МиБ, максимум 1 ГиБ) |
| `MAX_FILES_PER_BATCH` | `200` | лимит файлов в пачке (максимум 10000) |
| `MAX_BATCH_BYTES` | `2147483648` | суммарный лимит пачки (2 ГиБ) |
| `MAX_CONCURRENT_UPLOADS` | `2` | одновременных загрузок, остальные получают `503` |
| `SHUTDOWN_TIMEOUT` | `10s` | таймаут graceful shutdown |

## 8. Правила разработки

- Перед Go-кодом загружай скил `idiomatic-go`; перед RabbitMQ/горутинами — `rabbitmq-concurrency`; перед завершением этапа — `architecture-docs`.
- Перед кодом нового этапа кратко согласуй структуру файлов и контракты с пользователем.
- После кода запускай `gofmt`, `go vet`, `go test`, при конкурентности — `go test -race`.
- После каждого модуля обновляй `ARCHITECTURE.md` (as-built, простым языком).
- Если меняется контракт — сначала обнови `AGENTS.md`, затем `ARCHITECTURE.md`, затем код/тесты.
- Не добавляй зависимости без необходимости. Базовый набор: stdlib, `amqp091-go`, `modernc.org/sqlite`.
- Никаких секретов в репозитории: только env/`.env.example`.
- Не логируй содержимое изображений, пароли и большие payload'ы.
- Не доверяй пользовательским строкам в путях и SQL.
- Не редактируй `TZ.md`.
- Не реализуй C++ worker и frontend без прямой просьбы.
- Общение с пользователем — по-русски; код/идентификаторы/комментарии — на английском; `ARCHITECTURE.md` — на русском.

## 9. Проверка

Обязательные команды перед отчётом:

```bash
gofmt -l .
go vet ./...
go test ./...
go test -race ./...
docker compose config
```

Smoke-сценарий после запуска:

```bash
curl -F "files=@testdata/cat.jpg" -F "filter=grayscale" http://localhost:8080/api/upload
curl "http://localhost:8080/api/tasks?batch_id=<batch_id>"
curl -o /tmp/out.jpg "http://localhost:8080/api/images/output/<task_id>"
```

Критерии готовности проекта:

- `docker compose up --build` поднимает всё с нуля.
- 100 файлов проходят без потерь и зависших задач.
- При убийстве worker его задача возвращается в очередь и обрабатывается другим.
- В таблице видно, какой worker обработал каждую задачу.
- Есть цифры для трёх конфигураций и скриншоты времени работы.

## 10. Текущий статус

Этап 4 завершён: Go-модуль `apvs` содержит `cmd/api`, `internal/config`, `internal/domain`, `internal/httpapi`, `internal/storage`, `internal/repository/sqlite`, `internal/service`, `internal/broker/rabbitmq`, `migrations`, а также `Dockerfile`, `.dockerignore`, `.env.example`, `docker-compose.yml` и конфиг RabbitMQ. Работают `GET /healthz`, `POST /api/upload`, `GET /api/tasks`, `GET /api/images/{type}/{task_id}`, CORS, JSON-логи, request ID, recover-middleware, graceful shutdown, потоковая валидация и атомарное сохранение JPEG/PNG, SQLite с WAL и миграциями, durable-очереди с publisher confirms и консьюмер результатов с ручным Ack/Nack и реконнектом. Загрузка сохраняет пачку с откатом при ошибке, публикует задачи и помечает их `failed`, если брокер недоступен; список задач сортируется стабильно; картинки отдаются только для известного `task_id`. Compose поднимает пять сервисов: RabbitMQ, non-root API с общим томом `data`, `data-init`, `frontend` (Vite-бандл за nginx с прокси `/api/` на `api:8080`) и `worker` (C++17 + OpenMP, uid 10001, `prefetch=1`, фильтры grayscale/invert/blur, выход всегда JPEG). Проверено: юнит-тесты worker, совпадение фильтров по пикселям, PNG-вход → JPEG-выход, пачка 100 файлов на 1 и 3 репликах без потерь, возврат задачи после убийства воркера, poison-сообщения, `SIGTERM`, полный стек через браузер.

Проект функционально готов к отчёту. Осталось оформить материалы: скриншоты, таблицу замеров для трёх конфигураций и текст отчёта.
