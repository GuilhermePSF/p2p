// Package protocol handles compression, encoding, and serialization of WebRTC session tokens.
//
// Key components:
//   - TokenCodec: compresses SDP JSON with zlib (BestCompression) and encodes with raw URL-safe Base64.
//   - Token format: prepended with human-readable prefixes ("P2P-OFFER-" or "P2P-ANSWER-").
//   - Decompression security: enforces maximum decompressed size limits to prevent zip-bomb denial of service.
package protocol
