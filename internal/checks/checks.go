// Package checks probes websites, TLS certificates and Minecraft servers.
package checks

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"syscall"
	"time"
)

const (
	KindHTTP      = "http"
	KindTLS       = "tls"
	KindMinecraft = "minecraft"
)

type Spec struct {
	Kind, Target, Expected, Keyword string
}

type Result struct {
	OK          bool
	Latency     time.Duration
	Error       string
	CertExpires time.Time
	Info        any
}

type Checker struct {
	// Roots overrides the system trust store; used in tests.
	Roots *x509.CertPool
}

func (c *Checker) Run(ctx context.Context, s Spec) Result {
	var r Result
	var err error
	switch s.Kind {
	case KindHTTP:
		err = c.http(ctx, s, &r)
	case KindTLS:
		err = c.tls(ctx, s.Target, &r)
	case KindMinecraft:
		err = minecraft(ctx, s.Target, &r)
	default:
		err = errors.New("unknown check type")
	}
	r.OK = err == nil
	if err != nil {
		r.Error = Explain(err)
	}
	return r
}

func (c *Checker) http(ctx context.Context, s Spec, r *Result) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.Target, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "NodePulse")
	tr := &http.Transport{Proxy: http.ProxyFromEnvironment, DisableKeepAlives: true, ForceAttemptHTTP2: true, TLSClientConfig: &tls.Config{RootCAs: c.Roots}}
	defer tr.CloseIdleConnections()
	start := time.Now()
	res, err := (&http.Client{Transport: tr}).Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	r.Latency = time.Since(start)
	if res.TLS != nil && len(res.TLS.PeerCertificates) > 0 {
		r.CertExpires = res.TLS.PeerCertificates[0].NotAfter
	}
	if !StatusMatches(s.Expected, res.StatusCode) {
		return fmt.Errorf("the server returned status %d", res.StatusCode)
	}
	if s.Keyword != "" {
		body, err := io.ReadAll(io.LimitReader(res.Body, 2<<20))
		if err != nil {
			return err
		}
		if !strings.Contains(string(body), s.Keyword) {
			return fmt.Errorf("the page is missing the text “%s”", s.Keyword)
		}
	}
	return nil
}

// ParseStatus validates an expression such as "200-299,401".
func ParseStatus(expr string) ([][2]int, error) {
	var out [][2]int
	for _, part := range strings.Split(expr, ",") {
		a, b, isRange := strings.Cut(strings.TrimSpace(part), "-")
		lo, err := strconv.Atoi(strings.TrimSpace(a))
		hi := lo
		if err == nil && isRange {
			hi, err = strconv.Atoi(strings.TrimSpace(b))
		}
		if err != nil || lo < 100 || hi > 599 || lo > hi {
			return nil, errors.New("enter status codes like 200-299 or 200,401")
		}
		out = append(out, [2]int{lo, hi})
	}
	return out, nil
}

func StatusMatches(expr string, code int) bool {
	ranges, err := ParseStatus(expr)
	if err != nil {
		return code >= 200 && code < 300
	}
	for _, r := range ranges {
		if code >= r[0] && code <= r[1] {
			return true
		}
	}
	return false
}

// HostPort splits "host", "host:port", "[v6]:port" or a bare IPv6 address.
// The port is 0 when it was not given.
func HostPort(target string) (string, int, error) {
	bad := errors.New("enter the address like example.com or example.com:443")
	if target == "" || strings.ContainsAny(target, "/ \t@?#") {
		return "", 0, bad
	}
	if ip := net.ParseIP(strings.Trim(target, "[]")); ip != nil {
		return ip.String(), 0, nil
	}
	if !strings.Contains(target, ":") {
		return target, 0, nil
	}
	h, p, err := net.SplitHostPort(target)
	port, perr := strconv.Atoi(p)
	if err != nil || perr != nil || h == "" || port < 1 || port > 65535 {
		return "", 0, bad
	}
	return h, port, nil
}

func (c *Checker) tls(ctx context.Context, target string, r *Result) error {
	host, port, err := HostPort(target)
	if err != nil {
		return err
	}
	if port == 0 {
		port = 443
	}
	// The chain is verified by hand below, so the expiry date is known even
	// for a certificate that does not pass.
	d := tls.Dialer{Config: &tls.Config{ServerName: host, InsecureSkipVerify: true}}
	start := time.Now()
	conn, err := d.DialContext(ctx, "tcp", net.JoinHostPort(host, strconv.Itoa(port)))
	if err != nil {
		return err
	}
	defer conn.Close()
	r.Latency = time.Since(start)
	certs := conn.(*tls.Conn).ConnectionState().PeerCertificates
	if len(certs) == 0 {
		return errors.New("the server sent no certificate")
	}
	leaf := certs[0]
	r.CertExpires = leaf.NotAfter
	issuer := leaf.Issuer.CommonName
	if len(leaf.Issuer.Organization) > 0 {
		issuer = leaf.Issuer.Organization[0]
	}
	r.Info = map[string]any{"issuer": issuer, "names": leaf.DNSNames}
	inter := x509.NewCertPool()
	for _, x := range certs[1:] {
		inter.AddCert(x)
	}
	_, err = leaf.Verify(x509.VerifyOptions{DNSName: host, Roots: c.Roots, Intermediates: inter})
	return err
}

// Explain turns a network error into one sentence for the user. It never
// contains the requested URL, which may hold credentials.
func Explain(err error) string {
	var ue *url.Error
	if errors.As(err, &ue) {
		if ue.Timeout() {
			return "timed out"
		}
		err = ue.Err
	}
	var (
		dns     *net.DNSError
		unknown x509.UnknownAuthorityError
		host    x509.HostnameError
		invalid x509.CertificateInvalidError
		ne      net.Error
		rec     tls.RecordHeaderError
	)
	switch {
	case errors.As(err, &dns) && dns.IsNotFound:
		return "domain " + dns.Name + " does not exist"
	case errors.As(err, &ne) && ne.Timeout(), errors.Is(err, context.DeadlineExceeded):
		return "timed out"
	case errors.As(err, &dns):
		return "domain " + dns.Name + " could not be resolved"
	case errors.Is(err, syscall.ECONNREFUSED):
		return "the server refused the connection"
	case errors.Is(err, syscall.ECONNRESET), errors.Is(err, io.EOF), errors.Is(err, io.ErrUnexpectedEOF):
		return "the server closed the connection early"
	case errors.Is(err, syscall.EHOSTUNREACH), errors.Is(err, syscall.ENETUNREACH):
		return "the server is unreachable on the network"
	case errors.As(err, &invalid) && invalid.Reason == x509.Expired:
		return "the certificate has expired or is not valid yet"
	case errors.As(err, &host):
		return "the certificate is not valid for this domain"
	case errors.As(err, &unknown), errors.As(err, &invalid):
		return "the certificate was not issued by a trusted authority"
	case errors.As(err, &rec):
		return "this port is not serving HTTPS"
	}
	return err.Error()
}
