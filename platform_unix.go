//go:build !windows

package main

import (
	"context"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

func privateDir(path string) error { return os.Mkdir(path, 0700) }
func platformNameOK(string) bool   { return true }
func firewallHint(network *net.IPNet, name string, port int) {
	config, _ := os.ReadFile("/etc/ufw/ufw.conf")
	if strings.Contains(string(config), "ENABLED=yes") {
		fmt.Println("! UFW configured on. Verify inbound access with sudo ufw status.")
		if port > 0 && !network.IP.IsLoopback() {
			subnet := &net.IPNet{IP: network.IP.Mask(network.Mask), Mask: network.Mask}
			fmt.Printf("  If blocked on a trusted LAN, consider sudo ufw allow in on '%s' from %s to any port %d proto tcp\n", strings.ReplaceAll(name, "'", "'\\''"), subnet, port)
		}
	} else {
		fmt.Println("· Firewall status unknown. Verify inbound TCP access.")
	}
}
func available(dir string) (int64, error) {
	var stat syscall.Statfs_t
	err := syscall.Statfs(dir, &stat)
	return int64(stat.Bavail) * int64(stat.Bsize), err
}

// Only reclaim our own private staging directories after their process exits.
// Never recursively remove unknown contents or follow symlinks.
func cleanup(dir string) {
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		name, ok := strings.CutPrefix(e.Name(), ".recv-")
		if !ok || !e.IsDir() {
			continue
		}
		id, key, _ := strings.Cut(name, "-")
		pid, err := strconv.Atoi(id)
		if err != nil || pid <= 0 || len(key) != 32 || strings.Trim(key, "0123456789abcdef") != "" || syscall.Kill(pid, 0) != syscall.ESRCH {
			continue
		}
		info, err := e.Info()
		if err != nil || info.Sys().(*syscall.Stat_t).Uid != uint32(os.Getuid()) || info.Mode().Perm() != 0700 {
			continue
		}
		path := filepath.Join(dir, e.Name())
		root, err := os.OpenRoot(path)
		if err != nil {
			continue
		}
		children, _ := os.ReadDir(path)
		for _, child := range children {
			if child.Type().IsRegular() && strings.HasPrefix(child.Name(), ".part-") {
				root.Remove(child.Name())
			}
		}
		root.Close()
		os.Remove(path)
	}
}

func notify(ip string, count int) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	exec.CommandContext(ctx, "notify-send", "recv", fmt.Sprintf("%d file(s) from %s awaiting approval", count, ip)).Run()
}

func replaceExecutable(next, target string) error { return os.Rename(next, target) }
