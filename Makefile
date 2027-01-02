.PHONY: test build

test:
	go vet ./...
	go test ./...

build_lambda := GOOS=linux GOARCH=arm64 CGO_ENABLED=0 go build -trimpath -buildvcs=false -tags lambda.norpc

build:
	$(build_lambda) -o dist/api/bootstrap ./cmd/api
	$(build_lambda) -o dist/authorizer/bootstrap ./cmd/authorizer
	$(build_lambda) -o dist/webhook/bootstrap ./cmd/webhook
