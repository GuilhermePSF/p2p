// Package nat manages automatic router port forwarding using UPnP IGD (Internet Gateway Device).
//
// Key components:
//   - PortMapper: discovers local UPnP IGD routers and requests UDP port mappings to convert
//     restrictive home NAT into Full Cone / Open NAT, facilitating direct WebRTC hole punching.
//   - Non-blocking execution: performs router discovery with strict timeouts to ensure it never
//     delays peer connection initialization.
package nat
