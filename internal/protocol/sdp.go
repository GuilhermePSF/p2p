package protocol

import (
	"fmt"
	"strings"
)

// CompactSDP trims redundant attributes and components that are not needed for WebRTC DataChannels,
// dramatically reducing SDP size to fit easily within BitTorrent DHT BEP 44 limits (~600-750 bytes).
func CompactSDP(sdp string) string {
	normalized := strings.ReplaceAll(sdp, "\r\n", "\n")
	lines := strings.Split(normalized, "\n")
	var kept []string
	candSeen := make(map[string]bool)
	srflxCount := make(map[string]int)

	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}

		if strings.HasPrefix(trimmed, "a=candidate:") {
			fields := strings.Fields(trimmed)
			// Component 2 is RTCP, which is completely unused for SCTP WebRTC DataChannels
			if len(fields) >= 2 && fields[1] == "2" {
				continue
			}
			// Filter out internal virtual bridge gateway IPs that can never be routed
			if strings.Contains(trimmed, "172.17.0.1") ||
				strings.Contains(trimmed, "172.18.0.1") ||
				strings.Contains(trimmed, "172.19.0.1") ||
				strings.Contains(trimmed, "192.168.122.1") {
				continue
			}
			// Deduplicate identical candidates and limit redundant srflx candidates from multiple STUN servers
			if len(fields) >= 8 {
				ip := fields[4]
				port := fields[5]
				candType := fields[7]
				exactKey := fmt.Sprintf("%s:%s:%s", ip, port, candType)
				if candSeen[exactKey] {
					continue
				}
				candSeen[exactKey] = true

				key := fmt.Sprintf("%s:%s", ip, candType)
				srflxCount[key]++
				if candType == "srflx" && srflxCount[key] > 2 {
					continue
				}
			}
		}

		kept = append(kept, trimmed)
	}

	return strings.Join(kept, "\r\n") + "\r\n"
}
