# Building & Installation

`playp2p` is written in pure Go without any CGO dependencies (`CGO_ENABLED=0`). It compiles into a single, static portable executable with no external runtime libraries required.

---

## Prerequisites

- **Go 1.23** or newer: [https://go.dev/dl/](https://go.dev/dl/)
- Git

---

## Build from Source

### 1. Clone the Repository
```bash
git clone https://github.com/GuilhermePSF/player2p.git
cd player2p
```

### 2. Build for Current Platform (Linux / macOS)
```bash
go build -o bin/playp2p ./cmd/playp2p
```

### 3. Cross-Compile for Windows (.exe)
```bash
GOOS=windows GOARCH=amd64 go build -o bin/playp2p.exe ./cmd/playp2p
```

### 4. Cross-Compile for macOS (Apple Silicon / ARM64)
```bash
GOOS=darwin GOARCH=arm64 go build -o bin/playp2p-mac ./cmd/playp2p
```

---

## Verification & Tests

Run unit, DHT, WebRTC, and end-to-end integration tests using the Go race detector:

```bash
go test -v -race -count=1 ./...
```

All test suites should complete with `PASS`.
