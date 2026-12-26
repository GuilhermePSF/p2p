# p2p

A personal project I built to learn networking, WebRTC, and Go. `p2p` connects two machines directly over WebRTC DataChannels (no VPN drivers, no background daemon, no custom relay server) and forwards any local TCP port across that tunnel. It builds as a single pure-Go binary (`CGO_ENABLED=0`) with a CLI and a pixel-art desktop GUI.

## Will it work on my network?

`p2p` connects without a relay when:

1. **At least one side can accept incoming UDP** (real public IP with UPnP or easy NAT, same LAN, or IPv6).
2. **The OS firewall lets those UDP packets in.**
3. **The other side's network allows outgoing UDP.**

| Peer A | Peer B | Connects directly? |
| :--- | :--- | :--- |
| Same Wi-Fi | Same Wi-Fi | Yes (unless OS firewall drops UDP) |
| Normal home (easy NAT) | Normal home or strict NAT | Usually yes |
| Strict home + UPnP (no CGNAT) | Mobile data / strict NAT | Yes (tested in [Field Notes](field-notes.md)) |
| Normal home + UPnP (no CGNAT) | `eduroam` / campus Wi-Fi | Usually yes (if campus allows outbound UDP) |
| Strict / CGNAT (no UPnP) | Strict / CGNAT (no UPnP) | No, needs `P2P_TURN_SERVER` |
| Both have public IPv6 | Both have public IPv6 | Yes (unless firewall drops UDP) |

Each host instance is **1-to-1**. To host several friends at once, run separate `p2p host` processes pointing at the same local port with different room codes.

## Pages

- [How It Works](how-it-works.md): problems I hit and how I solved them.
- [Field Notes](field-notes.md): real Wi-Fi to mobile data tests, CGNAT, firewall issues, and troubleshooting.
- [README](https://github.com/GuilhermePSF/p2p#readme) | [INSTALL.md](https://github.com/GuilhermePSF/p2p/blob/main/INSTALL.md) | [USAGE.md](https://github.com/GuilhermePSF/p2p/blob/main/USAGE.md) | [SECURITY.md](https://github.com/GuilhermePSF/p2p/blob/main/SECURITY.md)
