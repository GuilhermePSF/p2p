package protocol

import (
	"bytes"
	"compress/zlib"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"github.com/pion/webrtc/v4"
)

const (
	// OfferPrefix is prepended to offer tokens.
	OfferPrefix = "P2P-OFFER-"

	// AnswerPrefix is prepended to answer tokens.
	AnswerPrefix = "P2P-ANSWER-"

	// TokenTypeOffer identifies a compressed offer payload in binary envelopes.
	TokenTypeOffer byte = 0x01

	// TokenTypeAnswer identifies a compressed answer payload in binary envelopes.
	TokenTypeAnswer byte = 0x02

	maxDecompressedSDP = 64 * 1024 // 64 KB cap to prevent decompression bombs
)

var tokenWhitespace = strings.NewReplacer("\r", "", "\n", "", " ", "", "\t", "")

// SessionPayload represents the minimal payload serialized into an invite/answer token.
type SessionPayload struct {
	Type webrtc.SDPType `json:"t"`
	SDP  string         `json:"s"`
}

// TokenCodec handles compression, decompression, and encoding of WebRTC session descriptions.
type TokenCodec struct{}

// NewTokenCodec creates a new TokenCodec instance.
func NewTokenCodec() *TokenCodec {
	return &TokenCodec{}
}

// Encode compacts, compresses, and encodes a session description into a prefixed URL-safe Base64 token.
func (c *TokenCodec) Encode(desc webrtc.SessionDescription) (string, error) {
	rawJSON, err := json.Marshal(SessionPayload{
		Type: desc.Type,
		SDP:  CompactSDP(desc.SDP),
	})
	if err != nil {
		return "", fmt.Errorf("marshal payload: %w", err)
	}

	var buf bytes.Buffer
	zw, err := zlib.NewWriterLevel(&buf, zlib.BestCompression)
	if err != nil {
		return "", fmt.Errorf("init zlib: %w", err)
	}
	if _, err := zw.Write(rawJSON); err != nil {
		return "", fmt.Errorf("compress: %w", err)
	}
	if err := zw.Close(); err != nil {
		return "", fmt.Errorf("close zlib: %w", err)
	}

	encoded := base64.RawURLEncoding.EncodeToString(buf.Bytes())
	if desc.Type == webrtc.SDPTypeAnswer {
		return AnswerPrefix + encoded, nil
	}
	return OfferPrefix + encoded, nil
}

// cleanToken removes surrounding formatting characters and embedded whitespace from tokens.
func cleanToken(token string) string {
	return tokenWhitespace.Replace(strings.Trim(strings.TrimSpace(token), "`\"'"))
}

// Decode decompresses and decodes a prefixed token back into a webrtc.SessionDescription.
func (c *TokenCodec) Decode(token string) (desc *webrtc.SessionDescription, err error) {
	_, raw, err := trimTokenPrefix(cleanToken(token))
	if err != nil {
		return nil, err
	}
	compressed, err := decodeBase64(raw)
	if err != nil {
		return nil, ErrInvalidToken
	}

	zr, err := zlib.NewReader(bytes.NewReader(compressed))
	if err != nil {
		return nil, fmt.Errorf("%w: decompression init error: %w", ErrInvalidToken, err)
	}
	defer func() {
		if cerr := zr.Close(); cerr != nil && err == nil {
			err = fmt.Errorf("%w: close zlib reader: %w", ErrInvalidToken, cerr)
		}
	}()

	decompressed, err := io.ReadAll(io.LimitReader(zr, maxDecompressedSDP+1))
	if err != nil {
		return nil, fmt.Errorf("%w: decompress read error: %w", ErrInvalidToken, err)
	}
	if len(decompressed) > maxDecompressedSDP {
		return nil, fmt.Errorf("%w: payload exceeds maximum allowable SDP size", ErrDecompressionBomb)
	}

	var payload SessionPayload
	if err := json.Unmarshal(decompressed, &payload); err != nil {
		return nil, fmt.Errorf("%w: unmarshal error: %w", ErrInvalidToken, err)
	}
	return &webrtc.SessionDescription{Type: payload.Type, SDP: payload.SDP}, nil
}

// TokenToCompressedBytes extracts the type byte and raw compressed bytes from a canonical token.
func TokenToCompressedBytes(token string) (typeByte byte, compressed []byte, err error) {
	typeByte, raw, err := trimTokenPrefix(cleanToken(token))
	if err != nil {
		return 0, nil, err
	}
	compressed, err = decodeBase64(raw)
	if err != nil {
		return 0, nil, ErrInvalidToken
	}
	// Require canonical encoding so non-base64 test/raw strings never silently lose trailing bits.
	if base64.RawURLEncoding.EncodeToString(compressed) != raw &&
		base64.StdEncoding.EncodeToString(compressed) != raw {
		return 0, nil, ErrInvalidToken
	}
	return typeByte, compressed, nil
}

// CompressedBytesToToken reconstructs a prefixed token from its type byte and compressed bytes.
func CompressedBytesToToken(typeByte byte, compressed []byte) string {
	encoded := base64.RawURLEncoding.EncodeToString(compressed)
	if typeByte == TokenTypeAnswer {
		return AnswerPrefix + encoded
	}
	return OfferPrefix + encoded
}

func trimTokenPrefix(clean string) (typeByte byte, raw string, err error) {
	switch {
	case strings.HasPrefix(clean, OfferPrefix):
		return TokenTypeOffer, strings.TrimPrefix(clean, OfferPrefix), nil
	case strings.HasPrefix(clean, AnswerPrefix):
		return TokenTypeAnswer, strings.TrimPrefix(clean, AnswerPrefix), nil
	default:
		return 0, "", ErrInvalidToken
	}
}

func decodeBase64(s string) ([]byte, error) {
	if b, err := base64.RawURLEncoding.DecodeString(s); err == nil {
		return b, nil
	}
	return base64.StdEncoding.DecodeString(s)
}
