package feed

import (
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/TigerKnight555/Pistonary/internal/due"
)

const maxEvents = 500

// escape nach RFC 5545 für TEXT-Werte; Steuerzeichen fallen weg.
func escape(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	var b strings.Builder
	for _, r := range s {
		switch {
		case r == '\\' || r == ';' || r == ',':
			b.WriteByte('\\')
			b.WriteRune(r)
		case r == '\n' || r == '\r':
			b.WriteString(`\n`)
		case r < 0x20 || r == 0x7f:
			b.WriteByte(' ')
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

// fold bricht nach höchstens 75 Oktetten um, ohne ein Zeichen zu teilen.
func fold(b *strings.Builder, line string) {
	limit := 75
	for len(line) > limit {
		cut := limit
		for cut > 0 && !utf8.RuneStart(line[cut]) {
			cut--
		}
		b.WriteString(line[:cut])
		b.WriteString("\r\n ")
		line = line[cut:]
		limit = 74 // das Leerzeichen zählt mit
	}
	b.WriteString(line)
	b.WriteString("\r\n")
}

// render baut den Kalender aus den Einträgen mit Termin.
func render(entries []due.Entry, now time.Time) string {
	var b strings.Builder
	add := func(line string) { fold(&b, line) }
	add("BEGIN:VCALENDAR")
	add("VERSION:2.0")
	add("PRODID:-//Pistonary//Pistonary//DE")
	add("CALSCALE:GREGORIAN")
	add("METHOD:PUBLISH")
	add("X-WR-CALNAME:Pistonary")
	add("REFRESH-INTERVAL;VALUE=DURATION:PT12H")
	add("X-PUBLISHED-TTL:PT12H")
	stamp := now.UTC().Format("20060102T150405Z")
	n := 0
	for _, e := range entries {
		day, err := time.Parse(time.DateOnly, e.Date)
		if err != nil || n >= maxEvents {
			continue
		}
		n++
		title := e.Title
		if e.Category == due.CategoryMaint {
			title += " fällig"
		}
		title += " – " + e.Car
		if e.Estimated {
			title += " (geschätzt)"
		}
		// Nur Buchstaben, Ziffern und Bindestrich: der Anlagezeitpunkt im
		// Schlüssel enthält Leerzeichen und Doppelpunkte.
		uid := strings.NewReplacer(" ", "", ":", "").Replace(e.Key)
		add("BEGIN:VEVENT")
		add("UID:" + uid + "@pistonary")
		add("DTSTAMP:" + stamp)
		add("DTSTART;VALUE=DATE:" + day.Format("20060102"))
		add("DTEND;VALUE=DATE:" + day.AddDate(0, 0, 1).Format("20060102"))
		add("SUMMARY:" + escape(title))
		if e.Estimated {
			add("DESCRIPTION:" + escape("Aus der Fahrleistung geschätzter Termin ("+strconv.Itoa(day.Year())+"), er kann sich verschieben."))
		}
		add("TRANSP:TRANSPARENT")
		add("END:VEVENT")
	}
	add("END:VCALENDAR")
	return b.String()
}
