package main

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sync"

	"github.com/skip2/go-qrcode"
)

const version = "0.2.0"

//go:embed skills/recv/SKILL.md
var skill []byte

func installSkill(home string) error {
	dir := filepath.Join(home, ".agents", "skills", "recv")
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	path := filepath.Join(dir, "SKILL.md")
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

type events struct {
	mu  sync.Mutex
	out io.Writer
}

func (e *events) emit(kind string, fields map[string]any) {
	if e == nil {
		return
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if fields == nil {
		fields = map[string]any{}
	}
	fields["event"] = kind
	json.NewEncoder(e.out).Encode(fields)
}

func qrImage(q *qrcode.QRCode) (string, error) {
	png, err := q.PNG(512)
	if err != nil {
		return "", err
	}
	dir := filepath.Join(os.TempDir(), "recv-qr-"+token())
	if err := privateDir(dir); err != nil {
		return "", err
	}
	f, err := os.CreateTemp(dir, "recv-*.png")
	if err != nil {
		os.Remove(dir)
		return "", err
	}
	_, err = f.Write(png)
	closeErr := f.Close()
	if err == nil {
		err = closeErr
	}
	if err != nil {
		os.Remove(f.Name())
		os.Remove(dir)
		return "", err
	}
	return f.Name(), nil
}
