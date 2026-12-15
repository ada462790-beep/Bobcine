// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package helfer

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"runtime"
	"strings"

	"bobcine/internal/helferapi"
	"bobcine/internal/kodieren"
)

// KoppelnOptionen für Koppeln.
type KoppelnOptionen struct {
	KonfigPfad string
	Server     string
	Code       string // aus der Verwaltung, etwa „K7PM-3QXD"
	Name       string // leer = aus der Konfiguration, sonst der Rechnername
	Version    string
	Docker     bool
	// Erkennen: nil = kodieren.Erkennen (Tests ersetzen es).
	Erkennen func(context.Context, kodieren.Werkzeuge) ([]helferapi.Kodierer, error)
}

// Koppeln meldet den Helfer mit einem Kopplungscode beim Server an und
// schreibt Adresse, Kennung und Schlüssel in die Konfiguration. Eine
// vorhandene Konfiguration behält ihre übrigen Einstellungen.
func Koppeln(ctx context.Context, o KoppelnOptionen) (Konfig, error) {
	server, err := ServerAdresse(o.Server)
	if err != nil {
		return Konfig{}, err
	}
	code := strings.TrimSpace(o.Code)
	if code == "" {
		return Konfig{}, errors.New("kein kopplungscode")
	}
	k, err := LadeKonfig(o.KonfigPfad)
	if errors.Is(err, os.ErrNotExist) {
		k, err = NeueKonfig(), nil
	}
	if err != nil {
		return Konfig{}, err
	}
	if o.Name != "" {
		k.Name = o.Name
	}
	if k.Name == "" {
		k.Name = Rechnername()
	}
	erkennen := o.Erkennen
	if erkennen == nil {
		erkennen = kodieren.Erkennen
	}
	kod, err := erkennen(ctx, Werkzeuge(k))
	if err != nil {
		return Konfig{}, fmt.Errorf("FFmpeg: %w", err)
	}
	f := helferapi.Faehigkeiten{Name: k.Name, System: runtime.GOOS + "/" + runtime.GOARCH, Version: o.Version,
		Vertrag: helferapi.Version, Kodierer: kod, Gewaehlt: gewaehltAus(kod, k.Verfahren), Docker: o.Docker}
	c := NeuerClient(server, "", "")
	ant, err := c.Koppeln(ctx, helferapi.KoppelnAnfrage{Code: code, Faehigkeiten: f})
	if err != nil {
		switch statusVon(err) {
		case http.StatusPaymentRequired:
			return Konfig{}, fmt.Errorf("der Server braucht Bobcine Plus für Helfer: %w", err)
		case http.StatusUpgradeRequired:
			return Konfig{}, fmt.Errorf("der Server verlangt eine neuere Fassung des Helfers: %w", err)
		}
		return Konfig{}, err
	}
	k.Server, k.HelferID, k.Schluessel = server, ant.HelferID, ant.Schluessel
	if err := SpeichereKonfig(o.KonfigPfad, k); err != nil {
		return Konfig{}, err
	}
	return k, nil
}

// Abmelden meldet den Helfer beim Server ab und löscht Kennung und
// Schlüssel aus der Konfiguration (die übrigen Einstellungen bleiben).
// Kennt der Server den Helfer schon nicht mehr (401), gilt das auch als
// abgemeldet. Ist der Server nicht erreichbar, bleibt alles, wie es ist.
func Abmelden(ctx context.Context, konfigPfad string) error {
	k, err := LadeKonfig(konfigPfad)
	if err != nil {
		return err
	}
	if !k.Gekoppelt() {
		return nil
	}
	err = NeuerClient(k.Server, k.HelferID, k.Schluessel).Abmelden(ctx)
	if err != nil && statusVon(err) != http.StatusUnauthorized {
		return err
	}
	k.HelferID, k.Schluessel = "", ""
	return SpeichereKonfig(konfigPfad, k)
}

// Fehlerarten von Koppeln, maschinenlesbar für die Windows-App: Der
// Befehl „koppeln" schreibt bei einem Fehler zusätzlich eine Zeile
// „fehlerart=<art>" nach stderr, damit die App nicht aus übersetzten
// Sätzen raten muss.
const (
	FehlerartCode       = "code"       // Code falsch, abgelaufen oder schon benutzt
	FehlerartPlus       = "plus"       // der Server braucht Bobcine Plus
	FehlerartVeraltet   = "veraltet"   // der Server verlangt einen neueren Helfer
	FehlerartErreichbar = "erreichbar" // Server nicht erreichbar
	FehlerartBremse     = "bremse"     // zu viele Versuche, kurz warten
	FehlerartAnderes    = "anderes"
)

// Fehlerart ordnet einen Fehler von Koppeln einer Fehlerart zu.
func Fehlerart(err error) string {
	switch statusVon(err) {
	case http.StatusPaymentRequired:
		return FehlerartPlus
	case http.StatusUpgradeRequired:
		return FehlerartVeraltet
	case http.StatusTooManyRequests:
		return FehlerartBremse
	case http.StatusBadRequest, http.StatusUnauthorized, http.StatusForbidden, http.StatusNotFound, http.StatusGone:
		return FehlerartCode
	case 0:
		var ne net.Error
		var oe *net.OpError
		if errors.As(err, &ne) || errors.As(err, &oe) || errors.Is(err, context.DeadlineExceeded) {
			return FehlerartErreichbar
		}
	}
	return FehlerartAnderes
}
