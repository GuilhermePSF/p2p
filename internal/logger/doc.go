// Package logger implements an in-memory thread-safe circular log buffer with pub/sub broadcasting.
//
// Key features:
//   - Circular buffer: retains the most recent N log entries (default 500) to bound memory consumption.
//   - Subscription: allows IPC SSE handlers and terminal streamers to observe real-time log events.
//   - Multi-level logging: Debug, Info, Conn, Data, Warn, Error, and P2P log levels.
package logger
