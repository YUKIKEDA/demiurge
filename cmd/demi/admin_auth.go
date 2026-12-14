package main

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"math"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"demiurge/internal/config"
	"demiurge/internal/logging"
)

const (
	adminSessionCookieName   = "demi_admin_session"
	adminSessionTTL          = 12 * time.Hour
	defaultMaxAdminSessions  = 256
	defaultLoginMaxFailures  = 5
	defaultLoginWindow       = 5 * time.Minute
	defaultLoginCooldown     = 5 * time.Minute
	maxLoginRateLimitEntries = 1024
)

// AdminStatus describes the caller's authentication and administrative authorization state.
type AdminStatus struct {
	Configured     bool   `json:"configured"`
	BootstrapToken bool   `json:"bootstrap_token"`
	ProxyEnabled   bool   `json:"proxy_enabled"`
	Authenticated  bool   `json:"authenticated"`
	CanManage      bool   `json:"can_manage"`
	Role           string `json:"role"`           // "admin" | "user"
	User           string `json:"user,omitempty"` // Authenticated user identity
	AuthMethod     string `json:"auth_method"`    // "none" | "token" | "proxy_sso"
}

// ProxyAuthConfig configures enterprise reverse-proxy SSO header authentication (Trusted Header Auth).
type ProxyAuthConfig struct {
	Enabled           bool
	UserHeader        string
	GroupsHeader      string
	AdminUsers        []string
	AdminGroups       []string
	TrustedProxyCIDRs []string
}

type loginAttemptState struct {
	failures     int
	windowStart  time.Time
	blockedUntil time.Time
}

// AdminAuth manages runtime RBAC for server-wide mutating operations (watched repositories, team AI config).
// By default, even on localhost, callers start in general-user view (CanManage=false) until authenticated via
// Trusted Proxy SSO admin role or DEMI_ADMIN_TOKEN.
type AdminAuth struct {
	AdminToken         string
	BootstrapGenerated bool
	ListenAddr         string
	Proxy              ProxyAuthConfig

	mu               sync.RWMutex
	sessions         map[string]time.Time
	maxSessions      int
	loginAttempts    map[string]loginAttemptState
	loginMaxEntries  int
	loginMaxFailures int
	loginWindow      time.Duration
	loginCooldown    time.Duration
	nowFunc          func() time.Time
}

func NewAdminAuth(adminToken, listenAddr string) *AdminAuth {
	return &AdminAuth{
		AdminToken: strings.TrimSpace(adminToken),
		ListenAddr: strings.TrimSpace(listenAddr),
		Proxy: ProxyAuthConfig{
			UserHeader:        "X-Forwarded-User",
			GroupsHeader:      "X-Forwarded-Groups",
			TrustedProxyCIDRs: []string{"127.0.0.1/32", "::1/128"},
		},
		sessions:         make(map[string]time.Time),
		maxSessions:      defaultMaxAdminSessions,
		loginAttempts:    make(map[string]loginAttemptState),
		loginMaxEntries:  maxLoginRateLimitEntries,
		loginMaxFailures: defaultLoginMaxFailures,
		loginWindow:      defaultLoginWindow,
		loginCooldown:    defaultLoginCooldown,
		nowFunc:          time.Now,
	}
}

func NewAdminAuthFromConfig(cfg config.Config) *AdminAuth {
	a := NewAdminAuth(cfg.AdminToken, cfg.Addr)
	a.Proxy.Enabled = cfg.Auth.ProxyEnabled
	if strings.TrimSpace(cfg.Auth.UserHeader) != "" {
		a.Proxy.UserHeader = strings.TrimSpace(cfg.Auth.UserHeader)
	}
	if strings.TrimSpace(cfg.Auth.GroupsHeader) != "" {
		a.Proxy.GroupsHeader = strings.TrimSpace(cfg.Auth.GroupsHeader)
	}
	a.Proxy.AdminUsers = append([]string(nil), cfg.Auth.AdminUsers...)
	a.Proxy.AdminGroups = append([]string(nil), cfg.Auth.AdminGroups...)
	if len(cfg.Auth.TrustedProxyCIDRs) > 0 {
		a.Proxy.TrustedProxyCIDRs = append([]string(nil), cfg.Auth.TrustedProxyCIDRs...)
	}
	return a
}

func (a *AdminAuth) now() time.Time {
	if a != nil && a.nowFunc != nil {
		return a.nowFunc()
	}
	return time.Now()
}

// EnsureBootstrapToken generates a random per-process bootstrap admin token when neither
// DEMI_ADMIN_TOKEN nor reverse-proxy SSO is configured, so local operators can log into
// Admin Mode immediately using the token printed at server startup.
func (a *AdminAuth) EnsureBootstrapToken() (string, bool) {
	if a == nil || a.AdminToken != "" || a.Proxy.Enabled {
		return "", false
	}
	var b [12]byte
	_, _ = rand.Read(b[:])
	tok := "demi_adm_" + hex.EncodeToString(b[:])
	a.AdminToken = tok
	a.BootstrapGenerated = true
	return tok, true
}

func (a *AdminAuth) isTrustedProxyIP(ip net.IP) bool {
	if a == nil || !a.Proxy.Enabled || ip == nil {
		return false
	}
	cidrs := a.Proxy.TrustedProxyCIDRs
	if len(cidrs) == 0 {
		return ip.IsLoopback()
	}
	for _, entry := range cidrs {
		e := strings.TrimSpace(entry)
		if e == "" {
			continue
		}
		if strings.Contains(e, "/") {
			if _, network, pErr := net.ParseCIDR(e); pErr == nil && network.Contains(ip) {
				return true
			}
		} else if parsed := net.ParseIP(e); parsed != nil && parsed.Equal(ip) {
			return true
		}
	}
	return false
}

// @relation(SPEC-019)
func (a *AdminAuth) isTrustedProxyRemote(remoteAddr string) bool {
	if a == nil || !a.Proxy.Enabled {
		return false
	}
	addr := strings.TrimSpace(remoteAddr)
	if addr == "" {
		return false
	}
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		host = addr
	}
	ip := net.ParseIP(strings.Trim(host, "[]"))
	return a.isTrustedProxyIP(ip)
}

// @relation(SPEC-019)
// isSecureRequest returns true when the connection uses TLS directly or arrives over HTTPS via a trusted reverse proxy.
func (a *AdminAuth) isSecureRequest(r *http.Request) bool {
	if r == nil {
		return false
	}
	if r.TLS != nil {
		return true
	}
	if a != nil && a.isTrustedProxyRemote(r.RemoteAddr) {
		proto := strings.TrimSpace(r.Header.Get("X-Forwarded-Proto"))
		if idx := strings.Index(proto, ","); idx >= 0 {
			proto = strings.TrimSpace(proto[:idx])
		}
		if strings.EqualFold(proto, "https") {
			return true
		}
	}
	return false
}

func (a *AdminAuth) clientKey(r *http.Request) string {
	if r == nil {
		return "unknown"
	}
	if a != nil && a.isTrustedProxyRemote(r.RemoteAddr) {
		if xff := strings.TrimSpace(r.Header.Get("X-Forwarded-For")); xff != "" {
			parts := strings.Split(xff, ",")
			var fallbackIP net.IP
			for i := len(parts) - 1; i >= 0; i-- {
				cand := strings.Trim(strings.TrimSpace(parts[i]), "[]")
				ip := net.ParseIP(cand)
				if ip == nil {
					continue
				}
				if fallbackIP == nil {
					fallbackIP = ip
				}
				if !a.isTrustedProxyIP(ip) {
					return ip.String()
				}
			}
			if fallbackIP != nil {
				return fallbackIP.String()
			}
		}
		if xri := strings.TrimSpace(r.Header.Get("X-Real-IP")); xri != "" {
			if ip := net.ParseIP(strings.Trim(xri, "[]")); ip != nil {
				return ip.String()
			}
		}
	}
	addr := strings.TrimSpace(r.RemoteAddr)
	if addr == "" {
		return "unknown"
	}
	if host, _, err := net.SplitHostPort(addr); err == nil && host != "" {
		return host
	}
	return addr
}

func (a *AdminAuth) loginLimits() (maxFail int, window, cooldown time.Duration) {
	maxFail = a.loginMaxFailures
	if maxFail <= 0 {
		maxFail = defaultLoginMaxFailures
	}
	window = a.loginWindow
	if window <= 0 {
		window = defaultLoginWindow
	}
	cooldown = a.loginCooldown
	if cooldown <= 0 {
		cooldown = defaultLoginCooldown
	}
	return maxFail, window, cooldown
}

func (a *AdminAuth) loginMaxEntryCap() int {
	if a != nil && a.loginMaxEntries > 0 {
		return a.loginMaxEntries
	}
	return maxLoginRateLimitEntries
}

func (a *AdminAuth) pruneLoginAttemptsLocked(now time.Time, window time.Duration, incomingKey string) {
	maxCap := a.loginMaxEntryCap()
	_, exists := a.loginAttempts[incomingKey]
	if len(a.loginAttempts) < maxCap || (exists && len(a.loginAttempts) <= maxCap) {
		return
	}
	for k, st := range a.loginAttempts {
		if now.After(st.blockedUntil) && now.Sub(st.windowStart) > window {
			delete(a.loginAttempts, k)
		}
	}
	target := maxCap
	if !exists {
		target = maxCap - 1
	}
	for len(a.loginAttempts) > target {
		var evictKey string
		var evictTime time.Time
		evictBlocked := true
		first := true
		for k, st := range a.loginAttempts {
			if k == incomingKey {
				continue
			}
			isBlocked := now.Before(st.blockedUntil)
			candTime := st.windowStart
			if isBlocked {
				candTime = st.blockedUntil
			}
			// Prefer evicting non-blocked entries over actively blocked ones, oldest first.
			if first || (evictBlocked && !isBlocked) || (evictBlocked == isBlocked && candTime.Before(evictTime)) {
				evictKey = k
				evictTime = candTime
				evictBlocked = isBlocked
				first = false
			}
		}
		if evictKey == "" {
			break
		}
		delete(a.loginAttempts, evictKey)
	}
}

// @relation(SPEC-019)
func (a *AdminAuth) checkLoginRateLimit(key string) (time.Duration, bool) {
	if a == nil {
		return 0, false
	}
	now := a.now()
	_, window, _ := a.loginLimits()
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.loginAttempts == nil {
		return 0, false
	}
	st, ok := a.loginAttempts[key]
	if !ok {
		return 0, false
	}
	if now.Before(st.blockedUntil) {
		return st.blockedUntil.Sub(now), true
	}
	if now.Sub(st.windowStart) > window {
		delete(a.loginAttempts, key)
	}
	return 0, false
}

// @relation(SPEC-019)
func (a *AdminAuth) recordLoginFailure(key string) {
	if a == nil {
		return
	}
	now := a.now()
	maxFail, window, cooldown := a.loginLimits()
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.loginAttempts == nil {
		a.loginAttempts = make(map[string]loginAttemptState)
	}
	a.pruneLoginAttemptsLocked(now, window, key)

	st := a.loginAttempts[key]
	if st.windowStart.IsZero() || now.Sub(st.windowStart) > window || (!st.blockedUntil.IsZero() && now.After(st.blockedUntil)) {
		st = loginAttemptState{windowStart: now}
	}
	st.failures++
	if st.failures >= maxFail {
		st.blockedUntil = now.Add(cooldown)
	}
	a.loginAttempts[key] = st
}

func (a *AdminAuth) clearLoginFailures(key string) {
	if a == nil {
		return
	}
	a.mu.Lock()
	delete(a.loginAttempts, key)
	a.mu.Unlock()
}

func containsFold(list []string, target string) bool {
	t := strings.TrimSpace(target)
	if t == "" {
		return false
	}
	for _, item := range list {
		if strings.EqualFold(strings.TrimSpace(item), t) {
			return true
		}
	}
	return false
}

func parseHeaderGroups(raw string) []string {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	fields := strings.FieldsFunc(raw, func(r rune) bool {
		return r == ',' || r == ';'
	})
	out := make([]string, 0, len(fields))
	for _, f := range fields {
		if s := strings.TrimSpace(f); s != "" {
			out = append(out, s)
		}
	}
	return out
}

func (a *AdminAuth) resolveProxySSO(r *http.Request) (user string, isAdmin bool, ok bool) {
	if a == nil || !a.Proxy.Enabled || r == nil {
		return "", false, false
	}
	if !a.isTrustedProxyRemote(r.RemoteAddr) {
		return "", false, false
	}
	userHdr := a.Proxy.UserHeader
	if userHdr == "" {
		userHdr = "X-Forwarded-User"
	}
	user = strings.TrimSpace(r.Header.Get(userHdr))
	if user == "" {
		return "", false, false
	}
	if containsFold(a.Proxy.AdminUsers, user) {
		return user, true, true
	}
	groupsHdr := a.Proxy.GroupsHeader
	if groupsHdr == "" {
		groupsHdr = "X-Forwarded-Groups"
	}
	for _, grp := range parseHeaderGroups(r.Header.Get(groupsHdr)) {
		if containsFold(a.Proxy.AdminGroups, grp) {
			return user, true, true
		}
	}
	return user, false, true
}

func (a *AdminAuth) verifyToken(candidate string) bool {
	if a == nil || a.AdminToken == "" || candidate == "" {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(a.AdminToken), []byte(candidate)) == 1
}

func (a *AdminAuth) hasValidSession(r *http.Request) bool {
	if a == nil || r == nil {
		return false
	}
	if hdr := strings.TrimSpace(r.Header.Get("X-Demi-Admin-Token")); hdr != "" && a.verifyToken(hdr) {
		return true
	}
	c, err := r.Cookie(adminSessionCookieName)
	if err != nil || strings.TrimSpace(c.Value) == "" {
		return false
	}
	a.mu.RLock()
	exp, ok := a.sessions[c.Value]
	a.mu.RUnlock()
	if !ok {
		return false
	}
	if a.now().After(exp) {
		a.mu.Lock()
		delete(a.sessions, c.Value)
		a.mu.Unlock()
		return false
	}
	return true
}

// @relation(SPEC-019)
// Status returns the current request's authentication and administrative authorization status.
func (a *AdminAuth) Status(r *http.Request) AdminStatus {
	if a == nil {
		return AdminStatus{Role: "user", AuthMethod: "none"}
	}
	st := AdminStatus{
		Configured:     a.AdminToken != "",
		BootstrapToken: a.BootstrapGenerated,
		ProxyEnabled:   a.Proxy.Enabled,
		Role:           "user",
		AuthMethod:     "none",
	}

	// 1. Enterprise Reverse-Proxy Trusted Header SSO
	if user, isAdmin, ok := a.resolveProxySSO(r); ok {
		st.Authenticated = true
		st.User = user
		st.AuthMethod = "proxy_sso"
		if isAdmin {
			st.Role = "admin"
			st.CanManage = true
			return st
		}
	}

	// 2. Explicit DEMI_ADMIN_TOKEN session or header (can elevate even under proxy SSO if token is configured)
	if a.hasValidSession(r) {
		st.Authenticated = true
		st.Role = "admin"
		st.CanManage = true
		if st.User == "" {
			st.User = "admin"
		}
		st.AuthMethod = "token"
		return st
	}

	return st
}

func (a *AdminAuth) pruneExpiredSessionsLocked(now time.Time) {
	for sid, exp := range a.sessions {
		if now.After(exp) {
			delete(a.sessions, sid)
		}
	}
}

// @relation(SPEC-019)
func (a *AdminAuth) createSession() string {
	var b [32]byte
	_, _ = rand.Read(b[:])
	sid := hex.EncodeToString(b[:])
	now := a.now()
	maxCap := a.maxSessions
	if maxCap <= 0 {
		maxCap = defaultMaxAdminSessions
	}

	a.mu.Lock()
	if a.sessions == nil {
		a.sessions = make(map[string]time.Time)
	}
	a.pruneExpiredSessionsLocked(now)
	for len(a.sessions) >= maxCap {
		var oldestKey string
		var oldestExp time.Time
		first := true
		for k, exp := range a.sessions {
			if first || exp.Before(oldestExp) {
				oldestKey = k
				oldestExp = exp
				first = false
			}
		}
		if oldestKey == "" {
			break
		}
		delete(a.sessions, oldestKey)
	}
	a.sessions[sid] = now.Add(adminSessionTTL)
	a.mu.Unlock()
	return sid
}

func (a *AdminAuth) deleteSession(r *http.Request) {
	if a == nil || r == nil {
		return
	}
	c, err := r.Cookie(adminSessionCookieName)
	if err != nil || c.Value == "" {
		return
	}
	a.mu.Lock()
	delete(a.sessions, c.Value)
	a.mu.Unlock()
}

// @relation(SPEC-019)
// requireAdmin enforces admin RBAC on server-wide mutating routes and records denied attempts to the audit log.
func (s *Server) requireAdmin(w http.ResponseWriter, r *http.Request, action, target string) (string, bool) {
	auth := s.adminAuth()
	st := auth.Status(r)
	if st.CanManage {
		actor := st.User
		if actor == "" {
			actor = "admin"
		}
		return actor, true
	}
	actor := st.User
	if actor == "" {
		actor = "anonymous"
	}
	logging.Audit(r.Context(), actor, action, target, "denied",
		"remote_addr", r.RemoteAddr,
		"auth_method", st.AuthMethod,
		"reason", "admin_auth_required",
	)
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusForbidden)
	_ = json.NewEncoder(w).Encode(map[string]string{
		"error":      "管理者権限が必要です（設定画面から管理者認証を行うか、SSO管理者グループでアクセスしてください）",
		"code":       "admin_required",
		"request_id": logging.RequestID(r.Context()),
	})
	return "", false
}

func (s *Server) adminAuth() *AdminAuth {
	if s.Admin == nil {
		s.Admin = NewAdminAuth("", "127.0.0.1:8080")
	}
	return s.Admin
}

func (s *Server) handleAdminStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	writeJSON(w, http.StatusOK, s.adminAuth().Status(r))
}

// @relation(SPEC-019)
func (s *Server) handleAdminLogin(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	auth := s.adminAuth()
	if auth.AdminToken == "" {
		writeErr(w, http.StatusBadRequest, errors.New("DEMI_ADMIN_TOKEN がサーバーに設定されていません"))
		return
	}
	clientKey := auth.clientKey(r)
	if retryAfter, blocked := auth.checkLoginRateLimit(clientKey); blocked {
		secs := int(math.Ceil(retryAfter.Seconds()))
		if secs < 1 {
			secs = 1
		}
		w.Header().Set("Retry-After", strconv.Itoa(secs))
		logging.Audit(r.Context(), "anonymous", "admin.login", "admin_session", "rate_limited",
			"remote_addr", r.RemoteAddr,
			"client_key", clientKey,
			"retry_after_sec", secs,
		)
		writeErr(w, http.StatusTooManyRequests, errors.New("ログイン試行回数が上限に達しました。しばらく待ってから再試行してください"))
		return
	}
	var req struct {
		Token string `json:"token"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, errors.New("invalid JSON"))
		return
	}
	if !auth.verifyToken(strings.TrimSpace(req.Token)) {
		auth.recordLoginFailure(clientKey)
		logging.Audit(r.Context(), "anonymous", "admin.login", "admin_session", "denied", "remote_addr", r.RemoteAddr, "client_key", clientKey)
		writeErr(w, http.StatusUnauthorized, errors.New("管理者トークンが一致しません"))
		return
	}
	auth.clearLoginFailures(clientKey)
	sid := auth.createSession()
	http.SetCookie(w, &http.Cookie{
		Name:     adminSessionCookieName,
		Value:    sid,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   auth.isSecureRequest(r),
		MaxAge:   int(adminSessionTTL.Seconds()),
	})
	logging.Audit(r.Context(), "admin", "admin.login", "admin_session", "success", "remote_addr", r.RemoteAddr)
	writeJSON(w, http.StatusOK, AdminStatus{
		Configured:     true,
		BootstrapToken: auth.BootstrapGenerated,
		ProxyEnabled:   auth.Proxy.Enabled,
		Authenticated:  true,
		CanManage:      true,
		Role:           "admin",
		User:           "admin",
		AuthMethod:     "token",
	})
}

func (s *Server) handleAdminLogout(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	auth := s.adminAuth()
	auth.deleteSession(r)
	http.SetCookie(w, &http.Cookie{
		Name:     adminSessionCookieName,
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   auth.isSecureRequest(r),
		MaxAge:   -1,
	})
	logging.Audit(r.Context(), "admin", "admin.logout", "admin_session", "success", "remote_addr", r.RemoteAddr)
	st := auth.Status(r)
	// Ensure token session is cleared in immediate response
	if st.AuthMethod == "token" {
		st.Authenticated = false
		st.CanManage = false
		st.Role = "user"
		st.User = ""
		st.AuthMethod = "none"
	}
	writeJSON(w, http.StatusOK, st)
}
