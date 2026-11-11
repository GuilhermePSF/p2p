package p2p

import (
	"bytes"
	"compress/zlib"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/pion/webrtc/v4"
)

// SessionData packages the session description along with any trickled candidates.
type SessionData struct {
	Type webrtc.SDPType `json:"t"`
	SDP  string         `json:"s"`
}

// EncodeSession compresses and encodes an SDP into a short, URL-safe Base64 token.
func EncodeSession(desc webrtc.SessionDescription) (string, error) {
	data := SessionData{
		Type: desc.Type,
		SDP:  desc.SDP,
	}

	rawJSON, err := json.Marshal(data)
	if err != nil {
		return "", fmt.Errorf("marshal session: %w", err)
	}

	var buf bytes.Buffer
	zw, err := zlib.NewWriterLevel(&buf, zlib.BestCompression)
	if err != nil {
		return "", fmt.Errorf("zlib init: %w", err)
	}
	if _, err := zw.Write(rawJSON); err != nil {
		return "", fmt.Errorf("zlib write: %w", err)
	}
	if err := zw.Close(); err != nil {
		return "", fmt.Errorf("zlib close: %w", err)
	}

	encoded := base64.RawURLEncoding.EncodeToString(buf.Bytes())
	prefix := "P2P-OFFER-"
	if desc.Type == webrtc.SDPTypeAnswer {
		prefix = "P2P-ANSWER-"
	}
	return prefix + encoded, nil
}

// DecodeSession decodes and decompresses a short Base64 token back into an SDP.
func DecodeSession(token string) (*webrtc.SessionDescription, error) {
	token = strings.TrimSpace(token)
	token = strings.TrimPrefix(token, "P2P-OFFER-")
	token = strings.TrimPrefix(token, "P2P-ANSWER-")

	compressed, err := base64.RawURLEncoding.DecodeString(token)
	if err != nil {
		// Fallback to standard base64 if needed
		compressed, err = base64.StdEncoding.DecodeString(token)
		if err != nil {
			return nil, errors.New("invalid token encoding")
		}
	}

	zr, err := zlib.NewReader(bytes.NewReader(compressed))
	if err != nil {
		return nil, fmt.Errorf("zlib reader: %w", err)
	}
	defer zr.Close()

	decompressed, err := io.ReadAll(zr)
	if err != nil {
		return nil, fmt.Errorf("zlib read: %w", err)
	}

	var data SessionData
	if err := json.Unmarshal(decompressed, &data); err != nil {
		return nil, fmt.Errorf("unmarshal session: %w", err)
	}

	return &webrtc.SessionDescription{
		Type: data.Type,
		SDP:  data.SDP,
	}, nil
}
