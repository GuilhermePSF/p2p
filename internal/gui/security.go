package gui

import (
	"net"
	"net/http"
	"net/url"
	"strings"
)

// IsLoopbackHost checks whether a host string (e.g. "127.0.0.1:38241", "localhost", "[::1]") represents loopback.
func IsLoopbackHost(host string) bool {
	if host == "" {
		return false
	}
	h, _, err := net.SplitHostPort(host)
	if err != nil {
		h = host
	}
	h = strings.Trim(h, "[]")
	return h == "localhost" || h == "127.0.0.1" || h == "::1"
}

// IsLoopbackOrigin checks if an Origin header is empty (same-origin / CLI) or loopback.
func IsLoopbackOrigin(origin string) bool {
	if origin == "" {
		return true
	}
	u, err := url.Parse(origin)
	if err != nil {
		return false
	}
	return IsLoopbackHost(u.Host)
}

// LoopbackCheckOrigin validates WebSocket upgrade requests against loopback origin.
func LoopbackCheckOrigin(r *http.Request) bool {
	origin := r.Header.Get("Origin")
	return IsLoopbackOrigin(origin)
}
