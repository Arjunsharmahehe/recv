package main

import (
	_ "embed"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

func available(dir string) (int64, error) {
	path, err := windows.UTF16PtrFromString(dir)
	if err != nil {
		return 0, err
	}
	var free uint64
	err = windows.GetDiskFreeSpaceEx(path, &free, nil, nil)
	return int64(free), err
}

// Protect staging and QR directories at creation. Child files inherit the
// same ACL, which stays with received files when they are hard-linked.
func privateDir(path string) error {
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return err
	}
	sd, err := windows.SecurityDescriptorFromString("D:P(A;OICI;FA;;;" + user.User.Sid.String() + ")(A;OICI;FA;;;SY)")
	if err != nil {
		return err
	}
	sa := windows.SecurityAttributes{SecurityDescriptor: sd}
	sa.Length = uint32(unsafe.Sizeof(sa))
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return err
	}
	return windows.CreateDirectory(p, &sa)
}

func platformNameOK(name string) bool {
	// Windows versions disagree on reserved devices with extensions.
	// Check the bare stem as well and allow dotfiles such as .env.
	stem, _, _ := strings.Cut(name, ".")
	stem = strings.TrimRight(stem, " ")
	return (stem == "" || filepath.IsLocal(stem)) && filepath.IsLocal(name) && !strings.ContainsAny(name, "<>\x22|?*") && strings.TrimRight(name, " .") == name
}

func firewallHint(_ *net.IPNet, name string, port int) {
	fmt.Printf("· Check Windows Defender Firewall for recv.exe on %s (TCP %d). Use Get-NetConnectionProfile to verify the network profile.\n", name, port)
}

// Leave crash remnants alone unless ownership and process exit can be established.
func cleanup(string)     {}
func notify(string, int) { fmt.Fprint(os.Stderr, "\a") }

//go:embed skills/recv/windows.md
var windowsSkill []byte

func init() { skill = append(skill, windowsSkill...) }

func replaceExecutable(next, target string) error {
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
	return nil
}
