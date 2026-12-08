# Architecture

`p2p` creates a high-performance, transparent TCP-over-WebRTC bridge. This document covers how traffic travels between local TCP sockets and encrypted WebRTC DataChannels, and how the codebase is laid out.

---

## High-Level Topology

One machine hosts a local TCP service; the other joins and gets a local TCP port that tunnels to it.

```mermaid
graph LR
    subgraph "Joining Machine"
        Client[Local TCP Client] <-->|TCP 127.0.0.1:port| Loopback[p2p Join Peer]
    end

    subgraph "Direct Internet Path"
        Loopback <-->|Direct P2P UDP Hole Punching| HostPeer[p2p Host Peer]
    end

    subgraph "Hosting Machine"
        HostPeer <-->|TCP 127.0.0.1:port| Server[Local TCP Service]
    end
```

1. **Joining side**: a client connects to `127.0.0.1:<port>`. `p2p` accepts the TCP socket locally.
2. **Tunnel transport**: the raw TCP byte stream is sliced into chunks and sent over an encrypted WebRTC DataChannel (DTLS/SCTP) directly to the host's public UDP endpoint.
3. **Hosting side**: the host's `p2p` process receives the chunks, reconstructs the stream, and writes it to the local service's socket.
4. **Return path**: replies flow symmetrically in reverse.

Both roles — and the GUI — run inside the same binary, driving the same `facade.Engine` in-process. There is no separate daemon and no IPC layer.

---

## Dynamic DataChannel Multiplexing

A single logical connection commonly carries multiple concurrent TCP streams (e.g. several clients, or a client that opens short-lived probe connections before a long-lived one). Rather than funneling everything through one serialized channel — which would cause head-of-line blocking — `p2p` opens a dedicated WebRTC DataChannel per TCP socket:

- **Control channel (`control`)**: a dedicated channel used exclusively for ping/pong heartbeats and RTT measurement.
- **Stream channels (`stream-<id>`)**: each accepted local TCP connection gets a new DataChannel with an incrementing ID.
- **Failure isolation**: closing one stream only tears down its own DataChannel; the control channel and other streams are unaffected.

---

## Low-Latency Network Pipeline

- **`TCP_NODELAY`**: disables Nagle's algorithm on both the loopback listener and the outbound connection to the target service, avoiding 40–200ms of kernel buffering delay on small packets.
- **Zero-allocation buffer pooling**: fixed-size byte slices are recycled via `sync.Pool` on the hot streaming path, keeping GC pressure negligible.
- **Decoupled SCTP read loop**: incoming `OnMessage` data is enqueued into a buffered channel drained by a separate writer goroutine, so TCP write backpressure never stalls Pion's SCTP processing loop.
- **Handshake pre-buffering**: `OnMessage` handlers attach before local TCP sockets are dialed, eliminating a packet-drop race during connection setup.
- **Transient-disconnect tolerance**: a WebRTC `Disconnected` ICE state (a missed connectivity check) is treated as recoverable, not fatal — only `Failed`/`Closed` tear the session down. This matters for idle tunnels, where an occasional missed keepalive is normal and self-heals.

---

## NAT Traversal & Transport

```mermaid
flowchart TD
    Init["NewSession"] --> UDP["Bind Unified Dual-Stack UDP Socket"]
    UDP --> MUX["webrtc.NewICEUDPMux (Single Fixed Port)"]
    MUX --> UPnP["Background UPnP / NAT-PMP Router Discovery"]

    UPnP -->|Gateway Found| OpenNAT["Auto Map UDP Port -> Full Cone / Open NAT"]
    UPnP -->|No Gateway / Mobile| STUN["STUN Discovery (Google, Cloudflare, Nextcloud 443)"]

    OpenNAT --> ICE["Gather Candidates (Host, IPv6, srflx, relay)"]
    STUN --> ICE

    ICE --> Connect{"Connection Pairing"}
    Connect -->|Direct P2P| Direct["Direct DTLS/SCTP UDP Tunnel"]
    Connect -->|Double-NAT Fallback| Relay["Optional TURN Relay (PLAYP2P_TURN_SERVER)"]
```

1. **UPnP / NAT-PMP IGD port forwarding**: `p2p` discovers local gateway routers with a short timeout and requests an external UDP mapping. If either peer's router supports this, that peer becomes Open NAT, making hole punching reliable even against a strict mobile NAT on the other side. The mapping is deleted on shutdown.
2. **Unified dual-stack ICE UDP mux**: all ICE traffic multiplexes over a single bound socket instead of randomized ephemeral ports, and native IPv6 candidates are gathered alongside IPv4.
3. **Port 443 STUN**: includes a STUN server reachable on port 443 to get through firewalls that block non-standard UDP egress.
4. **Optional TURN fallback**: for double-NAT-to-double-NAT cases with neither UPnP nor IPv6 available, a TURN relay can be configured via `PLAYP2P_TURN_SERVER`, `PLAYP2P_TURN_USER`, `PLAYP2P_TURN_PASS`.

---

## Security

1. **DTLS 1.2/1.3 transport encryption**: all UDP packets between peers are encrypted end-to-end.
2. **Password-gated signaling payload**: the offer/answer SDP is encrypted with AES-256-GCM using a key derived from the room code plus an optional password — the room code alone only acts as a public lookup address, not a decryption secret.
3. **Deterministic SHA-256 topics on the WSS mesh**: no plaintext room codes are transmitted there.
4. **No permanent inbound ports**: UPnP mappings are lease-limited and explicitly deleted on shutdown.

---

## Package Layout

```mermaid
graph TD
    cmd["cmd/p2p"] --> cli["internal/cli"]
    cmd --> gui["internal/gui"]

    cli --> facade["internal/facade"]
    gui --> facade

    subgraph core["Core Domain"]
        facade --> tunnel["internal/tunnel"]
        facade --> signaling["internal/signaling"]
        facade --> sys["internal/sys"]
        facade --> metrics["internal/metrics"]

        tunnel --> nat["internal/nat"]
        tunnel --> protocol["internal/protocol"]
        signaling --> protocol

        nat --> logger["internal/logger"]
        signaling --> logger
        tunnel --> logger
    end
```

| Module | Responsibility |
| :--- | :--- |
| `internal/facade` | UI-agnostic session engine (`Engine` interface): host/join/disconnect/probe, state machine, event stream. Both the CLI and GUI drive this directly, in-process. |
| `internal/tunnel` | WebRTC DataChannel tunneling: `HostPeer`, `ClientPeer`, the SCTP↔TCP pipe, heartbeat/RTT. |
| `internal/signaling` | Multi-tier room discovery: filesystem rendezvous, LAN multicast, WSS mesh, BitTorrent DHT (BEP 44), AES-256-GCM payload encryption. |
| `internal/nat` | Router port mapping (UPnP IGD v1/v2), NAT-PMP. |
| `internal/protocol` | Compact SDP serialization, zlib compression, Base64 token codec. |
| `internal/metrics` | Atomic byte counters, RTT tracking, transfer rate calculation. |
| `internal/sys` | OS abstractions (process management, console handling). |
| `internal/cli` | Headless commands (`host`, `join`, `ping`) via Cobra. |
| `internal/gui` | Native desktop UI (Fyne) — no browser, no webview. |
| `internal/logger` | Shared structured logger. |
