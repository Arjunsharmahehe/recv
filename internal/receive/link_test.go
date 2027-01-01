package receive

import (
	"net"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestSessionCode(t *testing.T) {
	if len(codeAlphabet) != 32 {
		t.Fatal("expected 32 symbols for uniform selection")
	}
	for range 100 {
		code := sessionCode()
		if len(code) != 4 || strings.Trim(code, codeAlphabet) != "" {
			t.Fatalf("invalid link code %q", code)
		}
	}
}

func TestSessionLink(t *testing.T) {
	_, network, _ := net.ParseCIDR("192.0.2.0/24")
	h := (&receiver{}).sessionHandler(network, "host", "k7mp")
	get := func(ip, path string, want int) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest("GET", "https://host"+path, nil)
		r.RemoteAddr = ip + ":1234"
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("%s %s: got %d, want %d", ip, path, w.Code, want)
		}
		return w
	}
	const ip = "192.0.2.1"
	get("198.51.100.1", "/k7mp/", 404)
	get(ip, "/", 404)
	get(ip, "/k7mpx/", 404)
	if location := get(ip, "/K7Mp", 307).Header().Get("Location"); location != "/k7mp/" {
		t.Fatal(location)
	}
	for range 12 {
		get(ip, "/K7MP/", 200)
		get(ip, "/abcd/offer", 404)
	}
	get(ip, "/abcd/", 429)
	get(ip, "/k7mp", 429)
	get(ip, "/k7mp/commit-mono.woff2", 429)
	get("192.0.2.2", "/k7mp/", 200)
}

func TestGuessWindow(t *testing.T) {
	var guesses attemptLimit
	now := time.Now()
	for range 12 {
		if !guesses.allow("peer", now, true) {
			t.Fatal("early lockout")
		}
	}
	if guesses.allow("peer", now.Add(59*time.Second), false) || !guesses.allow("peer", now.Add(time.Minute), false) {
		t.Fatal("incorrect lockout duration")
	}
}
