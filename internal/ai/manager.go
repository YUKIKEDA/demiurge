package ai

import (
	"io"
	"sync"
)

type clientSlot struct {
	client  Client
	mu      sync.Mutex
	refs    int
	retired bool
	closed  bool
}

func (s *clientSlot) tryClose() error {
	if s == nil {
		return nil
	}
	s.mu.Lock()
	if s.closed || !s.retired || s.refs > 0 {
		s.mu.Unlock()
		return nil
	}
	s.closed = true
	cl := s.client
	s.mu.Unlock()

	if closer, ok := cl.(io.Closer); ok && closer != nil {
		return closer.Close()
	}
	return nil
}

// @relation(SPEC-018)
// ClientManager manages dynamic swapping of the shared team AI Client with reference-counted leases.
// Active callers acquire a lease before invoking the client and release it when finished,
// ensuring zero data races and deferring Close() on retired clients until all in-flight calls complete.
type ClientManager struct {
	mu      sync.RWMutex
	current *clientSlot
}

// NewClientManager creates a ClientManager seeded with the initial AI Client.
func NewClientManager(initial Client) *ClientManager {
	return &ClientManager{
		current: &clientSlot{client: initial},
	}
}

// Acquire returns the current AI Client together with an idempotent release function.
// Callers must invoke release (typically via defer) once they are done using the returned client.
func (m *ClientManager) Acquire() (Client, func()) {
	if m == nil {
		return nil, func() {}
	}
	m.mu.RLock()
	slot := m.current
	if slot == nil || slot.client == nil {
		m.mu.RUnlock()
		return nil, func() {}
	}
	slot.mu.Lock()
	slot.refs++
	cl := slot.client
	slot.mu.Unlock()
	m.mu.RUnlock()

	var once sync.Once
	release := func() {
		once.Do(func() {
			slot.mu.Lock()
			slot.refs--
			shouldClose := slot.retired && slot.refs == 0 && !slot.closed
			if shouldClose {
				slot.closed = true
			}
			slot.mu.Unlock()
			if shouldClose {
				if closer, ok := cl.(io.Closer); ok && closer != nil {
					_ = closer.Close()
				}
			}
		})
	}
	return cl, release
}

// AcquireAgent acquires the current client if it implements AgentExecutor.
// If the active client does not implement AgentExecutor, the lease is immediately released and (nil, noop) is returned.
func (m *ClientManager) AcquireAgent() (AgentExecutor, func()) {
	cl, release := m.Acquire()
	if cl == nil {
		return nil, release
	}
	if exec, ok := cl.(AgentExecutor); ok {
		return exec, release
	}
	release()
	return nil, func() {}
}

// Current returns the currently active Client for metadata inspection without acquiring a lease.
func (m *ClientManager) Current() Client {
	if m == nil {
		return nil
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	if m.current == nil {
		return nil
	}
	return m.current.client
}

// Swap atomically replaces the active Client and retires the previous one.
// The previous client is closed immediately if no leases are held; otherwise it is closed when the last lease is released.
func (m *ClientManager) Swap(next Client) {
	if m == nil {
		return
	}
	m.mu.Lock()
	prev := m.current
	if prev != nil && prev.client == next {
		m.mu.Unlock()
		return
	}
	m.current = &clientSlot{client: next}
	if prev != nil {
		prev.mu.Lock()
		prev.retired = true
		prev.mu.Unlock()
	}
	m.mu.Unlock()

	if prev != nil {
		_ = prev.tryClose()
	}
}

// Close retires the current Client and closes it once all active leases are released.
func (m *ClientManager) Close() error {
	if m == nil {
		return nil
	}
	m.mu.Lock()
	prev := m.current
	m.current = nil
	if prev != nil {
		prev.mu.Lock()
		prev.retired = true
		prev.mu.Unlock()
	}
	m.mu.Unlock()
	return prev.tryClose()
}
