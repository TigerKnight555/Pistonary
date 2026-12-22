package importv1

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/base64"
	"errors"
	"strconv"
	"strings"

	"github.com/TigerKnight555/Pistonary/internal/images"
	"github.com/TigerKnight555/Pistonary/internal/uploads"
)

// Größer wird ein v1-Bild (Base64-Text, gut 10 MB Bilddaten) gar nicht erst geladen.
const maxImageChars = 14_000_000

type stagedImage struct {
	file string // leer bei dryRun oder Fehler
	size int
	err  error // warum das Bild nicht übernommen werden kann
	used bool
}

// stagedImages: Schlüssel ist die v1-Fahrzeug-ID.
type stagedImages map[int64]*stagedImage

func (s stagedImages) discard(files uploads.Dir) {
	for _, img := range s {
		if img.file != "" {
			files.Remove(img.file)
		}
	}
}

// keep gibt nach dem Commit die eingetragenen Dateien frei, damit discard nur
// die übrigen löscht.
func (s stagedImages) keep() {
	for _, img := range s {
		if img.used {
			img.file = ""
		}
	}
}

// stageImages verarbeitet die benötigten Bilder einzeln, damit nie mehr als
// eines im Speicher liegt und die Schreibtransaktion kurz bleibt.
func stageImages(ctx context.Context, dst, src *sql.DB, files uploads.Dir, carRows []v1Car, dryRun bool) (stagedImages, error) {
	out := stagedImages{}
	for _, c := range carRows {
		if c.imageLen.Int64 == 0 {
			continue
		}
		// Erledigt: schon übernommen, Fahrzeug in v2 gelöscht oder mit Bild.
		var done bool
		err := dst.QueryRowContext(ctx, `SELECT
			EXISTS(SELECT 1 FROM import_map WHERE source = ?1 AND kind = 'car_image' AND old_id = ?2)
			OR EXISTS(SELECT 1 FROM import_map m WHERE m.source = ?1 AND m.kind = 'car' AND m.old_id = ?2
				AND (m.new_id = 0 OR EXISTS(SELECT 1 FROM attachments a WHERE a.car_id = m.new_id AND a.kind = 'car_image')))`,
			source, c.id.Int64).Scan(&done)
		if err != nil {
			return out, err
		}
		if done {
			continue
		}
		img := &stagedImage{}
		out[c.id.Int64] = img
		if c.imageLen.Int64 > maxImageChars {
			img.err = errors.New("Das Bild ist zu groß.")
			continue
		}
		var text string
		if err := src.QueryRowContext(ctx, `SELECT image FROM car WHERE id = ?`, c.id.Int64).Scan(&text); err != nil {
			return out, err
		}
		data, err := decodeDataURL(text)
		if err == nil {
			data, err = images.Process(data)
		}
		if err != nil {
			img.err = err
			continue
		}
		img.size = len(data)
		if !dryRun {
			if img.file, err = files.Write(data); err != nil {
				return out, err
			}
		}
	}
	return out, nil
}

// decodeDataURL liest "data:image/jpeg;base64,…" (oder reines Base64). Das
// Format erkennt erst images.Process am Inhalt.
func decodeDataURL(s string) ([]byte, error) {
	s = strings.TrimSpace(s)
	if strings.HasPrefix(s, "data:") {
		head, body, ok := strings.Cut(s, ",")
		if !ok || !strings.HasSuffix(head, ";base64") {
			return nil, errors.New("Kein Base64-Bild.")
		}
		s = body
	}
	// Stückweise in einen passend großen Puffer, ohne weitere Kopie des Texts.
	buf := bytes.NewBuffer(make([]byte, 0, base64.StdEncoding.DecodedLen(len(s))+bytes.MinRead))
	if _, err := buf.ReadFrom(base64.NewDecoder(base64.StdEncoding, strings.NewReader(s))); err != nil {
		return nil, errors.New("Kein gültiges Base64-Bild.")
	}
	return buf.Bytes(), nil
}

// importImages trägt die vorbereiteten Bilder ein. import_map (kind
// 'car_image') sorgt dafür, dass ein in v2 ersetztes oder gelöschtes Bild bei
// einem erneuten Lauf so bleibt.
func importImages(ctx context.Context, tx *sql.Tx, carRows []v1Car, staged stagedImages, rep *Report) error {
	for _, c := range carRows {
		if c.imageLen.Int64 == 0 {
			continue
		}
		car, ok, err := mapped(ctx, tx, "car", c.id.Int64)
		if err != nil {
			return err
		}
		if !ok {
			rep.ImagesSkipped++ // Fahrzeug nicht übernommen, schon gemeldet
			continue
		}
		if _, done, err := mapped(ctx, tx, "car_image", c.id.Int64); err != nil {
			return err
		} else if done || car == 0 {
			rep.ImagesSkipped++
			continue
		}
		problem, err := carProblem(ctx, tx, carRows, c.id.Int64, car)
		if err != nil {
			return err
		}
		if problem != "" {
			rep.warnf("v1-Fahrzeug %d %s: Fahrzeugbild übersprungen.", c.id.Int64, problem)
			rep.ImagesSkipped++
			continue
		}
		var has bool
		if err := tx.QueryRowContext(ctx,
			`SELECT EXISTS(SELECT 1 FROM attachments WHERE car_id = ? AND kind = 'car_image')`, car).Scan(&has); err != nil {
			return err
		}
		if has { // eigenes Bild aus v2 bleibt, auch wenn es später gelöscht wird
			if err := remember(ctx, tx, "car_image", c.id.Int64, 0); err != nil {
				return err
			}
			rep.ImagesSkipped++
			continue
		}
		img := staged[c.id.Int64]
		if img == nil || img.err != nil {
			if img != nil {
				label := strings.TrimSpace(c.manufacturer.String + " " + c.model.String)
				rep.warnf("Fahrzeugbild von %s (v1-Fahrzeug %d) nicht übernommen: %v", label, c.id.Int64, img.err)
			}
			rep.ImagesSkipped++
			continue
		}
		// Bei dryRun gibt es keine Datei; die Zeile wird zurückgerollt.
		name := img.file
		if name == "" {
			name = "probelauf-" + strconv.FormatInt(c.id.Int64, 10)
		}
		res, err := tx.ExecContext(ctx, `INSERT INTO attachments(car_id, kind, file_name, content_type, size_bytes)
			VALUES(?, 'car_image', ?, 'image/jpeg', ?)`, car, name, img.size)
		if err != nil {
			return err
		}
		id, err := res.LastInsertId()
		if err != nil {
			return err
		}
		if err := remember(ctx, tx, "car_image", c.id.Int64, id); err != nil {
			return err
		}
		img.used = true
		rep.ImagesImported++
	}
	return nil
}
