package protocol

import "errors"

var (
	// ErrInvalidToken is returned when an offer or answer token cannot be parsed or decoded.
	ErrInvalidToken = errors.New("invalid session token format or prefix")

	// ErrDecompressionBomb is returned when decompressed SDP token payload exceeds the safety threshold.
	ErrDecompressionBomb = errors.New("decompression payload exceeded safety limit")
)
