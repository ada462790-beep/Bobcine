// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package api

// Alle Wege der Schnittstelle gegen alle, die anklopfen können.
//
// Die Liste der Wege kommt aus dem Quelltext (go/ast), nicht aus einer
// Aufzählung hier: Ein neuer Weg ist von selbst dabei. Offen ohne
// Anmeldung, offen für den Medienschlüssel in der Adresse und offen für
// Mitverwalter ist aber nur, was unten von Hand steht — wer einen Weg ohne
// Schutz einträgt oder den falschen Schutz wählt, bekommt hier einen Fehler
// und muss es bewusst noch einmal tun.

import (
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"net/http"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"bobcine/internal/helferapi"
)

// wegeOhneAnmeldung: Diese Wege antworten auch ohne Token.
var wegeOhneAnmeldung = []string{
	"GET /api/v1/avatar/{id}", // zu Hause für die Profilauswahl
	"GET /api/v1/code/{geheim}",
	"GET /api/v1/health",
	"GET /api/v1/hello",
	"GET /api/v1/profiles",
	"GET /api/v1/zusammen/verbindung", // eigenes Ticket, einmal gültig
	"POST /api/v1/code/start",
	"POST /api/v1/hello/beweis",
	"POST /api/v1/helfer/koppeln", // eigener Code
	"POST /api/v1/invite/redeem",
	"POST /api/v1/setup",
	"POST /api/v1/unlock",
}

// wegeMitMedienschluessel: Nur hier gilt ?key=… statt eines Tokens. Alles
// liest nur, und nichts davon gehört zur Verwaltung.
var wegeMitMedienschluessel = []string{
	"GET /api/v1/art/{item}/{kind}",
	"GET /api/v1/avatar/{id}",
	"GET /api/v1/collections/{id}/fehlend/{tmdbId}/poster",
	"GET /api/v1/persons/{name}/bild",
	"GET /api/v1/stream/",
	"GET /api/v1/wishes/poster/{groesse}/{datei}",
	"HEAD /api/v1/stream/",
}

// wegeFuerMitverwalter: Diese Wege der Verwaltung öffnen auch für Personen
// mit Verwaltung ohne Vollzugriff. Alle anderen gehören dem Besitzer.
var wegeFuerMitverwalter = []string{
	"DELETE /api/v1/admin/accounts/{id}/bildschirmzeit/geschenk",
	"DELETE /api/v1/admin/invites/{kennung}",
	"DELETE /api/v1/admin/items/{id}/abspann",
	"DELETE /api/v1/admin/items/{id}/intro",
	"DELETE /api/v1/admin/items/{id}/lock/{feld}",
	"DELETE /api/v1/admin/sammlungen/{id}",
	"DELETE /api/v1/admin/sammlungen/{id}/bild",
	"DELETE /api/v1/admin/sammlungen/{id}/titel/{item}",
	"DELETE /api/v1/admin/wishes/{id}",
	"GET /api/v1/admin/accounts",
	"GET /api/v1/admin/cleanup",
	"GET /api/v1/admin/collections",
	"GET /api/v1/admin/downloads",
	"GET /api/v1/admin/groups",
	"GET /api/v1/admin/invites",
	"GET /api/v1/admin/items/{id}/metadata",
	"GET /api/v1/admin/items/{id}/metadata/search",
	"GET /api/v1/admin/libraries",
	"GET /api/v1/admin/lizenz",
	"GET /api/v1/admin/lock",
	"GET /api/v1/admin/log",
	"GET /api/v1/admin/metadata",
	"GET /api/v1/admin/metadata/unmatched",
	"GET /api/v1/admin/netz",
	"GET /api/v1/admin/overview",
	"GET /api/v1/admin/remote",
	"GET /api/v1/admin/remote/adresse",
	"GET /api/v1/admin/sammlungen",
	"GET /api/v1/admin/sessions",
	"GET /api/v1/admin/untertitel",
	"GET /api/v1/admin/wishes",
	"GET /api/v1/admin/zusammen",
	"PATCH /api/v1/admin/items/{id}/metadata",
	"PATCH /api/v1/admin/sammlungen/{id}",
	"POST /api/v1/admin/accounts/{id}/bildschirmzeit/geschenk",
	"POST /api/v1/admin/cleanup/fassungen-zusammenlegen",
	"POST /api/v1/admin/cleanup/fehlende-entfernen",
	"POST /api/v1/admin/cleanup/serien-doppel",
	"POST /api/v1/admin/cleanup/umbenannte-austragen",
	"POST /api/v1/admin/collections/{id}",
	"POST /api/v1/admin/files/{fileId}/anspielen",
	"POST /api/v1/admin/files/{id}/abtrennen",
	"POST /api/v1/admin/invites",
	"POST /api/v1/admin/items/{id}/als-teile",
	"POST /api/v1/admin/items/{id}/artwork/{kind}",
	"POST /api/v1/admin/items/{id}/metadata",
	"POST /api/v1/admin/items/{id}/metadata/assign",
	"POST /api/v1/admin/items/{id}/metadata/behalten",
	"POST /api/v1/admin/items/{id}/metadata/kennung",
	"POST /api/v1/admin/items/{id}/metadata/reload",
	"POST /api/v1/admin/items/{id}/teile-trennen",
	"POST /api/v1/admin/libraries/{id}",
	"POST /api/v1/admin/libraries/{id}/scan",
	"POST /api/v1/admin/lock/totp",
	"POST /api/v1/admin/metadata/reload",
	"POST /api/v1/admin/metadata/resolve",
	"POST /api/v1/admin/relock",
	"POST /api/v1/admin/sammlungen",
	"POST /api/v1/admin/sammlungen/{id}",
	"POST /api/v1/admin/sammlungen/{id}/bild",
	"POST /api/v1/admin/sammlungen/{id}/reihenfolge",
	"POST /api/v1/admin/sammlungen/{id}/titel",
	"POST /api/v1/admin/unlock",
	"POST /api/v1/admin/wishes/{id}/zusammenfuehren",
	"PUT /api/v1/admin/accounts/{id}/bildschirmzeit",
	"PUT /api/v1/admin/accounts/{id}/limits",
	"PUT /api/v1/admin/accounts/{id}/sperre",
	"PUT /api/v1/admin/items/{id}/abspann",
	"PUT /api/v1/admin/items/{id}/fassung",
	"PUT /api/v1/admin/items/{id}/intro",
	"PUT /api/v1/admin/lock",
	"PUT /api/v1/admin/wishes/{id}",
}

var platzhalterImWeg = regexp.MustCompile(`\{[^}]*\}`)

// schutzArten: wie der äusserste Schutz eines Wegs im Quelltext heisst.
var schutzArten = map[string]string{
	"auth": "profil", "requireAuth": "profil", "zuHauseOffen": "profil",
	"admin": "verwalter", "requireAdmin": "verwalter", "sperrWeg": "sperre",
	"owner": "besitzer", "requireOwner": "besitzer", "nurHelfer": "helfer",
	"bekannt": "offen", "nurBekannterHost": "offen",
}

// alleWege liest jeden mux.Handle- und mux.HandleFunc-Aufruf des Pakets:
// Weg → Art des Schutzes (schutzArten; "offen" auch ganz ohne).
func alleWege(t *testing.T) map[string]string {
	t.Helper()
	dateien, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	helferPfade := map[string]string{"PfadKoppeln": helferapi.PfadKoppeln, "PfadHallo": helferapi.PfadHallo,
		"PfadHolen": helferapi.PfadHolen, "PfadAbmelden": helferapi.PfadAbmelden}
	var text func(e ast.Expr) (string, bool)
	text = func(e ast.Expr) (string, bool) {
		switch x := e.(type) {
		case *ast.BasicLit:
			s, err := strconv.Unquote(x.Value)
			return s, err == nil
		case *ast.BinaryExpr:
			a, ok1 := text(x.X)
			b, ok2 := text(x.Y)
			return a + b, ok1 && ok2 && x.Op == token.ADD
		case *ast.SelectorExpr:
			p, ok := helferPfade[x.Sel.Name]
			return p, ok
		}
		return "", false
	}
	wege := map[string]string{}
	fset := token.NewFileSet()
	for _, d := range dateien {
		if strings.HasSuffix(d, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(fset, d, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(f, func(n ast.Node) bool {
			c, ok := n.(*ast.CallExpr)
			if !ok || len(c.Args) != 2 {
				return true
			}
			s, ok := c.Fun.(*ast.SelectorExpr)
			if !ok || (s.Sel.Name != "Handle" && s.Sel.Name != "HandleFunc") {
				return true
			}
			weg, ok := text(c.Args[0])
			if !ok || !strings.Contains(weg, " /api/v1/") {
				t.Errorf("%s: diesen Weg kann der Test nicht lesen — bitte mit Methode und festem Text eintragen", fset.Position(c.Pos()))
				return true
			}
			art := "offen"
			if h, ok := c.Args[1].(*ast.CallExpr); ok {
				name := ""
				switch f := h.Fun.(type) {
				case *ast.Ident:
					name = f.Name
				case *ast.SelectorExpr:
					name = f.Sel.Name
				}
				if art, ok = schutzArten[name]; !ok {
					t.Errorf("%s: unbekannter Schutz %q", weg, name)
				}
			}
			wege[weg] = art
			return true
		})
	}
	if len(wege) < 220 {
		t.Fatalf("nur %d Wege gefunden — liest der Test noch die richtigen Dateien?", len(wege))
	}
	return wege
}

func imWeg(liste []string, weg string) bool {
	return slices.ContainsFunc(liste, func(l string) bool {
		return l == weg || (strings.HasSuffix(l, "/") && strings.HasPrefix(weg, l))
	})
}

// klopfen ruft einen Weg mit erfundenen Kennungen auf.
func (h *harness) klopfen(weg, tok, anhang string) (int, string, string) {
	h.t.Helper()
	methode, pfad, _ := strings.Cut(weg, " ")
	rumpf := ""
	if methode != "GET" && methode != "HEAD" {
		rumpf = "{}"
	}
	resp, raw := h.do(methode, platzhalterImWeg.ReplaceAllString(pfad, "x")+anhang, rumpf, tok)
	var a struct{ Code string }
	_ = json.Unmarshal(raw, &a)
	return resp.StatusCode, a.Code, string(raw)
}

func TestWegeVerlangenAnmeldung(t *testing.T) {
	h := newHarness(t)
	ctx := t.Context()
	h.film("Etwas", 1)
	wege := alleWege(t)
	for _, l := range [][]string{wegeOhneAnmeldung, wegeFuerMitverwalter} {
		for _, w := range l {
			if wege[w] == "" {
				t.Errorf("%s steht in der Liste, aber den Weg gibt es nicht mehr", w)
			}
		}
	}

	abgemeldet := h.gast("Abgemeldet", false, h.lib.ID)
	if resp, _ := h.do("DELETE", "/api/v1/me/device", "", abgemeldet); resp.StatusCode/100 != 2 {
		t.Fatalf("abmelden: %d", resp.StatusCode)
	}
	geloescht := h.gast("Geloescht", false, h.lib.ID)
	if err := h.st.DeleteAccount(ctx, h.idVon(geloescht)); err != nil {
		t.Fatal(err)
	}
	gesperrt := h.gast("Gesperrt", false, h.lib.ID)
	if err := h.st.SetAccountDisabled(ctx, h.idVon(gesperrt), true); err != nil {
		t.Fatal(err)
	}
	for weg := range wege {
		if imWeg(wegeOhneAnmeldung, weg) {
			continue
		}
		for wer, tok := range map[string]string{"ohne Token": "", "erfundenes Token": "abc.def",
			"abgemeldetes Gerät": abgemeldet, "gelöschtes Profil": geloescht, "gesperrtes Profil": gesperrt} {
			if st, _, raw := h.klopfen(weg, tok, ""); st != http.StatusUnauthorized {
				t.Errorf("%s, %s: %d %s", weg, wer, st, raw)
			}
		}
		// Ein Token in der Adresse oder ein Cookie zählt nie.
		if st, _, raw := h.klopfen(weg, "", "?token="+h.tok); st != http.StatusUnauthorized {
			t.Errorf("%s nimmt ?token=: %d %s", weg, st, raw)
		}
	}
}

// Der Schlüssel in der Adresse (Bilder, Videos) öffnet nur lesende
// Medienwege — auch wenn er dem Besitzer gehört.
func TestWegeMedienschluessel(t *testing.T) {
	h := newHarness(t)
	_, datei := h.film("Etwas", 1)
	_, raw := h.do("GET", "/api/v1/me/media-key", "", h.tok)
	var k struct{ Key, BildKey string }
	_ = json.Unmarshal(raw, &k)
	_, raw = h.do("GET", "/api/v1/me/cast-key?datei="+datei, "", h.tok)
	var c struct{ Key string }
	_ = json.Unmarshal(raw, &c)
	if k.Key == "" || k.BildKey == "" || c.Key == "" {
		t.Fatalf("Schlüssel: %+v %+v", k, c)
	}
	for weg := range alleWege(t) {
		if imWeg(wegeOhneAnmeldung, weg) {
			continue
		}
		offen := imWeg(wegeMitMedienschluessel, weg)
		for art, key := range map[string]string{"Medien": k.Key, "Bild": k.BildKey, "Cast": c.Key} {
			st, _, raw := h.klopfen(weg, "", "?key="+key)
			darf := offen && (art == "Medien" || (art == "Bild" && !strings.Contains(weg, "/stream/") && !strings.Contains(weg, "/wishes/")))
			if !darf && st != http.StatusUnauthorized {
				t.Errorf("%s mit %s-Schlüssel: %d %s", weg, art, st, raw)
			}
			if darf && st == http.StatusUnauthorized {
				t.Errorf("%s nimmt den %s-Schlüssel nicht mehr", weg, art)
			}
		}
	}
}

func TestWegeVerwaltung(t *testing.T) {
	h := newHarness(t)
	h.film("Etwas", 1)
	ctx := t.Context()
	profile := map[string]string{"Profil": h.idVon(h.gast("Ben", false, h.lib.ID)),
		"Kind": h.idVon(h.gast("Kind", true, h.lib.ID)), "Gast": h.idVon(h.gast("Gast", false, h.lib.ID))}
	if err := h.st.GastSetzen(ctx, profile["Gast"], true); err != nil {
		t.Fatal(err)
	}
	mtok, _ := h.mitverwalter("Jonas")
	jonas := h.idVon(mtok)
	helfer := h.helferKoppeln("PC")
	frisch := func(konto, art string) string {
		t.Helper()
		tok, err := h.st.IssueToken(ctx, konto, "Gerät", art)
		if err != nil {
			t.Fatal(err)
		}
		return tok
	}

	alle := alleWege(t)
	for weg, schutz := range alle {
		methode, pfad, _ := strings.Cut(weg, " ")
		admin := strings.HasPrefix(pfad, "/api/v1/admin/")
		if admin != (schutz == "verwalter" || schutz == "besitzer" || schutz == "sperre") {
			t.Errorf("%s: Schutz %q passt nicht zum Weg", weg, schutz)
		}
		if weg == "DELETE /api/v1/me" || weg == "POST /api/v1/me/loeschen" {
			continue // löscht das Profil: konto_selbst_loeschen_test.go
		}
		for wer, konto := range profile {
			for _, geraet := range []string{"browser", "desktop", "phone", "tablet", "tv"} {
				st, _, raw := h.klopfen(weg, frisch(konto, geraet), "")
				soll := 0
				switch schutz {
				case "verwalter", "besitzer":
					soll = http.StatusNotFound
				case "helfer":
					soll = http.StatusUnauthorized
				}
				if soll != 0 && st != soll {
					t.Errorf("%s, %s am %s: %d %s", weg, wer, geraet, st, raw)
				}
				if schutz == "profil" && st == http.StatusUnauthorized {
					t.Errorf("%s, %s am %s ausgesperrt: %s", weg, wer, geraet, raw)
				}
				if st >= 500 && st != http.StatusServiceUnavailable {
					t.Errorf("%s, %s am %s: %d %s", weg, wer, geraet, st, raw)
				}
			}
		}
		// Die Anmeldung eines Helfers gilt nirgends sonst.
		if schutz != "helfer" && !imWeg(wegeOhneAnmeldung, weg) {
			for _, kopf := range []string{"Helfer " + helfer, "Bearer " + helfer, "Bearer " + strings.SplitN(helfer, ".", 2)[1]} {
				req, _ := http.NewRequest(methode, h.srv.URL+platzhalterImWeg.ReplaceAllString(pfad, "x"), nil)
				req.Header.Set("Authorization", kopf)
				resp, err := http.DefaultClient.Do(req)
				if err != nil {
					t.Fatal(err)
				}
				resp.Body.Close()
				if resp.StatusCode != http.StatusUnauthorized {
					t.Errorf("%s mit der Anmeldung eines Helfers: %d", weg, resp.StatusCode)
				}
			}
		}
		// Mitverwalter: Was dem Besitzer gehört, ist 404; der Rest steht
		// von Hand in wegeFuerMitverwalter.
		if !admin {
			continue
		}
		if schutz == "besitzer" {
			if st, _, raw := h.klopfen(weg, frisch(jonas, "browser"), ""); st != http.StatusNotFound {
				t.Errorf("%s für Mitverwalter: %d %s", weg, st, raw)
			}
		} else if !slices.Contains(wegeFuerMitverwalter, weg) {
			t.Errorf("%s ist für Mitverwalter offen, steht aber nicht in wegeFuerMitverwalter", weg)
		}
	}

	// Mit eigener Verwaltungssperre geht ohne Entsperren kein Weg auf —
	// weder für den Besitzer noch für Mitverwalter.
	for _, konto := range []string{h.ownerID(), jonas} {
		if err := h.st.VerwaltungsSperreSetzen(ctx, konto, "pin", "9753"); err != nil {
			t.Fatal(err)
		}
		for weg, schutz := range alle {
			if schutz != "verwalter" && schutz != "besitzer" {
				continue
			}
			if st, code, raw := h.klopfen(weg, frisch(konto, "browser"), ""); st != http.StatusLocked || code != "verwaltung_gesperrt" {
				t.Errorf("%s bei geschlossener Sperre: %d %s", weg, st, raw)
			}
		}
	}
}
