.PHONY: test test-with-db build

test:
	go vet ./...
	go test ./...

dynamodb_local_image := amazon/dynamodb-local:3.3.2@sha256:6ada631ec7aa5fc83446855eb17233e3dad184fec47477e8140c6c569cfe0c86
dynamodb_local_endpoint := http://127.0.0.1:8000

test-with-db:
	docker run --rm --detach --name nothing-dynamodb-local --publish 127.0.0.1:8000:8000 $(dynamodb_local_image)
	for i in $$(seq 50); do curl --silent --output /dev/null $(dynamodb_local_endpoint) && break; sleep 0.2; done
	DYNAMODB_LOCAL_ENDPOINT=$(dynamodb_local_endpoint) $(MAKE) test; status=$$?; docker stop nothing-dynamodb-local; exit $$status

build_lambda := GOOS=linux GOARCH=arm64 CGO_ENABLED=0 go build -trimpath -buildvcs=false -tags lambda.norpc

build:
	$(build_lambda) -o dist/api/bootstrap ./cmd/api
	$(build_lambda) -o dist/authorizer/bootstrap ./cmd/authorizer
	$(build_lambda) -o dist/webhook/bootstrap ./cmd/webhook
	$(build_lambda) -o dist/worker/bootstrap ./cmd/worker
