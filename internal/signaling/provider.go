package signaling

import (
	"context"
	"errors"
)

var (
	// ErrTimeout indicates a signaling operation exceeded its deadline.
	ErrTimeout = errors.New("signaling operation timed out")

	// ErrRoomEmpty indicates an empty room code was provided.
	ErrRoomEmpty = errors.New("room code cannot be empty")

	// ErrOfferNotFound indicates no offer was found for the specified room code.
	ErrOfferNotFound = errors.New("offer not found on signaling mesh")
)

// SignalingProvider represents a multi-tier room discovery and signaling backend.
type SignalingProvider interface {
	PublishOffer(ctx context.Context, roomCode, offerToken string, peerIP ...string) error
	WaitForAnswer(ctx context.Context, roomCode string) (string, error)
	GetOffer(ctx context.Context, roomCode string, peerIP ...string) (string, error)
	PublishAnswer(ctx context.Context, roomCode, answerToken string, peerIP ...string) error
	Close() error
}
