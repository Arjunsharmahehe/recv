package receive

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
		s.session.decide(answer)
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
			checkPrivate(t, path)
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

func TestUploadBoundariesAndCollisions(t *testing.T) {
	s := &receiver{dir: t.TempDir(), out: io.Discard}
	for _, name := range []string{"pic.jpg", "pic (3).jpg"} {
		if err := os.WriteFile(filepath.Join(s.dir, name), []byte("keep"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	large := strings.Repeat("x", 256<<10) + "!"
	body := "a" + large + "bc"
	b := &batch{ip: "192.0.2.1", total: int64(len(body)), files: []file{
		{"pic.jpg", 1}, {"pic.jpg", 0}, {"pic.jpg", int64(len(large))},
		{"pic (1).jpg", 1}, {"pic.jpg", 1},
	}}
	s.session.offer(b, func() {})
	if w := request(s, "upload", body, s.session.approve(time.Now())); w.Code != 204 {
		t.Fatal(w.Code, w.Body)
	}
	for name, want := range map[string]string{
		"pic.jpg": "keep", "pic (1).jpg": "a", "pic (2).jpg": "",
		"pic (3).jpg": "keep", "pic (4).jpg": large, "pic (1) (1).jpg": "b", "pic (5).jpg": "c",
	} {
		got, err := os.ReadFile(filepath.Join(s.dir, name))
		if err != nil || string(got) != want {
			t.Errorf("%s: got %d bytes, want %d: %v", name, len(got), len(want), err)
		}
	}
}

func TestEmptyBatchFiles(t *testing.T) {
	s := &receiver{dir: t.TempDir(), out: io.Discard}
	b := &batch{ip: "192.0.2.1", files: []file{{"empty", 0}, {"empty", 0}}}
	s.session.offer(b, func() {})
	if w := request(s, "upload", "", s.session.approve(time.Now())); w.Code != 204 {
		t.Fatal(w.Code, w.Body)
	}
	for _, name := range []string{"empty", "empty (1)"} {
		if info, err := os.Stat(filepath.Join(s.dir, name)); err != nil || info.Size() != 0 {
			t.Error(name, info, err)
		}
	}
}

func TestInvalidUploads(t *testing.T) {
	for _, scenario := range []string{"length", "interrupted", "expired", "other sender"} {
		t.Run(scenario, func(t *testing.T) {
			b := &batch{ip: "192.0.2.1", files: []file{{"first", 1}, {"second", 2}}, total: 3}
			s := &receiver{dir: t.TempDir(), out: io.Discard}
			now := time.Now()
			r := httptest.NewRequest("POST", "/upload", strings.NewReader("ab"))

			want := 403
			switch scenario {
			case "length":
				want = 400
			case "interrupted":
				r.ContentLength = 3
				want = 500
			case "expired":
				now = now.Add(-time.Minute)
			case "other sender":
				b.ip = "192.0.2.2"
			}
			s.session.offer(b, func() {})
			r.Header.Set("X-Ticket", s.session.approve(now))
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

func TestConcurrentTicketUse(t *testing.T) {
	s := &receiver{dir: t.TempDir(), out: io.Discard}
	s.session.offer(&batch{
		ip: "192.0.2.1", files: []file{{".env", 3}}, total: 3,
	}, func() {})
	key := s.session.approve(time.Now())
	original := filepath.Join(t.TempDir(), "original")
	if err := os.WriteFile(original, []byte("keep"), 0600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(s.dir, ".env")
	if err := os.Symlink(original, link); err != nil {
		t.Fatal(err)
	}

	start := make(chan struct{})
	results := make(chan int, 8)
	for range cap(results) {
		go func() {
			<-start
			results <- request(s, "upload", "new", key).Code
		}()
	}
	close(start)
	counts := make(map[int]int)
	for range cap(results) {
		counts[<-results]++
	}
	if counts[204] != 1 || counts[403] != cap(results)-1 {
		t.Fatalf("unexpected upload responses: %v", counts)
	}
	if target, err := os.Readlink(link); err != nil || target != original {
		t.Fatalf("existing symlink changed: %q, %v", target, err)
	}
	for path, want := range map[string]string{original: "keep", filepath.Join(s.dir, ".env (1)"): "new"} {
		if data, err := os.ReadFile(path); err != nil || string(data) != want {
			t.Fatalf("unexpected contents of %s: %q, %v", path, data, err)
		}
	}
}

func TestAbandonedApproval(t *testing.T) {
	var s session
	b := &batch{ip: "192.0.2.1"}
	offer := func() {
		if input, closed := s.offer(b, func() {}); input == nil || closed {
			t.Fatal("offer blocked")
		}
	}
	offer()
	old := s.approve(time.Now().Add(-time.Minute))
	offer()
	key := s.approve(time.Now())
	if s.claim(b.ip, old) != nil || s.claim(b.ip, key) != b {
		t.Fatal("expired ticket interfered with new approval")
	}
	if s.idleRemaining(time.Nanosecond) <= 0 {
		t.Fatal("idle exit during upload")
	}
	s.finish(false)
	offer()
	s.approve(time.Now().Add(-time.Minute))
	if s.idleRemaining(0) > 0 {
		t.Fatal("abandoned ticket prevented idle exit")
	}
	if _, closed := s.offer(b, func() {}); !closed {
		t.Fatal("idle session reopened")
	}
}
