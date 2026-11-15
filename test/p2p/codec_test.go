package p2p_test

import (
	"strings"
	"testing"

	"github.com/pion/webrtc/v4"
	"playp2p/internal/p2p"
)

func TestTokenCodec(t *testing.T) {
	codec := p2p.NewTokenCodec()
	sampleSDP := "v=0\r\no=- 12345 2 IN IP4 127.0.0.1\r\ns=-\r\nt=0 0\r\na=group:BUNDLE 0\r\nm=application 9 UDP/DTLS/SCTP webrtc-datachannel\r\nc=IN IP4 127.0.0.1\r\na=mid:0\r\na=sctp-port:5000\r\n"

	// 1. Test Offer
	offer := webrtc.SessionDescription{
		Type: webrtc.SDPTypeOffer,
		SDP:  sampleSDP,
	}

	token, err := codec.Encode(offer)
	if err != nil {
		t.Fatalf("Encode offer: %v", err)
	}
	if !strings.HasPrefix(token, p2p.OfferPrefix) {
		t.Errorf("expected %s prefix, got: %s", p2p.OfferPrefix, token)
	}

	decoded, err := codec.Decode(token)
	if err != nil {
		t.Fatalf("Decode offer token: %v", err)
	}
	if decoded.Type != webrtc.SDPTypeOffer {
		t.Errorf("expected SDPTypeOffer, got: %v", decoded.Type)
	}
	if decoded.SDP != sampleSDP {
		t.Fatalf("expected sdp %q, got %q", sampleSDP, decoded.SDP)
	}

	// 2. Test Answer
	answer := webrtc.SessionDescription{
		Type: webrtc.SDPTypeAnswer,
		SDP:  sampleSDP,
	}

	ansToken, err := codec.Encode(answer)
	if err != nil {
		t.Fatalf("Encode answer: %v", err)
	}
	if !strings.HasPrefix(ansToken, p2p.AnswerPrefix) {
		t.Errorf("expected %s prefix, got: %s", p2p.AnswerPrefix, ansToken)
	}

	decodedAns, err := codec.Decode(ansToken)
	if err != nil {
		t.Fatalf("Decode answer token: %v", err)
	}
	if decodedAns.Type != webrtc.SDPTypeAnswer {
		t.Errorf("expected SDPTypeAnswer, got: %v", decodedAns.Type)
	}

	// 3. Test Invalid Token
	_, err = codec.Decode("invalid-garbage-token")
	if err == nil {
		t.Errorf("expected error decoding invalid token, got nil")
	}

	// 4. Test TokenToCompressedBytes and CompressedBytesToToken
	typeByte, compBytes, err := p2p.TokenToCompressedBytes(token)
	if err != nil {
		t.Fatalf("TokenToCompressedBytes: %v", err)
	}
	if typeByte != 0x01 {
		t.Errorf("expected typeByte 0x01, got %x", typeByte)
	}
	reconstructed := p2p.CompressedBytesToToken(typeByte, compBytes)
	if reconstructed != token {
		t.Fatalf("reconstructed token mismatch")
	}
}

func TestTokenRealSize(t *testing.T) {
	hp := p2p.NewHostPeer(p2p.HostConfig{GamePort: 25565})
	defer hp.Close()
	token, err := hp.Init(t.Context())
	if err != nil {
		t.Fatalf("Init failed: %v", err)
	}

	// Entire token string must be <= 1000 bytes
	if len(token) > 1000 {
		t.Errorf("token length %d exceeds 1000 bytes", len(token))
	}

	typeByte, compBytes, err := p2p.TokenToCompressedBytes(token)
	if err != nil {
		t.Fatalf("TokenToCompressedBytes: %v", err)
	}
	if typeByte != 0x01 {
		t.Errorf("expected typeByte 0x01, got %x", typeByte)
	}
	// Raw compressed bytes must be well under 850 bytes
	if len(compBytes) > 850 {
		t.Errorf("raw compressed bytes %d exceeds 850 bytes", len(compBytes))
	}
}
