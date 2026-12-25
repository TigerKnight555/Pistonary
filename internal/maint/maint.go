// Package maint verwaltet Wartungsarten, Werkstatttermine und berechnet Fälligkeiten.
package maint

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/TigerKnight555/Pistonary/internal/apperr"
	"github.com/TigerKnight555/Pistonary/internal/cars"
	"github.com/TigerKnight555/Pistonary/internal/dates"
)

const (
	CustomGroup = "Eigene Wartungen"

	maxItems = 100
	maxParts = 200
)

var seasons = []string{SeasonSummer, SeasonWinter, SeasonAllSeason}

// Type ist eine Wartungsart (Standard oder eigene).
type Type struct {
	ID             int64  `json:"id"`
	Key            string `json:"key"`
	Label          string `json:"label"`
	Group          string `json:"group"`
	IntervalKm     *int64 `json:"intervalKm"`
	IntervalMonths *int64 `json:"intervalMonths"`
	Custom         bool   `json:"custom"`
	Own            bool   `json:"own"` // vom anfragenden Benutzer angelegt
}

// TypeInput sind die änderbaren Felder einer eigenen Art.
type TypeInput struct {
	Label          string `json:"label"`
	IntervalKm     *int64 `json:"intervalKm"`
	IntervalMonths *int64 `json:"intervalMonths"`
}

func (in *TypeInput) Normalize() error {
	in.Label = strings.TrimSpace(in.Label)
	if in.Label == "" || len([]rune(in.Label)) > 100 {
		return apperr.Invalid("Bitte eine Bezeichnung mit höchstens 100 Zeichen angeben.")
	}
	return checkInterval(in.IntervalKm, in.IntervalMonths)
}

func checkInterval(km, months *int64) error {
	if km != nil && (*km <= 0 || *km > 10_000_000) {
		return apperr.Invalid("Das km-Intervall muss größer als 0 sein.")
	}
	if months != nil && (*months <= 0 || *months > 1200) {
		return apperr.Invalid("Das Zeitintervall muss zwischen 1 und 1200 Monaten liegen.")
	}
	return nil
}

// SettingInput ersetzt die Einstellung einer Art für ein Fahrzeug.
type SettingInput struct {
	Tracked        *bool   `json:"tracked"`
	IntervalCustom bool    `json:"intervalCustom"`
	IntervalKm     *int64  `json:"intervalKm"`
	IntervalMonths *int64  `json:"intervalMonths"`
	Active         *bool   `json:"active"` // nil = aktiv
	Unrecorded     *string `json:"unrecorded"`
}

func (in *SettingInput) Normalize() error {
	if !in.IntervalCustom {
		in.IntervalKm, in.IntervalMonths = nil, nil
	}
	if in.Unrecorded != nil && *in.Unrecorded == "" {
		in.Unrecorded = nil
	}
	if in.Unrecorded != nil && !slices.Contains([]string{ModePurchase, ModeDue, ModeNone}, *in.Unrecorded) {
		return apperr.Invalid("Unbekannte Annahme für Wartungen ohne Eintrag.")
	}
	return checkInterval(in.IntervalKm, in.IntervalMonths)
}

// ItemInput ist eine Position eines Termins.
type ItemInput struct {
	TypeID     int64    `json:"typeId"`
	Title      string   `json:"title"` // nur "Sonstiges"
	CostCents  *int64   `json:"costCents"`
	TireSeason *string  `json:"tireSeason"`
	TireSetID  SetRef   `json:"tireSetId"` // nur Reifenwechsel und -ersatz
	OilSpec    string   `json:"oilSpec"`
	OilLiters  *float64 `json:"oilLiters"`
	OilNorm    string   `json:"oilNorm"`
	DueDate    *string  `json:"dueDate"`
	DueKm      *float64 `json:"dueKm"`
	Notes      string   `json:"notes"`
}

type Part struct {
	Name       string `json:"name"`
	PartNo     string `json:"partNo"`
	PriceCents *int64 `json:"priceCents"`
}

// VisitInput sind die änderbaren Felder eines Termins.
type VisitInput struct {
	Date        string      `json:"date"`
	MileageKm   *float64    `json:"mileageKm"`
	PerformedBy string      `json:"performedBy"` // self oder shop
	Shop        string      `json:"shop"`
	LaborCents  *int64      `json:"laborCents"`
	Invoice     string      `json:"invoice"`
	Notes       string      `json:"notes"`
	Items       []ItemInput `json:"items"`
	Parts       []Part      `json:"parts"`
	// TodoID: mit dem neuen Termin erledigte Vormerkung (nur beim Anlegen).
	TodoID *int64 `json:"todoId,omitempty"`
	// EventID: Eintrag aus „Andere Kosten“, den der neue Termin ersetzt (nur beim Anlegen).
	EventID *int64 `json:"eventId,omitempty"`
	// Key: Wiederholungsschlüssel des Clients (nur beim Anlegen).
	Key string `json:"key,omitempty"`
}

type Item struct {
	ID      int64  `json:"id"`
	TypeKey string `json:"typeKey"`
	Label   string `json:"label"`
	ItemInput
}

type Visit struct {
	ID          int64    `json:"id"`
	CarID       int64    `json:"carId"`
	Date        string   `json:"date"`
	MileageKm   *float64 `json:"mileageKm"`
	PerformedBy string   `json:"performedBy"`
	Shop        string   `json:"shop"`
	LaborCents  *int64   `json:"laborCents"`
	Invoice     string   `json:"invoice"`
	Notes       string   `json:"notes"`
	Items       []Item   `json:"items"`
	Parts       []Part   `json:"parts"`
	TotalCents  int64    `json:"totalCents"`
	// Attachments sind nur lesbar (POST /api/visits/{id}/attachments).
	Attachments []cars.Attachment `json:"attachments"`
}

func (v *Visit) sum() {
	v.TotalCents = deref(v.LaborCents)
	for _, it := range v.Items {
		v.TotalCents += deref(it.CostCents)
	}
	for _, p := range v.Parts {
		v.TotalCents += deref(p.PriceCents)
	}
}

func deref(p *int64) int64 {
	if p == nil {
		return 0
	}
	return *p
}

func negative(p *int64) bool { return p != nil && *p < 0 }

func badKm(p *float64) bool {
	return p != nil && (math.IsNaN(*p) || math.IsInf(*p, 0) || *p < 0)
}

// normalize prüft den Termin; types sind die für das Fahrzeug erlaubten Arten.
func (in *VisitInput) normalize(types map[int64]Type) error {
	in.Date = strings.TrimSpace(in.Date)
	in.Shop = strings.TrimSpace(in.Shop)
	in.Invoice = strings.TrimSpace(in.Invoice)
	in.Notes = strings.TrimSpace(in.Notes)
	if in.PerformedBy == "" {
		in.PerformedBy = "self"
	}
	if err := dates.Check("Das Datum", in.Date, dates.NextYear); err != nil {
		return err
	}
	switch {
	case badKm(in.MileageKm):
		return apperr.Invalid("Der Kilometerstand darf nicht negativ sein.")
	case in.PerformedBy != "self" && in.PerformedBy != "shop":
		return apperr.Invalid("Durchgeführt von muss „self“ oder „shop“ sein.")
	case negative(in.LaborCents):
		return apperr.Invalid("Der Arbeitslohn darf nicht negativ sein.")
	case len(in.Items) == 0:
		return apperr.Invalid("Bitte mindestens eine erledigte Wartung angeben.")
	case len(in.Items) > maxItems || len(in.Parts) > maxParts:
		return apperr.Invalid("Zu viele Positionen oder Teile.")
	}
	if in.PerformedBy == "self" {
		in.Shop, in.LaborCents = "", nil
	}
	seen := map[int64]bool{}
	for i := range in.Items {
		it := &in.Items[i]
		t, ok := types[it.TypeID]
		if !ok {
			return apperr.Invalid("Unbekannte Wartungsart.")
		}
		standard := func(key string) bool { return !t.Custom && t.Key == key }
		if !standard(KeyOther) {
			if seen[t.ID] {
				return apperr.Invalid(fmt.Sprintf("„%s“ ist doppelt angegeben.", t.Label))
			}
			seen[t.ID] = true
		}
		it.Title, it.Notes = strings.TrimSpace(it.Title), strings.TrimSpace(it.Notes)
		it.OilSpec, it.OilNorm = strings.TrimSpace(it.OilSpec), strings.TrimSpace(it.OilNorm)
		if it.TireSeason != nil && (*it.TireSeason == "" || !standard(KeyTireChange)) {
			it.TireSeason = nil
		}
		if !standard(KeyTireChange) && !standard(KeyTireReplacement) {
			it.TireSetID = SetRef{Given: true}
		}
		if !standard(KeyOilChange) {
			it.OilSpec, it.OilNorm, it.OilLiters = "", "", nil
		}
		if it.DueDate != nil && *it.DueDate == "" {
			it.DueDate = nil
		}
		if it.DueDate != nil {
			if err := dates.Check("Das Fälligkeitsdatum", *it.DueDate, dates.Due); err != nil {
				return err
			}
		}
		if standard(KeyOther) && it.Title == "" {
			return apperr.Invalid("Bitte für „Reparatur / Sonstiges“ eine Bezeichnung angeben.")
		}
		if !standard(KeyOther) {
			it.Title = ""
		}
		switch {
		case negative(it.CostCents):
			return apperr.Invalid("Kosten dürfen nicht negativ sein.")
		case it.TireSeason != nil && !slices.Contains(seasons, *it.TireSeason):
			return apperr.Invalid("Unbekannte Reifensaison.")
		case it.OilLiters != nil && (!(*it.OilLiters > 0) || math.IsInf(*it.OilLiters, 0)):
			return apperr.Invalid("Die Ölmenge muss größer als 0 sein.")
		case badKm(it.DueKm):
			return apperr.Invalid("Die km-Fälligkeit darf nicht negativ sein.")
		}
	}
	parts := []Part{}
	for _, p := range in.Parts {
		p.Name, p.PartNo = strings.TrimSpace(p.Name), strings.TrimSpace(p.PartNo)
		if negative(p.PriceCents) {
			return apperr.Invalid("Teilepreise dürfen nicht negativ sein.")
		}
		if p.Name != "" || p.PartNo != "" || p.PriceCents != nil {
			parts = append(parts, p)
		}
	}
	in.Parts = parts
	return nil
}
