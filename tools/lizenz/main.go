// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

// bobcine-lizenz erzeugt Schlüsselpaare und stellt Lizenzen für Bobcine
// Plus und Pro aus — von Hand oder aus dem späteren Shop-Dienst heraus
// (Webhook von Paddle oder Stripe → bobcine-lizenz ausstellen → E-Mail;
// siehe README.md, „Bobcine Plus und Pro“).
//
//	bobcine-lizenz schluessel [-datei geheim.txt]
//	    Neues Ed25519-Paar. Der öffentliche Teil gehört in
//	    server/internal/lizenz/oeffentlicher_schluessel.txt (oder per
//	    -ldflags in den Server), der geheime nur in den Shop-Dienst.
//
//	bobcine-lizenz ausstellen -produkt plus-jahr [-server KENNUNG] [-json]
//	bobcine-lizenz ausstellen -stufe plus|pro|ultimate [-monate N | -bis 2027-12-31] …
//	    Der geheime Schlüssel kommt aus BOBCINE_LIZENZ_GEHEIM (Base64 des
//	    32-Byte-Seeds) oder -geheim-datei; -platzhalter nimmt das offen
//	    bekannte Test-Paar. -id setzt die Lizenz-ID (beim Verlängern
//	    dieselbe wie vorher), sonst eine neue.
//
//	bobcine-lizenz pruefen [-oeffentlich BASE64 | -platzhalter] BOBC-…
//	    Zeigt den Inhalt und prüft die Unterschrift.
//
//	bobcine-lizenz produkte
//	    Die Produkte aus preise.json (der einzigen Stelle mit Preisen).
package main

import (
	"crypto/ed25519"
	"crypto/rand"
	_ "embed"
	"encoding/base64"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"sort"
	"strings"
	"time"
)

//go:embed preise.json
var preiseEingebaut []byte

func main() {
	if err := run(os.Args[1:], os.Stdout, os.Getenv); err != nil {
		fmt.Fprintln(os.Stderr, "bobcine-lizenz:", err)
		os.Exit(1)
	}
}

const hilfe = `bobcine-lizenz schluessel | ausstellen | pruefen | produkte  (-h für Einzelheiten)`

func run(args []string, aus io.Writer, env func(string) string) error {
	if len(args) == 0 {
		return errors.New(hilfe)
	}
	switch args[0] {
	case "schluessel":
		return befehlSchluessel(args[1:], aus)
	case "ausstellen":
		return befehlAusstellen(args[1:], aus, env, time.Now)
	case "pruefen":
		return befehlPruefen(args[1:], aus)
	case "produkte":
		return befehlProdukte(args[1:], aus)
	}
	return errors.New(hilfe)
}

func befehlSchluessel(args []string, aus io.Writer) error {
	fs := flag.NewFlagSet("schluessel", flag.ContinueOnError)
	datei := fs.String("datei", "", "geheimen Schlüssel in diese Datei schreiben (0600) statt ausgeben")
	if err := fs.Parse(args); err != nil {
		return err
	}
	oeff, geheim, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return err
	}
	g := base64.StdEncoding.EncodeToString(geheim.Seed())
	if *datei != "" {
		if err := os.WriteFile(*datei, []byte(g+"\n"), 0o600); err != nil {
			return err
		}
		fmt.Fprintf(aus, "geheim:      in %s (nur für den Shop-Dienst, nie ins Repository)\n", *datei)
	} else {
		fmt.Fprintf(aus, "geheim (BOBCINE_LIZENZ_GEHEIM): %s\n", g)
	}
	fmt.Fprintf(aus, "öffentlich (server/internal/lizenz/oeffentlicher_schluessel.txt): %s\n",
		base64.StdEncoding.EncodeToString(oeff))
	return nil
}

// geheimLesen: aus -geheim-datei, sonst BOBCINE_LIZENZ_GEHEIM.
func geheimLesen(datei string, env func(string) string) (ed25519.PrivateKey, error) {
	text := env("BOBCINE_LIZENZ_GEHEIM")
	if datei != "" {
		b, err := os.ReadFile(datei)
		if err != nil {
			return nil, err
		}
		text = string(b)
	}
	if strings.TrimSpace(text) == "" {
		return nil, errors.New("kein geheimer schlüssel: BOBCINE_LIZENZ_GEHEIM, -geheim-datei oder -platzhalter")
	}
	seed, err := base64.StdEncoding.DecodeString(strings.TrimSpace(text))
	if err != nil || len(seed) != ed25519.SeedSize {
		return nil, errors.New("geheimer schlüssel ungültig (base64 von 32 byte erwartet)")
	}
	return ed25519.NewKeyFromSeed(seed), nil
}

type ausgestellt struct {
	Schluessel  string     `json:"schluessel"`
	ID          string     `json:"id"`
	Stufe       string     `json:"stufe"`
	Ultimate    bool       `json:"ultimate"`
	Ausgestellt time.Time  `json:"ausgestellt"`
	GueltigBis  *time.Time `json:"gueltigBis,omitempty"`
	Server      string     `json:"server,omitempty"`
}

func befehlAusstellen(args []string, aus io.Writer, env func(string) string, uhr func() time.Time) error {
	fs := flag.NewFlagSet("ausstellen", flag.ContinueOnError)
	produkt := fs.String("produkt", "", "Produkt aus preise.json (plus-jahr, ultimate …)")
	stufeText := fs.String("stufe", "", "plus, pro oder ultimate (statt -produkt)")
	monate := fs.Int("monate", 0, "Laufzeit in Monaten (0 = ohne Ablauf)")
	bisText := fs.String("bis", "", "gültig bis (JJJJ-MM-TT, statt -monate)")
	server := fs.String("server", "", "an diese Server-Kennung binden (aus der Verwaltung, optional)")
	id := fs.String("id", "", "Lizenz-ID (beim Verlängern die bisherige)")
	ab := fs.String("ab", "", "Laufzeit ab diesem Tag rechnen (JJJJ-MM-TT; beim Verlängern der alte Ablauf)")
	geheimDatei := fs.String("geheim-datei", "", "Datei mit dem geheimen Schlüssel")
	mitPlatzhalter := fs.Bool("platzhalter", false, "mit dem offen bekannten Test-Paar unterschreiben")
	preise := fs.String("preise", "", "andere preise.json")
	alsJSON := fs.Bool("json", false, "Ausgabe als JSON (für den Shop-Dienst)")
	if err := fs.Parse(args); err != nil {
		return err
	}

	var st stufe
	laufzeit := *monate
	switch {
	case *produkt != "" && *stufeText != "":
		return errors.New("entweder -produkt oder -stufe")
	case *produkt != "":
		liste, err := produkteLesen(*preise)
		if err != nil {
			return err
		}
		p, ok := liste.Produkte[*produkt]
		if !ok {
			return fmt.Errorf("unbekanntes produkt %q (bobcine-lizenz produkte)", *produkt)
		}
		if st, err = stufeAus(p.Stufe); err != nil {
			return err
		}
		laufzeit = p.Monate
	case *stufeText == "ultimate":
		st, laufzeit = pro, 0
	case *stufeText != "":
		var err error
		if st, err = stufeAus(*stufeText); err != nil {
			return err
		}
	default:
		return errors.New("-produkt oder -stufe fehlt")
	}

	var geheim ed25519.PrivateKey
	var err error
	if *mitPlatzhalter {
		geheim = platzhalter()
	} else if geheim, err = geheimLesen(*geheimDatei, env); err != nil {
		return err
	}

	jetzt := uhr().UTC().Truncate(time.Second)
	l := lizenz{ID: *id, Stufe: st, Ausgestellt: jetzt, Server: strings.ToUpper(strings.ReplaceAll(*server, "-", ""))}
	if l.ID == "" {
		l.ID = neueID()
	}
	start := jetzt
	if *ab != "" {
		t, err := time.Parse("2006-01-02", *ab)
		if err != nil {
			return fmt.Errorf("-ab: %w", err)
		}
		if t.After(start) {
			start = t
		}
	}
	switch {
	case *bisText != "":
		t, err := time.Parse("2006-01-02", *bisText)
		if err != nil {
			return fmt.Errorf("-bis: %w", err)
		}
		l.GueltigBis = t.Add(24*time.Hour - time.Second) // bis Ende des Tages (UTC)
	case laufzeit > 0:
		l.GueltigBis = start.AddDate(0, laufzeit, 0)
	}
	s, err := ausstellen(geheim, l)
	if err != nil {
		return err
	}
	if !*alsJSON {
		fmt.Fprintln(aus, s)
		return nil
	}
	out := ausgestellt{Schluessel: s, ID: l.ID, Stufe: st.String(), Ausgestellt: l.Ausgestellt,
		Ultimate: st == pro && l.GueltigBis.IsZero(), Server: l.Server}
	if !l.GueltigBis.IsZero() {
		out.GueltigBis = &l.GueltigBis
	}
	enc := json.NewEncoder(aus)
	enc.SetIndent("", "  ")
	return enc.Encode(out)
}

func stufeAus(s string) (stufe, error) {
	switch s {
	case "plus":
		return plus, nil
	case "pro":
		return pro, nil
	}
	return 0, fmt.Errorf("unbekannte stufe %q (plus, pro, ultimate)", s)
}

func befehlPruefen(args []string, aus io.Writer) error {
	fs := flag.NewFlagSet("pruefen", flag.ContinueOnError)
	oeffText := fs.String("oeffentlich", "", "öffentlicher Schlüssel (Base64)")
	mitPlatzhalter := fs.Bool("platzhalter", false, "gegen das Test-Paar prüfen")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() < 1 {
		return errors.New("schlüssel fehlt")
	}
	var oeff ed25519.PublicKey
	switch {
	case *mitPlatzhalter:
		oeff = platzhalter().Public().(ed25519.PublicKey)
	case *oeffText != "":
		b, err := base64.StdEncoding.DecodeString(strings.TrimSpace(*oeffText))
		if err != nil || len(b) != ed25519.PublicKeySize {
			return errors.New("öffentlicher schlüssel ungültig")
		}
		oeff = b
	default:
		return errors.New("-oeffentlich oder -platzhalter fehlt")
	}
	l, err := pruefen(oeff, strings.Join(fs.Args(), ""))
	if err != nil {
		return err
	}
	bis := "ohne Ablauf"
	if !l.GueltigBis.IsZero() {
		bis = l.GueltigBis.Format(time.RFC3339)
	}
	name := l.Stufe.String()
	if l.Stufe == pro && l.GueltigBis.IsZero() {
		name = "pro (Ultimate)"
	}
	srv := "nicht gebunden"
	if l.Server != "" {
		srv = l.Server
	}
	fmt.Fprintf(aus, "gültig unterschrieben\nid:          %s\nstufe:       %s\nausgestellt: %s\ngültig bis:  %s\nserver:      %s\n",
		l.ID, name, l.Ausgestellt.Format(time.RFC3339), bis, srv)
	return nil
}

type produkt struct {
	Stufe  string   `json:"stufe"`
	Monate int      `json:"monate"`
	Preis  *float64 `json:"preis"`
}

type produktListe struct {
	Waehrung string             `json:"waehrung"`
	Produkte map[string]produkt `json:"produkte"`
}

func produkteLesen(datei string) (produktListe, error) {
	roh := preiseEingebaut
	if datei != "" {
		var err error
		if roh, err = os.ReadFile(datei); err != nil {
			return produktListe{}, err
		}
	}
	var l produktListe
	if err := json.Unmarshal(roh, &l); err != nil {
		return l, fmt.Errorf("preise.json: %w", err)
	}
	for name, p := range l.Produkte {
		if _, err := stufeAus(p.Stufe); err != nil {
			return l, fmt.Errorf("preise.json, %s: %w", name, err)
		}
		if p.Monate < 0 {
			return l, fmt.Errorf("preise.json, %s: monate negativ", name)
		}
	}
	return l, nil
}

func befehlProdukte(args []string, aus io.Writer) error {
	fs := flag.NewFlagSet("produkte", flag.ContinueOnError)
	preise := fs.String("preise", "", "andere preise.json")
	if err := fs.Parse(args); err != nil {
		return err
	}
	l, err := produkteLesen(*preise)
	if err != nil {
		return err
	}
	namen := make([]string, 0, len(l.Produkte))
	for n := range l.Produkte {
		namen = append(namen, n)
	}
	sort.Strings(namen)
	for _, n := range namen {
		p := l.Produkte[n]
		dauer := "ohne Ablauf"
		if p.Monate > 0 {
			dauer = fmt.Sprintf("%d Monate", p.Monate)
		}
		preis := "Preis noch offen"
		if p.Preis != nil {
			preis = fmt.Sprintf("%.2f %s", *p.Preis, l.Waehrung)
		}
		fmt.Fprintf(aus, "%-12s %-5s %-12s %s\n", n, p.Stufe, dauer, preis)
	}
	return nil
}
