package ingest

import (
	"net"
	"net/http"
	"strings"
)

// ClientIP returns the address the per-IP limit keys on. Scaleway Serverless
// Containers sit behind a gateway that appends the caller to X-Forwarded-For,
// so the last entry is the one a client cannot forge. Earlier entries can be.
func ClientIP(r *http.Request) string {
	if xff := r.Header.Values("X-Forwarded-For"); len(xff) > 0 {
		parts := strings.Split(xff[len(xff)-1], ",")
		if ip := strings.TrimSpace(parts[len(parts)-1]); ip != "" {
			return ip
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}
