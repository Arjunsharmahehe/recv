package receive

import (
	"crypto/rand"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
)

// 32 symbols, omitting 0, 1, l and o. Only the URL uses this short code.
const codeAlphabet = "abcdefghijkmnpqrstuvwxyz23456789"

func sessionCode() string {
	var code [4]byte
	rand.Read(code[:])
	for i, b := range code {
		code[i] = codeAlphabet[int(b)%len(codeAlphabet)]
	}
	return string(code[:])
}

func (s *receiver) sessionHandler(network *net.IPNet, host, code string) http.Handler {
	var guesses attemptLimit
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ip := peer(r)
		if !network.Contains(net.ParseIP(ip)) || r.Host != host {
			http.NotFound(w, r)
			return
		}
		candidate, route, slash := strings.Cut(strings.TrimPrefix(r.URL.Path, "/"), "/")
		if len(candidate) != len(code) {
			http.NotFound(w, r)
			return
		}
		match := strings.EqualFold(candidate, code)
		// Check the budget even on a match so a blocked guess cannot reveal the code.
		if !guesses.allow(ip, time.Now(), !match) {
			http.Error(w, "Too many attempts. Wait a minute and retry.", http.StatusTooManyRequests)
			return
		}
		if !match {
			http.NotFound(w, r)
			return
		}
		if !slash {
			http.Redirect(w, r, "/"+code+"/", http.StatusTemporaryRedirect)
			return
		}
		r.URL.Path = route
		if r.Method == "GET" && route == "" {
			s.events.emit("connected", map[string]any{"ip": ip})
		}
		s.ServeHTTP(w, r)
	})
}

// Offers and incorrect session codes use separate per-IP rolling windows.
type attemptLimit struct {
	mu       sync.Mutex
	attempts map[string][]time.Time
}

func (s *attemptLimit) allow(ip string, now time.Time, count bool) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.attempts == nil {
		s.attempts = make(map[string][]time.Time)
	}

	for addr, times := range s.attempts {
		for len(times) > 0 && now.Sub(times[0]) >= time.Minute {
			times = times[1:]
		}
		if len(times) == 0 {
			delete(s.attempts, addr)
		} else {
			s.attempts[addr] = times
		}
	}
	if len(s.attempts[ip]) >= 12 {
		return false
	}
	if count {
		s.attempts[ip] = append(s.attempts[ip], now)
	}
	return true
}
