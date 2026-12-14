// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package store

// Bewertungen 1–10 und der Abgleich mit TMDb und Trakt (Issue #10).
//
// Was hier liegt, gehört dem einen Profil:
//   - dienst_verbindung: das Token, mit dem Bobcine für dieses Profil bei
//     TMDb oder Trakt bewertet. Wie die Schlüssel für TMDb und OMDb liegt
//     es nur in der Datenbank (Datei nur für den Benutzer von Bobcine
//     lesbar, Store.Open) und geht nie über die API hinaus.
//   - bewertung_abgleich: je Dienst und Titel der Wert, der zuletzt auf
//     beiden Seiten gleich war, und der Tag dazu. Daran erkennt der
//     Abgleich, welche Seite sich seither geändert hat — ohne das spränge
//     eine Bewertung zwischen den Diensten hin und her.
//   - bewertung_ausgang: was noch an einen Dienst gehen muss (neu bewertet,
//     geändert, gelöscht). Scheitert das Senden, bleibt es hier und kommt
//     später noch einmal dran.
//   - bewertung_vorgemerkt: Bewertungen aus einem IMDb-Export zu Titeln,
//     die (noch) nicht in der Mediathek liegen und als Wunsch angelegt
//     wurden. Kommt der Titel, bekommt er die Bewertung.
//
// Zeiten nur auf den Tag, wie bei den Bewertungen selbst. Die Verwaltung
// erfährt höchstens, ob ein Profil verbunden ist (VerbundeneDienste),
// nie, was es bewertet hat.

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
)

// Die Dienste und wie mit ihnen abgeglichen wird.
const (
	DienstTMDb  = "tmdb"
	DienstTrakt = "trakt"

	ModusSenden = "senden" // nur von Bobcine zum Dienst
	ModusHolen  = "holen"  // nur vom Dienst zu Bobcine
	ModusBeides = "beides"
)

// DienstGueltig: ein Dienst, mit dem Bobcine Bewertungen abgleicht.
func DienstGueltig(d string) bool { return d == DienstTMDb || d == DienstTrakt }

// ModusGueltig: senden, holen oder beides.
func ModusGueltig(m string) bool { return m == ModusSenden || m == ModusHolen || m == ModusBeides }

func bewertungDiensteNachruesten(db *sql.DB) error {
	for _, stmt := range []string{
		`CREATE TABLE IF NOT EXISTS dienst_verbindung (
		   account_id   TEXT NOT NULL REFERENCES account(id) ON DELETE CASCADE,
		   dienst       TEXT NOT NULL,                  -- tmdb | trakt
		   modus        TEXT NOT NULL DEFAULT 'beides', -- senden | holen | beides
		   token        TEXT NOT NULL,                  -- TMDb: session_id, Trakt: access_token
		   erneuern     TEXT NOT NULL DEFAULT '',       -- Trakt: refresh_token
		   ablauf       INTEGER NOT NULL DEFAULT 0,     -- Trakt: bis wann das Token gilt (Unix)
		   konto        TEXT NOT NULL DEFAULT '',       -- Kennung des Kontos beim Dienst
		   konto_name   TEXT NOT NULL DEFAULT '',       -- Name des Kontos (nur für das Profil selbst)
		   verbunden_am INTEGER NOT NULL,               -- Tag
		   geholt_am    INTEGER NOT NULL DEFAULT 0,     -- Tag des letzten Holens
		   fehler       TEXT NOT NULL DEFAULT '',
		   PRIMARY KEY (account_id, dienst))`,
		`CREATE TABLE IF NOT EXISTS bewertung_abgleich (
		   account_id TEXT NOT NULL REFERENCES account(id) ON DELETE CASCADE,
		   dienst     TEXT NOT NULL,
		   schluessel TEXT NOT NULL,                    -- movie:tmdb:603, series:imdb:tt…
		   wert       INTEGER NOT NULL,                 -- 1..10
		   zeit       INTEGER NOT NULL,                 -- Tag
		   PRIMARY KEY (account_id, dienst, schluessel))`,
		`CREATE TABLE IF NOT EXISTS bewertung_ausgang (
		   account_id TEXT NOT NULL REFERENCES account(id) ON DELETE CASCADE,
		   dienst     TEXT NOT NULL,
		   schluessel TEXT NOT NULL,
		   art        TEXT NOT NULL,                    -- movie | series
		   tmdb_id    TEXT NOT NULL DEFAULT '',
		   imdb_id    TEXT NOT NULL DEFAULT '',
		   wert       INTEGER NOT NULL,                 -- 1..10, 0 = löschen
		   tag        INTEGER NOT NULL,                 -- Tag der Bewertung
		   versuche   INTEGER NOT NULL DEFAULT 0,
		   naechster  INTEGER NOT NULL DEFAULT 0,       -- frühestens (Unix, volle Stunde), 0 = sofort
		   PRIMARY KEY (account_id, dienst, schluessel))`,
		`CREATE INDEX IF NOT EXISTS bewertung_ausgang_faellig ON bewertung_ausgang (naechster)`,
		`CREATE TABLE IF NOT EXISTS bewertung_vorgemerkt (
		   account_id TEXT NOT NULL REFERENCES account(id) ON DELETE CASCADE,
		   imdb_id    TEXT NOT NULL,
		   wert       INTEGER NOT NULL,
		   tag        INTEGER NOT NULL,
		   PRIMARY KEY (account_id, imdb_id))`,
	} {
		if _, err := db.Exec(stmt); err != nil {
			return err
		}
	}
	return nil
}

// bewertungAufZehn: Stand 23. Bis dahin hiess die Spalte rating.stars und
// hielt 1 bis 5 Sterne; jetzt heisst sie rating.rating und hält 1 bis 10.
// Umbenennen und Verdoppeln geschehen in einer Transaktion: Danach gibt
// es die Spalte „stars" nicht mehr, und ein zweiter Aufruf tut nichts —
// eine Bewertung wird nie zweimal verdoppelt, auch nicht, wenn der Umbau
// danach abbricht und beim nächsten Start von vorn beginnt.
func bewertungAufZehn(db *sql.DB) error {
	t, err := db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = t.Rollback() }()
	alt, err := spalteDa(t, "rating", "stars")
	if err != nil || !alt {
		return err
	}
	for _, q := range []string{
		`ALTER TABLE rating RENAME COLUMN stars TO rating`,
		// Gilt für jedes Konto gleich und liest nichts aus.
		`UPDATE rating SET rating = rating * 2 WHERE rating BETWEEN 1 AND 5 AND account_id IS NOT NULL`,
	} {
		if _, err := t.Exec(q); err != nil {
			return fmt.Errorf("bewertungen auf 1 bis 10: %w", err)
		}
	}
	return t.Commit()
}

// spalteDa: ob die Tabelle die Spalte hat.
func spalteDa(t *sql.Tx, tabelle, spalte string) (bool, error) {
	rows, err := t.Query(`SELECT name FROM pragma_table_info(?)`, tabelle)
	if err != nil {
		return false, err
	}
	defer rows.Close()
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			return false, err
		}
		if n == spalte {
			return true, nil
		}
	}
	return false, rows.Err()
}

// ---------------------------------------------------------------- Verbindungen

// DienstVerbindung: ein Profil ist mit TMDb oder Trakt verbunden. Token
// und Erneuern sind Geheimnisse — sie gehen nie über die API hinaus.
type DienstVerbindung struct {
	Dienst      string
	Modus       string
	Token       string
	Erneuern    string
	Ablauf      int64
	Konto       string
	KontoName   string
	VerbundenAm int64
	GeholtAm    int64
	Fehler      string
}

// Senden: Bewertungen aus Bobcine gehen an den Dienst.
func (v DienstVerbindung) Senden() bool { return v.Modus != ModusHolen }

// Holen: Bewertungen vom Dienst kommen nach Bobcine.
func (v DienstVerbindung) Holen() bool { return v.Modus != ModusSenden }

// DienstVerbinden legt die Verbindung an oder ersetzt sie (neues Token).
// Was vorher mit einem anderen Konto beim Dienst abgeglichen war, gilt
// dabei nicht mehr.
func (s *Store) DienstVerbinden(ctx context.Context, accountID string, v DienstVerbindung) error {
	if !DienstGueltig(v.Dienst) {
		return fmt.Errorf("unbekannter dienst %q", v.Dienst)
	}
	if !ModusGueltig(v.Modus) {
		v.Modus = ModusBeides
	}
	return s.tx(ctx, func(t *sql.Tx) error {
		var altKonto string
		err := t.QueryRowContext(ctx, `SELECT konto FROM dienst_verbindung WHERE account_id = ? AND dienst = ?`,
			accountID, v.Dienst).Scan(&altKonto)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		if err == nil && altKonto != v.Konto {
			for _, q := range []string{
				`DELETE FROM bewertung_abgleich WHERE account_id = ? AND dienst = ?`,
				`DELETE FROM bewertung_ausgang WHERE account_id = ? AND dienst = ?`,
			} {
				if _, err := t.ExecContext(ctx, q, accountID, v.Dienst); err != nil {
					return err
				}
			}
		}
		_, err = t.ExecContext(ctx,
			`INSERT INTO dienst_verbindung (account_id, dienst, modus, token, erneuern, ablauf, konto, konto_name,
			                                verbunden_am, geholt_am, fehler)
			 VALUES (?,?,?,?,?,?,?,?,?,0,'')
			 ON CONFLICT (account_id, dienst) DO UPDATE SET
			   modus = excluded.modus, token = excluded.token, erneuern = excluded.erneuern,
			   ablauf = excluded.ablauf, konto = excluded.konto, konto_name = excluded.konto_name,
			   verbunden_am = excluded.verbunden_am, geholt_am = 0, fehler = ''`,
			accountID, v.Dienst, v.Modus, v.Token, v.Erneuern, v.Ablauf, v.Konto, v.KontoName, heute())
		return err
	})
}

const verbindungSpalten = `dienst, modus, token, erneuern, ablauf, konto, konto_name, verbunden_am, geholt_am, fehler`

func verbindungLesen(sc interface{ Scan(...any) error }) (DienstVerbindung, error) {
	var v DienstVerbindung
	err := sc.Scan(&v.Dienst, &v.Modus, &v.Token, &v.Erneuern, &v.Ablauf, &v.Konto, &v.KontoName, &v.VerbundenAm,
		&v.GeholtAm, &v.Fehler)
	return v, err
}

// DienstVerbindung: die Verbindung dieses Profils mit dem Dienst
// (ErrNotFound, wenn es keine gibt).
func (s *Store) DienstVerbindung(ctx context.Context, accountID, dienst string) (*DienstVerbindung, error) {
	v, err := verbindungLesen(s.db.QueryRowContext(ctx,
		`SELECT `+verbindungSpalten+` FROM dienst_verbindung WHERE account_id = ? AND dienst = ?`, accountID, dienst))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &v, nil
}

// DienstVerbindungen: alle Verbindungen dieses Profils.
func (s *Store) DienstVerbindungen(ctx context.Context, accountID string) ([]DienstVerbindung, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT `+verbindungSpalten+` FROM dienst_verbindung WHERE account_id = ? ORDER BY dienst`, accountID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []DienstVerbindung{}
	for rows.Next() {
		v, err := verbindungLesen(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

// DienstModusSetzen: senden, holen oder beides.
func (s *Store) DienstModusSetzen(ctx context.Context, accountID, dienst, modus string) error {
	if !ModusGueltig(modus) {
		return fmt.Errorf("unbekannter modus %q", modus)
	}
	res, err := s.db.ExecContext(ctx,
		`UPDATE dienst_verbindung SET modus = ? WHERE account_id = ? AND dienst = ?`, modus, accountID, dienst)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// DienstTokenSetzen: ein erneuertes Token (Trakt).
func (s *Store) DienstTokenSetzen(ctx context.Context, accountID, dienst, token, erneuern string, ablauf int64) error {
	_, err := s.db.ExecContext(ctx,
		`UPDATE dienst_verbindung SET token = ?, erneuern = ?, ablauf = ? WHERE account_id = ? AND dienst = ?`,
		token, erneuern, ablauf, accountID, dienst)
	return err
}

// DienstGeholt: der Abgleich ist durch (fehler leer) oder gescheitert.
// Gezählt wird der Tag, an dem es versucht wurde — auch ein Fehler
// wartet bis morgen oder bis „Jetzt abgleichen".
func (s *Store) DienstGeholt(ctx context.Context, accountID, dienst, fehler string) error {
	_, err := s.db.ExecContext(ctx,
		`UPDATE dienst_verbindung SET geholt_am = ?, fehler = ? WHERE account_id = ? AND dienst = ?`,
		heute(), fehler, accountID, dienst)
	return err
}

// DienstFehler: nur die Meldung (etwa „beim Dienst abgemeldet").
func (s *Store) DienstFehler(ctx context.Context, accountID, dienst, fehler string) error {
	_, err := s.db.ExecContext(ctx,
		`UPDATE dienst_verbindung SET fehler = ? WHERE account_id = ? AND dienst = ?`, fehler, accountID, dienst)
	return err
}

// DienstTrennen löscht die Verbindung samt allem, was am Dienst hing.
func (s *Store) DienstTrennen(ctx context.Context, accountID, dienst string) error {
	return s.tx(ctx, func(t *sql.Tx) error {
		for _, q := range []string{
			`DELETE FROM dienst_verbindung WHERE account_id = ? AND dienst = ?`,
			`DELETE FROM bewertung_abgleich WHERE account_id = ? AND dienst = ?`,
			`DELETE FROM bewertung_ausgang WHERE account_id = ? AND dienst = ?`,
		} {
			if _, err := t.ExecContext(ctx, q, accountID, dienst); err != nil {
				return err
			}
		}
		return nil
	})
}

// VerbundeneDienste: je Profil, mit welchen Diensten es verbunden ist —
// für die Verwaltung. Nur das; keine Bewertung, kein Konto beim Dienst.
func (s *Store) VerbundeneDienste(ctx context.Context) (map[string][]string, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT account_id, dienst FROM dienst_verbindung ORDER BY dienst`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string][]string{}
	for rows.Next() {
		var a, d string
		if err := rows.Scan(&a, &d); err != nil {
			return nil, err
		}
		out[a] = append(out[a], d)
	}
	return out, rows.Err()
}

// DienstFaellig: eine Verbindung, die heute noch nicht geholt hat.
type DienstFaellig struct {
	AccountID string
	Dienst    string
}

// DienstHolenFaellig: Verbindungen, die holen sollen und heute noch nicht
// geholt haben.
func (s *Store) DienstHolenFaellig(ctx context.Context) ([]DienstFaellig, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT account_id, dienst FROM dienst_verbindung WHERE modus != 'senden' AND geholt_am < ?
		  ORDER BY geholt_am`, heute())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []DienstFaellig
	for rows.Next() {
		var f DienstFaellig
		if err := rows.Scan(&f.AccountID, &f.Dienst); err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

// ---------------------------------------------------------------- Titel und Kennungen

// AbgleichSchluessel: woran ein Titel bei allen Diensten wiedererkannt
// wird — die TMDb-Kennung, sonst die IMDb-Kennung. Leer, wenn er keine hat.
func AbgleichSchluessel(art, tmdbID, imdbID string) string {
	switch {
	case art != "movie" && art != "series":
		return ""
	case tmdbID != "":
		return art + ":tmdb:" + tmdbID
	case imdbID != "":
		return art + ":imdb:" + imdbID
	}
	return ""
}

// TitelKennung: ein Film oder eine Serie mit den Kennungen.
type TitelKennung struct {
	ItemID string
	Art    string // movie | series | episode
	TMDbID string
	IMDbID string
	Titel  string
	Jahr   int
}

// Schluessel: AbgleichSchluessel des Titels.
func (k TitelKennung) Schluessel() string { return AbgleichSchluessel(k.Art, k.TMDbID, k.IMDbID) }

// TitelKennungen: alle Filme und Serien mit TMDb- oder IMDb-Kennung. Für
// den Abgleich: die Einträge eines Dienstes werden damit Titeln
// zugeordnet. Nur Datenbank, keine Platte der Mediathek.
func (s *Store) TitelKennungen(ctx context.Context) ([]TitelKennung, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, kind, COALESCE(tmdb_id, ''), COALESCE(imdb_id, ''), title, COALESCE(year, 0) FROM item
		  WHERE kind IN ('movie','series') AND (COALESCE(tmdb_id, '') != '' OR COALESCE(imdb_id, '') != '')
		  ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []TitelKennung
	for rows.Next() {
		var k TitelKennung
		if err := rows.Scan(&k.ItemID, &k.Art, &k.TMDbID, &k.IMDbID, &k.Titel, &k.Jahr); err != nil {
			return nil, err
		}
		out = append(out, k)
	}
	return out, rows.Err()
}

// TitelKennungVon: die Kennungen eines Titels.
func (s *Store) TitelKennungVon(ctx context.Context, itemID string) (TitelKennung, error) {
	k := TitelKennung{ItemID: itemID}
	err := s.db.QueryRowContext(ctx,
		`SELECT kind, COALESCE(tmdb_id, ''), COALESCE(imdb_id, ''), title, COALESCE(year, 0) FROM item WHERE id = ?`, itemID).
		Scan(&k.Art, &k.TMDbID, &k.IMDbID, &k.Titel, &k.Jahr)
	if errors.Is(err, sql.ErrNoRows) {
		return k, ErrNotFound
	}
	return k, err
}

// TitelNachIMDb: die Titel (auch Folgen) zu IMDb-Kennungen.
func (s *Store) TitelNachIMDb(ctx context.Context, ids []string) (map[string][]TitelKennung, error) {
	out := map[string][]TitelKennung{}
	for len(ids) > 0 {
		n := min(len(ids), 400)
		teil := ids[:n]
		ids = ids[n:]
		rows, err := s.db.QueryContext(ctx,
			`SELECT id, kind, COALESCE(tmdb_id, ''), imdb_id, title, COALESCE(year, 0) FROM item
			  WHERE imdb_id IN (`+placeholders(len(teil))+`) AND kind IN ('movie','series','episode')
			  ORDER BY id`, toAny(teil)...)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var k TitelKennung
			if err := rows.Scan(&k.ItemID, &k.Art, &k.TMDbID, &k.IMDbID, &k.Titel, &k.Jahr); err != nil {
				rows.Close()
				return nil, err
			}
			out[k.IMDbID] = append(out[k.IMDbID], k)
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return nil, err
		}
	}
	return out, nil
}

// EigeneBewertung: eine Bewertung dieses Profils samt Kennungen des Titels.
type EigeneBewertung struct {
	TitelKennung
	Wert int
	Tag  int64
}

// BewertungenMitKennung: die eigenen Bewertungen an Filmen und Serien.
func (s *Store) BewertungenMitKennung(ctx context.Context, accountID string) ([]EigeneBewertung, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT i.id, i.kind, COALESCE(i.tmdb_id, ''), COALESCE(i.imdb_id, ''), i.title, COALESCE(i.year, 0),
		        r.rating, r.updated_at
		   FROM rating r JOIN item i ON i.id = r.item_id
		  WHERE r.account_id = ? AND i.kind IN ('movie','series')
		  ORDER BY r.updated_at, i.id`, accountID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []EigeneBewertung
	for rows.Next() {
		var b EigeneBewertung
		if err := rows.Scan(&b.ItemID, &b.Art, &b.TMDbID, &b.IMDbID, &b.Titel, &b.Jahr, &b.Wert, &b.Tag); err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

// BewertungUebernehmen setzt eine Bewertung von aussen (IMDb, TMDb,
// Trakt) mit dem Tag, an dem sie dort entstand. ueberschreiben: auch eine
// bestehende ersetzen; sonst bleibt sie. Ob sie im Haushalt geteilt ist,
// bleibt bei einer bestehenden, wie es war; eine neue folgt teilen.
// geaendert: ob sich etwas geändert hat.
func (s *Store) BewertungUebernehmen(ctx context.Context, accountID, itemID string, wert int, tag int64,
	teilen, ueberschreiben bool) (geaendert bool, err error) {
	if wert < BewertungMin || wert > BewertungMax {
		return false, fmt.Errorf("bewertung %d ausserhalb von 1 bis 10", wert)
	}
	if tag <= 0 || tag > heute() {
		tag = heute()
	}
	tag = tag / 86400 * 86400
	q := `INSERT OR IGNORE INTO rating (account_id, item_id, rating, shared, updated_at) VALUES (?,?,?,?,?)`
	if ueberschreiben {
		q = `INSERT INTO rating (account_id, item_id, rating, shared, updated_at) VALUES (?,?,?,?,?)
		     ON CONFLICT (account_id, item_id) DO UPDATE SET rating = excluded.rating, updated_at = excluded.updated_at
		      WHERE rating.rating != excluded.rating`
	}
	res, err := s.db.ExecContext(ctx, q, accountID, itemID, wert, b2i(teilen), tag)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

// ---------------------------------------------------------------- Abgleich-Stand

// AbgleichWert: der Wert, der zuletzt bei Bobcine und dem Dienst gleich
// war, und der Tag dazu.
type AbgleichWert struct {
	Wert int
	Tag  int64
}

// AbgleichStand: alles, was mit dem Dienst zuletzt gleich war.
func (s *Store) AbgleichStand(ctx context.Context, accountID, dienst string) (map[string]AbgleichWert, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT schluessel, wert, zeit FROM bewertung_abgleich WHERE account_id = ? AND dienst = ?`, accountID, dienst)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]AbgleichWert{}
	for rows.Next() {
		var k string
		var w AbgleichWert
		if err := rows.Scan(&k, &w.Wert, &w.Tag); err != nil {
			return nil, err
		}
		out[k] = w
	}
	return out, rows.Err()
}

// AbgleichMerken: Bobcine und der Dienst sind sich für diesen Titel
// einig (wert 0: beide haben keine Bewertung).
func (s *Store) AbgleichMerken(ctx context.Context, accountID, dienst, schluessel string, wert int) error {
	if wert <= 0 {
		_, err := s.db.ExecContext(ctx,
			`DELETE FROM bewertung_abgleich WHERE account_id = ? AND dienst = ? AND schluessel = ?`,
			accountID, dienst, schluessel)
		return err
	}
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO bewertung_abgleich (account_id, dienst, schluessel, wert, zeit) VALUES (?,?,?,?,?)
		 ON CONFLICT (account_id, dienst, schluessel) DO UPDATE SET wert = excluded.wert, zeit = excluded.zeit`,
		accountID, dienst, schluessel, wert, heute())
	return err
}

// ---------------------------------------------------------------- Ausgang

// AusgangEintrag: eine Bewertung, die noch an einen Dienst gehen muss.
type AusgangEintrag struct {
	AccountID  string
	Dienst     string
	Schluessel string
	Art        string
	TMDbID     string
	IMDbID     string
	Wert       int // 0 = beim Dienst löschen
	Tag        int64
	Versuche   int
}

// AusgangEintragen: Diese Bewertung muss an den Dienst. Ein älterer,
// noch nicht gesendeter Wert für denselben Titel wird ersetzt.
func (s *Store) AusgangEintragen(ctx context.Context, e AusgangEintrag) error {
	if e.Tag <= 0 {
		e.Tag = heute()
	}
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO bewertung_ausgang (account_id, dienst, schluessel, art, tmdb_id, imdb_id, wert, tag, versuche, naechster)
		 VALUES (?,?,?,?,?,?,?,?,0,0)
		 ON CONFLICT (account_id, dienst, schluessel) DO UPDATE SET
		   art = excluded.art, tmdb_id = excluded.tmdb_id, imdb_id = excluded.imdb_id,
		   wert = excluded.wert, tag = excluded.tag, versuche = 0, naechster = 0`,
		e.AccountID, e.Dienst, e.Schluessel, e.Art, e.TMDbID, e.IMDbID, e.Wert, e.Tag)
	return err
}

// AusgangFaellig: was jetzt gesendet werden darf, über alle Profile —
// jede Zeile geht nur an den Dienst des Profils, dem sie gehört.
func (s *Store) AusgangFaellig(ctx context.Context, n int) ([]AusgangEintrag, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT account_id, dienst, schluessel, art, tmdb_id, imdb_id, wert, tag, versuche
		   FROM bewertung_ausgang WHERE naechster <= ? ORDER BY naechster LIMIT ?`, time.Now().Unix(), n)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []AusgangEintrag
	for rows.Next() {
		var e AusgangEintrag
		if err := rows.Scan(&e.AccountID, &e.Dienst, &e.Schluessel, &e.Art, &e.TMDbID, &e.IMDbID,
			&e.Wert, &e.Tag, &e.Versuche); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// AusgangOffen: ob überhaupt etwas wartet (auch später fällig).
func (s *Store) AusgangOffen(ctx context.Context) bool {
	var x int
	err := s.db.QueryRowContext(ctx, `SELECT 1 FROM bewertung_ausgang LIMIT 1`).Scan(&x)
	return err == nil
}

// AusgangZahl: wie viele Bewertungen dieses Profils noch an den Dienst müssen.
func (s *Store) AusgangZahl(ctx context.Context, accountID, dienst string) int {
	var n int
	_ = s.db.QueryRowContext(ctx,
		`SELECT count(*) FROM bewertung_ausgang WHERE account_id = ? AND dienst = ?`, accountID, dienst).Scan(&n)
	return n
}

// AusgangErledigt: gesendet. Nur wenn inzwischen kein neuerer Wert
// eingetragen wurde — der bleibt dann stehen.
func (s *Store) AusgangErledigt(ctx context.Context, e AusgangEintrag) error {
	_, err := s.db.ExecContext(ctx,
		`DELETE FROM bewertung_ausgang WHERE account_id = ? AND dienst = ? AND schluessel = ? AND wert = ?`,
		e.AccountID, e.Dienst, e.Schluessel, e.Wert)
	return err
}

// AusgangVerschieben: Senden gescheitert — frühestens um naechster wieder
// (auf die volle Stunde aufgerundet: wann genau jemand bewertet hat,
// soll auch hier nicht stehen).
func (s *Store) AusgangVerschieben(ctx context.Context, e AusgangEintrag, naechster time.Time) error {
	um := naechster.Truncate(time.Hour).Add(time.Hour).Unix()
	_, err := s.db.ExecContext(ctx,
		`UPDATE bewertung_ausgang SET versuche = versuche + 1, naechster = ?
		  WHERE account_id = ? AND dienst = ? AND schluessel = ? AND wert = ?`,
		um, e.AccountID, e.Dienst, e.Schluessel, e.Wert)
	return err
}

// ---------------------------------------------------------------- Vorgemerkt (IMDb → Wunsch)

// BewertungVormerken: Bewertung zu einem Titel, der noch nicht in der
// Mediathek liegt. Kommt er, bekommt er sie (VorgemerkteEinloesen).
func (s *Store) BewertungVormerken(ctx context.Context, accountID, imdbID string, wert int, tag int64) error {
	if wert < BewertungMin || wert > BewertungMax || strings.TrimSpace(imdbID) == "" {
		return nil
	}
	if tag <= 0 || tag > heute() {
		tag = heute()
	}
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO bewertung_vorgemerkt (account_id, imdb_id, wert, tag) VALUES (?,?,?,?)
		 ON CONFLICT (account_id, imdb_id) DO UPDATE SET wert = excluded.wert, tag = excluded.tag`,
		accountID, imdbID, wert, tag/86400*86400)
	return err
}

// VorgemerkteEinloesen: Vorgemerkte Bewertungen, deren Titel inzwischen
// da ist, werden zu Bewertungen (eine bestehende bleibt). Läuft über alle
// Profile; jede Zeile wird nur zur Bewertung ihres eigenen Profils.
// Gibt die Profile zurück, die eine neue Bewertung bekommen haben.
func (s *Store) VorgemerkteEinloesen(ctx context.Context) (map[string][]string, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT v.account_id, v.imdb_id, v.wert, v.tag, i.id
		   FROM bewertung_vorgemerkt v
		   JOIN item i ON i.imdb_id = v.imdb_id AND i.kind IN ('movie','series')
		  ORDER BY v.account_id, i.id`)
	if err != nil {
		return nil, err
	}
	type zeile struct {
		konto, imdb, item string
		wert              int
		tag               int64
	}
	var z []zeile
	for rows.Next() {
		var x zeile
		if err := rows.Scan(&x.konto, &x.imdb, &x.wert, &x.tag, &x.item); err != nil {
			rows.Close()
			return nil, err
		}
		z = append(z, x)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, err
	}
	neu := map[string][]string{}
	for _, x := range z {
		if ok, err := s.BewertungUebernehmen(ctx, x.konto, x.item, x.wert, x.tag, false, false); err != nil {
			return neu, err
		} else if ok {
			neu[x.konto] = append(neu[x.konto], x.item)
		}
		if _, err := s.db.ExecContext(ctx,
			`DELETE FROM bewertung_vorgemerkt WHERE account_id = ? AND imdb_id = ?`, x.konto, x.imdb); err != nil {
			return neu, err
		}
	}
	return neu, nil
}

// VorgemerktDa: ob irgendein Profil Bewertungen vorgemerkt hat — damit
// VorgemerkteEinloesen nur läuft, wenn es etwas zu tun gibt.
func (s *Store) VorgemerktDa(ctx context.Context) bool {
	var x int
	return s.db.QueryRowContext(ctx, `SELECT 1 FROM bewertung_vorgemerkt LIMIT 1`).Scan(&x) == nil
}
