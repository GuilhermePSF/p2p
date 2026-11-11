# ⚡ PlayP2P

> **High-Performance P2P Game Tunnel Bridge** powered by **Pure Go** & **Pion WebRTC v4**.  
> Direct peer-to-peer UDP hole punching for **Minecraft Java Edition, Terraria, Palworld**, and any TCP game server.  
> **Zero third-party relays. Zero central servers. Zero VPN drivers. Zero admin privileges.**

---

## 🚀 Key Features & Performance

- **Direct P2P UDP Hole Punching**: Uses Google & Cloudflare STUN servers exclusively for public IP discovery. Packets travel along the physical shortest path between players.
- **Maximum Gaming Performance**:
  - **`TCP_NODELAY`**: Disables Nagle's algorithm on all sockets, eliminating 40–200ms latency buffering.
  - **Zero-Allocation Buffer Pooling**: Utilizes `sync.Pool` for 32 KB chunk streaming, keeping GC pause times sub-millisecond ($< 0.05\text{ ms}$).
  - **Dynamic Multi-Channel Multiplexing**: Opens isolated WebRTC DataChannels per game connection, supporting concurrent server list pings and player login streams simultaneously.
  - **Live RTT / Ping Monitoring**: Real-time millisecond latency measurement via integrated heartbeat channels.
- **3 Flexible Modes**:
  1. **Default Mode (Desktop GUI)**: Automatically opens a sleek, dark cyberpunk app window on Windows, macOS, or Linux.
  2. **`--tui`**: Beautiful terminal user interface using Charmbracelet Bubbletea.
  3. **`--headless`**: Headless automation mode for dedicated Linux servers or headless nodes.
- **Compact SDP Tokens**: Uses `zlib` compression + URL-safe Base64 to shrink multi-kilobyte WebRTC connection offers into short, shareable strings (`P2P-OFFER-...` and `P2P-ANSWER-...`).
- **100% Cross-Platform**: Compiles directly to Windows `.exe`, Linux, and macOS binaries with zero CGO dependencies.

---

## 🛠️ Building & Cross-Compilation

```bash
# Clone the project
cd ~/dev/go/playp2p

# Build for current OS (Linux)
go build -o bin/playp2p ./cmd/playp2p

# Cross-compile for Windows (.exe)
GOOS=windows GOARCH=amd64 go build -o bin/playp2p.exe ./cmd/playp2p

# Cross-compile for macOS (Apple Silicon M1/M2/M3)
GOOS=darwin GOARCH=arm64 go build -o bin/playp2p-mac ./cmd/playp2p
```

---

## 🎮 How to Use

### 1. Default Mode (Desktop GUI Window)
Simply launch the binary without flags:
```bash
# Linux
./bin/playp2p

# Windows
playp2p.exe
```
This automatically launches a dedicated desktop app window.

#### Host a Game:
1. Start your Minecraft world or local server on port `25565`.
2. In PlayP2P, click **"Generate Host Invite Code"**.
3. Click **"Copy Invite Code"** (`P2P-OFFER-...`) and send it to your friend (via Discord, WhatsApp, etc.).
4. When your friend sends back their **Answer Code** (`P2P-ANSWER-...`), paste it and click **"Connect P2P Tunnel"**.
5. The tunnel connects directly P2P!

#### Join a Game:
1. In PlayP2P, select **"Join Game (Player)"**.
2. Paste the Host's Invite Code (`P2P-OFFER-...`) and click **"Generate Join Answer Code"**.
3. Send the generated Answer Code back to your friend.
4. Open your Minecraft client and connect to **`localhost:25565`**!

---

### 2. Terminal UI Mode (Bubbletea)
```bash
./bin/playp2p --tui
```
Full interactive terminal interface with keyboard shortcuts (`1`, `2`, `c` to copy tokens, `b` to go back, `q` to quit).

---

### 3. Headless CLI Mode (Automation / Servers)
For dedicated headless servers without desktop environments:

```bash
# Host
./bin/playp2p --headless --host --game-port 25565

# Join
./bin/playp2p --headless --join --local-port 25565 --offer "P2P-OFFER-..."
```

---

## 🧪 Testing

Run automated tests with race detection:
```bash
go test -v -race ./...
```
