package logging

import (
	"context"
	"io"
	"log/slog"
	"os"
	"strings"
)

type ctxKey string

const requestIDKey ctxKey = "demi_request_id"

// WithRequestID はコンテキストに相関ID（X-Request-ID）を付与する。
func WithRequestID(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, requestIDKey, id)
}

// RequestID はコンテキストから相関IDを取得する。
func RequestID(ctx context.Context) string {
	if ctx == nil {
		return ""
	}
	if v, ok := ctx.Value(requestIDKey).(string); ok {
		return v
	}
	return ""
}

// RedactValue はシークレットと判定される文字列をマスクする。
func RedactValue(key, val string) string {
	lk := strings.ToLower(strings.TrimSpace(key))
	if isSensitiveKey(lk) {
		if strings.TrimSpace(val) == "" {
			return ""
		}
		return "[REDACTED]"
	}
	if looksLikeSecret(val) {
		return "[REDACTED]"
	}
	return val
}

func isSensitiveKey(lk string) bool {
	for _, needle := range []string{"token", "secret", "password", "passwd", "authorization", "api_key", "apikey", "cookie"} {
		if strings.Contains(lk, needle) {
			return true
		}
	}
	return false
}

func looksLikeSecret(val string) bool {
	v := strings.TrimSpace(val)
	if v == "" {
		return false
	}
	for _, prefix := range []string{"ghp_", "github_pat_", "gho_", "ghu_", "sk-", "Bearer "} {
		if strings.HasPrefix(v, prefix) {
			return true
		}
	}
	return false
}

// ParseLevel は文字列表記のログレベルを slog.Level へ変換する。
func ParseLevel(level string) slog.Level {
	switch strings.ToLower(strings.TrimSpace(level)) {
	case "debug":
		return slog.LevelDebug
	case "warn", "warning":
		return slog.LevelWarn
	case "error":
		return slog.LevelError
	default:
		return slog.LevelInfo
	}
}

// @relation(SPEC-019)
// New は指定されたレベル・形式（json / text）・出力先で機密マスク付きの構造化ロガーを生成する。
func New(w io.Writer, level, format string) *slog.Logger {
	if w == nil {
		w = os.Stderr
	}
	opts := &slog.HandlerOptions{
		Level: ParseLevel(level),
		ReplaceAttr: func(_ []string, a slog.Attr) slog.Attr {
			if a.Value.Kind() == slog.KindString {
				redacted := RedactValue(a.Key, a.Value.String())
				if redacted != a.Value.String() {
					return slog.String(a.Key, redacted)
				}
			} else if isSensitiveKey(strings.ToLower(a.Key)) {
				return slog.String(a.Key, "[REDACTED]")
			}
			return a
		},
	}
	var h slog.Handler
	if strings.EqualFold(strings.TrimSpace(format), "json") {
		h = slog.NewJSONHandler(w, opts)
	} else {
		h = slog.NewTextHandler(w, opts)
	}
	return slog.New(h)
}

// @relation(SPEC-019)
// Init はデフォルトロガーを初期化して設定する。
func Init(level, format string) *slog.Logger {
	l := New(os.Stderr, level, format)
	slog.SetDefault(l)
	return l
}

// @relation(SPEC-019)
// Audit は状態変更・認可判定などの監査イベントを構造化ログへ記録する。
func Audit(ctx context.Context, actor, action, target, result string, extra ...any) {
	args := make([]any, 0, 12+len(extra))
	args = append(args,
		"event_type", "audit",
		"actor", actor,
		"action", action,
		"target", target,
		"result", result,
	)
	if reqID := RequestID(ctx); reqID != "" {
		args = append(args, "request_id", reqID)
	}
	args = append(args, extra...)
	slog.InfoContext(ctx, "audit", args...)
}
