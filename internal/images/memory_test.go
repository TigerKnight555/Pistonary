package images

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"image"
	"image/color"
	"runtime"
	"testing"
)

// jpegHeader ist der Kopf eines Baseline-JPEG ohne Bilddaten (4:4:4).
func jpegHeader(w, h uint16, ids string, extra ...byte) []byte {
	out := append([]byte{0xff, 0xd8}, extra...)
	out = append(out, 0xff, 0xc0, 0, byte(8+3*len(ids)), 8)
	out = binary.BigEndian.AppendUint16(out, h)
	out = binary.BigEndian.AppendUint16(out, w)
	out = append(out, byte(len(ids)))
	for _, id := range []byte(ids) {
		out = append(out, id, 0x11, 0)
	}
	return append(out, 0xff, 0xda, 0, 2)
}

var adobeRGB = []byte{0xff, 0xee, 0, 14, 'A', 'd', 'o', 'b', 'e', 0, 100, 0, 0, 0, 0, 0}

func chunk(typ string, data []byte) []byte {
	out := binary.BigEndian.AppendUint32(nil, uint32(len(data)))
	body := append([]byte(typ), data...)
	out = append(out, body...)
	return binary.BigEndian.AppendUint32(out, crc32.ChecksumIEEE(body))
}

// withTRNS setzt hinter IHDR einen tRNS-Chunk (Graustufen: zwei Bytes).
func withTRNS(p []byte) []byte {
	const afterIHDR = 8 + 25
	out := append([]byte{}, p[:afterIHDR]...)
	out = append(out, chunk("tRNS", []byte{0, 7})...)
	return append(out, p[afterIHDR:]...)
}

// interlacedGray ist ein schwarzes Adam7-PNG mit 8 Bit Graustufen.
func interlacedGray(w, h int) []byte {
	var raw bytes.Buffer
	z := zlib.NewWriter(&raw)
	for _, p := range [7][4]int{{8, 8, 0, 0}, {8, 8, 4, 0}, {4, 8, 0, 4}, {4, 4, 2, 0}, {2, 4, 0, 2}, {2, 2, 1, 0}, {1, 2, 0, 1}} {
		pw, ph := (w-p[2]+p[0]-1)/p[0], (h-p[3]+p[1]-1)/p[1]
		if pw > 0 {
			for range ph {
				z.Write(make([]byte, pw+1))
			}
		}
	}
	z.Close()
	ihdr := binary.BigEndian.AppendUint32(nil, uint32(w))
	ihdr = binary.BigEndian.AppendUint32(ihdr, uint32(h))
	ihdr = append(ihdr, 8, 0, 0, 0, 1)
	out := []byte("\x89PNG\r\n\x1a\n")
	out = append(out, chunk("IHDR", ihdr)...)
	out = append(out, chunk("IDAT", raw.Bytes())...)
	return append(out, chunk("IEND", nil)...)
}

// asRGB benennt die Komponenten eines YCbCr-JPEG in R, G, B um.
func asRGB(jpg []byte) []byte {
	out := bytes.Clone(jpg)
	sof := bytes.Index(out, []byte{0xff, 0xc0})
	sos := bytes.Index(out, []byte{0xff, 0xda})
	for i, id := range []byte("RGB") {
		out[sof+10+3*i] = id
		out[sos+5+2*i] = id
	}
	return out
}

func TestRejectedBeforeDecoding(t *testing.T) {
	// Die Dateien haben keine Bilddaten: errPixels heißt, es wurde nicht dekodiert.
	for name, data := range map[string][]byte{
		"RGB nach Kennungen":  jpegHeader(2900, 3400, "RGB"),
		"RGB nach Adobe":      jpegHeader(2900, 3400, "\x01\x02\x03", adobeRGB...),
		"CMYK":                jpegHeader(2800, 3000, "CMYK"),
		"Grau mit tRNS 8":     withTRNS(pngHeader(4200, 4200, 8, 0)),
		"Grau mit tRNS 16":    withTRNS(pngHeader(3000, 3000, 16, 0)),
		"RGB mit tRNS 16 Bit": withTRNS(pngHeader(3000, 3000, 16, 2)),
	} {
		if _, err := Process(data); !errors.Is(err, errPixels) {
			t.Errorf("%s: %v", name, err)
		}
	}
	// Gleiche Größe ohne Zusatzbedarf wird angenommen (und scheitert erst beim Dekodieren).
	for name, data := range map[string][]byte{
		"YCbCr":     jpegHeader(2900, 3400, "\x01\x02\x03"),
		"Grau 8":    pngHeader(4200, 4200, 8, 0),
		"Grau 16":   pngHeader(3000, 3000, 16, 0),
		"Handyfoto": progressiveOrBaseline(4032, 3024),
	} {
		if _, err := Process(data); !errors.Is(err, errBroken) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// progressiveOrBaseline: Kopf eines Baseline-4:2:0-Fotos.
func progressiveOrBaseline(w, h uint16) []byte {
	out := progressiveHeader(w, h)
	out[3] = 0xc0
	return out
}

func TestAllocationWithinEstimate(t *testing.T) {
	const w, h = 3000, 2400
	// Verkleinern und Kodieren: Ergebnisbild (7,7 MB), Zeilenpuffer, Ausgabe.
	const tolerance = 16 << 20
	r := image.Rect(0, 0, w, h)
	ycc := asJPEG(t, image.NewYCbCr(r, image.YCbCrSubsampleRatio420))
	pal := image.NewPaletted(r, color.Palette{color.Black, color.White})
	for name, data := range map[string][]byte{
		"JPEG grau":      asJPEG(t, image.NewGray(r)),
		"JPEG YCbCr":     ycc,
		"JPEG RGB":       asRGB(ycc),
		"PNG grau":       asPNG(t, image.NewGray(r)),
		"PNG grau tRNS":  withTRNS(asPNG(t, image.NewGray(r))),
		"PNG 16 tRNS":    withTRNS(asPNG(t, image.NewGray16(image.Rect(0, 0, 2400, 2000)))),
		"PNG RGBA":       asPNG(t, image.NewNRGBA(r)),
		"PNG Palette":    asPNG(t, pal),
		"PNG interlaced": interlacedGray(w, h),
	} {
		estimate, _, err := inspect(data)
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		var before, after runtime.MemStats
		runtime.GC()
		runtime.ReadMemStats(&before)
		_, err = Process(data)
		runtime.ReadMemStats(&after)
		got := int64(after.TotalAlloc - before.TotalAlloc)
		if err != nil || got > estimate+tolerance {
			t.Errorf("%s: %d MiB belegt, Schätzung %d MiB (%v)", name, got>>20, estimate>>20, err)
		}
	}
}
