package protocol_test

import (
	"bytes"
	"compress/zlib"
	"encoding/base64"
	"strings"
	"testing"

	"github.com/pion/webrtc/v4"
	"github.com/GuilhermePSF/p2p/internal/protocol"
	"github.com/GuilhermePSF/p2p/internal/tunnel"
)

func TestTokenCodec(t *testing.T) {
	codec := protocol.NewTokenCodec()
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
	if !strings.HasPrefix(token, protocol.OfferPrefix) {
		t.Errorf("expected %s prefix, got: %s", protocol.OfferPrefix, token)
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
	if !strings.HasPrefix(ansToken, protocol.AnswerPrefix) {
		t.Errorf("expected %s prefix, got: %s", protocol.AnswerPrefix, ansToken)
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
	typeByte, compBytes, err := protocol.TokenToCompressedBytes(token)
	if err != nil {
		t.Fatalf("TokenToCompressedBytes: %v", err)
	}
	if typeByte != 0x01 {
		t.Errorf("expected typeByte 0x01, got %x", typeByte)
	}
	reconstructed := protocol.CompressedBytesToToken(typeByte, compBytes)
	if reconstructed != token {
		t.Fatalf("reconstructed token mismatch")
	}
}

func TestTokenRealSize(t *testing.T) {
	hp := tunnel.NewHostPeer(tunnel.HostConfig{TargetPort: 25565})
	defer hp.Close()
	token, err := hp.Init(t.Context())
	if err != nil {
		t.Fatalf("Init failed: %v", err)
	}

	// Entire token string must be <= 1000 bytes
	if len(token) > 1000 {
		t.Errorf("token length %d exceeds 1000 bytes", len(token))
	}

	typeByte, compBytes, err := protocol.TokenToCompressedBytes(token)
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

func TestTokenCodec_DecompressionBomb(t *testing.T) {
	codec := protocol.NewTokenCodec()

	// Generate a 128 KB payload (exceeds 64 KB limit)
	hugePayload := bytes.Repeat([]byte("A"), 128*1024)

	var buf bytes.Buffer
	zw := zlib.NewWriter(&buf)
	_, _ = zw.Write(hugePayload)
	_ = zw.Close()

	token := protocol.OfferPrefix + base64.RawURLEncoding.EncodeToString(buf.Bytes())

	_, err := codec.Decode(token)
	if err == nil {
		t.Fatalf("expected decompression bomb to be rejected, got nil error")
	}
	if !strings.Contains(err.Error(), "maximum allowable SDP size") {
		t.Fatalf("expected size limit error, got: %v", err)
	}
}

func TestTokenCodec_WhitespaceAndFormatting(t *testing.T) {
	codec := protocol.NewTokenCodec()
	sampleSDP := "v=0\r\no=- 12345 2 IN IP4 127.0.0.1\r\ns=-\r\nt=0 0\r\na=group:BUNDLE 0\r\nm=application 9 UDP/DTLS/SCTP webrtc-datachannel\r\nc=IN IP4 127.0.0.1\r\na=mid:0\r\na=sctp-port:5000\r\n"

	offer := webrtc.SessionDescription{
		Type: webrtc.SDPTypeOffer,
		SDP:  sampleSDP,
	}

	token, err := codec.Encode(offer)
	if err != nil {
		t.Fatalf("Encode offer: %v", err)
	}

	// Simulate Discord/chat app newline splitting and user copy-paste with surrounding backticks
	dirtyToken := "\n`  " + token[:50] + "\r\n " + token[50:100] + "\n\t" + token[100:] + " `\n"

	decoded, err := codec.Decode(dirtyToken)
	if err != nil {
		t.Fatalf("Failed to decode token with embedded whitespace: %v", err)
	}
	if decoded.Type != webrtc.SDPTypeOffer {
		t.Errorf("expected SDPTypeOffer, got: %v", decoded.Type)
	}
	if decoded.SDP != sampleSDP {
		t.Errorf("decoded SDP did not match original")
	}

	// Also verify TokenToCompressedBytes handles dirty tokens
	typeByte, _, err := protocol.TokenToCompressedBytes(dirtyToken)
	if err != nil {
		t.Fatalf("TokenToCompressedBytes failed with dirty token: %v", err)
	}
	if typeByte != 0x01 {
		t.Errorf("expected typeByte 0x01, got %x", typeByte)
	}
}
