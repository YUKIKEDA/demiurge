package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// @relation(SPEC-019)
func TestAdminAuth_SessionGCAndCap(t *testing.T) {
	now := time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)
	a := NewAdminAuth("secret-token", "127.0.0.1:8080")
	a.maxSessions = 3
	a.nowFunc = func() time.Time { return now }

	s1 := a.createSession()
	now = now.Add(1 * time.Minute)
	s2 := a.createSession()
	now = now.Add(1 * time.Minute)
	s3 := a.createSession()
	if len(a.sessions) != 3 {
		t.Fatalf("expected 3 sessions, got %d", len(a.sessions))
	}

	// Creating a 4th session while all 3 are active must evict the oldest (s1) to respect maxSessions.
	now = now.Add(1 * time.Minute)
	s4 := a.createSession()
	if len(a.sessions) != 3 {
		t.Fatalf("expected session map capped at 3, got %d", len(a.sessions))
	}
	if _, exists := a.sessions[s1]; exists {
		t.Fatalf("expected oldest session s1 to be evicted")
	}
	if _, exists := a.sessions[s2]; !exists {
		t.Fatalf("expected s2 to remain")
	}
	if _, exists := a.sessions[s3]; !exists {
		t.Fatalf("expected s3 to remain")
	}
	if _, exists := a.sessions[s4]; !exists {
		t.Fatalf("expected s4 to exist")
	}

	// Advance clock past TTL; creating a new session must purge all expired entries automatically.
	now = now.Add(adminSessionTTL + time.Minute)
	s5 := a.createSession()
	if len(a.sessions) != 1 {
		t.Fatalf("expected expired sessions purged leaving 1 session, got %d", len(a.sessions))
	}
	if _, exists := a.sessions[s5]; !exists {
		t.Fatalf("expected new session s5 to exist")
	}
}

// @relation(SPEC-019)
func TestAdminAuth_IsTrustedProxyRemoteRejectsEmpty(t *testing.T) {
	a := NewAdminAuth("secret-token", "127.0.0.1:8080")
	a.Proxy.Enabled = true
	a.Proxy.TrustedProxyCIDRs = []string{"127.0.0.1/32", "::1/128"}

	if a.isTrustedProxyRemote("") {
		t.Fatalf("expected isTrustedProxyRemote(\"\") to return false")
	}
	if a.isTrustedProxyRemote("   ") {
		t.Fatalf("expected isTrustedProxyRemote(\"   \") to return false")
	}
	if !a.isTrustedProxyRemote("127.0.0.1:12345") {
		t.Fatalf("expected loopback proxy remote to be trusted")
	}
	if a.isTrustedProxyRemote("198.51.100.10:12345") {
		t.Fatalf("expected untrusted external remote to be rejected")
	}
}

// @relation(SPEC-019)
func TestHandleAdminLogin_RateLimit429(t *testing.T) {
	now := time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)
	auth := NewAdminAuth("correct-secret", "127.0.0.1:8080")
	auth.loginMaxFailures = 3
	auth.loginWindow = 5 * time.Minute
	auth.loginCooldown = 2 * time.Minute
	auth.nowFunc = func() time.Time { return now }

	srv := &Server{Admin: auth}
	mux := http.NewServeMux()
	srv.RegisterRoutes(mux)

	postLogin := func(remoteAddr, token string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/api/admin/login", strings.NewReader(`{"token":"`+token+`"}`))
		req.RemoteAddr = remoteAddr
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		return rec
	}

	// 3 consecutive failures from 203.0.113.5 -> 401 each time.
	for i := 0; i < 3; i++ {
		rec := postLogin("203.0.113.5:50000", "wrong-token")
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("attempt %d: expected 401, got %d", i+1, rec.Code)
		}
	}

	// 4th attempt (even with valid token) must be rate-limited with 429 + Retry-After.
	blocked := postLogin("203.0.113.5:50001", "correct-secret")
	if blocked.Code != http.StatusTooManyRequests {
		t.Fatalf("expected 429 Too Many Requests, got %d body=%s", blocked.Code, blocked.Body.String())
	}
	if blocked.Header().Get("Retry-After") == "" {
		t.Fatalf("expected Retry-After header on 429 response")
	}

	// A different client IP is NOT blocked.
	other := postLogin("203.0.113.9:50002", "correct-secret")
	if other.Code != http.StatusOK {
		t.Fatalf("expected other client IP to succeed with 200, got %d", other.Code)
	}

	// After cooldown elapses, original client can log in again.
	now = now.Add(3 * time.Minute)
	recovered := postLogin("203.0.113.5:50003", "correct-secret")
	if recovered.Code != http.StatusOK {
		t.Fatalf("expected login to succeed after cooldown, got %d body=%s", recovered.Code, recovered.Body.String())
	}
}

// @relation(SPEC-019)
func TestHandleAdminLogin_SecureCookieBehindTrustedProxy(t *testing.T) {
	auth := NewAdminAuth("proxy-secret", "127.0.0.1:8080")
	auth.Proxy.Enabled = true
	auth.Proxy.TrustedProxyCIDRs = []string{"127.0.0.1/32"}

	srv := &Server{Admin: auth}
	mux := http.NewServeMux()
	srv.RegisterRoutes(mux)

	// 1. Trusted proxy + X-Forwarded-Proto: https -> Secure=true
	reqHTTPS := httptest.NewRequest(http.MethodPost, "/api/admin/login", strings.NewReader(`{"token":"proxy-secret"}`))
	reqHTTPS.RemoteAddr = "127.0.0.1:44321"
	reqHTTPS.Header.Set("X-Forwarded-Proto", "https")
	recHTTPS := httptest.NewRecorder()
	mux.ServeHTTP(recHTTPS, reqHTTPS)
	if recHTTPS.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", recHTTPS.Code)
	}
	cookies := recHTTPS.Result().Cookies()
	if len(cookies) == 0 || !cookies[0].Secure {
		t.Fatalf("expected Secure cookie behind trusted HTTPS proxy, got %+v", cookies)
	}

	// 2. Untrusted remote spoofing X-Forwarded-Proto: https -> Secure=false
	reqSpoof := httptest.NewRequest(http.MethodPost, "/api/admin/login", strings.NewReader(`{"token":"proxy-secret"}`))
	reqSpoof.RemoteAddr = "198.51.100.20:44321"
	reqSpoof.Header.Set("X-Forwarded-Proto", "https")
	recSpoof := httptest.NewRecorder()
	mux.ServeHTTP(recSpoof, reqSpoof)
	if recSpoof.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", recSpoof.Code)
	}
	spoofCookies := recSpoof.Result().Cookies()
	if len(spoofCookies) == 0 || spoofCookies[0].Secure {
		t.Fatalf("expected Secure=false when X-Forwarded-Proto comes from untrusted remote, got %+v", spoofCookies)
	}
}

// @relation(SPEC-019)
func TestWrapHTTP_CSRFAndCSPHeaders(t *testing.T) {
	auth := NewAdminAuth("csrf-secret", "127.0.0.1:18080")
	srv := &Server{Admin: auth}
	mux := http.NewServeMux()
	srv.RegisterRoutes(mux)
	handler := WrapHTTP(mux)

	// 1. CSP header is attached to responses.
	reqGet := httptest.NewRequest(http.MethodGet, "/api/admin/status", nil)
	reqGet.Host = "127.0.0.1:18080"
	recGet := httptest.NewRecorder()
	handler.ServeHTTP(recGet, reqGet)
	csp := recGet.Header().Get("Content-Security-Policy")
	if !strings.Contains(csp, "default-src 'self'") || !strings.Contains(csp, "script-src 'self'") || !strings.Contains(csp, "frame-ancestors 'none'") {
		t.Fatalf("unexpected Content-Security-Policy header: %q", csp)
	}

	// 2. Cross-origin POST with mismatched Origin is rejected with 403 csrf_rejected.
	reqCrossOrigin := httptest.NewRequest(http.MethodPost, "/api/admin/login", strings.NewReader(`{"token":"csrf-secret"}`))
	reqCrossOrigin.Host = "127.0.0.1:18080"
	reqCrossOrigin.RemoteAddr = "127.0.0.1:50000"
	reqCrossOrigin.Header.Set("Origin", "https://evil.example")
	recCrossOrigin := httptest.NewRecorder()
	handler.ServeHTTP(recCrossOrigin, reqCrossOrigin)
	if recCrossOrigin.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for cross-origin POST, got %d body=%s", recCrossOrigin.Code, recCrossOrigin.Body.String())
	}
	var errBody map[string]string
	_ = json.Unmarshal(recCrossOrigin.Body.Bytes(), &errBody)
	if errBody["code"] != "csrf_rejected" {
		t.Fatalf("expected code=csrf_rejected, got %+v", errBody)
	}

	// 3. Cross-site POST with Sec-Fetch-Site: cross-site is rejected.
	reqCrossSite := httptest.NewRequest(http.MethodPost, "/api/admin/login", strings.NewReader(`{"token":"csrf-secret"}`))
	reqCrossSite.Host = "127.0.0.1:18080"
	reqCrossSite.RemoteAddr = "127.0.0.1:50000"
	reqCrossSite.Header.Set("Sec-Fetch-Site", "cross-site")
	recCrossSite := httptest.NewRecorder()
	handler.ServeHTTP(recCrossSite, reqCrossSite)
	if recCrossSite.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for Sec-Fetch-Site: cross-site POST, got %d", recCrossSite.Code)
	}

	// 4. Null Origin on mutating request is rejected.
	reqNullOrigin := httptest.NewRequest(http.MethodDelete, "/api/items/SPEC-001", nil)
	reqNullOrigin.Host = "127.0.0.1:18080"
	reqNullOrigin.Header.Set("Origin", "null")
	recNullOrigin := httptest.NewRecorder()
	handler.ServeHTTP(recNullOrigin, reqNullOrigin)
	if recNullOrigin.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for Origin: null DELETE, got %d", recNullOrigin.Code)
	}

	// 5. Same-origin POST succeeds.
	reqSameOrigin := httptest.NewRequest(http.MethodPost, "/api/admin/login", strings.NewReader(`{"token":"csrf-secret"}`))
	reqSameOrigin.Host = "127.0.0.1:18080"
	reqSameOrigin.RemoteAddr = "127.0.0.1:50000"
	reqSameOrigin.Header.Set("Origin", "http://127.0.0.1:18080")
	reqSameOrigin.Header.Set("Sec-Fetch-Site", "same-origin")
	recSameOrigin := httptest.NewRecorder()
	handler.ServeHTTP(recSameOrigin, reqSameOrigin)
	if recSameOrigin.Code != http.StatusOK {
		t.Fatalf("expected 200 for same-origin POST, got %d body=%s", recSameOrigin.Code, recSameOrigin.Body.String())
	}
}

// @relation(SPEC-019)
func TestAdminAuth_ClientKeyRightmostUntrustedXFF(t *testing.T) {
	a := NewAdminAuth("secret-token", "127.0.0.1:8080")
	a.Proxy.Enabled = true
	a.Proxy.TrustedProxyCIDRs = []string{"127.0.0.1/32", "10.0.0.0/24"}

	// 1. Spoofed leftmost IP in X-Forwarded-For must be ignored in favor of rightmost untrusted IP.
	reqSpoofXFF := httptest.NewRequest(http.MethodPost, "/api/admin/login", nil)
	reqSpoofXFF.RemoteAddr = "127.0.0.1:50000"
	reqSpoofXFF.Header.Set("X-Forwarded-For", "198.51.100.99, 203.0.113.5")
	if got := a.clientKey(reqSpoofXFF); got != "203.0.113.5" {
		t.Fatalf("expected rightmost untrusted IP 203.0.113.5, got %q", got)
	}

	// 2. Multi-hop trusted proxies on the right are skipped to find the real client IP.
	reqMultiHop := httptest.NewRequest(http.MethodPost, "/api/admin/login", nil)
	reqMultiHop.RemoteAddr = "127.0.0.1:50001"
	reqMultiHop.Header.Set("X-Forwarded-For", "198.51.100.99, 203.0.113.7, 10.0.0.15")
	if got := a.clientKey(reqMultiHop); got != "203.0.113.7" {
		t.Fatalf("expected real client IP 203.0.113.7 across trusted hops, got %q", got)
	}

	// 3. Untrusted remote cannot spoof X-Forwarded-For at all.
	reqUntrusted := httptest.NewRequest(http.MethodPost, "/api/admin/login", nil)
	reqUntrusted.RemoteAddr = "203.0.113.42:50002"
	reqUntrusted.Header.Set("X-Forwarded-For", "198.51.100.99")
	if got := a.clientKey(reqUntrusted); got != "203.0.113.42" {
		t.Fatalf("expected RemoteAddr IP 203.0.113.42 for untrusted remote, got %q", got)
	}
}

// @relation(SPEC-019)
func TestAdminAuth_LoginRateLimitCapEviction(t *testing.T) {
	now := time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)
	a := NewAdminAuth("secret-token", "127.0.0.1:8080")
	a.loginMaxEntries = 3
	a.loginMaxFailures = 2
	a.loginWindow = 5 * time.Minute
	a.loginCooldown = 5 * time.Minute
	a.nowFunc = func() time.Time { return now }

	// Block ip1 (2 failures).
	a.recordLoginFailure("203.0.113.1")
	a.recordLoginFailure("203.0.113.1")
	if _, blocked := a.checkLoginRateLimit("203.0.113.1"); !blocked {
		t.Fatalf("expected 203.0.113.1 to be blocked")
	}

	// Add 2 non-blocked entries to reach cap=3.
	now = now.Add(10 * time.Second)
	a.recordLoginFailure("203.0.113.2")
	now = now.Add(10 * time.Second)
	a.recordLoginFailure("203.0.113.3")
	if len(a.loginAttempts) != 3 {
		t.Fatalf("expected 3 rate-limit entries, got %d", len(a.loginAttempts))
	}

	// Adding a 4th distinct IP within the active window must enforce the hard cap by evicting
	// the oldest non-blocked entry (203.0.113.2) while preserving actively blocked 203.0.113.1.
	now = now.Add(10 * time.Second)
	a.recordLoginFailure("203.0.113.4")
	if len(a.loginAttempts) != 3 {
		t.Fatalf("expected rate-limit map capped at 3, got %d", len(a.loginAttempts))
	}
	if _, blocked := a.checkLoginRateLimit("203.0.113.1"); !blocked {
		t.Fatalf("expected actively blocked 203.0.113.1 to be preserved")
	}
	if _, exists := a.loginAttempts["203.0.113.2"]; exists {
		t.Fatalf("expected oldest non-blocked entry 203.0.113.2 to be evicted")
	}
	if _, exists := a.loginAttempts["203.0.113.3"]; !exists {
		t.Fatalf("expected 203.0.113.3 to remain")
	}
	if _, exists := a.loginAttempts["203.0.113.4"]; !exists {
		t.Fatalf("expected 203.0.113.4 to exist")
	}
}
