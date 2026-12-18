.PHONY: build test run
build:
	npm --prefix ui ci
	npm --prefix ui run build
	go build -o scopegaurd ./cmd/server
test: build
	go vet ./...
	go test -race -cover ./...
	npm --prefix ui test
run: build
	./scopegaurd
