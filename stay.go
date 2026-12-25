package main

import (
	"net/http"
	"sync"
	"time"
)

// stay notices when every window is closed. Each page keeps one connection
// open, and the browser ends it when the window closes.
type stay struct {
	mu    sync.Mutex
	open  int
	after time.Duration
	timer *time.Timer // nil when the app should run until it is stopped
}

// StopWhenUnused calls stop when no window has opened after first, or when all
// windows have been closed for after, which leaves time to reload a page.
func (s *server) StopWhenUnused(first, after time.Duration, stop func()) {
	s.stay.after = after
	s.stay.timer = time.AfterFunc(first, stop)
}

func (s *stay) add(n int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.open += n
	if s.timer == nil {
		return
	}
	if s.open > 0 {
		s.timer.Stop()
	} else {
		s.timer.Reset(s.after)
	}
}

func (s *stay) serve(w http.ResponseWriter, r *http.Request) {
	s.add(1)
	defer s.add(-1)
	w.WriteHeader(200)
	w.(http.Flusher).Flush()
	<-r.Context().Done()
}
