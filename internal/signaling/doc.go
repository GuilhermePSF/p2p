// Package signaling implements multi-tier peer discovery and SDP token rendezvous.
//
// Discovery tiers:
//  1. BitTorrent Mainline DHT (anacrolix/dht): decentralized, zero-server rendezvous using BEP 44.
//  2. HTTPS/WSS fallback (e.g. ntfy.sh): instant pub/sub rendezvous for restricted firewall environments.
//  3. LAN UDP broadcast: instantaneous local area network discovery without internet access.
//
// Room codes:
//   - Cryptographically random Crockford Base32 codes (e.g. "CRAFT-89") generated with system entropy.
//   - Strict alphanumeric sanitization protects against directory traversal and token injection.
package signaling
