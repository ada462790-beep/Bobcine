// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

// Bobcine — eigener Streaming-Server fürs Heimnetz.
//
// Eine Binärdatei. Starten, im Browser öffnen, Besitzer anlegen, Ordner
// angeben. Alles andere macht der Server.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"time"

	// Die Zeitzonen stecken im Programm selbst: Feste Uhrzeiten wie „täglich
	// um 4 Uhr" (store.faellig) rechnen in time.Local, und das kommt aus TZ.
	// Fehlt auf dem Rechner die Zeitzonen-Datenbank (Windows, ein schlankes
	// Abbild, manche NAS), fiele Bobcine sonst still auf UTC zurück.
	_ "time/tzdata"

	"bobcine/internal/api"
	"bobcine/internal/eingang"
	"bobcine/internal/meta"
	"bobcine/internal/scan"
	"bobcine/internal/store"
	"bobcine/internal/stream"
	"bobcine/internal/umgebung"
	"bobcine/internal/update"
)

// version setzt der Bau über -ldflags "-X main.version=…". Eine Konstante
// liesse sich so nicht setzen — darum stand in jeder Fassung „0.1.0",
// und die Verwaltung hätte nie gewusst, ob sie veraltet ist.
var version = "dev"

// Optionen ist, was beim Start eingestellt werden kann. Als Struktur, weil
// eine Funktion mit zehn Zeichenketten hintereinander niemand mehr richtig
// aufruft.
type Optionen struct {
	Addr    string
	DataDir string
	WebDir  string
	FFmpeg  string
	FFprobe string

	// TLSAddr ist der verschlüsselte Zweite Eingang. Im Heimnetz genügt
	// der gewöhnliche; von aussen soll nichts im Klartext laufen.
	TLSAddr string
	TLSCert string
	TLSKey  string
	TLSName string
	TLSAn   bool
	TLSHeim bool // ausdrücklich eingeschaltet, nicht erst durch den Vermittler

	// Fernzugriff über einen Vermittler.
	Vermittler  string
	RelayGeheim string
	RelayFinger string
}

func main() {
	// Unterbefehl: PIN oder Passwort eines Profils von der Kommandozeile
	// neu setzen (zuruecksetzen.go), etwa per SSH:
	//   docker exec -it bobcine bobcine zuruecksetzen
	if len(os.Args) > 1 && os.Args[1] == "zuruecksetzen" {
		if err := zuruecksetzenBefehl(os.Args[2:], os.Stdin, os.Stdout); err != nil {
			fmt.Fprintln(os.Stderr, "Fehler:", err)
			os.Exit(1)
		}
		return
	}
	var (
		// 8097 — eins neben dem Anschluss von Emby und Jellyfin. Wer Bobcine
		// ausprobiert, hat meist einen davon schon laufen; anfangs lag
		// Bobcine auf demselben, und auf dem ersten NAS ging deshalb nichts.
		addr    = flag.String("addr", envOr("BOBCINE_ADDR", ":8097"), "Adresse, auf der Bobcine hört")
		dataDir = flag.String("data", envOr("BOBCINE_DATA", defaultDataDir()), "Ordner für Datenbank und Zwischenspeicher")
		webDir  = flag.String("web", envOr("BOBCINE_WEB", ""), "Ordner mit der Web-App (leer = die eingebaute)")
		ffmpeg  = flag.String("ffmpeg", envOr("BOBCINE_FFMPEG", "ffmpeg"), "Pfad zu ffmpeg")
		ffprobe = flag.String("ffprobe", envOr("BOBCINE_FFPROBE", "ffprobe"), "Pfad zu ffprobe")
		verbose = flag.Bool("v", false, "ausführlich protokollieren")

		tlsAn   = flag.Bool("tls", schalter(envOr("BOBCINE_TLS", "")), "zusätzlich verschlüsselt hören")
		tlsAddr = flag.String("tls-addr", envOr("BOBCINE_TLS_ADDR", ":8920"), "Adresse für den verschlüsselten Eingang")
		tlsCert = flag.String("tls-cert", umgebung.Wert("BOBCINE_TLS_CERT"), "Zertifikat (leer = eigenes anlegen)")
		tlsKey  = flag.String("tls-key", umgebung.Wert("BOBCINE_TLS_KEY"), "der zugehörige Schlüssel")
		tlsName = flag.String("tls-name", umgebung.Wert("BOBCINE_TLS_NAME"), "Rechnername fürs eigene Zertifikat")

		vermittler = flag.String("relay", umgebung.Wert("BOBCINE_RELAY"),
			"Vermittler für den Fernzugriff, etwa meinserver.example:8444")
		// Ohne Vorgabe aus der Umgebung: „bobcine -h" druckt die Vorgaben
		// aus — das Geheimnis stünde sonst im Klartext in der Hilfe (und in
		// jedem Protokoll, das sie mitschreibt). Die Umgebung greift unten.
		relayGeheim = flag.String("relay-secret", "",
			"gemeinsames Geheimnis mit dem Vermittler (oder BOBCINE_RELAY_SECRET)")
		relayFinger = flag.String("relay-fingerprint", umgebung.Wert("BOBCINE_RELAY_FINGERPRINT"),
			"Fingerabdruck des Vermittler-Zertifikats (gibt der Vermittler beim Start aus)")
	)
	flag.Parse()
	if *relayGeheim == "" {
		*relayGeheim = umgebung.Wert("BOBCINE_RELAY_SECRET")
	}

	level := slog.LevelInfo
	if *verbose {
		level = slog.LevelDebug
	}
	log := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: level}))

	o := Optionen{
		Addr: *addr, DataDir: *dataDir, WebDir: *webDir,
		FFmpeg: *ffmpeg, FFprobe: *ffprobe,
		TLSAn: *tlsAn, TLSHeim: *tlsAn, TLSAddr: *tlsAddr, TLSCert: *tlsCert,
		TLSKey: *tlsKey, TLSName: *tlsName,
		Vermittler: *vermittler, RelayGeheim: *relayGeheim, RelayFinger: *relayFinger,
	}
	// Fernzugriff ohne Verschlüsselung gibt es nicht. Durch den Vermittler
	// liefe sonst alles im Klartext — und damit könnte er mitlesen, was
	// jemand schaut. Genau das soll die Bauweise ausschliessen.
	if o.Vermittler != "" {
		o.TLSAn = true
	}

	// Der erste Start nach einem Selbst-Update? Gibt die neue Fassung auf,
	// bevor sie läuft, kommt die vorige zurück — sonst stünde man
	// unterwegs, nach einem Tipp am Handy, ohne Server da.
	nachUpdate := update.NachUpdate()
	datenbank := filepath.Join(o.DataDir, "bobcine.db")
	stand := 0
	if nachUpdate != "" {
		stand = store.SchemaStandVon(datenbank)
	}
	bereit := false
	if err := run(o, log, func() { bereit = true }); err != nil {
		if !bereit {
			log.Error("Bobcine konnte nicht starten", "fehler", err)
			if nachUpdate != "" && portBelegt(err) {
				// Daran ist nicht die neue Fassung schuld, und die vorige käme
				// genauso wenig an den Port.
				log.Error("Der Port ist belegt — es bleibt bei der neuen Fassung", "fassung", version)
			} else if nachUpdate != "" {
				if err := store.UmbauZuruecknehmen(datenbank, stand); err != nil {
					log.Error("Die vorige Fassung könnte die Datenbank nicht mehr öffnen — es bleibt bei der neuen", "fehler", err)
					os.Exit(1)
				}
				log.Error("Zurück zur vorigen Fassung", "von", version, "auf", nachUpdate)
				zurueck := update.ZurueckNachFehlstart(version, err)
				log.Error("Die vorige Fassung lässt sich nicht starten", "fehler", zurueck)
			}
		} else {
			log.Error("Bobcine ist mit einem Fehler stehen geblieben", "fehler", err)
		}
		os.Exit(1)
	}
}

// run startet Bobcine und kehrt erst beim Beenden zurück. bereit wird
// gerufen, sobald alle Eingänge offen sind.
func run(o Optionen, log *slog.Logger, bereit func()) error {
	addr, dataDir, webDir := o.Addr, o.DataDir, o.WebDir
	ffmpegPath, ffprobePath := o.FFmpeg, o.FFprobe
	zeitzoneMelden(log)
	if err := beschreibbar(dataDir); err != nil {
		return err
	}
	// Fehlersuche: Transaktionen, die die Schreibsperre lange halten,
	// mit ihrer Herkunft melden (store/messung.go).
	if schalter(umgebung.Wert("BOBCINE_DB_MESSEN")) {
		store.LangeSperreMelden = func(d time.Duration, wo string) {
			log.Info("lange schreibsperre", "dauer", d.Round(time.Millisecond), "wo", wo)
		}
	}
	// Bobcine hiess früher Bobine, davor Lumen: bobine.db bzw. lumen.db und
	// die Sicherungen bekommen beim ersten Start die neuen Namen
	// (store/altnamen.go).
	dbPfad, err := store.AltNamenUebernehmen(dataDir, func(m string) { log.Info(m) })
	if err != nil {
		return err
	}
	st, err := store.Open(dbPfad)
	if err != nil {
		return err
	}
	defer st.Close()

	ff := stream.NewFFmpeg(ffmpegPath, ffprobePath)
	if !ff.Available() {
		log.Warn("FFmpeg nicht gefunden — Bobcine kann dann nur direkt abspielen",
			"gesucht", ffmpegPath)
		st.Log(context.Background(), "warn", "start",
			"FFmpeg nicht gefunden — Umwandeln steht nicht zur Verfügung")
	}

	live := stream.NewLive()
	// Die Zwischendateien beim Umwandeln dürfen woanders liegen als die
	// Datenbank (BOBCINE_UMWANDLUNG_DIR) — etwa auf einer schnellen SSD oder
	// im Arbeitsspeicher (tmpfs). Läuft dieser Ordner voll, bleibt die
	// Datenbank heil.
	umwandlungDir := envOr("BOBCINE_UMWANDLUNG_DIR", dataDir)
	tr, err := stream.NewTranscoder(ff, umwandlungDir)
	if err != nil {
		return fmt.Errorf("zwischenspeicher fürs umwandeln: %w", err)
	}
	defer tr.StopAll()

	// Die Metadaten-Quellen stehen in der Datenbank: der Besitzer richtet
	// sie einmal in der Verwaltung ein, nicht beim Start.
	ctx := context.Background()
	resolver, err := meta.NewResolver(st, dataDir, meta.Config{
		TMDbKey:  st.Setting(ctx, "meta.tmdb_key", ""),
		OMDbKey:  st.Setting(ctx, "meta.omdb_key", ""),
		Language: st.Setting(ctx, "meta.language", "de-DE"),
		Region:   st.Setting(ctx, "meta.region", "CH"),
		UseIMDb:  st.Setting(ctx, "meta.use_imdb", "1") == "1",

		// Abweichende Adressen nur über die Umgebung — damit sich niemand
		// über die Verwaltung eine fremde Quelle unterschieben lässt.
		TMDbURL:    umgebung.Wert("BOBCINE_TMDB_URL"),
		TMDbImgURL: umgebung.Wert("BOBCINE_TMDB_IMG_URL"),
		OMDbURL:    umgebung.Wert("BOBCINE_OMDB_URL"),
	})
	if err != nil {
		return fmt.Errorf("bilderordner: %w", err)
	}
	if !resolver.Ready() {
		log.Info("Noch keine Metadaten-Quelle eingerichtet — Titel kommen vorerst mit " +
			"ihrem Dateinamen. Den TMDb-Schlüssel trägst du in der Verwaltung unter " +
			"„Poster und Beschreibungen“ ein.")
	}

	scanner := scan.New(st, ff)
	scan.DatenordnerSchuetzen(dataDir)
	// Lokale Bilder („poster.jpg" neben dem Film) landen bei den anderen.
	scanner.BilderOrdner = resolver.ArtDir()
	srv := api.New(st, scanner, ff, tr, live, resolver, dataDir, log, version)
	srv.SetUmwandlungsOrdner(umwandlungDir)
	// grund endet beim Herunterfahren: Hausmeister, Durchläufe, Metadaten
	// und Downloads hören dann auf, bevor die Datenbank geschlossen wird.
	// Was dort geschrieben wird, gilt als Arbeit im Hintergrund
	// (store.Hintergrund): Gemerkte Antworten dürfen danach noch einmal
	// kommen, während sie neu entstehen.
	grund, allesBeenden := context.WithCancel(store.Hintergrund(context.Background()))
	defer allesBeenden()
	srv.SetzeGrund(grund)
	srv.SetzeBeenden(allesBeenden)
	// Reste von Musik und Fotos aus früheren Fassungen wegräumen
	// (mediathek_reste.go).
	srv.MediathekResteWeg()
	// Hardware-Beschleunigung erkennen, Vorschaubilder und Untertitel im
	// Hintergrund vorbereiten (umwandlung_einstellungen.go).
	srv.UmwandlungEinrichten(grund)
	// Filmreihen einmal beim Start bilden. Wer von einer älteren Fassung
	// kommt, hat sonst keine, bis er das nächste Mal eine Bibliothek prüft.
	// Unter der Arbeitssperre — nicht neben einem Durchlauf her.
	// Danach die kleinen, oft gebrauchten Teile der Datenbank einmal
	// lesen — nur jetzt und nach langer Ruhe, nie in Abständen
	// (store/vorwaermen.go). Erst nach den Reihen: Deren Schreiben machte
	// das Vorgewärmte sonst gleich wieder ungültig.
	// Zum Schluss, im Hintergrund und gedrosselt: die TMDb-Sammlungen der
	// NFO- und Emby-Reihen ohne Kennung (reihe_sammlung.go) und was TMDb
	// über die Sammlungen der Reihen mit nur einem Film weiss
	// (reihe_einzeln.go).
	go func() {
		srv.Nacheinander(grund, srv.ReihenBilden)
		st.Vorwaermen(grund)
		srv.ReihenEinzelnVorholen(grund)
		// Die Staffeln der Serien bei TMDb (serie_fehlend.go), gedrosselt.
		srv.SerienStaffelnVorholen(grund)
		// Beschreibungen in falscher Sprache nachholen (texte_sprache.go).
		srv.TexteSpracheNachholen(grund)
	}()
	// Die Datenbank im Arbeitsspeicher halten, ohne die schlafenden
	// Platten zu wecken (store/seiten_halten.go).
	st.PlattenWachVon(stream.PlattenWach)
	go st.SeitenHalten(grund)
	// Und ab dann hält der Hausmeister die Bibliotheken aktuell.
	go srv.Hausmeister(grund)
	// Fehlende Untertitel holen, wenn die Verwaltung es eingeschaltet hat.
	go srv.UntertitelWaechter(grund)
	// Und sieht nach, ob es Bobcine selbst in neuer Fassung gibt.
	go srv.UpdateWaechter(grund)
	// Und sichert einmal am Tag die Datenbank (zwei Generationen).
	go srv.SicherungsWaechter(grund)
	// Und zählt die Bildschirmzeit der Kinderprofile (bildschirmzeit.go).
	go srv.BildschirmzeitWaechter(grund)
	// Und rechnet Startseite, Reihen und Listen nach Änderungen im Voraus,
	// damit die erste Anfrage am Morgen aus dem Speicher kommt
	// (antwortspeicher.go).
	go srv.AntwortenWaechter(grund)

	mux := http.NewServeMux()
	mux.Handle("/api/", srv.Handler())
	webVerbindenAuch = srv.AussenUrsprungFuer
	mux.Handle("GET /von-unterwegs/", koerperMitFrist(srv.TestSeite()))
	mux.Handle("/", koerperMitFrist(webApp(webDir))) // /api/ hat seine eigene Frist (api/rumpf_frist.go)
	if webDir != "" {
		log.Info("Web-App aus einem Ordner", "ordner", webDir)
	}

	http.DefaultServeMux = nil // niemand soll versehentlich daran hängen

	// Aus dem Internet nur verschlüsselt (api/fern_klartext.go) — vor allem
	// anderen, an jedem Eingang.
	oben := logging(log, srv.NurVerschluesselt(mux))
	httpSrv := &http.Server{
		Addr:    addr,
		Handler: oben,
		// Grosszügig, weil Wiedergaben stundenlang laufen. Für das Lesen
		// der Anfrage reicht eine knappe Frist.
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       120 * time.Second,
		MaxHeaderBytes:    maxKopf,
	}

	// Aufräumen im Hintergrund: altes Protokoll wegwerfen, verwaiste
	// Wiedergaben beenden.
	stop := make(chan struct{})
	go housekeeping(st, stop)
	go verwaisteAufraeumen(live, tr, st, stop)

	errCh := make(chan error, 3)
	roh, err := hoeren(addr)
	if err != nil {
		return err
	}
	// Ein Port für beides: HTTP fürs Heimnetz, HTTPS für unterwegs.
	zert, err := portZertifikat(o, log)
	if err != nil && o.TLSAn && o.TLSCert != "" {
		_ = roh.Close()
		return err // ausdrücklich verlangt
	}
	eingaenge := eingang.Neu(roh, eingang.Grenzen{})
	srv.SetzeFremdeTrennen(eingaenge.FremdeTrennen)
	zweisprachig := &http.Server{Addr: addr + " (https)", Handler: oben, MaxHeaderBytes: maxKopf,
		ReadHeaderTimeout: httpSrv.ReadHeaderTimeout, IdleTimeout: httpSrv.IdleTimeout, ErrorLog: ohneHandschlag(log)}
	if err != nil {
		log.Warn("Kein Zertifikat — dieser Port spricht nur http, von unterwegs geht nichts", "fehler", err)
		srv.SetzeEingang(addr, nil)
		_ = eingaenge.TLS().Close()
	} else {
		srv.SetzeEingang(addr, func() (string, bool) { return zert.abdruck(), zert.eigenes })
		zweisprachig.Handler = api.MitZertifikat(zert.abdruck, oben)
		zweisprachig.TLSConfig = zert.conf.Clone()
		go func() {
			if err := zweisprachig.ServeTLS(eingaenge.TLS(), "", ""); err != nil && !errors.Is(err, http.ErrServerClosed) {
				errCh <- err
			}
		}()
	}
	go func() {
		log.Info("Bobcine läuft", "version", version, "adresse", addr,
			"daten", dataDir, "erreichbar", guessURL(addr))
		if err := httpSrv.Serve(eingaenge.HTTP()); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
	}()
	go srv.FernWaechter(grund)

	// Der zweite, nur verschlüsselte Eingang — und, wenn eingerichtet, der
	// Fernzugriff über den Vermittler.
	if o.TLSName != "" {
		srv.SetzeErlaubteHosts(o.TLSName)
	}
	var zweites *tlsStand
	if o.TLSAn {
		if zweites, err = zertifikatLaden(o); err != nil {
			return err
		}
	}
	tlsSrv, err := verschluesseltHoeren(o, oben, zweites, log, errCh)
	if err != nil {
		return err
	}
	defer func() { _ = zweisprachig.Close() }()
	if tlsSrv != nil {
		defer func() { _ = tlsSrv.Close() }()
	}

	fernCtx, fernAus := context.WithCancel(context.Background())
	defer fernAus()
	if o.Vermittler != "" {
		h, err := fernzugriffStarten(fernCtx, o, srv, zweites, oben, log)
		if err != nil {
			return err
		}
		_ = h
	}

	bereit()
	if fassung, grund := update.Zurueckgenommen(); fassung != "" {
		srv.UpdateZurueckgenommen(context.Background(), fassung, grund)
	}

	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt, syscall.SIGTERM)
	select {
	case err := <-errCh:
		return err
	case <-sig:
		log.Info("Bobcine hört auf — laufende Wiedergaben bekommen noch Zeit")
	}

	close(stop)
	// Arbeit im Hintergrund abbrechen und abwarten, während laufende
	// Wiedergaben noch ihre Zeit bekommen. Ein abgebrochener Durchlauf
	// vermerkt nichts als fehlend (scan.Scan), ein abgebrochener Download
	// hinterlässt kein halbes Bild.
	allesBeenden()
	abgewartet := make(chan bool, 1)
	go func() { abgewartet <- srv.ArbeitAbwarten(15 * time.Second) }()
	auslaufen(20*time.Second, log, httpSrv, zweisprachig, tlsSrv)
	if !<-abgewartet {
		log.Warn("Arbeit im Hintergrund hörte nicht rechtzeitig auf — die Datenbank wird trotzdem geschlossen")
	}
	return nil
}

// auslaufen nimmt an allen Eingängen nichts Neues mehr an und gibt
// laufenden Wiedergaben gemeinsam frist, danach werden sie getrennt. Alle
// Eingänge zugleich, nicht nacheinander: Docker und Synology beenden
// Bobcine nach 30 Sekunden hart, und dann bliebe keine Zeit, die Datenbank
// zu schliessen. Eine Wiedergabe, die länger läuft als die Frist, ist der
// Normalfall und kein Fehler.
func auslaufen(frist time.Duration, log *slog.Logger, server ...*http.Server) {
	ctx, cancel := context.WithTimeout(context.Background(), frist)
	defer cancel()
	var wg sync.WaitGroup
	for _, s := range server {
		if s == nil {
			continue
		}
		wg.Go(func() {
			err := s.Shutdown(ctx)
			if errors.Is(err, context.DeadlineExceeded) {
				log.Info("Eine Wiedergabe lief noch — getrennt", "eingang", s.Addr)
			} else if err != nil {
				log.Warn("Eingang schliessen", "eingang", s.Addr, "fehler", err)
			}
			_ = s.Close()
		})
	}
	wg.Wait()
}

// hoeren öffnet einen Eingang. Unter Windows startet nach einem
// Selbst-Update die neue Fassung, während die alte noch endet: Dann ist
// der Port für einen Augenblick belegt, und ein paar Versuche genügen.
func hoeren(addr string) (net.Listener, error) {
	l, err := net.Listen("tcp", addr)
	for i := 0; err != nil && runtime.GOOS == "windows" && i < 20; i++ {
		time.Sleep(250 * time.Millisecond)
		l, err = net.Listen("tcp", addr)
	}
	return l, err
}

// portBelegt: Ein anderes Programm hört schon auf dem Port. 10048 ist
// WSAEADDRINUSE; unter Windows kennt Go dafür keinen gemeinsamen Namen.
func portBelegt(err error) bool {
	return errors.Is(err, syscall.EADDRINUSE) || runtime.GOOS == "windows" && errors.Is(err, syscall.Errno(10048))
}

// zeitzoneMelden sagt beim Start, in welcher Zeitzone feste Uhrzeiten
// gelten. Steht TZ auf etwas, das Go nicht kennt, nimmt Go still UTC — und
// „täglich um 4 Uhr" liefe in Zürich um 5 oder 6 Uhr.
func zeitzoneMelden(log *slog.Logger) {
	zone := time.Local.String()
	if tz := os.Getenv("TZ"); tz != "" && tz != "UTC" && zone == "UTC" {
		log.Warn("Zeitzone aus TZ unbekannt — feste Uhrzeiten gelten in UTC", "TZ", tz)
		return
	}
	log.Info("Zeitzone für feste Uhrzeiten", "zone", zone, "jetzt", time.Now().Format("15:04 MST -07:00"))
}

func logging(log *slog.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &recorder{ResponseWriter: w, status: 200}
		next.ServeHTTP(rec, r)
		// Nur der Bereich der Anfrage, keine Kennungen: Aus „/items/<id>",
		// „/art/<id>" oder „/stream/<datei>" liesse sich sonst ablesen,
		// wer wann was angesehen hat. Die Abfrage (?token=…) bleibt ganz
		// draussen.
		log.Debug("anfrage", "methode", r.Method, "pfad", pfadOhneKennung(r.URL.Path),
			"status", rec.status, "dauer", time.Since(start).Round(time.Millisecond))
	})
}

type recorder struct {
	http.ResponseWriter
	status int
}

func (r *recorder) WriteHeader(code int) {
	r.status = code
	r.ResponseWriter.WriteHeader(code)
}

// Unwrap: damit http.ResponseController darunter greifen kann — der
// WebSocket von „Gemeinsam schauen" übernimmt die Verbindung (Hijack).
func (r *recorder) Unwrap() http.ResponseWriter { return r.ResponseWriter }

// verwaisteFrist: so lange darf eine umgewandelte Wiedergabe schweigen,
// bevor sie als beendet gilt. Ein Gerät holt alle vier Sekunden ein
// Segment; zwei Minuten sind also reichlich Spielraum für einen Lift, einen
// Tunnel oder einen kurzen Netzwechsel — und kurz genug, dass niemand lange
// auf seinem eigenen Platz sitzen bleibt, der längst leer ist.
const verwaisteFrist = 2 * time.Minute

// verwaisteFristDirekt: Eine Direktwiedergabe (oder ein Browser-Strom)
// lebt, solange eine ihrer Anfragen offen ist. Ist keine mehr offen, ist
// sie nach einer halben Minute vorbei — wer weiterspielt, schickt die
// nächste Bereichsanfrage und bekommt nahtlos eine neue.
const verwaisteFristDirekt = 30 * time.Second

// verwaisteAufraeumen beendet Wiedergaben, von denen nichts mehr kommt.
//
// Ohne das bliebe jede Wiedergabe stehen, die nicht sauber abgemeldet
// wurde — ein Handy ohne Netz, ein zugeklapptes Fenster, ein leerer Akku.
// Die Folge wäre nicht nur eine falsche Anzeige beim Besitzer: die Grenze
// „gleichzeitig schauen" bliebe für diese Person dauerhaft belegt, und sie
// käme an ihre eigenen Filme nicht mehr heran.
func verwaisteAufraeumen(live *stream.Live, tr *stream.Transcoder,
	st *store.Store, stop <-chan struct{}) {

	t := time.NewTicker(10 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-stop:
			return
		case <-t.C:
			if tr != nil {
				tr.Aufraeumen(live.Laeuft)
			}
			for _, id := range live.VerwaisteMit(verwaisteFrist, verwaisteFristDirekt) {
				live.EndMit(id, stream.GrundAbgelaufen)
				if tr != nil {
					tr.Stop(id)
				}
				// Ins Protokoll kommt, dass etwas aufgeräumt wurde — nicht,
				// was lief und auch nicht, wer es war.
				st.Log(context.Background(), "info", "stream",
					"Eine Wiedergabe hat sich nicht mehr gemeldet und wurde beendet")
			}
		}
	}
}

func housekeeping(st *store.Store, stop <-chan struct{}) {
	// Einmal beim Start (die Platten laufen da ohnehin), danach nach jedem
	// Durchlauf (api.Server.Wartung). Früher alle sechs Stunden — ein
	// DELETE im Protokoll weckte nachts die schlafende Platte.
	select {
	case <-stop:
		return
	case <-time.After(2 * time.Minute):
	}
	api.WartungJetzt(store.Hintergrund(context.Background()), st)
}

// ---------------------------------------------------------------- Hilfen

// envOr liest BOBCINE_X (oder die alten BOBINE_X und LUMEN_X, internal/umgebung).
func envOr(key, def string) string {
	return umgebung.Oder(key, def)
}

// defaultDataDir: ohne --data und BOBCINE_DATA der Ordner für die Daten.
// Liegt dort noch der Ordner aus der Zeit, als Bobcine Bobine (oder Lumen)
// hiess, und noch kein neuer, wird der weiter benutzt — sonst sähe ein
// Update ohne Docker einen leeren Datenordner.
func defaultDataDir() string {
	neu, alte := "./bobcine-data", []string{"./bobine-data", "./lumen-data"}
	if dir, err := os.UserConfigDir(); err == nil {
		neu, alte = filepath.Join(dir, "bobcine"), []string{filepath.Join(dir, "bobine"), filepath.Join(dir, "lumen")}
	}
	return datenOrdnerWahl(neu, alte...)
}

// datenOrdnerWahl: neu, wenn es ihn gibt; sonst der erste vorhandene der
// alten Ordner (der jüngste Name zuerst); sonst neu.
func datenOrdnerWahl(neu string, alte ...string) string {
	if _, err := os.Stat(neu); err == nil {
		return neu
	}
	for _, alt := range alte {
		if fi, err := os.Stat(alt); err == nil && fi.IsDir() {
			return alt
		}
	}
	return neu
}

// guessURL sagt beim Start, wo man Bobcine im Heimnetz erreicht — sonst sucht
// man die Adresse des NAS zusammen.
func guessURL(addr string) string {
	_, port, err := net.SplitHostPort(addr)
	if err != nil {
		port = "8097"
	}
	ifaces, err := net.Interfaces()
	if err != nil {
		return "http://localhost:" + port
	}
	for _, i := range ifaces {
		if i.Flags&net.FlagUp == 0 || i.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, _ := i.Addrs()
		for _, a := range addrs {
			if ipnet, ok := a.(*net.IPNet); ok && ipnet.IP.To4() != nil {
				return "http://" + ipnet.IP.String() + ":" + port
			}
		}
	}
	return "http://localhost:" + port
}

// pfadOhneKennung kürzt einen Pfad auf seine ersten drei Teile:
// „/api/v1/items/it_123/children" → „/api/v1/items/…".
func pfadOhneKennung(p string) string {
	teile := strings.SplitN(strings.TrimPrefix(p, "/"), "/", 4)
	if len(teile) <= 3 {
		return p
	}
	return "/" + strings.Join(teile[:3], "/") + "/…"
}

// schalter liest einen Ein/Aus-Wert aus der Umgebung. „0", „false", „nein"
// und „aus" heissen aus — früher schaltete jeder Wert ein, auch BOBCINE_TLS=0.
func schalter(v string) bool {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "", "0", "false", "no", "nein", "off", "aus":
		return false
	}
	return true
}

// beschreibbar prüft vor dem Öffnen der Datenbank, ob Bobcine im Datenordner
// schreiben darf. Sonst käme von SQLite nur „unable to open database file"
// — und niemand wüsste, dass es an den Rechten des Ordners liegt.
func beschreibbar(ordner string) error {
	// 0700 wie store.Open: Datenbank, Schlüssel und Sicherungen gehen nur
	// Bobcine etwas an.
	if err := os.MkdirAll(ordner, 0o700); err != nil {
		return fmt.Errorf("datenordner %s lässt sich nicht anlegen: %w", ordner, err)
	}
	f, err := os.CreateTemp(ordner, ".schreibprobe-*")
	if err != nil {
		return fmt.Errorf("im datenordner %s darf Bobcine nicht schreiben (Rechte oder schreibgeschützt eingebunden? Im Container: PUID/PGID prüfen): %w", ordner, err)
	}
	name := f.Name()
	f.Close()
	return os.Remove(name)
}
