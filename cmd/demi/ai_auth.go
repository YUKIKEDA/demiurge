package main

// @relation(SPEC-018)

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"demiurge/internal/ai"
	"demiurge/internal/logging"
)

const (
	aiSessionCookieName = "demi_ai_session"
	oauthStateCookie    = "demi_oauth_state"
)

func (s *Server) sessionStore() *ai.SessionStore {
	s.aiMu.Lock()
	defer s.aiMu.Unlock()
	if s.aiSessions == nil {
		s.aiSessions = ai.NewSessionStore()
	}
	return s.aiSessions
}

// resolveAIForRequest implements the 2-tier AI fallback chain:
//  1. Caller's isolated HttpOnly session (personal GitHub Copilot OAuth / PAT / local CLI)
//  2. Server-level team shared default provider (BYOK / team Copilot / mock)
func (s *Server) resolveAIForRequest(r *http.Request) (cl ai.Client, release func(), scope string, login string, mode string) {
	if r != nil {
		if ck, err := r.Cookie(aiSessionCookieName); err == nil && ck.Value != "" {
			if sess := s.sessionStore().Get(ck.Value); sess != nil && sess.Client != nil {
				return sess.Client, func() {}, "personal", sess.Login, sess.Mode
			}
		}
	}
	teamClient, rel := s.ensureAIManager().Acquire()
	desc := ai.DescribeClient(teamClient)
	if desc.Configured {
		return teamClient, rel, "team", "", desc.Provider
	}
	return teamClient, rel, "mock", "", "mock"
}

func (s *Server) buildAISessionStatus(r *http.Request) ai.SessionStatus {
	teamDesc := ai.DescribeClient(s.ensureAIManager().Current())

	oauthCfg := ai.LoadOAuthConfigFromEnv()
	cliDetected, cliPath := ai.DetectLocalCopilotCLI()

	status := ai.SessionStatus{
		EffectiveScope:    "mock",
		EffectiveProvider: teamDesc.ActiveName,
		OAuthAvailable:    oauthCfg.Configured(),
		LocalCLIDetected:  cliDetected,
		LocalCLIPath:      cliPath,
		TeamConfigured:    teamDesc.Configured,
		TeamProvider:      teamDesc.ActiveName,
		TeamReason:        teamDesc.Reason,
	}
	if teamDesc.Configured {
		status.EffectiveScope = "team"
	}

	if r != nil {
		if ck, err := r.Cookie(aiSessionCookieName); err == nil && ck.Value != "" {
			if sess := s.sessionStore().Get(ck.Value); sess != nil && sess.Client != nil {
				status.Connected = true
				status.Mode = sess.Mode
				status.Login = sess.Login
				status.Model = sess.Model
				status.EffectiveScope = "personal"
				status.EffectiveProvider = sess.Client.Name()
			}
		}
	}
	return status
}

func setSessionCookie(w http.ResponseWriter, r *http.Request, name, value string, maxAge int) {
	http.SetCookie(w, &http.Cookie{
		Name:     name,
		Value:    value,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   r != nil && r.TLS != nil,
		MaxAge:   maxAge,
	})
}

func (s *Server) handleGetAISession(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.buildAISessionStatus(r))
}

func (s *Server) handleConnectAISession(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Mode  string `json:"mode"` // "pat" | "local-cli"
		Token string `json:"token"`
		Model string `json:"model"`
		Login string `json:"login"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	mode := strings.TrimSpace(req.Mode)
	model := strings.TrimSpace(req.Model)

	var client ai.Client
	login := strings.TrimSpace(req.Login)

	switch mode {
	case "pat":
		tok := strings.TrimSpace(req.Token)
		if tok == "" {
			writeErr(w, http.StatusBadRequest, errors.New("個人用 GitHub / Copilot トークン（Fine-grained PAT）を入力してください"))
			return
		}
		if login == "" {
			login = "personal-pat"
		}
		client = &ai.CopilotSDKClient{
			Model:            model,
			Token:            tok,
			DisableAutoLogin: true, // Never fall back to server local credentials
		}
	case "local-cli":
		detected, cliPath := ai.DetectLocalCopilotCLI()
		if !detected {
			writeErr(w, http.StatusBadRequest, errors.New("ローカルに copilot CLI が見つかりません（npm i -g @github/copilot 等でインストール後、copilot でログインしてください）"))
			return
		}
		if login == "" {
			login = "local-copilot-cli"
		}
		client = &ai.CopilotSDKClient{
			Model:            model,
			CLIPath:          cliPath,
			DisableAutoLogin: false,
		}
	default:
		writeErr(w, http.StatusBadRequest, fmt.Errorf("unsupported personal session mode: %q", mode))
		return
	}

	// Verify actual provider connectivity & authentication BEFORE persisting session or setting cookie.
	verifyCtx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	if _, vErr := s.verifyAIClient(verifyCtx, client); vErr != nil {
		if closer, ok := client.(io.Closer); ok {
			_ = closer.Close()
		}
		logging.Audit(r.Context(), login, "ai.session.connect", mode, "failed",
			"remote_addr", r.RemoteAddr,
			"error", vErr.Error(),
		)
		writeErr(w, http.StatusBadGateway, fmt.Errorf("GitHub Copilot への接続検証に失敗しました（未接続のまま維持します）: %w", vErr))
		return
	}

	// Replace any previous session cookie for this browser only after verification succeeds.
	if oldCk, ckErr := r.Cookie(aiSessionCookieName); ckErr == nil && oldCk.Value != "" {
		s.sessionStore().Delete(oldCk.Value)
	}

	sessID, err := s.sessionStore().Create(&ai.UserSession{
		Mode:   mode,
		Login:  login,
		Model:  model,
		Token:  strings.TrimSpace(req.Token),
		Client: client,
	})
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	setSessionCookie(w, r, aiSessionCookieName, sessID, 12*60*60)
	logging.Audit(r.Context(), login, "ai.session.connect", mode, "success", "remote_addr", r.RemoteAddr)

	// Return status reflecting the newly created session.
	status := s.buildAISessionStatus(nil)
	status.Connected = true
	status.Mode = mode
	status.Login = login
	status.Model = model
	status.EffectiveScope = "personal"
	status.EffectiveProvider = client.Name()
	writeJSON(w, http.StatusOK, status)
}

func (s *Server) handleDisconnectAISession(w http.ResponseWriter, r *http.Request) {
	if ck, err := r.Cookie(aiSessionCookieName); err == nil && ck.Value != "" {
		s.sessionStore().Delete(ck.Value)
	}
	setSessionCookie(w, r, aiSessionCookieName, "", -1)
	logging.Audit(r.Context(), "personal", "ai.session.disconnect", "personal_session", "success", "remote_addr", r.RemoteAddr)
	writeJSON(w, http.StatusOK, s.buildAISessionStatus(nil))
}

func (s *Server) handleGitHubOAuthLogin(w http.ResponseWriter, r *http.Request) {
	cfg := ai.LoadOAuthConfigFromEnv()
	if !cfg.Configured() {
		writeErr(w, http.StatusServiceUnavailable, errors.New("GitHub OAuth App がサーバーに設定されていません（GITHUB_OAUTH_CLIENT_ID / GITHUB_OAUTH_CLIENT_SECRET）"))
		return
	}
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	state := hex.EncodeToString(buf)
	setSessionCookie(w, r, oauthStateCookie, state, 600)

	redirectURI := cfg.RedirectURI
	if redirectURI == "" {
		scheme := "http"
		if r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https") {
			scheme = "https"
		}
		redirectURI = fmt.Sprintf("%s://%s/api/auth/github/callback", scheme, r.Host)
	}

	q := url.Values{}
	q.Set("client_id", cfg.ClientID)
	q.Set("redirect_uri", redirectURI)
	q.Set("scope", "read:user")
	q.Set("state", state)
	http.Redirect(w, r, "https://github.com/login/oauth/authorize?"+q.Encode(), http.StatusFound)
}

func (s *Server) handleGitHubOAuthCallback(w http.ResponseWriter, r *http.Request) {
	cfg := ai.LoadOAuthConfigFromEnv()
	if !cfg.Configured() {
		writeErr(w, http.StatusServiceUnavailable, errors.New("GitHub OAuth App が未設定です"))
		return
	}
	code := strings.TrimSpace(r.URL.Query().Get("code"))
	state := strings.TrimSpace(r.URL.Query().Get("state"))
	stateCk, err := r.Cookie(oauthStateCookie)
	if err != nil || state == "" || stateCk.Value != state || code == "" {
		writeErr(w, http.StatusBadRequest, errors.New("invalid OAuth state or code"))
		return
	}
	setSessionCookie(w, r, oauthStateCookie, "", -1)

	form := url.Values{}
	form.Set("client_id", cfg.ClientID)
	form.Set("client_secret", cfg.ClientSecret)
	form.Set("code", code)

	httpClient := &http.Client{Timeout: 15 * time.Second}
	tokenReq, err := http.NewRequestWithContext(r.Context(), http.MethodPost, "https://github.com/login/oauth/access_token", strings.NewReader(form.Encode()))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	tokenReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	tokenReq.Header.Set("Accept", "application/json")

	resp, err := httpClient.Do(tokenReq)
	if err != nil {
		writeErr(w, http.StatusBadGateway, fmt.Errorf("oauth token exchange failed: %w", err))
		return
	}
	defer func() { _ = resp.Body.Close() }()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	var tokenRes struct {
		AccessToken string `json:"access_token"`
		Error       string `json:"error"`
		ErrorDesc   string `json:"error_description"`
	}
	if uErr := json.Unmarshal(raw, &tokenRes); uErr != nil || tokenRes.AccessToken == "" {
		writeErr(w, http.StatusBadGateway, fmt.Errorf("oauth token error: %s %s", tokenRes.Error, tokenRes.ErrorDesc))
		return
	}

	login := "github-user"
	userReq, err := http.NewRequestWithContext(r.Context(), http.MethodGet, "https://api.github.com/user", nil)
	if err == nil {
		userReq.Header.Set("Authorization", "Bearer "+tokenRes.AccessToken)
		userReq.Header.Set("Accept", "application/vnd.github+json")
		if uResp, uDoErr := httpClient.Do(userReq); uDoErr == nil {
			defer func() { _ = uResp.Body.Close() }()
			var u struct {
				Login string `json:"login"`
			}
			if json.NewDecoder(io.LimitReader(uResp.Body, 1<<20)).Decode(&u) == nil && u.Login != "" {
				login = "@" + u.Login
			}
		}
	}

	if oldCk, ckErr := r.Cookie(aiSessionCookieName); ckErr == nil && oldCk.Value != "" {
		s.sessionStore().Delete(oldCk.Value)
	}
	sessID, err := s.sessionStore().Create(&ai.UserSession{
		Mode:  "oauth",
		Login: login,
		Model: "gpt-5",
		Token: tokenRes.AccessToken,
		Client: &ai.CopilotSDKClient{
			Model:            "gpt-5",
			Token:            tokenRes.AccessToken,
			DisableAutoLogin: true,
		},
	})
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	setSessionCookie(w, r, aiSessionCookieName, sessID, 12*60*60)
	http.Redirect(w, r, "/?ai_auth=connected", http.StatusFound)
}

// @relation(SPEC-019)
// handleListAIModels dynamically queries available models from the active connected provider.
func (s *Server) handleListAIModels(w http.ResponseWriter, r *http.Request) {
	cl, release, scope, _, _ := s.resolveAIForRequest(r)
	defer release()
	if scope == "mock" || cl == nil {
		writeJSON(w, http.StatusOK, map[string]any{
			"connected": false,
			"scope":     "mock",
			"provider":  "mock-copilot-sdk",
			"models":    []ai.AvailableModel{},
		})
		return
	}
	lister, ok := cl.(ai.ModelLister)
	if !ok {
		writeJSON(w, http.StatusOK, map[string]any{
			"connected": true,
			"scope":     scope,
			"provider":  cl.Name(),
			"models":    []ai.AvailableModel{},
			"note":      "このプロバイダはモデル一覧の動的取得に対応していません",
		})
		return
	}
	models, err := lister.ListModels(r.Context())
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{
			"connected": true,
			"scope":     scope,
			"provider":  cl.Name(),
			"models":    []ai.AvailableModel{},
			"error":     err.Error(),
		})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"connected": true,
		"scope":     scope,
		"provider":  cl.Name(),
		"models":    models,
	})
}

// @relation(SPEC-019)
// handleUpdateAISessionModel updates the active model on an already-connected personal session.
func (s *Server) handleUpdateAISessionModel(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Model string `json:"model"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	model := strings.TrimSpace(req.Model)
	if model == "" {
		writeErr(w, http.StatusBadRequest, errors.New("モデルIDを指定してください"))
		return
	}
	ck, err := r.Cookie(aiSessionCookieName)
	if err != nil || strings.TrimSpace(ck.Value) == "" {
		writeErr(w, http.StatusUnauthorized, errors.New("個人 Copilot セッションが接続されていません"))
		return
	}
	sess := s.sessionStore().Get(ck.Value)
	if sess == nil || sess.Client == nil {
		writeErr(w, http.StatusUnauthorized, errors.New("個人 Copilot セッションが見つかりません"))
		return
	}
	sess.Model = model
	if sdk, ok := sess.Client.(*ai.CopilotSDKClient); ok {
		sdk.Model = model
	}
	logging.Audit(r.Context(), sess.Login, "ai.session.model_change", model, "success", "remote_addr", r.RemoteAddr)
	writeJSON(w, http.StatusOK, s.buildAISessionStatus(r))
}

// verifyAIClient runs a live connectivity & auth check (model listing or chat ping) before accepting a personal session.
func (s *Server) verifyAIClient(ctx context.Context, cl ai.Client) ([]ai.AvailableModel, error) {
	if s.VerifyAI != nil {
		return s.VerifyAI(ctx, cl)
	}
	if cl == nil {
		return nil, errors.New("ai client is nil")
	}
	if lister, ok := cl.(ai.ModelLister); ok {
		return lister.ListModels(ctx)
	}
	_, err := cl.Complete(ctx, "ping", "reply ok")
	return nil, err
}
