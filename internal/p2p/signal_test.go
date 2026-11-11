package p2p

import (
	"strings"
	"testing"

	"github.com/pion/webrtc/v4"
)

func TestEncodeDecodeSession(t *testing.T) {
	sampleSDP := "v=0\r\no=- 12345 2 IN IP4 127.0.0.1\r\ns=-\r\nt=0 0\r\na=group:BUNDLE 0\r\nm=application 9 UDP/DTLS/SCTP webrtc-datachannel\r\nc=IN IP4 127.0.0.1\r\na=mid:0\r\na=sctp-port:5000\r\n"

	offer := webrtc.SessionDescription{
		Type: webrtc.SDPTypeOffer,
		SDP:  sampleSDP,
	}

	token, err := EncodeSession(offer)
	if err != nil {
		t.Fatalf("EncodeSession offer: %v", err)
	}

	if !strings.HasPrefix(token, "P2P-OFFER-") {
		t.Errorf("expected P2P-OFFER- prefix, got %s", token)
	}

	decoded, err := DecodeSession(token)
	if err != nil {
		t.Fatalf("DecodeSession: %v", err)
	}

	if decoded.Type != webrtc.SDPTypeOffer {
		t.Errorf("expected SDPTypeOffer, got %v", decoded.Type)
	}
	if decoded.SDP != sampleSDP {
		t.Fatalf("expected '%s', got '%s'", sampleSDP, decoded.SDP)
	}

	// Test Answer
	answer := webrtc.SessionDescription{
		Type: webrtc.SDPTypeAnswer,
		SDP:  sampleSDP,
	}

	answerToken, err := EncodeSession(answer)
	if err != nil {
		t.Fatalf("EncodeSession answer: %v", err)
	}

	if !strings.HasPrefix(answerToken, "P2P-ANSWER-") {
		t.Errorf("expected P2P-ANSWER- prefix, got %s", answerToken)
	}

	decodedAnswer, err := DecodeSession(answerToken)
	if err != nil {
		t.Fatalf("DecodeSession answer: %v", err)
	}
	if decodedAnswer.Type != webrtc.SDPTypeAnswer {
		t.Errorf("expected SDPTypeAnswer, got %v", decodedAnswer.Type)
	}
}
