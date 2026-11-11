package p2p

import "errors"

var (
	// ErrInvalidToken is returned when an SDP token cannot be parsed or decoded.
	ErrInvalidToken = errors.New("invalid or malformed p2p token")

	// ErrSessionNotInitialized is returned when attempting an operation on an uninitialized session.
	ErrSessionNotInitialized = errors.New("p2p session is not initialized")

	// ErrPeerClosed is returned when an operation is performed on a closed peer.
	ErrPeerClosed = errors.New("p2p peer connection is closed")
)
