# Usage Guide

playp2p supports three modes:
1. Web GUI (default)
2. Interactive Terminal UI (`--tui`)
3. Headless CLI (`--headless`)

---

## 1. Web GUI (Default)

Run the binary with no arguments:

```bash
./bin/playp2p
```

Opens `http://127.0.0.1:38241` in your browser.

### Hosting:
1. Enter your game port (for example `25565` for Minecraft).
2. Click **Create Room**.
3. Copy the 6-character room code (e.g. `MINE-42`) and send it to your friend.

### Joining:
1. Enter the host's room code.
2. Click **Join Room**.
3. Open your game client and connect to `127.0.0.1:25565`.

---

## 2. Terminal UI (TUI)

For SSH or terminal-only setups:

```bash
./bin/playp2p --tui
```

### Controls:
- `1`: Host with BitTorrent DHT room code
- `2`: Join with room code
- `3`: Host with manual token
- `4`: Join with manual token
- `c`: Copy current room code or token
- `ctrl+y`: Force-copy current code
- `esc`: Blur active input or return to menu
- `q`: Quit

---

## 3. Headless CLI

For scripts, headless servers, or Docker:

```bash
# Host game port 25565 on room MINE-42:
./bin/playp2p --headless --host --game-port 25565 --room MINE-42

# Join room MINE-42 and expose locally on port 25565:
./bin/playp2p --headless --join --local-port 25565 --room MINE-42
```

### Manual Offline Tokens (Air-Gapped):
```bash
./bin/playp2p --headless --host --game-port 25565
./bin/playp2p --headless --join --local-port 25565 --offer "P2P-OFFER-..."
```
