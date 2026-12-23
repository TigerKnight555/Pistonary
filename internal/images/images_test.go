package images

import (
	"bytes"
	"encoding/binary"
	"hash/crc32"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"strings"
	"testing"
)

var (
	red  = color.RGBA{255, 0, 0, 255}
	blue = color.RGBA{0, 0, 255, 255}
)

// halves ist links rot und rechts blau.
func halves(w, h int) *image.RGBA {
	m := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			c := red
			if x >= w/2 {
				c = blue
			}
			m.SetRGBA(x, y, c)
		}
	}
	return m
}

func asJPEG(t *testing.T, m image.Image) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := jpeg.Encode(&b, m, &jpeg.Options{Quality: 95}); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func asPNG(t *testing.T, m image.Image) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := png.Encode(&b, m); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// withExif setzt hinter SOI ein APP1-Segment mit Orientierung und GPS-Merkmal.
func withExif(jpg []byte, bo binary.ByteOrder, orientation uint16) []byte {
	order := "II"
	if bo == binary.BigEndian {
		order = "MM"
	}
	tiff := []byte(order)
	u16 := func(v uint16) { tiff = bo.(binary.AppendByteOrder).AppendUint16(tiff, v) }
	u32 := func(v uint32) { tiff = bo.(binary.AppendByteOrder).AppendUint32(tiff, v) }
	u16(42)
	u32(8)
	u16(1)
	u16(0x0112)
	u16(3)
	u32(1)
	u16(orientation)
	u16(0)
	u32(0)
	seg := append([]byte("Exif\x00\x00"), tiff...)
	seg = append(seg, "GPS-GEHEIM"...)
	out := []byte{0xff, 0xd8, 0xff, 0xe1}
	out = binary.BigEndian.AppendUint16(out, uint16(len(seg)+2))
	out = append(out, seg...)
	return append(out, jpg[2:]...)
}

func process(t *testing.T, data []byte) image.Image {
	t.Helper()
	out, err := Process(data)
	if err != nil {
		t.Fatal(err)
	}
	m, err := jpeg.Decode(bytes.NewReader(out))
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func isColor(m image.Image, x, y int, want color.RGBA) bool {
	r, g, b, _ := m.At(x, y).RGBA()
	near := func(v uint32, w uint8) bool { d := int(v>>8) - int(w); return d > -40 && d < 40 }
	return near(r, want.R) && near(g, want.G) && near(b, want.B)
}

func TestSizes(t *testing.T) {
	cases := []struct{ w, h, wantW, wantH int }{
		{3200, 2400, 1600, 1200},
		{4000, 1000, 1600, 400},
		{1000, 4000, 300, 1200},
		{1601, 900, 1600, 899},
		{640, 480, 640, 480}, // nie vergrößern
		{1, 1, 1, 1},
	}
	for _, c := range cases {
		b := process(t, asPNG(t, image.NewGray(image.Rect(0, 0, c.w, c.h)))).Bounds()
		if b.Dx() != c.wantW || b.Dy() != c.wantH {
			t.Errorf("%dx%d: %dx%d, erwartet %dx%d", c.w, c.h, b.Dx(), b.Dy(), c.wantW, c.wantH)
		}
	}
}

func TestScaleAverages(t *testing.T) {
	m := image.NewGray(image.Rect(0, 0, 3, 3))
	copy(m.Pix, []byte{0, 90, 180, 0, 90, 180, 0, 90, 180})
	out := scale(m, 2, 2)
	// Zielpixel 0 deckt 1 + 0,5 Quellpixel: (0*2+90)/3 = 30.
	if out.Pix[0] != 30 || out.Pix[4] != 150 || out.Pix[out.Stride] != 30 {
		t.Errorf("Mittelung: %v", out.Pix)
	}
}

func TestTransparencyBecomesWhite(t *testing.T) {
	m := image.NewNRGBA(image.Rect(0, 0, 20, 20))
	white := color.RGBA{255, 255, 255, 255}
	if got := process(t, asPNG(t, m)); !isColor(got, 10, 10, white) {
		t.Errorf("transparent: %v", got.At(10, 10))
	}
	rgba := image.NewRGBA(image.Rect(0, 0, 20, 20))
	if got := process(t, asPNG(t, rgba)); !isColor(got, 10, 10, white) {
		t.Errorf("transparent (RGBA): %v", got.At(10, 10))
	}
}

func TestOrientationAndExifStripped(t *testing.T) {
	src := asJPEG(t, halves(80, 40))
	cases := []struct {
		o                uint16
		w, h             int
		firstX, firstY   int // hier muss Rot liegen
		secondX, secondY int // hier Blau
	}{
		{1, 80, 40, 10, 20, 70, 20},
		{2, 80, 40, 70, 20, 10, 20},
		{3, 80, 40, 70, 20, 10, 20},
		{4, 80, 40, 10, 20, 70, 20},
		{5, 40, 80, 20, 10, 20, 70},
		{6, 40, 80, 20, 10, 20, 70},
		{7, 40, 80, 20, 70, 20, 10},
		{8, 40, 80, 20, 70, 20, 10},
	}
	for _, bo := range []binary.ByteOrder{binary.LittleEndian, binary.BigEndian} {
		for _, c := range cases {
			out, err := Process(withExif(src, bo, c.o))
			if err != nil {
				t.Fatal(err)
			}
			if bytes.Contains(out, []byte("Exif")) || bytes.Contains(out, []byte("GPS-GEHEIM")) {
				t.Fatal("Metadaten sind noch enthalten")
			}
			m, err := jpeg.Decode(bytes.NewReader(out))
			if err != nil {
				t.Fatal(err)
			}
			if m.Bounds().Dx() != c.w || m.Bounds().Dy() != c.h ||
				!isColor(m, c.firstX, c.firstY, red) || !isColor(m, c.secondX, c.secondY, blue) {
				t.Errorf("Orientierung %d: %v", c.o, m.Bounds())
			}
		}
	}
}

func TestOrientationBeforeFitting(t *testing.T) {
	m := process(t, withExif(asJPEG(t, halves(2400, 1600)), binary.LittleEndian, 6))
	if b := m.Bounds(); b.Dx() != 800 || b.Dy() != 1200 {
		t.Errorf("hochkant: %v", b)
	}
}

func TestMalformedExifDoesNotPanic(t *testing.T) {
	src := withExif(asJPEG(t, halves(16, 16)), binary.LittleEndian, 6)
	for cut := range 60 {
		_, _ = Process(src[:cut])
		scanJPEG(src[:cut])
		exifOrientation(src[min(cut, len(src)):min(cut+20, len(src))])
	}
	for i := 2; i < 50; i++ {
		for _, v := range []byte{0x00, 0x01, 0x7f, 0xff} {
			bad := bytes.Clone(src)
			bad[i] = v
			_, _ = Process(bad)
		}
	}
}

// pngHeader ist ein PNG, das nur aus Signatur und IHDR besteht.
func pngHeader(w, h uint32, depth, colorType byte) []byte {
	ihdr := []byte("IHDR")
	ihdr = binary.BigEndian.AppendUint32(ihdr, w)
	ihdr = binary.BigEndian.AppendUint32(ihdr, h)
	ihdr = append(ihdr, depth, colorType, 0, 0, 0)
	out := []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\x0d")
	out = append(out, ihdr...)
	return binary.BigEndian.AppendUint32(out, crc32.ChecksumIEEE(ihdr))
}

func TestRejected(t *testing.T) {
	cases := map[string]struct {
		data []byte
		want string
	}{
		"leer":              {nil, "JPEG"},
		"Text":              {[]byte("hallo"), "JPEG"},
		"GIF":               {[]byte("GIF89a\x01\x00\x01\x00\x00\x00\x00;"), "JPEG"},
		"WebP":              {[]byte("RIFF\x00\x00\x00\x00WEBPVP8 "), "JPEG"},
		"abgeschnitten":     {asJPEG(t, halves(64, 64))[:200], "beschädigt"},
		"zu viele Pixel":    {pngHeader(6000, 4001, 8, 0), "Bildpunkte"},
		"Riesenmaße":        {pngHeader(1<<30, 1<<30, 8, 2), ""},
		"16 Bit zu groß":    {pngHeader(4000, 3000, 16, 6), "Bildpunkte"},
		"ohne Bilddaten":    {pngHeader(10, 10, 8, 2), "beschädigt"},
		"progressiv riesig": {progressiveHeader(6000, 4000), "Bildpunkte"},
	}
	for name, c := range cases {
		_, err := Process(c.data)
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// progressiveHeader ist der Kopf eines progressiven 4:2:0-JPEG.
func progressiveHeader(w, h uint16) []byte {
	out := []byte{0xff, 0xd8, 0xff, 0xc2, 0, 17, 8}
	out = binary.BigEndian.AppendUint16(out, h)
	out = binary.BigEndian.AppendUint16(out, w)
	out = append(out, 3, 1, 0x22, 0, 2, 0x11, 0, 3, 0x11, 0)
	return append(out, 0xff, 0xda, 0, 2)
}

func TestProcessReceiptSize(t *testing.T) {
	out, err := ProcessReceipt(asJPEG(t, image.NewGray(image.Rect(0, 0, 3000, 2400))))
	if err != nil {
		t.Fatal(err)
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(out))
	if err != nil || cfg.Width != 2000 || cfg.Height != 1600 {
		t.Fatal(cfg, err)
	}
}
