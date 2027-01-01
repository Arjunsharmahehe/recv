package receive

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

func TestLimits(t *testing.T) {
	for input, want := range map[string]int64{"42": 42, "1k": 1024, "3M": 3 << 20, "2G": 2 << 30, "1T": 1 << 40} {
		if got, err := parseLimit(input); err != nil || got != want {
			t.Fatal(input, got, err)
		}
	}
	for _, invalid := range []string{"0", "-1G", "2T", "500MB", ""} {
		if _, err := parseLimit(invalid); err == nil {
			t.Fatal(invalid)
		}
	}
	s := &receiver{limit: 2, out: io.Discard}
	for i := 0; i < 12; i++ {
		if request(s, "offer", manifest, "").Code != 413 {
			t.Fatal(i)
		}
	}
	if request(s, "offer", manifest, "").Code != 429 || !s.offers.allow("another", time.Now(), true) {
		t.Fatal("per-IP rate limit")
	}
}

func TestCleanup(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Unix-only fixture")
	}
	dir := t.TempDir()
	for _, pid := range []int{os.Getpid(), 99999999} {
		stage := filepath.Join(dir, fmt.Sprintf(".recv-%d-%s", pid, token()))
		if err := os.Mkdir(stage, 0700); err != nil {
			t.Fatal(err)
		}
		part := filepath.Join(stage, ".part-123")
		if err := os.WriteFile(part, nil, 0600); err != nil {
			t.Fatal(err)
		}
		cleanup(dir)
		_, err := os.Stat(part)
		if (pid == os.Getpid()) != (err == nil) {
			t.Fatal(pid, err)
		}
	}
}

func TestIdle(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	s := &receiver{out: io.Discard}
	s.session.offer(&batch{}, func() {})
	go s.watchIdle(ctx, time.Millisecond, cancel)
	select {
	case <-ctx.Done():
		t.Fatal("active transfer expired")
	case <-time.After(15 * time.Millisecond):
	}
	s.session.finish(false)
	select {
	case <-ctx.Done():
	case <-time.After(time.Second):
		t.Fatal("idle session still running")
	}
}
