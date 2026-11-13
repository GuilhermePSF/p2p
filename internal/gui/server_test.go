package gui

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"

	"playp2p/internal/logger"
)

func TestGUI_JSONErrorResponses(t *testing.T) {
	s := NewServer(logger.DefaultLogger)

	// Test 1: handleHostAnswer without hostPeer initialized
	body := bytes.NewBufferString(`{"token":"P2P-ANSWER-XYZ"}`)
	req := httptest.NewRequest("POST", "/api/host/answer", body)
	rec := httptest.NewRecorder()

	s.handleHostAnswer(rec, req)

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
	req = httptest.NewRequest("POST", "/api/host/answer", body)
	rec = httptest.NewRecorder()

	s.handleHostAnswer(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected status 400, got %d", rec.Code)
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &res); err != nil {
		t.Fatalf("expected valid JSON error response on empty token: %v", err)
	}

	// Test 3: handleJoinInit with empty token
	body = bytes.NewBufferString(`{"token":"","port":25565}`)
	req = httptest.NewRequest("POST", "/api/join/init", body)
	rec = httptest.NewRecorder()

	s.handleJoinInit(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected status 400, got %d", rec.Code)
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &res); err != nil {
		t.Fatalf("expected valid JSON error response on empty join token: %v", err)
	}
}

func TestGUI_HostAndClientCoexistence(t *testing.T) {
	s := NewServer(logger.DefaultLogger)

	// Initialize Host
	body := bytes.NewBufferString(`{"port":25565}`)
	req := httptest.NewRequest("POST", "/api/host/init", body)
	rec := httptest.NewRecorder()
	s.handleHostInit(rec, req)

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
	joinReq := httptest.NewRequest("POST", "/api/join/init", joinBody)
	joinRec := httptest.NewRecorder()
	s.handleJoinInit(joinRec, joinReq)

	if joinRec.Code != http.StatusOK {
		t.Fatalf("expected join init 200, got %d: %s", joinRec.Code, joinRec.Body.String())
	}
	var joinRes map[string]any
	if err := json.Unmarshal(joinRec.Body.Bytes(), &joinRes); err != nil {
		t.Fatalf("invalid json from join init: %v", err)
	}
	answerToken := joinRes["token"].(string)

	// Verify hostPeer is STILL alive and was not destroyed by join init!
	s.mu.RLock()
	hp := s.hostPeer
	cp := s.clientPeer
	s.mu.RUnlock()

	if hp == nil {
		t.Fatalf("hostPeer was destroyed by join init!")
	}
	if cp == nil {
		t.Fatalf("clientPeer is nil!")
	}

	// Apply answer token to Host
	ansBody := bytes.NewBufferString(`{"token":"` + answerToken + `"}`)
	ansReq := httptest.NewRequest("POST", "/api/host/answer", ansBody)
	ansRec := httptest.NewRecorder()
	s.handleHostAnswer(ansRec, ansReq)

	if ansRec.Code != http.StatusOK {
		t.Fatalf("expected host answer 200, got %d: %s", ansRec.Code, ansRec.Body.String())
	}

	// Cleanup
	s.Stop()
}
