// Package signaling implements peer discovery and encrypted SDP token rendezvous.
//
// RoomSignaler races three transports in parallel (first valid authenticated response wins):
//  1. LAN / Wi-Fi (UDP multicast, subnet broadcast, loopback, and optional --peer unicast).
//  2. HTTPS / WSS mesh (ntfy endpoints over TLS port 443).
//  3. BitTorrent Mainline DHT (BEP 44 mutable items).
//
// All transports share a single AES-256-GCM envelope with an authenticated Unix timestamp
// (crypto.go) so room passwords protect every transport and stale sessions are rejected.
package signaling
