.PHONY: test build deploy demo

test:
	go test ./...

build:
	CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath -o dist/bootstrap ./cmd/api

deploy:
	./scripts/deploy.sh

# The app with some weeks of made-up training. Nothing is saved.
demo:
	STORE=memory DEMO=1 go run ./cmd/api
