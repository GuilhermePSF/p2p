# playp2p

> High-performance peer-to-peer game tunnel bridge in pure Go and Pion WebRTC v4.
> Direct UDP hole punching for Minecraft, Terraria, and TCP game servers.
> Zero relays. Zero central servers. Zero VPN drivers. Zero admin privileges.

---

## Architecture & Features

- **Decentralized BitTorrent DHT Signaling (BEP 44)**:
  - Generate clean 6-character room codes (e.g. `CRAFT-89`).
  - Zero copy-pasting of long tokens. Rendezvous happens entirely over the distributed BitTorrent Mainline DHT.
  - Manual air-gapped Base64 tokens (`P2P-OFFER-...` and `P2P-ANSWER-...`) remain available as an offline fallback.
- **Direct P2P UDP Hole Punching**:
  - Uses public STUN servers solely for NAT candidate discovery.
  - Zero game traffic flows through any proxy or relay. Data travels strictly along the direct peer-to-peer path.
- **Optimized Network Pipeline**:
  - `TCP_NODELAY` enabled on all endpoints to eliminate Nagle's algorithm latency buffering.
  - Zero-allocation `sync.Pool` buffer pooling for 32 KB chunk streaming.
  - Dynamic WebRTC DataChannel multiplexing (concurrent server pings and player connections).
  - Real-time RTT / ping measurements over heartbeat channels.
- **Multiple Interfaces**:
  - **Desktop Web GUI**: Minimalist brutalist interface with JetBrains Mono monospace typography. Opens system default browser without extra dependencies.
  - **Interactive TUI**: Charmbracelet Bubbletea terminal interface (`--tui`).
  - **Headless CLI**: Command-line mode with automated DHT handshake or interactive stdin prompts (`--headless`).

---

## Building & Installation

```bash
# Build for current OS (Linux)
go build -o bin/playp2p ./cmd/playp2p

# Cross-compile for Windows (.exe)
GOOS=windows GOARCH=amd64 go build -o bin/playp2p.exe ./cmd/playp2p

# Cross-compile for macOS (ARM64)
GOOS=darwin GOARCH=arm64 go build -o bin/playp2p-mac ./cmd/playp2p
```

---

## Usage

### 1. Web GUI (Default)
```bash
./bin/playp2p
```
Starts local server on `http://127.0.0.1:38241` and opens your default browser.
Use `--no-browser` to start the server without launching a browser window.

#### Room Code Mode (BitTorrent DHT - Recommended):
- **Host**: Enter your game port (default `25565`) and click **"Create Room"**. Share the 6-character room code (e.g. `MINE-42`) with your friend.
- **Player**: Enter the host's room code and click **"Join Room"**. Open your game client and connect to `127.0.0.1:25565`.

#### Manual Token Mode (Air-Gapped):
- Switch to **"Manual Token"** to manually exchange zlib-compressed Base64 tokens.

---

### 2. Terminal UI (TUI)
```bash
./bin/playp2p --tui
```
Interactive terminal interface:
- `[1]` DHT Host (Automated room code over BitTorrent DHT)
- `[2]` DHT Join (Connect with room code)
- `[3]` Manual Host (Air-gapped invite token)
- `[4]` Manual Join (Air-gapped invite token)
- `[c]` or `[ctrl+y]` Copy room code / token
- `[esc]` Blur input or return to menu
- `[q]` Quit

---

### 3. Headless CLI
```bash
# Host with automated BitTorrent DHT room:
./bin/playp2p --headless --host --game-port 25565 --room CRAFT-89

# Join with room code:
./bin/playp2p --headless --join --local-port 25565 --room CRAFT-89

# Manual air-gapped tokens:
./bin/playp2p --headless --host --game-port 25565
./bin/playp2p --headless --join --local-port 25565 --offer "P2P-OFFER-..."
```

---

## Verification & Tests

Run automated unit and integration tests with race detection:
```bash
go test -v -race -count=1 ./...
```
