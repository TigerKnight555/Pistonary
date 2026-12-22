package images

import (
	"image"
	"image/color"
)

// rowReader schreibt eine Quellzeile als RGB (auf Weiß gelegt) nach dst.
type rowReader func(y int, dst []uint8)

// scale mittelt je Zielpixel die überdeckte Quellfläche (mit Bruchteilen am
// Rand). Die Quelle wird zeilenweise gelesen, daher braucht das Verkleinern
// neben dem Ergebnis kaum Speicher. dw/dh dürfen die Quelle nicht übersteigen.
func scale(src image.Image, dw, dh int) *image.RGBA {
	sw, sh := src.Bounds().Dx(), src.Bounds().Dy()
	read := reader(src)
	out := image.NewRGBA(image.Rect(0, 0, dw, dh))

	row := make([]uint8, 3*sw)
	line := make([]uint64, 3*dw) // eine Quellzeile, waagerecht zusammengefasst
	acc := make([]uint64, 3*dw)  // senkrecht gewichtete Summe der Zielzeile
	total := uint64(sw) * uint64(sh)
	dy := 0
	// Koordinaten in Einheiten, in denen ein Quellpixel dw (bzw. dh) und ein
	// Zielpixel sw (bzw. sh) breit ist: alle Gewichte sind ganzzahlig.
	for y := range sh {
		read(y, row)
		clear(line)
		dx, room := 0, sw
		for x := range sw {
			for left := dw; left > 0; {
				n := min(left, room)
				for c := range 3 {
					line[3*dx+c] += uint64(row[3*x+c]) * uint64(n)
				}
				left -= n
				if room -= n; room == 0 {
					dx, room = dx+1, sw
				}
			}
		}
		top, bottom := y*dh, (y+1)*dh
		for top < bottom {
			end := (dy + 1) * sh
			n := uint64(min(bottom, end) - top)
			for i := range acc {
				acc[i] += line[i] * n
			}
			top += int(n)
			if top == end {
				p := out.Pix[dy*out.Stride:]
				for x := range dw {
					for c := range 3 {
						p[4*x+c] = uint8((acc[3*x+c] + total/2) / total)
					}
					p[4*x+3] = 0xff
				}
				clear(acc)
				dy++
			}
		}
	}
	return out
}

// reader liefert für die üblichen Bildtypen einen schnellen Zeilenleser.
func reader(src image.Image) rowReader {
	b := src.Bounds()
	w := b.Dx()
	switch m := src.(type) {
	case *image.YCbCr:
		return func(y int, dst []uint8) {
			for x := range w {
				yi, ci := m.YOffset(b.Min.X+x, b.Min.Y+y), m.COffset(b.Min.X+x, b.Min.Y+y)
				dst[3*x], dst[3*x+1], dst[3*x+2] = color.YCbCrToRGB(m.Y[yi], m.Cb[ci], m.Cr[ci])
			}
		}
	case *image.Gray:
		return func(y int, dst []uint8) {
			for x := range w {
				v := m.GrayAt(b.Min.X+x, b.Min.Y+y).Y
				dst[3*x], dst[3*x+1], dst[3*x+2] = v, v, v
			}
		}
	case *image.RGBA: // vormultipliziert: fehlende Deckung mit Weiß auffüllen
		return func(y int, dst []uint8) {
			for x := range w {
				c := m.RGBAAt(b.Min.X+x, b.Min.Y+y)
				white := 255 - c.A
				dst[3*x], dst[3*x+1], dst[3*x+2] = c.R+white, c.G+white, c.B+white
			}
		}
	// Die übrigen Typen ebenfalls ohne m.At: das belegt je Bildpunkt Speicher.
	case *image.NRGBA:
		return onWhite(w, b.Min, func(x, y int) color.RGBA64 { return rgba64(m.NRGBAAt(x, y).RGBA()) })
	case *image.Gray16:
		return onWhite(w, b.Min, func(x, y int) color.RGBA64 { return rgba64(m.Gray16At(x, y).RGBA()) })
	case *image.CMYK:
		return onWhite(w, b.Min, func(x, y int) color.RGBA64 { return rgba64(m.CMYKAt(x, y).RGBA()) })
	case *image.Paletted:
		palette := make([]color.RGBA64, 256)
		for i, c := range m.Palette[:min(len(m.Palette), 256)] {
			palette[i] = rgba64(c.RGBA())
		}
		return onWhite(w, b.Min, func(x, y int) color.RGBA64 { return palette[m.ColorIndexAt(x, y)] })
	case image.RGBA64Image: // 16-Bit-Typen
		return onWhite(w, b.Min, m.RGBA64At)
	default:
		return onWhite(w, b.Min, func(x, y int) color.RGBA64 { return rgba64(src.At(x, y).RGBA()) })
	}
}

func rgba64(r, g, b, a uint32) color.RGBA64 {
	return color.RGBA64{R: uint16(r), G: uint16(g), B: uint16(b), A: uint16(a)}
}

// onWhite legt vormultiplizierte Farben auf Weiß.
func onWhite(w int, origin image.Point, at func(x, y int) color.RGBA64) rowReader {
	return func(y int, dst []uint8) {
		for x := range w {
			c := at(origin.X+x, origin.Y+y)
			white := 0xffff - uint32(c.A)
			dst[3*x], dst[3*x+1], dst[3*x+2] = uint8((uint32(c.R)+white)>>8), uint8((uint32(c.G)+white)>>8), uint8((uint32(c.B)+white)>>8)
		}
	}
}

// orient dreht und spiegelt nach dem EXIF-Wert 1–8.
func orient(src *image.RGBA, o int) *image.RGBA {
	if o < 2 || o > 8 {
		return src
	}
	w, h := src.Rect.Dx(), src.Rect.Dy()
	dw, dh := w, h
	if o >= 5 {
		dw, dh = h, w
	}
	out := image.NewRGBA(image.Rect(0, 0, dw, dh))
	for y := range dh {
		for x := range dw {
			var sx, sy int
			switch o {
			case 2: // gespiegelt
				sx, sy = w-1-x, y
			case 3: // 180°
				sx, sy = w-1-x, h-1-y
			case 4: // senkrecht gespiegelt
				sx, sy = x, h-1-y
			case 5: // transponiert
				sx, sy = y, x
			case 6: // 90° im Uhrzeigersinn
				sx, sy = y, h-1-x
			case 7: // transversal
				sx, sy = w-1-y, h-1-x
			case 8: // 90° gegen den Uhrzeigersinn
				sx, sy = w-1-y, x
			}
			copy(out.Pix[y*out.Stride+4*x:][:4], src.Pix[sy*src.Stride+4*sx:][:4])
		}
	}
	return out
}
