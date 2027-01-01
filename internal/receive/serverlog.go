package receive

import (
	"fmt"
	"io"
	"log"
	"net"
	"strings"
)

// log.Logger serializes writes, so concurrent retries share one notice per IP.
func serverLogger(out io.Writer) *log.Logger {
	return log.New(&serverLog{out: out, seen: make(map[string]bool)}, "", 0)
}

type serverLog struct {
	out  io.Writer
	seen map[string]bool
}

func (l *serverLog) Write(p []byte) (int, error) {
	const prefix = "http: TLS handshake error from "
	const suffix = ": remote error: tls: unknown certificate\n"
	message, ok := strings.CutPrefix(string(p), prefix)
	if !ok {
		return l.out.Write(p)
	}
	addr, ok := strings.CutSuffix(message, suffix)
	ip, _, err := net.SplitHostPort(addr)
	if !ok || err != nil || net.ParseIP(ip) == nil {
		return l.out.Write(p)
	}
	if l.seen[ip] {
		return len(p), nil
	}
	_, err = fmt.Fprintf(l.out, "\nDevice at %s is waiting for certificate approval. Verify the fingerprint above before continuing in the browser.\n", ip)
	if err != nil {
		return 0, err
	}
	l.seen[ip] = true
	return len(p), nil
}
