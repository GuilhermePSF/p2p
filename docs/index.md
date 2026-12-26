# p2p

`p2p` is a lightweight, decentralized peer-to-peer TCP tunnel bridge written in pure Go. It connects two machines on different networks directly, bypassing residential NAT and firewalls without port forwarding, VPN drivers, or any central server — then exposes any TCP service across that tunnel.

See the [top-level README](../README.md) for a quick start and [USAGE.md](../USAGE.md) for the full CLI reference.

---

## Core Principles

- **Direct peer-to-peer data path**: traffic flows exclusively over a direct UDP connection established via WebRTC hole punching. Nothing transits through an intermediary relay unless both sides are behind strict double-NAT and an optional TURN server is configured.
- **Automatic UPnP router port forwarding**: discovers home gateway routers and forwards a UDP port, converting residential NAT into Full Cone/Open NAT for reliable direct hole punching.
- **Multi-protocol signaling**: races LAN multicast/broadcast, a public WSS mesh, and the BitTorrent mainline DHT concurrently — all using a single AES-256-GCM envelope with timestamp freshness checks; whichever resolves first wins.
- **Password-gated encryption**: room code alone is just a public lookup key; an optional password derives the actual session encryption key.
- **Zero kernel drivers or root permissions**: runs entirely in user space as a portable binary.
- **Single binary**: no background daemon, no IPC layer. The process you run is the tunnel.
- **1-to-1 per instance**: each host connects to one peer at a time; run multiple `p2p host` instances with the same target port and different room codes to host several friends simultaneously.

---

## Further reading

- [Architecture](architecture.md) — package layout and data flow
- [Signaling Modes](signaling-modes.md) — how two peers find each other
- [Troubleshooting](troubleshooting.md) — NAT types, firewalls, common errors
