# Security Policy & Disclaimer

## Project Disclaimer

p2p is a personal project built to learn networking, distributed hash tables, and Go.

Traffic is encrypted with WebRTC (DTLS/SCTP) and signaling payloads (LAN, WSS, and DHT) use AES-256-GCM, but opening network tunnels between machines always carries risk.

I am not a security professional or an expert in network exploitation. I cannot guarantee this software is 100% bug-free or secure. You run it at your own risk.

If you find security flaws, report them so they can be fixed.

---

## Reporting Vulnerabilities

If you find a security issue (memory leak, crash, injection, encryption bug, DHT abuse):

Please include:
1. Environment (OS, Go version, NAT setup).
2. Steps to reproduce.
3. Minimal proof of concept or network capture (.pcap).
4. What happened vs what should happen.
5. Suggested fix if you have one.

Open an issue on GitHub or email me at guilhermepsf23@gmail.com.
