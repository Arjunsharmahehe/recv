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
)

func TestReleaseVersions(t *testing.T) {
	for tag, want := range map[string]bool{"v0.10.0": true, "v1.0.0": true, "v0.9.11": false, "v0.9.12": false} {
		if got, err := newer(tag, "0.9.12"); err != nil || got != want {
			t.Errorf("%s: %v %v", tag, got, err)
		}
	}
	for _, tag := range []string{"v1.0.0-rc1", "v1.0.0/other", "v1.0", "v-1.0.0", "2.0.0", "v02.0.0", "v+2.0.0", "v2.0.0.0", "v2..0", "v2.0.99999999999999999999"} {
		if _, err := newer(tag, version); err == nil {
			t.Errorf("accepted %q", tag)
		}
	}
}

type updateTransport func(*http.Request) (*http.Response, error)

func (f updateTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestUpdate(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Unix-only fixture")
	}
	const candidate = `#!/bin/sh
case "$1" in
    --version) echo "recv 99.0.0" ;;
    --install-skill)
        mkdir -p "$HOME/.agents/skills/recv"
        printf refreshed > "$HOME/.agents/skills/recv/SKILL.md" ;;
    *) exit 1 ;;
esac
`
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "recv"), []byte(candidate), 0755); err != nil {
		t.Fatal(err)
	}
	archive, err := exec.Command("tar", "-czf", "-", "-C", dir, "recv").Output()
	if err != nil {
		t.Fatal(err)
	}
	name := fmt.Sprintf("recv_99.0.0_%s_%s.tar.gz", runtime.GOOS, runtime.GOARCH)
	metadata := fmt.Sprintf(`{"tag_name":"v99.0.0","assets":[{"name":%q,"digest":"sha256:%x"}]}`, name, sha256.Sum256(archive))
	for _, scenario := range []string{"corrupt", "custom", "standard"} {
		t.Run(scenario, func(t *testing.T) {
			home := t.TempDir()
			target := filepath.Join(home, "recv")
			if err := os.WriteFile(target, []byte("original"), 0755); err != nil {
				t.Fatal(err)
			}
			if err := installSkill(home); err != nil {
				t.Fatal(err)
			}
			path := filepath.Join(home, ".agents/skills/recv/SKILL.md")
			wantBinary, wantSkill := candidate, "refreshed"
			if scenario == "custom" {
				wantSkill = "custom"
				if err := os.WriteFile(path, []byte(wantSkill), 0600); err != nil {
					t.Fatal(err)
				}
			}
			client := &http.Client{Transport: updateTransport(func(r *http.Request) (*http.Response, error) {
				var content []byte
				switch r.URL.String() {
				case latestRelease:
					content = []byte(metadata)
				case "https://github.com/Arjunsharmahehe/recv/releases/download/v99.0.0/" + name:
					content = archive
					if scenario == "corrupt" {
						content = archive[:10]
					}
				default:
					return nil, fmt.Errorf("unexpected request %s", r.URL)
				}
				return &http.Response{StatusCode: 200, Body: io.NopCloser(bytes.NewReader(content))}, nil
			})}
			err := updateRelease(client, home, target)
			if scenario == "corrupt" {
				if err == nil || err.Error() != "release checksum mismatch" {
					t.Fatal(err)
				}
				wantBinary, wantSkill = "original", string(skill)
			} else if err != nil {
				t.Fatal(err)
			}
			for file, want := range map[string]string{target: wantBinary, path: wantSkill} {
				if got, err := os.ReadFile(file); err != nil || string(got) != want {
					t.Errorf("unexpected file %s: %v", file, err)
				}
			}
		})
	}
}

// An interrupted update has already replaced the executable. A retry must
// repair the skill even when GitHub reports no newer release.
func TestRetrySkillRefresh(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell fixture")
	}
	for _, scenario := range []string{"stock", "edited", "removed"} {
		t.Run(scenario, func(t *testing.T) {
			home := t.TempDir()
			if err := installSkill(home); err != nil {
				t.Fatal(err)
			}
			if err := prepareSkillRefresh(home, version); err != nil {
				t.Fatal(err)
			}
			binary := filepath.Join(home, "recv")
			client := &http.Client{Transport: updateTransport(func(r *http.Request) (*http.Response, error) {
				if r.URL.String() != latestRelease {
					t.Fatal("unexpected download")
				}
				data := fmt.Sprintf(`{"tag_name":"v%s"}`, version)
				return &http.Response{StatusCode: 200, Body: io.NopCloser(bytes.NewBufferString(data))}, nil
			})}
			if err := updateRelease(client, home, binary); err == nil {
				t.Fatal("missing binary did not fail refresh")
			}
			path := skillPath(home)
			if data, err := os.ReadFile(path); err != nil || !bytes.Equal(data, skill) {
				t.Fatal("failed refresh changed skill", err)
			}
			want := "new skill"
			switch scenario {
			case "edited":
				want = "personal edits"
				if err := os.WriteFile(path, []byte(want), 0600); err != nil {
					t.Fatal(err)
				}
			case "removed":
				if err := os.Remove(path); err != nil {
					t.Fatal(err)
				}
			}
			script := `#!/bin/sh
set -eu
test "$1" = --install-skill
mkdir -p "$HOME/.agents/skills/recv"
printf 'new skill' > "$HOME/.agents/skills/recv/SKILL.md"
`
			if err := os.WriteFile(binary, []byte(script), 0755); err != nil {
				t.Fatal(err)
			}
			if err := updateRelease(client, home, binary); err != nil {
				t.Fatal(err)
			}
			if _, err := os.Stat(refreshMarker(home, version)); !os.IsNotExist(err) {
				t.Fatal("refresh marker left behind", err)
			}
			data, err := os.ReadFile(path)
			if scenario == "removed" {
				if !os.IsNotExist(err) {
					t.Fatal("removed skill recreated", err)
				}
			} else if err != nil || string(data) != want {
				t.Fatalf("skill %q, error %v", data, err)
			}
		})
	}
}

func TestRejectCorruptReleaseBeforeReplacement(t *testing.T) {
	home := t.TempDir()
	name := "recv_99.0.0_" + runtime.GOOS + "_" + runtime.GOARCH + ".tar.gz"
	if runtime.GOOS == "windows" {
		name = "recv_99.0.0_windows_" + runtime.GOARCH + ".exe"
	}
	target := filepath.Join(home, "recv")
	if err := os.WriteFile(target, []byte("original"), 0600); err != nil {
		t.Fatal(err)
	}
	metadata := fmt.Sprintf(`{"tag_name":"v99.0.0","assets":[{"name":%q,"digest":"sha256:%x"}]}`, name, sha256.Sum256([]byte("expected")))
	client := &http.Client{Transport: updateTransport(func(r *http.Request) (*http.Response, error) {
		data := "corrupt"
		if r.URL.String() == latestRelease {
			data = metadata
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(bytes.NewBufferString(data))}, nil
	})}
	if err := updateRelease(client, home, target); err == nil || err.Error() != "release checksum mismatch" {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(target); err != nil || string(data) != "original" {
		t.Fatal("corrupt release changed installation", err)
	}
}
