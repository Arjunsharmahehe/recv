package receive

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// Avoid benchmarking the unsupported-deadline error in httptest.ResponseRecorder.
type benchmarkWriter struct{ http.ResponseWriter }

func (benchmarkWriter) SetReadDeadline(time.Time) error { return nil }

// BenchmarkSave isolates staging and publication from TLS and the sender.
// Set TMPDIR to select the destination filesystem.
func BenchmarkSave(b *testing.B) {
	for _, tc := range []struct {
		name        string
		count, size int
		duplicate   bool
	}{
		{"Tiny", 1, 1024, false},
		{"Large", 1, 32 << 20, false},
		{"Batch", 100, 4096, false},
		{"DuplicateNames", 100, 4096, true},
	} {
		b.Run(tc.name, func(b *testing.B) {
			s := &receiver{dir: b.TempDir(), out: io.Discard}
			batch := &batch{total: int64(tc.size * tc.count)}
			for i := range tc.count {
				name := fmt.Sprintf("file-%d.bin", i)
				if tc.duplicate {
					name = "file.bin"
				}
				batch.files = append(batch.files, file{name, int64(tc.size)})
			}
			data := bytes.Repeat([]byte{0xab}, int(batch.total))
			body := bytes.NewReader(data)
			control := http.NewResponseController(benchmarkWriter{})
			b.SetBytes(batch.total)
			b.ReportAllocs()
			for b.Loop() {
				body.Reset(data)
				if err := s.save(body, batch, control); err != nil {
					b.Fatal(err)
				}
				b.StopTimer()
				entries, err := os.ReadDir(s.dir)
				if err != nil || len(entries) != tc.count {
					b.Fatalf("saved %d files, want %d: %v", len(entries), tc.count, err)
				}
				for _, e := range entries {
					if err := os.Remove(filepath.Join(s.dir, e.Name())); err != nil {
						b.Fatal(err)
					}
				}
				b.StartTimer()
			}
		})
	}
}
