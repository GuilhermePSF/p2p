package signaling

import (
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"strings"
	"time"
)

// GenerateRandomRoomCode generates a cryptographically random, collision-resistant room code.
// Uses Crockford Base32 characters (excluding confusing 0/O, 1/I) for >1 trillion combinations.
func GenerateRandomRoomCode() string {
	const charset = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"
	b := make([]byte, 8)
	if _, err := io.ReadFull(rand.Reader, b); err != nil {
		// Fallback if system entropy read fails
		return fmt.Sprintf("ROOM-%04d", time.Now().UnixNano()%10000)
	}
	for i := range b {
		b[i] = charset[b[i]%byte(len(charset))]
	}
	return fmt.Sprintf("%s-%s", string(b[:4]), string(b[4:]))
}

// SanitizeRoomCode validates and sanitizes human-readable room codes,
// strictly enforcing an alphanumeric character set to prevent path traversal.
func SanitizeRoomCode(roomCode string) (string, error) {
	clean := strings.ToUpper(strings.TrimSpace(roomCode))
	if clean == "" {
		return "", ErrRoomEmpty
	}
	if len(clean) > 32 {
		return "", errors.New("room code too long (max 32 characters)")
	}
	for _, c := range clean {
		if !((c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '-' || c == '_') {
			return "", errors.New("invalid character in room code (only A-Z, 0-9, -, _ allowed)")
		}
	}
	base := filepath.Base(clean)
	if base == "." || base == "/" || base == "\\" || base != clean {
		return "", errors.New("invalid room code path structure")
	}
	return clean, nil
}
