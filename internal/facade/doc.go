// Package facade provides the unified, UI-agnostic orchestration engine for p2p.
//
// The Engine acts as the central state machine and coordinator for:
//   - Session lifecycle transitions (idle -> hosting | joined -> idle)
//   - WebRTC tunnel management via package tunnel
//   - Room discovery and SDP exchange via package signaling
//   - Real-time telemetry and stats broadcasting via event channels
//
// Thread-safety invariants:
//   - All state transitions and session mutations are serialized under defaultEngine.mu (sync.RWMutex).
//   - Subscriber lists are protected independently under broadcaster.mu (sync.Mutex)
//     to prevent deadlocks during concurrent event broadcasting.
package facade
