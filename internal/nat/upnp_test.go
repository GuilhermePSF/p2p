package nat_test

import (
	"context"
	"testing"
	"time"

	"github.com/GuilhermePSF/p2p/internal/logger"
	"github.com/GuilhermePSF/p2p/internal/nat"
)

func TestPortMapper_Lifecycle(t *testing.T) {
	log := logger.NewLogger(100)
	mapper := nat.NewPortMapper(log)
	defer mapper.Close()

	// Invalid port numbers should fail fast
	if err := mapper.ForwardPort(context.Background(), -1); err == nil {
		t.Fatal("Expected error for negative port, got nil")
	}
	if err := mapper.ForwardPort(context.Background(), 70000); err == nil {
		t.Fatal("Expected error for port > 65535, got nil")
	}

	// Valid port on non-UPnP network should complete non-blockingly without error
	ctx, cancel := context.WithTimeout(context.Background(), 1*time.Second)
	defer cancel()

	if err := mapper.ForwardPort(ctx, 45678); err != nil {
		t.Fatalf("ForwardPort returned unexpected error: %v", err)
	}

	// ExternalIP can be queried safely
	_ = mapper.ExternalIP()

	// Safe double Close
	mapper.Close()
	mapper.Close()
}
