package main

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
	"unsafe"

	"golang.org/x/sys/windows"
)

func TestWindowsNames(t *testing.T) {
	for _, name := range []string{"CON", "nul.txt", "COM1.backup.txt", "PRN .log", "LPT1.bin", "COM1", "a:stream", "name.", "name ", "a?", "<x>", "a|b", "a*"} {
		if validName(name) {
			t.Errorf("accepted %q", name)
		}
	}
	if !validName(".env") {
		t.Fatal("rejected .env")
	}
}

func checkPrivate(t *testing.T, path string) {
	t.Helper()
	sd, err := windows.GetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		t.Fatal(err)
	}
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		t.Fatal(err)
	}
	// Windows can render the same SID as an alias (e.g. LA) or a number.
	acl, _, err := sd.DACL()
	if err != nil || acl == nil || acl.AceCount != 2 {
		t.Fatalf("unexpected ACL %s: %v", sd.String(), err)
	}
	var hasUser, hasSystem bool
	for i := uint32(0); i < 2; i++ {
		var ace *windows.ACCESS_ALLOWED_ACE
		if err := windows.GetAce(acl, i, &ace); err != nil {
			t.Fatal(err)
		}
		if ace.Header.AceType != windows.ACCESS_ALLOWED_ACE_TYPE {
			t.Fatalf("unexpected ACL %s", sd.String())
		}
		sid := (*windows.SID)(unsafe.Pointer(&ace.SidStart))
		hasUser = hasUser || sid.Equals(user.User.Sid)
		hasSystem = hasSystem || sid.IsWellKnown(windows.WinLocalSystemSid)
	}
	if !hasUser || !hasSystem {
		t.Fatalf("unexpected ACL %s", sd.String())
	}
}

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
