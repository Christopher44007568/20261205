.PHONY: test golden build server fmt vet

test:
	go test ./...

golden:
	go test ./internal/golden -update

fmt:
	gofmt -w .

vet:
	go vet ./...

build:
	go build -o bin/server ./cmd/server

server: build
	./bin/server -addr 127.0.0.1:8080 -web ../web
