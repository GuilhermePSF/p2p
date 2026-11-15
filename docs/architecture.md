# Network Architecture

`playp2p` creates a high-performance, transparent TCP-over-WebRTC bridge. This document outlines how game packets travel between local TCP sockets and encrypted WebRTC DataChannels.

---

## High-Level Topology

In a standard gaming setup, the host machine runs the game server (e.g. Minecraft on port `25565`), and the player machine runs the game client.

```mermaid
graph LR
    subgraph Player Machine
        Client[Game Client] <-->|TCP localhost:25565| Loopback[playp2p Join Peer]
    end

    subgraph Direct Internet Path
        Loopback <-->|Direct P2P UDP Hole Punching| HostPeer[playp2p Host Peer]
    end

    subgraph Host Machine
        HostPeer <-->|TCP localhost:25565| Server[Local Game Server]
    end
```

1. **Player side**: The player points their game to `127.0.0.1:25565`. `playp2p` accepts the incoming TCP socket locally.
2. **Tunnel transport**: `playp2p` slices the raw TCP byte stream into 32 KB chunks and transmits them over an encrypted WebRTC DataChannel (DTLS/SCTP) directly to the host's public UDP endpoint.
3. **Host side**: The host's `playp2p` process receives the chunks, reconstructs the stream, and writes it directly to the host's local game server socket.
4. **Return path**: Server replies flow symmetrically in reverse.

---

## Dynamic DataChannel Multiplexing

TCP-based games such as Minecraft do not maintain a single static TCP connection:
- **Server List Ping**: The game client opens a rapid, temporary TCP connection to fetch the server icon, MOTD, player count, and ping, closing the socket immediately afterwards.
- **Player Authentication & Login**: Clicking "Join Server" opens a separate, persistent TCP connection for login negotiation and world data streaming.
- **Multiple Players**: Each concurrent player connection represents a distinct TCP stream.

### One DataChannel Per TCP Socket

Rather than funneling all TCP streams into a single serialized queue (which would introduce head-of-line blocking if one packet is delayed), `playp2p` dynamically multiplexes a dedicated WebRTC DataChannel for each active TCP connection:

```mermaid
graph TD
    subgraph WebRTC Connection
        ControlChan["'control' DataChannel (Heartbeat & RTT)"]
        Stream1["'stream-1' DataChannel (Server List Ping)"]
        Stream2["'stream-2' DataChannel (Player 1 Connection)"]
        StreamN["'stream-N' DataChannel (Player N Connection)"]
    end
```

- **Control Channel (`control`)**: A dedicated ordered channel used exclusively for system control messages and periodic ping/pong heartbeats to calculate round-trip time (RTT).
- **Stream Channels (`stream-<id>`)**: When a local TCP connection is accepted on the client's loopback listener, `playp2p` creates a new DataChannel labeled with an incrementing integer ID.
- **Failure Isolation**: If a ping connection is closed by the game client, only that specific DataChannel is terminated. The main P2P tunnel, control heartbeats, and other player sessions continue unaffected.

---

## Low-Latency Network Pipeline

Standard TCP sockets and user-space forwarding can introduce significant latency if not configured properly. `playp2p` incorporates several low-level optimizations:

### 1. Disabling Nagle's Algorithm (`TCP_NODELAY`)
By default, the operating system kernel buffers small TCP packets (Nagle's algorithm) to consolidate network packets. For multiplayer games where player inputs and entity updates are sent continuously in small chunks, this introduces an artificial delay of 40 ms to 200 ms.

`playp2p` explicitly enables `TCP_NODELAY` on:
- The client loopback listener sockets.
- The outbound connection to the host game server.

Packets are flushed onto the wire immediately without kernel buffering.

### 2. Zero-Allocation Buffer Pooling (`sync.Pool`)
Streaming continuous game chunks at high throughput can stress the Go garbage collector if byte buffers are repeatedly allocated on the heap.

`playp2p` manages byte buffers through Go's `sync.Pool`:
- Fixed-size 32 KB byte slices are recycled across read/write cycles.
- Memory allocations during active tunnel streaming drop to virtually zero.
- GC pause times remain negligible (< 0.05 ms), preventing stutter or frame drops during gameplay.

### 3. SCTP Tuning
WebRTC DataChannels run atop SCTP (Stream Control Transmission Protocol) over DTLS. `playp2p` configures DataChannels with:
- **Ordered Delivery**: Preserves packet order matching standard TCP stream semantics.
- **Max Packet Lifetime**: Uncapped to ensure reliable retransmission of world chunks and critical game state.

---

## Security Architecture

1. **DTLS 1.2 / 1.3 Transport Encryption**: All UDP packets traversing the internet between peers are encrypted end-to-end using Datagram Transport Layer Security (DTLS). Eavesdroppers or internet service providers can only see encrypted UDP datagrams.
2. **AES-256-GCM Signaling Privacy**: When using BitTorrent DHT signaling, SDP tokens containing candidate IP addresses are encrypted with AES-256-GCM using keys derived from the room code. Public DHT nodes cannot inspect room contents.
3. **No Inbound Open Ports**: Because connections are established via UDP hole punching, the host does not need to expose a permanent open listening port on their home router firewall.
