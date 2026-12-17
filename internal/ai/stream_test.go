package ai

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// @relation(SPEC-018)
func TestCompleteWithStream_FallbackChunking(t *testing.T) {
	mock := &MockClient{}
	var chunks []string
	full, err := CompleteWithStream(context.Background(), mock, "PHASE:CHAT", "SPEC-018 の確認", func(delta string) error {
		chunks = append(chunks, delta)
		return nil
	})
	if err != nil {
		t.Fatalf("CompleteWithStream failed: %v", err)
	}
	if len(chunks) < 2 {
		t.Fatalf("expected multiple streamed chunks, got %d", len(chunks))
	}
	if strings.Join(chunks, "") != full {
		t.Fatalf("joined chunks mismatch:\ngot:  %q\nwant: %q", strings.Join(chunks, ""), full)
	}
}

// @relation(SPEC-018)
func TestCompleteWithStream_Cancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	mock := &MockClient{}
	count := 0
	_, err := CompleteWithStream(ctx, mock, "PHASE:CHAT", "cancel test", func(_ string) error {
		count++
		if count == 1 {
			cancel()
		}
		return nil
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled, got %v", err)
	}
	if count != 1 {
		t.Fatalf("expected stream to stop after 1 chunk on cancel, got %d", count)
	}
}

// @relation(SPEC-018)
func TestCopilotHTTPClient_CompleteStream_SSE(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		flusher, _ := w.(http.Flusher)
		tokens := []string{"こんにちは", "、Demiurge", "です。"}
		for _, tok := range tokens {
			_, _ = fmt.Fprintf(w, "data: {\"choices\":[{\"delta\":{\"content\":%q}}]}\n\n", tok)
			if flusher != nil {
				flusher.Flush()
			}
		}
		_, _ = fmt.Fprint(w, "data: [DONE]\n\n")
		if flusher != nil {
			flusher.Flush()
		}
	}))
	defer srv.Close()

	cl := &CopilotHTTPClient{
		Endpoint: srv.URL,
		Model:    "gpt-test",
		HTTP:     srv.Client(),
	}
	var got []string
	full, err := CompleteWithStream(context.Background(), cl, "PHASE:CHAT", "hello", func(delta string) error {
		got = append(got, delta)
		return nil
	})
	if err != nil {
		t.Fatalf("CompleteStream failed: %v", err)
	}
	if full != "こんにちは、Demiurgeです。" {
		t.Fatalf("unexpected full text: %q", full)
	}
	if len(got) != 3 {
		t.Fatalf("expected 3 SSE deltas, got %d (%v)", len(got), got)
	}
}
