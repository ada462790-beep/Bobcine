// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package stream

// Spuren, die spät beginnen.
//
// In MPEG-Programm- und Transportströmen (VOB, MPG, TS, M2TS) meldet
// sich eine Spur erst mit ihrem ersten Paket. Eine zweite Tonspur oder
// DVD-Untertitel beginnen oft erst nach Minuten; ffprobe und FFmpeg
// schauen von sich aus nur 5 s bzw. 5 MB weit und übersehen sie. Beim
// Ausmessen schaut Bobcine deshalb weiter hinein (umpacken.Suchweite,
// 400 MB bzw. 600 s) — Spurnummern, die FFmpeg beim Abspielen dann ohne
// dieselbe Suchweite nicht kennt („Stream map '0:3' matches no streams").
//
// Beim Abspielen kostet die volle Suchweite aber Zeit vor dem ersten Bild
// (und nach jedem Sprung, weil FFmpeg dann neu startet). Darum nur, wenn
// nötig: EingangWeite zählt einmal mit der gewöhnlichen Suchweite, wie
// viele Spuren FFmpeg von sich aus findet (gemerkt je Pfad, Grösse und
// Zeit). Liegt eine gewünschte Spur dahinter, kommt die volle Suchweite
// dazu. Die Nummern stimmen in beiden Fällen überein: Die Spuren werden in
// der Reihenfolge nummeriert, in der sie in der Datei auftauchen.

import (
	"context"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"

	"bobcine/internal/formate"
	"bobcine/internal/umpacken"
)

type weiteEintrag struct {
	groesse, zeit int64
	anzahl        int // -1: liess sich nicht zählen
}

var weiteGemerkt sync.Map // Pfad → weiteEintrag

// zaehlenZeit: so lange darf das Zählen der Spuren dauern.
const zaehlenZeit = 15 * time.Second

// EingangWeite nennt die Angaben vor „-i", mit denen FFmpeg beim
// Abspielen die Spuren mit den Nummern indizes (negative zählen nicht)
// sicher findet — nichts bei gewöhnlichen Dateien und wenn die Spuren
// auch ohne weiteres Suchen da sind.
func (f *FFmpeg) EingangWeite(pfad string, indizes ...int) []string {
	if !umpacken.SpurenSpaet(pfad) {
		return nil
	}
	hoechste := -1
	for _, i := range indizes {
		hoechste = max(hoechste, i)
	}
	if hoechste < 0 {
		return nil
	}
	info, err := os.Stat(pfad)
	if err != nil || !info.Mode().IsRegular() {
		return nil
	}
	anzahl, gemerkt := -1, false
	if v, ok := weiteGemerkt.Load(pfad); ok {
		e := v.(weiteEintrag)
		if e.groesse == info.Size() && e.zeit == info.ModTime().UnixNano() {
			anzahl, gemerkt = e.anzahl, true
		}
	}
	if !gemerkt {
		anzahl = f.spurenZaehlen(pfad)
		weiteGemerkt.Store(pfad, weiteEintrag{groesse: info.Size(), zeit: info.ModTime().UnixNano(), anzahl: anzahl})
	}
	if anzahl >= 0 && hoechste < anzahl {
		return nil
	}
	return umpacken.Suchweite(pfad)
}

// spurenZaehlen: wie viele Spuren ffprobe mit der gewöhnlichen Suchweite
// findet (-1: liess sich nicht zählen — dann lieber weit suchen).
func (f *FFmpeg) spurenZaehlen(pfad string) int {
	if f == nil || f.FFprobePath == "" {
		return -1
	}
	ctx, ab := context.WithTimeout(context.Background(), zaehlenZeit)
	defer ab()
	args := append([]string{"-v", "error"}, Eingang(pfad)...)
	args = append(args, formate.Sperre()...)
	args = append(args, "-show_entries", "stream=index", "-of", "csv=p=0", "-i", pfad)
	out, err := exec.CommandContext(ctx, f.FFprobePath, args...).Output()
	if err != nil {
		return -1
	}
	n := 0
	for _, z := range strings.Split(string(out), "\n") {
		if strings.TrimSpace(z) != "" {
			n++
		}
	}
	return n
}

// weitMessen: Wie lange das gründliche Ausmessen einer Datei mit spät
// beginnenden Spuren dauern darf — zwei Drittel der Zeit, die der
// Aufrufer gibt, damit danach noch ein gewöhnlicher Versuch Platz hat.
func weitMessen(ctx context.Context) time.Duration {
	if d, ok := ctx.Deadline(); ok {
		return max(time.Until(d)*2/3, time.Second)
	}
	return time.Minute
}

// einbrennenIndex: die Spur des Bild-Untertitels, der eingebrannt wird
// (-1: keiner).
func einbrennenIndex(mit bool, index int) int {
	if !mit {
		return -1
	}
	return index
}
