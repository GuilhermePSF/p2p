package signaling

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/GuilhermePSF/p2p/internal/protocol"
)

// DeriveRoomKeys returns a deterministic Ed25519 keypair and public key bytes from a human-readable room code.
func DeriveRoomKeys(roomCode string) (ed25519.PrivateKey, [32]byte) {
	clean := strings.ToUpper(strings.TrimSpace(roomCode))
	seed := sha256.Sum256([]byte("p2p:v1:room:" + clean))
	privKey := ed25519.NewKeyFromSeed(seed[:])
	pubKey := privKey.Public().(ed25519.PublicKey)
	var pub32 [32]byte
	copy(pub32[:], pubKey)
	return privKey, pub32
}

// sessionKey derives the payload encryption key from room code and optional password.
// An empty password still yields a room-only key, keeping zero-password rooms working.
func sessionKey(roomCode, password string) [32]byte {
	clean := strings.ToUpper(strings.TrimSpace(roomCode))
	return sha256.Sum256([]byte("p2p:v1:dht-payload:" + clean + ":" + password))
}

// PackDHTToken serializes and encrypts a token into an ultra-compact binary payload fitting well within BEP 44's 1000-byte limit.
// password is optional; when set, it gates decryption so knowing the room code alone is not enough.
func PackDHTToken(roomCode, password, token string) ([]byte, error) {
	typeByte, compressed, err := protocol.TokenToCompressedBytes(token)
	if err != nil {
		typeByte = 0x00
		compressed = []byte(token)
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

	encrypted := gcm.Seal(nil, nonce, compressed, nil)
	result := make([]byte, 1+len(nonce)+len(encrypted))
	result[0] = typeByte
	copy(result[1:], nonce)
	copy(result[1+len(nonce):], encrypted)
	return result, nil
}

// UnpackDHTToken decrypts and reconstructs a token from its binary DHT representation.
// password must match what the publisher used, or decryption fails (authentication).
func UnpackDHTToken(roomCode, password string, data []byte) (string, error) {
	if len(data) < 1 {
		return "", errors.New("dht data empty")
	}
	typeByte := data[0]

	key := sessionKey(roomCode, password)
	block, err := aes.NewCipher(key[:])
	if err != nil {
		return "", fmt.Errorf("cipher init: %w", err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", fmt.Errorf("gcm init: %w", err)
	}

	nonceSize := gcm.NonceSize()
	if len(data) < 1+nonceSize {
		return "", errors.New("dht data too short for nonce")
	}

	nonce := data[1 : 1+nonceSize]
	ciphertext := data[1+nonceSize:]

	compressed, err := gcm.Open(nil, nonce, ciphertext, nil)
	if err != nil {
		return "", fmt.Errorf("decrypt dht payload: %w", err)
	}

	if typeByte == 0x00 {
		return string(compressed), nil
	}
	return protocol.CompressedBytesToToken(typeByte, compressed), nil
}
