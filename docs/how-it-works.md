# How It Works

I built `p2p` to forward raw TCP between two machines without running my own server. Most of the design comes down to working around a few specific limits.

```mermaid
graph LR
    Client["Local TCP Client"] <-->|"127.0.0.1:port"| Join["p2p join"]
    Join <-->|"Direct UDP (DTLS/SCTP)"| Host["p2p host"]
    Host <-->|"127.0.0.1:port"| Server["Local TCP Service"]
```

Both the CLI and the Ebitengine pixel-art GUI call the same in-process `facade.Engine`. There is no daemon and no IPC layer.

## 1. Finding the other peer without a server

WebRTC needs both peers to trade SDP offers and answers before connecting. Normally that needs a signaling server. Instead, `RoomSignaler` races three transports at the same time, and whichever answers first wins.

```mermaid
flowchart TD
    RC["Room Code (+ optional password)"] --> RS["RoomSignaler"]
    RS --> LAN["LAN (<10ms)<br/>multicast 239.255.77.88:25555<br/>broadcast/loopback 25550..25554"]
    RS --> WSS["Public HTTPS/WSS mesh<br/>ntfy endpoints on TLS 443<br/>HTTP polling fallback"]
    RS --> DHT["BitTorrent Mainline DHT<br/>BEP 44 mutable items"]
    LAN --> Done["Offer / Answer resolved"]
    WSS --> Done
    DHT --> Done
```

- On the same subnet or PC, LAN multicast, broadcast, loopback, and optional `--peer` unicast find each other without leaving the local network.
- On firewalled Wi-Fi (campus, hotel), public `ntfy` endpoints run over TLS port 443 using SHA-256 topics (`p2p-<hash>-o` / `p2p-<hash>-a`), with HTTP polling fallback. No plaintext room codes are sent.
- On the open internet, BitTorrent Mainline DHT (BEP 44) stores a mutable item signed with an Ed25519 keypair derived from the room code.
- All three use the same AES-256-GCM envelope with a timestamp check (`2m` max age on LAN and WSS, `5m` on DHT). The room code and optional password derive the key via SHA-256.

## 2. Fitting WebRTC SDP into 1,000 bytes

BEP 44 drops values larger than 1,000 bytes, while a raw WebRTC SDP is often over 2,000 bytes. In `internal/protocol`, I trim it down before encrypting:

- Exclude virtual bridge interfaces (Docker, `br-*`, `veth`, `virbr`, `tailscale`) during ICE gathering.
- Drop unused RTCP component (`2`) candidates and duplicate `ip:port:type` entries.
- Cap `host` candidates at `6`, `srflx` at `2` per IP and `6` total (`maxSrflxPerIP = 2`, `maxSrflxTotal = 6`).
- zlib-compress the JSON-wrapped `CompactSDP` payload.

## 3. Keeping UPnP from getting dropped

When both peers are behind strict (symmetric) NATs, STUN returns a different random port for each server. Even after my router mapped a real port via UPnP, `CompactSDP`'s 2-per-IP `srflx` cap could throw it away and keep two random STUN ports instead.

In `internal/nat` and `internal/tunnel`:

- `WANIPConnection1` and `WANPPPConnection1` are queried in parallel (`3s` timeout) so neither starves the other's `>=1s` SSDP timeout.
- ICE runs over one bound UDP socket (`webrtc.NewICEUDPMux`), and UPnP forwards that exact port (removed on shutdown).
- Before finalizing the SDP, `p2p` waits up to `1.5s` for UPnP to finish, then prepends `<externalIP>:<boundPort>` as the first ICE candidate so `CompactSDP` keeps it.

The logs that caught this are in [Field Notes](field-notes.md).

## 4. Avoiding stalls on TCP over SCTP

Sending multiple TCP connections through one DataChannel causes head-of-line blocking, and a slow local socket can stall Pion's SCTP read loop. In `internal/tunnel`:

- There is one `control` channel for ping/pong RTT, and each accepted TCP connection gets its own `stream-<id>` DataChannel. Closing one stream leaves the rest alone.
- `TCP_NODELAY` is set on both loopback and target sockets to skip Nagle delays.
- Byte buffers on the TCP-to-DataChannel path are reused with `sync.Pool`.
- `OnMessage` pushes into a buffered channel drained by a separate writer goroutine, and handlers attach before dialing local TCP so early bytes aren't lost.
- ICE `Disconnected` is treated as temporary. Only `Failed` or `Closed` tear down the session.

## 5. Preventing stale reconnects

After disconnecting and re-hosting on the same room code, old WSS replays or DHT entries could deliver a dead offer or pair an old answer with a new offer. In `internal/signaling` and `internal/facade`:

- Offers get an `OfferTag` (first 8 hex chars of `sha256(offerToken)`), and answers are bound to it.
- After the first replayed WSS offer arrives, `p2p` waits briefly and picks the newest timestamp.
- Re-arming cancels stale offer/answer listeners, and WSS/DHT polling stops once an answer is applied.
- Failing WSS mirrors back off exponentially from `500ms` to `8s`.

## 6. Why 1-to-1 per instance

One host `Session` tracks one peer connection, one UPnP port mapping, and one state machine. Keeping it 1-to-1 made the lifecycle much simpler to debug. To let multiple friends connect to the same local port, run multiple `p2p host` processes with different room codes.

## Package map

| Package | Role |
| :--- | :--- |
| `internal/facade` | UI-agnostic session engine (`host`, `join`, `disconnect`, `ping`). |
| `internal/tunnel` | WebRTC PeerConnection, UDP mux, DataChannel mux, TCP/SCTP pipe, RTT heartbeat. |
| `internal/signaling` | LAN / WSS / DHT racing, AES-256-GCM envelope, offer-tag binding. |
| `internal/nat` | Parallel UPnP IGD port mapping. |
| `internal/protocol` | `CompactSDP`, zlib compression, Base64 token codec. |
| `internal/metrics` | Atomic byte counters, RTT, transfer rates. |
| `internal/cli` | Cobra commands (`host`, `join`, `ping`) and `-v` logging. |
| `internal/gui` | Pure-Go Ebitengine pixel-art desktop UI (`256x160`, scaled `3x`). |
| `internal/logger` | Shared structured logger. |
