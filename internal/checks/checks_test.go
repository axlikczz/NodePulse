package checks

import (
	"bufio"
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func run(t *testing.T, c *Checker, s Spec) Result {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	return c.Run(ctx, s)
}

func TestHTTP(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/401":
			w.WriteHeader(401)
		case "/slow":
			time.Sleep(3 * time.Second)
		case "/go":
			http.Redirect(w, r, "/", 302)
		default:
			io.WriteString(w, "vše běží")
		}
	}))
	defer srv.Close()
	for _, tc := range []struct{ path, expected, keyword, err string }{
		{"/", "200-299", "", ""},
		{"/go", "200-299", "běží", ""},
		{"/", "200-299", "chybí", "the page is missing the text"},
		{"/401", "200-299", "", "the server returned status 401"},
		{"/401", "200, 401", "", ""},
		{"/slow", "200-299", "", "timed out"},
	} {
		r := run(t, &Checker{}, Spec{KindHTTP, srv.URL + tc.path, tc.expected, tc.keyword})
		if r.OK != (tc.err == "") || !strings.Contains(r.Error, tc.err) {
			t.Errorf("%+v: %+v", tc, r)
		}
	}
	srv.Close()
	if r := run(t, &Checker{}, Spec{KindHTTP, srv.URL, "", ""}); r.Error != "the server refused the connection" {
		t.Error(r.Error)
	}
}

func cert(t *testing.T, name string, notAfter time.Time) (tls.Certificate, *x509.CertPool) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tpl := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: name, Organization: []string{"Test CA"}}, NotBefore: time.Now().Add(-48 * time.Hour), NotAfter: notAfter, DNSNames: []string{name}, IsCA: true, BasicConstraintsValid: true}
	der, err := x509.CreateCertificate(rand.Reader, tpl, tpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	x, _ := x509.ParseCertificate(der)
	pool := x509.NewCertPool()
	pool.AddCert(x)
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}, pool
}

func TestTLS(t *testing.T) {
	for _, tc := range []struct {
		name, dns string
		after     time.Duration
		trust     bool
		err       string
	}{
		{"valid", "localhost", 72 * time.Hour, true, ""},
		{"untrusted", "localhost", 72 * time.Hour, false, "the certificate was not issued by a trusted authority"},
		{"expired", "localhost", -time.Hour, true, "the certificate has expired"},
		{"wrong host", "example.com", 72 * time.Hour, true, "the certificate is not valid for this domain"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			after := time.Now().Add(tc.after).Truncate(time.Second)
			crt, pool := cert(t, tc.dns, after)
			ln, err := tls.Listen("tcp", "127.0.0.1:0", &tls.Config{Certificates: []tls.Certificate{crt}})
			if err != nil {
				t.Fatal(err)
			}
			defer ln.Close()
			go func() {
				for {
					c, err := ln.Accept()
					if err != nil {
						return
					}
					go func() { _ = c.(*tls.Conn).Handshake(); time.Sleep(50 * time.Millisecond); c.Close() }()
				}
			}()
			if !tc.trust {
				pool = x509.NewCertPool()
			}
			_, port, _ := net.SplitHostPort(ln.Addr().String())
			r := run(t, &Checker{Roots: pool}, Spec{Kind: KindTLS, Target: "localhost:" + port})
			if r.OK != (tc.err == "") || !strings.Contains(r.Error, tc.err) {
				t.Fatalf("%+v", r)
			}
			if !r.CertExpires.Equal(after) {
				t.Fatalf("expiry must be known even for invalid certificates: %v", r.CertExpires)
			}
		})
	}
}

func slp(t *testing.T, body string) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func() {
				defer c.Close()
				br := bufio.NewReader(c)
				for range 2 { // handshake, status request
					n, err := readVarInt(br)
					if err != nil {
						return
					}
					io.CopyN(io.Discard, br, int64(n))
				}
				var p, out bytes.Buffer
				p.WriteByte(0)
				writeVarInt(&p, int32(len(body)))
				p.WriteString(body)
				writeVarInt(&out, int32(p.Len()))
				out.Write(p.Bytes())
				c.Write(out.Bytes())
			}()
		}
	}()
	return ln.Addr().String()
}

func TestMinecraft(t *testing.T) {
	for _, tc := range []struct{ body, motd string }{
		{`{"version":{"name":"1.21.4","protocol":769},"players":{"online":3,"max":20},"description":"§aVítej §lhráči"}`, "Vítej hráči"},
		{`{"version":{"name":"Paper 1.21.4"},"players":{"online":3,"max":20},"description":{"text":"A","extra":[{"text":"B","color":"red"},"C",{"extra":[{"text":"§cD"}]}]},"favicon":"` + strings.Repeat("x", 40000) + `"}`, "ABCD"},
	} {
		r := run(t, &Checker{}, Spec{Kind: KindMinecraft, Target: slp(t, tc.body)})
		if !r.OK {
			t.Fatal(r.Error)
		}
		if i := r.Info.(*MinecraftInfo); i.Online != 3 || i.Max != 20 || i.MOTD != tc.motd || !strings.Contains(i.Version, "1.21.4") {
			t.Fatalf("%+v", i)
		}
	}
	if r := run(t, &Checker{}, Spec{Kind: KindMinecraft, Target: slp(t, "není to json")}); r.OK || r.Error != errNotMinecraft.Error() {
		t.Fatalf("%+v", r)
	}
	web := httptest.NewServer(http.NotFoundHandler())
	defer web.Close()
	if r := run(t, &Checker{}, Spec{Kind: KindMinecraft, Target: strings.TrimPrefix(web.URL, "http://")}); r.OK {
		t.Fatal("a web server is not a Minecraft server")
	}
}

func TestVarInt(t *testing.T) {
	for _, v := range []int32{0, 1, 127, 128, 255, 25565, 2097151, 2147483647, -1, -2147483648} {
		var b bytes.Buffer
		writeVarInt(&b, v)
		if got, err := readVarInt(&b); err != nil || got != v || b.Len() != 0 {
			t.Errorf("%d: got %d, %v", v, got, err)
		}
	}
	if _, err := readVarInt(bytes.NewReader(bytes.Repeat([]byte{0xff}, 6))); err == nil {
		t.Error("overlong varint accepted")
	}
}

func TestHostPort(t *testing.T) {
	for in, want := range map[string]struct {
		h string
		p int
	}{"a.cz": {"a.cz", 0}, "a.cz:25566": {"a.cz", 25566}, "::1": {"::1", 0}, "[::1]:443": {"::1", 443}} {
		if h, p, err := HostPort(in); err != nil || h != want.h || p != want.p {
			t.Errorf("%s: %s %d %v", in, h, p, err)
		}
	}
	for _, in := range []string{"", "https://a.cz", "a.cz:0", "a.cz:x", "a.cz:70000", ":80", "a b"} {
		if _, _, err := HostPort(in); err == nil {
			t.Errorf("%q accepted", in)
		}
	}
}
