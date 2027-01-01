// Package skills bundles the agent instructions distributed with recv.
package skills

import (
	_ "embed"
	"runtime"
)

//go:embed recv/SKILL.md
var base string

//go:embed recv/windows.md
var windows string

// Recv returns the instructions for the current platform.
func Recv() []byte {
	if runtime.GOOS == "windows" {
		return []byte(base + windows)
	}
	return []byte(base)
}
