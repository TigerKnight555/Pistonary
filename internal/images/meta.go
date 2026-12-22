package images

import (
	"encoding/binary"
	"image/color"
)

// Kopfdaten werden selbst gelesen. Die Eingabe ist nicht vertrauenswürdig:
// jeder Zugriff ist längengeprüft, Unverständliches wird übergangen.

type jpegInfo struct {
	orientation int
	progressive bool
	components  int
	sampling    float64 // Abtastwerte je Bildpunkt über alle Komponenten
}

// decodeBytes schätzt den Speicherbedarf von jpeg.Decode.
func (i jpegInfo) decodeBytes(pixels int64) int64 {
	s := i.sampling
	if s == 0 {
		s = 3
	}
	n := float64(pixels) * s
	if i.progressive {
		n *= 5 // zusätzlich je Abtastwert ein int32-Koeffizient
	}
	if i.components == 4 {
		n += float64(pixels) * 4 // CMYK wird in ein weiteres Bild umgerechnet
	}
	return int64(n)
}

func scanJPEG(data []byte) jpegInfo {
	info := jpegInfo{orientation: 1}
	for i := 2; i+1 < len(data); {
		if data[i] != 0xff { // wie image/jpeg: Fremdbytes überlesen
			i++
			continue
		}
		marker := data[i+1]
		switch {
		case marker == 0xff: // Füllbyte
			i++
			continue
		case marker == 0x00 || marker == 0x01 || (marker >= 0xd0 && marker <= 0xd8):
			i += 2
			continue
		case marker == 0xd9 || marker == 0xda: // Bilddaten: Kopf ist zu Ende
			return info
		}
		if i+4 > len(data) {
			break
		}
		n := int(binary.BigEndian.Uint16(data[i+2:]))
		if n < 2 || i+2+n > len(data) {
			break
		}
		seg := data[i+4 : i+2+n]
		switch {
		case marker == 0xe1 && len(seg) >= 6 && string(seg[:6]) == "Exif\x00\x00":
			if o := exifOrientation(seg[6:]); o != 0 {
				info.orientation = o
			}
		case marker >= 0xc0 && marker <= 0xc2:
			info.progressive = marker == 0xc2
			info.components, info.sampling = frameSampling(seg)
		}
		i += 2 + n
	}
	return info
}

// frameSampling liest aus dem SOF-Segment die Unterabtastung.
func frameSampling(seg []byte) (int, float64) {
	if len(seg) < 6 {
		return 0, 0
	}
	n := int(seg[5])
	if n < 1 || n > 4 || len(seg) < 6+3*n {
		return 0, 0
	}
	sum, hmax, vmax := 0, 0, 0
	for c := range n {
		h, v := int(seg[7+3*c]>>4), int(seg[7+3*c]&0x0f)
		sum += h * v
		hmax, vmax = max(hmax, h), max(vmax, v)
	}
	if hmax == 0 || vmax == 0 {
		return n, 0
	}
	return n, float64(sum) / float64(hmax*vmax)
}

// exifOrientation liefert den Wert 1–8 aus dem ersten TIFF-Verzeichnis, sonst 0.
func exifOrientation(tiff []byte) int {
	if len(tiff) < 8 {
		return 0
	}
	var bo binary.ByteOrder
	switch string(tiff[:2]) {
	case "II":
		bo = binary.LittleEndian
	case "MM":
		bo = binary.BigEndian
	default:
		return 0
	}
	if bo.Uint16(tiff[2:]) != 42 {
		return 0
	}
	off := int64(bo.Uint32(tiff[4:]))
	if off < 8 || off+2 > int64(len(tiff)) {
		return 0
	}
	count := int(bo.Uint16(tiff[off:]))
	for i := range count {
		e := off + 2 + int64(i)*12
		if e+12 > int64(len(tiff)) {
			return 0
		}
		if bo.Uint16(tiff[e:]) != 0x0112 {
			continue
		}
		if bo.Uint16(tiff[e+2:]) != 3 { // SHORT
			return 0
		}
		if v := int(bo.Uint16(tiff[e+8:])); v >= 1 && v <= 8 {
			return v
		}
		return 0
	}
	return 0
}

// pngDecodeBytes schätzt den Speicherbedarf von png.Decode.
func pngDecodeBytes(data []byte, model color.Model, pixels int64) int64 {
	bpp := int64(4)
	switch model {
	case color.GrayModel:
		bpp = 1
	case color.Gray16Model:
		bpp = 2
	case color.RGBA64Model, color.NRGBA64Model:
		bpp = 8
	default:
		if _, ok := model.(color.Palette); ok {
			bpp = 1
		}
	}
	if len(data) > 28 && data[28] == 1 { // Adam7: Zwischenbilder je Durchgang
		bpp *= 2
	}
	return pixels * bpp
}
