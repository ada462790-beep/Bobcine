// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

// Package helferapi ist der Vertrag zwischen dem Bobcine-Server (auf dem
// NAS) und einem Umwandlungs-Helfer (Windows-PC, Linux-Rechner, Docker).
//
// Der Server ist der Chef: Er führt die Warteschlange, entscheidet, was
// mit einer Datei geschieht, prüft das Ergebnis und tauscht die Datei aus.
// Ein Helfer rechnet nur. Er hat keine Bibliothek, keine Datenbank, keine
// Oberfläche und sieht nie einen Pfad auf dem NAS — nur Auftragskennungen.
//
// Ablauf eines Auftrags:
//
//  1. POST Holen        → Auftrag samt Lease (oder 204: nichts zu tun)
//  2. GET  Quelle       → Datei herunterladen (Range: fortsetzbar)
//  3. POST Puls         → alle PulsSek Fortschritt melden, Lease verlängern
//     (Antwort Weiter=false: sofort abbrechen, Arbeitsdateien weg)
//  4. PUT  Ergebnis     → in Stücken hochladen (?ab=<Versatz>), fortsetzbar
//  5. POST Fertig       → mit SHA-256 der ganzen Datei; der Server prüft
//     oder POST Fehler  → mit kurzem, bereinigtem ffmpeg-Ausschnitt
//
// Läuft die Lease ab (PC aus, Netz weg), gibt der Server den Auftrag
// wieder frei; ein halber Upload wird verworfen.
//
// Anmeldung: Kopf „Authorization: Helfer <helferId>.<schluessel>". Der
// Schlüssel entsteht beim Koppeln, der Server speichert nur seinen
// SHA-256. Nur Koppeln kommt ohne Schlüssel aus (mit Kopplungscode).
//
// Alle Pfade unter /api/v1/helfer/. Fehler kommen wie überall in Bobcine
// als {"error": "…"} mit passendem Status; 401 = Schlüssel ungültig oder
// widerrufen (der Helfer hört auf und meldet sich ab), 402 = Bobcine Plus
// nötig, 409 = der Auftrag gehört nicht (mehr) diesem Helfer.
package helferapi

// Version des Vertrags. Der Helfer schickt sie bei Hallo mit; passt sie
// nicht, antwortet der Server mit 426 und einem Hinweis zum Aktualisieren.
const Version = 1

// Pfade (relativ zur Server-Adresse).
const (
	PfadKoppeln  = "/api/v1/helfer/koppeln"
	PfadHallo    = "/api/v1/helfer/hallo"
	PfadHolen    = "/api/v1/helfer/holen"
	PfadAbmelden = "/api/v1/helfer/abmelden"
	// Mit Auftragskennung: fmt.Sprintf(PfadQuelle, id) usw.
	PfadQuelle   = "/api/v1/helfer/auftraege/%s/quelle"
	PfadPuls     = "/api/v1/helfer/auftraege/%s/puls"
	PfadErgebnis = "/api/v1/helfer/auftraege/%s/ergebnis"
	PfadFertig   = "/api/v1/helfer/auftraege/%s/fertig"
	PfadFehler   = "/api/v1/helfer/auftraege/%s/fehler"
)

// Zeiten.
const (
	PulsSek  = 30  // so oft meldet sich ein Helfer während eines Auftrags
	LeaseSek = 120 // so lange gilt ein Auftrag ohne Puls
	// HalloSek: so oft meldet sich ein Helfer ohne Auftrag (online-Anzeige).
	HalloSek = 60
	// StueckBytes: so gross ist ein Stück beim Hochladen höchstens.
	StueckBytes = 32 << 20
)

// Kopfzeilen.
const (
	KopfAnmeldung = "Authorization"
	AnmeldeArt    = "Helfer"
	// KopfGesamt: beim Hochladen die Grösse der ganzen Datei.
	KopfGesamt = "X-Bobcine-Gesamt"
)

// Verfahren zum Kodieren. „software" ist der Prozessor.
const (
	VerfahrenNVENC    = "nvenc"
	VerfahrenQSV      = "qsv"
	VerfahrenAMF      = "amf"
	VerfahrenVAAPI    = "vaapi"
	VerfahrenSoftware = "software"
)

// Ziel-Codecs.
const (
	CodecHEVC = "hevc"
	CodecH264 = "h264"
)

// Kodierer: ein Verfahren, das beim Probe-Kodieren funktioniert hat.
type Kodierer struct {
	Verfahren string   `json:"verfahren"`        // nvenc, qsv, amf, vaapi, software
	Geraet    string   `json:"geraet,omitempty"` // „NVIDIA GeForce RTX 3060", „Intel UHD 770", „/dev/dri/renderD128"
	Codecs    []string `json:"codecs"`           // hevc, h264 — was beim Probe-Kodieren ging
	// Tempo: Bilder je Sekunde beim Probe-Kodieren (1080p-Testbild, HEVC
	// wenn möglich). Nur zum Vergleichen und Anzeigen.
	Tempo float64 `json:"tempo,omitempty"`
}

// Gründe, warum eine vorhandene Grafikkarte beim Probe-Kodieren scheiterte
// (Fehlversuch.Grund).
const (
	GrundTreiberAlt  = "treiber_alt"  // Treiber älter, als dieses FFmpeg verlangt
	GrundKeinTreiber = "kein_treiber" // Treiber oder Laufzeit fehlt (DLL nicht ladbar)
	GrundNichtFaehig = "nicht_faehig" // die Karte kann so nicht kodieren
	GrundBesetzt     = "besetzt"      // keine freie Kodier-Sitzung (anderes Programm, Remotedesktop)
	GrundZeit        = "zeit"         // Probe-Kodieren hing
	GrundFFmpeg      = "ffmpeg"       // dieses FFmpeg kennt das Verfahren nicht
	GrundUnbekannt   = "unbekannt"
)

// Fehlversuch: eine Grafikkarte, die da ist, aber beim Probe-Kodieren
// nicht kodieren konnte — damit die Verwaltung und die Windows-App sagen
// können, warum doch der Prozessor rechnet.
type Fehlversuch struct {
	Verfahren string `json:"verfahren"`        // nvenc, qsv, amf, vaapi
	Geraet    string `json:"geraet,omitempty"` // Name der Karte, sofern bekannt
	Grund     string `json:"grund"`            // Grund…
	// Treiber: die Mindestfassung des Treibers, die FFmpeg nennt (nur bei
	// GrundTreiberAlt, wenn FFmpeg sie sagt), z. B. „570.0".
	Treiber string `json:"treiber,omitempty"`
	// Text: kurzer, bereinigter Ausschnitt aus der Fehlerausgabe von FFmpeg.
	Text string `json:"text,omitempty"`
}

// Faehigkeiten: was ein Helfer mitbringt.
type Faehigkeiten struct {
	Name     string     `json:"name"`    // vom Helfer vorgeschlagen (Rechnername), in der Verwaltung änderbar
	System   string     `json:"system"`  // „windows/amd64", „linux/amd64"
	Version  string     `json:"version"` // Bobcine-Version des Helfers
	Vertrag  int        `json:"vertrag"` // = Version
	Kodierer []Kodierer `json:"kodierer"`
	// Gewaehlt: das Verfahren, das der Helfer benutzt (automatisch das
	// schnellste oder von Hand festgelegt).
	Gewaehlt string `json:"gewaehlt"`
	// Fehlversuche: vorhandene Grafikkarten, die nicht kodieren konnten
	// (nur zur Anzeige; ältere Helfer schicken das Feld nicht).
	Fehlversuche []Fehlversuch `json:"fehlversuche,omitempty"`
	// Docker: läuft im Container (nur zur Anzeige).
	Docker bool `json:"docker,omitempty"`
}

// KoppelnAnfrage: POST PfadKoppeln, ohne Anmeldung.
type KoppelnAnfrage struct {
	Code string `json:"code"` // 8 Zeichen aus der Verwaltung, Gross/Klein egal, Bindestrich erlaubt
	Faehigkeiten
}

// KoppelnAntwort: der Schlüssel kommt nur dieses eine Mal.
type KoppelnAntwort struct {
	HelferID   string `json:"helferId"`
	Schluessel string `json:"schluessel"`
	ServerName string `json:"serverName,omitempty"`
}

// HalloAnfrage: POST PfadHallo, beim Start, nach jeder Änderung der
// Hardware und alle HalloSek ohne Auftrag.
type HalloAnfrage struct {
	Faehigkeiten
	// Pausiert: der Helfer nimmt gerade nichts an (Zeitfenster, Spiel,
	// von Hand). Nur zur Anzeige in der Verwaltung.
	Pausiert bool   `json:"pausiert,omitempty"`
	Grund    string `json:"grund,omitempty"` // zeitfenster, benutzung, vollbild, hand, platz
}

// HalloAntwort.
type HalloAntwort struct {
	// Angehalten: in der Verwaltung pausiert — dann nicht holen.
	Angehalten bool   `json:"angehalten,omitempty"`
	Name       string `json:"name"` // der Name, den die Verwaltung führt
	ServerName string `json:"serverName,omitempty"`
}

// HolenAnfrage: POST PfadHolen.
type HolenAnfrage struct {
	// FreiBytes: Platz im Arbeitsordner. Der Server gibt nur Aufträge,
	// deren Quelle samt geschätztem Ergebnis und 10 % Rand hineinpasst.
	FreiBytes int64 `json:"freiBytes"`
}

// Spur: eine Spur der neuen MKV, wie der Server sie plant (aus
// umpacken.Planen). Index ist die Spurnummer in der Quelle.
type Spur struct {
	Index int    `json:"index"`
	Art   string `json:"art"`   // video, audio, subtitle, attachment
	Codec string `json:"codec"` // Codec in der Quelle
	// Neu: "" = kopieren; "srt", "flac" = so wandeln (wie beim Umpacken);
	// bei der Bildspur ist Neu immer leer — das Bild wird nach Auftrag.Ziel
	// neu kodiert.
	Neu string `json:"neu,omitempty"`
}

// Auftrag: Antwort auf Holen (200). 204 heisst: nichts zu tun.
type Auftrag struct {
	ID string `json:"id"`
	// Endung der Quelle („.avi"): damit der Helfer seine Kopie gleich
	// nennt und FFmpeg das Format leichter erkennt. Nie ein Pfad.
	Endung string `json:"endung"`
	// Titel: „Der Pate (1972)" oder „Serie – S01E02", nur zur Anzeige auf
	// dem Helfer (sonst sieht dort niemand, woran er rechnet). Der Helfer
	// gehört dem Besitzer des Servers; Ordner und Dateinamen bleiben
	// trotzdem auf dem Server.
	Titel       string `json:"titel,omitempty"`
	QuelleBytes int64  `json:"quelleBytes"`
	DauerMS     int64  `json:"dauerMs"`
	// Ziel: Codec der Bildspur in der neuen MKV (hevc oder h264).
	Ziel string `json:"ziel"`
	// Qualitaet: 0 = Vorgabe (sieht aus wie das Original), sonst eine
	// Stufe von 1 (kleiner) bis 5 (besser). Übersetzt in CRF/CQ je Verfahren
	// macht das internal/kodieren.
	Qualitaet int    `json:"qualitaet,omitempty"`
	Spuren    []Spur `json:"spuren"`
	LeaseSek  int    `json:"leaseSek"`
}

// PulsAnfrage: POST PfadPuls.
type PulsAnfrage struct {
	Schritt string  `json:"schritt"` // laden, kodieren, hochladen
	Anteil  float64 `json:"anteil"`  // 0..1 über den ganzen Auftrag
	RestSek int     `json:"restSek,omitempty"`
	// Verfahren, mit dem gerade kodiert wird (nach einem Rückfall kann es
	// ein anderes sein als Gewaehlt).
	Verfahren string `json:"verfahren,omitempty"`
}

// PulsAntwort: Weiter=false heisst abbrechen (in der Verwaltung
// abgebrochen, Film gelöscht, Helfer entfernt).
type PulsAntwort struct {
	Weiter bool `json:"weiter"`
}

// ErgebnisStand: Antwort auf PUT (und GET) PfadErgebnis — wie viel der
// Server schon hat. Ein Helfer, der nach einem Abbruch weitermacht, fragt
// mit GET nach und lädt ab Empfangen weiter.
type ErgebnisStand struct {
	Empfangen int64 `json:"empfangen"`
}

// FertigAnfrage: POST PfadFertig.
type FertigAnfrage struct {
	Bytes     int64  `json:"bytes"`
	SHA256    string `json:"sha256"` // hex, kleingeschrieben
	Verfahren string `json:"verfahren"`
	Sekunden  int    `json:"sekunden"` // reine Kodierzeit
}

// FertigAntwort: der Server prüft gleich (ffprobe) und tauscht aus.
// Ergebnis „fertig" oder „fehler" (mit Text in der Sprache des Servers).
type FertigAntwort struct {
	Ergebnis string `json:"ergebnis"`
	Fehler   string `json:"fehler,omitempty"`
}

// FehlerAnfrage: POST PfadFehler. Protokoll: höchstens die letzten
// 20 Zeilen von ffmpeg, bereinigt (keine Pfade des Helfers).
type FehlerAnfrage struct {
	Text      string `json:"text"`
	Protokoll string `json:"protokoll,omitempty"`
	// Wiederholbar: false, wenn derselbe Auftrag auf diesem Helfer sicher
	// wieder scheitert (Codec unbekannt); der Server gibt ihn dann einem
	// anderen oder rechnet selbst.
	Wiederholbar bool `json:"wiederholbar"`
}
