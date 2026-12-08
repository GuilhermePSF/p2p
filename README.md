# p2p

Decentralized peer-to-peer TCP tunnel bridge.
Connects two machines on different networks directly and exposes any TCP service across the tunnel — a local game server, a web app, a dev API, anything that speaks TCP.
Zero relays, zero central servers, zero VPN drivers, zero admin rights. All in pure Go.

---

## How it works, in one paragraph

Pick a room code (or let it auto-generate) and an optional password. Both sides find each other through a multi-tier signaling mesh (local rendezvous, LAN multicast, a public WSS mesh, and the BitTorrent mainline DHT — whichever resolves first), then connect directly over a WebRTC DataChannel using UDP hole punching (UPnP, STUN, and optional TURN fallback for strict NATs). One peer's local TCP port gets tunneled straight through to the other peer's local TCP port. No signup, no server to run yourself, no port forwarding.

---

## Single binary, two ways to run it

`p2p` is one binary:

- **No arguments** → opens a native desktop GUI (built with Fyne — no browser, no webview).
- **Any subcommand** (`host`, `join`, `ping`) → runs headless, for scripts/servers/CI.

There is no background daemon and no IPC layer — the binary you run *is* the tunnel for as long as it's running.

---

## Quick start

### Build
```bash
make build
```
Produces `bin/p2p`. Requires CGO (the GUI links against system OpenGL/X11/Wayland — see [Build Requirements](#build-requirements) below).

### Host a TCP service
```bash
./bin/p2p host --port 8080
# or with a chosen room code and password:
./bin/p2p host -p 8080 -r CRAFT-89 --password hunter2
```
Prints a room code (copied to clipboard) and waits for a peer.

### Connect to it from another machine
```bash
./bin/p2p join CRAFT-89 -p 6969 --password hunter2
```
Binds `127.0.0.1:6969` locally; anything connecting there is tunneled to the host's port 8080.

### Or just run it with no arguments
```bash
./bin/p2p
```
Opens the GUI — same `host`/`join` actions, with always-live connection status (no separate daemon to lose sync with).

See [USAGE.md](USAGE.md) for the full CLI reference.

---

## Build requirements

The GUI is built with [Fyne](https://fyne.io), which needs CGO and a few system libraries at build *and* run time:

| Platform | Needed |
|---|---|
| Linux | OpenGL, X11 or Wayland dev libs, `pkg-config` |
| macOS | Xcode command line tools |
| Windows | a C compiler (e.g. `gcc` via MSYS2/TDM-GCC) |

On NixOS specifically, these aren't in a default shell — wrap build/run commands in:
```bash
nix-shell -p libGL pkg-config wayland libxkbcommon xorg.libX11 xorg.libXcursor xorg.libXrandr xorg.libXinerama xorg.libXi xorg.libXext xorg.libXxf86vm --run 'make build'
```

---

## Security model

- Room code → public lookup key on the signaling mesh (just an address, not a secret).
- Room code + password → AES-256-GCM key that encrypts the actual offer/answer payload. Without the matching password, a peer can see that a room exists but can't decrypt the connection details.
- The WebRTC transport itself is DTLS-encrypted end to end regardless of password.
- Password is optional; omitting it falls back to room-code-only encryption (same as before this field existed).

---

## Documentation

- [USAGE.md](USAGE.md) — full CLI command reference
- [docs/architecture.md](docs/architecture.md) — package layout and data flow
- [docs/signaling-modes.md](docs/signaling-modes.md) — how peer discovery works
- [docs/troubleshooting.md](docs/troubleshooting.md) — NAT types, firewalls, common errors

---

## License

GNU General Public License v3.0
