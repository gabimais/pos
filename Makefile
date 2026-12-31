.PHONY: run build test test-race lint migrate backup

run:
	go run ./cmd/pos

build:
	mkdir -p bin
	go build -o bin/pos ./cmd/pos

test:
	go test ./...

test-race:
	go test -race ./...

lint:
	gofmt -l . | grep . && exit 1 || true
	go vet ./...

migrate:
	go run ./cmd/pos -db=data/meridian.db

backup:
	@mkdir -p data/backups
	@cp data/meridian.db "data/backups/meridian-$$(date +%Y%m%d-%H%M%S).db"
