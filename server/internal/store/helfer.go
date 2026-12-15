// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package store

// Umwandlungs-Helfer: gekoppelte Rechner, die für den Server Filme neu
// kodieren, und die Warteschlange ihrer Aufträge (api/helfer*.go,
// api/kodier*.go, Bauplan in docs/entwicklung/umwandlungs-helfer.md).
//
// Ein Auftrag gehört einer Datei, nie einem Konto: Wer was schaut, steht
// hier nirgends. Ein Helfer kennt nur die Kennung des Auftrags; Pfad,
// Grösse und Änderungszeit stehen hier, damit der Server vor dem Austausch
// merkt, ob sich die Datei inzwischen verändert hat.
//
// Vergeben wird mit Lease: Ein Helfer hält einen Auftrag, solange er sich
// meldet (Puls). Bleibt er aus, geht der Auftrag zurück in die
// Warteschlange (KodierAbgelaufen), nach KodierHoechstVersuche Versuchen
// gilt er als gescheitert.

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"
)

// helferNachruesten: Stand 24 (store.go). Zwei neue Tabellen, nichts
// umzurechnen. von und verfahren stehen nicht im Bauplan: Die Verwaltung
// zeigt den Codec vor dem Neu-Kodieren und das Verfahren des Helfers —
// nach dem Austausch steht in media_file schon der neue Codec.
func helferNachruesten(db *sql.DB) error {
	for _, stmt := range []string{
		`CREATE TABLE IF NOT EXISTS helfer (
		   id TEXT PRIMARY KEY,
		   name TEXT NOT NULL,
		   schluessel_hash TEXT NOT NULL,
		   faehigkeiten TEXT NOT NULL,
		   pausiert_hier INTEGER NOT NULL DEFAULT 0,
		   pausiert_dort INTEGER NOT NULL DEFAULT 0,
		   grund TEXT NOT NULL DEFAULT '',
		   erstellt INTEGER NOT NULL,
		   zuletzt INTEGER NOT NULL DEFAULT 0)`,
		`CREATE TABLE IF NOT EXISTS kodier_auftrag (
		   id TEXT PRIMARY KEY,
		   file_id TEXT NOT NULL,
		   item_id TEXT NOT NULL,
		   library_id TEXT NOT NULL,
		   pfad TEXT NOT NULL,
		   groesse INTEGER NOT NULL,
		   mtime INTEGER NOT NULL,
		   ziel TEXT NOT NULL,
		   original TEXT NOT NULL,
		   status TEXT NOT NULL,
		   helfer_id TEXT NOT NULL DEFAULT '',
		   lease_bis INTEGER NOT NULL DEFAULT 0,
		   anteil REAL NOT NULL DEFAULT 0,
		   rest_sek INTEGER NOT NULL DEFAULT 0,
		   versuche INTEGER NOT NULL DEFAULT 0,
		   fehler TEXT NOT NULL DEFAULT '',
		   prioritaet INTEGER NOT NULL DEFAULT 0,
		   auto INTEGER NOT NULL DEFAULT 0,
		   erstellt INTEGER NOT NULL,
		   geaendert INTEGER NOT NULL,
		   von TEXT NOT NULL DEFAULT '',
		   verfahren TEXT NOT NULL DEFAULT '')`,
		`CREATE UNIQUE INDEX IF NOT EXISTS kodier_auftrag_offen
		   ON kodier_auftrag(file_id) WHERE status NOT IN ('fertig','fehler','abgebrochen')`,
		`CREATE INDEX IF NOT EXISTS kodier_auftrag_status ON kodier_auftrag(status, prioritaet, erstellt)`,
	} {
		if _, err := db.Exec(stmt); err != nil {
			return err
		}
	}
	return nil
}

// Helfer: ein gekoppelter Rechner.
type Helfer struct {
	ID             string
	Name           string
	SchluesselHash string // SHA-256 des Schlüssels, hex
	Faehigkeiten   string // JSON helferapi.Faehigkeiten
	PausiertHier   bool   // in der Verwaltung angehalten
	PausiertDort   bool   // meldet der Helfer selbst
	Grund          string
	Erstellt       int64
	Zuletzt        int64
}

const helferSpalten = `id, name, schluessel_hash, faehigkeiten, pausiert_hier, pausiert_dort, grund, erstellt, zuletzt`

func helferLesen(sc interface{ Scan(...any) error }) (*Helfer, error) {
	var h Helfer
	var hier, dort int
	if err := sc.Scan(&h.ID, &h.Name, &h.SchluesselHash, &h.Faehigkeiten, &hier, &dort, &h.Grund,
		&h.Erstellt, &h.Zuletzt); err != nil {
		return nil, err
	}
	h.PausiertHier, h.PausiertDort = hier != 0, dort != 0
	return &h, nil
}

// HelferAnlegen trägt einen frisch gekoppelten Helfer ein (ID wird
// vergeben, wenn leer).
func (s *Store) HelferAnlegen(ctx context.Context, h *Helfer) error {
	if h.ID == "" {
		h.ID = newID("h")
	}
	if h.Erstellt == 0 {
		h.Erstellt = time.Now().Unix()
	}
	_, err := s.db.ExecContext(ctx, `INSERT INTO helfer (`+helferSpalten+`) VALUES (?,?,?,?,?,?,?,?,?)`,
		h.ID, h.Name, h.SchluesselHash, h.Faehigkeiten, b2i(h.PausiertHier), b2i(h.PausiertDort), h.Grund,
		h.Erstellt, h.Zuletzt)
	return err
}

// HelferLesen gibt einen Helfer oder ErrNotFound.
func (s *Store) HelferLesen(ctx context.Context, id string) (*Helfer, error) {
	h, err := helferLesen(s.db.QueryRowContext(ctx, `SELECT `+helferSpalten+` FROM helfer WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return h, err
}

// HelferListe: alle Helfer, nach Name.
func (s *Store) HelferListe(ctx context.Context) ([]Helfer, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+helferSpalten+` FROM helfer ORDER BY name COLLATE NOCASE, id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Helfer{}
	for rows.Next() {
		h, err := helferLesen(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *h)
	}
	return out, rows.Err()
}

func einerGeaendert(res sql.Result, err error) error {
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// HelferUmbenennen setzt den Namen, den die Verwaltung führt.
func (s *Store) HelferUmbenennen(ctx context.Context, id, name string) error {
	return einerGeaendert(s.db.ExecContext(ctx, `UPDATE helfer SET name = ? WHERE id = ?`, name, id))
}

// HelferPausieren hält einen Helfer in der Verwaltung an (oder lässt ihn
// weiterarbeiten).
func (s *Store) HelferPausieren(ctx context.Context, id string, an bool) error {
	return einerGeaendert(s.db.ExecContext(ctx, `UPDATE helfer SET pausiert_hier = ? WHERE id = ?`, b2i(an), id))
}

// HelferMelden: was ein Helfer bei Hallo mitbringt — Fähigkeiten, ob er
// selbst pausiert und warum — und wann er sich zuletzt meldete.
func (s *Store) HelferMelden(ctx context.Context, id, faehigkeiten string, pausiert bool, grund string, jetzt int64) error {
	return einerGeaendert(s.db.ExecContext(ctx,
		`UPDATE helfer SET faehigkeiten = ?, pausiert_dort = ?, grund = ?, zuletzt = ? WHERE id = ?`,
		faehigkeiten, b2i(pausiert), grund, jetzt, id))
}

// HelferZuletzt: der Helfer hat sich gemeldet (Holen, Puls).
func (s *Store) HelferZuletzt(ctx context.Context, id string, jetzt int64) error {
	_, err := s.db.ExecContext(ctx, `UPDATE helfer SET zuletzt = ? WHERE id = ? AND zuletzt < ?`, jetzt, id, jetzt)
	return err
}

// HelferLoeschen entfernt einen Helfer: Sein Schlüssel gilt nicht mehr,
// ein laufender Auftrag geht zurück in die Warteschlange (ohne Versuch zu
// zählen — der Helfer hat nichts falsch gemacht). Zurück kommen die
// Kennungen der freigegebenen Aufträge.
func (s *Store) HelferLoeschen(ctx context.Context, id string, jetzt int64) ([]string, error) {
	var frei []string
	err := s.tx(ctx, func(t *sql.Tx) error {
		if err := einerGeaendert(t.ExecContext(ctx, `DELETE FROM helfer WHERE id = ?`, id)); err != nil {
			return err
		}
		var err error
		frei, err = kennungenLesen(ctx, t, `SELECT id FROM kodier_auftrag WHERE helfer_id = ? AND status IN `+kodierHelferLaufend, id)
		if err != nil {
			return err
		}
		_, err = t.ExecContext(ctx, `UPDATE kodier_auftrag SET status = 'wartet', helfer_id = '', lease_bis = 0,
		    anteil = 0, rest_sek = 0, verfahren = '', geaendert = ?
		  WHERE helfer_id = ? AND status IN `+kodierHelferLaufend, jetzt, id)
		return err
	})
	return frei, err
}

func kennungenLesen(ctx context.Context, t *sql.Tx, q string, args ...any) ([]string, error) {
	rows, err := t.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// Zustände eines Kodier-Auftrags.
const (
	KodierWartet      = "wartet"
	KodierVergeben    = "vergeben"
	KodierLaedt       = "laedt"
	KodierKodiert     = "kodiert"
	KodierHochladen   = "hochladen"
	KodierPruefen     = "pruefen"
	KodierFertig      = "fertig"
	KodierFehler      = "fehler"
	KodierAbgebrochen = "abgebrochen"
)

// KodierHoechstVersuche: so oft darf ein Auftrag scheitern (Lease
// abgelaufen, Übertragung kaputt), bevor er als Fehler stehen bleibt.
const KodierHoechstVersuche = 3

// NASHelfer: die Helfer-Kennung, unter der der Server selbst rechnet.
const NASHelfer = "nas"

// Laufende Zustände: kodierHelferLaufend gilt die Lease; während der
// Prüfung arbeitet der Server, die Lease zählt nicht mehr.
const (
	kodierHelferLaufend = `('vergeben','laedt','kodiert','hochladen')`
	kodierLaufend       = `('vergeben','laedt','kodiert','hochladen','pruefen')`
	kodierErledigt      = `('fertig','fehler','abgebrochen')`
)

// KodierLaeuft: Der Auftrag ist vergeben und noch nicht erledigt.
func KodierLaeuft(status string) bool {
	switch status {
	case KodierVergeben, KodierLaedt, KodierKodiert, KodierHochladen, KodierPruefen:
		return true
	}
	return false
}

// KodierErledigt: fertig, gescheitert oder abgebrochen.
func KodierErledigt(status string) bool {
	return status == KodierFertig || status == KodierFehler || status == KodierAbgebrochen
}

// KodierAuftrag: eine Zeile der Warteschlange.
type KodierAuftrag struct {
	ID         string
	FileID     string
	ItemID     string
	LibraryID  string
	Pfad       string
	Groesse    int64
	MTime      int64
	Ziel       string // hevc | h264
	Original   string // ersetzen | fassung
	Status     string
	HelferID   string
	LeaseBis   int64
	Anteil     float64
	RestSek    int
	Versuche   int
	Fehler     string
	Prioritaet int
	Auto       bool
	Erstellt   int64
	Geaendert  int64
	Von        string // Bildcodec vor dem Neu-Kodieren
	Verfahren  string // nvenc, qsv, software …
}

const kodierSpalten = `a.id, a.file_id, a.item_id, a.library_id, a.pfad, a.groesse, a.mtime, a.ziel, a.original,
  a.status, a.helfer_id, a.lease_bis, a.anteil, a.rest_sek, a.versuche, a.fehler, a.prioritaet, a.auto,
  a.erstellt, a.geaendert, a.von, a.verfahren`

func kodierZiele(a *KodierAuftrag) []any {
	return []any{&a.ID, &a.FileID, &a.ItemID, &a.LibraryID, &a.Pfad, &a.Groesse, &a.MTime, &a.Ziel, &a.Original,
		&a.Status, &a.HelferID, &a.LeaseBis, &a.Anteil, &a.RestSek, &a.Versuche, &a.Fehler, &a.Prioritaet,
		&a.Auto, &a.Erstellt, &a.Geaendert, &a.Von, &a.Verfahren}
}

// ErrKodierSchonOffen: Für die Datei gibt es schon einen offenen Auftrag.
var ErrKodierSchonOffen = errors.New("für diese datei gibt es schon einen offenen auftrag")

// KodierEinreihen legt einen wartenden Auftrag an. false: Für die Datei
// gibt es schon einen offenen (höchstens einer je Datei).
func (s *Store) KodierEinreihen(ctx context.Context, a *KodierAuftrag) (bool, error) {
	if a.ID == "" {
		a.ID = newID("k")
	}
	jetzt := time.Now().Unix()
	if a.Erstellt == 0 {
		a.Erstellt = jetzt
	}
	a.Geaendert, a.Status = jetzt, KodierWartet
	res, err := s.db.ExecContext(ctx, `INSERT OR IGNORE INTO kodier_auftrag
	   (id, file_id, item_id, library_id, pfad, groesse, mtime, ziel, original, status, prioritaet, auto,
	    erstellt, geaendert, von)
	   VALUES (?,?,?,?,?,?,?,?,?,'wartet',?,?,?,?,?)`,
		a.ID, a.FileID, a.ItemID, a.LibraryID, a.Pfad, a.Groesse, a.MTime, a.Ziel, a.Original,
		a.Prioritaet, b2i(a.Auto), a.Erstellt, a.Geaendert, a.Von)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n == 1, nil
}

// KodierLesen gibt einen Auftrag oder ErrNotFound.
func (s *Store) KodierLesen(ctx context.Context, id string) (*KodierAuftrag, error) {
	var a KodierAuftrag
	err := s.db.QueryRowContext(ctx, `SELECT `+kodierSpalten+` FROM kodier_auftrag a WHERE a.id = ?`, id).
		Scan(kodierZiele(&a)...)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &a, nil
}

// KodierVergeben gibt dem Helfer helferID den ältesten wartenden Auftrag
// mit der höchsten Priorität, der passt (passt prüft etwa den Platz beim
// Helfer). Lesen und Vergeben geschehen in einer Transaktion, die sich
// gleich als Schreiberin anmeldet (_txlock=immediate): Zwei Helfer, die
// gleichzeitig holen, bekommen nie denselben Auftrag. nil: nichts zu tun.
func (s *Store) KodierVergeben(ctx context.Context, helferID string, jetzt, leaseBis int64,
	passt func(*KodierAuftrag) bool) (*KodierAuftrag, error) {
	var gewaehlt *KodierAuftrag
	err := s.tx(ctx, func(t *sql.Tx) error {
		rows, err := t.QueryContext(ctx, `SELECT `+kodierSpalten+` FROM kodier_auftrag a
		   WHERE a.status = 'wartet' ORDER BY a.prioritaet DESC, a.erstellt, a.id LIMIT 500`)
		if err != nil {
			return err
		}
		var liste []KodierAuftrag
		for rows.Next() {
			var a KodierAuftrag
			if err := rows.Scan(kodierZiele(&a)...); err != nil {
				rows.Close()
				return err
			}
			liste = append(liste, a)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		for i := range liste {
			a := &liste[i]
			if passt != nil && !passt(a) {
				continue
			}
			res, err := t.ExecContext(ctx, `UPDATE kodier_auftrag SET status = 'vergeben', helfer_id = ?,
			    lease_bis = ?, anteil = 0, rest_sek = 0, verfahren = '', geaendert = ?
			  WHERE id = ? AND status = 'wartet'`, helferID, leaseBis, jetzt, a.ID)
			if err != nil {
				return err
			}
			if n, _ := res.RowsAffected(); n == 1 {
				a.Status, a.HelferID, a.LeaseBis, a.Anteil, a.RestSek, a.Verfahren, a.Geaendert =
					KodierVergeben, helferID, leaseBis, 0, 0, "", jetzt
				gewaehlt = a
				return nil
			}
		}
		return nil
	})
	return gewaehlt, err
}

// KodierLaufendVon: der Auftrag, den ein Helfer gerade hält (nil: keiner).
func (s *Store) KodierLaufendVon(ctx context.Context, helferID string) (*KodierAuftrag, error) {
	var a KodierAuftrag
	err := s.db.QueryRowContext(ctx, `SELECT `+kodierSpalten+` FROM kodier_auftrag a
	   WHERE a.helfer_id = ? AND a.status IN `+kodierLaufend+` ORDER BY a.geaendert DESC LIMIT 1`, helferID).
		Scan(kodierZiele(&a)...)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &a, nil
}

// KodierPuls: der Helfer meldet Fortschritt und verlängert seine Lease.
// status ist laedt, kodiert oder hochladen ("" = unverändert), verfahren
// "" = unverändert. false: Der Auftrag gehört nicht (mehr) diesem Helfer
// oder läuft nicht mehr.
func (s *Store) KodierPuls(ctx context.Context, id, helferID, status string, anteil float64, restSek int,
	verfahren string, leaseBis, jetzt int64) (bool, error) {
	res, err := s.db.ExecContext(ctx, `UPDATE kodier_auftrag SET
	    status = CASE WHEN ? = '' THEN status ELSE ? END,
	    anteil = ?, rest_sek = ?,
	    verfahren = CASE WHEN ? = '' THEN verfahren ELSE ? END,
	    lease_bis = CASE WHEN ? > lease_bis THEN ? ELSE lease_bis END, geaendert = ?
	  WHERE id = ? AND helfer_id = ? AND status IN `+kodierHelferLaufend,
		status, status, min(max(anteil, 0), 1), max(restSek, 0), verfahren, verfahren, leaseBis, leaseBis, jetzt,
		id, helferID)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n == 1, nil
}

// KodierStatus setzt den Zustand eines offenen Auftrags (pruefen, fertig,
// fehler, abgebrochen) samt Fehlertext. helferID "" = egal, wem er gehört.
// Bei pruefen und allem Erledigten zählt die Lease nicht mehr. false: Der
// Auftrag ist schon erledigt oder gehört einem anderen.
func (s *Store) KodierStatus(ctx context.Context, id, helferID, status, fehler string, jetzt int64) (bool, error) {
	q := `UPDATE kodier_auftrag SET status = ?, fehler = ?, lease_bis = 0,
	    anteil = CASE WHEN ? = 'fertig' THEN 1 ELSE anteil END,
	    rest_sek = 0, geaendert = ?
	  WHERE id = ? AND status NOT IN ` + kodierErledigt
	args := []any{status, fehler, status, jetzt, id}
	if helferID != "" {
		q += ` AND helfer_id = ?`
		args = append(args, helferID)
	}
	res, err := s.db.ExecContext(ctx, q, args...)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n == 1, nil
}

// KodierUebergang setzt den Zustand nur, wenn der Auftrag gerade in einem
// der Zustände von steht (und, wenn helferID nicht leer ist, diesem Helfer
// gehört) — in einem Schritt, damit nichts dazwischenkommt: zweimal
// „fertig" gleichzeitig, Abbrechen während der Prüfung. Bei pruefen und
// allem Erledigten zählt die Lease nicht mehr.
func (s *Store) KodierUebergang(ctx context.Context, id, helferID string, von []string, nach, fehler string,
	jetzt int64) (bool, error) {
	if len(von) == 0 {
		return false, nil
	}
	q := `UPDATE kodier_auftrag SET status = ?, fehler = ?,
	    lease_bis = CASE WHEN ? IN ` + kodierHelferLaufend + ` THEN lease_bis ELSE 0 END,
	    anteil = CASE WHEN ? = 'fertig' THEN 1 ELSE anteil END,
	    rest_sek = 0, geaendert = ?
	  WHERE id = ? AND status IN (?` + strings.Repeat(",?", len(von)-1) + `)`
	args := []any{nach, fehler, nach, nach, jetzt, id}
	for _, v := range von {
		args = append(args, v)
	}
	if helferID != "" {
		q += ` AND helfer_id = ?`
		args = append(args, helferID)
	}
	res, err := s.db.ExecContext(ctx, q, args...)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n == 1, nil
}

// KodierHelferLaufend: die Zustände, in denen ein Helfer (oder das NAS)
// einen Auftrag bearbeitet und seine Lease gilt.
var KodierHelferLaufend = []string{KodierVergeben, KodierLaedt, KodierKodiert, KodierHochladen}

// KodierLeasesErneuern gibt allen Aufträgen der Helfer eine Lease bis
// mindestens bis — nach einem Neustart des Servers, damit ein Helfer, der
// in der Zwischenzeit keinen Puls loswurde, seinen Auftrag nicht verliert.
func (s *Store) KodierLeasesErneuern(ctx context.Context, bis int64) error {
	_, err := s.db.ExecContext(ctx, `UPDATE kodier_auftrag SET lease_bis = ?
	  WHERE status IN `+kodierHelferLaufend+` AND helfer_id <> ? AND lease_bis < ?`, bis, NASHelfer, bis)
	return err
}

// KodierZurueck gibt einen laufenden Auftrag des Helfers zurück in die
// Warteschlange. zaehlen: als gescheiterter Versuch zählen — nach
// KodierHoechstVersuche bleibt er als Fehler mit fehlerEnde stehen. fehler
// ist der Text, den die Verwaltung beim wartenden Auftrag zeigt ("" =
// keiner). Zurück kommt der neue Zustand ("" = gehörte nicht dem Helfer).
func (s *Store) KodierZurueck(ctx context.Context, id, helferID string, zaehlen bool, fehler, fehlerEnde string,
	jetzt int64) (string, error) {
	var status string
	err := s.tx(ctx, func(t *sql.Tx) error {
		var versuche int
		err := t.QueryRowContext(ctx, `SELECT versuche FROM kodier_auftrag
		   WHERE id = ? AND helfer_id = ? AND status IN `+kodierLaufend, id, helferID).Scan(&versuche)
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		status = kodierZurueckSetzen(ctx, t, id, versuche, zaehlen, fehler, fehlerEnde, jetzt, &err)
		return err
	})
	return status, err
}

func kodierZurueckSetzen(ctx context.Context, t *sql.Tx, id string, versuche int, zaehlen bool,
	fehler, fehlerEnde string, jetzt int64, errOut *error) string {
	if zaehlen {
		versuche++
	}
	status := KodierWartet
	if versuche >= KodierHoechstVersuche {
		status, fehler = KodierFehler, fehlerEnde
	}
	_, *errOut = t.ExecContext(ctx, `UPDATE kodier_auftrag SET status = ?, versuche = ?, fehler = ?,
	    helfer_id = '', lease_bis = 0, anteil = 0, rest_sek = 0, verfahren = '', geaendert = ?
	  WHERE id = ?`, status, versuche, fehler, jetzt, id)
	return status
}

// KodierAbgelaufen gibt alle Aufträge zurück in die Warteschlange, deren
// Lease vor jetzt endete (ein Versuch mehr; nach dem letzten: Fehler mit
// fehlerEnde). Was der Server selbst rechnet (NASHelfer), hat keine Lease.
// Zurück kommen die Kennungen (für das Aufräumen der Eingangsdateien).
func (s *Store) KodierAbgelaufen(ctx context.Context, jetzt int64, fehler, fehlerEnde string) ([]string, error) {
	var ids []string
	err := s.tx(ctx, func(t *sql.Tx) error {
		rows, err := t.QueryContext(ctx, `SELECT id, versuche FROM kodier_auftrag
		   WHERE status IN `+kodierHelferLaufend+` AND helfer_id <> ? AND lease_bis < ?`, NASHelfer, jetzt)
		if err != nil {
			return err
		}
		type z struct {
			id string
			v  int
		}
		var liste []z
		for rows.Next() {
			var e z
			if err := rows.Scan(&e.id, &e.v); err != nil {
				rows.Close()
				return err
			}
			liste = append(liste, e)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		for _, e := range liste {
			if kodierZurueckSetzen(ctx, t, e.id, e.v, true, fehler, fehlerEnde, jetzt, &err); err != nil {
				return err
			}
			ids = append(ids, e.id)
		}
		return nil
	})
	return ids, err
}

// KodierNaechsteFrist: wann die nächste Lease abläuft (0 = keine läuft).
func (s *Store) KodierNaechsteFrist(ctx context.Context) (int64, error) {
	var frist sql.NullInt64
	err := s.db.QueryRowContext(ctx, `SELECT min(lease_bis) FROM kodier_auftrag
	   WHERE status IN `+kodierHelferLaufend+` AND helfer_id <> ?`, NASHelfer).Scan(&frist)
	return frist.Int64, err
}

// KodierNachNeustart: Was beim Herunterfahren gerade geprüft oder vom
// Server selbst gerechnet wurde, ist liegen geblieben — zurück in die
// Warteschlange (ein Versuch mehr). Aufträge der Helfer laufen weiter:
// Ihre Lease gilt über den Neustart hinaus.
func (s *Store) KodierNachNeustart(ctx context.Context, fehler, fehlerEnde string, jetzt int64) ([]string, error) {
	var ids []string
	err := s.tx(ctx, func(t *sql.Tx) error {
		rows, err := t.QueryContext(ctx, `SELECT id, versuche FROM kodier_auftrag
		   WHERE status = 'pruefen' OR (helfer_id = ? AND status IN `+kodierLaufend+`)`, NASHelfer)
		if err != nil {
			return err
		}
		type z struct {
			id string
			v  int
		}
		var liste []z
		for rows.Next() {
			var e z
			if err := rows.Scan(&e.id, &e.v); err != nil {
				rows.Close()
				return err
			}
			liste = append(liste, e)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		for _, e := range liste {
			if kodierZurueckSetzen(ctx, t, e.id, e.v, true, fehler, fehlerEnde, jetzt, &err); err != nil {
				return err
			}
			ids = append(ids, e.id)
		}
		return nil
	})
	return ids, err
}

// KodierZeile: ein Auftrag mit dem, was die Verwaltung dazu zeigt.
type KodierZeile struct {
	KodierAuftrag
	Kind       string
	Titel      string
	Jahr       int
	Serie      string
	Staffel    int
	Folge      int
	HelferName string
	JetztPfad  string // wo die Datei jetzt liegt ("" = nicht mehr da)
}

// KodierListe: die offenen Aufträge (laufende, dann wartende nach
// Priorität) und die letzten erledigten Aufträge.
func (s *Store) KodierListe(ctx context.Context, erledigt int) ([]KodierZeile, error) {
	basis := `SELECT ` + kodierSpalten + `, COALESCE(i.kind,''), COALESCE(i.title,''), COALESCE(i.year,0),
	     COALESCE(sr.title,''), COALESCE(i.season_no,0), COALESCE(i.episode_no,0), COALESCE(h.name,''),
	     COALESCE(f.path,'')
	  FROM kodier_auftrag a
	  LEFT JOIN item i ON i.id = a.item_id
	  LEFT JOIN item st ON st.id = i.parent_id AND i.kind = 'episode'
	  LEFT JOIN item sr ON sr.id = st.parent_id
	  LEFT JOIN helfer h ON h.id = a.helfer_id
	  LEFT JOIN media_file f ON f.id = a.file_id`
	lesen := func(q string, args ...any) ([]KodierZeile, error) {
		rows, err := s.db.QueryContext(ctx, q, args...)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		var out []KodierZeile
		for rows.Next() {
			var z KodierZeile
			ziele := append(kodierZiele(&z.KodierAuftrag), &z.Kind, &z.Titel, &z.Jahr, &z.Serie, &z.Staffel,
				&z.Folge, &z.HelferName, &z.JetztPfad)
			if err := rows.Scan(ziele...); err != nil {
				return nil, err
			}
			out = append(out, z)
		}
		return out, rows.Err()
	}
	offen, err := lesen(basis + ` WHERE a.status NOT IN ` + kodierErledigt + `
	   ORDER BY CASE WHEN a.status = 'wartet' THEN 1 ELSE 0 END, a.prioritaet DESC, a.erstellt, a.id`)
	if err != nil {
		return nil, err
	}
	fertig, err := lesen(basis+` WHERE a.status IN `+kodierErledigt+` ORDER BY a.geaendert DESC, a.id LIMIT ?`, erledigt)
	if err != nil {
		return nil, err
	}
	return append(offen, fertig...), nil
}

// KodierTitelDaten: Art, Titel, Jahr, Serie, Staffel und Folge zum Titel
// eines Auftrags (für die Anzeige auf dem Helfer).
func (s *Store) KodierTitelDaten(ctx context.Context, itemID string) (kind, titel string, jahr int, serie string, staffel, folge int, err error) {
	err = s.db.QueryRowContext(ctx, `SELECT COALESCE(i.kind,''), COALESCE(i.title,''), COALESCE(i.year,0),
	     COALESCE(sr.title,''), COALESCE(i.season_no,0), COALESCE(i.episode_no,0)
	  FROM item i
	  LEFT JOIN item st ON st.id = i.parent_id AND i.kind = 'episode'
	  LEFT JOIN item sr ON sr.id = st.parent_id
	 WHERE i.id = ?`, itemID).Scan(&kind, &titel, &jahr, &serie, &staffel, &folge)
	return
}

// KodierZaehler: Aufträge je Zustand.
func (s *Store) KodierZaehler(ctx context.Context) (map[string]int, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT status, count(*) FROM kodier_auftrag GROUP BY status`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]int{}
	for rows.Next() {
		var st string
		var n int
		if err := rows.Scan(&st, &n); err != nil {
			return nil, err
		}
		out[st] = n
	}
	return out, rows.Err()
}

// KodierVerfahren hält fest, womit kodiert wurde (aus „fertig").
func (s *Store) KodierVerfahren(ctx context.Context, id, verfahren string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE kodier_auftrag SET verfahren = ? WHERE id = ?`, verfahren, id)
	return err
}

// KodierPrioritaet setzt die Priorität eines Auftrags.
func (s *Store) KodierPrioritaet(ctx context.Context, id string, p int, jetzt int64) error {
	return einerGeaendert(s.db.ExecContext(ctx, `UPDATE kodier_auftrag SET prioritaet = ?, geaendert = ? WHERE id = ?`,
		p, jetzt, id))
}

// ErrKodierNichtErledigt: Neu starten geht nur bei gescheiterten oder
// abgebrochenen Aufträgen, Entfernen nur bei erledigten.
var ErrKodierNichtErledigt = errors.New("der auftrag ist nicht gescheitert oder abgebrochen")

// KodierNeuStarten stellt einen gescheiterten oder abgebrochenen Auftrag
// wieder in die Warteschlange, mit null Versuchen.
func (s *Store) KodierNeuStarten(ctx context.Context, id string, jetzt int64) error {
	res, err := s.db.ExecContext(ctx, `UPDATE kodier_auftrag SET status = 'wartet', versuche = 0, fehler = '',
	    helfer_id = '', lease_bis = 0, anteil = 0, rest_sek = 0, verfahren = '', geaendert = ?
	  WHERE id = ? AND status IN ('fehler','abgebrochen')`, jetzt, id)
	if err != nil {
		if strings.Contains(err.Error(), "UNIQUE") {
			return ErrKodierSchonOffen
		}
		return err
	}
	if n, _ := res.RowsAffected(); n == 1 {
		return nil
	}
	if _, err := s.KodierLesen(ctx, id); err != nil {
		return err
	}
	return ErrKodierNichtErledigt
}

// KodierLoeschen entfernt einen erledigten Auftrag aus der Liste.
func (s *Store) KodierLoeschen(ctx context.Context, id string) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM kodier_auftrag WHERE id = ? AND status IN `+kodierErledigt, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 1 {
		return nil
	}
	if _, err := s.KodierLesen(ctx, id); err != nil {
		return err
	}
	return ErrKodierNichtErledigt
}

// KodierAufraeumen löscht erledigte Aufträge, die seit vor nicht mehr
// angefasst wurden.
func (s *Store) KodierAufraeumen(ctx context.Context, vor int64) (int, error) {
	res, err := s.db.ExecContext(ctx, `DELETE FROM kodier_auftrag WHERE status IN `+kodierErledigt+` AND geaendert < ?`, vor)
	if err != nil {
		return 0, err
	}
	n, _ := res.RowsAffected()
	return int(n), nil
}

// KodierDateienMitAuftrag: Dateien, für die es einen Auftrag gibt
// (offen oder in den letzten 30 Tagen erledigt) — die Regel „automatisch"
// reiht sie nicht noch einmal ein.
func (s *Store) KodierDateienMitAuftrag(ctx context.Context) (map[string]bool, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT DISTINCT file_id FROM kodier_auftrag`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]bool{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out[id] = true
	}
	return out, rows.Err()
}

// KodierWartende: wie viele Aufträge warten.
func (s *Store) KodierWartende(ctx context.Context) (int, error) {
	var n int
	err := s.db.QueryRowContext(ctx, `SELECT count(*) FROM kodier_auftrag WHERE status = 'wartet'`).Scan(&n)
	return n, err
}

// CodecDatei: eine Datei mit ihrem Bildcodec (Kandidaten fürs Neu-Kodieren).
type CodecDatei struct {
	EndungDatei
	Codec   string `json:"codec"`
	DauerMS int64  `json:"-"`
	Edition string `json:"-"`
}

// BildCodecs: alle Bildcodecs vorhandener Dateien (klein geschrieben).
func (s *Store) BildCodecs(ctx context.Context) ([]string, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT DISTINCT lower(video_codec) FROM media_file
	   WHERE video_codec IS NOT NULL AND video_codec <> '' AND missing_since IS NULL`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var c string
		if err := rows.Scan(&c); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// CodecAuswahl schränkt DateienMitBildcodec ein: Codecs (klein; nil =
// jeder), ein Titel samt Folgen ("" = alle), bestimmte Dateien (nil = alle).
type CodecAuswahl struct {
	Codecs  []string
	ItemID  string
	FileIDs []string
}

// DateienMitBildcodec: vorhandene, lesbare Dateien mit Titel und
// Bildcodec, wie in a gewählt, nach Pfad.
func (s *Store) DateienMitBildcodec(ctx context.Context, a CodecAuswahl) ([]CodecDatei, error) {
	if a.Codecs != nil && len(a.Codecs) == 0 {
		return nil, nil
	}
	var args []any
	q := `SELECT f.id, f.item_id, i.library_id, f.path, f.size_bytes, i.kind, i.title,
	             COALESCE(i.year,0), COALESCE(i.season_no,0), COALESCE(i.episode_no,0), f.part_no,
	             i.parent_id, lower(COALESCE(f.video_codec,'')), COALESCE(f.duration_ms,0), COALESCE(f.edition,'')
	        FROM media_file f JOIN item i ON i.id = f.item_id
	       WHERE f.missing_since IS NULL AND (f.defekt IS NULL OR f.defekt = '')`
	if a.Codecs != nil {
		q += ` AND lower(f.video_codec) IN (?` + strings.Repeat(",?", len(a.Codecs)-1) + `)`
		for _, c := range a.Codecs {
			args = append(args, strings.ToLower(c))
		}
	}
	if a.ItemID != "" {
		q += ` AND (i.id = ? OR i.parent_id = ?
		           OR i.parent_id IN (SELECT st.id FROM item st WHERE st.parent_id = ?))`
		args = append(args, a.ItemID, a.ItemID, a.ItemID)
	}
	if a.FileIDs != nil {
		if len(a.FileIDs) == 0 {
			return nil, nil
		}
		q += ` AND f.id IN (?` + strings.Repeat(",?", len(a.FileIDs)-1) + `)`
		for _, id := range a.FileIDs {
			args = append(args, id)
		}
	}
	q += ` ORDER BY f.path`
	rows, err := s.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []CodecDatei
	var eltern []string
	staffeln := map[string]bool{}
	for rows.Next() {
		var d CodecDatei
		var parent sql.NullString
		if err := rows.Scan(&d.FileID, &d.ItemID, &d.LibraryID, &d.Pfad, &d.Groesse, &d.Kind, &d.Titel,
			&d.Jahr, &d.Staffel, &d.Folge, &d.PartNo, &parent, &d.Codec, &d.DauerMS, &d.Edition); err != nil {
			return nil, err
		}
		if d.Kind == "episode" && parent.Valid {
			d.Serie = parent.String
			if !staffeln[parent.String] {
				staffeln[parent.String] = true
				eltern = append(eltern, parent.String)
			}
		}
		out = append(out, d)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()
	ed := make([]EndungDatei, len(out))
	for i := range out {
		ed[i] = out[i].EndungDatei
	}
	if err := s.serienNamenSetzen(ctx, ed, eltern); err != nil {
		return nil, err
	}
	for i := range out {
		out[i].EndungDatei = ed[i]
	}
	return out, nil
}
