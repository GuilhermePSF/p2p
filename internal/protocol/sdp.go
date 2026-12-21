package protocol

import (
	"fmt"
	"strings"
)

const (
	rtcpComponent = "2" // Unused for SCTP WebRTC DataChannels.
	maxSrflxPerIP = 2
)

var virtualBridgeIPs = map[string]struct{}{
	"172.17.0.1":    {},
	"172.18.0.1":    {},
	"172.19.0.1":    {},
	"192.168.122.1": {},
}

// CompactSDP trims redundant attributes and candidates not needed for WebRTC DataChannels,
// keeping tokens safely under the BitTorrent DHT BEP 44 limit (~600-750 bytes).
func CompactSDP(sdp string) string {
	lines := strings.Split(strings.ReplaceAll(sdp, "\r\n", "\n"), "\n")
	kept := make([]string, 0, len(lines))
	candSeen := make(map[string]struct{})
	srflxCount := make(map[string]int)

	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		if strings.HasPrefix(trimmed, "a=candidate:") && !keepCandidate(trimmed, candSeen, srflxCount) {
			continue
		}
		kept = append(kept, trimmed)
	}

	return strings.Join(kept, "\r\n") + "\r\n"
}

func keepCandidate(line string, seen map[string]struct{}, srflxCount map[string]int) bool {
	fields := strings.Fields(line)
	if len(fields) >= 2 && fields[1] == rtcpComponent {
		return false
	}
	if len(fields) < 8 {
		return true
	}

	ip, port, candType := fields[4], fields[5], fields[7]
	if _, blocked := virtualBridgeIPs[ip]; blocked {
		return false
	}
	exactKey := fmt.Sprintf("%s:%s:%s", ip, port, candType)
	if _, dup := seen[exactKey]; dup {
		return false
	}
	seen[exactKey] = struct{}{}

	if candType == "srflx" {
		srflxCount[ip]++
		return srflxCount[ip] <= maxSrflxPerIP
	}
	return true
}
