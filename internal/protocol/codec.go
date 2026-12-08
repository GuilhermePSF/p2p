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
)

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

// Encode compresses and encodes a session description into a URL-safe Base64 token with an appropriate prefix.
func (c *TokenCodec) Encode(desc webrtc.SessionDescription) (string, error) {
	payload := SessionPayload{
		Type: desc.Type,
		SDP:  CompactSDP(desc.SDP),
	}

	rawJSON, err := json.Marshal(payload)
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

// CleanToken removes leading/trailing formatting characters, quotes, and newlines from tokens.
func CleanToken(token string) string {
	clean := strings.TrimSpace(token)
	clean = strings.Trim(clean, "`\"'")
	clean = strings.ReplaceAll(clean, "\r", "")
	clean = strings.ReplaceAll(clean, "\n", "")
	clean = strings.ReplaceAll(clean, " ", "")
	clean = strings.ReplaceAll(clean, "\t", "")
	return clean
}

// Decode decompresses and decodes a token back into a webrtc.SessionDescription.
func (c *TokenCodec) Decode(token string) (*webrtc.SessionDescription, error) {
	clean := CleanToken(token)
	clean = strings.TrimPrefix(clean, OfferPrefix)
	clean = strings.TrimPrefix(clean, AnswerPrefix)

	compressed, err := base64.RawURLEncoding.DecodeString(clean)
	if err != nil {
		compressed, err = base64.StdEncoding.DecodeString(clean)
		if err != nil {
			return nil, ErrInvalidToken
		}
	}

	zr, err := zlib.NewReader(bytes.NewReader(compressed))
	if err != nil {
		return nil, fmt.Errorf("%w: decompression init error: %v", ErrInvalidToken, err)
	}
	defer zr.Close()

	const maxDecompressedSDP = 64 * 1024 // 64 KB limit to prevent decompression bombs
	limitedReader := io.LimitReader(zr, maxDecompressedSDP+1)
	decompressed, err := io.ReadAll(limitedReader)
	if err != nil {
		return nil, fmt.Errorf("%w: decompress read error: %v", ErrInvalidToken, err)
	}
	if len(decompressed) > maxDecompressedSDP {
		return nil, fmt.Errorf("%w: payload exceeds maximum allowable SDP size", ErrDecompressionBomb)
	}

	var payload SessionPayload
	if err := json.Unmarshal(decompressed, &payload); err != nil {
		return nil, fmt.Errorf("%w: unmarshal error: %v", ErrInvalidToken, err)
	}

	return &webrtc.SessionDescription{
		Type: payload.Type,
		SDP:  payload.SDP,
	}, nil
}

// TokenToCompressedBytes extracts the raw compressed zlib bytes from a token without Base64 overhead.
func TokenToCompressedBytes(token string) (byte, []byte, error) {
	clean := CleanToken(token)
	var typeByte byte
	if strings.HasPrefix(clean, OfferPrefix) {
		typeByte = 0x01
		clean = strings.TrimPrefix(clean, OfferPrefix)
	} else if strings.HasPrefix(clean, AnswerPrefix) {
		typeByte = 0x02
		clean = strings.TrimPrefix(clean, AnswerPrefix)
	} else {
		return 0, nil, ErrInvalidToken
	}

	compressed, err := base64.RawURLEncoding.DecodeString(clean)
	if err != nil {
		compressed, err = base64.StdEncoding.DecodeString(clean)
		if err != nil {
			return 0, nil, ErrInvalidToken
		}
	}
	return typeByte, compressed, nil
}

// CompressedBytesToToken reconstructs a full token from type byte and raw compressed zlib bytes.
func CompressedBytesToToken(typeByte byte, compressed []byte) string {
	encoded := base64.RawURLEncoding.EncodeToString(compressed)
	if typeByte == 0x02 {
		return AnswerPrefix + encoded
	}
	return OfferPrefix + encoded
}

// Global convenience wrappers
var defaultCodec = NewTokenCodec()

// EncodeSession compresses and encodes an SDP into a token.
func EncodeSession(desc webrtc.SessionDescription) (string, error) {
	return defaultCodec.Encode(desc)
}

// DecodeSession decodes and decompresses a token back into an SDP.
func DecodeSession(token string) (*webrtc.SessionDescription, error) {
	return defaultCodec.Decode(token)
}
