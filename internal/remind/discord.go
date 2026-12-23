package remind

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/TigerKnight555/Pistonary/internal/apperr"
)

const (
	timeout    = 15 * time.Second
	maxLen     = 2000 // Zeichen je Discord-Nachricht
	maxInline  = 10 * time.Second
	maxBackoff = time.Hour
)

var (
	hosts = []string{"discord.com", "discordapp.com", "ptb.discord.com", "canary.discord.com",
		"ptb.discordapp.com", "canary.discordapp.com"}
	webhookPath = regexp.MustCompile(`^/api/webhooks/[0-9]{1,30}/[A-Za-z0-9_-]{10,200}$`)

	errURL = apperr.Invalid("Das ist keine Discord-Webhook-Adresse (https://discord.com/api/webhooks/…).")
)

// CheckWebhook lässt nur echte Discord-Webhooks zu: Der Server ruft die Adresse
// selbst auf, sie darf darum nirgendwo anders hinzeigen.
func CheckWebhook(raw string) (string, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || len(raw) > 500 || u.Scheme != "https" || u.User != nil || u.Port() != "" ||
		!slices.Contains(hosts, u.Host) || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" ||
		u.RawPath != "" || !webhookPath.MatchString(u.Path) {
		return "", errURL
	}
	return "https://" + u.Host + u.Path, nil
}

var httpClient = &http.Client{
	Timeout:       timeout,
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

// Fehler des Versands. Sie nennen nie die Adresse.
var (
	errGone     = errors.New("Discord kennt den Webhook nicht (mehr). Bitte eine neue Adresse eintragen.")
	errNetwork  = errors.New("Discord ist nicht erreichbar.")
	errRejected = errors.New("Discord hat die Nachricht abgelehnt.")
	errDenied   = errors.New("Discord verweigert die Nachricht gerade.")
)

type rateLimited struct{ after time.Duration }

func (rateLimited) Error() string { return "Discord bremst gerade. Bitte später erneut versuchen." }

type sender struct {
	base  string // nur Tests: ersetzt https://<Discord>
	sleep func(context.Context, time.Duration) error
}

func wait(ctx context.Context, d time.Duration) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(d):
		return nil
	}
}

// send schickt eine Nachricht. Bei einer kurzen Bremse wird einmal gewartet.
func (s *sender) send(ctx context.Context, webhook, content string) error {
	err := s.post(ctx, webhook, content)
	var rl rateLimited
	if errors.As(err, &rl) && rl.after <= maxInline {
		if werr := s.sleep(ctx, rl.after); werr != nil {
			return errNetwork
		}
		err = s.post(ctx, webhook, content)
	}
	return err
}

func (s *sender) post(ctx context.Context, webhook, content string) error {
	// Gespeicherte Adressen werden erneut geprüft (z. B. aus einer Sicherung).
	target, err := CheckWebhook(webhook)
	if err != nil {
		return errGone
	}
	if s.base != "" {
		u, _ := url.Parse(target)
		target = s.base + u.Path
	}
	body, err := json.Marshal(map[string]any{
		"content":          content,
		"allowed_mentions": map[string]any{"parse": []string{}},
		"flags":            4, // keine Link-Vorschau
	})
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, target, bytes.NewReader(body))
	if err != nil {
		return errNetwork
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := httpClient.Do(req)
	if err != nil {
		return errNetwork // err enthielte die Adresse
	}
	defer res.Body.Close()
	answer, _ := io.ReadAll(io.LimitReader(res.Body, 4096))
	switch {
	case res.StatusCode >= 200 && res.StatusCode < 300:
		return nil
	case res.StatusCode == http.StatusUnauthorized, res.StatusCode == http.StatusNotFound:
		return errGone
	case res.StatusCode == http.StatusForbidden:
		return errDenied // kann vorübergehen: später erneut
	case res.StatusCode == http.StatusTooManyRequests:
		return rateLimited{retryAfter(res.Header.Get("Retry-After"), answer)}
	case res.StatusCode >= 500:
		return errNetwork
	}
	return errRejected
}

func retryAfter(header string, body []byte) time.Duration {
	var v struct {
		RetryAfter float64 `json:"retry_after"`
	}
	seconds := 0.0
	if json.Unmarshal(body, &v) == nil {
		seconds = v.RetryAfter
	}
	if seconds <= 0 {
		seconds, _ = strconv.ParseFloat(header, 64)
	}
	if !(seconds > 0) {
		seconds = 60
	}
	return time.Duration(min(seconds, maxBackoff.Seconds()) * float64(time.Second))
}

var markdown = strings.NewReplacer(
	`\`, `\\`, "*", `\*`, "_", `\_`, "~", `\~`, "`", "\\`", "|", `\|`, ">", `\>`, "#", `\#`,
	"-", `\-`, "[", `\[`, "]", `\]`, "(", `\(`, ")", `\)`, ":", `\:`,
	// Ein unsichtbares Zeichen bricht Erwähnungen auf.
	"@", "@\u200b", "<", "<\u200b",
)

// escape macht Texte von Benutzern harmlos: kein Markdown, keine Erwähnungen,
// keine Zeilenumbrüche.
func escape(s string) string { return markdown.Replace(strings.Join(strings.Fields(s), " ")) }

// clip kürzt auf höchstens n Zeichen.
func clip(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	return string([]rune(s)[:n-1]) + "…"
}
