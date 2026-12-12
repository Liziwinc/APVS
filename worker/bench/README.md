# Benchmarks (C++ worker)

Two measurements live here:

1. `run.sh` — end-to-end batch benchmark through the real API, RabbitMQ and
   worker replicas. This is the stage-3 deliverable.
2. `filter_bench.sh` — isolated OpenMP scaling check for the grayscale filter.
   It removes RabbitMQ, upload and API latency so the effect of
   `OMP_NUM_THREADS` is visible on its own.

## End-to-end benchmark

### How to run

```bash
# from the repository root
FILES=100 RUNS=3 ./worker/bench/run.sh

# wipe the compose volumes first (fresh RabbitMQ and /data)
./worker/bench/run.sh --reset

# override the defaults
FILES=200 RUNS=5 FILTER=blur ./worker/bench/run.sh
```

Requirements: `docker` with the compose plugin, `curl`, `python3`. PIL is
optional: when it is missing the script uses copies of `testdata/cat.jpg`
instead of generating synthetic 1920x1080 images.

The script does not edit `docker-compose.yml`; it layers
`worker/compose.worker.yaml` on top of it. It starts only `rabbitmq`,
`data-init`, `api` and `worker`, so the frontend is not required.

### What is measured

For each configuration (worker replicas × `OMP_NUM_THREADS`):

- `upload_ms` — from the start of `POST /api/upload` until the API returns;
  includes multipart transfer, image validation, writing files, SQLite inserts
  and publishing 100 tasks with publisher confirms;
- `processing_ms` — from the upload response until every task is `done` or
  `failed` according to `GET /api/tasks`;
- `elapsed_ms` — `upload_ms + processing_ms` (the user-visible batch time);
- `avg_duration_ms` — average of the worker-reported `duration_ms` values,
  i.e. only the filter stage, without file reads/writes or result publication.

One global warm-up upload and one warm-up upload per configuration are
discarded. Three measured runs per configuration are reduced to medians.
The configurations are `1x1`, `1x4`, `3x4`.

### Output

```text
worker/bench/results/<UTC timestamp>/
├── bench.log          # console log of the whole run
├── raw/               # task snapshots for every measured run
├── runs.csv           # one row per measured run
├── summary.csv        # medians per configuration
└── summary.md         # the same table as Markdown
```

## Final measured run — 2026-12-12T13:52:22Z

Environment: shared Linux VM, 18 visible CPUs, RabbitMQ
`4-management-alpine`, data volume on the local Docker filesystem, 100
synthetic 1920x1080 JPEGs per batch, grayscale filter.

| workers | OMP_NUM_THREADS | runs | median upload ms | median processing ms | median batch ms | median avg duration_ms | failed / total |
| ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| 1 | 1 | 3 | 7092 | 12268 | 19049 | 10.0 | 0 / 300 |
| 1 | 4 | 3 | 5883 | 12744 | 18627 | 7.35 | 0 / 300 |
| 3 | 4 | 3 | 6389 | 3602 | 9951 | 4.54 | 0 / 300 |

Raw data: `results/20261212T135222Z/`.

### Interpretation and caveats

- The upload/validation/publish phase takes roughly 6–7 s and is not
  parallelised by worker replicas. It therefore dominates the user-visible
  batch time.
- The processing phase drops from ~12.3 s with one single-threaded worker to
  ~3.6 s with three four-threaded workers (about 3.4×). Total batch time drops
  from ~19.0 s to ~10.0 s (about 1.9×).
- `1x4` does not improve the processing phase in this setup even though the
  average filter time falls from 10.0 to 7.35 ms. At this point the bottleneck
  is the single API result consumer and the upload phase, not the C++ filter.
  The worker is not the limiting component.
- All 900 measured tasks finished `done`; there were no `failed` tasks and no
  requeues observed.
- The host is shared, so run-to-run variance is noticeable (for example the
  `1x4` processing window varied from 7.6 s to 14.2 s). Medians are reported
  instead of single runs; see `runs.csv` for the spread.

## Isolated OpenMP benchmark

```bash
./worker/bench/filter_bench.sh
```

The script builds the same Debian bookworm toolchain as the worker image and
runs 50 grayscale iterations on a 1920x1080 RGB buffer. It does not use
RabbitMQ, files or the API.

Final run (`results/filter_microbench.txt`):

```text
OMP_NUM_THREADS=1  6.436 ms/frame
OMP_NUM_THREADS=2  3.055 ms/frame
OMP_NUM_THREADS=4  3.000 ms/frame
OMP_NUM_THREADS=8  7.224 ms/frame
```

Four threads give about a 2.1× speed-up over one thread on this host. Eight
threads regress because of OpenMP scheduling overhead and memory bandwidth, so
`OMP_NUM_THREADS=4` is the recommended default for the compose service.

## Cleanup

The benchmark leaves RabbitMQ and the `data` volume running:

```bash
docker compose -f docker-compose.yml -f worker/compose.worker.yaml down -v
```
