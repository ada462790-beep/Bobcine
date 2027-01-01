// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package api

// Updates in der Verwaltung: Bobcine sieht nach, ob es
// eine neuere Fassung gibt, sagt es dem Besitzer, und setzt sie auf
// Wunsch selbst ein — von Hand oder nachts von selbst, aber nie, während
// jemand schaut.
//
// Der Besitzer sieht hier Versionen, Zeiten und ein Protokoll der
// Aktualisierungen. Wer wann was geschaut hat, steht nirgends — die
// Entscheidung „jemand schaut gerade" fällt an der Zahl der laufenden
// Wiedergaben, nicht an Namen.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"bobcine/internal/umgebung"
	"bobcine/internal/update"
)

// StandardUpdateRepo: das öffentliche Release-Repository. Dort liegen nur
// die fertigen Programme, Prüfsummen und Unterschriften — kein Quelltext.
// Das Code-Repository kann so privat sein, und Server finden ihre Updates
// trotzdem ohne Token. BOBCINE_UPDATE_REPO (owner/name) nimmt ein anderes.
const StandardUpdateRepo = "ada462790-beep/bobcine-releases"

// fruehereUpdateRepos: Dort erschienen die Fassungen bis v0.1.43. Solange
// es das Release-Repository noch nicht gibt (GitHub antwortet 404), sieht
// der Server hier nach. Gilt nur ohne BOBCINE_UPDATE_REPO.
var fruehereUpdateRepos = []string{"ada462790-beep/bobcine"}

// repoMuster: owner/name, wie GitHub sie erlaubt.
var repoMuster = regexp.MustCompile(`^[A-Za-z0-9](?:[A-Za-z0-9-]{0,38})/[A-Za-z0-9._-]{1,100}$`)

var repoWarnung sync.Once

// updateRepo: wo der Server nach Updates sieht, und wo sonst noch.
func updateRepo() (repo string, ersatz []string) {
	if r := strings.TrimSpace(umgebung.Wert("BOBCINE_UPDATE_REPO")); r != "" {
		if repoMuster.MatchString(r) {
			return r, nil
		}
		// Ein Tippfehler soll die Updates nicht stilllegen. Gemeldet wird
		// einmal, nicht bei jedem Blick auf die Seite.
		repoWarnung.Do(func() {
			slog.Warn("BOBCINE_UPDATE_REPO ist keine owner/name-Angabe, Updates kommen aus dem Standard-Repository",
				"angabe", r, "standard", StandardUpdateRepo)
		})
	}
	return StandardUpdateRepo, fruehereUpdateRepos
}

// NeuesAbbild ist das Docker-Abbild unter dem heutigen Namen.
const NeuesAbbild = "ghcr.io/ada462790-beep/bobcine"

// altesAbbild: Das Abbild trägt in BOBCINE_ABBILD den Namen, unter dem es
// geschoben wurde (abbilder.yml baut es unter allen Namen, unter den alten
// — bobine, lumen-media — mit diesem Vermerk). Ohne Vermerk (selbst gebaut)
// gilt es als neu. Zurück kommt der alte Name ohne Tag, sonst leer.
func altesAbbild() string {
	roh := strings.TrimSpace(umgebung.Wert("BOBCINE_ABBILD"))
	a := strings.ToLower(roh)
	if strings.Contains(a, "/lumen-media") || strings.HasSuffix(a, "/lumen") || strings.HasSuffix(a, "/bobine") {
		return roh
	}
	return ""
}

// updateEinstellung ist, was der Besitzer festlegt.
type updateEinstellung struct {
	// Pruefen: "aus" oder "taeglich".
	Pruefen string `json:"pruefen"`
	// PruefZeit: "HH:MM", wann täglich nachgesehen wird.
	PruefZeit string `json:"pruefZeit"`
	// Auto: "aus" oder "fenster" — von selbst aktualisieren, aber nur im Fenster.
	Auto string `json:"auto"`
	// FensterVon/FensterBis: "HH:MM", z. B. 03:00–05:00.
	FensterVon string `json:"fensterVon"`
	FensterBis string `json:"fensterBis"`
}

func (e updateEinstellung) mitVorgaben() updateEinstellung {
	if e.Pruefen == "" {
		e.Pruefen = "taeglich"
	}
	if e.PruefZeit == "" {
		e.PruefZeit = "04:00"
	}
	if e.Auto == "" {
		e.Auto = "aus"
	}
	if e.FensterVon == "" {
		e.FensterVon = "03:00"
	}
	if e.FensterBis == "" {
		e.FensterBis = "05:00"
	}
	return e
}

// updateEintrag ist eine Zeile im Aktualisierungs-Protokoll.
type updateEintrag struct {
	At       time.Time `json:"at"`
	Von      string    `json:"von"`
	Nach     string    `json:"nach"`
	Ergebnis string    `json:"ergebnis"` // "ok", "fehler", "verschoben"
	Notiz    string    `json:"notiz,omitempty"`
	Auto     bool      `json:"auto"`
	// Behoben: ein Fehler, nach dem ein späteres Update gelang. Er bleibt
	// im Verlauf stehen, gilt aber nicht mehr als offener Fehler.
	Behoben bool `json:"behoben,omitempty"`
}

// updateStand hält, was der letzte Blick auf GitHub ergeben hat.
type updateStand struct {
	mu       sync.Mutex
	geprueft time.Time
	neueste  *update.Release
	fehler   string
	laeuft   bool // gerade ein Einsetzen im Gang
	// tokenUngueltig: GitHub hat das Token beim letzten Prüfen abgelehnt.
	tokenUngueltig bool
	verschoben     time.Time
	// akt: der letzte Auftrag an den Aktualisierer (aktualisierer.go).
	akt aktStand
}

var updStand updateStand

func (s *Server) updatePruefer() *update.Pruefer {
	// Ein Token aus der Verwaltung hat Vorrang vor BOBCINE_GITHUB_TOKEN:
	// Ist das aus der docker-compose.yml abgelaufen, lässt es
	// sich so ersetzen, ohne den Container anzufassen. Vorher galt das
	// alte aus der Umgebung weiter, und das Feld war gesperrt.
	token := s.st.Setting(context.Background(), "update.token", "")
	if token == "" {
		token = umgebung.Wert("BOBCINE_GITHUB_TOKEN")
	}
	// BOBCINE_UPDATE_API zeigt auf einen anderen Server — zum Ausprobieren
	// des ganzen Ablaufs ohne GitHub.
	repo, ersatz := updateRepo()
	return &update.Pruefer{Repo: repo, Ersatz: ersatz, Version: s.version, Token: token, API: umgebung.Wert("BOBCINE_UPDATE_API")}
}

func (s *Server) updateEinstellungen(ctx context.Context) updateEinstellung {
	var e updateEinstellung
	_ = json.Unmarshal([]byte(s.st.Setting(ctx, "update.einstellung", "{}")), &e)
	return e.mitVorgaben()
}

func (s *Server) updateProtokoll(ctx context.Context) []updateEintrag {
	var out []updateEintrag
	_ = json.Unmarshal([]byte(s.st.Setting(ctx, "update.protokoll", "[]")), &out)
	return out
}

func (s *Server) updateProtokollieren(ctx context.Context, e updateEintrag) {
	e.At = time.Now()
	liste := append([]updateEintrag{e}, s.updateProtokoll(ctx)...)
	if len(liste) > 50 {
		liste = liste[:50]
	}
	raw, _ := json.Marshal(liste)
	_ = s.st.SetSetting(ctx, "update.protokoll", string(raw))
	level := "info"
	if e.Ergebnis == "fehler" {
		level = "error"
	}
	s.st.Log(ctx, level, "update", fmt.Sprintf("Aktualisierung %s → %s: %s %s", e.Von, e.Nach, e.Ergebnis, e.Notiz))
	if e.Ergebnis == "ok" {
		s.updateFehlerErledigen(ctx)
	}
}

// updateFehlerErledigen: Fehler beim Aktualisieren, nach denen ein Update
// gelang, sind überholt. Früher standen sie weiter unter „Fehler" — etwa
// „0.1.30 → 0.1.31: … stimmt BOBCINE_AKTUALISIERER_URL?", obwohl seither
// ein Dutzend Updates eingesetzt wurden. Im Verlauf der Updates heissen
// sie jetzt „behoben"; im Protokoll werden sie zur Info mit dem Vermerk,
// welches Update danach gelang. Läuft nach jedem gelungenen Update und
// einmal beim Start (für Fehler aus der Zeit davor).
func (s *Server) updateFehlerErledigen(ctx context.Context) {
	liste := s.updateProtokoll(ctx)
	ok := -1
	for i, e := range liste {
		if e.Ergebnis == "ok" {
			ok = i
			break
		}
	}
	if ok < 0 {
		return
	}
	geaendert := false
	for i := ok + 1; i < len(liste); i++ {
		if liste[i].Ergebnis == "fehler" && !liste[i].Behoben {
			liste[i].Behoben, geaendert = true, true
		}
	}
	if geaendert {
		raw, _ := json.Marshal(liste)
		_ = s.st.SetSetting(ctx, "update.protokoll", string(raw))
	}
	gelungen := liste[ok]
	_, _ = s.st.LogFehlerErledigen(ctx, "update", gelungen.At,
		fmt.Sprintf("behoben – später eingesetzt: %s → %s", gelungen.Von, gelungen.Nach))
}

// UpdatePruefen sieht auf GitHub nach. Das Ergebnis bleibt im Speicher,
// damit die Verwaltung nicht bei jedem Öffnen GitHub fragt.
func (s *Server) UpdatePruefen(ctx context.Context) (*update.Release, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	r, err := s.updatePruefer().Neueste(ctx)
	updStand.mu.Lock()
	defer updStand.mu.Unlock()
	updStand.geprueft = time.Now()
	if err != nil {
		updStand.fehler = err.Error()
		updStand.tokenUngueltig = errors.Is(err, update.ErrTokenUngueltig)
		return nil, err
	}
	updStand.fehler = ""
	updStand.tokenUngueltig = false
	updStand.neueste = r
	_ = s.st.SetSetting(ctx, "update.zuletzt", strconv.FormatInt(time.Now().Unix(), 10))
	return r, nil
}

// updateRepoGefunden: wo die zuletzt gefundene Veröffentlichung lag, sonst
// das eingestellte Repository. Ruft nur, wer updStand.mu hält.
func (s *Server) updateRepoGefunden() string {
	if r := updStand.neueste; r != nil && r.Repo != "" {
		return r.Repo
	}
	repo, _ := updateRepo()
	return repo
}

// updateAntwort ist, was die Verwaltung anzeigt.
func (s *Server) updateAntwort(ctx context.Context) map[string]any {
	updStand.mu.Lock()
	defer updStand.mu.Unlock()
	out := map[string]any{
		"installiert": s.version,
		"container":   updateImContainer(),
		// Updates per Knopfdruck über den Aktualisierer (aktualisierer.go).
		// Nur ob — Adresse und Token bleiben auf dem Server.
		"aktualisierer":     aktualisiererBereit(),
		"aktualisiererHalb": aktualisiererHalb(),
		"einstellung":       s.updateEinstellungen(ctx),
		"protokoll":         s.updateProtokoll(ctx),
		"laeuft":            updStand.laeuft,
		// Grob wie „Gerade aktiv" (last_grob.go): Stufe aus dem
		// Fünf-Minuten-Wert, kein sekundenfrischer Zähler.
		"wiedergaben":  s.grobeLast().Total,
		"tokenGesetzt": s.updatePruefer().Token != "",
		// Woher das Token kommt: aus der Umgebung (BOBCINE_GITHUB_TOKEN, dann
		// lässt es sich hier nicht ändern) oder aus der Verwaltung.
		"tokenQuelle":    tokenQuelle(s),
		"tokenUngueltig": updStand.tokenUngueltig,
		"releaseSeite":   "https://github.com/" + s.updateRepoGefunden() + "/releases",
	}
	// Läuft der Container noch unter einem Abbild von früher (bobine,
	// lumen-media)? Das bekommt weiter Updates, aber die Seite zeigt einen
	// Hinweis, wie man die docker-compose.yml umstellt.
	if alt := altesAbbild(); updateImContainer() && alt != "" {
		out["altesAbbild"] = true
		out["altesAbbildName"] = alt
		out["neuesAbbild"] = NeuesAbbild
	}
	if !updStand.geprueft.IsZero() {
		out["geprueft"] = updStand.geprueft
	} else if z := s.st.Setting(ctx, "update.zuletzt", ""); z != "" {
		if n, err := strconv.ParseInt(z, 10, 64); err == nil {
			out["geprueft"] = time.Unix(n, 0)
		}
	}
	if updStand.fehler != "" {
		out["fehler"] = updStand.fehler
	}
	if r := updStand.neueste; r != nil {
		out["neueste"] = r
		out["neuer"] = update.Neuer(r.Version, s.version)
	}
	if !updStand.verschoben.IsZero() {
		out["verschoben"] = updStand.verschoben
	}
	if !updStand.akt.Seit.IsZero() {
		out["aktualisiererStand"] = updStand.akt
	}
	// Im Synology-Paket (paket.go): kein Selbst-Einsetzen, dafür der Weg
	// übers Paket-Zentrum — mit dem SPK, das zu diesem Gerät passt.
	if p := imPaket(); p != "" {
		out["paket"] = p
		out["paketArch"] = synologyArch()
		out["anleitung"] = paketAnleitung()
		if r := updStand.neueste; r != nil && r.Tag != "" {
			out["paketDatei"] = synologyPaketDatei(r.Tag)
			out["paketLink"] = "https://github.com/" + s.updateRepoGefunden() + "/releases/download/" + r.Tag + "/" + synologyPaketDatei(r.Tag)
		}
	}
	// Für die Mac-App, die den Knopf (noch) nicht hat: ein Satz, wie es
	// im Container geht. Die Web-App baut ihren Text selbst.
	if updateImContainer() {
		if aktualisiererBereit() {
			out["anleitung"] = "Im Container holt der Aktualisierer das neue Abbild: in der Web-App unter Verwaltung › Updates „Jetzt aktualisieren“ drücken."
		} else {
			out["anleitung"] = "Im Container tauscht man das Abbild als Ganzes. Per Knopfdruck geht es mit dem Aktualisierer — siehe README.md, „Updates per Knopfdruck“. " +
				"Sonst: Synology Container Manager › Projekt › Aktion › Erstellen (mit „pull_policy: always“), oder docker compose pull && docker compose up -d."
		}
	}
	return out
}

func (s *Server) adminUpdate(w http.ResponseWriter, r *http.Request) {
	ok(w, s.updateAntwortFuer(r))
}

// updateAntwortFuer: am Handy ohne Pfade in Fehlern und Verlauf.
func (s *Server) updateAntwortFuer(r *http.Request) map[string]any {
	out := s.updateAntwort(r.Context())
	if !istHandy(deviceOf(r)) {
		return out
	}
	if t, da := out["fehler"].(string); da {
		out["fehler"] = ohnePfade(t)
	}
	if liste, da := out["protokoll"].([]updateEintrag); da {
		for i := range liste {
			liste[i].Notiz = ohnePfade(liste[i].Notiz)
		}
	}
	return out
}

func (s *Server) adminUpdatePruefen(w http.ResponseWriter, r *http.Request) {
	if _, err := s.UpdatePruefen(r.Context()); err != nil {
		s.log.Warn("update", "err", err)
	}
	ok(w, s.updateAntwortFuer(r))
}

func (s *Server) adminUpdateEinstellen(w http.ResponseWriter, r *http.Request) {
	var in struct {
		updateEinstellung
		Token *string `json:"token"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	e := in.updateEinstellung.mitVorgaben()
	for _, z := range []string{e.PruefZeit, e.FensterVon, e.FensterBis} {
		if _, err := time.Parse("15:04", z); err != nil {
			fail(w, http.StatusBadRequest, "uhrzeit bitte als HH:MM")
			return
		}
	}
	if e.Pruefen != "aus" && e.Pruefen != "taeglich" {
		fail(w, http.StatusBadRequest, "pruefen: aus oder taeglich")
		return
	}
	if e.Auto != "aus" && e.Auto != "fenster" {
		fail(w, http.StatusBadRequest, "auto: aus oder fenster")
		return
	}
	raw, _ := json.Marshal(e)
	if err := s.st.SetSetting(r.Context(), "update.einstellung", string(raw)); err != nil {
		failErr(w, err)
		return
	}
	if in.Token != nil {
		// Das Token wird gespeichert, aber nie zurückgegeben.
		_ = s.st.SetSetting(r.Context(), "update.token", strings.TrimSpace(*in.Token))
		// Gleich ausprobieren: Ein neues Token soll die Warnung sofort
		// verschwinden lassen — oder sofort sagen, dass auch dieses nicht geht.
		_, _ = s.UpdatePruefen(r.Context())
	}
	ok(w, s.updateAntwort(r.Context()))
}

// adminUpdateJetzt setzt die neueste Fassung ein. Laufen Wiedergaben,
// braucht es ?trotzdem=1 — die Verwaltung fragt vorher nach.
func (s *Server) adminUpdateJetzt(w http.ResponseWriter, r *http.Request) {
	if updateImContainer() {
		fail(w, http.StatusPreconditionFailed, "im Container aktualisiert man das Abbild: docker compose pull && docker compose up -d")
		return
	}
	// Im Synology-Paket tauscht das Paket-Zentrum die Datei, nicht Bobcine.
	if imPaket() != "" {
		failCode(w, http.StatusPreconditionFailed, "paket_zentrum",
			"Im Synology-Paket spielt man das neue SPK im Paket-Zentrum ein (Manuelle Installation).")
		return
	}
	if n := s.live.Load().Total; n > 0 && r.URL.Query().Get("trotzdem") != "1" {
		writeJSON(w, http.StatusConflict, map[string]any{
			"error":       tr(w, "es laufen Wiedergaben"),
			"code":        "wiedergaben_laufen",
			"wiedergaben": n,
		})
		return
	}
	updStand.mu.Lock()
	rel := updStand.neueste
	updStand.mu.Unlock()
	if rel == nil || !update.Neuer(rel.Version, s.version) {
		if r2, err := s.UpdatePruefen(r.Context()); err == nil {
			rel = r2
		}
	}
	if rel == nil || !update.Neuer(rel.Version, s.version) {
		fail(w, http.StatusPreconditionFailed, "es gibt nichts Neueres")
		return
	}
	go s.updateEinsetzen(detach(r), rel, false)
	ok(w, map[string]any{"status": "läuft", "nach": rel.Version})
}

// updateEinsetzen lädt, prüft, tauscht die Binärdatei und startet neu.
// Geht etwas schief, bleibt alles wie es war, und das Protokoll sagt warum.
func (s *Server) updateEinsetzen(ctx context.Context, rel *update.Release, auto bool) {
	// Auch hier, falls ein neuer Weg hierher führt: Im Synology-Paket
	// tauscht nur das Paket-Zentrum die Datei (paket.go).
	if imPaket() != "" {
		s.log.Warn("update: im Synology-Paket setzt Bobcine nichts selbst ein", "nach", rel.Version)
		return
	}
	updStand.mu.Lock()
	if updStand.laeuft {
		updStand.mu.Unlock()
		return
	}
	updStand.laeuft = true
	updStand.mu.Unlock()
	defer func() {
		updStand.mu.Lock()
		updStand.laeuft = false
		updStand.mu.Unlock()
	}()

	eintrag := updateEintrag{Von: s.version, Nach: rel.Version, Auto: auto}
	dir := filepath.Join(s.dataDir, "update")
	_ = os.MkdirAll(dir, 0o755)
	defer os.RemoveAll(dir)

	s.log.Info("update", "von", s.version, "nach", rel.Version, "auto", auto)
	bin, err := s.updatePruefer().Herunterladen(ctx, rel, dir)
	if err != nil {
		eintrag.Ergebnis, eintrag.Notiz = "fehler", err.Error()
		s.updateProtokollieren(ctx, eintrag)
		return
	}
	if _, err := update.Einsetzen(bin); err != nil {
		eintrag.Ergebnis, eintrag.Notiz = "fehler", err.Error()
		s.updateProtokollieren(ctx, eintrag)
		return
	}
	// Jetzt, nicht erst über defer: Der Neustart ersetzt diesen Prozess, und
	// die ausgepackte Datei bliebe sonst nach jedem Update liegen.
	_ = os.RemoveAll(dir)
	eintrag.Ergebnis, eintrag.Notiz = "ok", "eingesetzt, Neustart"
	s.updateProtokollieren(ctx, eintrag)
	// Kurz warten, damit die Antwort an die Verwaltung noch rausgeht.
	time.Sleep(time.Second)
	if err := s.neustarten(s.version); err != nil {
		s.log.Error("update neustart", "err", err)
		// Mit eigenem Zusammenhang: der des Hintergrunds ist beim Neustart
		// schon beendet, der Eintrag ginge sonst verloren.
		s.updateProtokollieren(context.Background(), updateEintrag{Von: s.version, Nach: rel.Version, Auto: auto,
			Ergebnis: "fehler", Notiz: "Neustart klappte nicht — bitte Bobcine von Hand neu starten: " + err.Error()})
	}
}

// UpdateZurueckgenommen: Die neue Fassung gab beim ersten Start auf, und
// Bobcine läuft wieder mit der vorigen (update.ZurueckNachFehlstart). Das
// steht dann im Verlauf anstelle von „eingesetzt", und die Fassung wird nachts nicht noch einmal versucht.
func (s *Server) UpdateZurueckgenommen(ctx context.Context, fassung, grund string) {
	s.log.Error("update zurückgenommen — die neue Fassung startete nicht", "fassung", fassung, "grund", grund)
	_ = s.st.SetSetting(ctx, "update.gescheitert", fassung)
	if liste := s.updateProtokoll(ctx); len(liste) > 0 && liste[0].Ergebnis == "ok" && liste[0].Nach == fassung {
		raw, _ := json.Marshal(liste[1:])
		_ = s.st.SetSetting(ctx, "update.protokoll", string(raw))
	}
	s.updateProtokollieren(ctx, updateEintrag{Von: s.version, Nach: fassung,
		Ergebnis: "fehler", Notiz: "Die neue Fassung startete nicht (" + grund + ") — Bobcine läuft wieder mit " + s.version + "."})
}

// UpdateWaechter läuft im Hintergrund: täglich zur eingestellten Zeit
// nachsehen, und im Fenster von selbst aktualisieren — wenn gerade
// niemand schaut. Schaut jemand, wird verschoben und später nochmal
// versucht, solange das Fenster offen ist.
func (s *Server) UpdateWaechter(ctx context.Context) {
	// Hat vor dem Neustart der Aktualisierer übernommen? Dann steht das
	// Ergebnis jetzt fest.
	s.aktualisiererNachStart(ctx)
	select {
	case <-ctx.Done():
		return
	case <-time.After(2 * time.Minute):
	}
	var zuletztGeprueft string // Tag
	var z waechterZustand
	t := time.NewTicker(time.Minute)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		e := s.updateEinstellungen(ctx)
		jetzt := time.Now()
		tag := jetzt.Format("2006-01-02")
		if e.Pruefen == "taeglich" && jetzt.Format("15:04") == e.PruefZeit && zuletztGeprueft != tag {
			zuletztGeprueft = tag
			if _, err := s.UpdatePruefen(ctx); err != nil {
				s.log.Warn("update prüfen", "err", err)
			}
		}
		s.fensterSchritt(ctx, jetzt, e, &z)
	}
}

// waechterZustand merkt sich zwischen zwei Minuten des Wächters, wann
// zuletzt versucht und bis wann verschoben wurde.
type waechterZustand struct {
	zuletztVersucht time.Time
	verschobenBis   time.Time
}

// Was fensterSchritt getan hat — für die Tests.
const (
	fensterNichts     = ""
	fensterVerschoben = "verschoben"
	fensterEinsetzen  = "einsetzen"
	fensterContainer  = "container"
)

// fensterSchritt: eine Minute des Wächters im Update-Fenster. Ohne
// Container setzt Bobcine die neue Fassung selbst ein; im Container bittet
// es den Aktualisierer darum — aber nur, wenn der eingerichtet ist. Schaut
// jemand, wird auf das Fenster des nächsten Tages verschoben.
func (s *Server) fensterSchritt(ctx context.Context, jetzt time.Time, e updateEinstellung, z *waechterZustand) string {
	if e.Auto != "fenster" || !imFenster(jetzt, e.FensterVon, e.FensterBis) {
		return fensterNichts
	}
	// Im Synology-Paket setzt Bobcine nichts selbst ein (paket.go).
	if imPaket() != "" {
		return fensterNichts
	}
	container := updateImContainer()
	if container && !aktualisiererBereit() {
		return fensterNichts
	}
	updStand.mu.Lock()
	rel := updStand.neueste
	laeuft := updStand.laeuft
	updStand.mu.Unlock()
	// Verschoben: bis zum Fenster des nächsten Tages Ruhe (20 Stunden
	// reichen, auch wenn das Fenster über Mitternacht geht).
	if laeuft || rel == nil || !update.Neuer(rel.Version, s.version) || jetzt.Before(z.verschobenBis) {
		return fensterNichts
	}
	// Höchstens alle zehn Minuten ein Versuch, sonst füllt sich das Protokoll.
	if !z.zuletztVersucht.IsZero() && jetzt.Sub(z.zuletztVersucht) < 10*time.Minute {
		return fensterNichts
	}
	z.zuletztVersucht = jetzt
	if n := s.live.Load().Total; n > 0 {
		// Wie gewünscht: nicht alle zehn Minuten neu
		// anklopfen, sondern auf das Fenster am nächsten Tag
		// verschieben — und das einmal ins Protokoll schreiben.
		updStand.mu.Lock()
		updStand.verschoben = jetzt
		updStand.mu.Unlock()
		z.verschobenBis = jetzt.Add(20 * time.Hour)
		s.updateProtokollieren(ctx, updateEintrag{Von: s.version, Nach: rel.Version, Auto: true,
			Ergebnis: "verschoben", Notiz: fmt.Sprintf("%d Wiedergabe(n) laufen — nächster Versuch morgen im Zeitfenster", n)})
		return fensterVerschoben
	}
	if container {
		// Klappt es nicht (Abbild noch nicht gebaut, Token falsch), erst
		// in der nächsten Nacht wieder — ein Fehler je Nacht im Protokoll
		// reicht.
		if code := s.aktualisiererAnstossen(ctx, rel, true); code != aktOk {
			z.verschobenBis = jetzt.Add(20 * time.Hour)
		}
		return fensterContainer
	}
	// Von selbst nicht noch einmal eine Fassung, die hier schon beim Start
	// aufgab — sonst ginge das jede Nacht so. Von Hand geht es weiter.
	if s.st.Setting(ctx, "update.gescheitert", "") == rel.Version {
		return fensterNichts
	}
	s.updateEinsetzen(ctx, rel, true)
	return fensterEinsetzen
}

// imFenster sagt, ob die Uhrzeit zwischen von und bis liegt — auch über
// Mitternacht hinweg (23:00–01:00).
func imFenster(t time.Time, von, bis string) bool {
	m := func(s string) int {
		h, _ := strconv.Atoi(s[:2])
		mi, _ := strconv.Atoi(s[3:])
		return h*60 + mi
	}
	if len(von) != 5 || len(bis) != 5 {
		return false
	}
	jetzt, a, b := t.Hour()*60+t.Minute(), m(von), m(bis)
	if a <= b {
		return jetzt >= a && jetzt < b
	}
	return jetzt >= a || jetzt < b
}

func tokenQuelle(s *Server) string {
	switch {
	case s.st.Setting(context.Background(), "update.token", "") != "":
		return "verwaltung"
	case umgebung.Wert("BOBCINE_GITHUB_TOKEN") != "":
		return "umgebung"
	}
	return ""
}

// UpdateTokenUngueltig sagt, ob GitHub das Token zuletzt abgelehnt hat —
// für die Meldung an den Besitzer.
func (s *Server) updateTokenUngueltig() bool {
	updStand.mu.Lock()
	defer updStand.mu.Unlock()
	return updStand.tokenUngueltig
}
