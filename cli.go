package main

import (
	"context"
	"fmt"
	"net"
	"os"

	"path/filepath"
	"strconv"
	"strings"

	"time"
)

func human(n int64) string {
	v := float64(n)
	for _, unit := range []string{"B", "KiB", "MiB", "GiB", "TiB"} {
		if unit == "B" && n < 1024 {
			return fmt.Sprintf("%d B", n)
		}
		if v < 1024 || unit == "TiB" {
			return fmt.Sprintf("%.1f %s", v, unit)
		}
		v /= 1024
	}
	return ""
}

func parseLimit(value string) (int64, error) {
	value = strings.ToUpper(strings.TrimSpace(value))
	mult := int64(1)
	if len(value) > 0 {
		if i := strings.IndexByte("KMGT", value[len(value)-1]); i >= 0 {
			mult <<= 10 * (i + 1)
			value = value[:len(value)-1]
		}
	}
	n, err := strconv.ParseInt(value, 10, 64)
	if err != nil || n <= 0 || n > (1<<40)/mult {
		return 0, fmt.Errorf("use a positive size up to 1T, e.g. 500M or 2G")
	}
	return n * mult, nil
}

func interfaceName(network *net.IPNet) string {
	interfaces, _ := net.Interfaces()
	for _, i := range interfaces {
		addrs, _ := i.Addrs()
		for _, a := range addrs {
			if a.String() == network.String() {
				return i.Name
			}
		}
	}
	return ""
}

func doctor(network *net.IPNet, dir string, port int) bool {
	name := interfaceName(network)
	fmt.Printf("✓ Interface %s · %s\n", name, network)
	ok := true
	l, err := net.ListenTCP("tcp4", &net.TCPAddr{IP: network.IP, Port: port})
	if err != nil {
		fmt.Println("✗", err)
		ok = false
	} else {
		fmt.Printf("✓ %s available\n", l.Addr())
		l.Close()
	}
	f, err := os.CreateTemp(dir, ".receive-check-*")
	if err == nil {
		f.Close()
		err = os.Link(f.Name(), f.Name()+".link")
		if err == nil {
			os.Remove(f.Name() + ".link")
		}
		os.Remove(f.Name())
	}
	free, spaceErr := available(dir)
	if err != nil || spaceErr != nil {
		if err == nil {
			err = spaceErr
		}
		fmt.Println("✗ Destination check failed:", err)
		ok = false
	} else {
		fmt.Printf("✓ %s writable · %s available\n", dir, human(free))
	}
	fmt.Println("✓ Built-in QR generator")
	firewallHint(network, name, port)
	fmt.Println("Remote reachability requires a second device on the same network.")
	return ok
}

func (s *receiver) watchIdle(ctx context.Context, timeout time.Duration, stop func()) {
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
			s.mu.Lock()
			remaining := timeout - time.Since(s.last)
			if b := s.active; b != nil {
				if b.expires.IsZero() || time.Now().Before(b.expires) {
					remaining = timeout
				} else {
					s.active = nil
				}
			}
			if remaining <= 0 {
				s.closed = true
			}
			s.mu.Unlock()
			if remaining <= 0 {
				s.events.emit("idle_timeout", nil)
				fmt.Fprintln(s.out, "Idle timeout reached.")
				stop()
				return
			}
			timer.Reset(remaining)
		}
	}
}

func warning(name string) string {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".exe", ".msi", ".bat", ".cmd", ".com", ".ps1", ".js", ".vbs", ".sh", ".bash", ".zsh", ".py", ".jar", ".desktop", ".lnk", ".appimage", ".scr", ".apk", ".docm", ".xlsm":
		return "  ! executable or active content"
	}
	if strings.HasPrefix(name, ".") {
		return "  ! hidden file"
	}
	return ""
}
