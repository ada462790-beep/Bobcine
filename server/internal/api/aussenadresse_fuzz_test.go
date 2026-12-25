// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package api

import (
	"strings"
	"testing"
	"unicode"
)

// Was aussenAdresseLesen annimmt, ist sauber: kein Zeichen, das die
// Content-Security-Policy (connect-src) aufbrechen könnte, gleich nach
// einem zweiten Durchgang, und Punycode, der sich zurück in den Namen
// lesen lässt.
func FuzzAussenAdresseLesen(f *testing.F) {
	for _, s := range []string{"name.synology.me", "https://bücher.example", "http://[2001:db8::1]:8097",
		"xn--bcher-kva.example", "a.b:443", "1.2.3.4", "ÄÖÜ.CH.", "日本語.jp", "x;y.z", "a.b c", "https://a.b/;",
		"name.example:0", "münchen-ü.de", "ǅ.example", "ꙮ.example", "a\u0301.example", "ß.de", "Ⅻ.example"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, roh string) {
		a, err := aussenAdresseLesen(roh)
		if err != nil {
			return
		}
		text := a.Text()
		for _, c := range text {
			if !(c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || strings.ContainsRune(".-:/[]", c)) {
				t.Fatalf("%q → %q enthält %q", roh, text, c)
			}
		}
		b, err := aussenAdresseLesen(text)
		if err != nil || b != a {
			t.Fatalf("%q → %q → %+v, %v", roh, text, b, err)
		}
		if hostOhnePort(strings.SplitN(strings.TrimPrefix(strings.TrimPrefix(text, "https://"), "http://"), "/", 2)[0]) != a.Host {
			t.Fatalf("%q: Host %q passt nicht zu %q", roh, a.Host, text)
		}
		// Jeder Punycode-Teil liest sich zurück in die (kleinen) Zeichen,
		// die der Besitzer eingetippt hat.
		for _, teil := range strings.Split(a.Host, ".") {
			p, ok := strings.CutPrefix(teil, "xn--")
			if !ok {
				continue
			}
			runen, ok := punycodeLesen(p)
			if !ok || len(runen) == 0 {
				t.Fatalf("%q: %q lässt sich nicht dekodieren", roh, teil)
			}
			for _, r := range runen {
				if r != unicode.ToLower(r) && r >= 0x80 {
					t.Fatalf("%q: %q enthält Grossbuchstaben %q", roh, teil, r)
				}
			}
			if wieder, ok := punycode(string(runen)); !ok || wieder != p {
				t.Fatalf("%q: %q → %q → %q", roh, teil, string(runen), wieder)
			}
		}
	})
}

// Bekannte Werte aus RFC 3492 (Abschnitt 7.1) und gängige Namen.
func TestPunycodeGegenprobe(t *testing.T) {
	for klar, kodiert := range map[string]string{
		"bücher":     "bcher-kva",
		"münchen":    "mnchen-3ya",
		"例え":         "r8jz45g",
		"ü":          "tda",
		"日本語":        "wgv71a119e",
		"правда":     "80aafi6cg",
		"παράδειγμα": "hxajbheg2az3al",
	} {
		got, ok := punycode(klar)
		if !ok || got != kodiert {
			t.Errorf("punycode(%q) = %q, soll %q", klar, got, kodiert)
		}
		r, ok := punycodeLesen(kodiert)
		if !ok || string(r) != klar {
			t.Errorf("zurück(%q) = %q", kodiert, string(r))
		}
	}
}
