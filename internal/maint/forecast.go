package maint

import "math"

// maxForecastDays: weiter entfernte km-Prognosen sind wertlos.
const maxForecastDays = 100 * 365

// Forecast schätzt, wann eine Art fällig wird: der frühere Termin aus
// Fälligkeitsdatum und der bei kmPerDay erreichten km-Fälligkeit.
func Forecast(st Status, kmPerDay float64, today string) *string {
	out := st.DueDate
	if st.RemainingKm != nil && kmPerDay > 0 {
		if days := math.Round(*st.RemainingKm / kmPerDay); math.Abs(days) <= maxForecastDays {
			if d := addDays(today, int(days)); out == nil || d < *out {
				out = &d
			}
		}
	}
	return out
}
