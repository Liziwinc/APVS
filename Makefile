.PHONY: run build test test-race test-integration vet fmt fmt-check check compose-config compose-build compose-up compose-down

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

fmt:
	gofmt -w .

fmt-check:
	@files="$$(gofmt -l .)"; if [ -n "$$files" ]; then echo "gofmt needed:"; echo "$$files"; exit 1; fi

check: fmt-check vet test

compose-config:
	docker compose config

compose-build:
	docker compose build

compose-up:
	docker compose up --build

compose-down:
	docker compose down -v
