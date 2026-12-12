#!/usr/bin/env bash
#
# Isolated OpenMP scaling check for the grayscale filter.
# Builds the worker source in the same Debian bookworm toolchain used by the
# image, then runs the benchmark with 1, 2, 4 and 8 threads.

set -euo pipefail

BENCH_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
WORKER_DIR="$(cd "${BENCH_DIR}/.." && pwd)"
IMAGE="${IMAGE:-apvs-worker-build:test}"

docker build --target build -t "${IMAGE}" "${WORKER_DIR}" >/dev/null

docker run --rm -v "${WORKER_DIR}:/worker:ro" -w /worker "${IMAGE}" bash -c '
set -e
g++ -O3 -fopenmp -std=c++17 -Isrc bench/filter_bench.cpp src/filters.cpp \
  -o /tmp/filter_bench
for threads in 1 2 4 8; do
  OMP_NUM_THREADS="${threads}" /tmp/filter_bench
done
'
