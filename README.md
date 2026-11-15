# playp2p

> High-performance, decentralized peer-to-peer game tunnel bridge in pure Go.
> Direct UDP hole punching for Minecraft, Terraria, and TCP game servers.
> Zero relays. Zero central servers. Zero VPN drivers. Zero admin rights.

---

## What is playp2p?

`playp2p` creates a direct, encrypted WebRTC tunnel between two computers over the internet—bypassing NAT firewalls without port forwarding, Hamachi, or third-party relay servers.

Signaling is fully decentralized: instead of a central rendezvous server, `playp2p` announces and exchanges connection offers directly over the public **BitTorrent DHT (BEP 44)** using short, human-readable 6-character room codes (e.g. `MINE-42`), encrypted with **AES-256-GCM**.

---

## Disclaimer & Security Notice

> **Personal Pet Project**: This application was built as an educational pet project to explore computer networking, distributed hash tables, and Go.
>
> While game data is encrypted end-to-end via WebRTC (DTLS/SCTP) and DHT signaling payloads are protected with AES-256-GCM, **inherent security risks exist when exposing local ports across peer-to-peer tunnels**. I am neither a professional security auditor nor an expert in network exploitation, and I cannot guarantee that this application is 100% safe or bug-free. Use it at your own discretion.
>
> On the other hand, **I warmly welcome and encourage anyone to audit the codebase, find vulnerabilities, and help improve it**. If you discover a problem or want to build new features, please check our [CONTRIBUTING.md](CONTRIBUTING.md).

---

## Features

- **Decentralized Signaling**: Rooms announce over the global BitTorrent DHT (BEP 44). No account, API key, or central server required.
- **Direct UDP Hole Punching**: STUN is used only to discover public NAT endpoints. Once connected, 100% of game traffic flows directly peer-to-peer.
- **Zero-Allocation Buffer Pools**: Leverages Go `sync.Pool` for 32 KB chunk streaming and sets `TCP_NODELAY` to eliminate latency buffering.
- **Three Interfaces**:
  - **Web GUI**: Clean brutalist web interface running locally on `http://127.0.0.1:38241` (opens automatically in your browser).
  - **Terminal UI (`--tui`)**: Interactive terminal interface powered by Bubbletea.
  - **Headless CLI (`--headless`)**: Scriptable command-line mode for servers, Docker, and automation.
- **Air-Gapped Manual Fallback**: Offline Base64 token exchange when DHT access is unavailable.

---

## Quickstart

### Build from Source

Requires Go 1.23+ with CGO disabled:

```bash
# Clone the repository
git clone https://github.com/your-username/playp2p.git
cd playp2p

# Build binary for Linux / macOS
go build -o bin/playp2p ./cmd/playp2p

# Cross-compile for Windows
GOOS=windows GOARCH=amd64 go build -o bin/playp2p.exe ./cmd/playp2p
```

---

### Usage

#### 1. Web GUI (Default)
```bash
./bin/playp2p
```
Opens `http://127.0.0.1:38241` in your browser.
- **Host**: Enter your local game port (e.g., `25565` for Minecraft) and click **Create Room**. Share the generated room code with your friend.
- **Client**: Enter the room code and click **Join Room**. Once connected, open your game client and connect to `127.0.0.1:25565`.

#### 2. Terminal UI (TUI)
```bash
./bin/playp2p --tui
```
Interactive monospace terminal interface with keyboard shortcuts for room creation, joining, and token copying.

#### 3. Headless CLI
```bash
# Host game port 25565 on room MINE-42:
./bin/playp2p --headless --host --game-port 25565 --room MINE-42

# Join room MINE-42 and expose it locally on port 25565:
./bin/playp2p --headless --join --local-port 25565 --room MINE-42
```

---

## Testing

Run unit, DHT, WebRTC, and end-to-end integration tests with the Go race detector:

```bash
go test -v -race -count=1 ./...
```

---

## Contributing

Please review [CONTRIBUTING.md](CONTRIBUTING.md) before submitting issues or pull requests. Note our strict **No AI Code Slop Policy** and instructions for reporting vulnerabilities.

---

## License

This project is licensed under the **GNU General Public License v3.0** - see the [LICENSE](LICENSE) file for details.
