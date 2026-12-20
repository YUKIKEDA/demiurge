package ai

// @relation(SPEC-018, SPEC-023#AC-1, SPEC-023#AC-3)

import (
	"crypto/rand"
	"encoding/hex"
	"io"
	"os"
	"strings"
	"sync"
	"time"
)

// UserSession holds an authenticated caller's isolated personal AI client.
type UserSession struct {
	ID        string
	Provider  string // canonical provider ID ("copilot-sdk", "anthropic", "claude-cli", "openai", "codex-cli", "gemini", "antigravity-cli", "gemini-cli")
	Mode      string // "oauth" | "pat" | "api-key" | "local-cli"
	Login     string
	Model     string
	Token     string
	Client    Client
	CreatedAt time.Time
}

// SessionStatus is the safe public snapshot returned by GET /api/ai/session.
type SessionStatus struct {
	Connected         bool            `json:"connected"`
	Provider          string          `json:"provider,omitempty"`
	Mode              string          `json:"mode,omitempty"`
	Login             string          `json:"login,omitempty"`
	Model             string          `json:"model,omitempty"`
	EffectiveScope    string          `json:"effective_scope"` // "personal" | "team" | "mock"
	EffectiveProvider string          `json:"effective_provider"`
	OAuthAvailable    bool            `json:"oauth_available"`
	LocalCLIDetected  bool            `json:"local_cli_detected"`
	LocalCLIPath      string          `json:"local_cli_path,omitempty"`
	DetectedCLIs      map[string]bool `json:"detected_clis,omitempty"`
	TeamConfigured    bool            `json:"team_configured"`
	TeamProvider      string          `json:"team_provider"`
	TeamReason        string          `json:"team_reason,omitempty"`
}

// OAuthConfig holds optional server-level GitHub OAuth App credentials.
type OAuthConfig struct {
	ClientID     string
	ClientSecret string
	RedirectURI  string
}

// LoadOAuthConfigFromEnv reads GitHub OAuth App settings if configured by an admin.
func LoadOAuthConfigFromEnv() OAuthConfig {
	return OAuthConfig{
		ClientID:     strings.TrimSpace(os.Getenv("GITHUB_OAUTH_CLIENT_ID")),
		ClientSecret: strings.TrimSpace(os.Getenv("GITHUB_OAUTH_CLIENT_SECRET")),
		RedirectURI:  strings.TrimSpace(os.Getenv("GITHUB_OAUTH_REDIRECT_URI")),
	}
}

// Configured reports whether server-side GitHub OAuth App login is enabled.
func (o OAuthConfig) Configured() bool {
	return o.ClientID != "" && o.ClientSecret != ""
}

// DetectLocalCopilotCLI checks if the `copilot` binary is available on PATH, caching PATH scans briefly.
func DetectLocalCopilotCLI() (bool, string) {
	return DetectAICLI("copilot-sdk")
}

// SessionStore manages isolated per-user AI sessions keyed by HttpOnly cookie ID.
type SessionStore struct {
	mu       sync.RWMutex
	sessions map[string]*UserSession
}

func NewSessionStore() *SessionStore {
	return &SessionStore{
		sessions: make(map[string]*UserSession),
	}
}

func generateSessionID() (string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}

// Create stores a new isolated user session and returns its opaque session ID.
func (s *SessionStore) Create(sess *UserSession) (string, error) {
	id, err := generateSessionID()
	if err != nil {
		return "", err
	}
	sess.ID = id
	sess.CreatedAt = time.Now().UTC()
	s.mu.Lock()
	s.sessions[id] = sess
	s.mu.Unlock()
	return id, nil
}

// Get returns the session for id if it exists.
func (s *SessionStore) Get(id string) *UserSession {
	if id == "" {
		return nil
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.sessions[id]
}

// UpdateModel thread-safely updates the active model on the session and its underlying client.
func (s *SessionStore) UpdateModel(id, model string) (*UserSession, bool) {
	if id == "" {
		return nil, false
	}
	m := strings.TrimSpace(model)
	s.mu.Lock()
	sess, ok := s.sessions[id]
	if !ok || sess == nil || sess.Client == nil {
		s.mu.Unlock()
		return nil, false
	}
	sess.Model = m
	cl := sess.Client
	s.mu.Unlock()

	if setter, ok := cl.(ModelSetter); ok {
		setter.SetModel(m)
	}
	return sess, true
}

// Delete removes and cleanly closes any closable client bound to id.
func (s *SessionStore) Delete(id string) {
	if id == "" {
		return
	}
	s.mu.Lock()
	sess, ok := s.sessions[id]
	delete(s.sessions, id)
	s.mu.Unlock()
	if ok && sess != nil {
		if closer, ok := sess.Client.(io.Closer); ok && closer != nil {
			_ = closer.Close()
		}
	}
}
