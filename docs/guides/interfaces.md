# Interface Reference

`playp2p` provides three distinct operating interfaces:
1. **Desktop Web GUI** (Default)
2. **Terminal User Interface (TUI)** (`--tui`)
3. **Headless CLI** (`--headless`)

All three interfaces share the same underlying WebRTC and BitTorrent DHT engine.

---

## 1. Desktop Web GUI (Default)

Running `playp2p` with no arguments starts the local web GUI server:

```bash
./bin/playp2p
```

- Binds to `http://127.0.0.1:38241` (falling back to a dynamic port if occupied).
- Automatically opens your default web browser to the control panel.
- Built with brutalist monospace styling and zero external runtime dependencies (assets are embedded directly into the binary via `go:embed`).

### Optional GUI Flags

```bash
# Start GUI on a specific port:
./bin/playp2p --gui-port 40000

# Start GUI server without opening browser automatically:
./bin/playp2p --no-browser
```

### Controls & Panels
- **Host Server Card**: Enter your local game port and choose between **DHT Room Code** (recommended) or **Manual Token**.
- **Join Game Card**: Enter the host's room code or paste an invite token.
- **Live Telemetry Bar**: Displays real-time connection status (`idle`, `gathering`, `connected`), RTT ping in milliseconds, active connection count, and upstream/downstream transfer rates.
- **System Log Console**: Streams live application logs with timestamp and level filters.
- **Turn Off Button**: Prompts to shut down this instance or terminate all lingering background instances.

### Desktop Tray & Watchdog Behavior
- **System Tray**: Minimizes to the system notification area on Linux and Windows. Left-clicking or opening the tray menu allows reopening the dashboard or quitting.
- **Windows Console Suppression**: When launched from Windows Explorer, the console window is suppressed immediately.
- **60-Second Watchdog**: When all browser tabs are closed, playp2p begins a 60-second inactivity countdown before cleanly shutting down. If a tunnel session is actively transferring game data, shutdown is deferred until players disconnect.

---

## 2. Interactive Terminal UI (TUI)

For terminal users and SSH sessions, `playp2p` provides a full-featured terminal interface powered by Charm Bubbletea:

```bash
./bin/playp2p --tui
```

### Keyboard Shortcuts

| Key | Context | Action |
| :--- | :--- | :--- |
| `1` | Main Menu | Host with automated BitTorrent DHT room code |
| `2` | Main Menu | Join with BitTorrent DHT room code |
| `3` | Main Menu | Host with manual air-gapped invite token |
| `4` | Main Menu | Join with manual air-gapped invite token |
| `c` | Any View | Quick-copy active room code or token to clipboard |
| `ctrl+y` | Any View | Force-copy room code / token (even while typing in inputs) |
| `esc` | Input Focused | Blur input field to enable menu shortcuts |
| `esc` | Unfocused | Return to main menu (disconnects active session) |
| `q` | Menu / Dashboard | Quit application |
| `ctrl+c` | Global | Force exit application |

---

## 3. Headless CLI

Headless mode is designed for headless Linux servers, Docker containers, automated scripts, and systemd services. It operates entirely without interactive UI prompts when command-line flags are provided.

### Syntax & Examples

```bash
# 1. Host game port 25565 on automated BitTorrent DHT room CRAFT-89:
./bin/playp2p --headless --host --game-port 25565 --room CRAFT-89

# 2. Join room CRAFT-89 and expose on local port 25565:
./bin/playp2p --headless --join --local-port 25565 --room CRAFT-89

# 3. Manual air-gapped tokens (pass token directly as flag):
./bin/playp2p --headless --join --local-port 25565 --offer "P2P-OFFER-..."
./bin/playp2p --headless --host --game-port 25565 --answer "P2P-ANSWER-..."
```

### CLI Options Reference

| Flag | Type | Description |
| :--- | :--- | :--- |
| `--headless` | boolean | Enables headless CLI mode |
| `--host` | boolean | Runs in Host (Server) mode |
| `--join` | boolean | Runs in Join (Player) mode |
| `--game-port` | integer | Host's local game server port (default `25565`) |
| `--local-port` | integer | Player's local loopback listener port (default `25565`) |
| `--room` | string | 6-character room code for BitTorrent DHT signaling |
| `--offer` | string | Player: Host's invite token (`P2P-OFFER-...`) |
| `--answer` | string | Host: Player's answer token (`P2P-ANSWER-...`) |

When `--host` or `--join` is specified without `--room` or manual token flags, `playp2p` prompts interactively on standard input (`stdin`).
