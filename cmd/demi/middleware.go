package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"runtime/debug"
	"strings"
	"time"

	"demiurge/internal/logging"
)

const (
	maxRequestBodyBytes   = 4 << 20 // 4 MiB
	contentSecurityPolicy = "default-src 'self'; " +
		"script-src 'self'; " +
		"style-src 'self' 'unsafe-inline' https://fonts.googleapis.com; " +
		"font-src 'self' https://fonts.gstatic.com data:; " +
		"img-src 'self' data: blob:; " +
		"connect-src 'self'; " +
		"frame-ancestors 'none'; " +
		"base-uri 'self'; " +
		"form-action 'self'"
)

type statusRecorder struct {
	http.ResponseWriter
	status      int
	wroteHeader bool
}

func (sr *statusRecorder) WriteHeader(code int) {
	if sr.wroteHeader {
		return
	}
	sr.status = code
	sr.wroteHeader = true
	sr.ResponseWriter.WriteHeader(code)
}

func (sr *statusRecorder) Write(b []byte) (int, error) {
	if !sr.wroteHeader {
		sr.WriteHeader(http.StatusOK)
	}
	return sr.ResponseWriter.Write(b)
}

// Unwrap exposes the underlying http.ResponseWriter so http.ResponseController (e.g. Flush) works through WrapHTTP.
func (sr *statusRecorder) Unwrap() http.ResponseWriter {
	return sr.ResponseWriter
}

func generateRequestID() string {
	var b [12]byte
	if _, err := rand.Read(b[:]); err != nil {
		return fmt.Sprintf("req-%d", time.Now().UnixNano())
	}
	return hex.EncodeToString(b[:])
}

func sanitizeRequestID(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" || len(s) > 64 {
		return ""
	}
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			continue
		}
		return ""
	}
	return s
}

func isMutatingMethod(method string) bool {
	switch method {
	case http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
		return true
	default:
		return false
	}
}

// @relation(SPEC-019)
// checkCSRFSameOrigin rejects cross-origin state-changing browser requests based on Sec-Fetch-Site and Origin headers.
func checkCSRFSameOrigin(r *http.Request) (bool, string) {
	if !isMutatingMethod(r.Method) {
		return true, ""
	}
	if sfs := strings.ToLower(strings.TrimSpace(r.Header.Get("Sec-Fetch-Site"))); sfs != "" {
		switch sfs {
		case "same-origin", "same-site", "none":
			// allowed
		default:
			return false, "cross_site_fetch"
		}
	}
	if origin := strings.TrimSpace(r.Header.Get("Origin")); origin != "" {
		if strings.EqualFold(origin, "null") {
			return false, "null_origin"
		}
		u, err := url.Parse(origin)
		if err != nil || u.Host == "" {
			return false, "invalid_origin"
		}
		if !strings.EqualFold(u.Host, r.Host) {
			return false, "origin_host_mismatch"
		}
	}
	return true, ""
}

// @relation(SPEC-019)
// WrapHTTP applies request ID correlation, security headers (including CSP), CSRF defense, body size bounds, panic recovery, and structured access logging.
func WrapHTTP(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		reqID := sanitizeRequestID(r.Header.Get("X-Request-ID"))
		if reqID == "" {
			reqID = generateRequestID()
		}
		ctx := logging.WithRequestID(r.Context(), reqID)
		r = r.WithContext(ctx)

		w.Header().Set("X-Request-ID", reqID)
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "strict-origin-when-cross-origin")
		w.Header().Set("Content-Security-Policy", contentSecurityPolicy)

		if r.Body != nil && r.Method != http.MethodGet && r.Method != http.MethodHead {
			r.Body = http.MaxBytesReader(w, r.Body, maxRequestBodyBytes)
		}

		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		defer func() {
			if pv := recover(); pv != nil {
				slog.ErrorContext(ctx, "http_panic_recovered",
					"request_id", reqID,
					"method", r.Method,
					"path", r.URL.Path,
					"panic", fmt.Sprint(pv),
					"stack", string(debug.Stack()),
				)
				if !rec.wroteHeader {
					rec.Header().Set("Content-Type", "application/json; charset=utf-8")
					rec.WriteHeader(http.StatusInternalServerError)
					_ = json.NewEncoder(rec).Encode(map[string]string{
						"error":      "internal server error",
						"request_id": reqID,
					})
				}
			}
			durMs := time.Since(start).Milliseconds()
			attrs := []any{
				"request_id", reqID,
				"method", r.Method,
				"path", r.URL.Path,
				"status", rec.status,
				"duration_ms", durMs,
				"remote_addr", r.RemoteAddr,
			}
			switch {
			case rec.status >= 500:
				slog.ErrorContext(ctx, "http_request", attrs...)
			case rec.status >= 400:
				slog.WarnContext(ctx, "http_request", attrs...)
			case strings.HasPrefix(r.URL.Path, "/api/"):
				slog.InfoContext(ctx, "http_request", attrs...)
			default:
				slog.DebugContext(ctx, "http_asset", attrs...)
			}
		}()

		if ok, reason := checkCSRFSameOrigin(r); !ok {
			logging.Audit(ctx, "anonymous", "http.csrf", r.URL.Path, "denied",
				"remote_addr", r.RemoteAddr,
				"origin", r.Header.Get("Origin"),
				"sec_fetch_site", r.Header.Get("Sec-Fetch-Site"),
				"reason", reason,
			)
			rec.Header().Set("Content-Type", "application/json; charset=utf-8")
			rec.WriteHeader(http.StatusForbidden)
			_ = json.NewEncoder(rec).Encode(map[string]string{
				"error":      "クロスオリジンからの変更リクエストは許可されていません",
				"code":       "csrf_rejected",
				"request_id": reqID,
			})
			return
		}

		next.ServeHTTP(rec, r)
	})
}
