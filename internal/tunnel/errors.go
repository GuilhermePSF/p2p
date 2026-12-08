package tunnel

import "errors"

var (
	// ErrSessionNotInitialized is returned when attempting an operation on an uninitialized session.
	ErrSessionNotInitialized = errors.New("tunnel session is not initialized")

	// ErrPeerClosed is returned when an operation is performed on a closed peer.
	ErrPeerClosed = errors.New("tunnel peer connection is closed")
)
