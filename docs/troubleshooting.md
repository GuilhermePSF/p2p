# Troubleshooting & Network Diagnostics

This guide covers common network configurations, NAT limitations, and error resolutions when running `playp2p`.

---

## Understanding NAT Types & Hole Punching

WebRTC UDP hole punching relies on how residential routers map internal private IP addresses to public internet addresses.

| NAT Type | Behavior | Hole Punching Success Rate |
| :--- | :--- | :--- |
| **Full Cone NAT** | Mappings are persistent for any remote host | 100% |
| **Address-Restricted Cone** | Outbound packet to destination IP allows replies from any port on that IP | 95%+ |
| **Port-Restricted Cone** | Outbound packet to destination IP:Port allows replies only from that exact IP:Port | 90%+ |
| **Symmetric NAT** | Allocates a completely new random external port for every unique destination endpoint | Difficult between two Symmetric NATs |

### Symmetric NAT Handling
If both the host and the player are behind strict **Symmetric NAT** (common on cellular/mobile hotspots and some corporate networks), standard UDP hole punching cannot predict the remote port mappings.

**Mitigations for Symmetric NAT**:
1. **Asymmetric Pairings**: Hole punching succeeds if at least one participant is behind a Cone NAT or has a direct public IP. Have the player with standard residential broadband host the room.
2. **UPnP (Universal Plug and Play)**: Ensure UPnP is enabled in your home router settings so `playp2p` can map external ports directly.
3. **Single Port Forward**: If both players have Symmetric NAT, having the host forward a single UDP port on their router allows incoming connections immediately.

---

## Common Issues & Solutions

### 1. "Room not found on BitTorrent DHT: context deadline exceeded"
- **Cause**: The player attempted to join before the host's offer finished announcing on the DHT network, or UDP port 6881 is filtered by the ISP.
- **Resolution**:
  1. Ensure the host clicks **Create Room** first and wait 5 to 10 seconds before the player clicks **Join Room**.
  2. Verify that the 6-character room code matches exactly.
  3. If your ISP throttles or blocks BitTorrent DHT traffic, switch to **Manual Token Mode** in the interface to exchange invite codes directly.

### 2. "bind: address already in use"
- **Cause**: Another application or local game instance is already listening on the requested port (typically `25565`).
- **Resolution**:
  - In the Join panel, change the **Local Port** to another number (e.g. `25566`).
  - In your game client, connect to `127.0.0.1:25566`.

### 3. Game Client Shows "Connection Refused"
- **Cause**: The P2P tunnel is connected, but the host's game server is not currently running or listening on the specified game port.
- **Resolution**:
  1. Confirm the game server is launched on the host machine before players attempt to connect.
  2. For Minecraft "Open to LAN", verify that the 5-digit port displayed in the in-game chat was entered correctly in the host's PlayP2P panel.

### 4. Windows Firewall Blocks Incoming Packets
- **Cause**: Windows Defender Firewall blocked `playp2p` when first launched.
- **Resolution**:
  1. Open Windows Settings -> **Privacy & Security** -> **Windows Security** -> **Firewall & network protection**.
  2. Click **Allow an app through firewall**.
  3. Locate `playp2p.exe` and ensure both **Private** and **Public** checkboxes are checked.

---

## Log Inspection

Detailed diagnostic logs can be inspected:
- **Web GUI**: Scroll to the System Logs panel at the bottom of the interface.
- **TUI**: View real-time logs in the bottom viewport of the dashboard.
- **Headless CLI**: Logs are output directly to standard error with timestamps and severity tags (`[INFO]`, `[P2P]`, `[WARN]`, `[ERROR]`).
