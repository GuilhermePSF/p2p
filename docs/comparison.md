# Technical Comparison

How does `playp2p` compare with existing networking solutions, game mods, and tunneling utilities?

---

## Comparison Matrix

| Feature | playp2p | Essential Mod | e4mc Mod | ngrok / playit.gg | Tailscale / ZeroTier |
| :--- | :--- | :--- | :--- | :--- | :--- |
| **Network Path** | Direct P2P (UDP Hole Punching) | P2P + Closed Relay Fallback | Cloud Relay | Cloud Relay Proxy | Direct P2P (WireGuard) |
| **Ping & Latency** | Minimal (Physical internet path) | Low (or High on Relay) | Moderate to High | High (Cloud detour) | Minimal (Physical path) |
| **Central Infrastructure** | None (BitTorrent DHT + Public STUN) | High (Matchmaking & accounts) | High (Relay servers) | High (Cloud edge servers) | Moderate (Coordination plane) |
| **Admin / Root Rights** | Not required | Not required | Not required | Not required | Required (Driver installation) |
| **Virtual Network Adapters** | None | None | None | None | Required (TUN/TAP interface) |
| **Game Agnostic** | Yes (Any TCP service/game) | No (Minecraft Java only) | No (Minecraft Java only) | Yes | Yes |
| **Mod Conflicts** | None (Isolated system process) | High (JVM bytecode injection) | Low | None | None |
| **Source Code & Privacy** | 100% Open Source (GPL-3.0) | Proprietary + Telemetry | Open Source | Proprietary | Core open / Cloud closed |
| **Bandwidth / Account Limits**| Uncapped & No Accounts | Uncapped | Constrained by relay load | Tier limits / 1 tunnel | Free tier limits |

---

## Detailed Breakdown

### 1. playp2p vs. Essential Mod
- **Essential Mod** injects code into the Minecraft Java Virtual Machine (JVM) at runtime to attempt P2P matchmaking through their commercial backend. It is closed-source, bundles cosmetics and microtransactions, and modifies game internals, frequently causing crashes with custom modpacks, shaders, and optimization mods (such as Sodium and Iris).
- **playp2p** runs as an independent, lightweight OS process outside the game. It does not touch game memory, works with any game or modpack, and cannot break game updates.

### 2. playp2p vs. e4mc
- **e4mc** opens a reverse WebSocket tunnel to dedicated public relay servers maintained by the mod author. All game traffic passes through these intermediary relays. If the author's servers experience downtime, DDoS attacks, or bandwidth saturation, player connections drop or experience severe lag.
- **playp2p** connects players directly to each other. Zero game traffic passes through any third-party relay.

### 3. playp2p vs. ngrok / playit.gg
- **ngrok and playit.gg** route all TCP traffic through centralized cloud data centers. In addition to adding 40 ms to 150 ms of routing latency, free accounts enforce connection caps, single-tunnel limits, and bandwidth throttling.
- **playp2p** has no account requirements, no server hosting costs, and no bandwidth caps.

### 4. playp2p vs. Tailscale / ZeroTier
- **Tailscale and ZeroTier** are powerful full-mesh VPN tools. However, they require account creation (Google, GitHub, Microsoft) and mandatory administrator privileges (`sudo` / Admin) to install kernel-level TUN/TAP virtual network drivers on the operating system. Casual players frequently cannot or prefer not to install network drivers on shared, family, or work computers.
- **playp2p** is a self-contained portable executable. It requires no installation, no drivers, and no administrative privileges. Terminating the process leaves zero changes on the operating system.
