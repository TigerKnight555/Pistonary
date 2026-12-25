package server

import (
	"bufio"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"fmt"
	"io"
	"mime/quotedprintable"
	"net"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/TigerKnight555/Pistonary/internal/config"
	"github.com/TigerKnight555/Pistonary/internal/mail"
	"github.com/TigerKnight555/Pistonary/internal/storage/storagetest"
)

// smtpServer ist ein nachgebauter Mailserver für example.com (Testzertifikat).
type smtpServer struct {
	cert     tls.Certificate
	implicit bool   // TLS von Anfang an
	auth     string // angebotene Verfahren
	noTLS    bool   // bietet kein STARTTLS an

	mu     sync.Mutex
	logins []string
	mails  []string
}

func (s *smtpServer) take() (logins, mails []string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	logins, mails = s.logins, s.mails
	s.logins, s.mails = nil, nil
	return
}

func (s *smtpServer) start(t *testing.T) int {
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
			go s.serve(c)
		}
	}()
	return ln.Addr().(*net.TCPAddr).Port
}

func (s *smtpServer) serve(conn net.Conn) {
	defer func() { conn.Close() }()
	conf := &tls.Config{Certificates: []tls.Certificate{s.cert}}
	secure := s.implicit
	if secure {
		conn = tls.Server(conn, conf)
	}
	r := bufio.NewReader(conn)
	say := func(f string, a ...any) { fmt.Fprintf(conn, f+"\r\n", a...) }
	line := func() string { l, _ := r.ReadString('\n'); return strings.TrimRight(l, "\r\n") }
	b64 := func(l string) string { b, _ := base64.StdEncoding.DecodeString(l); return string(b) }
	login := func(who string) {
		s.mu.Lock()
		s.logins = append(s.logins, who)
		s.mu.Unlock()
		if who == "bot:app-geheim" {
			say("235 ok")
		} else {
			say("535 5.7.8 Bad credentials")
		}
	}
	say("220 test")
	for {
		l := line()
		switch verb := strings.ToUpper(strings.SplitN(l, " ", 2)[0]); {
		case l == "":
			return
		case verb == "EHLO":
			say("250-test")
			if secure {
				say("250 AUTH %s", s.auth)
			} else if s.noTLS {
				say("250 AUTH %s", s.auth)
			} else {
				say("250 STARTTLS")
			}
		case verb == "STARTTLS":
			say("220 go")
			conn = tls.Server(conn, conf)
			r, secure = bufio.NewReader(conn), true
		case strings.HasPrefix(l, "AUTH PLAIN "):
			login(strings.ReplaceAll(strings.TrimPrefix(b64(l[11:]), "\x00"), "\x00", ":"))
		case l == "AUTH LOGIN":
			say("334 VXNlcm5hbWU6")
			u := b64(line())
			say("334 UGFzc3dvcmQ6")
			login(u + ":" + b64(line()))
		case verb == "DATA":
			say("354 go")
			var b strings.Builder
			for m := line(); m != "."; m = line() {
				b.WriteString(m + "\r\n")
			}
			s.mu.Lock()
			s.mails = append(s.mails, b.String())
			s.mu.Unlock()
			say("250 ok")
		case verb == "QUIT":
			say("221 bye")
			return
		default:
			say("250 ok")
		}
	}
}

func TestMail(t *testing.T) {
	// httptest liefert ein Zertifikat für 127.0.0.1.
	https := httptest.NewTLSServer(nil)
	defer https.Close()
	pool := x509.NewCertPool()
	pool.AddCert(https.Certificate())
	db := storagetest.Open(t)
	h := New(Deps{DB: db, Config: config.Config{AllowSignup: true, DataDir: t.TempDir()}, Mail: mail.New(db.DB, pool)})
	a := register(t, h, "a@example.org")
	b := register(t, h, "b@example.org")

	starttls := &smtpServer{cert: https.TLS.Certificates[0], auth: "PLAIN LOGIN"}
	direct := &smtpServer{cert: https.TLS.Certificates[0], auth: "LOGIN XOAUTH2", implicit: true}
	plain := &smtpServer{auth: "PLAIN", noTLS: true}
	p1, p2, p3 := starttls.start(t), direct.start(t), plain.start(t)
	in := func(over j) j {
		m := j{"host": "127.0.0.1", "port": p1, "tls": false, "username": "bot", "password": "app-geheim",
			"from": "pistonary@example.org", "confirm": "geheim123"}
		for k, v := range over {
			m[k] = v
		}
		return m
	}
	put := func(over j, want int) string {
		t.Helper()
		return expect(t, h, "PUT", "/api/system/mail", in(over), a, want)
	}
	test := func(want int) string {
		t.Helper()
		return expect(t, h, "POST", "/api/system/mail/test", j{}, a, want)
	}

	expect(t, h, "GET", "/api/system/mail", nil, b, 403)
	expect(t, h, "PUT", "/api/system/mail", in(nil), b, 403)
	test(400)
	if got := expect(t, h, "GET", "/api/auth/config", nil, nil, 200); !strings.Contains(got, `"mail":false`) {
		t.Fatal(got)
	}
	for _, bad := range []j{{"host": "böse host"}, {"host": ""}, {"port": 0}, {"from": "x"}, {"from": "a@example.org\r\nBcc: b@example.org"},
		{"from": "Name <a@example.org>"}, {"password": ""}, {"confirm": ""}, {"confirm": "falsch123"}} {
		put(bad, 400)
	}

	// STARTTLS mit PLAIN; das Passwort kommt nie zurück.
	if got := put(nil, 200); strings.Contains(got, "app-geheim") || !strings.Contains(got, `"hasPassword":true`) {
		t.Fatal(got)
	}
	test(200)
	logins, mails := starttls.take()
	if len(logins) != 1 || logins[0] != "bot:app-geheim" || len(mails) != 1 || !strings.Contains(mails[0], "To: <a@example.org>") {
		t.Fatal(logins, mails)
	}
	put(j{"password": ""}, 200)             // behalten
	put(j{"password": "", "port": p2}, 400) // nicht an einen anderen Server

	// Von Anfang an TLS, nur LOGIN.
	put(j{"port": p2, "tls": true}, 200)
	test(200)
	if logins, mails := direct.take(); len(logins) != 1 || logins[0] != "bot:app-geheim" || len(mails) != 1 {
		t.Fatal(logins, mails)
	}
	put(j{"port": p2, "tls": true, "password": "falsch"}, 200)
	if got := test(502); !strings.Contains(got, "App-Passwort") || !strings.Contains(got, "535") {
		t.Fatal(got)
	}
	if got := expect(t, h, "GET", "/api/system/mail", nil, a, 200); !strings.Contains(got, "App-Passwort") {
		t.Fatal(got)
	}
	// Ohne Verschlüsselung geht nichts hinaus.
	put(j{"port": p3}, 200)
	if got := test(502); !strings.Contains(got, "keine Verschlüsselung") {
		t.Fatal(got)
	}
	if logins, _ := plain.take(); len(logins) != 0 {
		t.Fatal("Zugangsdaten unverschlüsselt gesendet")
	}

	// Der Code kommt per E-Mail und gilt.
	put(nil, 200)
	if got := expect(t, h, "GET", "/api/auth/config", nil, nil, 200); !strings.Contains(got, `"mail":true`) {
		t.Fatal(got)
	}
	expect(t, h, "POST", "/api/auth/forgot", j{"email": "b@example.org"}, nil, 202)
	mails = nil
	for i := 0; len(mails) == 0; i++ {
		if i > 300 {
			t.Fatal("keine E-Mail")
		}
		time.Sleep(10 * time.Millisecond)
		_, mails = starttls.take()
	}
	head, body, _ := strings.Cut(mails[0], "\r\n\r\n")
	text, err := io.ReadAll(quotedprintable.NewReader(strings.NewReader(body)))
	if err != nil || !strings.Contains(head, "To: <b@example.org>") || !strings.Contains(string(text), "Zurücksetzen") {
		t.Fatal(head, string(text), err)
	}
	var code string
	for _, l := range strings.Fields(string(text)) {
		if len(l) == 8 && l == strings.ToUpper(l) {
			code = l
		}
	}
	expect(t, h, "POST", "/api/auth/reset", j{"email": "b@example.org", "code": code, "password": "neuesgeheim"}, nil, 200)
	if got := expect(t, h, "GET", "/api/system/users", nil, a, 200); strings.Contains(got, `"resetRequested":true`) {
		t.Fatal("Admin gefragt, obwohl ein Code kam")
	}
	if got := expect(t, h, "GET", "/api/export", nil, a, 200); strings.Contains(got, "app-geheim") {
		t.Fatal("Zugangsdaten im Export")
	}
	expect(t, h, "DELETE", "/api/system/mail", nil, a, 204)
	test(400)
}
