// Package garage verwaltet Reifensätze, Ausstattung und Wertangaben. Montierter
// Satz, Laufleistung, Alter und Warnungen werden berechnet, nie gespeichert.
package garage

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/TigerKnight555/Pistonary/internal/apperr"
	"github.com/TigerKnight555/Pistonary/internal/dates"
	"github.com/TigerKnight555/Pistonary/internal/maint"
)

// TireInput sind die änderbaren Felder eines Reifensatzes.
type TireInput struct {
	Name      string   `json:"name"`
	Season    string   `json:"season"`
	Size      string   `json:"size"`
	Brand     string   `json:"brand"`
	DOT       string   `json:"dot"` // WWJJ oder leer
	TreadMM   *float64 `json:"treadMm"`
	TreadDate *string  `json:"treadDate"`
	Storage   string   `json:"storage"`
	KmBefore  *float64 `json:"kmBefore"`
	Notes     string   `json:"notes"`
}

type Warning struct {
	Level string `json:"level"` // soon oder overdue
	Text  string `json:"text"`
}

type TireSet struct {
	ID    int64 `json:"id"`
	CarID int64 `json:"carId"`
	TireInput
	Mounted bool    `json:"mounted"`
	Km      float64 `json:"km"`
	// KmIncomplete: bei einem Wechsel fehlt der km-Stand, gefahren wurde mehr.
	KmIncomplete bool      `json:"kmIncomplete"`
	AgeYears     *float64  `json:"ageYears"` // seit Herstellung laut DOT
	Warnings     []Warning `json:"warnings"`
}

type TireOverview struct {
	Sets        []TireSet `json:"sets"`
	MountedID   *int64    `json:"mountedId"`
	SuggestedID *int64    `json:"suggestedId"` // beim nächsten Wechsel zu montieren
}

func tooLong(max int, values ...string) bool {
	return slices.ContainsFunc(values, func(s string) bool { return len([]rune(s)) > max })
}

func badNumber(p *float64, max float64) bool {
	return p != nil && !(*p >= 0 && *p <= max)
}

func (in *TireInput) normalize(today string) error {
	for _, s := range []*string{&in.Name, &in.Size, &in.Brand, &in.DOT, &in.Storage, &in.Notes} {
		*s = strings.TrimSpace(*s)
	}
	if in.TreadDate != nil && *in.TreadDate == "" {
		in.TreadDate = nil
	}
	switch {
	case in.Name == "":
		return apperr.Invalid("Bitte eine Bezeichnung angeben.")
	case tooLong(100, in.Name, in.Size, in.Brand, in.Storage) || tooLong(2000, in.Notes):
		return apperr.Invalid("Eine Angabe ist zu lang.")
	case in.Season != maint.SeasonSummer && in.Season != maint.SeasonWinter && in.Season != maint.SeasonAllSeason:
		return apperr.Invalid("Unbekannte Reifensaison.")
	case badNumber(in.TreadMM, 30):
		return apperr.Invalid("Die Profiltiefe muss zwischen 0 und 30 mm liegen.")
	case badNumber(in.KmBefore, 10_000_000):
		return apperr.Invalid("Die bisherige Laufleistung darf nicht negativ sein.")
	}
	if in.DOT != "" {
		made, ok := dotDate(in.DOT)
		if !ok || made.Format(time.DateOnly) > today {
			return apperr.Invalid("DOT bitte als vier Ziffern aus Woche und Jahr angeben, z. B. 2319.")
		}
	}
	if in.TreadDate != nil {
		return dates.Check("Das Messdatum", *in.TreadDate, dates.NextYear)
	}
	return nil
}

// dotDate ist der Beginn der Herstellwoche aus WWJJ (ab 2000).
func dotDate(dot string) (time.Time, bool) {
	if len(dot) != 4 || strings.Trim(dot, "0123456789") != "" {
		return time.Time{}, false
	}
	week, _ := strconv.Atoi(dot[:2])
	year, _ := strconv.Atoi(dot[2:])
	if week < 1 || week > 53 {
		return time.Time{}, false
	}
	return time.Date(2000+year, 1, 1+(week-1)*7, 0, 0, 0, 0, time.UTC), true
}

func german(v float64) string {
	return strings.Replace(strconv.FormatFloat(math.Round(v*10)/10, 'f', -1, 64), ".", ",", 1)
}

// warnings prüft Alter und Profil. Das Alter zählt ab Herstellung, nicht ab Kauf.
func warnings(t TireInput, age *float64) []Warning {
	out := []Warning{}
	add := func(level, format string, a ...any) { out = append(out, Warning{level, fmt.Sprintf(format, a...)}) }
	if age != nil {
		text := "Reifen sind laut DOT %s Jahre alt (ab Herstellung)"
		switch a := *age; {
		case a >= 10:
			add("overdue", text+", bitte ersetzen", german(a))
		case a >= 8:
			add("overdue", text+", Austausch empfohlen", german(a))
		case a >= 6:
			add("soon", text+", Gummi wird hart", german(a))
		}
	}
	if t.TreadMM != nil {
		least := 4.0
		if t.Season == maint.SeasonSummer {
			least = 3
		}
		switch mm := *t.TreadMM; {
		case mm < 1.6:
			add("overdue", "Profil %s mm, unter dem gesetzlichen Minimum von 1,6 mm (in Deutschland unzulässig)", german(mm))
		case mm < least:
			add("soon", "Profil %s mm, empfohlen sind mindestens %s mm", german(mm), german(least))
		}
	}
	return out
}

type change struct {
	visitID int64
	date    string
	km      *float64
	setID   *int64
	season  string
}

// tireChanges liefert die Reifenwechsel, älteste zuerst.
func tireChanges(visits []maint.Visit) []change {
	var out []change
	for _, v := range visits {
		for _, it := range v.Items {
			if it.TypeKey != maint.KeyTireChange {
				continue
			}
			c := change{visitID: v.ID, date: v.Date, km: v.MileageKm, setID: it.TireSetID.ID}
			if it.TireSeason != nil {
				c.season = *it.TireSeason
			}
			out = append(out, c)
		}
	}
	slices.SortStableFunc(out, func(a, b change) int {
		if c := cmp.Compare(a.date, b.date); c != 0 {
			return c
		}
		if a.km != nil && b.km != nil {
			if c := cmp.Compare(*a.km, *b.km); c != 0 {
				return c
			}
		}
		return cmp.Compare(a.visitID, b.visitID)
	})
	return out
}

// Derive ergänzt die berechneten Angaben. currentKm ist der aktuelle km-Stand,
// today das heutige Datum.
func Derive(sets []TireSet, visits []maint.Visit, currentKm float64, today string) TireOverview {
	out := TireOverview{Sets: sets}
	changes := tireChanges(visits)
	// Montiert ist der Satz des letzten Wechsels; ohne Zuordnung ist er unbekannt.
	var mounted *int64
	lastSeason := ""
	if len(changes) > 0 {
		last := changes[len(changes)-1]
		mounted, lastSeason = last.setID, last.season
	}
	now, _ := time.Parse(time.DateOnly, today)
	for i := range sets {
		t := &sets[i]
		t.Mounted = mounted != nil && *mounted == t.ID
		if t.KmBefore != nil {
			t.Km = *t.KmBefore
		}
		for n, c := range changes {
			if c.setID == nil || *c.setID != t.ID {
				continue
			}
			end := &currentKm
			if n+1 < len(changes) {
				end = changes[n+1].km
			}
			if c.km == nil || end == nil {
				t.KmIncomplete = true
				continue
			}
			t.Km += max(0, *end-*c.km)
		}
		if made, ok := dotDate(t.DOT); ok {
			age := max(0, now.Sub(made).Hours()/24/365.25)
			t.AgeYears = &age
		}
		t.Warnings = warnings(t.TireInput, t.AgeYears)
		if t.Mounted {
			out.MountedID = &t.ID
		}
	}
	out.SuggestedID = suggest(sets, lastSeason, now.Month())
	return out
}

// suggest wählt den nächsten Satz: nach Winter den Sommersatz und umgekehrt,
// sonst nach Jahreszeit; nie den montierten.
func suggest(sets []TireSet, lastSeason string, month time.Month) *int64 {
	want := maint.SeasonSummer
	switch {
	case lastSeason == maint.SeasonSummer:
		want = maint.SeasonWinter
	case lastSeason != maint.SeasonWinter && (month >= time.September || month <= time.February):
		want = maint.SeasonWinter
	}
	var other *int64
	for i := range sets {
		if sets[i].Mounted {
			continue
		}
		if sets[i].Season == want {
			return &sets[i].ID
		}
		if other == nil {
			other = &sets[i].ID
		}
	}
	return other
}
