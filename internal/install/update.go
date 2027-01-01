package install

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

// Version is the current recv release.
const Version = "0.2.0"

const latestRelease = "https://api.github.com/repos/Arjunsharmahehe/recv/releases/latest"

func newer(tag, current string) (bool, error) {
	parse := func(s string) ([3]int, error) {
		var v [3]int
		version, ok := strings.CutPrefix(s, "v")
		parts := strings.SplitN(version, ".", 3)
		if !ok || len(parts) != len(v) {
			return v, fmt.Errorf("invalid release version %q", s)
		}
		for i, part := range parts {
			n, err := strconv.Atoi(part)
			if err != nil || n < 0 || strconv.Itoa(n) != part {
				return v, fmt.Errorf("invalid release version %q", s)
			}
			v[i] = n
		}
		return v, nil
	}
	a, err := parse(tag)
	if err != nil {
		return false, err
	}
	b, err := parse("v" + current)
	if err != nil {
		return false, err
	}
	for i := range a {
		if a[i] != b[i] {
			return a[i] > b[i], nil
		}
	}
	return false, nil
}

func download(client *http.Client, url string, dst io.Writer, limit int64) error {
	res, err := client.Get(url)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("GitHub returned %s", res.Status)
	}
	n, err := io.Copy(dst, io.LimitReader(res.Body, limit+1))
	if n > limit {
		return fmt.Errorf("download exceeds %d bytes", limit)
	}
	return err
}

// Update replaces the standard installation with the latest verified release.
func Update(home string) error {
	target := filepath.Join(home, ".local", "bin", "recv")
	if runtime.GOOS == "windows" {
		local := os.Getenv("LOCALAPPDATA")
		if !filepath.IsAbs(local) {
			return fmt.Errorf("missing LOCALAPPDATA")
		}
		target = filepath.Join(local, "Programs", "recv", "recv.exe")
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	running, err := os.Stat(exe)
	if err != nil {
		return err
	}
	installed, err := os.Lstat(target)
	if err != nil || !installed.Mode().IsRegular() || !os.SameFile(running, installed) {
		return fmt.Errorf("self-update requires the standard installation at %s", target)
	}
	return updateRelease(&http.Client{Timeout: 2 * time.Minute}, home, target)
}

func updateRelease(client *http.Client, home, target string) error {
	if err := resumeSkillRefresh(home, target, Version); err != nil {
		return err
	}
	var release struct {
		Tag    string `json:"tag_name"`
		Assets []struct{ Name, Digest string }
	}
	var data bytes.Buffer
	if err := download(client, latestRelease, &data, 1<<20); err != nil {
		return err
	}
	if err := json.Unmarshal(data.Bytes(), &release); err != nil {
		return err
	}
	available, err := newer(release.Tag, Version)
	if err != nil {
		return err
	}
	if !available {
		fmt.Printf("recv %s is up to date.\n", Version)
		return nil
	}
	name := fmt.Sprintf("recv_%s_%s_%s.tar.gz", release.Tag[1:], runtime.GOOS, runtime.GOARCH)
	if runtime.GOOS == "windows" {
		name = fmt.Sprintf("recv_%s_windows_%s.exe", release.Tag[1:], runtime.GOARCH)
	}
	var digest string
	for _, a := range release.Assets {
		if a.Name == name {
			digest = a.Digest
		}
	}
	if digest == "" {
		return fmt.Errorf("no verified release available for %s", name)
	}
	// Stage beside the current executable so rename is atomic.
	dir, err := os.MkdirTemp(filepath.Dir(target), ".recv-update-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	archive := filepath.Join(dir, name)
	f, err := os.Create(archive)
	if err != nil {
		return err
	}
	hash := sha256.New()
	url := "https://github.com/Arjunsharmahehe/recv/releases/download/" + release.Tag + "/" + name
	err = download(client, url, io.MultiWriter(f, hash), 64<<20)
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	if fmt.Sprintf("sha256:%x", hash.Sum(nil)) != digest {
		return fmt.Errorf("release checksum mismatch")
	}
	next := archive
	if runtime.GOOS != "windows" {
		if err := exec.Command("tar", "-xzf", archive, "-C", dir, "recv").Run(); err != nil {
			return fmt.Errorf("extract recv: %w", err)
		}
		next = filepath.Join(dir, "recv")
	}
	out, err := exec.Command(next, "--version").Output()
	if err != nil || string(out) != "recv "+release.Tag[1:]+"\n" {
		return fmt.Errorf("downloaded recv failed version check")
	}
	nextVersion := release.Tag[1:]
	if err := prepareSkillRefresh(home, nextVersion); err != nil {
		return err
	}
	if err := replaceExecutable(next, target); err != nil {
		os.Remove(refreshMarker(home, nextVersion))
		return err
	}
	if err := resumeSkillRefresh(home, target, nextVersion); err != nil {
		return err
	}
	fmt.Printf("Updated recv %s to %s.\n", Version, release.Tag)
	return nil
}
