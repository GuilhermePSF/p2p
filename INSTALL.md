# Building & Installation

`p2p` is a single Go binary covering both the headless CLI and the native pixel-art GUI. The GUI is built with [Ebitengine](https://ebitengine.org) (`purego` on Linux/macOS/Windows), so `make build` compiles cleanly with `CGO_ENABLED=0` and no C compiler or dev headers.

---

## Prerequisites

- **Go 1.26** or newer: https://go.dev/dl/
- Git
- Runtime libraries for the **GUI** on Linux (headless CLI needs none): OpenGL, X11, and optional PulseAudio/PipeWire (pure-Go client).

On NixOS, use the repo's `flake.nix` so `LD_LIBRARY_PATH` includes those runtime libraries:
```bash
nix develop -c make build
nix develop -c ./bin/p2p
```
*(Running `go test -race` requires `gcc`, which `nix develop` provides.)*

---

## Build from Source

### 1. Clone the repository
```bash
git clone https://github.com/GuilhermePSF/p2p.git
cd p2p
```

### 2. Build for the current platform
```bash
make build
```
or directly:
```bash
CGO_ENABLED=0 go build -o bin/p2p ./cmd/p2p
```

### Cross-compiling

Because the build uses `CGO_ENABLED=0`, standard `GOOS`/`GOARCH` cross-compilation produces binaries cleanly without a target C toolchain. On Linux, the target machine still needs standard OpenGL/X11 shared libraries at runtime to open the GUI window.

---

### 3. Optional Linux desktop launcher & icon
```bash
make install-desktop
```
Installs `p2p` to `~/.local/bin/p2p` (with a NixOS `LD_LIBRARY_PATH` wrapper on NixOS), the icons to `~/.local/share/icons/hicolor/`, and `p2p.desktop` to `~/.local/share/applications/`.

---

## Verification & Tests

```bash
make test
make test-e2e
```
or with the race detector enabled (matches CI):
```bash
go test -v -race -count=1 ./internal/... ./test/e2e/...
```
All test suites should complete with `PASS`.
