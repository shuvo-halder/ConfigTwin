package httpapi

import (
	"crypto/sha256"
	"encoding/hex"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"
)

const rateLimitWindow = time.Minute

func (h *handler) allowLogin(w http.ResponseWriter, r *http.Request, email string) bool {
	allowed := true
	retryAfter := time.Duration(0)

	for _, key := range []string{
		"ip:" + clientKey(r),
		"account:" + strings.ToLower(strings.TrimSpace(email)),
	} {
		if ok, wait := h.loginLimiter.Allow(key); !ok {
			allowed = false
			if wait > retryAfter {
				retryAfter = wait
			}
		}
	}
	if !allowed {
		writeRateLimited(w, retryAfter)
	}
	return allowed
}

func (h *handler) allowEnrollment(w http.ResponseWriter, r *http.Request, token string) bool {
	allowed := true
	retryAfter := time.Duration(0)

	for _, key := range []string{
		"ip:" + clientKey(r),
		"token:" + tokenKey(token),
	} {
		if ok, wait := h.enrollmentLimiter.Allow(key); !ok {
			allowed = false
			if wait > retryAfter {
				retryAfter = wait
			}
		}
	}
	if !allowed {
		writeRateLimited(w, retryAfter)
	}
	return allowed
}

// clientKey deliberately uses the transport address rather than forwarded
// headers, which a client can spoof. Behind a reverse proxy, limits therefore
// apply to the proxy address.
func clientKey(r *http.Request) string {
	host, _, err := net.SplitHostPort(strings.TrimSpace(r.RemoteAddr))
	if err != nil {
		return strings.TrimSpace(r.RemoteAddr)
	}
	return host
}

// tokenKey hashes the presented token so raw secrets are never held as map
// keys longer than necessary and the key is bounded in length.
func tokenKey(token string) string {
	sum := sha256.Sum256([]byte(strings.TrimSpace(token)))
	return hex.EncodeToString(sum[:8])
}

func writeRateLimited(w http.ResponseWriter, retryAfter time.Duration) {
	if retryAfter < time.Second {
		retryAfter = time.Second
	}
	seconds := int((retryAfter + time.Second - 1) / time.Second)
	w.Header().Set("Retry-After", strconv.Itoa(seconds))
	writeError(w, http.StatusTooManyRequests, "too many requests")
}
