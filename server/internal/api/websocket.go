// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren
//
// Veröffentlicht unter der GNU Affero General Public License v3.0.
// Der vollständige Text steht in der Datei LICENSE.
// SPDX-License-Identifier: AGPL-3.0-only

package api

// Ein schlanker WebSocket nach RFC 6455 — nur die Seite des Servers und
// nur, was „Gemeinsam schauen" braucht: kurze Textnachrichten, Ping, Pong
// und Schliessen. Keine Erweiterungen (keine Kompression), keine
// Unterprotokolle, Nachrichten höchstens wsGroesstNachricht gross.
//
// Warum selbst: Im Projekt gab es noch keinen WebSocket, und eine fremde
// Bibliothek für ein paar Dutzend Bytes je Pause-Knopf wäre mehr Code
// (und mehr fremder Code) als das hier.

import (
	"bufio"
	"crypto/sha1"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

const (
	// wsGuid: fester Wert aus RFC 6455, Abschnitt 1.3.
	wsGuid = "258EAFA5-E914-47DA-95CA-C5AB0DC85B11"
	// Grösste Nachricht, die angenommen wird. Die Nachrichten von
	// „Gemeinsam schauen" sind unter 200 Bytes.
	wsGroesstNachricht = 4096

	wsText   = 0x1
	wsBinaer = 0x2
	wsWeiter = 0x0
	wsZu     = 0x8
	wsPing   = 0x9
	wsPong   = 0xA
)

// Fehler beim Lesen: Kennungen, keine Meldungen — sie erreichen nie ein Gerät.
var (
	errWsZu        = errors.New("websocket-zu")
	errWsProtokoll = errors.New("websocket-protokoll")
)

type wsVerbindung struct {
	conn net.Conn
	rd   *bufio.Reader
	// schreiben: Rahmen dürfen sich nicht ineinander schieben.
	schreiben sync.Mutex
	zuEinmal  sync.Once
}

// wsAnnehmen prüft den Handschlag und übernimmt die Verbindung. Bei
// einem Fehler ist schon geantwortet.
func wsAnnehmen(w http.ResponseWriter, r *http.Request) (*wsVerbindung, error) {
	if r.Method != http.MethodGet ||
		!kopfEnthaelt(r.Header, "Connection", "upgrade") ||
		!kopfEnthaelt(r.Header, "Upgrade", "websocket") {
		fail(w, http.StatusBadRequest, "hier geht es nur mit WebSocket")
		return nil, errWsProtokoll
	}
	if r.Header.Get("Sec-WebSocket-Version") != "13" {
		w.Header().Set("Sec-WebSocket-Version", "13")
		fail(w, http.StatusUpgradeRequired, "hier geht es nur mit WebSocket")
		return nil, errWsProtokoll
	}
	key := strings.TrimSpace(r.Header.Get("Sec-WebSocket-Key"))
	if roh, err := base64.StdEncoding.DecodeString(key); err != nil || len(roh) != 16 {
		fail(w, http.StatusBadRequest, "hier geht es nur mit WebSocket")
		return nil, errWsProtokoll
	}
	conn, rw, err := http.NewResponseController(w).Hijack()
	if err != nil {
		fail(w, http.StatusInternalServerError, "hier geht es nur mit WebSocket")
		return nil, err
	}
	// Fristen der Anfrage gelten ab jetzt nicht mehr; wsLesen setzt eigene.
	_ = conn.SetDeadline(time.Time{})
	antwort := "HTTP/1.1 101 Switching Protocols\r\n" +
		"Upgrade: websocket\r\nConnection: Upgrade\r\n" +
		"Sec-WebSocket-Accept: " + wsAnnahme(key) + "\r\n\r\n"
	if _, err := rw.WriteString(antwort); err != nil {
		conn.Close()
		return nil, err
	}
	if err := rw.Flush(); err != nil {
		conn.Close()
		return nil, err
	}
	return &wsVerbindung{conn: conn, rd: rw.Reader}, nil
}

// wsAnnahme: der Wert für Sec-WebSocket-Accept.
func wsAnnahme(key string) string {
	h := sha1.Sum([]byte(key + wsGuid))
	return base64.StdEncoding.EncodeToString(h[:])
}

func kopfEnthaelt(h http.Header, name, wert string) bool {
	for _, v := range h.Values(name) {
		for _, teil := range strings.Split(v, ",") {
			if strings.EqualFold(strings.TrimSpace(teil), wert) {
				return true
			}
		}
	}
	return false
}

// lesen liefert die nächste Textnachricht. Ping beantwortet es selbst,
// Pong überliest es. frist: so lange darf die Gegenseite schweigen.
func (c *wsVerbindung) lesen(frist time.Duration) ([]byte, error) {
	var nachricht []byte
	fragmentiert := false
	for {
		_ = c.conn.SetReadDeadline(time.Now().Add(frist))
		var kopf [2]byte
		if _, err := io.ReadFull(c.rd, kopf[:]); err != nil {
			return nil, err
		}
		fin := kopf[0]&0x80 != 0
		if kopf[0]&0x70 != 0 {
			c.schliessenMit(1002)
			return nil, errWsProtokoll
		}
		op := kopf[0] & 0x0F
		maskiert := kopf[1]&0x80 != 0
		laenge := uint64(kopf[1] & 0x7F)
		// Ein Client muss maskieren (RFC 6455, 5.1).
		if !maskiert {
			c.schliessenMit(1002)
			return nil, errWsProtokoll
		}
		switch laenge {
		case 126:
			var b [2]byte
			if _, err := io.ReadFull(c.rd, b[:]); err != nil {
				return nil, err
			}
			laenge = uint64(binary.BigEndian.Uint16(b[:]))
		case 127:
			var b [8]byte
			if _, err := io.ReadFull(c.rd, b[:]); err != nil {
				return nil, err
			}
			laenge = binary.BigEndian.Uint64(b[:])
		}
		steuer := op&0x8 != 0
		if steuer && (laenge > 125 || !fin) {
			c.schliessenMit(1002)
			return nil, errWsProtokoll
		}
		if laenge > wsGroesstNachricht || uint64(len(nachricht))+laenge > wsGroesstNachricht {
			c.schliessenMit(1009)
			return nil, errWsProtokoll
		}
		var maske [4]byte
		if _, err := io.ReadFull(c.rd, maske[:]); err != nil {
			return nil, err
		}
		inhalt := make([]byte, laenge)
		if _, err := io.ReadFull(c.rd, inhalt); err != nil {
			return nil, err
		}
		for i := range inhalt {
			inhalt[i] ^= maske[i%4]
		}
		switch op {
		case wsPing:
			if err := c.rahmen(wsPong, inhalt); err != nil {
				return nil, err
			}
			continue
		case wsPong:
			continue
		case wsZu:
			c.schliessenMit(1000)
			return nil, errWsZu
		case wsText, wsBinaer:
			if fragmentiert {
				c.schliessenMit(1002)
				return nil, errWsProtokoll
			}
			if op == wsBinaer {
				c.schliessenMit(1003)
				return nil, errWsProtokoll
			}
			nachricht = append(nachricht[:0], inhalt...)
			fragmentiert = !fin
		case wsWeiter:
			if !fragmentiert {
				c.schliessenMit(1002)
				return nil, errWsProtokoll
			}
			nachricht = append(nachricht, inhalt...)
			fragmentiert = !fin
		default:
			c.schliessenMit(1002)
			return nil, errWsProtokoll
		}
		if !fragmentiert {
			if !utf8.Valid(nachricht) {
				c.schliessenMit(1007)
				return nil, errWsProtokoll
			}
			return nachricht, nil
		}
	}
}

// senden schickt eine Textnachricht.
func (c *wsVerbindung) senden(text []byte) error { return c.rahmen(wsText, text) }

func (c *wsVerbindung) rahmen(op byte, inhalt []byte) error {
	c.schreiben.Lock()
	defer c.schreiben.Unlock()
	kopf := make([]byte, 0, 10)
	kopf = append(kopf, 0x80|op)
	switch n := len(inhalt); {
	case n < 126:
		kopf = append(kopf, byte(n))
	case n <= 0xFFFF:
		kopf = append(kopf, 126, byte(n>>8), byte(n))
	default:
		kopf = append(kopf, 127)
		kopf = binary.BigEndian.AppendUint64(kopf, uint64(n))
	}
	// Ein Gerät, das nicht mehr liest, hält niemanden auf.
	_ = c.conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
	if _, err := c.conn.Write(append(kopf, inhalt...)); err != nil {
		return err
	}
	return nil
}

// schliessenMit schickt einen Schliessrahmen mit Grund und legt auf.
func (c *wsVerbindung) schliessenMit(code uint16) {
	c.zuEinmal.Do(func() {
		var b [2]byte
		binary.BigEndian.PutUint16(b[:], code)
		_ = c.rahmen(wsZu, b[:])
		_ = c.conn.Close()
	})
}
