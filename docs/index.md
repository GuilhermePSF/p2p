# playp2p

`playp2p` is a lightweight, decentralized peer-to-peer TCP tunnel bridge written in pure Go. It enables direct network connections between two computers over the internet, bypassing residential NAT firewalls without requiring port forwarding, VPN network adapters, or third-party relay proxies.

It is designed primarily for hosting and playing LAN-based multiplayer games (such as Minecraft Java Edition, Terraria, and dedicated game servers) directly with friends.

---

## Core Principles

- **Direct Peer-to-Peer Data Path**: Game traffic flows exclusively over direct peer-to-peer UDP connections established via WebRTC hole punching. No game packets ever transit through an intermediary proxy or cloud relay.
- **Decentralized Signaling**: Initial connection rendezvous operates over the global BitTorrent Mainline DHT (BEP 44). Sessions are identified by short 6-character room codes (e.g. `MINE-42`) and encrypted end-to-end with AES-256-GCM.
- **Air-Gapped Fallback**: An offline manual token mode (`P2P-OFFER-...` / `P2P-ANSWER-...`) is available when DHT access is restricted or when operating on completely private networks.
- **Zero Kernel Drivers or Root Permissions**: Operates entirely in user space as a portable static binary. No TUN/TAP virtual network devices or administrative privileges are needed.
- **Low Latency Pipeline**: Disables Nagle's algorithm (`TCP_NODELAY`), pools buffers using Go `sync.Pool`, and dynamically multiplexes TCP connections over WebRTC DataChannels.

---

## Documentation Structure

This documentation is organized into two primary tracks:

1. **For Everyday Players**:
   - [Player Guide](guides/player-guide.md): Step-by-step instructions for non-technical users to host or join a game in under two minutes.
   - [Interface Reference](guides/interfaces.md): Detailed usage guides for the Web GUI, Interactive Terminal UI (TUI), and Headless CLI.

2. **For Engineers & Network Administrators**:
   - [Signaling Modes](signaling-modes.md): In-depth breakdown of BitTorrent DHT rendezvous vs. Manual Token exchange and cryptographic security guarantees.
   - [Network Architecture](architecture.md): Deep dive into STUN NAT discovery, UDP hole punching, DataChannel framing, and multiplexing.
   - [Performance & Benchmarks](performance.md): Latency analysis, buffer pooling, and memory footprint benchmarks.
   - [Technical Comparison](comparison.md): Architectural comparison against solutions like ngrok, playit.gg, Essential Mod, e4mc, and Tailscale.
   - [Troubleshooting](troubleshooting.md): Diagnosis of Symmetric NAT restrictions, firewall rules, and loopback connectivity issues.
