.PHONY: build run test vet fmt docker-build generate-model generate-service generate-handler

# Build the binary into bin/
build:
	go build -o bin/backend-go .

# Run against the repo-root .env.be
run:
	go run .

# Unit tests (no database needed)
test:
	go test ./...

vet:
	go vet ./...

fmt:
	gofmt -w .

docker-build:
	docker build -t ai-learning-platform-api-go:dev .

# Scaffolding (requires the hexa-go CLI on your PATH). The generated code
# needs adapting: see README "Adding a route".
generate-model:
	hexa-go add model $(MODEL) $(ARGS)

generate-service:
	hexa-go add service $(SERVICE)

generate-handler:
	hexa-go add handler $(HANDLER)
