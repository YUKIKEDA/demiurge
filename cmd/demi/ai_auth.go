package main

// @relation(SPEC-018, SPEC-023#AC-1, SPEC-023#AC-3)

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
	detectedPaths := ai.DetectLocalAICLIs()
	detectedCLIs := map[string]bool{
		"copilot":     detectedPaths["copilot"] != "",
		"claude":      detectedPaths["claude"] != "",
		"codex":       detectedPaths["codex"] != "",
		"antigravity": detectedPaths["antigravity"] != "",
		"gemini":      detectedPaths["gemini"] != "",
	}

	status := ai.SessionStatus{
		EffectiveScope:    "mock",
		EffectiveProvider: teamDesc.ActiveName,
		OAuthAvailable:    oauthCfg.Configured(),
		LocalCLIDetected:  cliDetected,
		LocalCLIPath:      cliPath,
		DetectedCLIs:      detectedCLIs,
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
				status.Provider = sess.Provider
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
		Provider string `json:"provider"` // optional; defaults to "copilot-sdk"
		Mode     string `json:"mode"`     // "pat" | "api-key" | "local-cli"
		Token    string `json:"token"`
		Model    string `json:"model"`
		Login    string `json:"login"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	rawProvider := strings.TrimSpace(req.Provider)
	provider := "copilot-sdk"
	if rawProvider != "" {
		provider = ai.NormalizeProvider(rawProvider)
	}
	mode := strings.TrimSpace(req.Mode)
	model := strings.TrimSpace(req.Model)
	token := strings.TrimSpace(req.Token)
	login := strings.TrimSpace(req.Login)

	var client ai.Client
	switch provider {
	case "copilot-sdk":
		switch mode {
		case "pat":
			if token == "" {
				writeErr(w, http.StatusBadRequest, errors.New("個人用 GitHub / Copilot トークン（Fine-grained PAT）を入力してください"))
				return
			}
			if login == "" {
				login = "personal-pat"
			}
			client = &ai.CopilotSDKClient{
				Model:            model,
				Token:            token,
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

	case "anthropic":
		if mode != "api-key" && mode != "pat" {
			writeErr(w, http.StatusBadRequest, fmt.Errorf("anthropic 個人接続は api-key モードのみ対応しています"))
			return
		}
		if token == "" {
			writeErr(w, http.StatusBadRequest, errors.New("個人用 Anthropic API キー（sk-ant-...）を入力してください"))
			return
		}
		if login == "" {
			login = "anthropic-api"
		}
		client = &ai.AnthropicClient{
			Token: token,
			Model: model,
		}

	case "openai":
		if mode != "api-key" && mode != "pat" {
			writeErr(w, http.StatusBadRequest, fmt.Errorf("openai 個人接続は api-key モードのみ対応しています"))
			return
		}
		if token == "" {
			writeErr(w, http.StatusBadRequest, errors.New("個人用 OpenAI API キー（sk-...）を入力してください"))
			return
		}
		if login == "" {
			login = "openai-api"
		}
		client = &ai.CopilotHTTPClient{
			ProviderID: "openai",
			Endpoint:   "https://api.openai.com/v1/chat/completions",
			Token:      token,
			Model:      model,
		}

	case "gemini":
		if mode != "api-key" && mode != "pat" {
			writeErr(w, http.StatusBadRequest, fmt.Errorf("gemini 個人接続は api-key モードのみ対応しています"))
			return
		}
		if token == "" {
			writeErr(w, http.StatusBadRequest, errors.New("個人用 Google Gemini API キーを入力してください"))
			return
		}
		if login == "" {
			login = "gemini-api"
		}
		client = &ai.GeminiClient{
			Token: token,
			Model: model,
		}

	case "antigravity-cli", "claude-cli", "codex-cli", "gemini-cli":
		if mode != "local-cli" {
			writeErr(w, http.StatusBadRequest, fmt.Errorf("%s 個人接続は local-cli モードのみ対応しています", provider))
			return
		}
		detected, cliPath := ai.DetectAICLI(provider)
		if !detected {
			writeErr(w, http.StatusBadRequest, fmt.Errorf("ローカルに %s の CLI が見つかりません（インストールしてログインしてください）", provider))
			return
		}
		if login == "" {
			login = "local-" + provider
		}
		base := &ai.AgentCLIClient{
			Kind:    provider,
			CLIPath: cliPath,
			Model:   model,
		}
		if provider == "antigravity-cli" {
			client = &ai.AntigravityCLIClient{AgentCLIClient: base}
		} else {
			client = base
		}

	default:
		writeErr(w, http.StatusBadRequest, fmt.Errorf("個人セッションでは未対応のプロバイダです: %s", provider))
		return
	}

	// Verify actual provider connectivity & authentication BEFORE persisting session or setting cookie.
	verifyCtx, cancel := context.WithTimeout(r.Context(), 25*time.Second)
	defer cancel()
	discoveredModels, vErr := s.verifyAIClient(verifyCtx, client)
	if vErr != nil {
		if closer, ok := client.(io.Closer); ok {
			_ = closer.Close()
		}
		logging.Audit(r.Context(), login, "ai.session.connect", provider+":"+mode, "failed",
			"remote_addr", r.RemoteAddr,
			"error", vErr.Error(),
		)
		writeErr(w, http.StatusBadGateway, fmt.Errorf("%s への接続検証に失敗しました（未接続のまま維持します）: %w", provider, vErr))
		return
	}

	if model == "" {
		descModel := strings.TrimSpace(ai.DescribeClient(client).Model)
		model = resolveInitialSessionModel(descModel, discoveredModels)
		if model != "" && model != descModel {
			if setter, ok := client.(ai.ModelSetter); ok {
				setter.SetModel(model)
			}
		}
	}

	// Replace any previous session cookie for this browser only after verification succeeds.
	if oldCk, ckErr := r.Cookie(aiSessionCookieName); ckErr == nil && oldCk.Value != "" {
		s.sessionStore().Delete(oldCk.Value)
	}

	sessID, err := s.sessionStore().Create(&ai.UserSession{
		Provider: provider,
		Mode:     mode,
		Login:    login,
		Model:    model,
		Token:    token,
		Client:   client,
	})
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	setSessionCookie(w, r, aiSessionCookieName, sessID, 12*60*60)
	logging.Audit(r.Context(), login, "ai.session.connect", provider+":"+mode, "success", "remote_addr", r.RemoteAddr)

	// Return status reflecting the newly created session.
	status := s.buildAISessionStatus(nil)
	status.Connected = true
	status.Provider = provider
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
		Provider: "copilot-sdk",
		Mode:     "oauth",
		Login:    login,
		Model:    "gpt-5",
		Token:    tokenRes.AccessToken,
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
		writeErr(w, http.StatusUnauthorized, errors.New("個人 AI セッションが接続されていません"))
		return
	}
	sess, ok := s.sessionStore().UpdateModel(ck.Value, model)
	if !ok || sess == nil {
		writeErr(w, http.StatusUnauthorized, errors.New("個人 AI セッションが見つかりません"))
		return
	}
	logging.Audit(r.Context(), sess.Login, "ai.session.model_change", model, "success", "remote_addr", r.RemoteAddr)
	writeJSON(w, http.StatusOK, s.buildAISessionStatus(r))
}

func resolveInitialSessionModel(descModel string, discovered []ai.AvailableModel) string {
	if len(discovered) == 0 {
		return descModel
	}
	if descModel != "" {
		for _, m := range discovered {
			if m.ID == descModel {
				return descModel
			}
		}
		for _, m := range discovered {
			if strings.HasPrefix(m.ID, descModel) {
				return m.ID
			}
		}
	}
	return strings.TrimSpace(discovered[0].ID)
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
	_, err := cl.Complete(ctx, "PHASE:CHAT\nReply with OK only.", "OK")
	return nil, err
}
