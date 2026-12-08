.PHONY: all build test test-e2e clean

all: build

# CGO is required: the GUI (Fyne) links against system OpenGL/X11/Wayland.
build:
	@mkdir -p bin
	CGO_ENABLED=1 go build -o bin/p2p ./cmd/p2p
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
