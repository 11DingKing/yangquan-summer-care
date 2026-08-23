.PHONY: build test race vet run

build:
	GOTOOLCHAIN=local go build ./...

test:
	GOTOOLCHAIN=local go test ./... -count=1

race:
	GOTOOLCHAIN=local go test -race ./... -count=1

vet:
	GOTOOLCHAIN=local go vet ./...

run:
	GOTOOLCHAIN=local go run ./cmd/server
