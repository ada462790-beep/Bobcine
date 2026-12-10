// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package store

// Umgewandelte Dateien: „Folge.avi" fehlt, daneben liegt „Folge.mkv".
//
// Auf dem NAS eines Besitzers standen über 4000 fehlende AVI-Dateien unter
// Aufräumen, jede mit „Endgültig entfernen" — umgewandelt in MKV, die MKV
// lag daneben. Die Umbenennung erkennt der Durchlauf nur bei gleicher
// Grösse (scan/umbenannt.go), und beim Umwandeln ändert sie sich immer.
// Den Ersatz sucht FehlendeMitErsatzAustragen nur im selben Titel; die
// alten Zeilen hingen aber oft an einem früher falsch erkannten Titel
// („Chuck (2007)" als „Chuck's Day Off"), die MKV an der richtigen Serie.
//
// Dasselbe, wenn nur ein Ordner umbenannt wurde („Chuck - Staffel 1" →
// „Chuck - Staffel 01"): Die Datei liegt mit gleichem Namen und auf das
// Byte gleicher Grösse anderswo in der Mediathek. Auch dann hing die alte
// Zeile am falschen, die neue am richtigen Titel.
//
// Gleicher Ordner, gleicher Name, nur eine andere Endung: Das ist dieselbe
// Folge bzw. derselbe Film. Die alte Zeile geht, Stand, Merkliste und
// Bewertung wandern zum Titel der neuen Datei — der ist mit den heutigen
// Regeln erkannt. Eine abgehängte Platte kann das nicht vortäuschen: Die
// neue Datei liegt ja im selben Ordner und ist da.

import (
	"context"
	"database/sql"
	"path/filepath"
	"strings"
)

// umgewandeltVon sucht zur (fehlenden) Datei pfad eine vorhandene Datei im
// selben Ordner mit demselben Namen und einer anderen Endung. Eindeutig
// oder gar nicht: Liegen zwei daneben, bleibt es beim Alten.
func umgewandeltVon(ctx context.Context, q interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}, pfad string) (id, neuPfad string, err error) {
	ext := filepath.Ext(pfad)
	if ext == "" {
		return "", "", nil
	}
	stamm := strings.TrimSuffix(pfad, ext)
	// Alles, was mit „stamm." beginnt: '/' folgt in ASCII direkt auf '.',
	// so nutzt die Abfrage den Index auf path.
	rows, err := q.QueryContext(ctx,
		`SELECT id, path FROM media_file WHERE path >= ? AND path < ? AND missing_since IS NULL`,
		stamm+".", stamm+"/")
	if err != nil {
		return "", "", err
	}
	defer rows.Close()
	n := 0
	for rows.Next() {
		var fid, p string
		if err := rows.Scan(&fid, &p); err != nil {
			return "", "", err
		}
		rest := strings.TrimPrefix(p, stamm+".")
		if p == pfad || rest == "" || strings.ContainsAny(rest, `./\`) {
			continue // „Folge.de.mkv" oder ein Unterordner: nicht dieselbe
		}
		n++
		id, neuPfad = fid, p
	}
	if n != 1 {
		return "", "", rows.Err()
	}
	return id, neuPfad, rows.Err()
}

// verschobenGroesseMin: Darunter ist gleich gross kein Beweis (eine leere
// oder winzige Datei gibt es oft gleich gross).
const verschobenGroesseMin = 1 << 20

// verschobenVon sucht zur fehlenden Datei eine vorhandene mit auf das Byte
// gleicher Grösse — eindeutig oder gar nicht. Dazu muss entweder der
// Dateiname gleich sein (nur der Ordner wurde umbenannt) oder die Laufzeit
// (umbenannt und verschoben in einem: „3x16.058.Star.Trek.Voyager-Pon.Farr.avi"
// → „… - S03E16 - Pon Farr.avi"). Zwei Videos mit gleicher Byte-Zahl und
// gleicher Laufzeit sind dieselbe Datei; liegt sie zweimal da, bleibt es
// beim Alten. Gesucht wird zuerst in derselben Mediathek, dann in allen —
// „Dune - Der Wüstenplanet - Teil 1" wanderte aus den Filmen als S01E01 zu
// den Serien, „Captain Future - Folge 01" ebenso.
func verschobenVon(ctx context.Context, q interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}, libID, pfad string, groesse, dauer int64) (id, neuPfad string, err error) {
	if groesse < verschobenGroesseMin || libID == "" {
		return "", "", nil
	}
	rows, err := q.QueryContext(ctx,
		`SELECT f.id, f.path, COALESCE(f.duration_ms, 0), i.library_id FROM media_file f JOIN item i ON i.id = f.item_id
		  WHERE f.size_bytes = ? AND f.missing_since IS NULL`, groesse)
	if err != nil {
		return "", "", err
	}
	defer rows.Close()
	name := filepath.Base(pfad)
	type fund struct{ id, pfad string }
	var hier, ueberall []fund
	for rows.Next() {
		var fid, p, lib string
		var d int64
		if err := rows.Scan(&fid, &p, &d, &lib); err != nil {
			return "", "", err
		}
		if p == pfad {
			continue
		}
		gleicheDauer := dauer > 0 && d > 0 && d-dauer <= 2000 && dauer-d <= 2000
		if filepath.Base(p) != name && !gleicheDauer {
			continue
		}
		ueberall = append(ueberall, fund{fid, p})
		if lib == libID {
			hier = append(hier, fund{fid, p})
		}
	}
	if err := rows.Err(); err != nil {
		return "", "", err
	}
	switch {
	case len(hier) == 1:
		return hier[0].id, hier[0].pfad, nil
	case len(hier) == 0 && len(ueberall) == 1:
		return ueberall[0].id, ueberall[0].pfad, nil
	}
	return "", "", nil
}

// anderswoDa: umgewandelt daneben oder verschoben anderswo hin.
func anderswoDa(ctx context.Context, q interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}, libID, pfad string, groesse, dauer int64) (id, neuPfad string, err error) {
	if id, neuPfad, err = umgewandeltVon(ctx, q, pfad); err != nil || id != "" {
		return id, neuPfad, err
	}
	return verschobenVon(ctx, q, libID, pfad, groesse, dauer)
}

// gleicherFilmDa: Der Film der fehlenden Datei hat keine andere Datei
// mehr, aber derselbe Film (gleiche TMDb-Kennung, beide erkannt) steht
// ein zweites Mal in der Mediathek, mit einer vorhandenen Datei — neu
// gekauft oder umgewandelt in einen neuen Ordner („Leon der Profi (1994)/
// …mkv" fehlt, „Léon - Der Profi (1994)/…vob" ist da). Eindeutig oder gar
// nicht: genau ein solcher Film.
func gleicherFilmDa(ctx context.Context, q interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}, altItem string) (id, neuPfad string, err error) {
	rows, err := q.QueryContext(ctx,
		`SELECT b.id, MIN(f.id), MIN(f.path) FROM item a
		   JOIN item b ON b.library_id = a.library_id AND b.kind = 'movie' AND b.id <> a.id
		              AND b.tmdb_id = a.tmdb_id AND b.match_state IN ('matched','manual')
		   JOIN media_file f ON f.item_id = b.id AND f.missing_since IS NULL
		  WHERE a.id = ? AND a.kind = 'movie' AND COALESCE(a.tmdb_id,'') <> ''
		    AND a.match_state IN ('matched','manual')
		    AND NOT EXISTS (SELECT 1 FROM media_file g WHERE g.item_id = a.id AND g.missing_since IS NULL)
		    -- Absichtlich abgetrennt („keine Fassung"): nicht wieder vereinen.
		    AND NOT EXISTS (SELECT 1 FROM feld_sperre k WHERE k.item_id IN (a.id, b.id) AND k.feld = ?)
		  GROUP BY b.id`, altItem, FeldKeineFassung)
	if err != nil {
		return "", "", err
	}
	defer rows.Close()
	n := 0
	for rows.Next() {
		var item string
		if err := rows.Scan(&item, &id, &neuPfad); err != nil {
			return "", "", err
		}
		n++
	}
	if n != 1 {
		return "", "", rows.Err()
	}
	return id, neuPfad, rows.Err()
}

// UmgewandeltErsatz: Pfad der umgewandelten oder verschobenen Datei zu
// einer fehlenden ("" = keine) — für die Liste unter Aufräumen.
func (s *Store) UmgewandeltErsatz(ctx context.Context, fileID string) string {
	var pfad, lib, item string
	var groesse, dauer int64
	if err := s.db.QueryRowContext(ctx,
		`SELECT f.path, f.size_bytes, COALESCE(f.duration_ms, 0), i.library_id, i.id FROM media_file f JOIN item i ON i.id = f.item_id WHERE f.id = ?`,
		fileID).Scan(&pfad, &groesse, &dauer, &lib, &item); err != nil {
		return ""
	}
	if _, p, _ := anderswoDa(ctx, s.db, lib, pfad, groesse, dauer); p != "" {
		return p
	}
	_, p, _ := gleicherFilmDa(ctx, s.db, item)
	return p
}

// UmgewandelteAustragen trägt in einer Mediathek die fehlenden Dateien
// aus, die umgewandelt neben sich liegen oder verschoben anderswo, und
// hängt das Persönliche an den Titel der neuen Datei. darf (nil = immer)
// prüft je fehlender Datei, ob ihr Ordner nicht nach einer abgehängten
// Platte aussieht. Zurück: wie viele.
//
// darf gilt für jede fehlende Datei; vorsicht zusätzlich für den Rückfall
// „derselbe Film" (gleicherFilmDa), der nicht beweist, dass die Datei
// anderswo liegt — bei einer abgehängten Platte fände er den absichtlich
// getrennten Director's Cut und löschte den Eintrag samt Handarbeit. nil
// heisst: erlaubt.
func (s *Store) UmgewandelteAustragen(ctx context.Context, libID string, darf, vorsicht func(fehlt string) bool) (int, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT f.id, f.path, f.size_bytes, COALESCE(f.duration_ms, 0) FROM media_file f JOIN item i ON i.id = f.item_id
		  WHERE i.library_id = ? AND f.missing_since IS NOT NULL`, libID)
	if err != nil {
		return 0, err
	}
	type fehlt struct {
		id, pfad       string
		groesse, dauer int64
	}
	var liste []fehlt
	for rows.Next() {
		var f fehlt
		if err := rows.Scan(&f.id, &f.pfad, &f.groesse, &f.dauer); err != nil {
			rows.Close()
			return 0, err
		}
		liste = append(liste, f)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, err
	}
	if len(liste) == 0 {
		return 0, nil
	}
	konten, err := s.kontenIDs(ctx)
	if err != nil {
		return 0, err
	}
	n := 0
	for _, f := range liste {
		if err := ctx.Err(); err != nil {
			return n, err
		}
		if darf != nil && !darf(f.pfad) {
			continue
		}
		gleicherFilm := vorsicht == nil || vorsicht(f.pfad)
		ok, err := s.umgewandeltUebernehmen(ctx, libID, f.id, f.pfad, f.groesse, f.dauer, konten, gleicherFilm)
		if err != nil {
			return n, err
		}
		if ok {
			n++
		}
	}
	if n > 0 {
		s.leereTitelAufraeumenNachUmwandeln(ctx, libID)
	}
	return n, nil
}

func (s *Store) umgewandeltUebernehmen(ctx context.Context, libID, altID, altPfad string, groesse, dauer int64, konten []string, gleicherFilm bool) (bool, error) {
	erledigt := false
	err := s.tx(ctx, func(t *sql.Tx) error {
		var altItem, altArt string
		if err := t.QueryRowContext(ctx,
			`SELECT f.item_id, i.kind FROM media_file f JOIN item i ON i.id = f.item_id
			  WHERE f.id = ? AND f.path = ? AND f.missing_since IS NOT NULL`, altID, altPfad).Scan(&altItem, &altArt); err != nil {
			return nil // nicht (mehr) fehlend
		}
		neuID, _, err := anderswoDa(ctx, t, libID, altPfad, groesse, dauer)
		if err != nil {
			return err
		}
		dieselbeDatei := neuID != ""
		if !dieselbeDatei {
			if !gleicherFilm {
				return nil
			}
			if neuID, _, err = gleicherFilmDa(ctx, t, altItem); err != nil || neuID == "" {
				return err
			}
		}
		var neuItem, neuArt string
		if err := t.QueryRowContext(ctx,
			`SELECT f.item_id, i.kind FROM media_file f JOIN item i ON i.id = f.item_id WHERE f.id = ?`, neuID).
			Scan(&neuItem, &neuArt); err != nil {
			return nil
		}
		if neuItem != altItem {
			// Gleiches zu Gleichem — ausser es ist nachweislich dieselbe
			// Datei (gleich gross und lang, oder nur umgewandelt): Dann war
			// der alte Eintrag falsch erkannt („Battlestar Galactica -
			// Pilotfilm" als Film „Auf Messers Schneide", heute die
			// Doppelfolge S00E01-E02 der Serie).
			if neuArt != altArt && !dieselbeDatei {
				return nil
			}
			if err := persoenlichesUmhaengen(ctx, t, altItem, neuItem, konten); err != nil {
				return err
			}
		}
		if _, err := t.ExecContext(ctx, `DELETE FROM media_file WHERE id = ?`, altID); err != nil {
			return err
		}
		erledigt = true
		return nil
	})
	return erledigt, err
}

// leereTitelAufraeumenNachUmwandeln: Filme, Folgen und Serien, an denen
// danach nichts mehr hängt — die alten, falsch erkannten Einträge — gehen
// wie beim endgültigen Entfernen (FehlendeEntfernen).
func (s *Store) leereTitelAufraeumenNachUmwandeln(ctx context.Context, _ string) {
	_, _ = s.FilmeOhneDatei(ctx)
	_, _ = s.FolgenOhneDatei(ctx)
	_, _ = s.db.ExecContext(ctx,
		`DELETE FROM item WHERE kind = 'series'
		    AND NOT EXISTS (SELECT 1 FROM item st WHERE st.parent_id = item.id)
		    AND NOT EXISTS (SELECT 1 FROM media_file f WHERE f.item_id = item.id)`)
}
