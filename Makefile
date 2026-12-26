.PHONY: all build install-desktop test test-e2e clean

all: build

# Pure Go build (CGO_ENABLED=0); Ebitengine loads Linux display libs at runtime via purego.
build:
	@mkdir -p bin
	CGO_ENABLED=0 go build -o bin/p2p ./cmd/p2p
	@echo "Built bin/p2p"

# Install binary, Linux desktop entry, and icons so app launchers show and run p2p.
install-desktop: build
	@if [ -e /etc/NIXOS ] && command -v nix >/dev/null 2>&1; then \
		libs="$$(nix develop -c printenv LD_LIBRARY_PATH)"; \
		if [ -z "$$libs" ]; then echo "error: failed to resolve LD_LIBRARY_PATH from nix develop" >&2; exit 1; fi; \
		install -Dm755 bin/p2p "$(HOME)/.local/lib/p2p/p2p"; \
		mkdir -p "$(HOME)/.local/bin"; \
		printf '#!/bin/sh\nLD_LIBRARY_PATH="%s$${LD_LIBRARY_PATH:+:$$LD_LIBRARY_PATH}" exec "%s/.local/lib/p2p/p2p" "$$@"\n' "$$libs" "$(HOME)" > "$(HOME)/.local/bin/p2p"; \
		chmod 755 "$(HOME)/.local/bin/p2p"; \
	else \
		rm -rf "$(HOME)/.local/lib/p2p"; \
		install -Dm755 bin/p2p "$(HOME)/.local/bin/p2p"; \
	fi
	install -Dm644 internal/gui/assets/icon_16.png "$(HOME)/.local/share/icons/hicolor/16x16/apps/p2p.png"
	install -Dm644 internal/gui/assets/icon_32.png "$(HOME)/.local/share/icons/hicolor/32x32/apps/p2p.png"
	install -Dm644 internal/gui/assets/icon_64.png "$(HOME)/.local/share/icons/hicolor/64x64/apps/p2p.png"
	install -Dm644 docs/assets/icon.png "$(HOME)/.local/share/icons/hicolor/256x256/apps/p2p.png"
	@mkdir -p "$(HOME)/.local/share/applications"
	@escaped="$$(printf '%s' "$(HOME)" | sed 's/[\\&|]/\\&/g')"; \
	sed "s|^Exec=p2p$$|Exec=$$escaped/.local/bin/p2p|" packaging/p2p.desktop > "$(HOME)/.local/share/applications/p2p.desktop"
	@command -v update-desktop-database >/dev/null 2>&1 && update-desktop-database "$(HOME)/.local/share/applications" || true
	@command -v gtk-update-icon-cache >/dev/null 2>&1 && gtk-update-icon-cache -f -t "$(HOME)/.local/share/icons/hicolor" || true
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
