// Package cars verwaltet Fahrzeuge und die Zugriffsrechte darauf.
package cars

import (
	"encoding/json"
	"net/url"
	"slices"
	"strings"

	"github.com/TigerKnight555/Pistonary/internal/apperr"
	"github.com/TigerKnight555/Pistonary/internal/dates"
)

var (
	Fuels         = []string{"Benzin", "Diesel", "Elektro", "Hybrid", "Wasserstoff", "Erdgas"}
	Transmissions = []string{"Manuell", "Automatik", "CVT", "Doppelkupplung"}
	// UnrecordedModes: Umgang mit Wartungsarten ohne Eintrag (internal/maint).
	UnrecordedModes = []string{"purchase", "due", "none"}
)

// Input sind die vom Benutzer änderbaren Felder eines Fahrzeugs.
type Input struct {
	Manufacturer       string   `json:"manufacturer"`
	Model              string   `json:"model"`
	Year               *int64   `json:"year"`
	PowerPS            *int64   `json:"powerPs"`
	PowerUnit          string   `json:"powerUnit"`
	Fuel               string   `json:"fuel"`
	Transmission       string   `json:"transmission"`
	EngineCCM          *int64   `json:"engineCcm"`
	MileageKm          *float64 `json:"mileageKm"`
	OdoUnit            string   `json:"odoUnit"`
	Plate              string   `json:"plate"`
	Notes              string   `json:"notes"`
	TaxCents           *int64   `json:"taxCents"`
	InsuranceCents     *int64   `json:"insuranceCents"`
	PurchaseDate       *string  `json:"purchaseDate"`
	PurchasePriceCents *int64   `json:"purchasePriceCents"`
	UnrecordedDefault  string   `json:"unrecordedDefault"` // purchase, due oder none
	// nil = Schlüssel fehlt (älterer Client): der gespeicherte Wert bleibt.
	VIN        *string `json:"vin"`
	ModelCode  *string `json:"modelCode"`
	EngineCode *string `json:"engineCode"`
	ColorCode  *string `json:"colorCode"`
	ColorName  *string `json:"colorName"`
	CatalogURL *string `json:"catalogUrl"` // Link zum Originalteilekatalog, nur http(s)
}

type Car struct {
	ID      int64 `json:"id"`
	OwnerID int64 `json:"ownerId"`
	Input
	CreatedAt string `json:"createdAt"`
	// ImageVersion ist nur lesbar: wechselt mit jedem Fahrzeugbild, ohne Bild null.
	ImageVersion *string `json:"imageVersion"`
	// VinData und VinFetchedAt sind nur lesbar (POST …/vin/lookup).
	VinData      json.RawMessage `json:"vinData"`
	VinFetchedAt *string         `json:"vinFetchedAt"`
	// Nur lesbar: Rolle des anfragenden Benutzers ("owner"/"member"), Name des
	// Besitzers und (nur für ihn) die Zahl der Mitbenutzer.
	Role        string `json:"role"`
	OwnerName   string `json:"ownerName"`
	SharedCount *int   `json:"sharedCount,omitempty"`
}

// Normalize trimmt Texte, setzt Defaults und prüft alle Felder.
func (in *Input) Normalize() error {
	in.Manufacturer = strings.TrimSpace(in.Manufacturer)
	in.Model = strings.TrimSpace(in.Model)
	in.Plate = strings.TrimSpace(in.Plate)
	in.Notes = strings.TrimSpace(in.Notes)
	if in.PowerUnit == "" {
		in.PowerUnit = "PS"
	}
	if in.OdoUnit == "" {
		in.OdoUnit = "km"
	}
	if in.UnrecordedDefault == "" {
		in.UnrecordedDefault = "none"
	}
	if in.PurchaseDate != nil && strings.TrimSpace(*in.PurchaseDate) == "" {
		in.PurchaseDate = nil
	}
	for _, f := range []**string{&in.VIN, &in.ModelCode, &in.EngineCode, &in.ColorCode, &in.ColorName} {
		v := ""
		if *f != nil {
			v = strings.TrimSpace(**f)
		}
		*f = &v
		if len([]rune(v)) > 60 {
			return apperr.Invalid("Codes und Farbname dürfen höchstens 60 Zeichen lang sein.")
		}
	}
	vin, ok := NormalizeVIN(*in.VIN)
	if !ok {
		return apperr.Invalid("Die FIN darf höchstens 30 Zeichen aus Buchstaben, Ziffern und Bindestrichen enthalten.")
	}
	in.VIN = &vin
	link := ""
	if in.CatalogURL != nil {
		link = strings.TrimSpace(*in.CatalogURL)
	}
	if !validLink(link) {
		return apperr.Invalid("Der Katalog-Link muss mit https:// oder http:// beginnen (höchstens 500 Zeichen).")
	}
	in.CatalogURL = &link
	switch {
	case in.Manufacturer == "" || in.Model == "":
		return apperr.Invalid("Hersteller und Modell sind Pflichtfelder.")
	case in.Fuel != "" && !slices.Contains(Fuels, in.Fuel):
		return apperr.Invalid("Unbekannter Kraftstoff.")
	case in.Transmission != "" && !slices.Contains(Transmissions, in.Transmission):
		return apperr.Invalid("Unbekanntes Getriebe.")
	case in.PowerUnit != "PS" && in.PowerUnit != "kW":
		return apperr.Invalid("Leistungseinheit muss PS oder kW sein.")
	case in.OdoUnit != "km" && in.OdoUnit != "mi":
		return apperr.Invalid("Tacho-Einheit muss km oder mi sein.")
	case !slices.Contains(UnrecordedModes, in.UnrecordedDefault):
		return apperr.Invalid("Unbekannte Annahme für Wartungen ohne Eintrag.")
	case in.Year != nil && (*in.Year < 1885 || *in.Year > 2100):
		return apperr.Invalid("Das Baujahr ist ungültig.")
	case anyNegative(in.PowerPS, in.EngineCCM, in.TaxCents, in.InsuranceCents, in.PurchasePriceCents),
		in.MileageKm != nil && *in.MileageKm < 0:
		return apperr.Invalid("Werte dürfen nicht negativ sein.")
	}
	if in.PurchaseDate != nil {
		return dates.Check("Das Kaufdatum", *in.PurchaseDate, dates.NextYear)
	}
	return nil
}

// validLink erlaubt nur leere oder vollständige Web-Adressen: kein javascript: o. Ä.
func validLink(s string) bool {
	if s == "" {
		return true
	}
	u, err := url.Parse(s)
	return err == nil && len(s) <= 500 && (u.Scheme == "http" || u.Scheme == "https") && u.Host != ""
}

func anyNegative(vals ...*int64) bool {
	for _, v := range vals {
		if v != nil && *v < 0 {
			return true
		}
	}
	return false
}
