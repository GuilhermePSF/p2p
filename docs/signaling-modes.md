# Signaling Modes & Rendezvous

To establish a direct WebRTC peer-to-peer tunnel across residential NATs, two machines must first exchange their Session Description Protocol (**SDP**) data and network candidates. This initial exchange phase is **signaling**.

Unlike traditional WebRTC applications that require a central server or account logins, `p2p` races a **parallel multi-protocol signaling engine**:

```mermaid
flowchart TD
    RC["Room Code (e.g. CRAFT-89)"] --> P["RoomSignaler"]

    subgraph ParallelSignaling["Concurrent signaling, first to respond wins"]
        P -->|Same machine| FS["Filesystem rendezvous (&lt;1ms)"]
        P -->|Same subnet| LAN["LAN rendezvous (&lt;10ms)<br/>UDP multicast 239.255.77.88:25550<br/>& subnet broadcast"]
        P -->|Firewalled internet| WSS["HTTPS/WSS mesh (&lt;500ms)<br/>TLS port 443<br/>Deterministic SHA-256 topics"]
        P -->|Open internet| DHT["BitTorrent mainline DHT<br/>BEP 44 Kademlia nodes<br/>AES-256-GCM encrypted"]
    end

    FS --> R["Offer / Answer resolved"]
    LAN --> R
    WSS --> R
    DHT --> R
```

### 1. Filesystem rendezvous (sub-millisecond, same machine)
Two `p2p` processes on the same machine (e.g. testing host and join locally) resolve instantly through a per-user temp directory — useful for local testing, irrelevant across a real network.

### 2. LAN rendezvous (sub-10ms, same subnet)
When two peers are on the same Wi-Fi or local subnet, `p2p` discovers each other via UDP multicast (`239.255.77.88:25550`) and subnet broadcast, without a single packet leaving the local network.

### 3. Public HTTPS/WSS mesh (sub-500ms, over TLS port 443)
Many restrictive networks (campus Wi-Fi, corporate guest networks, hotels) block raw UDP and BitTorrent DHT traffic via deep packet inspection. To get through without a custom server:
- The room code becomes a deterministic SHA-256 topic (`p2p-<hash>-o` / `p2p-<hash>-a`).
- Both peers connect to public WebSocket pubsub endpoints over standard `wss://` (port 443).
- Traffic looks like ordinary HTTPS, so DPI firewalls don't block it.

### 4. Global BitTorrent mainline DHT (BEP 44)
For fully decentralized rendezvous across the open internet:
- The room code is hashed (SHA-256) to seed a deterministic Ed25519 keypair.
- The SDP payload is encrypted with AES-256-GCM using a key derived from the room code **and an optional password** — the room code alone is only a public lookup address, the password actually gates decryption.
- Stored as a mutable item on the Kademlia DHT.
- Public DHT nodes only ever see opaque encrypted binary blobs.

### Payload compaction (the 1000-byte BEP 44 limit)
A full WebRTC SDP with all candidates can exceed 2,000 bytes; BEP 44 caps stored values at 1,000 bytes. To stay safely under that:
- Redundant RTCP component candidates are stripped.
- Virtual interfaces (Docker, WSL, hypervisor bridges) are excluded from ICE gathering.
- Duplicate reflexive candidates are deduplicated.
- The filtered SDP is zlib-compressed before encryption.

---

## WebRTC Direct UDP Hole Punching

Regardless of which signaling tier resolved the offer/answer, the actual connection always uses the same tunneling engine:

1. **STUN public IP discovery**: both peers query public STUN servers for their observed public IP:port. No tunnel traffic flows through STUN.
2. **Mutual hole punching**: both peers send UDP packets to each other's discovered endpoints, opening stateful NAT mappings.
3. **Direct DataChannel handshake**: once packets get through, DTLS/SCTP establishes the encrypted data channel.
4. **No relay by default**: `p2p` only uses a TURN relay if one is explicitly configured via `PLAYP2P_TURN_SERVER` for double-NAT cases; otherwise, 100% of traffic travels directly between peers.
