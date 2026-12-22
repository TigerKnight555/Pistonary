// Package logbook verwaltet Ereignisse (Reparatur, Umbau, Unfall …) und sonstige
// Kosten eines Fahrzeugs. Wartungen laufen über maint, Tankungen über fuel.
package logbook

import (
	"math"
	"slices"
	"strings"
	"time"

	"github.com/TigerKnight555/Pistonary/internal/apperr"
)

// EventTypes sind die gültigen Ereignisarten; die Bezeichnungen stehen im Frontend.
var EventTypes = []string{"repair", "modification", "inspection", "tire_change", "maintenance", "brake_service",
	"engine_oil", "oil_filter", "spark_plugs", "filter_change", "accident", "other"}

// EventInput sind die vom Benutzer änderbaren Felder eines Ereignisses.
type EventInput struct {
	Title       string   `json:"title"`
	Type        string   `json:"type"`
	Date        string   `json:"date"` // JJJJ-MM-TT
	MileageKm   *float64 `json:"mileageKm"`
	CostCents   *int64   `json:"costCents"`
	Description string   `json:"description"`
	Notes       string   `json:"notes"`
}

type Event struct {
	ID    int64 `json:"id"`
	CarID int64 `json:"carId"`
	EventInput
	CreatedAt string `json:"createdAt"`
}

// ExpenseInput sind die vom Benutzer änderbaren Felder sonstiger Kosten.
type ExpenseInput struct {
	Date        string `json:"date"` // JJJJ-MM-TT
	Description string `json:"description"`
	Category    string `json:"category"`
	AmountCents *int64 `json:"amountCents"` // Pflicht
	Notes       string `json:"notes"`
}

type Expense struct {
	ID    int64 `json:"id"`
	CarID int64 `json:"carId"`
	ExpenseInput
	CreatedAt string `json:"createdAt"`
}

// Normalize trimmt Texte und prüft alle Felder.
func (in *EventInput) Normalize() error {
	in.Title, in.Type = strings.TrimSpace(in.Title), strings.TrimSpace(in.Type)
	in.Description, in.Notes = strings.TrimSpace(in.Description), strings.TrimSpace(in.Notes)
	switch {
	case in.Title == "":
		return apperr.Invalid("Bitte einen Titel angeben.")
	case tooLong(in.Title, 200):
		return apperr.Invalid("Der Titel darf höchstens 200 Zeichen lang sein.")
	case !slices.Contains(EventTypes, in.Type):
		return apperr.Invalid("Unbekannter Ereignistyp.")
	case in.MileageKm != nil && (*in.MileageKm < 0 || math.IsNaN(*in.MileageKm) || math.IsInf(*in.MileageKm, 0)):
		return apperr.Invalid("Der Kilometerstand darf nicht negativ sein.")
	case in.CostCents != nil && *in.CostCents < 0:
		return apperr.Invalid("Die Kosten dürfen nicht negativ sein.")
	case tooLong(in.Description, 2000):
		return apperr.Invalid("Die Beschreibung darf höchstens 2000 Zeichen lang sein.")
	case tooLong(in.Notes, 2000):
		return apperr.Invalid("Die Notiz darf höchstens 2000 Zeichen lang sein.")
	}
	return checkDate(&in.Date)
}

// Normalize trimmt Texte und prüft alle Felder.
func (in *ExpenseInput) Normalize() error {
	in.Description, in.Category = strings.TrimSpace(in.Description), strings.TrimSpace(in.Category)
	in.Notes = strings.TrimSpace(in.Notes)
	switch {
	case in.Description == "":
		return apperr.Invalid("Bitte eine Beschreibung angeben.")
	case tooLong(in.Description, 200):
		return apperr.Invalid("Die Beschreibung darf höchstens 200 Zeichen lang sein.")
	case tooLong(in.Category, 100):
		return apperr.Invalid("Die Kategorie darf höchstens 100 Zeichen lang sein.")
	case in.AmountCents == nil:
		return apperr.Invalid("Bitte einen Betrag angeben.")
	case *in.AmountCents < 0:
		return apperr.Invalid("Der Betrag darf nicht negativ sein.")
	case tooLong(in.Notes, 2000):
		return apperr.Invalid("Die Notiz darf höchstens 2000 Zeichen lang sein.")
	}
	return checkDate(&in.Date)
}

func tooLong(s string, n int) bool { return len([]rune(s)) > n }

func checkDate(d *string) error {
	*d = strings.TrimSpace(*d)
	if _, err := time.Parse(time.DateOnly, *d); err != nil {
		return apperr.Invalid("Das Datum muss im Format JJJJ-MM-TT angegeben werden.")
	}
	return nil
}
