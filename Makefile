.PHONY: all build install-desktop test test-e2e clean

all: build

# Pure Go build (CGO_ENABLED=0); Ebitengine loads Linux display libs at runtime via purego.
build:
	@mkdir -p bin
	CGO_ENABLED=0 go build -o bin/p2p ./cmd/p2p
	@echo "Built bin/p2p"

# Install binary, Linux desktop entry, and icons so app launchers show and run p2p.
install-desktop: build
	install -Dm755 bin/p2p $(HOME)/.local/bin/p2p
	install -Dm644 internal/gui/assets/icon_16.png $(HOME)/.local/share/icons/hicolor/16x16/apps/p2p.png
	install -Dm644 internal/gui/assets/icon_32.png $(HOME)/.local/share/icons/hicolor/32x32/apps/p2p.png
	install -Dm644 internal/gui/assets/icon_64.png $(HOME)/.local/share/icons/hicolor/64x64/apps/p2p.png
	install -Dm644 docs/assets/icon.png $(HOME)/.local/share/icons/hicolor/256x256/apps/p2p.png
	@mkdir -p $(HOME)/.local/share/applications
	@exec_cmd="$(HOME)/.local/bin/p2p"; \
	if [ -n "$$LD_LIBRARY_PATH" ]; then \
		exec_cmd="env LD_LIBRARY_PATH=$$LD_LIBRARY_PATH $$exec_cmd"; \
	elif [ -e /etc/NIXOS ] && command -v nix >/dev/null 2>&1; then \
		libs="$$(nix develop -c printenv LD_LIBRARY_PATH 2>/dev/null || true)"; \
		if [ -n "$$libs" ]; then exec_cmd="env LD_LIBRARY_PATH=$$libs $$exec_cmd"; fi; \
	fi; \
	sed "s|^Exec=p2p$$|Exec=$$exec_cmd|" packaging/p2p.desktop > $(HOME)/.local/share/applications/p2p.desktop
	@command -v update-desktop-database >/dev/null 2>&1 && update-desktop-database $(HOME)/.local/share/applications || true
	@echo "Installed p2p binary, desktop entry, and icons to $(HOME)/.local/"

test:
	go test -v ./internal/...
	@echo "All unit tests passed"

test-e2e:
	go test -v ./test/e2e/...
	@echo "All E2E integration tests passed"

clean:
	rm -rf bin
	@echo "Cleaned bin"
