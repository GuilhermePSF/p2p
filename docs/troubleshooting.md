# Troubleshooting & Network Diagnostics

Common network configurations, NAT limitations, and error resolutions when running `p2p`.

---

## Understanding NAT Types & Hole Punching

WebRTC UDP hole punching relies on how residential routers map internal private IP addresses to public internet addresses.

| NAT Type | Behavior | Hole Punching Success Rate |
| :--- | :--- | :--- |
| **Full Cone NAT** | Mappings are persistent for any remote host | ~100% |
| **Address-Restricted Cone** | Outbound packet to a destination IP allows replies from any port on that IP | 95%+ |
| **Port-Restricted Cone** | Outbound packet to a destination IP:port allows replies only from that exact IP:port | 90%+ |
| **Symmetric NAT** | Allocates a new random external port for every unique destination endpoint | Difficult between two Symmetric NATs |

### Symmetric NAT & mitigations
If both peers are behind strict Symmetric NAT (common on cellular hotspots), standard hole punching can't predict the remote port mapping. `p2p` mitigates this automatically:

- **UPnP port mapping**: if either peer's router supports UPnP/NAT-PMP, that peer becomes Full Cone/Open NAT, which makes hole punching reliable even if the other peer is on a strict mobile NAT.
- **Dual-stack IPv6**: native IPv6 candidates bypass NAT entirely where both ends have it.
- **Port 443 STUN**: a STUN server reachable on port 443 helps on networks with restrictive egress firewalls.
- **Optional TURN relay**: for double-NAT-to-double-NAT cases with neither UPnP nor IPv6, set:
  ```bash
  export PLAYP2P_TURN_SERVER="turn:openrelay.metered.ca:443"
  export PLAYP2P_TURN_USER="openrelayproject"
  export PLAYP2P_TURN_PASS="openrelayproject"
  ./bin/p2p host -p 8080
  ```

---

## Common Issues

### Room code not resolving
- **Symptom**: `join` keeps searching for longer than expected or times out.
- **Cause**: likely a network blocking BitTorrent DHT UDP traffic via DPI (campus/corporate/hotel Wi-Fi), or the host and join commands used different room codes.
- **Fix**:
  1. `p2p` automatically races the WSS mesh over TLS port 443 alongside the DHT; on DHT-blocking networks it resolves there instead, usually within 500ms.
  2. Same subnet resolves via LAN multicast in under 10ms regardless.
  3. Double-check the room code matches exactly on both sides — a stale or mistyped code can resolve to someone else's (or your own earlier test's) leftover offer still cached on the DHT, which connects but goes nowhere.

### `bind: address already in use`
- **Cause**: another process is already listening on the requested local port.
- **Fix**: pick a different `--port`/`-p` value on `join` (or `host`), and point your client at that port instead.

### Connection accepted but then resets / hangs
- **Cause**: the host's target service isn't actually listening on the port being tunneled, or the tunnel went idle long enough to hit a transient ICE blip.
- **Fix**: confirm the target service is running on the host before a peer connects; `p2p host` warns at startup if nothing is listening yet. If it persists after confirming the service is up, it's worth filing as a bug — recent fixes already addressed two related causes (a context-lifetime bug killing join sessions early, and treating a transient `Disconnected` ICE state as fatal).

### Windows Firewall blocks incoming packets
- **Fix**: Windows Settings → Privacy & Security → Windows Security → Firewall & network protection → Allow an app through firewall → locate `p2p.exe` and check both Private and Public.

---

## Log Inspection

`p2p` logs to standard output/error with severity tags (`[INFO]`, `[P2P]`, `[WARN]`, `[ERROR]`) — both in headless CLI mode and when the GUI is launched from a terminal.
