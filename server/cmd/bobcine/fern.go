// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package main

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	stdlog "log"
	"log/slog"
	"net"
	"net/http"
	"os"
	"strings"
	"time"

	"bobcine/internal/api"
	"bobcine/internal/cert"
	"bobcine/internal/relay"
)

// tlsStand: ein Zertifikat, mit dem sich Bobcine an einem Eingang ausweist.
type tlsStand struct {
	conf *tls.Config
	// abdruck: SHA-256 des Zertifikats, das gerade gilt (Hex).
	abdruck func() string
	eigenes bool // selbst ausgestellt
}

// portZertifikat: womit sich der gemeinsame Port ausweist — mit dem
// mitgebrachten Zertifikat, sonst mit einem eigenen ohne Adressen und Namen
// aus dem Heimnetz (cert.FuerDenPort).
func portZertifikat(o Optionen, log *slog.Logger) (*tlsStand, error) {
	if o.TLSCert != "" || o.TLSKey != "" {
		t, err := zertifikatLaden(o)
		if err == nil || o.TLSAn {
			return t, err
		}
		// Ein Zertifikat ohne BOBCINE_TLS blieb bisher unbenutzt; ist es
		// kaputt, soll der Server deshalb nicht plötzlich stehen.
		log.Warn("Das angegebene Zertifikat lässt sich nicht lesen — Bobcine nimmt sein eigenes", "fehler", err)
	}
	zert, _, err := cert.FuerDenPort(o.DataDir)
	if err != nil {
		return nil, fmt.Errorf("zertifikat: %w", err)
	}
	return festesZertifikat(zert, true), nil
}

func festesZertifikat(zert tls.Certificate, eigenes bool) *tlsStand {
	fest := cert.Fingerabdruck(zert)
	return &tlsStand{eigenes: eigenes, abdruck: func() string { return fest },
		conf: &tls.Config{Certificates: []tls.Certificate{zert}, MinVersion: tls.VersionTLS12}}
}

// zertifikatLaden holt das mitgebrachte Zertifikat oder das eigene für
// BOBCINE_TLS und den Vermittler (und legt es beim ersten Mal an).
func zertifikatLaden(o Optionen) (*tlsStand, error) {
	namen := []string{"localhost", "127.0.0.1"}
	if o.TLSName != "" {
		namen = append([]string{o.TLSName}, namen...)
	}
	// Adressen und Namen aus dem Heimnetz nur, wenn der Eingang auf 8920
	// ausdrücklich gewünscht ist: Über den Vermittler sähe sie jeder. Ein
	// schon angelegtes Zertifikat bleibt, wie es ist — Apps haben seinen
	// Fingerabdruck festgenagelt.
	if o.TLSHeim {
		namen = append(namen, eigeneAdressen()...)
	}
	zert, woher, err := cert.Laden(o.TLSCert, o.TLSKey, o.DataDir, namen)
	if err != nil {
		return nil, fmt.Errorf("zertifikat: %w", err)
	}
	t := festesZertifikat(zert, woher.SelbstAusgestellt)
	if o.TLSCert != "" {
		// Ein mitgebrachtes Zertifikat (etwa von Let's Encrypt) wird
		// erneuert, während Bobcine läuft — dann das neue nehmen.
		n := cert.NeuerNachlader(o.TLSCert, o.TLSKey, zert)
		fest := t.abdruck
		t.conf = &tls.Config{GetCertificate: n.Zertifikat, MinVersion: tls.VersionTLS12}
		t.abdruck = func() string {
			c, err := n.Zertifikat(nil)
			if err != nil {
				return fest()
			}
			return cert.Fingerabdruck(*c)
		}
	}
	return t, nil
}

// verschluesseltHoeren öffnet den zweiten, nur verschlüsselten Eingang
// (BOBCINE_TLS). Seit der gewöhnliche Port selbst auch HTTPS spricht
// (internal/eingang), braucht es ihn nur noch, wer ihn schon benutzt.
func verschluesseltHoeren(o Optionen, h http.Handler, t *tlsStand, log *slog.Logger,
	errCh chan<- error) (*http.Server, error) {

	if !o.TLSAn {
		return nil, nil
	}
	srv := &http.Server{
		Addr:              o.TLSAddr,
		Handler:           api.MitZertifikat(t.abdruck, h),
		TLSConfig:         t.conf.Clone(),
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       120 * time.Second,
		MaxHeaderBytes:    maxKopf,
		ErrorLog:          ohneHandschlag(log),
	}
	l, err := hoeren(o.TLSAddr)
	if err != nil {
		return nil, fmt.Errorf("verschlüsselter eingang %s: %w", o.TLSAddr, err)
	}
	art := "mitgebrachtes Zertifikat"
	if t.eigenes {
		art = "eigenes Zertifikat"
	}
	log.Info("Verschlüsselter Eingang offen", "adresse", o.TLSAddr, "zertifikat", art,
		"fingerabdruck", cert.Lesbar(t.abdruck()))
	go func() {
		if err := srv.ServeTLS(l, "", ""); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
	}()
	return srv, nil
}

// ohneHandschlag: net/http meldet jeden gescheiterten TLS-Handschlag samt
// Adresse. An einem Port im Internet klopfen Tag und Nacht Scanner an — das
// gehört nicht ins Protokoll (und soll keine Platte wecken). Alles andere,
// auch ein Absturz in einer Anfrage, bleibt ein Fehler.
func ohneHandschlag(log *slog.Logger) *stdlog.Logger {
	return stdlog.New(handschlagFilter{log}, "", 0)
}

type handschlagFilter struct{ log *slog.Logger }

func (f handschlagFilter) Write(b []byte) (int, error) {
	text := strings.TrimSpace(string(b))
	if strings.HasPrefix(text, "http: TLS handshake error") {
		f.log.Debug("Handschlag gescheitert")
	} else {
		f.log.Error(text)
	}
	return len(b), nil
}

// fernzugriffStarten hält die Leitung zum Vermittler und meldet der
// Verwaltung, wie es darum steht.
func fernzugriffStarten(ctx context.Context, o Optionen, srv *api.Server,
	t *tlsStand, h http.Handler,
	log *slog.Logger) (*relay.Heimseite, error) {

	if o.RelayGeheim == "" {
		return nil, errors.New("für den fernzugriff fehlt das geheimnis " +
			"(--relay-secret oder BOBCINE_RELAY_SECRET).\n" +
			"Es muss dasselbe sein wie beim Vermittler.")
	}
	if o.RelayFinger == "" {
		// Ohne Fingerabdruck wird nach den üblichen Regeln geprüft. Das
		// genügt, wenn der Vermittler ein öffentliches Zertifikat hat —
		// bei einem selbst ausgestellten aber nicht, und dann scheitert
		// die Verbindung. Lieber vorher sagen.
		log.Info("Kein Fingerabdruck für den Vermittler angegeben — " +
			"sein Zertifikat muss dann von einer öffentlichen Stelle sein")
	}

	// Das Ziel ist ein eigener verschlüsselter Eingang nur für den
	// Vermittler, auf 127.0.0.1 und einem freien Port. Dadurch verlässt
	// nichts Unverschlüsseltes den Rechner, der Vermittler bekommt nur
	// Bytes zu sehen, mit denen er nichts anfangen kann — und Bobcine weiss
	// bei jeder Anfrage, die hier ankommt, sicher: Sie kommt von unterwegs.
	// Das Heimnetz allein wäre kein Beweis; der Vermittler-Tunnel endet ja
	// auch auf diesem Rechner.
	if t == nil {
		return nil, errors.New("fernzugriff ohne verschlüsselten eingang")
	}
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, fmt.Errorf("eingang für den vermittler: %w", err)
	}
	fernSrv := &http.Server{
		Handler:           nurHTTPS(api.MitZertifikat(t.abdruck, api.VonAussen(srv.NurMitPro(h)))), // Unterwegs schauen gehört zu Pro (api/lizenz.go)
		TLSConfig:         t.conf.Clone(),
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       120 * time.Second,
		MaxHeaderBytes:    maxKopf,
	}
	go func() {
		<-ctx.Done()
		_ = fernSrv.Close()
	}()
	go func() {
		if err := fernSrv.ServeTLS(l, "", ""); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Error("eingang für den vermittler", "err", err)
		}
	}()
	ziel := l.Addr().String()
	srv.SetzeErlaubteHosts(o.Vermittler)

	hs := &relay.Heimseite{
		Vermittler:           o.Vermittler,
		Geheimnis:            o.RelayGeheim,
		Ziel:                 ziel,
		Fingerabdruck:        o.RelayFinger,
		EigenerFingerabdruck: cert.Lesbar(t.abdruck()),
		Log:                  log,
	}
	srv.SetFernzugriff(func() any { return hs.Zustand() })

	go hs.Laufen(ctx)
	log.Info("Fernzugriff eingerichtet", "vermittler", o.Vermittler, "ziel", ziel)
	return hs, nil
}

// eigeneAdressen sammelt die IP-Adressen dieses Rechners, damit das eigene
// Zertifikat auch dann passt, wenn jemand die Adresse direkt eintippt.
func eigeneAdressen() []string {
	var out []string
	adr, err := net.InterfaceAddrs()
	if err != nil {
		return out
	}
	for _, a := range adr {
		n, ok := a.(*net.IPNet)
		if !ok || n.IP.IsLoopback() {
			continue
		}
		if v4 := n.IP.To4(); v4 != nil {
			out = append(out, v4.String())
		}
	}
	if name, err := os.Hostname(); err == nil && name != "" {
		out = append(out, name)
	}
	return out
}

// nurHTTPS sagt dem Browser unterwegs, die Adresse des Fernzugriffs nur
// noch verschlüsselt aufzurufen (HSTS) — auch wenn jemand „http://" tippt
// oder ein öffentliches WLAN die erste Anfrage umleiten will. Nur hier:
// Der Name des Fernzugriffs spricht ausschliesslich HTTPS. Im Heimnetz
// (Port 8097, unverschlüsselt) würde derselbe Kopf den Namen des NAS auf
// HTTPS festnageln und die Oberfläche dort aussperren. Ohne
// includeSubDomains, damit nichts anderes unter derselben Domain betroffen
// ist.
func nurHTTPS(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Strict-Transport-Security", "max-age=31536000")
		h.ServeHTTP(w, r)
	})
}
