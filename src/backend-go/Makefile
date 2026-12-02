.PHONY: build run test vet fmt parity docker-build generate-model generate-service generate-handler

# Build the binary into bin/
build:
	go build -o bin/backend-go .

# Run against the repo-root .env.be (same settings as the Python backend)
run:
	go run .

# Unit tests (no database needed)
test:
	go test ./...

vet:
	go vet ./... && go vet -tags parity ./tests/parity

fmt:
	gofmt -w .

# Compare every route with the Python backend on a throwaway database
# (needs Docker and the Python API image; see tests/parity/run.sh)
parity:
	tests/parity/run.sh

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
