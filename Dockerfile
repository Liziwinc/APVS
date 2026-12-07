# syntax=docker/dockerfile:1

# ---- build stage ----
FROM golang:1.27-alpine AS build

WORKDIR /src

# Keep dependency download in its own layer so source edits do not re-download.
COPY go.mod go.sum ./
RUN go mod download

COPY . .

RUN CGO_ENABLED=0 GOOS=linux go build \
    -trimpath \
    -buildvcs=false \
    -ldflags="-s -w" \
    -o /out/apvs \
    ./cmd/api

# ---- runtime stage ----
FROM alpine:3.22

RUN apk add --no-cache ca-certificates \
    && addgroup -S -g 10001 app \
    && adduser -S -D -H -u 10001 -G app app \
    && mkdir -p /data \
    && chown -R app:app /data

COPY --from=build /out/apvs /usr/local/bin/apvs

WORKDIR /app
USER app:app

# Runtime defaults live in internal/config; compose (or `docker run -e`) supplies
# absolute paths. Keeping them out of the image avoids three sources of truth.

EXPOSE 8080

ENTRYPOINT ["/usr/local/bin/apvs"]
