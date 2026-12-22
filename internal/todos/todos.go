// Package todos verwaltet Vormerkungen: anstehende, noch nicht erledigte Arbeiten.
// Erledigt wird eine Vormerkung über den Werkstatttermin (maint.VisitInput.TodoID).
package todos

import (
	"strings"
	"time"

	"github.com/TigerKnight555/Pistonary/internal/apperr"
)

// Input sind die vom Benutzer änderbaren Felder.
type Input struct {
	Title  string  `json:"title"`
	TypeID *int64  `json:"typeId"`
	Until  *string `json:"until"` // JJJJ-MM-TT
	Notes  string  `json:"notes"`
}

type Todo struct {
	ID    int64 `json:"id"`
	CarID int64 `json:"carId"`
	Input
	TypeLabel string `json:"typeLabel"` // leer ohne Zuordnung
	CreatedAt string `json:"createdAt"`
}

// Normalize trimmt Texte und prüft alle Felder.
func (in *Input) Normalize() error {
	in.Title, in.Notes = strings.TrimSpace(in.Title), strings.TrimSpace(in.Notes)
	if in.TypeID != nil && *in.TypeID == 0 {
		in.TypeID = nil
	}
	if in.Until != nil && strings.TrimSpace(*in.Until) == "" {
		in.Until = nil
	}
	switch {
	case in.Title == "":
		return apperr.Invalid("Bitte beschreiben, was ansteht.")
	case len([]rune(in.Title)) > 200:
		return apperr.Invalid("Die Beschreibung darf höchstens 200 Zeichen lang sein.")
	case len([]rune(in.Notes)) > 2000:
		return apperr.Invalid("Die Notiz darf höchstens 2000 Zeichen lang sein.")
	}
	if in.Until != nil {
		if _, err := time.Parse(time.DateOnly, *in.Until); err != nil {
			return apperr.Invalid("Das Datum muss im Format JJJJ-MM-TT angegeben werden.")
		}
	}
	return nil
}
