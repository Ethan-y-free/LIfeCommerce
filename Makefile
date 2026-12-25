APP := shop-go
GO ?= go

.PHONY: build run test test-race vet fmt tidy migrate seed web-build docker-up docker-down docker-seed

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

seed:
	$(GO) run ./cmd/seed

web-build:
	cd web && npm ci && npm run build

docker-up:
	docker compose up --build -d

docker-seed:
	docker compose exec app /app/seed

docker-down:
	docker compose down
