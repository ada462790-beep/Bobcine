// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

// Package portfreigabe bittet den Router im Heimnetz, einen Port an Bobcine
// weiterzuleiten — über PCP (RFC 6887), NAT-PMP (RFC 6886) oder UPnP IGD.
//
// Nichts davon geschieht von selbst: Erst wenn der Besitzer „Von unterwegs
// schauen" einschaltet, fragt Bobcine, und nur den einen Router, über den
// dieser Rechner ins Internet geht. Alles, was der Router antwortet, gilt
// als fremd: Antworten zählen nur von seiner Adresse, sind in Grösse und
// Zeit begrenzt, und Adressen in seinen Beschreibungen dürfen nur auf ihn
// selbst zeigen — sonst könnte ein Gerät im Heimnetz Bobcine dazu bringen,
// beliebige andere Rechner abzufragen.
//
// Die Freigabe läuft nach Dauer ab, wenn Bobcine sie nicht erneuert. Ein
// abgeschalteter Server lässt so keine offene Tür zurück (ausser bei
// Routern, die nur Freigaben ohne Ablauf kennen).
package portfreigabe

import (
	"context"
	"errors"
	"net/netip"
	"time"
)

// Dauer einer Freigabe. Erneuert wird nach der Hälfte.
const Dauer = time.Hour

var (
	// ErrKeinRouter: Niemand antwortet — der Router kann es nicht, oder es
	// ist ausgeschaltet (bei vielen die Vorgabe).
	ErrKeinRouter = errors.New("der router bietet keine automatische portfreigabe an")
	// ErrAbgelehnt: Der Router antwortet, will aber nicht.
	ErrAbgelehnt = errors.New("der router lehnt die portfreigabe ab")
	// ErrBelegt: Der Port ist schon an ein anderes Gerät vergeben.
	ErrBelegt = errors.New("der port ist im router schon vergeben")
)

// Router: der Weg ins Internet, wie ihn dieser Rechner sieht.
type Router struct {
	Gateway netip.Addr // Adresse des Routers im Heimnetz
	Eigene  netip.Addr // die eigene Adresse in Richtung Router

	// Andere Ports als üblich, nur für Tests.
	portPMP, portSSDP uint16
}

// Freigabe: was der Router geöffnet hat.
type Freigabe struct {
	Extern    netip.Addr // die Adresse des Routers im Internet; ungültig = unbekannt
	Port      uint16     // der Port dort
	Intern    uint16     // der Port hier
	Verfahren string     // "pcp", "natpmp" oder "upnp"
	Dauer     time.Duration
	steuerung string // UPnP: Adresse und Art des Dienstes, zum Schliessen
	dienst    string
	schluss   [12]byte // PCP: die Zufallszahl der Freigabe
}

// Oeffnen leitet extern (TCP) an intern auf diesem Rechner weiter. Ist
// extern belegt, kommt ErrBelegt, und der Aufrufer wählt einen anderen. vorher
// (oder nil) ist die Freigabe, die erneuert wird.
func Oeffnen(ctx context.Context, r Router, extern, intern uint16, vorher *Freigabe) (*Freigabe, error) {
	if !r.Gateway.Is4() || !r.Gateway.IsPrivate() && r.portPMP == 0 || !r.Eigene.IsValid() {
		return nil, ErrKeinRouter
	}
	// NAT-PMP und PCP antworten in Millisekunden oder gar nicht, darum zuerst.
	f, err := r.pcpOeffnen(ctx, extern, intern, vorher)
	if err == nil {
		return f, nil
	}
	if errors.Is(err, errAlteFassung) {
		if f, err = r.pmpOeffnen(ctx, extern, intern); err == nil {
			return f, nil
		}
	}
	u, uerr := r.upnpOeffnen(ctx, extern, intern)
	if uerr == nil {
		return u, nil
	}
	// Die Absage sagt mehr als das Schweigen.
	if errors.Is(uerr, ErrKeinRouter) {
		return nil, err
	}
	return nil, uerr
}

// Schliessen nimmt eine Freigabe zurück.
func Schliessen(ctx context.Context, r Router, f *Freigabe) error {
	switch f.Verfahren {
	case "pcp":
		return r.pcpSchliessen(ctx, f)
	case "natpmp":
		return r.pmpSchliessen(ctx, f)
	case "upnp":
		return r.upnpSchliessen(ctx, f)
	}
	return ErrKeinRouter
}
