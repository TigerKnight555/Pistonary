// Package selfupdate prüft GitHub auf neue Pistonary-Releases und stößt das
// Update über eine Signaldatei für den Host-Watcher an (Muster wie MSM).
package selfupdate

import (
	"regexp"
	"strconv"
)

// Nur exakte Release-Tags: der Wert landet auf dem Host in git-Befehlen.
var tagRe = regexp.MustCompile(`^v(0|[1-9][0-9]{0,5})\.(0|[1-9][0-9]{0,5})\.(0|[1-9][0-9]{0,5})$`)

func ValidTag(tag string) bool { return tagRe.MatchString(tag) }

func parse(tag string) ([3]int, bool) {
	m := tagRe.FindStringSubmatch(tag)
	if m == nil {
		return [3]int{}, false
	}
	var v [3]int
	for i := range v {
		v[i], _ = strconv.Atoi(m[i+1])
	}
	return v, true
}

// Newer meldet, ob candidate eine höhere Release-Version als current ist.
// Eine Nicht-Release-Version (z. B. "dev") gilt als älter als jedes Release.
func Newer(candidate, current string) bool {
	c, ok := parse(candidate)
	if !ok {
		return false
	}
	cur, ok := parse(current)
	if !ok {
		return true
	}
	for i := range c {
		if c[i] != cur[i] {
			return c[i] > cur[i]
		}
	}
	return false
}
