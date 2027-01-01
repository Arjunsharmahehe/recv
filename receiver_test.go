package main

import (
	"fmt"
	"io"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type prompt chan string

func (p prompt) Write(b []byte) (int, error) {
	if strings.HasPrefix(string(b), "Type ") {
		p <- strings.Fields(string(b))[1]
	}
	return len(b), nil
}

func request(s *receiver, path, body, key string) *httptest.ResponseRecorder {
	r := httptest.NewRequest("POST", "https://host/", strings.NewReader(body))
	r.URL.Path = path
	r.Header.Set("Origin", "https://host")
	r.Header.Set("X-Ticket", key)
	w := httptest.NewRecorder()
	s.ServeHTTP(w, r)
	return w
}

const manifest = `[{"name":".env","size":3},{"name":".env","size":0}]`

func TestApproval(t *testing.T) {
	codes := make(prompt, 1)
	s := &receiver{dir: t.TempDir(), out: codes, timeout: time.Second}
	for _, answer := range []string{"", "accept"} {
		result := make(chan *httptest.ResponseRecorder, 1)
		go func() { result <- request(s, "offer", manifest, "") }()
		var code string
		select {
		case code = <-codes:
		case <-time.After(time.Second):
			t.Fatal("no prompt")
		}
		if request(s, "upload", "abc", "").Code != 403 || request(s, "offer", manifest, "").Code != 409 {
			t.Fatal("pending approval bypassed")
		}
		if answer == "accept" {
			answer = code
		}
		s.mu.Lock()
		s.input <- answer
		s.mu.Unlock()
		response := <-result
		if answer == "" {
			if response.Code != 403 {
				t.Fatal("empty answer accepted")
			}
			continue
		}
		if response.Code != 200 {
			t.Fatal(response.Code)
		}
		key := response.Body.String()
		if request(s, "upload", "abc", "wrong").Code != 403 {
			t.Fatal("wrong key accepted")
		}
		if request(s, "upload", "abc", key).Code != 204 {
			t.Fatal("upload failed")
		}
		if request(s, "upload", "abc", key).Code != 403 {
			t.Fatal("replay accepted")
		}
		for name, want := range map[string]string{".env": "abc", ".env (1)": ""} {
			path := filepath.Join(s.dir, name)
			data, err := os.ReadFile(path)
			if err != nil || string(data) != want {
				t.Fatal(name, err)
			}
			if info, _ := os.Stat(path); info.Mode().Perm()&0077 != 0 {
				t.Fatal("file accessible to others")
			}
		}
	}
}

func TestInvalidOffers(t *testing.T) {
	s := &receiver{dir: t.TempDir(), out: io.Discard, timeout: time.Millisecond}
	for _, name := range []string{"../x", "..", "a\\b", "x\n", "\u202eexe", ""} {
		if request(s, "offer", fmt.Sprintf(`[{"name":%q,"size":1}]`, name), "").Code != 400 {
			t.Errorf("allowed %q", name)
		}
	}
	if request(s, "offer", manifest, "").Code != 408 {
		t.Fatal("unanswered offer did not expire")
	}
}

func TestInvalidUploads(t *testing.T) {
	for _, scenario := range []string{"length", "interrupted", "expired", "other sender"} {
		t.Run(scenario, func(t *testing.T) {
			b := &batch{ip: "192.0.2.1", files: []file{{"first", 1}, {"second", 2}}, total: 3, key: "approved", expires: time.Now().Add(time.Minute)}
			s := &receiver{dir: t.TempDir(), out: io.Discard, active: b}
			r := httptest.NewRequest("POST", "/upload", strings.NewReader("ab"))
			r.Header.Set("X-Ticket", b.key)
			want := 403
			switch scenario {
			case "length":
				want = 400
			case "interrupted":
				r.ContentLength = 3
				want = 500
			case "expired":
				b.expires = time.Now().Add(-time.Second)
			case "other sender":
				b.ip = "192.0.2.2"
			}
			w := httptest.NewRecorder()
			s.upload(w, r)
			if w.Code != want {
				t.Fatal(w.Code)
			}
			if entries, err := os.ReadDir(s.dir); err != nil || len(entries) != 0 {
				t.Fatal(entries, err)
			}
		})
	}
}
