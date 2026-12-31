// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package api

// Herunterladen: die Originaldatei, für unterwegs ohne Netz.
//
// Ob jemand darf, steht im Profil (allowDownload), wie viele Dateien in
// 24 Stunden auch (maxDownloads; 0 heisst ohne Grenze). Gezählt wird nur,
// was für diese Grenze nötig ist — im Arbeitsspeicher, nicht in der
// Datenbank, nicht im Protokoll: je Profil eine kurze Liste aus
// gesalzenen Prüfsummen der Datei und dem Zeitpunkt. Was jemand geladen
// hat, steht nirgends lesbar, und nach einem Neustart ist auch die Liste
// weg. Ein fortgesetzter Download derselben Datei (Bereichsanfrage nach
// einem Abbruch) zählt nicht noch einmal.

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/url"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"bobcine/internal/store"
	"bobcine/internal/stream"
)

// downloadFenster: über diesen Zeitraum gilt maxDownloads.
const downloadFenster = 24 * time.Hour

const downloadGrenzeText = "mehr downloads erlaubt dein profil in 24 stunden nicht (grenze: {n})"

type downloadZaehler struct {
	mu    sync.Mutex
	salz  []byte
	liste map[string]map[string]time.Time // Konto → Prüfsumme der Datei → wann
}

var downloads = func() *downloadZaehler {
	z := &downloadZaehler{salz: make([]byte, 32), liste: map[string]map[string]time.Time{}}
	_, _ = rand.Read(z.salz)
	return z
}()

func (z *downloadZaehler) summe(fileID string) string {
	h := sha256.New()
	h.Write(z.salz)
	h.Write([]byte(fileID))
	return hex.EncodeToString(h.Sum(nil)[:12])
}

// zaehlen nimmt einen Download auf, wenn die Grenze es zulässt. Gibt
// false zurück, wenn sie erreicht ist.
func (z *downloadZaehler) zaehlen(accountID, fileID string, max int) bool {
	z.mu.Lock()
	defer z.mu.Unlock()
	jetzt := time.Now()
	l := z.liste[accountID]
	if l == nil {
		l = map[string]time.Time{}
		z.liste[accountID] = l
	}
	for k, wann := range l {
		if jetzt.Sub(wann) > downloadFenster {
			delete(l, k)
		}
	}
	s := z.summe(fileID)
	if _, schon := l[s]; schon {
		return true // fortgesetzt: zählt nicht noch einmal
	}
	if max > 0 && len(l) >= max {
		return false
	}
	l[s] = jetzt
	return true
}

// liste (mit mu): die gezählten Downloads eines Kontos, ohne alte.
func (z *downloadZaehler) frische(accountID string, jetzt time.Time) map[string]time.Time {
	l := z.liste[accountID]
	if l == nil {
		l = map[string]time.Time{}
		z.liste[accountID] = l
	}
	for k, wann := range l {
		if jetzt.Sub(wann) > downloadFenster {
			delete(l, k)
		}
	}
	return l
}

// reichtNoch: Liesse die Grenze diesen Download noch zu, wenn auch alle
// offenen (noch nicht gezählten) vorbereiteten Downloads offen dazukämen?
// Zählt selbst nichts — vorbereitete Downloads zählen erst, wenn sie
// fertig sind (vermerken); ein abgebrochener zählt nie.
func (z *downloadZaehler) reichtNoch(accountID, fileID string, max int, offen []string) bool {
	z.mu.Lock()
	defer z.mu.Unlock()
	l := z.frische(accountID, time.Now())
	if _, schon := l[z.summe(fileID)]; schon || max <= 0 {
		return true
	}
	dazu := map[string]bool{fileID: true}
	for _, f := range offen {
		if _, schon := l[z.summe(f)]; !schon {
			dazu[f] = true
		}
	}
	return len(l)+len(dazu) <= max
}

// vermerken zählt einen Download, der schon erlaubt war (ein fertig
// vorbereiteter), ohne Grenze.
func (z *downloadZaehler) vermerken(accountID, fileID string) {
	z.mu.Lock()
	defer z.mu.Unlock()
	l := z.frische(accountID, time.Now())
	if _, schon := l[z.summe(fileID)]; !schon {
		l[z.summe(fileID)] = time.Now()
	}
}

// downloadInfo: GET /items/{id}/download/info — darf ich, und welche
// Dateien gibt es (Fassungen, Teile)? Meldet das Gerät, was es spielt
// (codecs, containers, audio, hdr — wie beim Strom), stehen auch die Stufen
// dabei, die es dafür braucht (download_umgepackt.go).
func (s *Server) downloadInfo(w http.ResponseWriter, r *http.Request) {
	it, err := s.visibleItem(r, r.PathValue("id"))
	if err != nil {
		failErr(w, err)
		return
	}
	lim, _ := s.st.Limits(r.Context(), accountOf(r).ID)
	if s.bzOhneDownload(r, accountOf(r)) {
		lim.AllowDownload = false
	}
	type datei struct {
		FileID    string `json:"fileId"`
		Dateiname string `json:"dateiname"`
		Groesse   int64  `json:"groesse"`
		Hoehe     int    `json:"hoehe"`
		// Stufen: Original und kleinere Fassungen (download_vorbereiten.go).
		Stufen []dlStufeInfo `json:"stufen"`
	}
	dateien := []datei{}
	if lim.AllowDownload {
		dev, grenze := dlGeraet(r), s.dlv().dlGrenze()
		files, _ := s.st.FilesFor(r.Context(), it.ID)
		for _, f := range files {
			if f.Missing || f.Defekt != "" {
				continue
			}
			var spuren []store.Track
			if dev != nil {
				spuren, _ = s.st.Spuren(r.Context(), f.ID)
			}
			stufen := downloadStufenFuer(&f, spuren, dev, grenze)
			// H.264 in 10 Bit steht als „h264" in der Mediathek, spielt aber
			// kaum ein Gerät — wie beim Strom (planFuer).
			if sp := stufen[0].Spielbar; sp != nil && *sp && strings.EqualFold(f.VideoCodec, "h264") &&
				!stream.SeltenesH264(*dev) && s.ff.Available() {
				if d, _ := s.ff.Feinmessung(r.Context(), f.Path); d.H264Selten() {
					*sp = false
				}
			}
			dateien = append(dateien, datei{FileID: f.ID, Dateiname: filepath.Base(f.Path),
				Groesse: f.SizeBytes, Hoehe: f.Height, Stufen: stufen})
		}
	}
	ok(w, map[string]any{"erlaubt": lim.AllowDownload, "dateien": dateien,
		"vorbereiten": lim.AllowDownload && s.dlMoeglich()})
}

// bzOhneDownload: Für dieses Kinderprofil gilt eine Bildschirmzeit mit
// Tagesgrenze (oder eine Regel, die sich nicht lesen lässt). Dann gibt es
// keinen Download: Was offline oder in einem fremden Player von der
// Download-Adresse läuft, könnte der Server nicht zählen. Ein blosses
// Zeitfenster ohne Grenze sperrt nicht — ausserhalb des Fensters beginnt
// ohnehin kein Download, und jede Bereichsanfrage fragt neu.
func (s *Server) bzOhneDownload(r *http.Request, acc *store.Account) bool {
	if acc == nil || !acc.IsKid || acc.IsAdmin {
		return false
	}
	regel, err := s.st.BildschirmzeitRegel(r.Context(), acc.ID)
	if err != nil {
		return true
	}
	return regel.Wirksam() && (regel.Schultage.Minuten > 0 || regel.Wochenende.Minuten > 0)
}

// download: GET /stream/{fileId}/download — die Originaldatei als Anhang.
// Anmeldung wie bei den Strömen (Kopfzeile oder Medienschlüssel).
func (s *Server) download(w http.ResponseWriter, r *http.Request) {
	acc := accountOf(r)
	f, _, err := s.fileForRequest(r)
	if err != nil {
		failErr(w, err)
		return
	}
	lim, _ := s.st.Limits(r.Context(), acc.ID)
	if !lim.AllowDownload {
		streamFehler(w, http.StatusForbidden, "kein_download", "für dein profil ist das herunterladen ausgeschaltet")
		return
	}
	if f.Missing {
		fail(w, http.StatusGone, "die datei ist nicht mehr da")
		return
	}
	// Was sich nicht als Film lesen lässt, geht auch nicht hinaus: Hinter
	// „Film (2001).mkv" kann ein Verweis auf irgendeine Datei stecken.
	if defektAbweisen(w, f) {
		return
	}
	if s.bzOhneDownload(r, acc) {
		streamFehler(w, http.StatusForbidden, stream.GrundBildschirmzeit,
			"Mit einer Tagesgrenze für die Bildschirmzeit lässt sich nichts herunterladen — was so läuft, könnte Bobcine nicht zählen.")
		return
	}
	// Ausserhalb der Bildschirmzeit beginnt auch kein Download, und
	// keine weitere Bereichsanfrage.
	if r.Method != http.MethodHead && s.bildschirmzeitGesperrt(w, r) {
		return
	}
	fh, err := medienOeffnen(f.Path)
	if err != nil {
		fail(w, http.StatusGone, "die datei ist nicht mehr da")
		return
	}
	defer fh.Close()
	info, err := fh.Stat()
	if err != nil || !info.Mode().IsRegular() {
		fail(w, http.StatusInternalServerError, "datei nicht lesbar")
		return
	}
	// Ein HEAD (wie gross ist es?) ist noch kein Download.
	if r.Method != http.MethodHead && !downloads.zaehlen(acc.ID, f.ID, lim.MaxDownloads) {
		streamFehler(w, http.StatusTooManyRequests, "zu_viele_downloads",
			downloadGrenzeText, "n", lim.MaxDownloads)
		return
	}
	w.Header().Set("Content-Type", downloadTyp(f))
	w.Header().Set("Content-Disposition", anhang(filepath.Base(f.Path)))
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	http.ServeContent(w, r, "", info.ModTime(), fh)
}

func downloadTyp(f *store.MediaFile) string {
	if t := mimeFor(f.Container); t != "application/octet-stream" {
		return t
	}
	return "application/octet-stream"
}

// anhang baut Content-Disposition mit einem Namen, den jeder Browser
// versteht: einfacher ASCII-Name für die alten, UTF-8 nach RFC 5987 für
// alle anderen (Umlaute im Titel).
func anhang(name string) string {
	einfach := strings.Map(func(r rune) rune {
		if r < 0x20 || r > 0x7e || r == '"' || r == '\\' {
			return '_'
		}
		return r
	}, name)
	return fmt.Sprintf(`attachment; filename="%s"; filename*=UTF-8''%s`, einfach,
		strings.ReplaceAll(url.QueryEscape(name), "+", "%20"))
}
