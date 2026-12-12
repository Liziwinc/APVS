# syntax=docker/dockerfile:1

# ---- build stage ----
FROM debian:bookworm-slim AS build

RUN apt-get update && apt-get install -y --no-install-recommends \
      build-essential \
      cmake \
      pkg-config \
      librabbitmq-dev \
    && rm -rf /var/lib/apt/lists/*

WORKDIR /src

COPY CMakeLists.txt ./
COPY src ./src
COPY third_party ./third_party
COPY tests ./tests

RUN cmake -S . -B build -DCMAKE_BUILD_TYPE=Release \
    && cmake --build build -j"$(nproc)"

# ---- runtime stage ----
FROM debian:bookworm-slim AS runtime

# librabbitmq4 is needed at runtime; libgomp1 provides the OpenMP runtime and
# libstdc++6 the C++ runtime. The worker runs as uid 10001 so it matches the
# owner of the shared data volume set by the compose data-init service.
RUN apt-get update && apt-get install -y --no-install-recommends \
      librabbitmq4 \
      libgomp1 \
      libstdc++6 \
      ca-certificates \
    && rm -rf /var/lib/apt/lists/* \
    && groupadd -g 10001 app \
    && useradd -u 10001 -g app -M -s /usr/sbin/nologin app

COPY --from=build /src/build/apvs-worker /usr/local/bin/apvs-worker

WORKDIR /app
USER 10001:10001

ENTRYPOINT ["/usr/local/bin/apvs-worker"]
