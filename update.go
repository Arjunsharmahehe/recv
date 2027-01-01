package main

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
	"time"
)

const latestRelease = "https://api.github.com/repos/Arjunsharmahehe/recv/releases/latest"

func newer(tag, current string) (bool, error) {
	parse := func(s string) ([3]int, error) {
		var v [3]int
		_, err := fmt.Sscanf(s, "v%d.%d.%d", &v[0], &v[1], &v[2])
		if err != nil || v[0] < 0 || v[1] < 0 || v[2] < 0 || fmt.Sprintf("v%d.%d.%d", v[0], v[1], v[2]) != s {
			return v, fmt.Errorf("invalid release version %q", s)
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

func update(home string) error {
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
	available, err := newer(release.Tag, version)
	if err != nil {
		return err
	}
	if !available {
		fmt.Printf("recv %s is up to date.\n", version)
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
	if runtime.GOOS == "windows" {
		// A running Windows image can be renamed but cannot be overwritten.
		backup := target + ".previous"
		if err := os.Rename(target, backup); err != nil {
			return err
		}
		if err := os.Rename(next, target); err != nil {
			if restore := os.Rename(backup, target); restore != nil {
				return fmt.Errorf("update failed: %v; restore %s manually: %w", err, backup, restore)
			}
			return err
		}
	} else if err := os.Rename(next, target); err != nil {
		return err
	}
	fmt.Printf("Updated recv %s to %s.\n", version, release.Tag)
	path := filepath.Join(home, ".agents", "skills", "recv", "SKILL.md")
	old, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if !bytes.Equal(old, skill) {
		fmt.Println("Kept your customized recv skill.")
		return nil
	}
	return refreshSkill(target, path)
}

func refreshSkill(binary, path string) error {
	tmp, err := os.MkdirTemp(filepath.Dir(path), ".update-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	cmd := exec.Command(binary, "--install-skill")
	cmd.Env = append(os.Environ(), "HOME="+tmp, "USERPROFILE="+tmp)
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("refresh skill: %w", err)
	}
	return os.Rename(filepath.Join(tmp, ".agents", "skills", "recv", "SKILL.md"), path)
}
