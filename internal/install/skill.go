package install

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"

	"github.com/Arjunsharmahehe/recv/skills"
)

var skill = skills.Recv()

func skillPath(home string) string {
	return filepath.Join(home, ".agents", "skills", "recv", "SKILL.md")
}

// Skill installs the bundled agent instructions without replacing edits.
func Skill(home string) error {
	path := skillPath(home)
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}

	old, err := os.ReadFile(path)
	if err == nil && bytes.Equal(old, skill) {
		return nil
	}
	if !os.IsNotExist(err) {
		if err != nil {
			return err
		}
		return fmt.Errorf("existing skill differs, back up %s before installing", path)
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0644)
	if err != nil {
		return err
	}
	if _, err = f.Write(skill); err != nil {
		f.Close()
		os.Remove(path)
		return err
	}
	return f.Close()
}

// Record the previous stock skill's digest before replacing the binary.
// The new binary can then distinguish an interrupted refresh from user edits.
func refreshMarker(home, release string) string {
	return filepath.Join(filepath.Dir(skillPath(home)), ".refresh-"+release)
}

func prepareSkillRefresh(home, release string) error {
	old, err := os.ReadFile(skillPath(home))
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
	marker := refreshMarker(home, release)
	f, err := os.CreateTemp(filepath.Dir(marker), ".refresh-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	digest := sha256.Sum256(old)
	_, err = f.Write(digest[:])
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(f.Name(), marker)
}

func resumeSkillRefresh(home, binary, release string) error {
	marker := refreshMarker(home, release)
	expected, err := os.ReadFile(marker)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	path := skillPath(home)
	if err := refreshSkill(binary, path, expected); err != nil {
		return fmt.Errorf("recv %s is installed but skill refresh failed. Retry with recv update: %w", release, err)
	}
	return os.Remove(marker)
}

func refreshSkill(binary, path string, expected []byte) error {
	tmp, err := os.MkdirTemp(filepath.Dir(path), ".update-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	cmd := exec.Command(binary, "--install-skill")
	cmd.Env = append(os.Environ(), "HOME="+tmp, "USERPROFILE="+tmp)
	if err := cmd.Run(); err != nil {
		return err
	}
	old, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	digest := sha256.Sum256(old)
	if !bytes.Equal(expected, digest[:]) {
		fmt.Println("Kept your customized recv skill.")
		return nil
	}
	return os.Rename(skillPath(tmp), path)
}
