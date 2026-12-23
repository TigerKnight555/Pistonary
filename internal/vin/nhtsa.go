// Package vin fragt eine FIN bei der US-Verkehrsbehörde NHTSA (vPIC) ab.
package vin

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const (
	// DefaultBaseURL ist fest: die Zieladresse stammt nie aus einer Anfrage.
	DefaultBaseURL = "https://vpic.nhtsa.dot.gov"
	timeout        = 15 * time.Second
	maxResponse    = 1 << 20
)

// Error ist eine für den Benutzer bestimmte Meldung zu einer gescheiterten Abfrage.
type Error struct{ Msg string }

func (e Error) Error() string { return e.Msg }

var (
	errUnreachable = Error{"Die NHTSA ist nicht erreichbar oder antwortet nicht rechtzeitig. Bitte später erneut versuchen."}
	errBadAnswer   = Error{"Die NHTSA hat unbrauchbar geantwortet. Bitte später erneut versuchen."}
)

type Client struct {
	BaseURL string // leer = DefaultBaseURL; nur Tests setzen etwas anderes
}

var httpClient = &http.Client{
	Timeout: timeout,
	// Keine Weiterleitungen: die FIN geht nur an den festen Host.
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

// Decode liefert die nicht leeren Felder von DecodeVinValues. vin muss vorher
// geprüft sein; year 0 = unbekannt.
func (c *Client) Decode(ctx context.Context, vin string, year int64) (map[string]string, error) {
	base := c.BaseURL
	if base == "" {
		base = DefaultBaseURL
	}
	q := url.Values{"format": {"json"}}
	if year >= 1980 {
		q.Set("modelyear", strconv.FormatInt(year, 10))
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet,
		base+"/api/vehicles/DecodeVinValues/"+url.PathEscape(vin)+"?"+q.Encode(), nil)
	if err != nil {
		return nil, err
	}
	res, err := httpClient.Do(req)
	if err != nil {
		return nil, errUnreachable
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, Error{"Die NHTSA meldet einen Fehler (HTTP " + strconv.Itoa(res.StatusCode) + "). Bitte später erneut versuchen."}
	}
	body, err := io.ReadAll(io.LimitReader(res.Body, maxResponse+1))
	if err != nil {
		if errors.Is(err, context.Canceled) {
			return nil, err
		}
		return nil, errUnreachable
	}
	if len(body) > maxResponse {
		return nil, errBadAnswer
	}
	var answer struct {
		Results []map[string]any
	}
	if json.Unmarshal(body, &answer) != nil || len(answer.Results) == 0 {
		return nil, errBadAnswer
	}
	out := map[string]string{}
	for k, v := range answer.Results[0] {
		s, ok := v.(string)
		if s = strings.TrimSpace(s); ok && s != "" && s != "Not Applicable" {
			out[k] = s
		}
	}
	if len(out) == 0 {
		return nil, errBadAnswer
	}
	return out, nil
}
