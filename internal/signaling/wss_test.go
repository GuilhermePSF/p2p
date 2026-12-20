package signaling_test

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/GuilhermePSF/p2p/internal/logger"
	"github.com/GuilhermePSF/p2p/internal/signaling"
)

func TestWssRendezvous_OfferAnswerExchange_Mock(t *testing.T) {
	var mu sync.Mutex
	topicMessages := make(map[string][]string)

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
		topic := parts[0]

		mu.Lock()
		defer mu.Unlock()

		if r.Method == http.MethodPost {
			body, _ := io.ReadAll(r.Body)
			topicMessages[topic] = append(topicMessages[topic], string(body))
			w.WriteHeader(http.StatusOK)
			return
		}

		if r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/raw") {
			msgs := topicMessages[topic]
			w.Header().Set("Content-Type", "text/plain")
			w.WriteHeader(http.StatusOK)
			for _, m := range msgs {
				fmt.Fprintln(w, m)
			}
			return
		}

		http.NotFound(w, r)
	}))
	defer ts.Close()

	log := logger.NewLogger(100)
	wssHost := signaling.NewCustomWssRendezvous([]string{ts.URL}, log)

	wssClient := signaling.NewCustomWssRendezvous([]string{ts.URL}, log)

	roomCode := "TEST-WSS-MOCK"
	password := "s3cr3t-pass"
	offerToken := "P2P-OFFER-UNIT-TEST-DATA-12345"
	answerToken := "P2P-ANSWER-UNIT-TEST-DATA-67890"

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	// 1. Host publishes offer
	if err := wssHost.PublishOffer(ctx, roomCode, password, offerToken); err != nil {
		t.Fatalf("Host PublishOffer failed: %v", err)
	}

	// Verify wire payload is encrypted and never exposes plaintext token
	deadline := time.Now().Add(1 * time.Second)
	var wireOffer string
	for time.Now().Before(deadline) {
		mu.Lock()
		for _, msgs := range topicMessages {
			if len(msgs) > 0 {
				wireOffer = msgs[0]
				break
			}
		}
		mu.Unlock()
		if wireOffer != "" {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if !strings.HasPrefix(wireOffer, "P2P-WSS-1:") {
		t.Fatalf("Expected encrypted WSS envelope prefix, got %q", wireOffer)
	}
	if strings.Contains(wireOffer, offerToken) {
		t.Fatalf("Wire payload leaked plaintext offer token: %q", wireOffer)
	}

	// 2. Client with wrong password must not accept the offer
	badCtx, badCancel := context.WithTimeout(context.Background(), 900*time.Millisecond)
	if got, err := wssClient.GetOffer(badCtx, roomCode, "wrong-password"); err == nil {
		badCancel()
		t.Fatalf("Expected wrong password to be rejected, got %q", got)
	}
	badCancel()

	// 3. Client with correct password retrieves offer
	gotOffer, err := wssClient.GetOffer(ctx, roomCode, password)
	if err != nil {
		t.Fatalf("Client GetOffer failed: %v", err)
	}
	if gotOffer != offerToken {
		t.Fatalf("Expected offer %q, got %q", offerToken, gotOffer)
	}

	// 4. Host starts waiting for answer
	ansChan := make(chan string, 1)
	errChan := make(chan error, 1)
	go func() {
		ans, err := wssHost.WaitForAnswer(ctx, roomCode, password)
		if err != nil {
			errChan <- err
			return
		}
		ansChan <- ans
	}()

	time.Sleep(100 * time.Millisecond)

	// 5. Client publishes answer
	if err := wssClient.PublishAnswer(ctx, roomCode, password, answerToken); err != nil {
		t.Fatalf("Client PublishAnswer failed: %v", err)
	}

	// 6. Host receives answer
	select {
	case err := <-errChan:
		t.Fatalf("Host WaitForAnswer failed: %v", err)
	case gotAnswer := <-ansChan:
		if gotAnswer != answerToken {
			t.Fatalf("Expected answer %q, got %q", answerToken, gotAnswer)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("Timeout waiting for answer on mock WSS server")
	}
}

func TestWssRendezvous_RejectsStaleAndPrefersNewest(t *testing.T) {
	now := time.Now()
	roomCode := "STALE-ROOM"
	password := "room-pass"
	staleToken := "P2P-OFFER-STALE-OLD-SESS-1"
	oldFreshToken := "P2P-OFFER-OLD-FRESH-SESS-2"
	newestToken := "P2P-OFFER-NEWEST-SESS-0003"

	staleEnv, err := signaling.SealWssEnvelope(roomCode, password, staleToken, now.Add(-3*time.Minute))
	if err != nil {
		t.Fatalf("pack stale: %v", err)
	}
	if _, err := signaling.OpenWssEnvelope(roomCode, password, staleEnv, "P2P-OFFER-", 2*time.Minute, now); err == nil {
		t.Fatal("expected stale envelope to be rejected")
	}

	futureEnv, err := signaling.SealWssEnvelope(roomCode, password, staleToken, now.Add(5*time.Minute))
	if err != nil {
		t.Fatalf("pack future: %v", err)
	}
	if _, err := signaling.OpenWssEnvelope(roomCode, password, futureEnv, "P2P-OFFER-", 2*time.Minute, now); err == nil {
		t.Fatal("expected far-future envelope to be rejected")
	}

	slightSkewEnv, err := signaling.SealWssEnvelope(roomCode, password, newestToken, now.Add(20*time.Second))
	if err != nil {
		t.Fatalf("pack skew: %v", err)
	}
	if got, err := signaling.OpenWssEnvelope(roomCode, password, slightSkewEnv, "P2P-OFFER-", 2*time.Minute, now); err != nil || got != newestToken {
		t.Fatalf("expected slight clock skew envelope to succeed, got %q (err=%v)", got, err)
	}

	oldFreshEnv, err := signaling.SealWssEnvelope(roomCode, password, oldFreshToken, now.Add(-15*time.Second))
	if err != nil {
		t.Fatalf("pack old fresh: %v", err)
	}
	newestEnv, err := signaling.SealWssEnvelope(roomCode, password, newestToken, now)
	if err != nil {
		t.Fatalf("pack newest: %v", err)
	}

	// Mock server returns stale, then oldFresh, then newest, and records query param
	var sawSince2m sync.Mutex
	sinceParam := ""
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/raw") {
			sawSince2m.Lock()
			sinceParam = r.URL.Query().Get("since")
			sawSince2m.Unlock()
			w.Header().Set("Content-Type", "text/plain")
			w.WriteHeader(http.StatusOK)
			fmt.Fprintln(w, "P2P-OFFER-PLAINTEXT-SPOOF")
			fmt.Fprintln(w, staleEnv)
			fmt.Fprintln(w, oldFreshEnv)
			fmt.Fprintln(w, newestEnv)
			return
		}
		http.NotFound(w, r)
	}))
	defer ts.Close()

	wssClient := signaling.NewCustomWssRendezvous([]string{ts.URL}, logger.NewLogger(50))

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	got, err := wssClient.GetOffer(ctx, roomCode, password)
	if err != nil {
		t.Fatalf("GetOffer failed: %v", err)
	}
	if got != newestToken {
		t.Fatalf("Expected newest valid offer %q, got %q", newestToken, got)
	}

	sawSince2m.Lock()
	defer sawSince2m.Unlock()
	if sinceParam != "2m" {
		t.Fatalf("Expected since=2m query parameter, got %q", sinceParam)
	}
}

func TestWssRendezvous_TopicSanitization(t *testing.T) {
	log := logger.NewLogger(50)
	wss := signaling.NewWssRendezvous(log)

	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()

	// Should not panic on edge-case room codes
	_ = wss.PublishOffer(ctx, "   abc-123   ", "", "P2P-OFFER-TEST")
	_ = wss.PublishAnswer(ctx, "ABC-123", "", "P2P-ANSWER-TEST")
}
