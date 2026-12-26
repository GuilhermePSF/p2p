package signaling

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/GuilhermePSF/p2p/internal/logger"
	"github.com/GuilhermePSF/p2p/internal/protocol"
	"github.com/gorilla/websocket"
)

// DefaultWssEndpoints are public HTTPS/WSS pub/sub endpoints on TLS port 443.
var DefaultWssEndpoints = []string{
	"https://ntfy.envs.net",
	"https://ntfy.adminforge.de",
	"https://ntfy.tedomum.fr",
	"https://ntfy.sh",
}

const (
	maxWssTokenAge      = 2 * time.Minute
	wssSinceParam       = "2m"
	wssReadDeadline     = 90 * time.Second
	wssOfferRefresh     = 45 * time.Second
	wssHTTPPollInterval = 1500 * time.Millisecond
	maxWssBodyBytes     = 64 * 1024
	// Brief window after the first replayed offer so we pick the newest timestamp after a quick restart.
	wssOfferCollectWindow = 250 * time.Millisecond
)

// WssRendezvous exchanges encrypted, timestamped signaling envelopes over HTTPS/WSS (port 443).
type WssRendezvous struct {
	endpoints  []string
	log        *logger.Logger
	httpClient *http.Client
	dialer     *websocket.Dialer
}

// NewWssRendezvous initializes a WssRendezvous using DefaultWssEndpoints.
func NewWssRendezvous(log *logger.Logger) *WssRendezvous {
	return NewCustomWssRendezvous(DefaultWssEndpoints, log)
}

// NewCustomWssRendezvous initializes a WssRendezvous with custom endpoints.
func NewCustomWssRendezvous(endpoints []string, log *logger.Logger) *WssRendezvous {
	if log == nil {
		log = logger.DefaultLogger
	}
	if len(endpoints) == 0 {
		endpoints = DefaultWssEndpoints
	}
	return &WssRendezvous{
		endpoints:  endpoints,
		log:        log,
		httpClient: &http.Client{Timeout: 5 * time.Second},
		dialer:     &websocket.Dialer{HandshakeTimeout: 4 * time.Second},
	}
}

func deriveTopic(roomCode, roleName string) string {
	raw := fmt.Sprintf("p2p-v1-%s-%s", strings.ToUpper(strings.TrimSpace(roomCode)), roleName)
	h := sha256.Sum256([]byte(raw))
	return fmt.Sprintf("p2p-%x-%s", h[:14], roleName[:1])
}

func (w *WssRendezvous) name() string { return "WSS" }

func (w *WssRendezvous) publish(ctx context.Context, r role, room, password, token string, _ []string) error {
	clean := roleKey(strings.ToUpper(strings.TrimSpace(room)), r)
	topic := deriveTopic(clean, r.name)
	initial, err := SealWssEnvelope(clean, password, token, time.Now())
	if err != nil {
		return fmt.Errorf("seal wss %s: %w", r.name, err)
	}
	w.log.Info("WSS: Announcing %s on HTTPS/WSS mesh (Topic: %s)...", r.name, topic)

	if r.name == roleAnswer.name {
		return w.publishAnswerBursts(ctx, topic, clean, password, token, initial)
	}
	go w.publishOfferLoop(ctx, topic, clean, password, token, initial)
	return nil
}

func (w *WssRendezvous) publishAnswerBursts(ctx context.Context, topic, clean, password, token, initial string) error {
	// 3 rapid bursts to beat transient jitter.
	for i := 0; i < 3; i++ {
		env := initial
		if i > 0 {
			var err error
			if env, err = SealWssEnvelope(clean, password, token, time.Now()); err != nil {
				return fmt.Errorf("seal wss answer: %w", err)
			}
		}
		w.post(ctx, topic, env)
		if i < 2 && !sleepCtx(ctx, 150*time.Millisecond) {
			return ctx.Err()
		}
	}
	return nil
}

func (w *WssRendezvous) publishOfferLoop(ctx context.Context, topic, clean, password, token, initial string) {
	w.post(ctx, topic, initial)
	ticker := time.NewTicker(wssOfferRefresh)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			env, err := SealWssEnvelope(clean, password, token, time.Now())
			if err != nil {
				w.log.Debug("WSS: Failed to seal offer refresh: %v", err)
				continue
			}
			w.post(ctx, topic, env)
		}
	}
}

func (w *WssRendezvous) await(ctx context.Context, r role, room, password string, _ []string) (string, error) {
	clean := roleKey(strings.ToUpper(strings.TrimSpace(room)), r)
	topic := deriveTopic(clean, r.name)
	w.log.Info("WSS: Waiting for %s on HTTPS/WSS mesh (Topic: %s)...", r.name, topic)
	return w.subscribe(ctx, clean, password, topic, r.prefix)
}

func (w *WssRendezvous) close() error { return nil }

// PublishOffer announces an encrypted offer until ctx is canceled.
func (w *WssRendezvous) PublishOffer(ctx context.Context, roomCode, password, offerToken string) error {
	return w.publish(ctx, roleOffer, roomCode, password, offerToken, nil)
}

// GetOffer retrieves and decrypts a fresh room offer.
func (w *WssRendezvous) GetOffer(ctx context.Context, roomCode, password string) (string, error) {
	return w.await(ctx, roleOffer, roomCode, password, nil)
}

// PublishAnswer sends an encrypted answer in 3 rapid bursts.
func (w *WssRendezvous) PublishAnswer(ctx context.Context, roomCode, password, answerToken string) error {
	return w.publish(ctx, roleAnswer, roomCode, password, answerToken, nil)
}

// WaitForAnswer waits for a fresh encrypted answer.
func (w *WssRendezvous) WaitForAnswer(ctx context.Context, roomCode, password string) (string, error) {
	return w.await(ctx, roleAnswer, roomCode, password, nil)
}

func (w *WssRendezvous) post(ctx context.Context, topic, message string) {
	for _, endpoint := range w.endpoints {
		targetURL := fmt.Sprintf("%s/%s", strings.TrimRight(endpoint, "/"), topic)
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, targetURL, bytes.NewBufferString(message))
		if err != nil {
			continue
		}
		req.Header.Set("Content-Type", "text/plain")
		go func(r *http.Request) {
			resp, err := w.httpClient.Do(r)
			if err != nil {
				w.log.Debug("WSS: POST %s failed: %v", r.URL.Host, err)
				return
			}
			if _, derr := io.Copy(io.Discard, io.LimitReader(resp.Body, 4096)); derr != nil {
				w.log.Debug("WSS: Draining POST body: %v", derr)
			}
			if resp.StatusCode < 200 || resp.StatusCode >= 300 {
				w.log.Debug("WSS: POST %s returned HTTP %d", r.URL.Host, resp.StatusCode)
			}
			if cerr := resp.Body.Close(); cerr != nil {
				w.log.Debug("WSS: Closing POST body: %v", cerr)
			}
		}(req)
	}
}

type ntfyEvent struct {
	Event   string `json:"event"`
	Message string `json:"message"`
}

func (w *WssRendezvous) subscribe(ctx context.Context, room, password, topic, expectedPrefix string) (string, error) {
	collectOffers := expectedPrefix == protocol.OfferPrefix
	subCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	type candidate struct {
		token string
		ts    int64
	}
	var (
		mu      sync.Mutex
		best    candidate
		hasBest bool
	)
	firstCh := make(chan struct{}, 1)
	resultCh := make(chan string, 1)

	emit := func(raw string) bool {
		token, ts, err := OpenWssEnvelopeWithTime(room, password, raw, expectedPrefix, maxWssTokenAge, time.Now())
		if err != nil {
			w.log.Debug("WSS: Ignored message on %s: %v", topic, err)
			return false
		}
		if !collectOffers {
			select {
			case resultCh <- token:
				cancel()
			default:
			}
			return true
		}
		mu.Lock()
		if !hasBest || ts >= best.ts {
			best = candidate{token: token, ts: ts}
			hasBest = true
		}
		mu.Unlock()
		select {
		case firstCh <- struct{}{}:
		default:
		}
		return false // keep scanning briefly so newer replayed offers win
	}

	var wsAlive atomic.Int32
	var wg sync.WaitGroup
	for _, endpoint := range w.endpoints {
		u, err := url.Parse(endpoint)
		if err != nil {
			continue
		}
		scheme := "wss"
		if u.Scheme == "http" {
			scheme = "ws"
		}
		wsURL := fmt.Sprintf("%s://%s/%s/ws?since=%s", scheme, u.Host, topic, wssSinceParam)
		wg.Add(1)
		go func(target string) {
			defer wg.Done()
			w.listenWS(subCtx, target, &wsAlive, emit)
		}(wsURL)
	}

	// HTTP polling fallback for proxies that block WebSockets (skipped while a WS stream is healthy).
	wg.Add(1)
	go func() {
		defer wg.Done()
		w.pollHTTP(subCtx, topic, &wsAlive, emit)
	}()

	if !collectOffers {
		select {
		case res := <-resultCh:
			return res, nil
		case <-ctx.Done():
			return "", ctx.Err()
		}
	}

	select {
	case <-firstCh:
		t := time.NewTimer(wssOfferCollectWindow)
		defer t.Stop()
		select {
		case <-t.C:
		case <-ctx.Done():
		}
		cancel()
		mu.Lock()
		res := best.token
		mu.Unlock()
		return res, nil
	case <-ctx.Done():
		return "", ctx.Err()
	}
}

func (w *WssRendezvous) listenWS(ctx context.Context, wsURL string, wsAlive *atomic.Int32, emit func(string) bool) {
	backoff := 500 * time.Millisecond
	for ctx.Err() == nil {
		conn, resp, err := w.dialer.DialContext(ctx, wsURL, nil)
		if resp != nil && resp.Body != nil {
			if cerr := resp.Body.Close(); cerr != nil {
				w.log.Debug("WSS: Closing handshake body %s: %v", wsURL, cerr)
			}
		}
		if err != nil {
			w.log.Debug("WSS: Dial %s failed: %v", wsURL, err)
			if !sleepCtx(ctx, backoff) {
				return
			}
			backoff = min(backoff*2, 8*time.Second)
			continue
		}
		backoff = 500 * time.Millisecond

		wsAlive.Add(1)
		matched := w.readWSLoop(ctx, wsURL, conn, emit)
		wsAlive.Add(-1)
		if cerr := conn.Close(); cerr != nil {
			w.log.Debug("WSS: Closing websocket %s: %v", wsURL, cerr)
		}
		if matched || !sleepCtx(ctx, 300*time.Millisecond) {
			return
		}
	}
}

func (w *WssRendezvous) readWSLoop(ctx context.Context, wsURL string, conn *websocket.Conn, emit func(string) bool) bool {
	conn.SetReadLimit(maxWssBodyBytes)
	for ctx.Err() == nil {
		if err := conn.SetReadDeadline(time.Now().Add(wssReadDeadline)); err != nil {
			w.log.Debug("WSS: SetReadDeadline %s failed: %v", wsURL, err)
			return false
		}
		_, msgBytes, err := conn.ReadMessage()
		if err != nil {
			return false
		}
		var ev ntfyEvent
		if json.Unmarshal(msgBytes, &ev) == nil && ev.Event == "message" && emit(ev.Message) {
			return true
		}
	}
	return false
}

func (w *WssRendezvous) pollHTTP(ctx context.Context, topic string, wsAlive *atomic.Int32, emit func(string) bool) {
	ticker := time.NewTicker(wssHTTPPollInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if wsAlive.Load() > 0 {
				continue
			}
			for _, endpoint := range w.endpoints {
				if w.pollEndpoint(ctx, endpoint, topic, emit) {
					return
				}
			}
		}
	}
}

func (w *WssRendezvous) pollEndpoint(ctx context.Context, endpoint, topic string, emit func(string) bool) bool {
	pollURL := fmt.Sprintf("%s/%s/raw?since=%s&poll=1", strings.TrimRight(endpoint, "/"), topic, wssSinceParam)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, pollURL, http.NoBody)
	if err != nil {
		return false
	}
	resp, err := w.httpClient.Do(req)
	if err != nil {
		return false
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxWssBodyBytes))
	if cerr := resp.Body.Close(); cerr != nil {
		w.log.Debug("WSS: Closing poll body: %v", cerr)
	}
	if err != nil {
		w.log.Debug("WSS: Reading poll body from %s: %v", pollURL, err)
		return false
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		w.log.Debug("WSS: Poll %s returned HTTP %d", pollURL, resp.StatusCode)
		return false
	}

	// Scan newest first so a quick host restart picks the latest offer.
	lines := strings.Split(string(body), "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		trimmed := strings.TrimSpace(lines[i])
		if trimmed != "" && emit(trimmed) {
			return true
		}
	}
	return false
}
