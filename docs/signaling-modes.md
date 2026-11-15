# Signaling Modes & Rendezvous

To establish a direct WebRTC peer-to-peer tunnel across residential NATs, two computers must first exchange their Session Description Protocol (**SDP**) data and network candidates. This initial exchange phase is known as **signaling**.

Unlike traditional WebRTC applications that require a central WebSocket signaling server, `playp2p` offers two distinct signaling mechanisms:
1. **Automated BitTorrent DHT Room Signaling (BEP 44)** (Default)
2. **Manual Air-Gapped Token Exchange** (Fallback)

---

## Mode 1: Automated BitTorrent DHT Signaling (BEP 44)

In this mode, players coordinate using short 6-character room codes (e.g. `MINE-42`) without copying and pasting long tokens. Signaling happens entirely across the public, decentralized BitTorrent Mainline Distributed Hash Table (DHT).

### How It Works Under the Hood

```mermaid
sequenceDiagram
    autonumber
    participant Host as Host (playp2p)
    participant DHT as BitTorrent Mainline DHT (BEP 44)
    participant Joiner as Player (playp2p)

    Note over Host,Joiner: 1. Key Derivation from Room Code
    Host->>Host: Derive ed25519 Keypair & AES-256-GCM Key from Room Code
    Joiner->>Joiner: Derive identical ed25519 Keypair & AES-256-GCM Key

    Note over Host,DHT: 2. Host Publishes Encrypted Offer
    Host->>Host: Compact SDP + Encrypt with AES-256-GCM
    Host->>DHT: BEP 44 'put' (Target: SHA-1(pubkey + "offer"))

    Note over Joiner,DHT: 3. Joiner Retrieves Offer & Publishes Answer
    Joiner->>DHT: BEP 44 'get' (Target: SHA-1(pubkey + "offer"))
    DHT-->>Joiner: Return Encrypted Offer Payload
    Joiner->>Joiner: Decrypt AES-256-GCM + Apply Remote Offer
    Joiner->>Joiner: Generate Answer + Compact + Encrypt
    Joiner->>DHT: BEP 44 'put' (Target: SHA-1(pubkey + "answer"))

    Note over Host,DHT: 4. Host Receives Answer
    Host->>DHT: BEP 44 'get' (Target: SHA-1(pubkey + "answer"))
    DHT-->>Host: Return Encrypted Answer Payload
    Host->>Host: Decrypt AES-256-GCM + Apply Remote Answer

    Note over Host,Joiner: 5. Direct WebRTC UDP Hole Punching Initiated
    Host->>Joiner: Mutual UDP Packets -> Direct P2P Tunnel Established
```

### Deterministic Keypair & Salt Derivation
A room code (such as `MINE-42`) is normalized (uppercase, trimmed of whitespace) and passed through SHA-256 to seed an `ed25519` cryptographic keypair. 

BEP 44 allows storing mutable items in the Kademlia DHT indexed by `SHA-1(PublicKey + Salt)`:
- **Offer Channel**: Stored under target hash `SHA-1(PublicKey + "offer")`.
- **Answer Channel**: Stored under target hash `SHA-1(PublicKey + "answer")`.

### End-to-End Encryption (AES-256-GCM)
Public DHT nodes are untrusted third parties. To prevent arbitrary DHT nodes from inspecting connection parameters or private network endpoints:
1. An encryption key is derived from the room code via SHA-256.
2. The compacted SDP payload is encrypted using **AES-256-GCM** with a random 12-byte initialization vector (IV) prepended to the ciphertext.
3. Only participants who possess the room code can decrypt and authenticate the session payload. Public DHT nodes only see opaque binary blobs.

### Payload Compaction (Solving the 1000-byte BEP 44 Limit)
Standard WebRTC SDPs containing full candidate lists often exceed 2,000 bytes. The BitTorrent BEP 44 specification strictly limits the value field (`v`) of any stored item to 1,000 bytes. Payloads exceeding this limit are rejected by public nodes with `KRPC error 205: message (v field) too big`.

To guarantee payloads remain safely below this threshold (~600 to 750 bytes):
- **RTCP Component Stripping**: WebRTC DataChannels multiplex RTP and RTCP on component 1. Redundant component 2 candidate lines are filtered out.
- **Virtual Interface Filtering**: Virtual bridge interfaces (Docker, WSL, hypervisor vEthernet) that cannot be routed over the public internet are excluded from ICE gathering.
- **Redundant STUN Deduplication**: Duplicate reflexive candidate bindings are consolidated.
- **Binary Zlib Compression**: The filtered SDP string is compressed with maximum zlib compression and stored as raw binary in BEP 44.

### Multi-Tier Instant Rendezvous
Public DHT lookups across millions of decentralized nodes typically take 3 to 10 seconds. When testing on local machines or in development environments, Kademlia bootstrap nodes reject loopback and private LAN addresses.

To provide instant zero-latency signaling under all conditions, `playp2p` implements a three-tier rendezvous architecture:
1. **Tier 1 (In-Memory Cache)**: If both host and client peers reside in the same process (e.g. testing in Web GUI), offers and answers are resolved instantly via memory pointers.
2. **Tier 2 (Filesystem Rendezvous)**: If two separate processes run on the same physical machine, signaling data is synchronized via an atomic temporary directory (`/tmp/playp2p_rendezvous`).
3. **Tier 3 (Global BitTorrent DHT)**: Remote machines across different networks locate each other over the global Kademlia DHT network.

---

## Mode 2: Manual Air-Gapped Token Exchange

Manual mode is an offline signaling fallback that operates without any network infrastructure. It is intended for:
- Corporate or university networks that strictly block UDP port 6881 (BitTorrent).
- Isolated, air-gapped network environments.
- Circumstances requiring manual out-of-band verification.

### How It Works

```
Host -> [Generates Offer] -> "P2P-OFFER-eNr..." -> Sent via Chat (Discord/WhatsApp)
                                                              |
                                                              v
Host <- [Applies Answer]  <- "P2P-ANSWER-eNr..." <- Client [Generates Answer]
```

1. **Offer Generation**: The host initializes a WebRTC peer with STUN candidate gathering and compresses the complete SDP session into a single URL-safe string prefixed with `P2P-OFFER-`.
2. **Token Exchange**: The host sends this string to the player via any text channel (messaging app, email, or USB drive).
3. **Answer Generation**: The player pastes the offer into `playp2p`, which initializes the client peer and generates an answering token prefixed with `P2P-ANSWER-`.
4. **Tunnel Connection**: The host pastes the player's answer token. The two peers immediately begin UDP hole punching.

### Token Encoding Format
```
P2P-OFFER- + Base64RawURLEncode( ZlibCompress( JSON(SessionDescription) ) )
```
Standard raw WebRTC descriptions of 2,500+ bytes are compressed down to 250–350 bytes, eliminating line wraps and formatting corruption in messaging applications.

---

## WebRTC Direct UDP Hole Punching

Regardless of whether signaling was completed via DHT room codes or manual tokens, the actual game connection always utilizes the same high-performance tunneling engine:

1. **STUN Public IP Discovery**: Both peers send a lightweight UDP packet to public STUN servers (such as `stun.cloudflare.com` or `stun.l.google.com`). The STUN servers reply with the peer's public IP address and port as seen from the open internet. No game traffic flows through STUN.
2. **Mutual Hole Punching**: Both peers simultaneously send UDP packets to each other's discovered public endpoints. These outgoing packets create stateful routing entries in residential NAT firewalls.
3. **Direct DataChannel Handshake**: Once packets penetrate the NATs, a direct peer-to-peer connection is established. Communication is encrypted with DTLS (Datagram Transport Layer Security) and streams data via SCTP (Stream Control Transmission Protocol).
4. **Zero Cloud Relays**: `playp2p` does not use TURN servers. 100% of game data travels directly along the physical internet path between the two peers.
