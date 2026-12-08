// Package cli provides the headless command-line interface for Play2P.
//
// Built with Cobra, this package provides modular commands:
//   - host: exposes a local TCP port, auto-generates/copies room codes, and displays live telemetry
//   - join: connects to a remote room code and binds a local TCP proxy port
//   - ping: probes whether a remote room code is currently advertised on the signaling mesh
//
// Each command owns its own in-process facade.Engine instance directly — there is
// no background daemon or IPC layer; p2p is a single binary.
package cli
