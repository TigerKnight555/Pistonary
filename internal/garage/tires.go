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
	Kind  string `json:"kind"`  // dot oder tread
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
	// LastChangeDate: für Termine davor wird nichts vorgeschlagen.
	LastChangeDate *string `json:"lastChangeDate"`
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
		if !pre2000(in.DOT) && (!ok || made.Format(time.DateOnly) > today) {
			return apperr.Invalid("DOT bitte als vier Ziffern aus Woche und Jahr angeben, z. B. 2319.")
		}
	}
	if in.TreadDate != nil {
		return dates.Check("Das Messdatum", *in.TreadDate, dates.NextYear)
	}
	return nil
}

// pre2000: dreistellige DOT (WWJ) gab es bis 1999; das Jahrzehnt ist nicht erkennbar.
func pre2000(dot string) bool {
	if len(dot) != 3 || strings.Trim(dot, "0123456789") != "" {
		return false
	}
	week, _ := strconv.Atoi(dot[:2])
	return week >= 1 && week <= 53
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
	kind := "dot"
	add := func(level, format string, a ...any) {
		out = append(out, Warning{kind, level, fmt.Sprintf(format, a...)})
	}
	if pre2000(t.DOT) {
		add("overdue", "Reifen laut DOT %s von vor 2000, bitte ersetzen", t.DOT)
	}
	if age != nil {
		text := "Reifen sind laut DOT %s Jahre alt (ab Herstellung)"
		a := *age
		shown := german(math.Floor(a*10) / 10)
		switch {
		case a >= 10:
			add("overdue", text+", bitte ersetzen", shown)
		case a >= 8:
			add("overdue", text+", Austausch empfohlen", shown)
		case a >= 6:
			add("soon", text+", Gummi wird hart", shown)
		}
	}
	kind = "tread"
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

// compareChange ordnet nach Datum, dann km-Stand, dann Termin.
func compareChange(a, b change) int {
	if c := cmp.Compare(a.date, b.date); c != 0 {
		return c
	}
	if a.km != nil && b.km != nil {
		if c := cmp.Compare(*a.km, *b.km); c != 0 {
			return c
		}
	}
	return cmp.Compare(a.visitID, b.visitID)
}

// tireEvents liefert die Positionen der Art key bis heute, älteste zuerst.
func tireEvents(visits []maint.Visit, key, today string) []change {
	var out []change
	for _, v := range visits {
		if v.Date > today {
			continue
		}
		for _, it := range v.Items {
			if it.TypeKey != key {
				continue
			}
			c := change{visitID: v.ID, date: v.Date, km: v.MileageKm, setID: it.TireSetID.ID}
			if it.TireSeason != nil {
				c.season = *it.TireSeason
			}
			out = append(out, c)
		}
	}
	slices.SortStableFunc(out, compareChange)
	return out
}

// mileage zählt die Laufleistung des Satzes. Ab seinem letzten Ersatz beginnt die
// Zählung neu: die km davor und frühere Abschnitte gehören zu den alten Reifen.
func mileage(t *TireSet, changes, replaced []change, currentKm float64) {
	var reset *change
	for i := range replaced {
		if id := replaced[i].setID; id != nil && *id == t.ID {
			reset = &replaced[i]
		}
	}
	if reset == nil && t.KmBefore != nil {
		t.Km = *t.KmBefore
	}
	for n, c := range changes {
		if c.setID == nil || *c.setID != t.ID {
			continue
		}
		start, end := c.km, &currentKm
		if n+1 < len(changes) {
			end = changes[n+1].km
		}
		if reset != nil && compareChange(c, *reset) < 0 {
			if n+1 < len(changes) && compareChange(changes[n+1], *reset) <= 0 {
				continue
			}
			start = reset.km
		}
		if start == nil || end == nil {
			t.KmIncomplete = true
			continue
		}
		t.Km += max(0, *end-*start)
	}
}

// Derive ergänzt die berechneten Angaben. currentKm ist der aktuelle km-Stand,
// today das heutige Datum.
func Derive(sets []TireSet, visits []maint.Visit, currentKm float64, today string) TireOverview {
	out := TireOverview{Sets: sets}
	changes := tireEvents(visits, maint.KeyTireChange, today)
	replaced := tireEvents(visits, maint.KeyTireReplacement, today)
	// Montiert ist der Satz des letzten Wechsels; ohne Zuordnung ist er unbekannt.
	var mounted *int64
	lastSeason := ""
	if len(changes) > 0 {
		last := changes[len(changes)-1]
		mounted, lastSeason = last.setID, last.season
		out.LastChangeDate = &last.date
	}
	now, _ := time.Parse(time.DateOnly, today)
	for i := range sets {
		t := &sets[i]
		t.Mounted = mounted != nil && *mounted == t.ID
		mileage(t, changes, replaced, currentKm)
		if made, ok := dotDate(t.DOT); ok {
			age := max(0, now.Sub(made).Hours()/24/365.25)
			t.AgeYears = &age
		}
		t.Warnings = warnings(t.TireInput, t.AgeYears)
		if t.Mounted {
			out.MountedID = &t.ID
			lastSeason = cmp.Or(lastSeason, t.Season)
		}
	}
	out.SuggestedID = suggest(sets, lastSeason, now.Month())
	return out
}

// suggest wählt den nächsten Satz: nach Winter den Sommersatz und umgekehrt,
// sonst nach Jahreszeit; nie den montierten. Ohne Satz dieser Saison höchstens
// einen Ganzjahressatz: ein falscher Vorschlag würde die Saison des Termins setzen.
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
		if other == nil && sets[i].Season == maint.SeasonAllSeason {
			other = &sets[i].ID
		}
	}
	return other
}
