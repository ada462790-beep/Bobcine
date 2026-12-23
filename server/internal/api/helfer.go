// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package api

// Umwandlungs-Helfer: die Seite, mit der ein Helfer spricht (Vertrag in
// internal/helferapi, Bauplan in docs/entwicklung/umwandlungs-helfer.md).
//
//	POST /api/v1/helfer/koppeln                  mit Kopplungscode, ohne Anmeldung
//	POST /api/v1/helfer/hallo                    Fähigkeiten, Pause, online
//	POST /api/v1/helfer/holen                    Auftrag samt Lease oder 204
//	POST /api/v1/helfer/abmelden                 Schlüssel ungültig, Auftrag zurück
//	GET  /api/v1/helfer/auftraege/{id}/quelle    die Datei (Range)
//	POST /api/v1/helfer/auftraege/{id}/puls      Fortschritt, Lease verlängern
//	PUT  /api/v1/helfer/auftraege/{id}/ergebnis  hochladen, nur anhängend (?ab=)
//	GET  /api/v1/helfer/auftraege/{id}/ergebnis  wie viel schon da ist
//	POST /api/v1/helfer/auftraege/{id}/fertig    SHA-256, prüfen, austauschen
//	POST /api/v1/helfer/auftraege/{id}/fehler    gescheitert
//
// Ein Helfer meldet sich nicht mit einem Benutzerkonto an, sondern mit
// „Authorization: Helfer <id>.<schluessel>". Der Server kennt nur den
// SHA-256 des Schlüssels. Ein Helfer sieht nie einen Pfad, einen Titel
// oder ein Konto — nur Auftragskennungen, die Endung der Quelle und den
// Spurplan.

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"

	"bobcine/internal/helferapi"
	"bobcine/internal/lizenz"
	"bobcine/internal/store"
	"bobcine/internal/stream"
)

// Kopplungscodes: 8 Zeichen ohne 0/O/1/I (nicht zu verwechseln), 10
// Minuten gültig, einmal. Höchstens 5 falsche Versuche je Minute und
// Absender.
const (
	koppelnAlphabet    = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"
	koppelnLaenge      = 8
	koppelnGueltig     = 10 * time.Minute
	koppelnFehlerMax   = 5
	koppelnFehlerFrist = time.Minute
	helferNameMax      = 60
	// Zuletzt gesehen höchstens so oft in die Datenbank schreiben (beim
	// Hochladen kommt alle paar Sekunden ein Stück).
	helferZuletztAbstand = 10
)

// Meldungen an Helfer und Verwaltung (Katalog: sprache).
const (
	helferUnbekanntText     = "Dieser Helfer ist nicht (mehr) gekoppelt. Bitte neu koppeln."
	helferCodeFalschText    = "Der Kopplungscode stimmt nicht oder ist abgelaufen."
	helferZuVieleText       = "Zu viele falsche Kopplungscodes. Bitte in einer Minute noch einmal."
	helferVertragText       = "Helfer und Server passen nicht zusammen. Bitte beide auf denselben Stand bringen."
	helferNichtMehrText     = "Dieser Auftrag gehört nicht (mehr) diesem Helfer."
	helferErgebnisGrossText = "Das Ergebnis ist grösser als dreimal die Quelle."
	helferStueckGrossText   = "Das Stück ist zu gross."
	helferAbAngabeText      = "Bitte ab und X-Bobcine-Gesamt angeben."
	helferNameText          = "Bitte einen Namen mit höchstens 60 Zeichen angeben."
	helferGesamtText        = "X-Bobcine-Gesamt muss für alle Stücke gleich bleiben."
)

// kodierStelle: was zum Neu-Kodieren nur im Speicher steht.
type kodierStelle struct {
	mu sync.Mutex
	// codes: Kopplungscode (ohne Bindestrich) → gültig bis.
	codes map[string]time.Time
	// fehlversuche: Absender → Zeiten falscher Kopplungscodes.
	fehlversuche map[string][]time.Time
	// nichtBei: Auftrag → Helfer, bei denen er sicher wieder scheitert
	// (Fehler mit wiederholbar=false).
	nichtBei map[string]map[string]bool
	// hochladen: eine Sperre je Auftrag, damit zwei Stücke nicht
	// gleichzeitig an dieselbe Datei anhängen.
	hochladen map[string]*sync.Mutex
	// wecker: steht auf der nächsten Lease-Frist — nur, solange ein
	// Helfer einen Auftrag hält. Kein Pollen im Leerlauf.
	wecker *time.Timer
	// Das NAS rechnet selbst (kodier_nas.go).
	nasLaeuft    bool
	nasAbbrechen func()
	nasAuftrag   string
	nasWecker    *time.Timer
	nasErkannt   []helferapi.Kodierer
	// nasOhne: Ziel-Codecs, für die das NAS keinen Kodierer hat.
	nasOhne map[string]bool
	// frei: freier Platz je Helfer beim letzten Holen.
	frei map[string]int64
	// papierkorbMu: die Liste der Dateien im Papierkorb (kodier_austausch.go).
	papierkorbMu sync.Mutex
}

func (k *kodierStelle) init() {
	if k.codes == nil {
		k.codes = map[string]time.Time{}
		k.fehlversuche = map[string][]time.Time{}
		k.nichtBei = map[string]map[string]bool{}
		k.hochladen = map[string]*sync.Mutex{}
	}
}

// kodierJetzt: die Uhr der Warteschlange in Unix-Sekunden (Tests stellen s.jetzt).
func (s *Server) kodierJetzt() int64 { return s.uhr().Unix() }

// routenHelfer hängt die Wege der Helfer und der Verwaltung an (api.go).
func (s *Server) routenHelfer(mux *http.ServeMux) {
	mux.HandleFunc("POST "+helferapi.PfadKoppeln, s.nurBekannterHost(s.helferKoppeln))
	mux.Handle("POST "+helferapi.PfadHallo, s.nurHelfer(s.helferHallo))
	mux.Handle("POST "+helferapi.PfadHolen, s.nurHelfer(s.helferHolen))
	mux.Handle("POST "+helferapi.PfadAbmelden, s.nurHelfer(s.helferAbmelden))
	mux.Handle("GET /api/v1/helfer/auftraege/{id}/quelle", s.nurHelfer(s.helferQuelle))
	mux.Handle("POST /api/v1/helfer/auftraege/{id}/puls", s.nurHelfer(s.helferPuls))
	mux.Handle("PUT /api/v1/helfer/auftraege/{id}/ergebnis", s.nurHelfer(s.helferErgebnis))
	mux.Handle("GET /api/v1/helfer/auftraege/{id}/ergebnis", s.nurHelfer(s.helferErgebnisStand))
	mux.Handle("POST /api/v1/helfer/auftraege/{id}/fertig", s.nurHelfer(s.helferFertig))
	mux.Handle("POST /api/v1/helfer/auftraege/{id}/fehler", s.nurHelfer(s.helferFehler))

	// Verwaltung: nur der Besitzer (kodier_verwaltung.go).
	owner := s.requireOwner
	mux.Handle("GET /api/v1/admin/helfer", owner(s.adminHelfer))
	mux.Handle("POST /api/v1/admin/helfer/code", owner(s.adminHelferCode))
	mux.Handle("PATCH /api/v1/admin/helfer/{id}", owner(s.adminHelferAendern))
	mux.Handle("DELETE /api/v1/admin/helfer/{id}", owner(s.adminHelferEntfernen))
	mux.Handle("GET /api/v1/admin/kodieren", owner(s.adminKodieren))
	mux.Handle("POST /api/v1/admin/kodieren", owner(s.adminKodierenEinreihen))
	mux.Handle("GET /api/v1/admin/kodieren/kandidaten", owner(s.adminKodierKandidaten))
	mux.Handle("GET /api/v1/admin/kodieren/einstellungen", owner(s.adminKodierEinstellungen))
	mux.Handle("PUT /api/v1/admin/kodieren/einstellungen", owner(s.adminKodierEinstellungenSetzen))
	mux.Handle("PATCH /api/v1/admin/kodieren/{id}", owner(s.adminKodierAendern))
	mux.Handle("POST /api/v1/admin/kodieren/{id}/neu", owner(s.adminKodierNeu))
	mux.Handle("DELETE /api/v1/admin/kodieren/{id}", owner(s.adminKodierEntfernen))
}

// schluesselHash: SHA-256 des Schlüssels, hex.
func schluesselHash(schluessel string) string {
	h := sha256.Sum256([]byte(schluessel))
	return hex.EncodeToString(h[:])
}

// nurHelfer lässt nur einen gekoppelten Helfer durch. Der Schlüssel wird
// über seinen SHA-256 in gleicher Zeit verglichen, egal wo er abweicht.
func (s *Server) nurHelfer(h func(http.ResponseWriter, *http.Request, *store.Helfer)) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rest, ok := strings.CutPrefix(r.Header.Get(helferapi.KopfAnmeldung), helferapi.AnmeldeArt+" ")
		id, schluessel, ok2 := strings.Cut(strings.TrimSpace(rest), ".")
		if !ok || !ok2 || id == "" || schluessel == "" || len(id) > 64 || len(schluessel) > 256 {
			fail(w, http.StatusUnauthorized, helferUnbekanntText)
			return
		}
		he, err := s.st.HelferLesen(r.Context(), id)
		if err != nil && !errors.Is(err, store.ErrNotFound) {
			// Die Datenbank hakt: kein 401 — sonst entkoppelte sich der
			// Helfer, obwohl sein Schlüssel gilt.
			fail(w, http.StatusServiceUnavailable, "datenbank antwortet nicht")
			return
		}
		soll := strings.Repeat("0", sha256.Size*2)
		if err == nil {
			soll = he.SchluesselHash
		}
		gleich := subtle.ConstantTimeCompare([]byte(schluesselHash(schluessel)), []byte(soll)) == 1
		if err != nil || !gleich {
			fail(w, http.StatusUnauthorized, helferUnbekanntText)
			return
		}
		if jetzt := s.kodierJetzt(); jetzt-he.Zuletzt >= helferZuletztAbstand {
			_ = s.st.HelferZuletzt(r.Context(), he.ID, jetzt)
			he.Zuletzt = jetzt
		}
		h(w, r, he)
	})
}

// helferJSON liest eine Anfrage eines Helfers. Anders als readJSON nimmt es
// unbekannte Felder hin: Ein neuerer Helfer darf mehr schicken.
func helferJSON(w http.ResponseWriter, r *http.Request, v any) bool {
	defer r.Body.Close()
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 256<<10)).Decode(v); err != nil {
		writeJSON(w, http.StatusBadRequest, errBody{
			Error: satzAnfang(tr(w, "ungültige anfrage: {fehler}", "fehler", err.Error())), Code: "ungueltige_anfrage"})
		return false
	}
	return true
}

// helferName: ein Name, wie ihn die Verwaltung führt — ohne Steuerzeichen,
// höchstens helferNameMax Zeichen.
func helferName(roh string) string {
	n := strings.TrimSpace(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, roh))
	if r := []rune(n); len(r) > helferNameMax {
		n = strings.TrimSpace(string(r[:helferNameMax]))
	}
	return n
}

// neuerCode: ein Kopplungscode aus koppelnAlphabet.
func neuerCode() string {
	b := make([]byte, koppelnLaenge)
	_, _ = rand.Read(b)
	for i := range b {
		b[i] = koppelnAlphabet[int(b[i])%len(koppelnAlphabet)] // 256 ist ein Vielfaches von 32
	}
	return string(b)
}

// codeAnzeige: „K7PM3QXD" → „K7PM-3QXD".
func codeAnzeige(c string) string { return c[:4] + "-" + c[4:] }

// codeNormal: Gross/Klein egal, Bindestriche und Leerzeichen weg.
func codeNormal(roh string) string {
	return strings.ToUpper(strings.NewReplacer("-", "", " ", "").Replace(strings.TrimSpace(roh)))
}

// kodierCodeAusstellen: ein neuer Kopplungscode (Verwaltung).
func (s *Server) kodierCodeAusstellen() (string, time.Time) {
	k := &s.kodier
	k.mu.Lock()
	defer k.mu.Unlock()
	k.init()
	jetzt := s.uhr()
	for c, bis := range k.codes {
		if !jetzt.Before(bis) {
			delete(k.codes, c)
		}
	}
	// Höchstens 20 offene Codes: wer öfter klickt, verliert die ältesten.
	for len(k.codes) >= 20 {
		var aeltester string
		for c, bis := range k.codes {
			if aeltester == "" || bis.Before(k.codes[aeltester]) {
				aeltester = c
			}
		}
		delete(k.codes, aeltester)
	}
	c := neuerCode()
	bis := jetzt.Add(koppelnGueltig)
	k.codes[c] = bis
	return c, bis
}

// kodierCodeEinloesen prüft den Code (einmal) und zählt Fehlversuche je
// Absender. zuViele: gebremst, der Code wurde gar nicht erst geprüft.
func (s *Server) kodierCodeEinloesen(code, absender string) (gueltig, zuViele bool) {
	k := &s.kodier
	k.mu.Lock()
	defer k.mu.Unlock()
	k.init()
	jetzt := s.uhr()
	frisch := k.fehlversuche[absender][:0]
	for _, t := range k.fehlversuche[absender] {
		if jetzt.Sub(t) < koppelnFehlerFrist {
			frisch = append(frisch, t)
		}
	}
	k.fehlversuche[absender] = frisch
	if len(frisch) == 0 {
		delete(k.fehlversuche, absender)
	}
	if len(frisch) >= koppelnFehlerMax {
		return false, true
	}
	bis, da := k.codes[code]
	if da {
		delete(k.codes, code) // einmal — auch wenn er gerade abgelaufen ist
	}
	if !da || !jetzt.Before(bis) {
		k.fehlversuche[absender] = append(k.fehlversuche[absender], jetzt)
		return false, false
	}
	return true, false
}

// helferKoppeln: POST /helfer/koppeln.
func (s *Server) helferKoppeln(w http.ResponseWriter, r *http.Request) {
	if !s.darf(lizenz.Helfer) {
		failFunktion(w, lizenz.Helfer)
		return
	}
	var in helferapi.KoppelnAnfrage
	if !helferJSON(w, r, &in) {
		return
	}
	gueltig, zuViele := s.kodierCodeEinloesen(codeNormal(in.Code), quelle(r))
	if zuViele {
		fail(w, http.StatusTooManyRequests, helferZuVieleText)
		return
	}
	if !gueltig {
		fail(w, http.StatusForbidden, helferCodeFalschText)
		return
	}
	if in.Vertrag != helferapi.Version {
		fail(w, http.StatusUpgradeRequired, helferVertragText)
		return
	}
	schluesselRoh := make([]byte, 32)
	_, _ = rand.Read(schluesselRoh)
	schluessel := hex.EncodeToString(schluesselRoh)
	name := helferName(in.Name)
	if name == "" {
		name = "Helfer"
	}
	fehlversucheKappen(&in.Faehigkeiten)
	faehig, _ := json.Marshal(in.Faehigkeiten)
	jetzt := s.kodierJetzt()
	h := &store.Helfer{Name: name, SchluesselHash: schluesselHash(schluessel), Faehigkeiten: string(faehig),
		Erstellt: jetzt, Zuletzt: jetzt}
	if err := s.st.HelferAnlegen(r.Context(), h); err != nil {
		failErr(w, err)
		return
	}
	// Ins Protokoll ohne Namen: Rechnernamen tragen oft den Namen einer Person.
	s.st.Log(r.Context(), "info", "umwandlung", "Umwandlungs-Helfer gekoppelt ("+stream.Bereinigt(helferName(in.System))+")")
	ok(w, helferapi.KoppelnAntwort{HelferID: h.ID, Schluessel: schluessel,
		ServerName: s.st.Setting(r.Context(), "server.name", "")})
	s.nasPlanen()
}

// fehlversucheKappen: Die Gründe kommen vom Helfer und landen in der
// Verwaltung — nur so viel, wie zur Anzeige nötig ist.
func fehlversucheKappen(f *helferapi.Faehigkeiten) {
	if len(f.Fehlversuche) > 8 {
		f.Fehlversuche = f.Fehlversuche[:8]
	}
	kurz := func(s string, n int) string {
		if r := []rune(s); len(r) > n {
			return string(r[:n]) + "…"
		}
		return s
	}
	for i := range f.Fehlversuche {
		v := &f.Fehlversuche[i]
		v.Verfahren = kurz(v.Verfahren, 20)
		v.Geraet = kurz(v.Geraet, 120)
		v.Grund = kurz(v.Grund, 20)
		v.Treiber = kurz(v.Treiber, 20)
		v.Text = kurz(v.Text, 700)
	}
}

// helferFaehigkeiten liest, was ein Helfer bei Hallo zuletzt meldete.
func helferFaehigkeiten(h *store.Helfer) helferapi.Faehigkeiten {
	var f helferapi.Faehigkeiten
	_ = json.Unmarshal([]byte(h.Faehigkeiten), &f)
	return f
}

// helferKann: Hat der Helfer einen Kodierer für diesen Ziel-Codec?
func helferKann(f helferapi.Faehigkeiten, ziel string) bool {
	for _, k := range f.Kodierer {
		for _, c := range k.Codecs {
			if c == ziel {
				return true
			}
		}
	}
	return false
}

// kodierPlatzNoetig: so viel Platz braucht ein Helfer für den Auftrag —
// Quelle + geschätztes Ergebnis (60 %) + 10 % Rand.
func kodierPlatzNoetig(a *store.KodierAuftrag) int64 {
	noetig := a.Groesse + a.Groesse*6/10
	return noetig + noetig/10
}

// kodierFreiMerken: wie viel Platz ein Helfer beim letzten Holen hatte
// (für das NAS: Kann ein bereiter Helfer den Auftrag überhaupt nehmen?).
func (s *Server) kodierFreiMerken(id string, frei int64) {
	k := &s.kodier
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.frei == nil {
		k.frei = map[string]int64{}
	}
	k.frei[id] = frei
}

// helferOnline: letzter Kontakt vor höchstens 2 × HalloSek.
func helferOnline(h *store.Helfer, jetzt int64) bool {
	return h.Zuletzt > 0 && jetzt-h.Zuletzt <= 2*helferapi.HalloSek
}

// helferHallo: POST /helfer/hallo.
func (s *Server) helferHallo(w http.ResponseWriter, r *http.Request, h *store.Helfer) {
	var in helferapi.HalloAnfrage
	if !helferJSON(w, r, &in) {
		return
	}
	if in.Vertrag != helferapi.Version {
		fail(w, http.StatusUpgradeRequired, helferVertragText)
		return
	}
	fehlversucheKappen(&in.Faehigkeiten)
	faehig, _ := json.Marshal(in.Faehigkeiten)
	grund := ""
	if in.Pausiert {
		grund = helferName(in.Grund)
	}
	if err := s.st.HelferMelden(r.Context(), h.ID, string(faehig), in.Pausiert, grund, s.kodierJetzt()); err != nil {
		failErr(w, err)
		return
	}
	ok(w, helferapi.HalloAntwort{Angehalten: h.PausiertHier, Name: h.Name,
		ServerName: s.st.Setting(r.Context(), "server.name", "")})
	// Pausiert er jetzt, darf vielleicht das NAS (kodier_nas.go).
	if in.Pausiert || h.PausiertHier {
		s.nasPlanen()
	}
}

// helferHolen: POST /helfer/holen — der älteste Auftrag mit der höchsten
// Priorität, der beim Helfer Platz hat, oder 204.
func (s *Server) helferHolen(w http.ResponseWriter, r *http.Request, h *store.Helfer) {
	if !s.darf(lizenz.Helfer) {
		failFunktion(w, lizenz.Helfer)
		return
	}
	var in helferapi.HolenAnfrage
	if !helferJSON(w, r, &in) {
		return
	}
	s.kodierFreiMerken(h.ID, in.FreiBytes)
	if h.PausiertHier {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	ctx := s.hintergrund()
	jetzt := s.kodierJetzt()
	lease := jetzt + helferapi.LeaseSek
	// Hält er schon einen (neu gestartet, Antwort verloren)? Dann diesen
	// noch einmal, mit frischer Lease.
	if a, err := s.st.KodierLaufendVon(ctx, h.ID); err == nil && a != nil && a.Status != store.KodierPruefen {
		if okPuls, _ := s.st.KodierPuls(ctx, a.ID, h.ID, store.KodierVergeben, 0, 0, "", lease, jetzt); okPuls {
			auftrag, err := s.kodierAuftragFuerHelfer(ctx, a)
			if err == nil {
				s.kodierWeckerStellen()
				ok(w, auftrag)
				return
			}
			s.kodierScheitert(ctx, a, h.ID, err)
		}
	}
	faehig := helferFaehigkeiten(h)
	k := &s.kodier
	passt := func(a *store.KodierAuftrag) bool {
		if in.FreiBytes < kodierPlatzNoetig(a) || !helferKann(faehig, a.Ziel) {
			return false
		}
		k.mu.Lock()
		defer k.mu.Unlock()
		return !k.nichtBei[a.ID][h.ID]
	}
	for versuch := 0; versuch < 10; versuch++ {
		a, err := s.st.KodierVergeben(ctx, h.ID, jetzt, lease, passt)
		if err != nil {
			failErr(w, err)
			return
		}
		if a == nil {
			break
		}
		auftrag, err := s.kodierAuftragFuerHelfer(ctx, a)
		if err != nil {
			// Datei weg, verändert, XSUB …: dieser Auftrag scheitert, der
			// nächste kommt dran.
			s.kodierScheitert(ctx, a, h.ID, err)
			continue
		}
		s.kodierWeckerStellen()
		ok(w, auftrag)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// kodierAuftragFuerHelfer: was ein Helfer über den Auftrag erfährt — nie
// ein Pfad; den Titel nur zur Anzeige.
func (s *Server) kodierAuftragFuerHelfer(ctx context.Context, a *store.KodierAuftrag) (*helferapi.Auftrag, error) {
	if _, err := s.kodierDateiUnveraendert(ctx, a); err != nil {
		return nil, err
	}
	plan, err := s.kodierSpurplan(ctx, a.Pfad)
	if err != nil {
		return nil, err
	}
	dauer := plan.dauerMS
	titel := ""
	if kind, t, jahr, serie, staffel, folge, err := s.st.KodierTitelDaten(ctx, a.ItemID); err == nil {
		titel = kodierTitel(kind, t, jahr, serie, staffel, folge)
	}
	return &helferapi.Auftrag{ID: a.ID, Endung: strings.ToLower(filepath.Ext(a.Pfad)), Titel: titel, QuelleBytes: a.Groesse,
		DauerMS: dauer, Ziel: a.Ziel, Qualitaet: s.kodierEinstellungen(ctx).Qualitaet, Spuren: plan.spuren,
		LeaseSek: helferapi.LeaseSek}, nil
}

// helferAuftrag liest den Auftrag {id} und prüft, ob er diesem Helfer
// gehört und seine Lease läuft. Sonst schreibt es 409 (oder 404) und gibt nil.
func (s *Server) helferAuftrag(w http.ResponseWriter, r *http.Request, h *store.Helfer) *store.KodierAuftrag {
	a, err := s.st.KodierLesen(r.Context(), r.PathValue("id"))
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			fail(w, http.StatusConflict, helferNichtMehrText)
			return nil
		}
		failErr(w, err)
		return nil
	}
	if a.HelferID != h.ID || !store.KodierLaeuft(a.Status) || a.Status == store.KodierPruefen ||
		a.LeaseBis < s.kodierJetzt() {
		fail(w, http.StatusConflict, helferNichtMehrText)
		return nil
	}
	return a
}

// helferQuelle: GET /helfer/auftraege/{id}/quelle — die Datei, fortsetzbar.
func (s *Server) helferQuelle(w http.ResponseWriter, r *http.Request, h *store.Helfer) {
	a := s.helferAuftrag(w, r, h)
	if a == nil {
		return
	}
	// Wie beim Abspielen: nie etwas aus dem Datenordner, auch nicht über
	// einen Verweis, der nachträglich dorthin umgebogen wurde.
	f, err := medienOeffnen(a.Pfad)
	if err != nil {
		fail(w, http.StatusGone, "die datei ist nicht mehr da")
		return
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() != a.Groesse || info.ModTime().Unix() != a.MTime {
		fail(w, http.StatusConflict, "die datei hat sich in der zwischenzeit verändert – bitte die liste neu laden")
		return
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	// Der Name zählt nur für ServeContent selbst — der Helfer bekommt ihn nicht.
	http.ServeContent(w, r, "quelle"+strings.ToLower(filepath.Ext(a.Pfad)), info.ModTime(), f)
}

// pulsSchritt: der Schritt des Helfers als Zustand des Auftrags.
func pulsSchritt(schritt string) string {
	switch schritt {
	case "laden":
		return store.KodierLaedt
	case "kodieren":
		return store.KodierKodiert
	case "hochladen":
		return store.KodierHochladen
	}
	return ""
}

// helferPuls: POST /helfer/auftraege/{id}/puls.
func (s *Server) helferPuls(w http.ResponseWriter, r *http.Request, h *store.Helfer) {
	var in helferapi.PulsAnfrage
	if !helferJSON(w, r, &in) {
		return
	}
	ctx := r.Context()
	a, err := s.st.KodierLesen(ctx, r.PathValue("id"))
	if errors.Is(err, store.ErrNotFound) || (err == nil && a.HelferID != h.ID) {
		fail(w, http.StatusConflict, helferNichtMehrText)
		return
	}
	if err != nil {
		failErr(w, err)
		return
	}
	jetzt := s.kodierJetzt()
	switch {
	case store.KodierErledigt(a.Status):
		// In der Verwaltung abgebrochen (oder schon gescheitert): aufhören.
		s.kodierEingangWeg(a.ID)
		ok(w, helferapi.PulsAntwort{Weiter: false})
		return
	case a.Status == store.KodierPruefen:
		// Der Server prüft gerade (der Helfer wartet auf „fertig"): Die
		// Lease spielt hier keine Rolle.
		ok(w, helferapi.PulsAntwort{Weiter: true})
		return
	case !store.KodierLaeuft(a.Status) || a.LeaseBis < jetzt:
		fail(w, http.StatusConflict, helferNichtMehrText)
		return
	}
	// Film gelöscht oder verändert: Der Auftrag lohnt sich nicht mehr.
	if _, err := s.kodierDateiUnveraendert(ctx, a); err != nil {
		_, _ = s.st.KodierStatus(ctx, a.ID, h.ID, store.KodierAbgebrochen, kodierFehlerText(err), jetzt)
		s.kodierEingangWeg(a.ID)
		ok(w, helferapi.PulsAntwort{Weiter: false})
		return
	}
	verfahren := helferName(in.Verfahren)
	if len(verfahren) > 20 {
		verfahren = verfahren[:20]
	}
	weiter, err := s.st.KodierPuls(ctx, a.ID, h.ID, pulsSchritt(in.Schritt), in.Anteil, in.RestSek, verfahren,
		jetzt+helferapi.LeaseSek, jetzt)
	if err != nil {
		failErr(w, err)
		return
	}
	if !weiter {
		fail(w, http.StatusConflict, helferNichtMehrText)
		return
	}
	ok(w, helferapi.PulsAntwort{Weiter: true})
}

// kodierEingang: wohin das Ergebnis eines Helfers hochgeladen wird.
func (s *Server) kodierEingang(id string) string {
	basis := s.dataDir
	if basis == "" {
		basis = os.TempDir()
	}
	return filepath.Join(basis, "helfer-eingang", id+".mkv")
}

// kodierEingangWeg löscht einen halben oder verworfenen Upload.
func (s *Server) kodierEingangWeg(id string) {
	if !gueltigeKennung(id) {
		return
	}
	_ = os.Remove(s.kodierEingang(id))
	_ = os.Remove(strings.TrimSuffix(s.kodierEingang(id), ".mkv") + ".gesamt")
	k := &s.kodier
	k.mu.Lock()
	delete(k.hochladen, id)
	k.mu.Unlock()
}

func (s *Server) hochladeSperre(id string) *sync.Mutex {
	k := &s.kodier
	k.mu.Lock()
	defer k.mu.Unlock()
	k.init()
	m := k.hochladen[id]
	if m == nil {
		m = &sync.Mutex{}
		k.hochladen[id] = m
	}
	return m
}

func dateiGroesse(p string) int64 {
	if info, err := os.Stat(p); err == nil {
		return info.Size()
	}
	return 0
}

// helferErgebnisStand: GET /helfer/auftraege/{id}/ergebnis.
func (s *Server) helferErgebnisStand(w http.ResponseWriter, r *http.Request, h *store.Helfer) {
	a := s.helferAuftrag(w, r, h)
	if a == nil {
		return
	}
	ok(w, helferapi.ErgebnisStand{Empfangen: dateiGroesse(s.kodierEingang(a.ID))})
}

// helferErgebnis: PUT /helfer/auftraege/{id}/ergebnis?ab=<Versatz> — ein
// Stück anhängen. ab muss genau die Grösse sein, die schon da ist (sonst
// 409 mit dem Stand); die ganze Datei (X-Bobcine-Gesamt) darf höchstens
// dreimal so gross sein wie die Quelle.
func (s *Server) helferErgebnis(w http.ResponseWriter, r *http.Request, h *store.Helfer) {
	defer r.Body.Close()
	a := s.helferAuftrag(w, r, h)
	if a == nil {
		return
	}
	ab, err1 := strconv.ParseInt(r.URL.Query().Get("ab"), 10, 64)
	gesamt, err2 := strconv.ParseInt(r.Header.Get(helferapi.KopfGesamt), 10, 64)
	if err1 != nil || err2 != nil || ab < 0 || gesamt <= 0 {
		fail(w, http.StatusBadRequest, helferAbAngabeText)
		return
	}
	if gesamt > a.Groesse*3 {
		fail(w, http.StatusRequestEntityTooLarge, helferErgebnisGrossText)
		return
	}
	sperre := s.hochladeSperre(a.ID)
	sperre.Lock()
	defer sperre.Unlock()
	pfad := s.kodierEingang(a.ID)
	stand := dateiGroesse(pfad)
	if ab != stand {
		writeJSON(w, http.StatusConflict, helferapi.ErgebnisStand{Empfangen: stand})
		return
	}
	// Die Gesamtgrösse gilt ab dem ersten Stück; geprüft wird der Platz nur
	// dann — eine später grössere Angabe fiele sonst durch.
	gesamtPfad := strings.TrimSuffix(pfad, ".mkv") + ".gesamt"
	if stand == 0 {
		if err := os.MkdirAll(filepath.Dir(pfad), 0o700); err != nil {
			failErr(w, err)
			return
		}
		if err := platzPruefen(filepath.Dir(pfad), gesamt, platzDatenText); err != nil {
			failErr(w, err)
			return
		}
		if err := os.WriteFile(gesamtPfad, []byte(strconv.FormatInt(gesamt, 10)), 0o600); err != nil {
			failErr(w, err)
			return
		}
	} else if b, err := os.ReadFile(gesamtPfad); err != nil || strings.TrimSpace(string(b)) != strconv.FormatInt(gesamt, 10) {
		fail(w, http.StatusConflict, helferGesamtText)
		return
	}
	erlaubt := min(int64(helferapi.StueckBytes), gesamt-stand)
	f, err := os.OpenFile(pfad, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		failErr(w, err)
		return
	}
	n, err := io.Copy(f, io.LimitReader(r.Body, erlaubt+1))
	if n > erlaubt {
		_ = f.Truncate(stand)
		f.Close()
		fail(w, http.StatusRequestEntityTooLarge, helferStueckGrossText)
		return
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	jetzt := s.kodierJetzt()
	_, _ = s.st.KodierPuls(r.Context(), a.ID, h.ID, store.KodierHochladen, a.Anteil, a.RestSek, "",
		jetzt+helferapi.LeaseSek, jetzt)
	if err != nil {
		// Abgerissen: Was angekommen ist, bleibt; der Helfer fragt nach
		// und macht dort weiter.
		writeJSON(w, http.StatusConflict, helferapi.ErgebnisStand{Empfangen: dateiGroesse(pfad)})
		return
	}
	ok(w, helferapi.ErgebnisStand{Empfangen: stand + n})
}

// helferFertig: POST /helfer/auftraege/{id}/fertig — prüfen und
// austauschen. Antwortet erst, wenn alles entschieden ist.
func (s *Server) helferFertig(w http.ResponseWriter, r *http.Request, h *store.Helfer) {
	var in helferapi.FertigAnfrage
	if !helferJSON(w, r, &in) {
		return
	}
	a := s.helferAuftrag(w, r, h)
	if a == nil {
		return
	}
	// Am Hintergrund-Kontext: Bricht der Helfer die Verbindung ab, soll
	// der Austausch nicht mittendrin stehen bleiben.
	ctx := s.hintergrund()
	err := s.kodierFertig(ctx, a, h.ID, in)
	if err == nil {
		ok(w, helferapi.FertigAntwort{Ergebnis: store.KodierFertig})
		return
	}
	var af *apiFehler
	if !errors.As(err, &af) {
		af = &apiFehler{text: "neu kodieren gescheitert: {grund}", werte: []any{"grund", stream.Bereinigt(err.Error())}}
	}
	ok(w, helferapi.FertigAntwort{Ergebnis: store.KodierFehler,
		Fehler: satzAnfang(trSprache(s.serverSprache(ctx), af.text, af.werte...))})
}

// helferFehler: POST /helfer/auftraege/{id}/fehler.
func (s *Server) helferFehler(w http.ResponseWriter, r *http.Request, h *store.Helfer) {
	var in helferapi.FehlerAnfrage
	if !helferJSON(w, r, &in) {
		return
	}
	ctx := r.Context()
	a, err := s.st.KodierLesen(ctx, r.PathValue("id"))
	if err != nil || a.HelferID != h.ID || !store.KodierLaeuft(a.Status) || a.Status == store.KodierPruefen {
		fail(w, http.StatusConflict, helferNichtMehrText)
		return
	}
	// Nicht helferName (das kürzt auf die Länge eines Namens — von „die
	// datei endet bei … statt bei …" blieb nur „die datei e").
	text := strings.TrimSpace(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, in.Text))
	if r := []rune(text); len(r) > 300 {
		text = string(r[:300])
	}
	text = stream.Bereinigt(text)
	if !in.Wiederholbar {
		k := &s.kodier
		k.mu.Lock()
		k.init()
		if k.nichtBei[a.ID] == nil {
			k.nichtBei[a.ID] = map[string]bool{}
		}
		k.nichtBei[a.ID][h.ID] = true
		k.mu.Unlock()
	}
	s.kodierEingangWeg(a.ID)
	status, err := s.st.KodierZurueck(ctx, a.ID, h.ID, true, text, text, s.kodierJetzt())
	if err != nil {
		failErr(w, err)
		return
	}
	if status == "" {
		fail(w, http.StatusConflict, helferNichtMehrText)
		return
	}
	// Ins Protokoll ohne Titel und Pfad; der Text kommt vom Helfer, der
	// keinen kennt.
	s.st.Log(ctx, "warn", "umwandlung", "Neu kodieren auf einem Helfer gescheitert: "+text)
	w.WriteHeader(http.StatusNoContent)
	s.kodierWeckerStellen()
	s.nasPlanen()
}

// helferAbmelden: POST /helfer/abmelden — der Helfer entkoppelt sich selbst.
func (s *Server) helferAbmelden(w http.ResponseWriter, r *http.Request, h *store.Helfer) {
	s.helferEntfernen(r.Context(), h.ID)
	w.WriteHeader(http.StatusNoContent)
}

// helferEntfernen: Schlüssel ungültig, laufender Auftrag zurück in die
// Warteschlange (Verwaltung und Abmelden).
func (s *Server) helferEntfernen(ctx context.Context, id string) error {
	frei, err := s.st.HelferLoeschen(ctx, id, s.kodierJetzt())
	if err != nil {
		return err
	}
	for _, a := range frei {
		s.kodierEingangWeg(a)
	}
	s.st.Log(ctx, "info", "umwandlung", fmt.Sprintf("Umwandlungs-Helfer entfernt (%d Auftrag/Aufträge zurück in der Warteschlange)", len(frei)))
	s.kodierWeckerStellen()
	s.nasPlanen()
	return nil
}
