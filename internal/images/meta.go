package images

import (
	"bytes"
	"encoding/binary"
)

// Kopfdaten werden selbst gelesen. Die Eingabe ist nicht vertrauenswürdig:
// jeder Zugriff ist längengeprüft, Unverständliches wird übergangen.

type jpegInfo struct {
	orientation int
	progressive bool
	components  int // 0 = kein lesbares SOF
	ids         [4]byte
	h, v        [4]int64
}

// overhead deckt Tabellen und Lesepuffer der Decoder ab.
const overhead = 128 << 10

// decodeBytes ist eine Obergrenze für den Speicher, den jpeg.Decode belegt.
func (i jpegInfo) decodeBytes(data []byte, width, height int64) int64 {
	n, progressive := i.components, i.progressive
	hs, vs := i.h, i.v
	if n == 1 { // der Decoder ignoriert hier die Unterabtastung
		hs[0], vs[0] = 1, 1
	}
	var hmax, vmax int64
	for c := range n {
		if hs[c] == 0 || vs[c] == 0 {
			n = 0
			break
		}
		hmax, vmax = max(hmax, hs[c]), max(vmax, vs[c])
	}
	if n == 0 { // unverständlich: den ungünstigsten Fall annehmen
		n, progressive = 4, true
		hmax, vmax = 4, 4
		hs, vs = [4]int64{4, 4, 4, 4}, [4]int64{4, 4, 4, 4}
	}
	// Die Ebenen werden auf ganze Blockgruppen (MCUs) aufgerundet.
	pw := (width + 8*hmax - 1) / (8 * hmax) * 8 * hmax
	ph := (height + 8*vmax - 1) / (8 * vmax) * 8 * vmax
	var need int64
	for c := range n {
		need += pw * ph * hs[c] * vs[c] / (hmax * vmax)
	}
	if progressive {
		need *= 5 // zusätzlich je Abtastwert ein int32-Koeffizient
	}
	// CMYK und RGB werden in ein weiteres Bild mit 4 Bytes je Pixel umgerechnet.
	if n == 4 || (n == 3 && i.maybeRGB(data)) {
		need += width * height * 4
	}
	return need + overhead
}

// maybeRGB folgt isRGB aus image/jpeg, im Zweifel zugunsten von RGB: Ein
// JFIF-Segment wird nicht berücksichtigt, und ein Adobe-Segment zählt, wo immer
// es steht (auch zwischen den Scans).
func (i jpegInfo) maybeRGB(data []byte) bool {
	if i.ids[0] == 'R' && i.ids[1] == 'G' && i.ids[2] == 'B' {
		return true
	}
	for {
		at := bytes.Index(data, []byte{0xff, 0xee})
		if at < 0 || len(data) < at+16 {
			return false
		}
		if string(data[at+4:at+9]) == "Adobe" && data[at+15] == 0 {
			return true
		}
		data = data[at+2:]
	}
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
		case marker == 0x00 || (marker >= 0xd0 && marker <= 0xd7): // ohne Länge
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
		case marker >= 0xc0 && marker <= 0xc2 && info.components == 0:
			info.progressive = marker == 0xc2
			info.readFrame(seg)
		}
		i += 2 + n
	}
	return info
}

// readFrame liest aus dem SOF-Segment Kennungen und Unterabtastung.
func (i *jpegInfo) readFrame(seg []byte) {
	if len(seg) < 6 {
		return
	}
	n := int(seg[5])
	if n < 1 || n > 4 || len(seg) < 6+3*n {
		return
	}
	i.components = n
	for c := range n {
		i.ids[c] = seg[6+3*c]
		i.h[c], i.v[c] = int64(seg[7+3*c]>>4), int64(seg[7+3*c]&0x0f)
	}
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

// pngDecodeBytes ist eine Obergrenze für den Speicher, den png.Decode belegt.
// data hat DecodeConfig bestanden, IHDR ist also vollständig.
func pngDecodeBytes(data []byte, width, height int64) int64 {
	depth, colorType, interlaced := data[24], data[25], data[28] == 1
	bpp := int64(4) // RGBA und NRGBA
	switch {
	case colorType == 3: // Palette
		bpp = 1
	case colorType == 0 && !hasTRNS(data):
		bpp = 1
		if depth == 16 {
			bpp = 2
		}
	case depth == 16:
		bpp = 8
	}
	need := width * height * bpp
	if interlaced { // Adam7: zusätzlich ein Zwischenbild je Durchgang
		need *= 2
	}
	return need + 64*width + overhead // Zeilenpuffer
}

// hasTRNS sucht den Transparenz-Chunk, der vor den Bilddaten stehen muss.
func hasTRNS(data []byte) bool {
	for off := int64(8); off+8 <= int64(len(data)); {
		switch string(data[off+4 : off+8]) {
		case "tRNS":
			return true
		case "IDAT":
			return false
		}
		off += 12 + int64(binary.BigEndian.Uint32(data[off:]))
	}
	return false
}
