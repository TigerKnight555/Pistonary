package remind

import (
	"fmt"
	"unicode/utf8"

	"github.com/TigerKnight555/Pistonary/internal/due"
)

const maxMessages = 5

type message struct {
	text  string
	items []due.Entry // gelten mit dem Versand als gemeldet
}

func line(e due.Entry) string {
	state := "bald fällig"
	if e.Stage == due.StageOverdue {
		state = "überfällig"
	}
	title := escape(e.Title)
	switch e.Category {
	case due.CategoryTodo:
		title = "Vormerkung " + title
	case due.CategoryTire:
		title = "Reifen " + title
	}
	s := "• " + title + " – " + state
	if e.Detail != "" {
		s += ": " + escape(e.Detail)
	}
	return clip(s, 300)
}

// build verteilt die Einträge auf Nachrichten. first ist die Übersicht nach dem
// Einrichten.
func build(entries []due.Entry, first bool) []message {
	head := "**Pistonary: Erinnerungen**"
	if first {
		head = "**Pistonary: Erinnerungen sind eingerichtet.** Das steht gerade an:"
		if len(entries) == 0 {
			return []message{{text: "**Pistonary: Erinnerungen sind eingerichtet.** Gerade steht nichts an."}}
		}
	}
	if len(entries) == 0 {
		return nil
	}
	var out []message
	cur := message{text: head}
	car := ""
	// Platz für den Hinweis auf weggelassene Einträge.
	const room = maxLen - 100
	for i, e := range entries {
		add := "\n" + line(e)
		heading := "\n\n__" + clip(escape(e.Car), 100) + "__"
		if e.Car != car {
			add = heading + add
		}
		if utf8.RuneCountInString(cur.text)+utf8.RuneCountInString(add) > room {
			if len(out) == maxMessages-1 {
				cur.text += fmt.Sprintf("\n\n… und %d weitere. Alles steht in Pistonary.", len(entries)-i)
				cur.items = append(cur.items, entries[i:]...)
				break
			}
			out = append(out, cur)
			cur = message{text: "**Pistonary: Erinnerungen (Fortsetzung)**"}
			add = heading + "\n" + line(e)
		}
		cur.text += add
		car = e.Car
		cur.items = append(cur.items, e)
	}
	return append(out, cur)
}
