// Package fuel verwaltet das Tankbuch und berechnet Verbrauch, Kosten und Statistiken.
package fuel

import (
	"math"
	"strings"
	"time"

	"github.com/TigerKnight555/Pistonary/internal/apperr"
)

// Input sind die vom Benutzer änderbaren Felder einer Tankung.
type Input struct {
	Date       string  `json:"date"` // JJJJ-MM-TT
	Liters     float64 `json:"liters"`
	PriceCents int64   `json:"priceCents"`
	MileageKm  float64 `json:"mileageKm"`
	Partial    bool    `json:"partial"` // Teiltankung
	Missed     bool    `json:"missed"`  // die vorherige Tankung fehlt
	Grade      string  `json:"grade"`
	Station    string  `json:"station"`
	Notes      string  `json:"notes"`
}

type Refueling struct {
	ID    int64 `json:"id"`
	CarID int64 `json:"carId"`
	Input
}

// Normalize trimmt Texte und prüft alle Felder.
func (in *Input) Normalize() error {
	in.Date = strings.TrimSpace(in.Date)
	in.Grade = strings.TrimSpace(in.Grade)
	in.Station = strings.TrimSpace(in.Station)
	in.Notes = strings.TrimSpace(in.Notes)
	if _, err := time.Parse(time.DateOnly, in.Date); err != nil {
		return apperr.Invalid("Das Datum muss im Format JJJJ-MM-TT angegeben werden.")
	}
	switch {
	case !finite(in.Liters) || in.Liters <= 0:
		return apperr.Invalid("Die Menge muss größer als 0 sein.")
	case in.PriceCents < 0:
		return apperr.Invalid("Der Preis darf nicht negativ sein.")
	case !finite(in.MileageKm) || in.MileageKm < 0:
		return apperr.Invalid("Der Kilometerstand darf nicht negativ sein.")
	}
	return nil
}

func finite(f float64) bool { return !math.IsNaN(f) && !math.IsInf(f, 0) }
