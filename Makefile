.PHONY: build run test vet fmt

build:
	go build -o bin/inboxd ./cmd/inboxd

run:
	go run ./cmd/inboxd -data ./data -web ./web -addr :8080

test:
	go test -race -count=1 ./...

vet:
	go vet ./...

fmt:
	gofmt -w cmd internal
