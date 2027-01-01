// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package portfreigabe

// NAT-PMP (RFC 6886) und sein Nachfolger PCP (RFC 6887): kleine
// UDP-Nachrichten an Port 5351 des Routers.

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"net"
	"net/netip"
	"time"
)

const (
	pmpPort      = 5351
	protokollTCP = 6
	// Wiederholungen mit wachsendem Abstand: zusammen gut 1,7 s.
	pmpVersuche = 3
	pmpWarten   = 250 * time.Millisecond
)

// errAlteFassung: Der Router spricht NAT-PMP, aber kein PCP.
var errAlteFassung = errors.New("router spricht nur nat-pmp")

// fragen schickt eine Nachricht an den Router und wartet auf die erste
// Antwort von ihm, die passt annimmt. Die Verbindung ist auf seine Adresse
// festgelegt: Was von anderswo kommt, verwirft schon das Betriebssystem.
func (r Router) fragen(ctx context.Context, frage []byte, passt func([]byte) bool) ([]byte, error) {
	port := r.portPMP
	if port == 0 {
		port = pmpPort
	}
	var d net.Dialer
	c, err := d.DialContext(ctx, "udp4", netip.AddrPortFrom(r.Gateway, port).String())
	if err != nil {
		return nil, ErrKeinRouter
	}
	defer c.Close()
	warte := pmpWarten
	puffer := make([]byte, 1100) // PCP erlaubt höchstens 1100 Bytes
	for range pmpVersuche {
		bis := time.Now().Add(warte)
		if e, ok := ctx.Deadline(); ok && e.Before(bis) {
			bis = e
		}
		_ = c.SetDeadline(bis)
		if _, err := c.Write(frage); err != nil {
			return nil, ErrKeinRouter
		}
		for {
			n, err := c.Read(puffer)
			if err != nil {
				var ne net.Error
				if errors.As(err, &ne) && ne.Timeout() {
					break
				}
				return nil, ErrKeinRouter // Port zu: der Router kann es nicht
			}
			if passt(puffer[:n]) {
				return bytes.Clone(puffer[:n]), nil
			}
		}
		if ctx.Err() != nil {
			break
		}
		warte *= 2
	}
	return nil, ErrKeinRouter
}

// ---------------------------------------------------------------- NAT-PMP

func (r Router) pmpOeffnen(ctx context.Context, extern, intern uint16) (*Freigabe, error) {
	a, err := r.fragen(ctx, []byte{0, 0}, func(b []byte) bool { return len(b) >= 4 && b[0] == 0 && b[1] == 128 })
	if err != nil {
		return nil, err
	}
	var adr netip.Addr
	if binary.BigEndian.Uint16(a[2:]) == 0 && len(a) >= 12 {
		adr = netip.AddrFrom4([4]byte(a[8:12]))
	}
	gegeben, dauer, err := r.pmpFreigeben(ctx, extern, intern, Dauer)
	if err != nil {
		return nil, err
	}
	f := &Freigabe{Extern: adr, Port: gegeben, Intern: intern, Verfahren: "natpmp", Dauer: dauer}
	if gegeben != extern {
		// Der Router hat einen anderen Port gewählt, weil der gewünschte
		// vergeben ist. Den nimmt Bobcine nicht einfach so — die Apps
		// müssten ihn kennen —, sondern probiert selbst einen nächsten.
		_ = r.pmpSchliessen(ctx, f)
		return nil, ErrBelegt
	}
	return f, nil
}

func (r Router) pmpFreigeben(ctx context.Context, extern, intern uint16, dauer time.Duration) (uint16, time.Duration, error) {
	frage := make([]byte, 12)
	frage[1] = 2 // TCP
	binary.BigEndian.PutUint16(frage[4:], intern)
	binary.BigEndian.PutUint16(frage[6:], extern)
	binary.BigEndian.PutUint32(frage[8:], uint32(dauer/time.Second))
	a, err := r.fragen(ctx, frage, func(b []byte) bool {
		if len(b) < 4 || b[0] != 0 || b[1] != 130 {
			return false
		}
		return binary.BigEndian.Uint16(b[2:]) != 0 || len(b) >= 16 && binary.BigEndian.Uint16(b[8:]) == intern
	})
	if err != nil {
		return 0, 0, err
	}
	if binary.BigEndian.Uint16(a[2:]) != 0 || len(a) < 16 {
		return 0, 0, ErrAbgelehnt
	}
	return binary.BigEndian.Uint16(a[10:]), dauerAus(binary.BigEndian.Uint32(a[12:])), nil
}

func (r Router) pmpSchliessen(ctx context.Context, f *Freigabe) error {
	// Dauer 0 und externer Port 0 löschen die Freigabe (RFC 6886, 3.4).
	_, _, err := r.pmpFreigeben(ctx, 0, f.Intern, 0)
	return err
}

// dauerAus: die zugesagte Dauer, in vernünftigen Grenzen — ein Router, der
// „1 Sekunde" zusagt, soll Bobcine nicht im Dauerlauf fragen lassen.
func dauerAus(sek uint32) time.Duration {
	return min(max(time.Duration(sek)*time.Second, 2*time.Minute), 24*time.Hour)
}

// ---------------------------------------------------------------- PCP

const pcpFassung = 2

// pcpNachricht baut eine MAP-Anfrage (Opcode 1) für TCP.
func (r Router) pcpNachricht(zahl [12]byte, extern, intern uint16, dauer time.Duration) []byte {
	b := make([]byte, 60)
	b[0], b[1] = pcpFassung, 1
	binary.BigEndian.PutUint32(b[4:], uint32(dauer/time.Second))
	eigene := r.Eigene.As16()
	copy(b[8:24], eigene[:])
	copy(b[24:36], zahl[:])
	b[36] = protokollTCP
	binary.BigEndian.PutUint16(b[40:], intern)
	binary.BigEndian.PutUint16(b[42:], extern)
	// Keine Wunschadresse: ::ffff:0.0.0.0 heisst „irgendeine IPv4".
	leer := netip.AddrFrom4([4]byte{}).As16()
	copy(b[44:60], leer[:])
	return b
}

func (r Router) pcpOeffnen(ctx context.Context, extern, intern uint16, vorher *Freigabe) (*Freigabe, error) {
	f := &Freigabe{Intern: intern, Verfahren: "pcp"}
	if vorher != nil && vorher.Verfahren == "pcp" && vorher.Intern == intern {
		f.schluss = vorher.schluss // erneuern geht nur mit derselben Zahl
	} else if _, err := rand.Read(f.schluss[:]); err != nil {
		return nil, err
	}
	a, err := r.fragen(ctx, r.pcpNachricht(f.schluss, extern, intern, Dauer), func(b []byte) bool {
		if len(b) >= 4 && b[0] == 0 {
			return true // ein NAT-PMP-Router: „Fassung nicht unterstützt"
		}
		if len(b) < 24 || b[0] != pcpFassung || b[1] != 0x81 {
			return false
		}
		return b[3] != 0 || len(b) >= 60 && bytes.Equal(b[24:36], f.schluss[:]) &&
			b[36] == protokollTCP && binary.BigEndian.Uint16(b[40:]) == intern
	})
	if err != nil {
		return nil, err
	}
	if a[0] == 0 || a[3] == 1 { // UNSUPP_VERSION
		return nil, errAlteFassung
	}
	if a[3] != 0 {
		return nil, ErrAbgelehnt
	}
	f.Port = binary.BigEndian.Uint16(a[42:])
	f.Extern = netip.AddrFrom16([16]byte(a[44:60])).Unmap()
	f.Dauer = dauerAus(binary.BigEndian.Uint32(a[4:]))
	if f.Port != extern {
		_ = r.pcpSchliessen(ctx, f)
		return nil, ErrBelegt
	}
	return f, nil
}

func (r Router) pcpSchliessen(ctx context.Context, f *Freigabe) error {
	a, err := r.fragen(ctx, r.pcpNachricht(f.schluss, 0, f.Intern, 0), func(b []byte) bool {
		return len(b) >= 24 && b[0] == pcpFassung && b[1] == 0x81
	})
	if err != nil {
		return err
	}
	if a[3] != 0 {
		return ErrAbgelehnt
	}
	return nil
}
