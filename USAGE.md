# p2p CLI Usage Guide

`p2p` is a single binary. Running it with no arguments opens the GUI (default port `25565`). Any subcommand below runs it headless (CLI `host` and `join` default to port `8080`), and each process owns its tunnel until it exits (no background daemon).

Global flags:
- `-v`, `--verbose`: print live signaling, UPnP, and WebRTC ICE logs to stderr.
- `--headless`: optional flag for discoverability (`p2p --headless` prints usage instead of launching the GUI).

Environment variables (optional TURN relay fallback): `P2P_TURN_SERVER`, `P2P_TURN_USER`, `P2P_TURN_PASS`.

### Global Flags
- `--headless`: headless mode (implied by any subcommand; passing `p2p --headless` prints usage instead of launching the GUI).

---

## 1. Hosting a TCP service

```bash
# Auto-generate room code and host in foreground:
./bin/p2p host -p 8080
```

**Output**:
```
Tunneling local port 8080
  Room Code    : CRAFT-89  (copied to clipboard)
  Join Command : p2p join CRAFT-89

Waiting for a peer to join on CRAFT-89... (Ctrl+C to disconnect)

Peer connected via direct P2P (WebRTC) — tunneling port 8080
Tunnel active on port 8080 | RTT: 18 ms | Down: 42.5 KB/s | Up: 128.0 KB/s
```

### Flags
- `--port, -p`: local TCP port to expose (default `8080`).
- `--room, -r`: custom alphanumeric room code (auto-generated if omitted).
- `--password, -x`: optional password; without it, anyone who finds the room code on the signaling mesh can decrypt the connection offer. With it, the password gates decryption too.

Press `Ctrl+C` to disconnect and exit.

---

## 2. Joining a remote service

```bash
./bin/p2p join CRAFT-89 -p 6969
```

**Output**:
```
Searching for room [CRAFT-89] on the signaling mesh...
Joined room [CRAFT-89] — waiting for direct P2P handshake...
  Local port : 127.0.0.1:6969 (Ctrl+C to disconnect)

Peer connected via direct P2P (WebRTC) — tunneling port 6969
Tunnel active on port 6969 | RTT: 18 ms | Down: 42.5 KB/s | Up: 128.0 KB/s
```

Point any TCP client at `127.0.0.1:6969`. Traffic there tunnels straight to the host's exposed port.

### Flags
- `--room, -r`: room code to join (can also be given as a positional argument).
- `--port, -p`: local port to bind (default `8080`).
- `--password, -x`: must match what the host set, if any.
- `--peer`: optional known host IP for a faster direct connection (skips waiting on the signaling mesh).

---

## 3. Probing a room before joining

```bash
./bin/p2p ping CRAFT-89
```
Checks whether a room code is currently advertised on the signaling mesh without starting a tunnel. Useful to confirm the host is up before joining.

### Flags
- `--password, -x`: must match what the host set, if any.

---

## 4. The GUI

Run `p2p` with no arguments to launch the pixel-art desktop GUI (Ebitengine). It provides `HOST` and `JOIN` tabs for `PORT`, `ROOM CODE` (auto-generated on `HOST`), and optional `PASSWORD`, with compact copy/invite icons, a password reveal toggle, a mute toggle, and a disconnect button.

## 5. Multiple Friends (1-to-1 Limit)

Each `p2p host` instance connects to **one peer at a time** (multiplexing multiple TCP streams from that peer). To host for several friends at once, open one `p2p host` instance per friend with the same `--port` and a **different room code** (e.g. `GAME-A`, `GAME-B`). Up to 5 local instances bind unicast/broadcast LAN listeners (`25550–25554`); additional instances still work over multicast, WSS, and DHT.
