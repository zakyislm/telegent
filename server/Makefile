.PHONY: build run migrate test vet tidy

build:
	go build ./...

run:
	go run ./cmd/telegent

migrate:
	go run ./cmd/migrate

test:
	go test -v -race ./...

vet:
	go vet ./...

tidy:
	go mod tidy
