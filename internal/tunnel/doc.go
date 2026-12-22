// Package tunnel manages WebRTC peer connections, SCTP DataChannels, and low-latency TCP socket streaming.
//
// Key components:
//   - HostPeer: creates WebRTC offer, waits for answer, and proxies incoming player DataChannels to local game port.
//   - ClientPeer: connects to WebRTC offer, creates answer, and exposes local TCP listening port for game client.
//   - PipeDataChannelWithInitial: bidirectional zero-allocation byte streamer between net.Conn and webrtc.DataChannel.
//   - Heartbeat: dedicated control channel measuring real-time round-trip latency (RTT ping).
//
// Performance characteristics:
//   - Uses sync.Pool buffer reuse to prevent GC allocations during streaming.
//   - Automatically configures TCP_NODELAY and socket buffer tuning for low gaming latency.
package tunnel
