package selfupdate

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"sync"
	"time"
)

type Release struct {
	Tag         string `json:"tag"`
	Name        string `json:"name"`
	Notes       string `json:"notes"`
	URL         string `json:"url"`
	PublishedAt string `json:"publishedAt"`
}

// Status ist das, was die Seite „System" anzeigt.
type Status struct {
	Current   string   `json:"current"`
	Latest    *Release `json:"latest"`
	Newer     bool     `json:"newer"`
	CheckedAt string   `json:"checkedAt,omitempty"`
	Error     string   `json:"error,omitempty"`
	Enabled   bool     `json:"enabled"`           // Host-Watcher eingerichtet
	Pending   string   `json:"pending,omitempty"` // angeforderter Tag
}

type Checker struct {
	Repo    string
	Token   string
	Current string
	APIBase string
	HTTP    *http.Client
	Now     func() time.Time

	mu        sync.Mutex
	latest    *Release
	checkedAt time.Time
	lastErr   string
}

func NewChecker(repo, token, current string) *Checker {
	return &Checker{
		Repo: repo, Token: token, Current: current,
		APIBase: "https://api.github.com",
		HTTP:    &http.Client{Timeout: 30 * time.Second},
		Now:     time.Now,
	}
}

type ghRelease struct {
	TagName     string `json:"tag_name"`
	Name        string `json:"name"`
	Body        string `json:"body"`
	HTMLURL     string `json:"html_url"`
	PublishedAt string `json:"published_at"`
	Draft       bool   `json:"draft"`
	Prerelease  bool   `json:"prerelease"`
}

// Check fragt die Releases ab und merkt sich das neueste stabile.
func (c *Checker) Check(ctx context.Context) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet,
		fmt.Sprintf("%s/repos/%s/releases?per_page=30", c.APIBase, c.Repo), nil)
	if err != nil {
		return c.fail(err)
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "pistonary-selfupdate")
	if c.Token != "" {
		req.Header.Set("Authorization", "Bearer "+c.Token)
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return c.fail(fmt.Errorf("GitHub nicht erreichbar: %w", err))
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return c.fail(fmt.Errorf("GitHub antwortet mit %s", resp.Status))
	}
	var raw []ghRelease
	if err := json.NewDecoder(io.LimitReader(resp.Body, 2<<20)).Decode(&raw); err != nil {
		return c.fail(fmt.Errorf("GitHub-Antwort unlesbar: %w", err))
	}
	var best *Release
	for _, r := range raw {
		if r.Draft || r.Prerelease || !ValidTag(r.TagName) {
			continue
		}
		if best == nil || Newer(r.TagName, best.Tag) {
			best = &Release{Tag: r.TagName, Name: r.Name, Notes: r.Body, URL: r.HTMLURL, PublishedAt: r.PublishedAt}
		}
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.latest, c.checkedAt, c.lastErr = best, c.Now(), ""
	return nil
}

func (c *Checker) fail(err error) error {
	c.mu.Lock()
	c.lastErr = err.Error()
	c.mu.Unlock()
	return err
}

func (c *Checker) Status() Status {
	c.mu.Lock()
	defer c.mu.Unlock()
	s := Status{Current: c.Current, Latest: c.latest, Error: c.lastErr}
	if c.latest != nil {
		s.Newer = Newer(c.latest.Tag, c.Current)
	}
	if !c.checkedAt.IsZero() {
		s.CheckedAt = c.checkedAt.UTC().Format(time.RFC3339)
	}
	return s
}

// Run prüft sofort und dann in festem Abstand, bis ctx endet.
func (c *Checker) Run(ctx context.Context, every time.Duration) {
	for {
		if err := c.Check(ctx); err != nil && ctx.Err() == nil {
			log.Printf("Update-Prüfung: %v", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(every):
		}
	}
}
