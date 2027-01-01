package main

import (
	"bufio"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"embed"
	"encoding/hex"
	"flag"
	"fmt"
	"io"
	"log"
	"math/big"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/skip2/go-qrcode"
)

//go:embed index.html
var page []byte

//go:embed commit-mono.woff2
var monoFont []byte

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

//go:embed LICENSE THIRD_PARTY_LICENSES
var licenses embed.FS

func main() {
	if len(os.Args) == 2 && os.Args[1] == "--licenses" {
		for _, name := range []string{"LICENSE", "THIRD_PARTY_LICENSES"} {
			data, _ := licenses.ReadFile(name)
			fmt.Println(string(data))
		}
		return
	}
	log.SetFlags(0)
	home, err := os.UserHomeDir()
	if err != nil {
		log.Fatal(err)
	}
	if len(os.Args) == 2 && os.Args[1] == "update" {
		if err := update(home); err != nil {
			log.Fatal(err)
		}
		return
	}
	agent := flag.Bool("agent", false, "one batch with JSON events and approval on stdin")
	install := flag.Bool("install-skill", false, "install the embedded skill in ~/.agents/skills/recv")
	showVersion := flag.Bool("version", false, "print version")
	port := flag.Int("p", 8000, "TCP port")
	dir := flag.String("d", filepath.Join(home, "Downloads", "recv"), "destination directory")
	bind := flag.String("bind", "", "local private IPv4 address (auto-detect by default)")
	flag.IntVar(port, "port", *port, "TCP port")
	flag.StringVar(dir, "dir", *dir, "destination directory")
	once := flag.Bool("once", false, "exit after one successful batch")
	idle := flag.Duration("timeout", 15*time.Minute, "idle lifetime, e.g. 10m (0 disables)")
	maxSize := flag.String("max-size", "1T", "maximum batch bytes or size with K/M/G/T suffix")
	check := flag.Bool("doctor", false, "check local connectivity and storage")
	noQR := flag.Bool("no-qr", false, "hide QR code")
	simple := flag.Bool("simple", false, "approve with y instead of a code")
	silent := flag.Bool("no-notify", false, "disable desktop notifications")
	flag.Usage = func() {
		fmt.Fprintln(os.Stderr, "Usage: recv [options] [directory]\n       recv update  (install the latest release)")
		flag.PrintDefaults()
	}
	// Allow flags on either side of the destination.
	var dirs []string
	for args := os.Args[1:]; len(args) > 0; {
		flag.CommandLine.Parse(args)
		if flag.NArg() == 0 {
			break
		}
		consumed := len(args) - flag.NArg()
		if consumed > 0 && args[consumed-1] == "--" {
			dirs = append(dirs, flag.Args()...)
			break
		}
		dirs = append(dirs, flag.Arg(0))
		args = flag.Args()[1:]
	}
	flag.Visit(func(f *flag.Flag) {
		if f.Name == "dir" || f.Name == "d" {
			dirs = append(dirs, *dir)
		}
	})
	if len(dirs) == 1 {
		*dir = dirs[0]
	}
	limit, err := parseLimit(*maxSize)
	if err != nil {
		log.Fatal(err)
	}
	if len(dirs) > 1 || *idle < 0 || *port < 0 || *port > 65535 {
		flag.Usage()
		os.Exit(2)
	}
	if *showVersion {
		fmt.Println("recv", version)
		return
	}
	if *install {
		if err := installSkill(home); err != nil {
			log.Fatal(err)
		}
		fmt.Println("Installed recv skill in ~/.agents/skills/recv")
		return
	}
	var stream *events
	var out io.Writer = os.Stdout
	if *agent {
		if *simple || *check {
			log.Fatal("--agent cannot be combined with --simple or --doctor")
		}
		stream = &events{out: os.Stdout}
		*once = true
		*silent = true
		out = io.Discard
	}
	network, err := localAddress(*bind)
	if err != nil {
		log.Fatal(err)
	}
	dest, err := filepath.Abs(*dir)
	if err != nil {
		log.Fatal(err)
	}
	if err = os.MkdirAll(dest, 0700); err != nil {
		log.Fatal(err)
	}
	info, err := os.Stat(dest)
	if err != nil || !info.IsDir() {
		log.Fatal("Invalid destination directory")
	}
	if *check {
		if !doctor(network, dest, *port) {
			os.Exit(1)
		}
		return
	}
	cleanup(dest)
	cert, fingerprint, err := certificate(network.IP)
	if err != nil {
		log.Fatal(err)
	}
	listener, err := net.ListenTCP("tcp4", &net.TCPAddr{IP: network.IP, Port: *port})
	if err != nil {
		log.Fatal(err)
	}
	prefix := "/" + token() + "/"
	host := listener.Addr().String()
	if *port == 443 {
		host = network.IP.String()
	}
	url := "https://" + host + prefix
	title := "recv"
	stdout, _ := os.Stdout.Stat()
	interactive := stdout != nil && stdout.Mode()&os.ModeCharDevice != 0 && os.Getenv("TERM") != "dumb"
	if interactive && os.Getenv("NO_COLOR") == "" {
		title = "\033[1;36m" + title + "\033[0m"
	}
	var qr *qrcode.QRCode
	if !*noQR {
		qr, err = qrcode.New(url, qrcode.Medium)
		if err != nil {
			log.Fatal(err)
		}
	}
	if *agent {
		interactive = false
		path := ""
		if qr != nil {
			path, err = qrImage(qr)
			if err != nil {
				log.Fatal(err)
			}
			defer os.Remove(filepath.Dir(path))
			defer os.Remove(path)
		}
		stream.emit("ready", map[string]any{
			"url": url, "qr_path": path, "fingerprint_sha256": fingerprint,
			"directory": dest, "interface": interfaceName(network),
			"max_bytes": limit, "version": version,
		})
	} else {
		fmt.Printf("\n%s\n  Network     %s (%s)\n  Save to     %s\n  Security    HTTPS · Manual approval\n  Batch cap   %s\n", title, host, interfaceName(network), dest, human(limit))
		if *idle > 0 {
			fmt.Printf("  Idle exit   %s\n", *idle)
		}
		fmt.Printf("\n  %s\n\n", url)
		if qr != nil {
			fmt.Print("\033[97;40m", qr.ToSmallString(false), "\033[0m")
		}
		fmt.Printf("Verify the temporary certificate before continuing.\nSHA-256  %s\n\nWaiting for files. Press Ctrl+C to stop.\n", fingerprint)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	receiver := &receiver{
		events: stream, dir: dest, out: out, interactive: interactive,
		timeout: 5 * time.Minute, limit: limit, simple: *simple, notifications: !*silent,
		session: session{last: time.Now()}, once: *once, stop: stop,
	}
	if *idle > 0 {
		go receiver.watchIdle(ctx, *idle, stop)
	}
	go func() {
		scanner := bufio.NewScanner(os.Stdin)
		for scanner.Scan() {
			receiver.session.decide(strings.TrimSpace(scanner.Text()))
		}
		stop()
	}()

	// One approved batch is one sequential request. HTTP/1.1 lets the
	// handler read straight from TLS without HTTP/2 stream flow control.
	var protocols http.Protocols
	protocols.SetHTTP1(true)
	server := &http.Server{
		Protocols:         &protocols,
		ErrorLog:          serverLogger(os.Stderr),
		ReadHeaderTimeout: 5 * time.Second,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    16384,
		TLSConfig:         &tls.Config{Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS13},
		BaseContext:       func(net.Listener) context.Context { return ctx },
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if !network.Contains(net.ParseIP(peer(r))) || r.Host != host {
				http.NotFound(w, r)
				return
			}
			if r.URL.Path == strings.TrimSuffix(prefix, "/") {
				http.Redirect(w, r, prefix, http.StatusTemporaryRedirect)
				return
			}
			if !strings.HasPrefix(r.URL.Path, prefix) {
				http.NotFound(w, r)
				return
			}
			r.URL.Path = strings.TrimPrefix(r.URL.Path, prefix)
			if r.Method == "GET" && r.URL.Path == "" {
				stream.emit("connected", map[string]any{"ip": peer(r)})
			}
			receiver.ServeHTTP(w, r)
		}),
	}
	done := make(chan struct{})
	go func() {
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		server.Shutdown(shutdown)
		close(done)
	}()
	if err := server.ServeTLS(listener, "", ""); err != http.ErrServerClosed {
		log.Fatal(err)
	}
	<-done
	stream.emit("stopped", nil)
}
