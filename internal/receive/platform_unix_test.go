//go:build !windows

package receive

import (
	"os"
	"testing"
)

func checkPrivate(t *testing.T, path string) {
	t.Helper()
	if info, err := os.Stat(path); err != nil || info.Mode().Perm()&0077 != 0 {
		t.Fatal("file accessible to others", err)
	}
}
