package signaling

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// rendezvousDir returns a temporary directory path scoped to the current user.
func rendezvousDir() string {
	uid := os.Getuid()
	if uid >= 0 {
		return filepath.Join(os.TempDir(), fmt.Sprintf("playp2p_rendezvous_%d", uid))
	}
	return filepath.Join(os.TempDir(), "playp2p_rendezvous")
}

// writeLocalRendezvous writes an offer/answer token to the local filesystem for fast same-PC discovery.
func writeLocalRendezvous(roomCode, itemType, token string) error {
	clean, err := SanitizeRoomCode(roomCode)
	if err != nil {
		return fmt.Errorf("sanitize room code: %w", err)
	}
	dir := rendezvousDir()
	if err := os.MkdirAll(dir, 0700); err != nil {
		return fmt.Errorf("mkdir rendezvous dir: %w", err)
	}
	filename := filepath.Join(dir, fmt.Sprintf("%s.%s", clean, itemType))
	if err := os.WriteFile(filename, []byte(token), 0600); err != nil {
		return fmt.Errorf("write rendezvous file: %w", err)
	}
	return nil
}

// readLocalRendezvous reads an offer/answer token from the local filesystem.
func readLocalRendezvous(roomCode, itemType string) string {
	clean, err := SanitizeRoomCode(roomCode)
	if err != nil {
		return ""
	}
	dir := rendezvousDir()
	filename := filepath.Join(dir, fmt.Sprintf("%s.%s", clean, itemType))
	data, err := os.ReadFile(filename)
	if err != nil {
		return ""
	}
	info, err := os.Stat(filename)
	if err == nil && time.Since(info.ModTime()) > 2*time.Hour {
		_ = os.Remove(filename)
		return ""
	}
	return strings.TrimSpace(string(data))
}

// cleanLocalRendezvous cleans up local filesystem offer and answer files for the room.
func cleanLocalRendezvous(roomCode string) {
	clean, err := SanitizeRoomCode(roomCode)
	if err != nil {
		return
	}
	dir := rendezvousDir()
	_ = os.Remove(filepath.Join(dir, fmt.Sprintf("%s.offer", clean)))
	_ = os.Remove(filepath.Join(dir, fmt.Sprintf("%s.answer", clean)))
}
