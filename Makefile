.PHONY: test build

test:
	go vet ./...
	go test ./...

build:
	GOOS=linux GOARCH=arm64 CGO_ENABLED=0 go build -tags lambda.norpc -o dist/api/bootstrap ./cmd/api
