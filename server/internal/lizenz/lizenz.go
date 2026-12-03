// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

// Package lizenz liest und prüft Lizenzschlüssel für Bobcine Plus und Pro.
//
// Ein Schlüssel ist ein kleines, mit Ed25519 unterschriebenes Paket:
//
//	BOBC-<Base32 ohne Auffüllung>
//
// Inhalt (alles in Netzwerk-Reihenfolge):
//
//	Byte 0       Fassung des Formats (1)
//	Byte 1       Stufe (1 = Plus, 2 = Pro)
//	Byte 2–11    Lizenz-ID (10 zufällige Bytes)
//	Byte 12–15   ausgestellt (Unix-Sekunden, uint32)
//	Byte 16–19   gültig bis (Unix-Sekunden, uint32; 0 = ohne Ablauf)
//	Byte 20      Länge der Server-Kennung (0 = nicht gebunden, sonst 10)
//	danach       Server-Kennung, dann 64 Byte Unterschrift
//
// Unterschrieben wird „BOBC1\x00" + Inhalt — das Präfix trennt diese
// Unterschriften sauber von allen anderen, die mit demselben Schlüssel je
// entstehen könnten.
//
// Geprüft wird nur hier, ohne Netz: Der öffentliche Schlüssel ist im Server
// eingebaut (schluessel.go). „Ultimate" ist keine eigene Stufe, sondern Pro
// ohne Ablauf.
//
// Dasselbe Format schreibt das Werkzeug tools/lizenz (bobcine-lizenz). Ein
// fester Prüfschlüssel in testdata/ hält beide Seiten gleich.
package lizenz

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base32"
	"encoding/binary"
	"errors"
	"strings"
	"time"
)

// Praefix steht vor jedem Schlüssel.
const Praefix = "BOBC-"

const (
	fassung     = 1
	idLaenge    = 10
	kopfLaenge  = 21
	signLaenge  = ed25519.SignatureSize
	signDomaene = "BOBC1\x00"
)

// b32: Grossbuchstaben und Ziffern 2–7, ohne „=" am Ende — lässt sich
// abtippen und übersteht jede Zwischenablage.
var b32 = base32.StdEncoding.WithPadding(base32.NoPadding)

var (
	// ErrFormat: kein Bobcine-Schlüssel oder unvollständig kopiert.
	ErrFormat = errors.New("lizenz: kein gültiger schlüssel")
	// ErrUnterschrift: Der Schlüssel ist nicht von Bobcine unterschrieben
	// (oder wurde verändert).
	ErrUnterschrift = errors.New("lizenz: unterschrift passt nicht")
	// ErrFassung: ein neueres Format, das dieser Server nicht kennt.
	ErrFassung = errors.New("lizenz: unbekannte fassung")
)

// Lizenz ist der gelesene Inhalt eines Schlüssels.
type Lizenz struct {
	ID          string    // 16 Zeichen Base32
	Stufe       Stufe     // Plus oder Pro
	Ausgestellt time.Time // UTC, auf die Sekunde
	GueltigBis  time.Time // Null = ohne Ablauf
	Server      string    // "" = an keinen Server gebunden
}

// Unbegrenzt: ohne Ablauf (Einmalkauf).
func (l Lizenz) Unbegrenzt() bool { return l.GueltigBis.IsZero() }

// Ultimate: Pro als Einmalkauf ohne Ablauf.
func (l Lizenz) Ultimate() bool { return l.Stufe == Pro && l.Unbegrenzt() }

// NeueID gibt eine zufällige Lizenz-ID (auch für Server-Kennungen).
func NeueID() string {
	b := make([]byte, idLaenge)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return b32.EncodeToString(b)
}

// GueltigeID sagt, ob text eine Kennung im Format von NeueID ist.
func GueltigeID(text string) bool {
	b, err := b32.DecodeString(text)
	return err == nil && len(b) == idLaenge
}

// Bereinigen nimmt einen Schlüssel so, wie er eingefügt wurde: mit
// Leerzeichen, Zeilenumbrüchen, Bindestrichen zur Gliederung oder klein
// geschrieben.
func Bereinigen(text string) string {
	t := strings.ToUpper(strings.TrimSpace(text))
	rest, ok := strings.CutPrefix(t, Praefix)
	if !ok {
		rest, ok = strings.CutPrefix(t, "BOBC")
		if !ok {
			return t
		}
	}
	var b strings.Builder
	b.WriteString(Praefix)
	for _, r := range rest {
		if r == '-' || r == ' ' || r == '\n' || r == '\r' || r == '\t' {
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

// Ausstellen schreibt und unterschreibt einen Schlüssel. Braucht nur das
// Werkzeug und die Tests; der Server stellt nie selbst aus.
func Ausstellen(geheim ed25519.PrivateKey, l Lizenz) (string, error) {
	inhalt, err := packen(l)
	if err != nil {
		return "", err
	}
	sig := ed25519.Sign(geheim, append([]byte(signDomaene), inhalt...))
	return Praefix + b32.EncodeToString(append(inhalt, sig...)), nil
}

func packen(l Lizenz) ([]byte, error) {
	if l.Stufe != Plus && l.Stufe != Pro {
		return nil, errors.New("lizenz: stufe muss plus oder pro sein")
	}
	id, err := b32.DecodeString(l.ID)
	if err != nil || len(id) != idLaenge {
		return nil, errors.New("lizenz: ungültige lizenz-id")
	}
	var srv []byte
	if l.Server != "" {
		srv, err = b32.DecodeString(l.Server)
		if err != nil || len(srv) != idLaenge {
			return nil, errors.New("lizenz: ungültige server-kennung")
		}
	}
	if l.Ausgestellt.Unix() <= 0 || l.Ausgestellt.Unix() > 1<<32-1 {
		return nil, errors.New("lizenz: ungültiges ausstellungsdatum")
	}
	bis := int64(0)
	if !l.GueltigBis.IsZero() {
		bis = l.GueltigBis.Unix()
		if bis <= l.Ausgestellt.Unix() || bis > 1<<32-1 {
			return nil, errors.New("lizenz: ablauf muss nach dem ausstellen liegen")
		}
	}
	b := make([]byte, kopfLaenge, kopfLaenge+len(srv))
	b[0] = fassung
	b[1] = byte(l.Stufe)
	copy(b[2:12], id)
	binary.BigEndian.PutUint32(b[12:16], uint32(l.Ausgestellt.Unix()))
	binary.BigEndian.PutUint32(b[16:20], uint32(bis))
	b[20] = byte(len(srv))
	return append(b, srv...), nil
}

// Pruefen liest einen Schlüssel und prüft die Unterschrift gegen oeff.
// Ablauf und Server-Bindung prüft es nicht — das ist Sache des Aufrufers
// (Wirksam, und die Server-Kennung in api/lizenz.go).
func Pruefen(oeff ed25519.PublicKey, text string) (Lizenz, error) {
	t := Bereinigen(text)
	rest, ok := strings.CutPrefix(t, Praefix)
	if !ok {
		return Lizenz{}, ErrFormat
	}
	roh, err := b32.DecodeString(rest)
	if err != nil || len(roh) < kopfLaenge+signLaenge {
		return Lizenz{}, ErrFormat
	}
	if roh[0] != fassung {
		return Lizenz{}, ErrFassung
	}
	n := int(roh[20])
	if n != 0 && n != idLaenge {
		return Lizenz{}, ErrFormat
	}
	if len(roh) != kopfLaenge+n+signLaenge {
		return Lizenz{}, ErrFormat
	}
	inhalt, sig := roh[:kopfLaenge+n], roh[kopfLaenge+n:]
	if len(oeff) != ed25519.PublicKeySize ||
		!ed25519.Verify(oeff, append([]byte(signDomaene), inhalt...), sig) {
		return Lizenz{}, ErrUnterschrift
	}
	st := Stufe(inhalt[1])
	if st != Plus && st != Pro {
		return Lizenz{}, ErrFormat
	}
	l := Lizenz{
		ID:          b32.EncodeToString(inhalt[2:12]),
		Stufe:       st,
		Ausgestellt: time.Unix(int64(binary.BigEndian.Uint32(inhalt[12:16])), 0).UTC(),
	}
	if bis := binary.BigEndian.Uint32(inhalt[16:20]); bis != 0 {
		l.GueltigBis = time.Unix(int64(bis), 0).UTC()
	}
	if n > 0 {
		l.Server = b32.EncodeToString(inhalt[kopfLaenge : kopfLaenge+n])
	}
	return l, nil
}

// ---------------------------------------------------------------- Ablauf

// Kulanz: So lange nach dem Ablauf gilt ein Abo noch — Zeit für eine
// verspätete Zahlung oder einen Server, der eine Weile aus war.
const Kulanz = 30 * 24 * time.Hour

// ErneuernVorlauf: Ab so kurz vor dem Ablauf darf der Server einen neuen
// Schlüssel holen (nur, wenn der Besitzer es eingeschaltet hat).
const ErneuernVorlauf = 7 * 24 * time.Hour

// Stand ist, was eine Lizenz zu einem Zeitpunkt bewirkt.
type Stand struct {
	Stufe Stufe
	// Kulanz: abgelaufen, aber noch in den 30 Tagen danach.
	Kulanz    bool
	KulanzBis time.Time
	// Abgelaufen: samt Kulanz vorbei — es gilt Gratis.
	Abgelaufen bool
}

// Wirksam rechnet aus, welche Stufe l zum Zeitpunkt jetzt gibt. Ohne
// Lizenz gilt Gratis.
func Wirksam(l *Lizenz, jetzt time.Time) Stand {
	if l == nil {
		return Stand{Stufe: Gratis}
	}
	if l.Unbegrenzt() || jetzt.Before(l.GueltigBis) {
		return Stand{Stufe: l.Stufe}
	}
	bis := l.GueltigBis.Add(Kulanz)
	if jetzt.Before(bis) {
		return Stand{Stufe: l.Stufe, Kulanz: true, KulanzBis: bis}
	}
	return Stand{Stufe: Gratis, Abgelaufen: true, KulanzBis: bis}
}

// ErneuernFaellig: ein Abo, das in weniger als ErneuernVorlauf abläuft
// oder schon abgelaufen ist. Ein Schlüssel ohne Ablauf wird nie erneuert.
func (l Lizenz) ErneuernFaellig(jetzt time.Time) bool {
	return !l.Unbegrenzt() && jetzt.After(l.GueltigBis.Add(-ErneuernVorlauf))
}
