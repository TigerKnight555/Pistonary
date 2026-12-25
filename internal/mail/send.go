// Package mail verschickt einzelne E-Mails über ein vom Admin eingetragenes Postfach.
package mail

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"mime"
	"mime/quotedprintable"
	"net"
	"net/mail"
	"net/smtp"
	"net/textproto"
	"strconv"
	"strings"
	"time"
)

const timeout = 25 * time.Second

// config ist das Postfach. Verschlüsselt wird immer: bei TLS von Anfang an
// (üblich: Port 465), sonst mit STARTTLS (üblich: Port 587).
type config struct {
	Host     string `json:"host"`
	Port     int    `json:"port"`
	TLS      bool   `json:"tls"`
	Username string `json:"username"` // leer = ohne Anmeldung
	Password string `json:"password"`
	From     string `json:"from"`
}

// sendError ist eine Meldung für den Admin, ohne Zugangsdaten.
type sendError struct{ text string }

func (e sendError) Error() string { return e.text }

// failure ergänzt die Antwort des Mailservers, sofern es eine gab.
func failure(text string, err error) error {
	var reply *textproto.Error
	if errors.As(err, &reply) {
		msg := []rune(strings.Join(strings.Fields(reply.Msg), " "))
		if len(msg) > 200 {
			msg = msg[:200]
		}
		text += fmt.Sprintf(" Antwort: %d %s", reply.Code, string(msg))
	}
	return sendError{text}
}

func tlsFailure(err error) error {
	var unknown x509.UnknownAuthorityError
	var host x509.HostnameError
	var invalid x509.CertificateInvalidError
	if errors.As(err, &unknown) || errors.As(err, &host) || errors.As(err, &invalid) {
		return sendError{"Das Zertifikat des Mailservers ist ungültig oder gehört zu einem anderen Namen."}
	}
	return failure("Die verschlüsselte Verbindung kam nicht zustande. Passen Port und Verschlüsselung zusammen?", err)
}

// loginAuth ist AUTH LOGIN; manche Anbieter kennen PLAIN nicht.
type loginAuth struct{ user, password string }

func (a loginAuth) Start(s *smtp.ServerInfo) (string, []byte, error) {
	if !s.TLS {
		return "", nil, errors.New("unverschlüsselt")
	}
	return "LOGIN", nil, nil
}

func (a loginAuth) Next(from []byte, more bool) ([]byte, error) {
	if !more {
		return nil, nil
	}
	switch strings.ToLower(strings.TrimSuffix(strings.TrimSpace(string(from)), ":")) {
	case "username", "user name":
		return []byte(a.user), nil
	case "password":
		return []byte(a.password), nil
	}
	return nil, errors.New("unerwartete Frage des Mailservers")
}

func authFor(c config, offered string) (smtp.Auth, error) {
	kinds := strings.Fields(strings.ToUpper(offered))
	for _, k := range kinds {
		if k == "PLAIN" {
			return smtp.PlainAuth("", c.Username, c.Password, c.Host), nil
		}
	}
	for _, k := range kinds {
		if k == "LOGIN" {
			return loginAuth{c.Username, c.Password}, nil
		}
	}
	return nil, sendError{"Der Mailserver erlaubt keine Anmeldung mit Passwort."}
}

// message baut eine reine Textnachricht. to und from sind geprüfte Adressen.
func message(from, to, subject, body string, now time.Time) []byte {
	var b bytes.Buffer
	domain := from[strings.LastIndex(from, "@")+1:]
	for _, h := range [][2]string{
		{"From", (&mail.Address{Name: "Pistonary", Address: from}).String()},
		{"To", (&mail.Address{Address: to}).String()},
		{"Subject", mime.QEncoding.Encode("utf-8", subject)},
		{"Date", now.Format(time.RFC1123Z)},
		{"Message-ID", "<" + rand.Text() + "@" + domain + ">"},
		{"Auto-Submitted", "auto-generated"},
		{"MIME-Version", "1.0"},
		{"Content-Type", "text/plain; charset=utf-8"},
		{"Content-Transfer-Encoding", "quoted-printable"},
	} {
		b.WriteString(h[0] + ": " + h[1] + "\r\n")
	}
	b.WriteString("\r\n")
	w := quotedprintable.NewWriter(&b)
	w.Write([]byte(strings.ReplaceAll(body, "\n", "\r\n")))
	w.Close()
	return b.Bytes()
}

// plainAddress liefert die reine Adresse; Namen und Zeilenumbrüche fallen durch.
func plainAddress(s string) (string, bool) {
	a, err := mail.ParseAddress(s)
	if err != nil || a.Name != "" || a.Address != s || strings.ContainsAny(s, "\r\n<> ") {
		return "", false
	}
	return a.Address, true
}

func send(ctx context.Context, c config, roots *x509.CertPool, to, subject, body string, now time.Time) error {
	to, ok := plainAddress(to)
	if !ok {
		return sendError{"Die E-Mail-Adresse des Empfängers ist ungültig."}
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	conn, err := (&net.Dialer{Timeout: 10 * time.Second}).DialContext(ctx, "tcp", net.JoinHostPort(c.Host, strconv.Itoa(c.Port)))
	if err != nil {
		return sendError{"Der Mailserver ist nicht erreichbar. Stimmen Adresse und Port?"}
	}
	defer conn.Close()
	deadline, _ := ctx.Deadline()
	conn.SetDeadline(deadline)
	conf := &tls.Config{ServerName: c.Host, RootCAs: roots, MinVersion: tls.VersionTLS12}
	if c.TLS {
		secure := tls.Client(conn, conf)
		if err := secure.HandshakeContext(ctx); err != nil {
			return tlsFailure(err)
		}
		conn = secure
	}
	cl, err := smtp.NewClient(conn, c.Host)
	if err != nil {
		return failure("Der Mailserver antwortet nicht wie erwartet. Passen Port und Verschlüsselung zusammen?", err)
	}
	defer cl.Close()
	if !c.TLS {
		if ok, _ := cl.Extension("STARTTLS"); !ok {
			return sendError{"Der Mailserver bietet auf diesem Port keine Verschlüsselung an."}
		}
		if err := cl.StartTLS(conf); err != nil {
			return tlsFailure(err)
		}
	}
	if c.Username != "" {
		_, offered := cl.Extension("AUTH")
		a, err := authFor(c, offered)
		if err != nil {
			return err
		}
		if err := cl.Auth(a); err != nil {
			return failure("Die Anmeldung am Mailserver ist fehlgeschlagen. Manche Anbieter verlangen ein App-Passwort.", err)
		}
	}
	if err := cl.Mail(c.From); err != nil {
		return failure("Der Mailserver lehnt den Absender ab.", err)
	}
	if err := cl.Rcpt(to); err != nil {
		return failure("Der Mailserver lehnt den Empfänger ab.", err)
	}
	w, err := cl.Data()
	if err == nil {
		if _, err = w.Write(message(c.From, to, subject, body, now)); err == nil {
			err = w.Close()
		}
	}
	if err != nil {
		return failure("Der Mailserver hat die Nachricht nicht angenommen.", err)
	}
	cl.Quit() // angenommen ist sie schon
	return nil
}
