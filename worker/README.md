# C++ worker (участник 2)

Воркер читает задачи из `image_tasks`, применяет фильтр к изображению через
OpenMP, публикует результат в `image_results`, дожидается publisher confirm и
только после этого подтверждает исходную задачу. Несколько реплик воркера
масштабируются через `docker compose --scale worker=N`.

## Стек и состав

- C++17, CMake;
- `stb_image` / `stb_image_write` — vendored в `third_party/`;
- `nlohmann/json` 3.11.3 — vendored в `third_party/`;
- `rabbitmq-c` 0.11 (`librabbitmq-dev` в Debian bookworm) — AMQP-клиент;
- OpenMP — параллелизм по строкам изображения.

### Почему rabbitmq-c, а не SimpleAmqpClient

Изначальный выбор SimpleAmqpClient не подошёл по двум причинам:

1. в Debian/Ubuntu/Alpine нет пакета `libsimpleamqpclient` (проверены
   bookworm, bullseye, trixie, sid, ubuntu:24.04, alpine:3.22);
2. версия 2.5.1, которая собирается из исходников, не предоставляет
   `ConfirmSelect`/`WaitForConfirms`, а контракт требует дождаться подтверждения
   брокера до `ack` исходной задачи.

`rabbitmq-c` — официальный минимальный C-клиент, есть в репозитории Debian и
поддерживает publisher confirms. Поэтому используется он. Это единственное
отклонение от ранее выбранного стека; на контракты API/фронтенда оно не влияет.

## Структура

```text
worker/
├── CMakeLists.txt
├── Dockerfile              # multi-stage, runtime uid/gid 10001
├── compose.worker.yaml     # override, корневой docker-compose.yml не меняется
├── env.fragment            # строки для .env
├── src/
│   ├── main.cpp            # цикл консьюмера, reconnect, graceful shutdown
│   ├── amqp_client.*       # rabbitmq-c, confirms, ack/nack, qos=1
│   ├── config.*            # env, разбор amqp://, worker_id
│   ├── message.*           # валидация задачи, сериализация результата
│   ├── filters.*           # grayscale / invert / blur + OpenMP
│   ├── image.*             # stb load + атомарная запись JPEG
│   └── log.h
├── tests/worker_tests.cpp
├── bench/
│   ├── run.sh
│   ├── make_images.py
│   ├── filter_bench.cpp
│   ├── filter_bench.sh
│   └── results/
└── third_party/
```

## Сборка

Локально нужны `cmake`, компилятор C++17, OpenMP и `librabbitmq-dev`:

```bash
cmake -S worker -B worker/build -DCMAKE_BUILD_TYPE=Release
cmake --build worker/build -j"$(nproc)"
```

Docker-образ:

```bash
docker build -t apvs-worker:local worker
```

## Запуск

Корневой `docker-compose.yml` не изменяется. Используется override-файл:

```bash
# минимальный стек: брокер, API и один воркер
docker compose -f docker-compose.yml -f worker/compose.worker.yaml \
  up --build rabbitmq data-init api worker

# три реплики воркера
docker compose -f docker-compose.yml -f worker/compose.worker.yaml \
  up --build --scale worker=3 rabbitmq data-init api worker

# весь стек, включая frontend
docker compose -f docker-compose.yml -f worker/compose.worker.yaml \
  up --build --scale worker=3
```

`worker/compose.worker.yaml` не задаёт `container_name` и `deploy.replicas`,
поэтому `--scale` работает штатно.

## Конфигурация

| Переменная | По умолчанию | Назначение |
| --- | --- | --- |
| `RABBITMQ_URL` | `amqp://guest:guest@rabbitmq:5672/` | AMQP URL; `amqps://` не поддерживается |
| `DATA_DIR` | `/data` | общий том с `input/` и `output/` |
| `WORKER_ID` | `hostname` контейнера | значение для `worker_id` в результате |
| `WORKER_TASKS_QUEUE` | `image_tasks` | очередь задач |
| `WORKER_RESULTS_QUEUE` | `image_results` | очередь результатов |
| `WORKER_CONSUME_TIMEOUT_MS` | `1000` | таймаут одного `basic.consume` |
| `WORKER_CONFIRM_TIMEOUT_MS` | `30000` | ожидание publisher confirm |
| `WORKER_JPEG_QUALITY` | `90` | качество выходного JPEG |
| `LOG_LEVEL` | `info` | `debug`, `info`, `warn`, `error` |
| `OMP_NUM_THREADS` | решает OpenMP | число потоков фильтра; для замеров 1 или 4 |

`WORKER_ID` по умолчанию равен hostname контейнера, поэтому у реплик он
разный. Не задавайте `WORKER_ID` в compose при масштабировании: все реплики
получат одинаковое значение и `worker_id` перестанет различать исполнителей.

## Контракты

### Задача `image_tasks`

Ровно четыре поля:

```json
{
  "task_id": "a1b2c3d4",
  "filter": "grayscale",
  "input_path": "/data/input/a1b2c3d4.jpg",
  "output_path": "/data/output/a1b2c3d4.jpg"
}
```

Проверяется: JSON-объект, строковые поля, непустой `task_id` (≤ 256 байт, без
control-символов), известный `filter`, абсолютные пути внутри
`$DATA_DIR/input` и `$DATA_DIR/output` после `lexically_normal`, расширение
входа `.jpg/.jpeg/.png`, расширение выхода `.jpg/.jpeg`.

### Результат `image_results`

```json
{
  "task_id": "a1b2c3d4",
  "status": "done",
  "worker_id": "cpp-worker-1",
  "duration_ms": 38,
  "error": null
}
```

- `status` — только `done` или `failed`;
- `worker_id` — непустой;
- `duration_ms` — только время `apply_filter`, ≥ 0;
- `error` — `null` при `done`, непустая строка при `failed`, обрезается до
  1024 code points (UTF-8 safe).

## Обработка

- `grayscale`: `round(0.299R + 0.587G + 0.114B)`;
- `invert`: `255 - v` по каждому каналу;
- `blur`: box 5×5, границы clamp’ятся к краю изображения.

OpenMP распараллеливает внешний цикл по строкам. Вход любого поддерживаемого
формата декодируется в RGB8; выход всегда JPEG. Выход пишется во временный файл
в каталоге `output/`, получает права `0644` и атомарно переименовывается в
`{task_id}.jpg`, чтобы API не отдал частично записанный файл.

## Надёжность

- `prefetch_count = 1`, ручной `ack`;
- результат публикуется с `delivery_mode=persistent`, `content_type=application/json`,
  `message_id=task_id`, `timestamp=now`;
- порядок: обработать → publish → дождаться confirm → `ack`;
- если publish/confirm не удался — `nack(requeue=true)`, задача вернётся в
  очередь;
- если сообщение невалидно и из него нельзя достать `task_id` — `nack(false)`
  (poison, без бесконечного requeue);
- если сообщение невалидно, но `task_id` есть — публикуется `failed` и задача
  подтверждается;
- при потере соединения воркер переподключается с backoff 1 s → 30 s;
- `SIGTERM`/`SIGINT` завершают цикл, текущая задача не подтверждается, брокер
  вернёт её после закрытия канала.

## Тесты

```bash
docker build --target build -t apvs-worker-build:test worker

docker run --rm apvs-worker-build:test bash -c '
  cmake -S /src -B /src/build-tests -DAPVS_BUILD_TESTS=ON
  cmake --build /src/build-tests -j"$(nproc)"
  /src/build-tests/worker_tests
'
```

Или локально:

```bash
cmake -S worker -B worker/build-tests -DAPVS_BUILD_TESTS=ON
cmake --build worker/build-tests -j"$(nproc)"
ctest --test-dir worker/build-tests --output-on-failure
```

Покрыты: grayscale/invert/blur (включая clamp), парсинг фильтра, валидация
сообщения (неизвестный фильтр, path traversal, неверное расширение, битый
JSON), сериализация `done`/`failed`, UTF-8-обрезка ошибки.

## Замеры

Подробности и воспроизведение — в [`bench/README.md`](bench/README.md).
Итоговый прогон (100 изображений 1920×1080, grayscale, 3 прогона, медианы):

| workers | OMP_NUM_THREADS | median upload ms | median processing ms | median batch ms | median avg duration_ms | failed / total |
| ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| 1 | 1 | 7092 | 12268 | 19049 | 10.0 | 0 / 300 |
| 1 | 4 | 5883 | 12744 | 18627 | 7.35 | 0 / 300 |
| 3 | 4 | 6389 | 3602 | 9951 | 4.54 | 0 / 300 |

Изолированный OpenMP-бенчмарк: 6.44 ms/frame на 1 потоке, 3.00 ms/frame на 4
потоках, 7.22 ms/frame на 8 потоках. Поэтому в compose по умолчанию
`OMP_NUM_THREADS=4`.

## Интеграция

- Сервис `worker` добавляется только через `worker/compose.worker.yaml`.
- Общий том `data` уже создаётся и переводится на uid/gid 10001 сервисом
  `data-init`; воркер работает под тем же uid.
- Очереди объявляются durable; совпадают с теми, что создаёт API.
- Если нужно влить сервис в корневой `docker-compose.yml`, готовый фрагмент
  лежит в [`HANDOFF.md`](HANDOFF.md).
- В `.env` достаточно добавить строки из `worker/env.fragment`.

## Диагностика

| Симптом | Что проверить |
| --- | --- |
| `amqp_socket_open ... Connection refused` | RabbitMQ ещё не healthy; воркер сам переподключится |
| `invalid configuration: RABBITMQ_URL ...` | URL должен начинаться с `amqp://`, TLS не поддерживается |
| `Permission denied` при записи в `/data/output` | `data-init` должен был выполнить `chown 10001:10001 /data` |
| `error while loading shared libraries: librabbitmq.so.4` | в runtime-образе нет `librabbitmq4`; используйте штатный Dockerfile |
| Нет ускорения от `OMP_NUM_THREADS` | проверьте лимиты CPU у контейнера и что переменная попала в контейнер (`docker exec ... env`) |
| Задачи долго остаются `pending` | смотрите логи API-консьюмера `image_results`: на стенде он был главным узким местом |
