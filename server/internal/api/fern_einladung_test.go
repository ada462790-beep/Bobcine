// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package api

import (
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"
)

type neueEinladung struct {
	Code, AdresseAussen, LinkApp, QRApp, Nachricht string
}

func einladen(t *testing.T, h *harness) (neueEinladung, string) {
	t.Helper()
	w := h.von(fernFrage{von: daheim, host: "192.168.1.20:8097", methode: "POST", pfad: "/api/v1/admin/invites",
		body: `{"days":7,"libraries":[],"limits":{}}`, tok: h.tok})
	var e neueEinladung
	if err := json.Unmarshal(w.Body.Bytes(), &e); err != nil || w.Code != http.StatusOK || e.Code == "" {
		t.Fatalf("Einladung: %d %s", w.Code, w.Body)
	}
	return e, w.Body.String()
}

// Ein Link für jemanden, der noch nie zu Hause war: Weg, Zertifikat und Code
// in einem. Der Link für den Browser fehlt, wo der nur vor dem eigenen
// Zertifikat warnen würde.
func TestEinladungFuerAussen(t *testing.T) {
	t.Run("nur Port 8097, eigenes Zertifikat", func(t *testing.T) {
		h := fernHarness(t, "kino.example")
		e, _ := einladen(t, h)
		u, err := url.Parse(e.LinkApp)
		if err != nil || u.Scheme != "bobcine" || u.Host != "verbinden" {
			t.Fatalf("Link: %q", e.LinkApp)
		}
		q := u.Query()
		for feld, soll := range map[string]string{"adresse": "https://kino.example:8097", "zertifikat": abdruckTest,
			"kennung": h.api.serverKennung(t.Context()), "einladung": e.Code} {
			if q.Get(feld) != soll {
				t.Errorf("%s = %q, soll %q", feld, q.Get(feld), soll)
			}
		}
		if len(e.LinkApp) > 300+200 {
			t.Errorf("zu lang: %d", len(e.LinkApp))
		}
		if e.AdresseAussen != "" {
			t.Errorf("der Browser landet vor der Warnung: %q", e.AdresseAussen)
		}
		if !strings.HasPrefix(e.QRApp, "data:image/png;base64,") || !strings.Contains(e.Nachricht, "\n"+e.LinkApp+"\n") ||
			!strings.Contains(e.Nachricht, "„Einladung einfügen“") || !strings.Contains(e.Nachricht, "7 Tage") {
			t.Errorf("Nachricht: %q", e.Nachricht)
		}
		// Der Code bleibt bei dem, der ihn angelegt hat.
		for _, pfad := range []string{"/api/v1/admin/invites", "/api/v1/admin/log", "/api/v1/admin/remote"} {
			if w := h.von(fernFrage{von: daheim, host: "192.168.1.20:8097", pfad: pfad, tok: h.tok}); strings.Contains(w.Body.String(), e.Code) {
				t.Errorf("%s verrät den Code: %s", pfad, w.Body)
			}
		}
		// Damit hinein, von einem fremden Anschluss — mit PIN. Ohne nicht.
		f := fernFrage{von: draussen, host: "kino.example:8097", methode: "POST", pfad: "/api/v1/invite/redeem", tls: true}
		f.body = `{"code":"` + e.Code + `","name":"Gast","lockKind":"none","secret":""}`
		if w := h.von(f); w.Code != http.StatusBadRequest {
			t.Errorf("ohne PIN: %d %s", w.Code, w.Body)
		}
		f.body = `{"code":"` + e.Code + `","name":"Gast","lockKind":"pin","secret":"4711"}`
		if w := h.von(f); w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"zertifikat":"`+abdruckTest) {
			t.Errorf("einlösen: %d %s", w.Code, w.Body)
		}
		f.body = strings.Replace(f.body, "Gast", "Zweiter", 1)
		if w := h.von(f); w.Code == http.StatusOK || !strings.Contains(w.Body.String(), `"code":"einladung_benutzt"`) {
			t.Errorf("zweimal eingelöst: %d %s", w.Code, w.Body)
		}
	})
	t.Run("unverschlüsselt von aussen kommt kein Link heraus", func(t *testing.T) {
		h := fernHarness(t, "kino.example")
		w := h.von(fernFrage{von: draussen, host: "kino.example:8097", methode: "POST", pfad: "/api/v1/admin/invites", body: `{"days":7}`, tok: h.tok})
		if w.Code != http.StatusForbidden || strings.Contains(w.Body.String(), "bobcine://") {
			t.Errorf("%d %s", w.Code, w.Body)
		}
	})
	t.Run("hinter einem Reverse-Proxy", func(t *testing.T) {
		h := fernHarness(t, "kino.example")
		h.von(fernFrage{von: "192.168.1.5", host: "kino.example", pfad: "/api/v1/me", tok: h.tok,
			kopf: map[string]string{"X-Forwarded-For": draussen, "X-Forwarded-Proto": "https"}})
		e, _ := einladen(t, h)
		if e.AdresseAussen != "https://kino.example" || strings.Contains(e.LinkApp, "zertifikat") || !strings.Contains(e.LinkApp, e.Code) {
			t.Errorf("%+v", e)
		}
	})
	t.Run("im Router ein anderer Port", func(t *testing.T) {
		h := fernHarness(t, "kino.example:9443")
		if e, _ := einladen(t, h); strings.Contains(e.LinkApp, "zertifikat") {
			t.Errorf("noch nie gesehen: %s", e.LinkApp)
		}
		// Ein Gerät im WLAN, über den Router: kein Beweis für unterwegs, wohl
		// aber dafür, welches Zertifikat dort liegt.
		h.von(fernFrage{von: "192.168.1.1", host: "kino.example:9443", pfad: "/api/v1/me", tok: h.tok, tls: true})
		if e, _ := einladen(t, h); !strings.Contains(e.LinkApp, "zertifikat="+abdruckTest) || !strings.Contains(e.LinkApp, "%3A9443") || e.AdresseAussen != "" {
			t.Errorf("%+v", e)
		}
	})
	t.Run("mit anerkanntem Zertifikat", func(t *testing.T) {
		h := fernHarness(t, "kino.example:8097")
		h.api.SetzeEingang(":8097", func() (string, bool) { return abdruckTest, false })
		e, _ := einladen(t, h)
		if e.AdresseAussen != "https://kino.example:8097" || strings.Contains(e.LinkApp, "zertifikat") {
			t.Errorf("%+v", e)
		}
	})
	for name, vorher := range map[string]func(*harness){
		"ohne Namen":          func(*harness) { t.Setenv("BOBCINE_HOSTS", "") },
		"Fernzugriff ist aus": func(h *harness) { h.do("PUT", "/api/v1/admin/remote/direkt", `{"an":false}`, h.tok) },
	} {
		t.Run(name, func(t *testing.T) {
			h := fernHarness(t, "kino.example")
			if strings.HasPrefix(name, "ohne") {
				t.Setenv("BOBCINE_HOSTS", "")
			}
			vorher(h)
			if e, roh := einladen(t, h); e.LinkApp != "" || e.Nachricht != "" || e.AdresseAussen != "" || strings.Contains(roh, "bobcine://") {
				t.Errorf("%+v", e)
			}
		})
	}
}

// Warum eine Einladung nicht mehr gilt, soll die App sagen können.
func TestEinladungSagtWarum(t *testing.T) {
	h := fernHarness(t, "kino.example")
	e, _ := einladen(t, h)
	if _, err := h.st.DB().ExecContext(t.Context(), `UPDATE invite SET expires_at = ?`, time.Now().Add(-time.Hour).Unix()); err != nil {
		t.Fatal(err)
	}
	f := fernFrage{von: draussen, host: "kino.example:8097", methode: "POST", pfad: "/api/v1/invite/redeem", tls: true}
	f.body = `{"code":"` + e.Code + `","name":"Gast","lockKind":"pin","secret":"4711"}`
	if w := h.von(f); w.Code == http.StatusOK || !strings.Contains(w.Body.String(), `"code":"einladung_abgelaufen"`) {
		t.Errorf("abgelaufen: %d %s", w.Code, w.Body)
	}
}
