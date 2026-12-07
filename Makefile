.PHONY: run build test test-race test-integration vet vet-integration fmt fmt-check check compose-config compose-build compose-up compose-down compose-reset

BINARY := bin/apvs

run:
	go run ./cmd/api

build:
	CGO_ENABLED=0 go build -trimpath -o $(BINARY) ./cmd/api

test:
	go test ./...

test-race:
	go test -race ./...

test-integration:
	RABBITMQ_URL=$${RABBITMQ_URL:-amqp://guest:guest@localhost:5672/} \
		go test -tags integration ./internal/broker/rabbitmq -count=1

vet:
	go vet ./...

vet-integration:
	go vet -tags integration ./...

fmt:
	gofmt -w .

fmt-check:
	@files="$$(gofmt -l .)"; if [ -n "$$files" ]; then echo "gofmt needed:"; echo "$$files"; exit 1; fi

check: fmt-check vet vet-integration test test-race compose-config

compose-config:
	docker compose config -q

compose-build:
	docker compose build

compose-up:
	docker compose up --build

# Keeps named volumes: the SQLite database and processed images survive.
compose-down:
	docker compose down

# Destructive: wipes data and rabbitmq_data. Requires explicit confirmation.
compose-reset:
	@printf 'This deletes the data and rabbitmq_data volumes. Type "yes": '; \
		read answer; [ "$$answer" = "yes" ] || { echo "aborted"; exit 1; }
	docker compose down -v
