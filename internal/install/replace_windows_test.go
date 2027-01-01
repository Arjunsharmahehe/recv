package install

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
)

// Use a native executable as the release fixture so the updater actually
// launches the candidate and checks its version before replacing anything.
func TestWindowsUpdate(t *testing.T) {
	home := t.TempDir()
	target := filepath.Join(home, "recv.exe")
	if err := os.WriteFile(target, []byte("original"), 0600); err != nil {
		t.Fatal(err)
	}
	src := filepath.Join(home, "candidate.go")
	if err := os.WriteFile(src, []byte("package main\nimport \"fmt\"\nfunc main(){fmt.Println(\"recv 99.0.0\")}"), 0600); err != nil {
		t.Fatal(err)
	}
	fixture := filepath.Join(home, "fixture.exe")
	if out, err := exec.Command("go", "build", "-o", fixture, src).CombinedOutput(); err != nil {
		t.Fatal(err, string(out))
	}
	body, err := os.ReadFile(fixture)
	if err != nil {
		t.Fatal(err)
	}
	name := "recv_99.0.0_windows_" + runtime.GOARCH + ".exe"
	meta := fmt.Sprintf(`{"tag_name":"v99.0.0","assets":[{"name":%q,"digest":"sha256:%x"}]}`, name, sha256.Sum256(body))
	client := &http.Client{Transport: updateTransport(func(r *http.Request) (*http.Response, error) {
		data := body
		if r.URL.String() == latestRelease {
			data = []byte(meta)
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(bytes.NewReader(data))}, nil
	})}
	if err := updateRelease(client, home, target); err != nil {
		t.Fatal(err)
	}
	if old, err := os.ReadFile(target + ".previous"); err != nil || string(old) != "original" {
		t.Fatal("old binary was not retained", err)
	}
	if out, err := exec.Command(target, "--version").Output(); err != nil || string(out) != "recv 99.0.0\n" {
		t.Fatal("candidate missing", err)
	}
}

func TestWindowsRollback(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "recv.exe")
	if err := os.WriteFile(target, []byte("original"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := replaceExecutable(filepath.Join(dir, "missing.exe"), target); err == nil {
		t.Fatal("missing executable installed")
	}
	if data, err := os.ReadFile(target); err != nil || string(data) != "original" {
		t.Fatal("original executable not restored", err)
	}
	if _, err := os.Stat(target + ".previous"); !os.IsNotExist(err) {
		t.Fatal("backup was not moved back", err)
	}
}
