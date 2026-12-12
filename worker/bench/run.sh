#!/usr/bin/env bash
#
# Stage-3 benchmark for the C++ worker.
#
# Configurations (worker replicas x OMP_NUM_THREADS): 1x1, 1x4, 3x4.
# One warm-up run per configuration is discarded; each measured run uploads 100
# synthetic images with the grayscale filter. The reported numbers are the
# median over three runs of:
#   - batch wall time from upload start until the last task is terminal;
#   - average per-task duration_ms reported by the worker.
#
# Usage:
#   worker/bench/run.sh [--reset] [--files N] [--runs N]
#
# Requirements: docker (compose plugin), curl, python3. PIL is optional; without
# it the script falls back to copies of testdata/cat.jpg.

set -euo pipefail

BENCH_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT="$(cd "${BENCH_DIR}/../.." && pwd)"

BASE_COMPOSE="${ROOT}/docker-compose.yml"
WORKER_COMPOSE="${ROOT}/worker/compose.worker.yaml"
API_URL="${API_URL:-http://127.0.0.1:8080}"
FILES="${FILES:-100}"
RUNS="${RUNS:-3}"
FILTER="${FILTER:-grayscale}"
RESET=0

while (($# > 0)); do
  case "$1" in
    --reset) RESET=1 ;;
    --files) FILES="$2"; shift ;;
    --runs) RUNS="$2"; shift ;;
    *) echo "unknown argument: $1" >&2; exit 2 ;;
  esac
  shift
done

for tool in docker curl python3; do
  command -v "${tool}" >/dev/null 2>&1 || {
    echo "missing required tool: ${tool}" >&2
    exit 1
  }
done

STAMP="$(date -u +%Y%m%dT%H%M%SZ)"
RESULTS_DIR="${BENCH_DIR}/results/${STAMP}"
RAW_DIR="${RESULTS_DIR}/raw"
WORK_DIR="$(mktemp -d)"
LOG_FILE="${RESULTS_DIR}/bench.log"

mkdir -p "${RAW_DIR}"
printf 'config,workers,threads,run,upload_ms,processing_ms,elapsed_ms,total,done,failed,avg_duration_ms\n' \
  > "${RESULTS_DIR}/runs.csv"

cleanup() {
  rm -rf "${WORK_DIR}"
}
trap cleanup EXIT

compose() {
  docker compose -f "${BASE_COMPOSE}" -f "${WORKER_COMPOSE}" "$@"
}

log() {
  printf '%s\n' "$*" | tee -a "${LOG_FILE}"
}

wait_api() {
  local deadline=$((SECONDS + 120))
  while ((SECONDS < deadline)); do
    if curl -fsS --max-time 2 "${API_URL}/healthz" >/dev/null 2>&1; then
      return 0
    fi
    sleep 1
  done
  echo "API did not become healthy at ${API_URL}" >&2
  return 1
}

wait_workers() {
  local expected="$1"
  local deadline=$((SECONDS + 45))
  local body consumers
  while ((SECONDS < deadline)); do
    if body=$(curl -fsS --max-time 2 -u guest:guest \
      "http://127.0.0.1:15672/api/queues/%2F/image_tasks" 2>/dev/null); then
      consumers=$(python3 -c \
        'import sys,json; print(json.load(sys.stdin).get("consumers", 0))' \
        <<<"${body}")
      if ((consumers >= expected)); then
        return 0
      fi
    fi
    sleep 0.5
  done
  log "warning: management API did not report ${expected} consumers; continuing"
  sleep 3
}

upload_batch() {
  local -a form=(-F "filter=${FILTER}")
  local file
  for file in "${IMAGES_DIR}"/*.jpg; do
    form+=(-F "files=@${file}")
  done
  local response
  response=$(curl -fsS --max-time 300 -X POST "${form[@]}" \
    "${API_URL}/api/upload")
  python3 -c 'import sys,json; print(json.load(sys.stdin)["batch_id"])' \
    <<<"${response}"
}

wait_batch() {
  local batch_id="$1"
  local deadline=$((SECONDS + 900))
  local body status
  while ((SECONDS < deadline)); do
    if body=$(curl -fsS --max-time 10 \
      "${API_URL}/api/tasks?batch_id=${batch_id}&limit=5000" 2>/dev/null); then
      status=$(python3 -c \
        'import sys,json; d=json.load(sys.stdin); print("done" if all(t["status"] != "pending" for t in d) else "pending")' \
        <<<"${body}")
      if [[ "${status}" == "done" ]]; then
        printf '%s' "${body}" > "${WORK_DIR}/last_tasks.json"
        return 0
      fi
    fi
    sleep 0.3
  done
  return 1
}

batch_stats() {
  python3 -c '
import json, sys
tasks = json.load(open(sys.argv[1]))
durations = [t["duration_ms"] for t in tasks
             if t["status"] == "done" and t["duration_ms"] is not None]
failed = sum(1 for t in tasks if t["status"] == "failed")
pending = sum(1 for t in tasks if t["status"] == "pending")
average = sum(durations) / len(durations) if durations else 0.0
print(len(tasks), len(durations), failed, pending, f"{average:.3f}")
' "${WORK_DIR}/last_tasks.json"
}

run_once() {
  local label="$1"
  local workers="$2"
  local threads="$3"
  local tag="$4"

  local upload_start_ns upload_end_ns end_ns batch_id
  local upload_ms processing_ms elapsed_ms
  upload_start_ns=$(date +%s%N)
  batch_id=$(upload_batch)
  upload_end_ns=$(date +%s%N)
  if ! wait_batch "${batch_id}"; then
    echo "timed out waiting for batch ${batch_id}" >&2
    return 1
  fi
  end_ns=$(date +%s%N)
  upload_ms=$(((upload_end_ns - upload_start_ns) / 1000000))
  processing_ms=$(((end_ns - upload_end_ns) / 1000000))
  elapsed_ms=$(((end_ns - upload_start_ns) / 1000000))

  local total done failed pending average
  read -r total done failed pending average < <(batch_stats)

  if [[ "${tag}" != "warmup" ]]; then
    cp "${WORK_DIR}/last_tasks.json" \
      "${RAW_DIR}/${label}_run${tag}.json"
    printf '%s,%s,%s,%s,%s,%s,%s,%s,%s,%s,%s\n' \
      "${label}" "${workers}" "${threads}" "${tag}" "${upload_ms}" \
      "${processing_ms}" "${elapsed_ms}" "${total}" "${done}" "${failed}" \
      "${average}" >> "${RESULTS_DIR}/runs.csv"
  fi

  printf '  %-6s run=%-7s upload_ms=%-7s processing_ms=%-7s total_ms=%-7s done=%s failed=%s avg_duration_ms=%s\n' \
    "${label}" "${tag}" "${upload_ms}" "${processing_ms}" "${elapsed_ms}" \
    "${done}" "${failed}" "${average}" | tee -a "${LOG_FILE}"
}

run_config() {
  local workers="$1"
  local threads="$2"
  local label="${workers}x${threads}"

  log "=== config ${label}: workers=${workers}, OMP_NUM_THREADS=${threads} ==="
  OMP_NUM_THREADS="${threads}" compose up -d --no-deps --force-recreate \
    --scale "worker=${workers}" worker >/dev/null
  wait_workers "${workers}"

  run_once "${label}" "${workers}" "${threads}" warmup
  local run
  for run in $(seq 1 "${RUNS}"); do
    run_once "${label}" "${workers}" "${threads}" "${run}"
  done
}

echo "results: ${RESULTS_DIR}"
log "worker benchmark started files=${FILES} runs=${RUNS} filter=${FILTER}"

if ((RESET)); then
  log "resetting compose volumes (--reset)"
  compose down -v --remove-orphans >/dev/null
fi

log "building worker image"
compose build worker

log "starting RabbitMQ, data-init and API"
compose up -d --build rabbitmq data-init api
wait_api

IMAGES_DIR="${WORK_DIR}/images"
mkdir -p "${IMAGES_DIR}"
if python3 -c 'import PIL' >/dev/null 2>&1; then
  log "generating ${FILES} synthetic 1920x1080 JPEG images"
  python3 "${BENCH_DIR}/make_images.py" --output-dir "${IMAGES_DIR}" \
    --count "${FILES}" --width 1920 --height 1080
else
  log "PIL is unavailable; using ${FILES} copies of testdata/cat.jpg"
  for index in $(seq -w 0 $((FILES - 1))); do
    cp "${ROOT}/testdata/cat.jpg" "${IMAGES_DIR}/image_${index}.jpg"
  done
fi

log "global warm-up upload (discarded)"
OMP_NUM_THREADS=1 compose up -d --no-deps --force-recreate \
  --scale worker=1 worker >/dev/null
wait_workers 1
run_once global 1 1 warmup

run_config 1 1
run_config 1 4
run_config 3 4

python3 - "${RESULTS_DIR}/runs.csv" "${RESULTS_DIR}/summary.csv" \
  "${RESULTS_DIR}/summary.md" <<'PY'
import csv
import statistics
import sys

runs_path, summary_csv, summary_md = sys.argv[1:4]
rows = list(csv.DictReader(open(runs_path)))

groups = {}
for row in rows:
    key = (int(row["workers"]), int(row["threads"]))
    groups.setdefault(key, []).append(row)

summary = []
for (workers, threads), items in sorted(groups.items()):
    upload = statistics.median(int(row["upload_ms"]) for row in items)
    processing = statistics.median(int(row["processing_ms"]) for row in items)
    elapsed = statistics.median(int(row["elapsed_ms"]) for row in items)
    average = statistics.median(float(row["avg_duration_ms"]) for row in items)
    failed = sum(int(row["failed"]) for row in items)
    total = sum(int(row["total"]) for row in items)
    summary.append({
        "workers": workers,
        "threads": threads,
        "runs": len(items),
        "median_upload_ms": round(upload, 1),
        "median_processing_ms": round(processing, 1),
        "median_elapsed_ms": round(elapsed, 1),
        "median_avg_duration_ms": round(average, 3),
        "failed_tasks": failed,
        "total_tasks": total,
    })

with open(summary_csv, "w", newline="") as handle:
    writer = csv.DictWriter(handle, fieldnames=list(summary[0].keys()),
                            lineterminator="\n")
    writer.writeheader()
    writer.writerows(summary)

lines = [
    "# Worker benchmark",
    "",
    "Medians over measured runs (warm-up excluded).",
    "",
    "| workers | OMP_NUM_THREADS | runs | median upload ms | median processing ms | median batch ms | median avg duration_ms | failed / total |",
    "| ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |",
]
for row in summary:
    lines.append(
        "| {workers} | {threads} | {runs} | {median_upload_ms} | "
        "{median_processing_ms} | {median_elapsed_ms} | "
        "{median_avg_duration_ms} | {failed_tasks} / {total_tasks} |".format(**row)
    )
lines.append("")
open(summary_md, "w").write("\n".join(lines))
PY

log "summary:"
cat "${RESULTS_DIR}/summary.md" | tee -a "${LOG_FILE}"
log "CSV: ${RESULTS_DIR}/summary.csv"
