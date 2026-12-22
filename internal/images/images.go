// Package images prüft und verkleinert hochgeladene Bilder (reine Verarbeitung,
// ohne Dateien und Datenbank).
package images

import (
	"bytes"
	"image"
	"image/jpeg"
	"image/png"
	"sync"

	"github.com/TigerKnight555/Pistonary/internal/apperr"
)

const (
	MaxWidth  = 1600
	MaxHeight = 1200

	maxPixels = 24_000_000
	// maxDecodeBytes begrenzt den Speicher, den das Dekodieren braucht. Der
	// Container hat 128 MB; progressive JPEGs und PNGs brauchen je Pixel ein
	// Vielfaches eines normalen Fotos.
	maxDecodeBytes = 80 << 20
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
	mu.Lock()
	defer mu.Unlock()

	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || (format != "jpeg" && format != "png") {
		if format == "" && !looksSupported(data) {
			return nil, errFormat
		}
		return nil, errBroken
	}
	pixels := int64(cfg.Width) * int64(cfg.Height)
	if pixels <= 0 {
		return nil, errBroken
	}
	if cfg.Width > maxPixels || cfg.Height > maxPixels || pixels > maxPixels {
		return nil, errPixels
	}

	orientation := 1
	var need int64
	var decode = png.Decode
	if format == "jpeg" {
		info := scanJPEG(data)
		orientation = info.orientation
		need = info.decodeBytes(pixels)
		decode = jpeg.Decode
	} else {
		need = pngDecodeBytes(data, cfg.ColorModel, pixels)
	}
	if need > maxDecodeBytes {
		return nil, errPixels
	}
	src, err := decode(bytes.NewReader(data))
	if err != nil {
		return nil, errBroken
	}

	w, h := src.Bounds().Dx(), src.Bounds().Dy()
	swapped := orientation >= 5 // 90°-Drehungen vertauschen Breite und Höhe
	if swapped {
		w, h = h, w
	}
	w, h = fit(w, h)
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

func looksSupported(data []byte) bool {
	return bytes.HasPrefix(data, []byte{0xff, 0xd8}) || bytes.HasPrefix(data, []byte("\x89PNG\r\n\x1a\n"))
}

// fit verkleinert auf höchstens MaxWidth × MaxHeight, ohne zu vergrößern.
func fit(w, h int) (int, int) {
	if w <= MaxWidth && h <= MaxHeight {
		return w, h
	}
	if w*MaxHeight >= h*MaxWidth { // breiter als 4:3
		return MaxWidth, max(1, (h*MaxWidth+w/2)/w)
	}
	return max(1, (w*MaxHeight+h/2)/h), MaxHeight
}
