//go:build !windows

package install

import "os"

func replaceExecutable(next, target string) error { return os.Rename(next, target) }
