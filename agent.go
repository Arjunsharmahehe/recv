package main

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"sync"

	"github.com/skip2/go-qrcode"
)

const version = "0.2.0"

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
