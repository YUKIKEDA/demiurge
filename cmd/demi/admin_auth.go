package main

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"demiurge/internal/config"
	"demiurge/internal/logging"
)

const (
	adminSessionCookieName = "demi_admin_session"
	adminSessionTTL        = 12 * time.Hour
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

// AdminAuth manages runtime RBAC for server-wide mutating operations (watched repositories, team AI config).
// By default, even on localhost, callers start in general-user view (CanManage=false) until authenticated via
// Trusted Proxy SSO admin role or DEMI_ADMIN_TOKEN.
type AdminAuth struct {
	AdminToken         string
	BootstrapGenerated bool
	ListenAddr         string
	Proxy              ProxyAuthConfig

	mu       sync.RWMutex
	sessions map[string]time.Time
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
		sessions: make(map[string]time.Time),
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

func (a *AdminAuth) isTrustedProxyRemote(remoteAddr string) bool {
	if a == nil || !a.Proxy.Enabled {
		return false
	}
	addr := strings.TrimSpace(remoteAddr)
	if addr == "" {
		return true
	}
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		host = addr
	}
	ip := net.ParseIP(strings.Trim(host, "[]"))
	if ip == nil {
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
	if time.Now().After(exp) {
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

func (a *AdminAuth) createSession() string {
	var b [32]byte
	_, _ = rand.Read(b[:])
	sid := hex.EncodeToString(b[:])
	a.mu.Lock()
	a.sessions[sid] = time.Now().Add(adminSessionTTL)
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
	var req struct {
		Token string `json:"token"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, errors.New("invalid JSON"))
		return
	}
	if !auth.verifyToken(strings.TrimSpace(req.Token)) {
		logging.Audit(r.Context(), "anonymous", "admin.login", "admin_session", "denied", "remote_addr", r.RemoteAddr)
		writeErr(w, http.StatusUnauthorized, errors.New("管理者トークンが一致しません"))
		return
	}
	sid := auth.createSession()
	http.SetCookie(w, &http.Cookie{
		Name:     adminSessionCookieName,
		Value:    sid,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   r.TLS != nil,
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
		Secure:   r.TLS != nil,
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
