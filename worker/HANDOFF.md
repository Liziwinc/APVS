# Handoff: C++ worker (участник 2)

Ветка: `feat/cpp-worker`, база: `main` (`651d427`). В этой ветке добавлен
только каталог `worker/`; корневой `docker-compose.yml`, `.env.example` и код
участников 1/3 не изменялись.

## Что сделано

- C++17-воркер: consume `image_tasks` → фильтр → атомарная запись JPEG →
  publish `image_results` → publisher confirm → `ack`.
- Фильтры `grayscale`, `invert`, `blur` (box 5×5, clamp на границах) с OpenMP
  по строкам.
- Валидация сообщения и путей, защита от path traversal, UTF-8-safe обрезка
  ошибки до 1024 code points.
- `prefetch_count = 1`, persistent-результаты, `message_id = task_id`,
  reconnect с backoff, graceful shutdown по `SIGTERM`/`SIGINT`.
- Docker multi-stage, runtime под uid/gid 10001, совместим с `data-init`.
- Compose override (`worker/compose.worker.yaml`) без правок корневого файла.
- Юнит-тесты и два бенчмарка: end-to-end (`bench/run.sh`) и изолированный
  OpenMP (`bench/filter_bench.sh`).
- Результаты замеров в `worker/bench/results/`.

## Как забрать изменения

В каталоге `/home/lavrovdev/apvs/handoff/` лежат:

- `feat-cpp-worker.bundle` — вся ветка с историей;
- `*.patch` — те же коммиты в виде patch-файлов (`git am`);
- `worker-bench-*.tar.gz` — снимок `worker/bench/results/` (если нужен без git);
- `HANDOFF.md`, `README.md` — копии документации.

### Вариант А: bundle (рекомендуется)

```bash
git clone https://github.com/Liziwinc/APVS.git
cd APVS

git bundle verify /path/to/feat-cpp-worker.bundle
git fetch /path/to/feat-cpp-worker.bundle feat/cpp-worker:feat/cpp-worker
git checkout feat/cpp-worker
```

Если ветка уже есть локально:

```bash
git fetch /path/to/feat-cpp-worker.bundle feat/cpp-worker
git merge --ff-only FETCH_HEAD
```

### Вариант Б: patch

```bash
git checkout -b feat/cpp-worker main
git am /path/to/*.patch
```

### Вариант В: обычный push (если есть доступ)

```bash
git push origin feat/cpp-worker
```

## Как запустить

Корневой compose не меняется. Из корня репозитория:

```bash
# один воркер
docker compose -f docker-compose.yml -f worker/compose.worker.yaml \
  up --build rabbitmq data-init api worker

# три реплики
docker compose -f docker-compose.yml -f worker/compose.worker.yaml \
  up --build --scale worker=3 rabbitmq data-init api worker
```

Для настройки потоков добавьте в `.env` строки из `worker/env.fragment`:

```dotenv
OMP_NUM_THREADS=4
WORKER_LOG_LEVEL=info
```

`WORKER_ID` в compose задавать не нужно: по умолчанию используется hostname
контейнера, поэтому реплики различаются.

## Если нужно влить сервис в корневой compose

Добавьте в `docker-compose.yml` (рядом с `frontend`) сервис:

```yaml
  worker:
    build:
      context: ./worker
      dockerfile: Dockerfile
    restart: unless-stopped
    depends_on:
      rabbitmq:
        condition: service_healthy
      data-init:
        condition: service_completed_successfully
    environment:
      RABBITMQ_URL: ${RABBITMQ_URL:-amqp://guest:guest@rabbitmq:5672/}
      DATA_DIR: ${DATA_DIR:-/data}
      OMP_NUM_THREADS: ${OMP_NUM_THREADS:-4}
      LOG_LEVEL: ${WORKER_LOG_LEVEL:-info}
      WORKER_JPEG_QUALITY: ${WORKER_JPEG_QUALITY:-90}
      WORKER_CONSUME_TIMEOUT_MS: ${WORKER_CONSUME_TIMEOUT_MS:-1000}
      WORKER_CONFIRM_TIMEOUT_MS: ${WORKER_CONFIRM_TIMEOUT_MS:-30000}
    volumes:
      - data:/data
    read_only: true
    tmpfs:
      - /tmp
    cap_drop:
      - ALL
    security_opt:
      - no-new-privileges:true
    stop_grace_period: 20s
```

После этого можно обойтись одним файлом:

```bash
docker compose up --build --scale worker=3
```

## Проверка после применения

```bash
# 1. Юнит-тесты
docker build --target build -t apvs-worker-build:test worker
docker run --rm apvs-worker-build:test bash -c '
  cmake -S /src -B /src/build-tests -DAPVS_BUILD_TESTS=ON
  cmake --build /src/build-tests -j"$(nproc)"
  /src/build-tests/worker_tests
'

# 2. Стек и один воркер
docker compose -f docker-compose.yml -f worker/compose.worker.yaml \
  up -d --build --scale worker=1 rabbitmq data-init api worker
curl -fsS http://127.0.0.1:8080/healthz

# 3. Загрузка одного файла (field filter должен идти до files)
curl -fsS -X POST \
  -F 'filter=grayscale' \
  -F 'files=@testdata/cat.jpg' \
  http://127.0.0.1:8080/api/upload
# затем GET /api/tasks и GET /api/images/output/{task_id}

# 4. Масштабирование
docker compose -f docker-compose.yml -f worker/compose.worker.yaml \
  up -d --no-deps --scale worker=3 worker
docker ps --filter name=worker
```

Ожидаемо: все задачи переходят `pending` → `done`, файл
`/data/output/{task_id}.jpg` существует, `worker_id` у реплик разный.

## Результаты замеров

Итоговый прогон: 100 синтетических JPEG 1920×1080, grayscale, 3 измеряемых
прогона на конфигурацию, медианы. Стенд: shared Linux VM, 18 видимых CPU.

| workers | OMP_NUM_THREADS | median upload ms | median processing ms | median batch ms | median avg duration_ms | failed / total |
| ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| 1 | 1 | 7092 | 12268 | 19049 | 10.0 | 0 / 300 |
| 1 | 4 | 5883 | 12744 | 18627 | 7.35 | 0 / 300 |
| 3 | 4 | 6389 | 3602 | 9951 | 4.54 | 0 / 300 |

Изолированный OpenMP-бенчмарк (1920×1080 grayscale):

```text
OMP_NUM_THREADS=1  6.436 ms/frame
OMP_NUM_THREADS=2  3.055 ms/frame
OMP_NUM_THREADS=4  3.000 ms/frame
OMP_NUM_THREADS=8  7.224 ms/frame
```

Выводы:

- фильтр ускоряется примерно в 2.1× на 4 потоках; 8 потоков на этом стенде
  регрессируют, поэтому по умолчанию выбрано 4;
- три реплики сокращают фазу обработки с ~12.3 s до ~3.6 s (≈3.4×), а полное
  время пачки — с ~19.0 s до ~10.0 s (≈1.9×);
- дальнейший потолок — не воркер: загрузка/валидация/публикация задач и
  единственный консьюмер результатов в API. На стенде они доминируют.
- все 900 измеряемых задач завершились `done`, `failed` не было.

Подробности и воспроизведение: `worker/bench/README.md`,
`worker/bench/results/20261212T135222Z/`.

## Принятые решения и отклонения

- **rabbitmq-c вместо SimpleAmqpClient.** SimpleAmqpClient отсутствует в
  Debian/Ubuntu/Alpine; собираемая из исходников 2.5.1 не умеет publisher
  confirms, а контракт требует confirm до `ack`. `rabbitmq-c` есть в Debian
  bookworm и поддерживает confirms. Контракты API/фронтенда не затронуты.
- **Корневой compose не менялся.** Интеграция через
  `worker/compose.worker.yaml`; фрагмент для слияния приведён выше.
- **`OMP_NUM_THREADS` — переменная окружения.** Позволяет менять число потоков
  без пересборки образа; для замеров использовались 1 и 4.
- **`WORKER_ID` = hostname.** Соответствует ТЗ и даёт уникальные id репликам.

## Известные ограничения / что можно улучшить

- `amqps://` не поддерживается (TLS не требуется в текущем compose; при
  необходимости нужно добавить `amqp_ssl_socket_new` и CA).
- Один воркер обрабатывает одну задачу за раз (`prefetch_count=1` по ТЗ);
  масштабирование — репликами.
- Ошибки фильтра/файла терминальны: публикуется `failed`, повторной попытки
  нет. Это соответствует контракту (иначе задача крутилась бы вечно).
- Главное узкое место стенда — API: загрузка/валидация и последовательный
  консьюмер результатов. Участнику 1 имеет смысл рассмотреть батчевые
  обновления SQLite или параллельную обработку результатов, если нужен
  дальнейший рост.
- `bench/run.sh` генерирует синтетические изображения; для реалистичных
  замеров можно подменить их своим набором (см. `bench/README.md`).

## Контакты

Вопросы по воркеру: участник 2. Контракты и API: участник 1 (`AGENTS.md`,
`ARCHITECTURE.md`).
