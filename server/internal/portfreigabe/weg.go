// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package portfreigabe

import (
	"bufio"
	"encoding/binary"
	"encoding/hex"
	"net"
	"net/netip"
	"os"
	"strings"
)

// Finden: der Router, über den dieser Rechner ins Internet geht, und die
// eigene Adresse in seine Richtung. false, wenn es keinen gibt oder er nicht
// im Heimnetz liegt. Geschickt wird dafür nichts.
func Finden() (Router, bool) {
	r := Router{Gateway: standardRoute()}
	// Eine UDP-„Verbindung" schickt kein Paket; sie fragt nur das
	// Betriebssystem, welche eigene Adresse es nähme.
	ziel := r.Gateway
	if !ziel.IsValid() {
		ziel = netip.AddrFrom4([4]byte{192, 0, 2, 1}) // TEST-NET-1, gibt es nicht
	}
	c, err := net.Dial("udp4", netip.AddrPortFrom(ziel, 9).String())
	if err != nil {
		return r, false
	}
	defer c.Close()
	a, ok := c.LocalAddr().(*net.UDPAddr)
	if !ok {
		return r, false
	}
	r.Eigene = a.AddrPort().Addr().Unmap()
	if !r.Gateway.IsValid() {
		// Ohne /proc (macOS, Windows): der Router ist fast immer die erste
		// Adresse des Netzes.
		r.Gateway = ersteImNetz(r.Eigene)
	}
	return r, r.Gateway.Is4() && r.Gateway.IsPrivate() && r.Eigene.IsPrivate() && r.Gateway != r.Eigene
}

// standardRoute liest das Gateway der Standardroute aus /proc/net/route
// (Linux); ungültig, wenn es keine gibt.
func standardRoute() netip.Addr {
	f, err := os.Open("/proc/net/route")
	if err != nil {
		return netip.Addr{}
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		if a, ok := routeLesen(sc.Text()); ok {
			return a
		}
	}
	return netip.Addr{}
}

// routeLesen: „eth0 00000000 0100A8C0 0003 …" — Ziel 0.0.0.0, Gateway
// hexadezimal in der Byte-Reihenfolge des Rechners.
func routeLesen(zeile string) (netip.Addr, bool) {
	f := strings.Fields(zeile)
	if len(f) < 8 || f[1] != "00000000" || f[7] != "00000000" {
		return netip.Addr{}, false
	}
	b, err := hex.DecodeString(f[2])
	if err != nil || len(b) != 4 {
		return netip.Addr{}, false
	}
	var v4 [4]byte
	binary.NativeEndian.PutUint32(v4[:], binary.BigEndian.Uint32(b))
	a := netip.AddrFrom4(v4)
	return a, !a.IsUnspecified()
}

func ersteImNetz(eigene netip.Addr) netip.Addr {
	alle, err := net.InterfaceAddrs()
	if err != nil {
		return netip.Addr{}
	}
	for _, x := range alle {
		n, ok := x.(*net.IPNet)
		if !ok {
			continue
		}
		ip, ok := netip.AddrFromSlice(n.IP)
		if !ok || ip.Unmap() != eigene {
			continue
		}
		eins, _ := n.Mask.Size()
		if p, err := eigene.Prefix(eins); err == nil {
			return p.Addr().Next()
		}
	}
	return netip.Addr{}
}
