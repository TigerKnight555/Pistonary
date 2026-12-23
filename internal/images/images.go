// Package images prüft und verkleinert hochgeladene Bilder (reine Verarbeitung,
// ohne Dateien und Datenbank).
package images

import (
	"bytes"
	"image"
	"image/jpeg"
	"image/png"
	"io"
	"sync"

	"github.com/TigerKnight555/Pistonary/internal/apperr"
)

const (
	MaxWidth  = 1600
	MaxHeight = 1200
	// MaxReceipt: Belege und Typenschilder müssen lesbar bleiben.
	MaxReceipt = 2000

	maxPixels = 24_000_000
	// maxDecodeBytes begrenzt den Speicher, den das Dekodieren braucht. Der
	// Container hat 128 MB; progressive JPEGs und PNGs brauchen je Pixel ein
	// Vielfaches eines normalen Fotos.
	maxDecodeBytes = 64 << 20
	quality        = 82
)

var (
	errFormat = apperr.Invalid("Nur JPEG- und PNG-Bilder werden unterstützt.")
	errBroken = apperr.Invalid("Das Bild ist beschädigt und kann nicht gelesen werden.")
	errPixels = apperr.Invalid("Das Bild hat zu viele Bildpunkte. Bitte vorher verkleinern.")
)

// mu: Es wird immer nur ein Bild dekodiert, damit parallele Uploads den
// Speicher nicht sprengen.
var mu sync.Mutex

// Process liefert das Bild als JPEG mit höchstens MaxWidth × MaxHeight, richtig
// gedreht und ohne Metadaten (EXIF, GPS). Transparenz wird weiß.
func Process(data []byte) ([]byte, error) {
	return resize(data, MaxWidth, MaxHeight, maxDecodeBytes)
}

// ProcessReceipt verkleinert auf höchstens MaxReceipt × MaxReceipt. Das größere
// Ergebnis (samt gedrehter Kopie, je 4 Byte je Punkt) geht vom Dekodier-Budget
// ab, damit die Spitze im Speicher dieselbe bleibt.
func ProcessReceipt(data []byte) ([]byte, error) {
	const extra = 2 * 4 * (MaxReceipt*MaxReceipt - MaxWidth*MaxHeight)
	return resize(data, MaxReceipt, MaxReceipt, maxDecodeBytes-extra)
}

func resize(data []byte, maxW, maxH int, budget int64) ([]byte, error) {
	mu.Lock()
	defer mu.Unlock()

	need, head, err := inspect(data)
	if err != nil {
		return nil, err
	}
	if need > budget {
		return nil, errPixels
	}
	orientation, decode := head.orientation, head.decode
	src, err := decode(bytes.NewReader(data))
	if err != nil {
		return nil, errBroken
	}

	w, h := src.Bounds().Dx(), src.Bounds().Dy()
	swapped := orientation >= 5 // 90°-Drehungen vertauschen Breite und Höhe
	if swapped {
		w, h = h, w
	}
	w, h = fit(w, h, maxW, maxH)
	if swapped {
		w, h = h, w
	}
	out := orient(scale(src, w, h), orientation)

	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, out, &jpeg.Options{Quality: quality}); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

type header struct {
	orientation int
	decode      func(io.Reader) (image.Image, error)
}

// inspect prüft Format und Maße und schätzt nur aus den Kopfdaten, wie viel
// Speicher das Dekodieren höchstens belegt.
func inspect(data []byte) (int64, header, error) {
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || (format != "jpeg" && format != "png") {
		if format == "" && !looksSupported(data) {
			return 0, header{}, errFormat
		}
		return 0, header{}, errBroken
	}
	w, h := int64(cfg.Width), int64(cfg.Height)
	if w <= 0 || h <= 0 {
		return 0, header{}, errBroken
	}
	if w > maxPixels || h > maxPixels || w*h > maxPixels {
		return 0, header{}, errPixels
	}
	if format == "jpeg" {
		info := scanJPEG(data)
		return info.decodeBytes(data, w, h), header{info.orientation, jpeg.Decode}, nil
	}
	return pngDecodeBytes(data, w, h), header{1, png.Decode}, nil
}

func looksSupported(data []byte) bool {
	return bytes.HasPrefix(data, []byte{0xff, 0xd8}) || bytes.HasPrefix(data, []byte("\x89PNG\r\n\x1a\n"))
}

// fit verkleinert auf höchstens maxW × maxH, ohne zu vergrößern.
func fit(w, h, maxW, maxH int) (int, int) {
	if w <= maxW && h <= maxH {
		return w, h
	}
	if w*maxH >= h*maxW { // breiter als der Rahmen
		return maxW, max(1, (h*maxW+w/2)/w)
	}
	return max(1, (w*maxH+h/2)/h), maxH
}
