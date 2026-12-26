# Building & Installation

`p2p` is a single Go binary covering both the headless CLI and the native GUI. The GUI is built with [Fyne](https://fyne.io), which requires **CGO** and a few system libraries — this is no longer a zero-CGO, trivially cross-compiled binary.

---

## Prerequisites

- **Go 1.26** or newer: https://go.dev/dl/
- Git
- A C compiler (CGO is required)
- Platform GUI dependencies:

| Platform | Needed |
|---|---|
| Linux | OpenGL, X11 or Wayland dev libraries, `pkg-config` |
| macOS | Xcode command line tools (`xcode-select --install`) |
| Windows | a C compiler, e.g. via MSYS2 or TDM-GCC |

On NixOS, these aren't present in a default shell. Use the repo's `flake.nix`:
```bash
nix develop -c make build
```
or with `nix-shell`:
```bash
nix-shell -p libGL pkg-config wayland libxkbcommon libx11 libxcursor libxrandr libxinerama libxi libxext libxxf86vm --run 'make build'
```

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
CGO_ENABLED=1 go build -o bin/p2p ./cmd/p2p
```

### Cross-compiling

Cross-compiling a CGO binary (unlike the old pure-Go build) needs a matching C toolchain and GUI libraries for the *target* platform, not just `GOOS`/`GOARCH` env vars — there's no one-liner that reliably produces a working cross-compiled GUI binary from a single host. Build natively on each target platform, or use that platform's own toolchain in CI.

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
