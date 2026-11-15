package gui_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"playp2p/internal/gui"
	"playp2p/internal/logger"
)

func newLoopbackRequest(method, target string, body io.Reader) *http.Request {
	req := httptest.NewRequest(method, target, body)
	req.Host = "127.0.0.1:38241"
	return req
}

func TestGUI_JSONErrorResponses(t *testing.T) {
	s := gui.NewServer(logger.DefaultLogger)
	handler := s.Handler()

	// Test 1: handleHostAnswer without hostPeer initialized
	body := bytes.NewBufferString(`{"token":"P2P-ANSWER-XYZ"}`)
	req := newLoopbackRequest("POST", "/api/host/answer", body)
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected status 400, got %d", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/json; charset=utf-8" {
		t.Fatalf("expected json content-type, got %s", ct)
	}

	var res map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &res); err != nil {
		t.Fatalf("expected valid JSON error response, got error: %v, body: %s", err, rec.Body.String())
	}
	if res["error"] == nil || res["error"] == "" {
		t.Fatalf("expected error message in JSON response")
	}

	// Test 2: handleHostAnswer with empty token
	body = bytes.NewBufferString(`{"token":""}`)
	req = newLoopbackRequest("POST", "/api/host/answer", body)
	rec = httptest.NewRecorder()

	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected status 400, got %d", rec.Code)
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &res); err != nil {
		t.Fatalf("expected valid JSON error response on empty token: %v", err)
	}

	// Test 3: handleJoinInit with empty token
	body = bytes.NewBufferString(`{"token":"","port":25565}`)
	req = newLoopbackRequest("POST", "/api/join/init", body)
	rec = httptest.NewRecorder()

	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected status 400, got %d", rec.Code)
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &res); err != nil {
		t.Fatalf("expected valid JSON error response on empty join token: %v", err)
	}
}

func TestGUI_HostAndClientCoexistence(t *testing.T) {
	s := gui.NewServer(logger.DefaultLogger)
	handler := s.Handler()

	// Initialize Host
	body := bytes.NewBufferString(`{"port":25565}`)
	req := newLoopbackRequest("POST", "/api/host/init", body)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected host init 200, got %d: %s", rec.Code, rec.Body.String())
	}
	var hostRes map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &hostRes); err != nil {
		t.Fatalf("invalid json from host init: %v", err)
	}
	offerToken := hostRes["token"].(string)

	// Find a free port for client loopback
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("failed to find free port: %v", err)
	}
	freePort := ln.Addr().(*net.TCPAddr).Port
	_ = ln.Close()

	// Now initialize Client with that offer on the same server instance
	joinBody := bytes.NewBufferString(fmt.Sprintf(`{"port":%d,"token":"%s"}`, freePort, offerToken))
	joinReq := newLoopbackRequest("POST", "/api/join/init", joinBody)
	joinRec := httptest.NewRecorder()
	handler.ServeHTTP(joinRec, joinReq)

	if joinRec.Code != http.StatusOK {
		t.Fatalf("expected join init 200, got %d: %s", joinRec.Code, joinRec.Body.String())
	}
	var joinRes map[string]any
	if err := json.Unmarshal(joinRec.Body.Bytes(), &joinRes); err != nil {
		t.Fatalf("invalid json from join init: %v", err)
	}
	answerToken := joinRes["token"].(string)

	// Verify hostPeer is STILL alive and was not destroyed by join init!
	if s.HostPeer() == nil {
		t.Fatalf("hostPeer was destroyed by join init!")
	}
	if s.ClientPeer() == nil {
		t.Fatalf("clientPeer is nil!")
	}

	// Apply answer token to Host
	ansBody := bytes.NewBufferString(`{"token":"` + answerToken + `"}`)
	ansReq := newLoopbackRequest("POST", "/api/host/answer", ansBody)
	ansRec := httptest.NewRecorder()
	handler.ServeHTTP(ansRec, ansReq)

	if ansRec.Code != http.StatusOK {
		t.Fatalf("expected host answer 200, got %d: %s", ansRec.Code, ansRec.Body.String())
	}

	// Cleanup
	s.Stop()
}

func TestGUI_ShutdownEndpoint(t *testing.T) {
	s := gui.NewServer(logger.DefaultLogger)
	handler := s.Handler()

	shutdownCalled := make(chan bool, 1)
	s.SetShutdownCallback(func() {
		shutdownCalled <- true
	})

	req := newLoopbackRequest("POST", "/api/shutdown", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 OK, got %d", rec.Code)
	}

	var res map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &res); err != nil {
		t.Fatalf("invalid json response: %v", err)
	}
	if res["ok"] != true {
		t.Fatalf("expected ok=true, got %v", res["ok"])
	}

	// Verify shutdown callback is triggered
	select {
	case <-shutdownCalled:
		// success
	case <-time.After(2 * time.Second):
		t.Fatalf("shutdown callback was not called within timeout")
	}
}

func TestGUI_ShutdownAllEndpoint(t *testing.T) {
	s := gui.NewServer(logger.DefaultLogger)
	handler := s.Handler()

	shutdownCalled := make(chan bool, 1)
	s.SetShutdownCallback(func() {
		shutdownCalled <- true
	})

	req := newLoopbackRequest("POST", "/api/shutdown?all=true", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 OK, got %d", rec.Code)
	}

	var res map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &res); err != nil {
		t.Fatalf("invalid json response: %v", err)
	}
	if res["all"] != true {
		t.Fatalf("expected all=true, got %v", res["all"])
	}

	select {
	case <-shutdownCalled:
		// success
	case <-time.After(2 * time.Second):
		t.Fatalf("shutdown callback was not called within timeout")
	}
}

func TestGUI_TunnelActiveInitial(t *testing.T) {
	s := gui.NewServer(logger.DefaultLogger)
	defer s.Stop()

	if s.IsTunnelActive() {
		t.Fatalf("expected IsTunnelActive to be false initially")
	}
}

func TestGUI_SecurityMiddleware_DNSRebinding(t *testing.T) {
	s := gui.NewServer(logger.DefaultLogger)
	handler := s.Handler()

	// External Host header should be blocked
	req := httptest.NewRequest("POST", "/api/stats", nil)
	req.Host = "evil.attacker.com:38241"
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 Forbidden for external Host, got %d", rec.Code)
	}
}

func TestGUI_SecurityMiddleware_CrossOrigin(t *testing.T) {
	s := gui.NewServer(logger.DefaultLogger)
	handler := s.Handler()

	// Cross-origin Origin header should be blocked
	req := httptest.NewRequest("POST", "/api/stats", nil)
	req.Host = "127.0.0.1:38241"
	req.Header.Set("Origin", "https://malicious-website.com")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 Forbidden for cross-origin Origin, got %d", rec.Code)
	}
}
