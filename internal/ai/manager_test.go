package ai

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
)

type fakeClosableClient struct {
	name       string
	closed     atomic.Int32
	inFlight   atomic.Int32
	closedBusy atomic.Bool
}

func (f *fakeClosableClient) Name() string { return f.name }

func (f *fakeClosableClient) Complete(_ context.Context, _, _ string) (string, error) {
	f.inFlight.Add(1)
	defer f.inFlight.Add(-1)
	if f.closed.Load() > 0 {
		f.closedBusy.Store(true)
	}
	return "ok:" + f.name, nil
}

func (f *fakeClosableClient) Close() error {
	if f.inFlight.Load() > 0 {
		f.closedBusy.Store(true)
	}
	f.closed.Add(1)
	return nil
}

type fakeAgentClient struct {
	fakeClosableClient
}

func (f *fakeAgentClient) RunAgentInWorkdir(_ context.Context, _, _ string) (string, error) {
	return "agent:" + f.name, nil
}

// @relation(SPEC-018)
func TestClientManager_DeferredCloseUntilInFlightReleases(t *testing.T) {
	c1 := &fakeClosableClient{name: "c1"}
	c2 := &fakeClosableClient{name: "c2"}
	mgr := NewClientManager(c1)

	got, release := mgr.Acquire()
	if got != c1 {
		t.Fatalf("expected c1, got %v", got)
	}

	// Swap while c1 is still leased; c1 must NOT be closed yet.
	mgr.Swap(c2)
	if c1.closed.Load() != 0 {
		t.Fatalf("c1 closed prematurely while lease was still active")
	}

	// New callers immediately receive c2.
	got2, release2 := mgr.Acquire()
	if got2 != c2 {
		t.Fatalf("expected c2 after swap, got %v", got2)
	}
	release2()

	// Releasing the original lease closes c1 exactly once (even if release is called twice).
	release()
	release()
	if c1.closed.Load() != 1 {
		t.Fatalf("expected c1 Close() count=1, got %d", c1.closed.Load())
	}

	// Closing idle manager closes c2 immediately.
	if err := mgr.Close(); err != nil {
		t.Fatalf("Close failed: %v", err)
	}
	if c2.closed.Load() != 1 {
		t.Fatalf("expected c2 Close() count=1, got %d", c2.closed.Load())
	}
}

// @relation(SPEC-018)
func TestClientManager_AcquireAgentTracksSwaps(t *testing.T) {
	cMock := &fakeClosableClient{name: "mock"}
	cAgent := &fakeAgentClient{fakeClosableClient: fakeClosableClient{name: "agent-1"}}
	mgr := NewClientManager(cMock)

	if ag, rel := mgr.AcquireAgent(); ag != nil {
		rel()
		t.Fatalf("expected nil AgentExecutor for non-agent client, got %v", ag)
	}

	mgr.Swap(cAgent)
	if cMock.closed.Load() != 1 {
		t.Fatalf("expected idle mock client to close on swap, got %d", cMock.closed.Load())
	}

	ag, rel := mgr.AcquireAgent()
	if ag == nil {
		t.Fatalf("expected AgentExecutor after swapping to agent client")
	}
	// Swap back to non-agent while agent lease is held.
	cMock2 := &fakeClosableClient{name: "mock-2"}
	mgr.Swap(cMock2)
	if cAgent.closed.Load() != 0 {
		t.Fatalf("agent client closed prematurely while leased")
	}

	// New AcquireAgent immediately sees nil.
	if ag2, rel2 := mgr.AcquireAgent(); ag2 != nil {
		rel2()
		t.Fatalf("expected nil AgentExecutor after switching back to non-agent")
	}

	rel()
	if cAgent.closed.Load() != 1 {
		t.Fatalf("expected agent client to close after lease release, got %d", cAgent.closed.Load())
	}
}

// @relation(SPEC-018)
func TestClientManager_ConcurrentAcquireAndSwapRaceFree(t *testing.T) {
	initial := &fakeAgentClient{fakeClosableClient: fakeClosableClient{name: "init"}}
	mgr := NewClientManager(initial)

	var clients []*fakeAgentClient
	var clientsMu sync.Mutex
	clients = append(clients, initial)

	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 100; j++ {
				cl, rel := mgr.Acquire()
				if cl != nil {
					_, _ = cl.Complete(context.Background(), "sys", "usr")
				}
				rel()

				ag, relAg := mgr.AcquireAgent()
				if ag != nil {
					_, _ = ag.RunAgentInWorkdir(context.Background(), ".", "prompt")
				}
				relAg()

				_ = mgr.Current()
			}
		}()
	}

	wg.Add(1)
	go func() {
		defer wg.Done()
		for j := 0; j < 50; j++ {
			next := &fakeAgentClient{fakeClosableClient: fakeClosableClient{name: "swapped"}}
			clientsMu.Lock()
			clients = append(clients, next)
			clientsMu.Unlock()
			mgr.Swap(next)
		}
	}()

	wg.Wait()
	_ = mgr.Close()

	for idx, c := range clients {
		if c.closedBusy.Load() {
			t.Fatalf("client %d was closed while an in-flight call was active", idx)
		}
		if c.closed.Load() != 1 {
			t.Fatalf("client %d expected Close() count=1, got %d", idx, c.closed.Load())
		}
	}
}

// @relation(SPEC-018)
func TestSanitizeForPersistence_StripsSecrets(t *testing.T) {
	in := ProviderConfig{
		Provider:   "copilot_sdk",
		Model:      "gpt-5",
		CLIPath:    "/usr/local/bin/copilot",
		CLIUrl:     "http://127.0.0.1:4321",
		APIUrl:     "https://api.example.com/v1/chat/completions",
		Token:      "ghp_super_secret_token",
		TokenSet:   true,
		ActiveName: "copilot-sdk(gpt-5)",
		Configured: true,
		Reason:     "active",
	}
	got := SanitizeForPersistence(in)
	if got.Provider != "copilot-sdk" {
		t.Fatalf("expected normalized provider copilot-sdk, got %q", got.Provider)
	}
	if got.Token != "" || got.TokenSet || got.Configured || got.ActiveName != "" || got.Reason != "" {
		t.Fatalf("expected secret and transient fields stripped, got %+v", got)
	}
	if got.Model != "gpt-5" || got.CLIPath != "/usr/local/bin/copilot" || got.CLIUrl != "http://127.0.0.1:4321" {
		t.Fatalf("expected non-secret fields preserved, got %+v", got)
	}
}
