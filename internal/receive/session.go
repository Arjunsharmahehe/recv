package receive

import (
	"context"
	"fmt"
	"sync"
	"time"
)

// A session holds at most one transfer. While active, input means pending,
// a ticket means approved, and consuming the ticket marks the upload busy.
type session struct {
	mu            sync.Mutex
	active        *batch
	input         chan string
	ticket        string
	expires, last time.Time
	closed        bool
}

func (s *session) expire(now time.Time) {
	if s.ticket != "" && !now.Before(s.expires) {
		s.active, s.ticket = nil, ""
	}
}

func (s *session) offer(b *batch, prompt func()) (<-chan string, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	s.expire(now)
	if s.closed || s.active != nil {
		return nil, s.closed
	}
	s.active, s.last = b, now
	s.input = make(chan string, 1)
	prompt()
	return s.input, false
}

func (s *session) decide(answer string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	select {
	case s.input <- answer:
	default:
	}
}

func (s *session) approve(now time.Time) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.input = nil
	s.ticket = token()
	s.expires = now.Add(time.Minute)
	return s.ticket
}

func (s *session) claim(ip, key string) *batch {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.expire(time.Now())
	if s.ticket == "" || key != s.ticket || ip != s.active.ip {
		return nil
	}
	s.ticket = ""
	return s.active
}

func (s *session) finish(closeSession bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.active, s.input = nil, nil
	s.last = time.Now()
	s.closed = closeSession
}

func (s *session) idleRemaining(timeout time.Duration) time.Duration {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	s.expire(now)
	if s.active != nil || s.closed {
		return timeout
	}
	remaining := timeout - now.Sub(s.last)
	if remaining <= 0 {
		s.closed = true
	}
	return remaining
}

func (s *receiver) watchIdle(ctx context.Context, timeout time.Duration, stop func()) {
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
			remaining := s.session.idleRemaining(timeout)
			if remaining <= 0 {
				s.events.emit("idle_timeout", nil)
				fmt.Fprintln(s.out, "Idle timeout reached.")
				stop()
				return
			}
			timer.Reset(remaining)
		}
	}
}
