.PHONY: all build install-desktop test test-e2e clean

all: build

# Pure Go build (CGO_ENABLED=0); Ebitengine loads Linux display libs at runtime via purego.
build:
	@mkdir -p bin
	CGO_ENABLED=0 go build -o bin/p2p ./cmd/p2p
	@echo "Built bin/p2p"

# Install Linux desktop entry and icons so app launchers show the p2p icon.
install-desktop:
	install -Dm644 internal/gui/assets/icon_16.png $(HOME)/.local/share/icons/hicolor/16x16/apps/p2p.png
	install -Dm644 internal/gui/assets/icon_32.png $(HOME)/.local/share/icons/hicolor/32x32/apps/p2p.png
	install -Dm644 internal/gui/assets/icon_64.png $(HOME)/.local/share/icons/hicolor/64x64/apps/p2p.png
	install -Dm644 docs/assets/icon.png $(HOME)/.local/share/icons/hicolor/256x256/apps/p2p.png
	install -Dm644 packaging/p2p.desktop $(HOME)/.local/share/applications/p2p.desktop
	@echo "Installed p2p desktop entry and icons to ~/.local/share/"

test:
	go test -v ./internal/...
	@echo "All unit tests passed"

test-e2e:
	go test -v ./test/e2e/...
	@echo "All E2E integration tests passed"

clean:
	rm -rf bin
	@echo "Cleaned bin"
