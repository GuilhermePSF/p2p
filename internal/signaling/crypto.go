package signaling

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"math"
	"strings"
	"time"

	"github.com/GuilhermePSF/p2p/internal/protocol"
)

const (
	timestampBytes    = 8
	maxClockSkew      = 1 * time.Minute
	wssEnvelopePrefix = "P2P-WSS-1:"
)

// OfferTag returns a short deterministic tag binding answers to a specific offer token.
func OfferTag(offerToken string) string {
	sum := sha256.Sum256([]byte(offerToken))
	return hex.EncodeToString(sum[:4])
}

// DeriveRoomKeys returns a deterministic Ed25519 keypair and public key bytes from a room code.
func DeriveRoomKeys(roomCode string) (privKey ed25519.PrivateKey, pub32 [32]byte) {
	clean := strings.ToUpper(strings.TrimSpace(roomCode))
	seed := sha256.Sum256([]byte("p2p:v1:room:" + clean))
	privKey = ed25519.NewKeyFromSeed(seed[:])
	if pub, ok := privKey.Public().(ed25519.PublicKey); ok {
		copy(pub32[:], pub)
	}
	return privKey, pub32
}

// sessionKey derives the AES-256-GCM key from the room code and optional password.
func sessionKey(roomCode, password string) [32]byte {
	clean := strings.ToUpper(strings.TrimSpace(roomCode))
	return sha256.Sum256([]byte("p2p:v1:dht-payload:" + clean + ":" + password))
}

// SealToken compresses, timestamps, and encrypts a token into a single authenticated format
// shared across LAN, WSS, and DHT: typeByte (1) || nonce (12) || GCM(ts_be_8 || body, aad=[typeByte]).
func SealToken(roomCode, password, token string, now time.Time) ([]byte, error) {
	typeByte, body, err := protocol.TokenToCompressedBytes(token)
	if err != nil {
		typeByte = 0x00
		body = []byte(token)
	}

	key := sessionKey(roomCode, password)
	block, err := aes.NewCipher(key[:])
	if err != nil {
		return nil, fmt.Errorf("cipher init: %w", err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("gcm init: %w", err)
	}

	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return nil, fmt.Errorf("nonce gen: %w", err)
	}

	plaintext := make([]byte, timestampBytes+len(body))
	unixSec := max(now.Unix(), 0)
	binary.BigEndian.PutUint64(plaintext[:timestampBytes], uint64(unixSec))
	copy(plaintext[timestampBytes:], body)

	sealed := gcm.Seal(nil, nonce, plaintext, []byte{typeByte})
	out := make([]byte, 1+len(nonce)+len(sealed))
	out[0] = typeByte
	copy(out[1:], nonce)
	copy(out[1+len(nonce):], sealed)
	return out, nil
}

// OpenToken authenticates, decrypts, and validates freshness and prefix of a sealed token.
// When maxAge > 0, expired timestamps or far-future timestamps (> maxClockSkew) are rejected.
func OpenToken(roomCode, password string, data []byte, expectedPrefix string, maxAge time.Duration, now time.Time) (string, error) {
	token, _, err := OpenTokenWithTime(roomCode, password, data, expectedPrefix, maxAge, now)
	return token, err
}

// OpenTokenWithTime behaves like OpenToken and also returns the embedded Unix timestamp.
func OpenTokenWithTime(roomCode, password string, data []byte, expectedPrefix string, maxAge time.Duration, now time.Time) (token string, ts int64, err error) {
	if len(data) < 1 {
		return "", 0, errors.New("payload empty")
	}
	typeByte := data[0]

	key := sessionKey(roomCode, password)
	block, err := aes.NewCipher(key[:])
	if err != nil {
		return "", 0, fmt.Errorf("cipher init: %w", err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", 0, fmt.Errorf("gcm init: %w", err)
	}

	nonceSize := gcm.NonceSize()
	if len(data) < 1+nonceSize {
		return "", 0, errors.New("payload too short for nonce")
	}

	plaintext, err := gcm.Open(nil, data[1:1+nonceSize], data[1+nonceSize:], []byte{typeByte})
	if err != nil {
		return "", 0, fmt.Errorf("decrypt payload: %w", err)
	}
	if len(plaintext) < timestampBytes {
		return "", 0, errors.New("payload missing timestamp")
	}

	rawTS := binary.BigEndian.Uint64(plaintext[:timestampBytes])
	if rawTS > math.MaxInt64 {
		return "", 0, errors.New("token timestamp out of range")
	}
	ts = int64(rawTS)

	if maxAge > 0 {
		age := now.Sub(time.Unix(ts, 0))
		if age > maxAge {
			return "", 0, errors.New("token expired")
		}
		if age < -maxClockSkew {
			return "", 0, errors.New("token timestamp too far in future")
		}
	}

	body := plaintext[timestampBytes:]
	if typeByte == 0x00 {
		token = string(body)
	} else {
		token = protocol.CompressedBytesToToken(typeByte, body)
	}
	if expectedPrefix != "" && !strings.HasPrefix(token, expectedPrefix) {
		return "", 0, errors.New("token prefix mismatch")
	}
	return token, ts, nil
}

// SealWssEnvelope encodes a sealed token as a prefixed URL-safe ASCII string for ntfy.
func SealWssEnvelope(roomCode, password, token string, now time.Time) (string, error) {
	raw, err := SealToken(roomCode, password, token, now)
	if err != nil {
		return "", err
	}
	return wssEnvelopePrefix + base64.RawURLEncoding.EncodeToString(raw), nil
}

// OpenWssEnvelope decodes and validates a prefixed WSS envelope.
func OpenWssEnvelope(roomCode, password, envelope, expectedPrefix string, maxAge time.Duration, now time.Time) (string, error) {
	token, _, err := OpenWssEnvelopeWithTime(roomCode, password, envelope, expectedPrefix, maxAge, now)
	return token, err
}

// OpenWssEnvelopeWithTime behaves like OpenWssEnvelope and also returns the embedded Unix timestamp.
func OpenWssEnvelopeWithTime(roomCode, password, envelope, expectedPrefix string, maxAge time.Duration, now time.Time) (token string, ts int64, err error) {
	if !strings.HasPrefix(envelope, wssEnvelopePrefix) {
		return "", 0, errors.New("invalid wss envelope prefix")
	}
	raw, err := base64.RawURLEncoding.DecodeString(strings.TrimPrefix(envelope, wssEnvelopePrefix))
	if err != nil {
		return "", 0, fmt.Errorf("decode wss envelope: %w", err)
	}
	return OpenTokenWithTime(roomCode, password, raw, expectedPrefix, maxAge, now)
}
