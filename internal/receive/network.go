package receive

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"fmt"
	"math/big"
	"net"
	"strings"
	"time"
)

func localAddress(bind string) (*net.IPNet, error) {
	interfaces, err := net.Interfaces()
	if err != nil {
		return nil, err
	}
	var best *net.IPNet
	for _, iface := range interfaces {
		if iface.Flags&net.FlagUp == 0 {
			continue
		}
		addrs, _ := iface.Addrs()
		for _, addr := range addrs {
			n, ok := addr.(*net.IPNet)
			if !ok || n.IP.To4() == nil {
				continue
			}
			if bind != "" && n.IP.String() != bind {
				continue
			}
			if !n.IP.IsPrivate() && !n.IP.IsLoopback() {
				continue
			}
			if bind != "" {
				return n, nil
			}
			if n.IP.IsLoopback() || strings.HasPrefix(iface.Name, "docker") || strings.HasPrefix(iface.Name, "br-") {
				continue
			}
			if best == nil {
				best = n
			}
			if strings.HasPrefix(iface.Name, "wl") || strings.HasPrefix(iface.Name, "en") {
				return n, nil
			}
		}
	}
	if best == nil {
		return nil, fmt.Errorf("choose a local private IPv4 address with --bind")
	}
	return best, nil
}

func certificate(ip net.IP) (tls.Certificate, string, error) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return tls.Certificate{}, "", err
	}
	now := time.Now()
	cert := &x509.Certificate{
		SerialNumber: big.NewInt(now.UnixNano()),
		IPAddresses:  []net.IP{ip},
		NotBefore:    now.Add(-5 * time.Minute),
		NotAfter:     now.Add(24 * time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	der, err := x509.CreateCertificate(rand.Reader, cert, cert, &key.PublicKey, key)
	if err != nil {
		return tls.Certificate{}, "", err
	}
	sum := sha256.Sum256(der)
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}, fmt.Sprintf("% X", sum), nil
}

func token() string {
	var b [16]byte
	rand.Read(b[:])
	return hex.EncodeToString(b[:])
}
