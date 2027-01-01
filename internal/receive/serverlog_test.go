package receive

import (
	"strings"
	"testing"
)

func TestCertificateRetries(t *testing.T) {
	var out strings.Builder
	logger := serverLogger(&out)
	const retry = "http: TLS handshake error from %s:%d: remote error: tls: unknown certificate"
	for port := 38880; port <= 38894; port += 2 {
		logger.Printf(retry, "192.168.1.39", port)
	}
	logger.Printf(retry, "192.168.1.40", 38880)
	const other = "http: TLS handshake error from 192.168.1.39:38896: unexpected EOF"
	logger.Println(other)
	logger.Println("another server error")
	got := out.String()
	if strings.Count(got, "certificate approval") != 2 || !strings.Contains(got, "192.168.1.39 is waiting") || !strings.Contains(got, "192.168.1.40 is waiting") || strings.Contains(got, "unknown certificate") || !strings.HasSuffix(got, other+"\nanother server error\n") {
		t.Fatal(got)
	}
}
