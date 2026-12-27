# Field Notes & Troubleshooting

These are notes from testing `p2p` between two real Linux machines: one on home Wi-Fi and one on mobile data (USB tether). It covers why each run passed or failed, what I changed, and what to check when a tunnel won't connect.

## Test setup

- **Machine 1 (host):** NixOS on home Wi-Fi (`192.168.1.10`), router `192.168.1.1`, real public IPv4 `203.0.113.10` (example IP, matched `curl -4 https://api.ipify.org`, so no ISP double-NAT), plus global IPv6.
- **Machine 2 (join):** USB-tethered mobile data, IPv4-only (`ipv6=0`), carrier IP `198.51.100.20` (example IP, CGNAT).
- **Target service:** `python3 -m http.server 8080 --bind 127.0.0.1` on Machine 1; `curl -I http://127.0.0.1:8081` on Machine 2.

## Results

| Run | Setup | Result | What happened |
| :--- | :--- | :--- | :--- |
| `MOB-TEST-4` | Same Wi-Fi, NixOS `firewall.service` on | Failed after 90s | NixOS's default firewall silently dropped incoming UDP packets, even on LAN. |
| `MOB-TEST-6` | Same Wi-Fi, NixOS `firewall.service` off | Connected in 1s, `8-13 ms` RTT, `HTTP 200` | Signaling and WebRTC worked; the OS firewall was the only blocker. |
| `MOB-TEST-7` | Home Wi-Fi to mobile data, router UPnP off | Failed (`stream-1` timed out in 30s) | Both the home router and the mobile carrier behaved like strict (symmetric) NATs. |
| `MOB-TEST-8` | Home Wi-Fi to mobile data, router UPnP on | Failed after 90s | Router mapped port `59608`, but the offer didn't put it ahead of `CompactSDP`'s 2-per-IP `srflx` cap. |
| `MOB-TEST-10` | Home Wi-Fi to mobile data, UPnP on + fix (`ef7f119`) | Connected in ~2s, `25-28 ms` RTT, `HTTP 200` | Putting `203.0.113.10:38268` first let both strict NATs connect with no relay. |
| Follow-up | Disconnect, reconnect (same room), and Ebitengine GUI | Worked | Host released `38268`, mapped `46693`, advertised it, and re-armed cleanly. |
| Linux host + Windows peer | Cross-compiled `bin/p2p.exe` (`c9f9bbb`), Bun server on port `3000` | Worked (a bit slow) | Windows peer opened the Bun page directly in their browser over the tunnel. |

## What the `-v` logs showed (`MOB-TEST-10`)

Once I printed every `srflx` endpoint under `-v`, the bug was obvious:

```text
# Machine 1 (home Wi-Fi) — public/LAN IPs replaced with RFC 5737 examples
UPnP: Router port 38268 mapped successfully to 192.168.1.10:38268 (WAN IP: 203.0.113.10)
UPnP: Advertised mapped candidate 203.0.113.10:38268
Local ICE candidates: host=18 srflx=43 relay=0 (ipv4=29 ipv6=32)
  srflx=[203.0.113.10:38268, 203.0.113.10:50839, 203.0.113.10:50839, 203.0.113.10:35905, ...]

# Machine 2 (mobile data)
Local ICE candidates: host=4 srflx=14 relay=0 (ipv4=18 ipv6=0)
  srflx=[198.51.100.20:54587, 198.51.100.20:54587, 198.51.100.20:54564, 198.51.100.20:54586, ...]
```

Both sides picked a different random external port for each STUN server:

- Home router (STUN): `50839`, `35905`, `44687`
- Mobile carrier (STUN): `54587`, `54564`, `54586`

Hole punching can't guess two random ports at once. UPnP solved it because the home router held `203.0.113.10:38268` open to `192.168.1.10:38268`. Prepending it meant `CompactSDP` kept that address instead of two random STUN ports.

### Fixes from these tests

1. **Wait for UPnP and put it first** (`internal/tunnel/session.go`): wait up to `1.5s` for the parallel UPnP mapping, then prepend `<externalIP>:<boundPort>` as the first ICE candidate.
2. **Parallel UPnP discovery** (`internal/nat/upnp.go`): query `WANIPConnection1` and `WANPPPConnection1` in parallel with a `3s` timeout so neither starves the other's `>=1s` SSDP timeout.
3. **Offer-bound signaling and cleaner re-arm** (`internal/signaling`, `internal/facade`): bind answers to the active offer tag, pick the newest replayed WSS offer, stop polling once an answer is applied, and back off on flaky WS mirrors.
4. **Better `-v` output**: print `srflx=[ip:port, ...]` on local and remote SDPs, and wait until the WebRTC handshake finishes before printing "Connected".

### Quirks seen on public `ntfy` mirrors

In `-v` logs, `ntfy.envs.net`, `ntfy.tedomum.fr`, and `ntfy.adminforge.de` often returned `websocket: bad handshake`, and `ntfy.sh` over IPv6 returned `connection refused`. Because `p2p` races multiple endpoints with HTTP polling, `ntfy.sh` over IPv4 still resolved rooms in under 1 second.

## Troubleshooting

See the compatibility table on the [overview page](index.md#will-it-work-on-my-network). If a tunnel doesn't connect, check these in order:

### 1. OS firewall

- **NixOS / Linux:** strict default firewalls silently drop incoming UDP (even on the same LAN). Both sides sit on `P2P Connection State: connecting` and fail after ~90s (or `stream-1 did not open within 30s`). To test it, stop the firewall briefly (e.g. `sudo systemctl stop firewall` on NixOS), confirm it connects, then turn it back on (`sudo systemctl start firewall`).
- **Windows:** Windows Defender Firewall normally asks to allow `p2p.exe` on first launch. If you clicked Cancel, allow it under Windows Security > Firewall & network protection > Allow an app through firewall (Private and Public). Tested joining a Linux host with the cross-compiled `p2p.exe` (`c9f9bbb`): worked, including opening a Bun dev server on port `3000` in the Windows browser (felt a bit slow).

### 2. CGNAT

Normally your house gets its own public IP. With **CGNAT** (Carrier-Grade NAT), your ISP shares one public IP across many customers, like a second router you don't control. UPnP won't work on that side.

- Almost always CGNAT: mobile data (4G/5G/hotspot), Starlink, hotel/cafe Wi-Fi, some newer fiber ISPs.
- Usually a real public IP: traditional home cable/DSL/fiber plans.
- Quick check: compare your router's WAN IP with `curl -4 https://api.ipify.org`. If they differ (or the WAN IP is in `100.64.x.x` to `100.127.x.x`), that side is behind CGNAT.

If both sides are behind strict NAT or CGNAT with no UPnP and no IPv6, set a TURN relay (public demo relays are rate-limited and untrusted for metadata, though payload traffic stays DTLS-encrypted; a self-hosted `coturn` works best):

```bash
export P2P_TURN_SERVER="turn:your-turn-server.example:443"
export P2P_TURN_USER="your-user"
export P2P_TURN_PASS="your-pass"
./bin/p2p host -p 8080
```

### 3. Common errors

- **Room code not resolving:** check that both sides use the exact same room code. If the network blocks DHT UDP, `p2p` falls back to WSS over TLS port 443.
- **Different local port chosen on `join`:** if your requested `--port` is already busy, `p2p join` falls back to the next free port (`port+1..port+9`, or an ephemeral port) and prints the actual `Local port` bound.
- **Connection accepted, then resets or hangs:** check that the target service is listening on the host's port (`p2p host` warns at startup if nothing is listening yet).

## Reading `-v` logs

Pass `-v` or `--verbose` to `p2p host` or `p2p join` to print debug logs to stderr:

- `UPnP: Router port <port> mapped successfully ...` and `UPnP: Advertised mapped candidate <ip>:<port>`: UPnP worked and the mapped port is first in the SDP.
- `Local/Remote ICE candidates: ... srflx=[...]`: different ports for the same IP mean that side is behind a strict (symmetric) NAT.
- `Resolved offer/answer ... via LAN|WSS|DHT`: shows which signaling transport won.
