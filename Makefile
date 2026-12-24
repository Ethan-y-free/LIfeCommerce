APP := shop-go
GO ?= go

.PHONY: build run test test-race vet fmt tidy migrate docker-up docker-down

build:
	$(GO) build -o bin/$(APP) ./cmd/api

run:
	$(GO) run ./cmd/api

test:
	$(GO) test ./... -count=1

test-race:
	$(GO) test -race ./... -count=1

vet:
	$(GO) vet ./...

fmt:
	gofmt -w cmd internal pkg

tidy:
	$(GO) mod tidy

migrate:
	@for f in migrations/*.up.sql; do \
		echo "apply $$f"; \
		mysql -h127.0.0.1 -ushop -pshop shop_go < "$$f" || exit 1; \
	done

docker-up:
	docker compose up --build -d

docker-down:
	docker compose down
