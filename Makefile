.PHONY: all build test test-e2e clean

all: build

# Pure Go build (CGO_ENABLED=0); Ebitengine loads Linux display libs at runtime via purego.
build:
	@mkdir -p bin
	CGO_ENABLED=0 go build -o bin/p2p ./cmd/p2p
	@echo "Built bin/p2p"

test:
	go test -v ./internal/...
	@echo "All unit tests passed"

test-e2e:
	go test -v ./test/e2e/...
	@echo "All E2E integration tests passed"

clean:
	rm -rf bin
	@echo "Cleaned bin"
