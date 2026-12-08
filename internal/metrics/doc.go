// Package metrics provides thread-safe real-time network telemetry tracking.
//
// Key components:
//   - StatsTracker: uses atomic counters for lock-free recording of byte transfers and connection events.
//   - Rate calculations: calculates sliding throughput rates (KB/s) and round-trip ping latency.
//   - StatsSnapshot: captures immutable point-in-time state for serialization across IPC and CLI interfaces.
package metrics
