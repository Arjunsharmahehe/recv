package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unicode"
)

type file struct {
	Name string `json:"name"`
	Size int64  `json:"size"`
}
type batch struct {
	id      string
	files   []file
	total   int64
	ip, key string
	expires time.Time
}
type receiver struct {
	events                              *events
	interactive                         bool
	dir                                 string
	input                               chan string
	limit                               int64
	simple, notifications, once, closed bool
	stop                                func()
	last                                time.Time
	attempts                            map[string][]time.Time
	out                                 io.Writer
	timeout                             time.Duration
	mu                                  sync.Mutex
	active                              *batch
}

func peer(r *http.Request) string {
	host, _, _ := net.SplitHostPort(r.RemoteAddr)
	return host
}

func (s *receiver) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; font-src 'self'; img-src blob:; style-src 'unsafe-inline'; script-src 'unsafe-inline'; connect-src 'self'; frame-ancestors 'none'; base-uri 'none'")
	if r.Method == "GET" && r.URL.Path == "commit-mono.woff2" {
		w.Header().Set("Content-Type", "font/woff2")
		w.Write(monoFont)
		return
	}
	if r.Method == "GET" && r.URL.Path == "" {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write(page)
		return
	}
	if r.Method != "POST" || r.Header.Get("Origin") != "https://"+r.Host {
		http.Error(w, "Invalid request", 403)
		return
	}
	switch r.URL.Path {
	case "offer":
		s.offer(w, r)
	case "upload":
		s.upload(w, r)
	default:
		http.NotFound(w, r)
	}
}

func validName(name string) bool {
	return platformNameOK(name) && name != "" && name != "." && name != ".." && len(name) <= 220 && !strings.ContainsAny(name, "/\\:") &&
		strings.IndexFunc(name, func(c rune) bool { return !unicode.IsPrint(c) }) < 0
}

func (s *receiver) offer(w http.ResponseWriter, r *http.Request) {
	if !s.allow(peer(r)) {
		http.Error(w, "Too many requests. Wait a minute and retry.", 429)
		return
	}
	control := http.NewResponseController(w)
	control.SetReadDeadline(time.Now().Add(10 * time.Second))
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 65536))
	control.SetReadDeadline(time.Time{})
	b := &batch{ip: peer(r)}
	if err != nil || json.Unmarshal(body, &b.files) != nil || len(b.files) == 0 || len(b.files) > 100 {
		http.Error(w, "Select between 1 and 100 files.", 400)
		return
	}
	for _, f := range b.files {
		if !validName(f.Name) || f.Size < 0 || f.Size > (1<<40)-b.total {
			http.Error(w, "Invalid filename or batch larger than 1 TiB.", 400)
			return
		}
		b.total += f.Size
	}
	if s.limit > 0 && b.total > s.limit {
		s.events.emit("failed", map[string]any{"reason": "batch exceeds limit"})
		http.Error(w, "Batch exceeds "+human(s.limit)+" limit.", 413)
		return
	}
	free, err := available(s.dir)
	if err != nil || free < b.total {
		s.events.emit("failed", map[string]any{"reason": "insufficient storage"})
		http.Error(w, "Insufficient storage on receiver.", 507)
		return
	}
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		http.Error(w, "Session ended.", 410)
		return
	}
	if a := s.active; a != nil && (a.expires.IsZero() || time.Now().Before(a.expires)) {
		s.mu.Unlock()
		http.Error(w, "Receiver busy. Try again shortly.", 409)
		return
	}
	s.active = b
	s.last = time.Now()
	input := make(chan string, 1)
	code := token()[:4]
	fmt.Fprintf(s.out, "\nIncoming transfer from %s\n", b.ip)
	for i, f := range b.files {
		fmt.Fprintf(s.out, "  %d  %q  %s%s\n", i+1, f.Name, human(f.Size), warning(f.Name))
	}
	fmt.Fprintf(s.out, "Total %s · Available %s\n", human(b.total), human(free))
	if s.simple {
		code = "y"
		fmt.Fprint(s.out, "Accept transfer? [y/N] ")
	} else {
		fmt.Fprintf(s.out, "Type %s to accept, anything else to decline > ", code)
	}
	if s.events != nil {
		b.id = token()
		code = "approve " + b.id
		s.events.emit("offer", map[string]any{"id": b.id, "ip": b.ip, "files": b.files, "bytes": b.total})
	}
	s.input = input
	s.mu.Unlock()
	if s.notifications {
		go notify(b.ip, len(b.files))
	}
	expiry := time.NewTimer(s.timeout)
	defer expiry.Stop()
	for {
		select {
		case answer := <-input:
			if s.events != nil && answer != code && answer != "deny "+b.id {
				s.events.emit("invalid_decision", map[string]any{"id": b.id})
				continue
			}
			if strings.EqualFold(answer, code) {
				if free, err := available(s.dir); err != nil || free < b.total {
					fmt.Fprintln(s.out, "Insufficient storage.")
					s.release()
					s.events.emit("failed", map[string]any{"reason": "insufficient storage"})
					http.Error(w, "Insufficient storage on receiver.", 507)
					return
				}
				key := token()
				s.mu.Lock()
				s.input = nil
				b.key = key
				b.expires = time.Now().Add(time.Minute)
				s.mu.Unlock()
				s.events.emit("approved", map[string]any{"id": b.id})
				fmt.Fprintln(s.out, "Approved. Waiting for upload…")
				fmt.Fprint(w, key)
				return
			}
			s.events.emit("denied", map[string]any{"id": b.id})
			fmt.Fprintln(s.out, "Declined.")
			http.Error(w, "Receiver declined the transfer.", 403)
		case <-expiry.C:
			s.events.emit("expired", map[string]any{"id": b.id})
			fmt.Fprintln(s.out, "\nRequest expired.")
			http.Error(w, "Request expired. Try again.", 408)
		case <-r.Context().Done():
			s.events.emit("cancelled", map[string]any{"id": b.id})
			fmt.Fprintln(s.out, "\nSender disconnected.")
		}
		break
	}
	s.release()
}

func (s *receiver) release() {
	s.mu.Lock()
	s.input = nil
	s.last = time.Now()
	s.active = nil
	s.mu.Unlock()
}

func (s *receiver) upload(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	b := s.active
	if b == nil || b.key == "" || b.key != r.Header.Get("X-Ticket") || b.ip != peer(r) || !time.Now().Before(b.expires) {
		s.mu.Unlock()
		http.Error(w, "Approval missing or expired.", 403)
		return
	}
	b.key = ""
	b.expires = time.Time{}
	s.mu.Unlock()
	defer s.release()
	if r.ContentLength != b.total {
		s.events.emit("failed", map[string]any{"id": b.id, "reason": "length mismatch"})
		http.Error(w, "File sizes changed. Request approval again.", 400)
		return
	}
	control := http.NewResponseController(w)
	defer control.SetReadDeadline(time.Time{})
	stop := context.AfterFunc(r.Context(), func() { r.Body.Close() })
	defer stop()
	started := time.Now()
	if err := s.save(r.Body, b, control); err != nil {
		fmt.Fprintln(s.out, "\nTransfer interrupted:", err)
		s.events.emit("failed", map[string]any{"id": b.id, "reason": err.Error()})
		http.Error(w, "Transfer interrupted. Check with the receiver.", 500)
		return
	}
	s.events.emit("complete", map[string]any{"id": b.id, "bytes": b.total})
	fmt.Fprintf(s.out, "✓ Received %d file(s) · %s in %.2fs · %s\n", len(b.files), human(b.total), time.Since(started).Seconds(), s.dir)
	if s.once {
		w.Header().Set("X-Session-Ended", "yes")
		s.mu.Lock()
		s.closed = true
		s.mu.Unlock()
		defer s.stop()
	} else {
		fmt.Fprintln(s.out, "Waiting for files…")
	}
	w.WriteHeader(204)
}

// The approved manifest defines byte boundaries and names. Stage the whole
// body before publishing any file, then use hard links to avoid overwrites.
func (s *receiver) save(body io.Reader, batch *batch, control *http.ResponseController) error {
	files := batch.files
	stage := filepath.Join(s.dir, fmt.Sprintf(".recv-%d-%s", os.Getpid(), token()))
	if err := privateDir(stage); err != nil {
		return err
	}
	defer os.Remove(stage)
	start := time.Now()
	var last time.Time
	var done int64
	var staged []string
	defer func() {
		for _, p := range staged {
			os.Remove(p)
		}
	}()
	buf := make([]byte, 256*1024)
	for _, f := range files {
		tmp, err := os.CreateTemp(stage, ".part-*")
		if err != nil {
			return err
		}
		staged = append(staged, tmp.Name())
		for left := f.Size; left > 0; {
			control.SetReadDeadline(time.Now().Add(time.Minute))
			n, err := io.ReadFull(body, buf[:min(left, int64(len(buf)))])
			if err == nil {
				_, err = tmp.Write(buf[:n])
			}
			if err != nil {
				tmp.Close()
				return err
			}
			left -= int64(n)
			done += int64(n)
			if s.interactive && (time.Since(last) >= 250*time.Millisecond || done == batch.total) {
				last = time.Now()
				rate := float64(done) / time.Since(start).Seconds()
				pct := int(100 * done / batch.total)
				fmt.Fprintf(s.out, "\r\033[KReceiving %q [%s%s] %d%% · %s / %s · %s/s · %.0fs left", f.Name, strings.Repeat("=", pct/5), strings.Repeat(" ", 20-pct/5), pct, human(done), human(batch.total), human(int64(rate)), float64(batch.total-done)/rate)
			}
		}
		if err := tmp.Close(); err != nil {
			return err
		}
	}
	if s.interactive && done > 0 {
		fmt.Fprintln(s.out)
	}
	for i, f := range files {
		name := f.Name
		ext := filepath.Ext(name)
		if ext == name {
			ext = ""
		}
		for n := 1; ; n++ {
			err := os.Link(staged[i], filepath.Join(s.dir, name))
			if err == nil {
				break
			}
			if !os.IsExist(err) {
				return err
			}
			name = fmt.Sprintf("%s (%d)%s", strings.TrimSuffix(f.Name, ext), n, ext)
		}
		s.events.emit("saved", map[string]any{"path": filepath.Join(s.dir, name), "size": f.Size, "id": batch.id})
		fmt.Fprintf(s.out, "  Saved %q\n", name)
	}
	return nil
}

func (s *receiver) allow(ip string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.attempts == nil {
		s.attempts = make(map[string][]time.Time)
	}
	now := time.Now()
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
	s.attempts[ip] = append(s.attempts[ip], now)
	return true
}
