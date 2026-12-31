package channel

import "sync"

type waiter struct {
	woken chan struct{}
	ended chan struct{}
}

type hub struct {
	mu      sync.Mutex
	waiting map[string]*waiter
	closing chan struct{}
}

func newHub() *hub {
	return &hub{waiting: map[string]*waiter{}, closing: make(chan struct{})}
}

func (h *hub) join(agent string) *waiter {
	h.mu.Lock()
	defer h.mu.Unlock()
	if older := h.waiting[agent]; older != nil {
		close(older.ended)
	}
	joined := &waiter{woken: make(chan struct{}, 1), ended: make(chan struct{})}
	h.waiting[agent] = joined
	return joined
}

func (h *hub) leave(agent string, w *waiter) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.waiting[agent] == w {
		delete(h.waiting, agent)
	}
}

func (h *hub) wake(agents ...string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, agent := range agents {
		h.waiting[agent].ring()
	}
}

func (h *hub) wakeAll() {
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, w := range h.waiting {
		w.ring()
	}
}

func (w *waiter) ring() {
	if w == nil {
		return
	}
	select {
	case w.woken <- struct{}{}:
	default:
	}
}
