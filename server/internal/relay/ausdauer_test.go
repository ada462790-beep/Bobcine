// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package relay

import (
	"bufio"
	"bytes"
	"context"
	"crypto/tls"
	"io"
	"log/slog"
	"net"
	"strings"
	"sync"
	"testing"
	"time"

	"bobcine/internal/cert"
)

// Nach einem Abriss einer Leitung, die eine Weile stand, wählt der
// Heimserver gleich wieder — egal, wie viele Abrisse es davor schon gab.
func TestWahlabstandBeginntNachStabilerLeitungNeu(t *testing.T) {
	altAnfang, altStabil := wahlAnfang, leitungStabil
	wahlAnfang, leitungStabil = 20*time.Millisecond, 30*time.Millisecond
	defer func() { wahlAnfang, leitungStabil = altAnfang, altStabil }()

	zert, _, err := cert.Anlegen(t.TempDir()+"/c.pem", t.TempDir()+"/k.pem", []string{"127.0.0.1"})
	if err != nil {
		t.Fatal(err)
	}
	l, err := tls.Listen("tcp", "127.0.0.1:0", TLSAufbau(zert))
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	// Der Vermittler nimmt an, hält die Leitung länger als leitungStabil
	// und reisst sie dann ab — zehnmal.
	gemeldet := make(chan time.Time, 32)
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			go func() {
				defer c.Close()
				if _, err := AnmeldungLesen(c, bufio.NewReader(c)); err != nil {
					return
				}
				_ = Bereit(c)
				gemeldet <- time.Now()
				time.Sleep(50 * time.Millisecond)
			}()
		}
	}()
	ctx, aus := context.WithCancel(context.Background())
	h := &Heimseite{Vermittler: l.Addr().String(), Geheimnis: "ein-ausreichend-langes-geheimnis",
		Ziel: "127.0.0.1:1", Fingerabdruck: cert.Fingerabdruck(zert), Log: leise()}
	fertig := make(chan struct{})
	go func() { h.Laufen(ctx); close(fertig) }()
	defer func() { aus(); <-fertig }()

	// Mit wachsendem Abstand bräuchten zehn Runden über zehn Sekunden
	// (20 ms · 2⁹), mit gleichbleibendem unter einer.
	ende := time.After(8 * time.Second)
	for i := range 10 {
		select {
		case <-gemeldet:
		case <-ende:
			t.Fatalf("nach 8 s erst %d von 10 Verbindungen — der Abstand wächst über stabile Leitungen hinweg", i)
		}
	}
}

// langsamesBereit verzögert genau das Schreiben von BEREIT. So wird das
// Fenster zwischen Eintragen und BEREIT breit genug zum Prüfen.
type langsamesBereit struct{ net.Conn }

func (c langsamesBereit) Write(p []byte) (int, error) {
	if strings.HasPrefix(string(p), "BEREIT") {
		time.Sleep(150 * time.Millisecond)
	}
	return c.Conn.Write(p)
}

// BEREIT kommt immer vor dem ersten OEFFNE, auch wenn genau beim Melden
// des Heimservers schon Besucher anklopfen.
func TestBereitVorDemErstenOeffne(t *testing.T) {
	v, err := NeuerVermittler("ein-ausreichend-langes-geheimnis", leise())
	if err != nil {
		t.Fatal(err)
	}
	heim, vermittler := paar(t)
	go v.TunnelAnnehmen(langsamesBereit{vermittler})
	r := bufio.NewReader(heim)
	_ = zeileSchreiben(heim, "%s", Gruss)
	_ = zeileSchreiben(heim, "%s %s", Kontrolle, v.Geheimnis)

	// Ein Besucher nach dem anderen, bis die Leitung steht.
	stop := make(chan struct{})
	var wg sync.WaitGroup
	wg.Go(func() {
		for {
			select {
			case <-stop:
				return
			case <-time.After(5 * time.Millisecond):
			}
			b, drueben := net.Pipe()
			wg.Go(func() { v.BesucherAnnehmen(drueben) })
			wg.Go(func() {
				defer b.Close()
				_, _ = b.Write([]byte{0x16})
				_ = b.SetReadDeadline(time.Now().Add(300 * time.Millisecond))
				_, _ = io.Copy(io.Discard, b)
			})
		}
	})
	_ = heim.SetReadDeadline(time.Now().Add(3 * time.Second))
	erste, err := zeileLesen(r)
	close(stop)
	_ = heim.Close()
	wg.Wait()
	if err != nil || erste != "BEREIT" {
		t.Fatalf("erste Zeile %q (%v), erwartet BEREIT", erste, err)
	}
}

// Belegen Fremde alle Plätze am Tunnelport, kommt der Heimserver trotzdem
// durch: Seine Adresse ist bekannt, seit er sich ausgewiesen hat.
func TestHeimserverNichtAussperrbar(t *testing.T) {
	a := vermittlerAufstellen(t, func(v *Vermittler) { v.MaxAnmeldungen, v.MaxJeAdresse = 2, 2 })
	anmelden := func() error {
		c, err := (&tls.Dialer{NetDialer: &net.Dialer{Timeout: 3 * time.Second},
			Config: &tls.Config{InsecureSkipVerify: true}}).Dial("tcp", a.tunnelAddr)
		if err != nil {
			return err
		}
		t.Cleanup(func() { c.Close() })
		return AnmeldungSenden(c, bufio.NewReader(c), Anmeldung{Rolle: Kontrolle, Geheimnis: a.v.Geheimnis})
	}
	if err := anmelden(); err != nil {
		t.Fatalf("erste Anmeldung: %v", err)
	}
	for range 2 {
		waehle(t, "127.0.0.2", a.tunnelAddr) // stumm: belegt einen Platz
	}
	// Angenommen wird nebenher — warten, bis beide wirklich drin sind.
	for bis := time.Now().Add(5 * time.Second); ; time.Sleep(5 * time.Millisecond) {
		a.v.mu.Lock()
		offen := a.v.anmeldungen.offen
		a.v.mu.Unlock()
		if offen == 2 {
			break
		}
		if time.Now().After(bis) {
			t.Fatalf("Aufbau: %d statt 2 Plätze belegt", offen)
		}
	}
	if c := waehle(t, "127.0.0.3", a.tunnelAddr); !sofortZu(t, c) {
		t.Fatal("Aufbau: die Plätze für Fremde sind noch nicht voll")
	}
	if err := anmelden(); err != nil {
		t.Fatalf("der Heimserver kommt nicht mehr durch: %v", err)
	}
}

// Viele falsche Geheimnisse ergeben nicht ebenso viele Zeilen im Protokoll.
func TestFalschesGeheimnisFlutetProtokollNicht(t *testing.T) {
	var aus bytes.Buffer
	v, _ := NeuerVermittler("ein-ausreichend-langes-geheimnis", slog.New(slog.NewTextHandler(&aus, nil)))
	jetzt := time.Now()
	for i := range 500 {
		v.falschMelden(jetzt.Add(time.Duration(i) * time.Millisecond))
	}
	v.falschMelden(jetzt.Add(2 * time.Minute))
	if n := strings.Count(aus.String(), "\n"); n != 2 {
		t.Fatalf("%d Zeilen, erwartet 2", n)
	}
	if !strings.Contains(aus.String(), "versuche=500") {
		t.Fatalf("die Sammelzeile nennt die Zahl nicht: %s", aus.String())
	}
}

// Hat Bobcine geschlossen, gibt der Besucher seinen Platz her, auch wenn er
// selbst nie auflegt. Schliesst dagegen der Besucher seine Seite, kommt die
// Antwort noch ganz an.
func TestNachlaufNachDemEnde(t *testing.T) {
	const ruhe, nachlauf = 10 * time.Second, 200 * time.Millisecond
	t.Run("Bobcine schliesst zuerst", func(t *testing.T) {
		besucher, besucherInnen := paar(t)
		heim, heimInnen := paar(t)
		fertig := make(chan struct{})
		go func() { durchreichen(besucherInnen, heimInnen, ruhe, nachlauf); close(fertig) }()
		_, _ = heim.Write([]byte("antwort"))
		_ = heim.Close()
		if b, err := io.ReadAll(besucher); err != nil || string(b) != "antwort" {
			t.Fatalf("beim Besucher kam %q an (%v)", b, err)
		}
		select {
		case <-fertig: // besucher ist absichtlich noch offen
		case <-time.After(3 * time.Second):
			t.Fatal("der Platz bleibt belegt, bis der Besucher auflegt")
		}
	})
	t.Run("Besucher schliesst zuerst", func(t *testing.T) {
		besucher, besucherInnen := paar(t)
		heim, heimInnen := paar(t)
		go durchreichen(besucherInnen, heimInnen, ruhe, nachlauf)
		_ = besucher.(*net.TCPConn).CloseWrite()
		if _, err := io.ReadAll(heim); err != nil {
			t.Fatal(err)
		}
		time.Sleep(3 * nachlauf)
		_, _ = heim.Write([]byte("später"))
		_ = heim.Close()
		if b, err := io.ReadAll(besucher); err != nil || string(b) != "später" {
			t.Fatalf("beim Besucher kam %q an (%v)", b, err)
		}
	})
}
