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
*(You can also run `gcc` inside `nix develop` when running `go test -race`.)*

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

## Verification & Tests

```bash
make test
```
or directly:
```bash
go test -v -race -count=1 ./internal/...
```
All test suites should complete with `PASS`.
