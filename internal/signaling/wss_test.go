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
	defer wssHost.Close()

	wssClient := signaling.NewCustomWssRendezvous([]string{ts.URL}, log)
	defer wssClient.Close()

	roomCode := "TEST-WSS-MOCK"
	offerToken := "P2P-OFFER-UNIT-TEST-DATA-12345"
	answerToken := "P2P-ANSWER-UNIT-TEST-DATA-67890"

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	// 1. Host publishes offer
	if err := wssHost.PublishOffer(ctx, roomCode, offerToken); err != nil {
		t.Fatalf("Host PublishOffer failed: %v", err)
	}

	// 2. Client retrieves offer
	gotOffer, err := wssClient.GetOffer(ctx, roomCode)
	if err != nil {
		t.Fatalf("Client GetOffer failed: %v", err)
	}
	if gotOffer != offerToken {
		t.Fatalf("Expected offer %q, got %q", offerToken, gotOffer)
	}

	// 3. Host starts waiting for answer
	ansChan := make(chan string, 1)
	errChan := make(chan error, 1)
	go func() {
		ans, err := wssHost.WaitForAnswer(ctx, roomCode)
		if err != nil {
			errChan <- err
			return
		}
		ansChan <- ans
	}()

	time.Sleep(100 * time.Millisecond)

	// 4. Client publishes answer
	if err := wssClient.PublishAnswer(ctx, roomCode, answerToken); err != nil {
		t.Fatalf("Client PublishAnswer failed: %v", err)
	}

	// 5. Host receives answer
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

func TestWssRendezvous_TopicSanitization(t *testing.T) {
	log := logger.NewLogger(50)
	wss := signaling.NewWssRendezvous(log)
	defer wss.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()

	// Should not panic on edge-case room codes
	_ = wss.PublishOffer(ctx, "   abc-123   ", "P2P-OFFER-TEST")
	_ = wss.PublishAnswer(ctx, "ABC-123", "P2P-ANSWER-TEST")
}
