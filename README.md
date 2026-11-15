# playp2p

Decentralized peer-to-peer TCP tunnel bridge written in pure Go.
Direct UDP hole punching for Minecraft, Terraria, and any TCP game server.
Zero relays, zero central servers, zero VPN drivers, zero admin rights.

---

## What is it?

playp2p connects two computers directly over the internet through residential NATs without port forwarding, Hamachi, or third-party relay proxies.

Signaling is decentralized. Instead of a central server, playp2p exchanges connection offers across the public BitTorrent DHT (BEP 44) using 6-character room codes (like `MINE-42`), encrypted end-to-end with AES-256-GCM.

---

## Quick Start

### 1. Download or Build
```bash
git clone https://github.com/GuilhermePSF/player2p.git
cd player2p
go build -o bin/playp2p ./cmd/playp2p
```

### 2. Run
```bash
./bin/playp2p
```
Opens the control panel at `http://127.0.0.1:38241`.

- **Host**: Enter your game port (e.g. `25565`) and click **Create Room**. Share the 6-character room code with your friend.
- **Client**: Enter the code and click **Join Room**. Once connected, open your game and connect to `127.0.0.1:25565`.

---

## Features

- **Direct P2P UDP Hole Punching**: Traffic flows directly between peers. STUN is only used to discover external IP mappings.
- **BitTorrent DHT Signaling (BEP 44)**: Room discovery happens over Kademlia with AES-256-GCM encryption. No accounts or central servers.
- **Air-Gapped Token Mode**: Offline Base64 tokens available when UDP DHT traffic is blocked.
- **Low Latency Pipeline**: `TCP_NODELAY` enabled on all sockets and zero-allocation `sync.Pool` 32 KB chunk streaming.
- **Three Interfaces**: Web GUI (default), interactive terminal UI (`--tui`), and headless CLI (`--headless`).

---

## Documentation & Guides

- [Usage Guide](USAGE.md): Web GUI, TUI hotkeys, and headless CLI flags.
- [Installation](INSTALL.md): Cross-compilation for Windows, macOS, and Linux.
- [Security Policy](SECURITY.md): Disclaimer, encryption details, and vulnerability reports.
- [Contributing](CONTRIBUTING.md): Code standards and AI policy.
- [Documentation Site](https://guilhermepsf.github.io/player2p/): Architecture, benchmarks, and troubleshooting.

---

## License

Licensed under the [GNU General Public License v3.0](LICENSE).
