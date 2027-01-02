// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
	"unsafe"

	"github.com/wailsapp/go-webview2/pkg/edge"
	"github.com/wailsapp/go-webview2/webviewloader"
	"golang.org/x/sys/windows"
)

func init() {
	// Fenster und WebView2 gehören einem Thread. Der Hauptthread bleibt es.
	runtime.LockOSThread()
	// DLLs nur aus dem Programmordner und System32 (und Ordnern, die
	// ausdrücklich dazukommen) — nie aus dem Arbeitsordner oder aus einem
	// Ordner im PATH. Eine DLL, die dort jemand ablegt, lädt Bobcine so nie.
	if err := windows.SetDefaultDllDirectories(windows.LOAD_LIBRARY_SEARCH_DEFAULT_DIRS); err != nil {
		log.Printf("SetDefaultDllDirectories: %v", err)
	}
}

const (
	fensterKlasse = "BobcineDesktopFenster"
	wmAuftrag     = wmApp + 1

	// Einträge im Systemmenü (Alt+Leertaste). Unter 0xF000 und durch 16
	// teilbar, so will es WM_SYSCOMMAND.
	idWechseln = 0x0010
	idVollbild = 0x0020
	idUeber    = 0x0030
	idHelfer   = 0x0040

	// Mindestgrösse in Punkten bei 100 % Skalierung.
	minBreite = 960
	minHoehe  = 600

	webview2Download = "https://go.microsoft.com/fwlink/p/?LinkId=2124703"
)

type fenster struct {
	hwnd     uintptr
	chromium *edge.Chromium
	wv       com // ICoreWebView2, für das, was edge nicht anbietet
	// zertAbgelehnt: die Adresse, deren Zertifikat gerade abgelehnt wurde
	// (zertifikatUnbekannt), bis das Laden darum scheitert. Fenster-Thread.
	zertAbgelehnt string
	laedt         string // die Adresse, die zuletzt zu laden begann
	app           *App
	bereit        bool
	debug         bool
	ordner        string
	// hintergrund: beim Anmelden an Windows gestartet — minimiert.
	hintergrund bool

	mu        sync.Mutex
	auftraege []func()

	vollbild        bool      // das Fenster füllt den Bildschirm
	nochmalUm       time.Time // wann eine Seite zuletzt von selbst neu geladen wurde
	durchF11        bool      // … weil F11 gedrückt wurde (nicht der Player)
	domVollbild     bool      // die Seite hat ein Element im Vollbild
	vorVollbild     fensterLage
	stilVorVollbild uintptr

	test *selbsttest

	spieler *spieler // eigener Player (mpv), player_windows.go
}

var dasFenster *fenster

func starten(opt optionen) int {
	if opt.selbsttest != "" {
		abs, err := filepath.Abs(opt.selbsttest)
		if err == nil {
			opt.selbsttest = abs
		}
		os.MkdirAll(opt.selbsttest, 0o755)
		os.Setenv("BOBCINE_DESKTOP_DATEN", filepath.Join(opt.selbsttest, "daten"))
	}
	uebernahme := datenUebernehmen()
	ordner, lokal := einstellungsOrdner(), lokalerOrdner()
	os.MkdirAll(ordner, 0o700)
	os.MkdirAll(lokal, 0o700)
	logEinrichten(lokal, opt.selbsttest)
	log.Printf("Bobcine für Windows %s startet", version)
	for _, m := range uebernahme {
		log.Printf("Daten von früher (Bobine/Lumen): %s", m)
	}

	// Nur ein Fenster: Ein zweiter Start holt das erste nach vorn.
	if opt.selbsttest == "" {
		name, _ := windows.UTF16PtrFromString("Local\\BobcineDesktopEinzeln")
		h, err := windows.CreateMutex(nil, false, name)
		if errors.Is(err, windows.ERROR_ALREADY_EXISTS) {
			// Beim Anmelden an Windows (--hintergrund): Läuft Bobcine
			// schon, bleibt es, wo es ist.
			if opt.hintergrund {
				return 0
			}
			if hwnd, _, _ := pFindWindowW.Call(uintptr(unsafe.Pointer(utf16(fensterKlasse))), 0); hwnd != 0 {
				if ikon, _, _ := pIsIconic.Call(hwnd); ikon != 0 {
					pShowWindow.Call(hwnd, swRestore)
				}
				pSetForegroundWindow.Call(hwnd)
			}
			return 0
		}
		defer windows.CloseHandle(h)
	}

	// Ohne WebView2 geht nichts. Auf Windows 11 ist es immer da, auf
	// Windows 10 fast immer; sonst bringt es der Installer mit. Fehlt es
	// trotzdem (etwa nach einer Bereinigung), sagt Bobcine es klar.
	laufzeit, err := webviewloader.GetAvailableCoreWebView2BrowserVersionString("")
	if err != nil || laufzeit == "" {
		log.Printf("WebView2 fehlt: %v", err)
		text := "Bobcine needs the Microsoft Edge WebView2 Runtime, which isn't installed on this computer.\n\nDownload it now from Microsoft?"
		if deutsch() {
			text = "Bobcine braucht die Microsoft-Edge-WebView2-Laufzeit, und die fehlt auf diesem Rechner.\n\nJetzt bei Microsoft herunterladen?"
		}
		if meldungsfenster(0, text, "Bobcine", mbYesNo|mbIconWarning) == idYes {
			shellOeffnen(webview2Download, "")
		}
		return 1
	}
	log.Printf("WebView2 %s", laufzeit)

	f := &fenster{debug: opt.debug, ordner: ordner, hintergrund: opt.hintergrund && opt.selbsttest == ""}
	f.spieler = neuerSpieler(f)
	dasFenster = f
	app, _ := NeueApp(f, ordner, lokal)
	f.app = app
	// Ein anderes Netz: Der Beweis unter der Adresse zu Hause gilt nicht
	// mehr (aussenweg.go).
	netzBeobachten(app.NetzGewechselt)
	if opt.selbsttest != "" {
		f.test = neuerSelbsttest(f, opt.selbsttest, opt.selbsttestWeb)
		f.test.film = opt.selbsttestFilm
		app.keinNetz = true
		if err := f.test.serverStarten(); err != nil {
			log.Printf("Selbsttest: %v", err)
			return 1
		}
	}

	if err := f.erstellen(); err != nil {
		log.Printf("Fenster: %v", err)
		return 1
	}
	if err := f.webviewEinrichten(lokal); err != nil {
		log.Printf("WebView2: %v", err)
		return 1
	}
	if f.test != nil {
		f.test.beginnen()
	}
	go app.UpdatePruefen(context.Background())
	// Der Umwandlungs-Helfer läuft, solange die App läuft (helfer.go).
	if f.test == nil {
		app.helfer.Starten()
	}

	var m msg
	for {
		r, _, _ := pGetMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(r) <= 0 {
			break
		}
		pTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
		pDispatchMessageW.Call(uintptr(unsafe.Pointer(&m)))
	}
	if f.test != nil {
		return f.test.ergebnis()
	}
	// Erst den Helfer anhalten (er gibt seinen Auftrag zurück) — ein
	// Update ersetzt auch bobcine-helfer.exe.
	app.helfer.Beenden()
	// Ein geprüftes Update still installieren, falls so eingestellt.
	app.dl.Schluss()
	app.BeimBeenden()
	return 0
}

// logEinrichten schreibt das Protokoll nach %LOCALAPPDATA%\Bobcine\bobcine.log
// (ein Fensterprogramm hat keine Konsole). Wird es zu gross, beginnt es neu.
func logEinrichten(lokal, selbsttest string) {
	pfad := filepath.Join(lokal, "bobcine.log")
	if selbsttest != "" {
		pfad = filepath.Join(selbsttest, "bobcine.log")
	}
	// Die Protokolle aus der Zeit, als Bobcine Bobine bzw. Lumen hiess,
	// zogen mit dem Ordner um; sie werden nicht mehr gebraucht.
	_ = os.Remove(filepath.Join(lokal, "bobine.log"))
	_ = os.Remove(filepath.Join(lokal, "lumen.log"))
	if st, err := os.Stat(pfad); err == nil && st.Size() > 1<<20 {
		os.Remove(pfad)
	}
	f, err := os.OpenFile(pfad, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return
	}
	log.SetOutput(io.MultiWriter(f, os.Stderr))
}

// ---------------------------------------------------------------- Fenster

func (f *fenster) erstellen() error {
	inst, _, _ := pGetModuleHandleW.Call(0)
	cx, _, _ := pGetSystemMetrics.Call(smCxIcon)
	cy, _, _ := pGetSystemMetrics.Call(smCyIcon)
	sx, _, _ := pGetSystemMetrics.Call(smCxSmIcon)
	sy, _, _ := pGetSystemMetrics.Call(smCySmIcon)
	// Das Symbol steht unter der Nummer 1 in den Ressourcen der .exe
	// (werkzeuge/ressourcen).
	gross, _, _ := pLoadImageW.Call(inst, 1, imageIcon, cx, cy, lrDefaultColor)
	klein, _, _ := pLoadImageW.Call(inst, 1, imageIcon, sx, sy, lrDefaultColor)
	cursor, _, _ := pLoadCursorW.Call(0, idcArrow)
	// Dunkler Hintergrund von Anfang an: kein weisser Blitz, bevor WebView2
	// das erste Bild zeigt.
	pinsel, _, _ := pCreateSolidBrush.Call(0x00070505)

	wc := wndClassEx{
		Size:       uint32(unsafe.Sizeof(wndClassEx{})),
		WndProc:    windows.NewCallback(wndProc),
		Instance:   inst,
		Icon:       gross,
		IconSm:     klein,
		Cursor:     cursor,
		Background: pinsel,
		ClassName:  utf16(fensterKlasse),
	}
	if r, _, err := pRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc))); r == 0 {
		return fmt.Errorf("RegisterClassEx: %w", err)
	}

	dpi := dpiVon(0)
	breite, hoehe := uintptr(1280*dpi/96), uintptr(800*dpi/96)
	hwnd, _, err := pCreateWindowExW.Call(0,
		uintptr(unsafe.Pointer(utf16(fensterKlasse))),
		uintptr(unsafe.Pointer(utf16("Bobcine"))),
		wsOverlappedWindow|wsClipChildren,
		0x80000000, 0x80000000, breite, hoehe, // CW_USEDEFAULT
		0, 0, inst, 0)
	if hwnd == 0 {
		return fmt.Errorf("CreateWindowEx: %w", err)
	}
	f.hwnd = hwnd
	rahmenFaerben(hwnd)
	f.systemmenue()

	zeigen := uintptr(swShowNormal)
	if z, ok := LadeFenster(f.ordner); ok && f.test == nil {
		r := rechteck{z.Links, z.Oben, z.Rechts, z.Unten}
		if aufEinemBildschirm(r) {
			l := lage(hwnd)
			l.NormalPos = r
			l.ShowCmd = swShowNormal
			if z.Maximiert {
				l.ShowCmd = swShowMaximized
			}
			l.Flags = 0
			lageSetzen(hwnd, l)
			zeigen = uintptr(l.ShowCmd)
		}
	}
	if f.hintergrund {
		// Minimiert, ohne Fokus; die Lage von vorher bleibt für später.
		l := lage(hwnd)
		l.ShowCmd = swShowMinNoActive
		if z, ok := LadeFenster(f.ordner); ok && z.Maximiert {
			l.Flags = wpfRestoreToMaximized
		}
		lageSetzen(hwnd, l)
		zeigen = swShowMinNoActive
	}
	pShowWindow.Call(hwnd, zeigen)
	pUpdateWindow.Call(hwnd)
	return nil
}

func (f *fenster) systemmenue() {
	m, _, _ := pGetSystemMenu.Call(f.hwnd, 0)
	if m == 0 {
		return
	}
	wechseln, helfer, vollbild, ueber := "Switch Server…\tCtrl+Shift+S", "Conversion Helper…", "Full Screen\tF11", "About Bobcine"
	if deutsch() {
		wechseln, helfer, vollbild, ueber = "Server wechseln …\tStrg+Umschalt+S", "Umwandlungs-Helfer …", "Vollbild\tF11", "Über Bobcine"
	}
	pAppendMenuW.Call(m, mfSeparator, 0, 0)
	pAppendMenuW.Call(m, mfString, idWechseln, uintptr(unsafe.Pointer(utf16(wechseln))))
	pAppendMenuW.Call(m, mfString, idHelfer, uintptr(unsafe.Pointer(utf16(helfer))))
	pAppendMenuW.Call(m, mfString, idVollbild, uintptr(unsafe.Pointer(utf16(vollbild))))
	pAppendMenuW.Call(m, mfString, idUeber, uintptr(unsafe.Pointer(utf16(ueber))))
}

func (f *fenster) ueber() {
	laufzeit, _ := webviewloader.GetAvailableCoreWebView2BrowserVersionString("")
	// Lizenz und Drittsoftware liegen im Programmordner (der Installer legt
	// sie neben Bobcine.exe). Bis v0.1.43 stand hier der Link zum Quelltext.
	// Der Hinweis auf libmpv verlangt die LGPL (Abschnitt 4 c): Wer beim
	// Laufen Urheberrechtsvermerke zeigt, nennt dort auch die Bibliothek.
	text := fmt.Sprintf("Bobcine for Windows %s\nWebView2 %s\n\n© 2026 The Bobcine authors. All rights reserved.\nProprietary software.\nLicense: LICENSE.txt in the program folder\nThird-party software: THIRD_PARTY.md in the program folder\n\nThe player uses libmpv (libmpv-2.dll), licensed under the GNU LGPL; license texts are in the \"lizenztexte\" folder, its source code is attached to every release.\n\nWebsite: %s", version, laufzeit, webseite)
	titel := "About Bobcine"
	if deutsch() {
		text = fmt.Sprintf("Bobcine für Windows %s\nWebView2 %s\n\n© 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.\nProprietäre Software.\nLizenz: LICENSE.txt im Programmordner\nDrittsoftware: DRITTSOFTWARE.md im Programmordner\n\nDer Player benutzt libmpv (libmpv-2.dll) unter der GNU LGPL; die Lizenztexte liegen im Ordner „lizenztexte“, ihr Quelltext hängt an jeder Veröffentlichung.\n\nWebseite: %s", version, laufzeit, webseite)
		titel = "Über Bobcine"
	}
	meldungsfenster(f.hwnd, text, titel, mbOK|mbIconInfo)
}

// zeiger liest einen Zeiger, den Windows in lParam mitgibt.
func zeiger[T any](lp *uintptr) *T { return *(**T)(unsafe.Pointer(lp)) }

func wndProc(hwnd, m, wp, lp uintptr) uintptr {
	f := dasFenster
	if f == nil || (f.hwnd != 0 && hwnd != f.hwnd) {
		r, _, _ := pDefWindowProcW.Call(hwnd, m, wp, lp)
		return r
	}
	switch m {
	case wmAuftrag:
		f.auftraegeAbarbeiten()
		return 0
	case wmSize:
		if f.bereit && wp != sizeMinimized {
			f.chromium.Resize()
			f.spieler.groesse()
		}
		return 0
	case wmHotkey:
		art := map[uintptr]string{tasteAbspielen: "abspielen", tasteNaechste: "naechste", tasteStopp: "stopp", tasteZurueck: "zurueck"}[wp]
		if art != "" && f.spieler.medientaste(art) {
			return 0
		}
	case wmAppCommand:
		if art := appCommandTaste(lp); art != "" && f.spieler.medientaste(art) {
			return 1
		}
	case wmMove:
		if f.bereit {
			f.spieler.ebeneLage()
			f.chromium.NotifyParentWindowPositionChanged()
		}
	case wmSetFocus:
		if f.bereit {
			f.chromium.Focus()
		}
	case wmGetMinMaxInfo:
		mmi := zeiger[minMaxInfo](&lp)
		dpi := int32(dpiVon(hwnd))
		mmi.MinTrackSize = punkt{minBreite * dpi / 96, minHoehe * dpi / 96}
		return 0
	case wmDpiChanged:
		r := zeiger[rechteck](&lp)
		pSetWindowPos.Call(hwnd, 0, uintptr(r.Left), uintptr(r.Top), uintptr(r.Right-r.Left), uintptr(r.Bottom-r.Top), swpNoZOrder|swpNoActivate)
		return 0
	case wmSysCommand:
		switch wp &^ 0xF {
		case idWechseln:
			f.app.ServerWechseln()
			return 0
		case idHelfer:
			f.app.HelferZeigen()
			return 0
		case idVollbild:
			f.f11()
			return 0
		case idUeber:
			f.ueber()
			return 0
		}
	case wmSettingChange:
		// Hell/Dunkel in Windows umgestellt: Titelleiste mitziehen.
		rahmenFaerben(hwnd)
	case wmClose:
		f.spieler.stoppen()
		f.zustandSichern()
		pDestroyWindow.Call(hwnd)
		return 0
	case wmDestroy:
		pPostQuitMessage.Call(0)
		return 0
	}
	r, _, _ := pDefWindowProcW.Call(hwnd, m, wp, lp)
	return r
}

func (f *fenster) zustandSichern() {
	if f.test != nil {
		return
	}
	l := lage(f.hwnd)
	if f.vollbild {
		l = f.vorVollbild
	}
	z := Fensterzustand{
		Links: l.NormalPos.Left, Oben: l.NormalPos.Top, Rechts: l.NormalPos.Right, Unten: l.NormalPos.Bottom,
		// Minimiert geschlossen: maximiert, wenn es vorher maximiert war
		// (WPF_RESTORETOMAXIMIZED).
		Maximiert: l.ShowCmd == swShowMaximized || (l.ShowCmd == 2 && l.Flags&2 != 0),
	}
	if err := SpeichereFenster(f.ordner, z); err != nil {
		log.Printf("Fensterlage nicht gespeichert: %v", err)
	}
}

// ---------------------------------------------------------------- Vollbild

// vollbildSetzen lässt das Fenster den ganzen Bildschirm füllen, ohne
// Rahmen und über der Taskleiste — so wie es der Player im Browser auch
// tut (Element.requestFullscreen).
func (f *fenster) vollbildSetzen(an bool) {
	if an == f.vollbild {
		return
	}
	if an {
		mi, ok := monitorVon(f.hwnd)
		if !ok {
			return
		}
		f.vorVollbild = lage(f.hwnd)
		f.stilVorVollbild = getWindowLongPtr(f.hwnd, gwlStyle)
		setWindowLongPtr(f.hwnd, gwlStyle, f.stilVorVollbild&^wsOverlappedWindow)
		r := mi.Monitor
		pSetWindowPos.Call(f.hwnd, 0, uintptr(r.Left), uintptr(r.Top), uintptr(r.Right-r.Left), uintptr(r.Bottom-r.Top),
			swpNoOwnerZOrder|swpFrameChanged)
	} else {
		setWindowLongPtr(f.hwnd, gwlStyle, f.stilVorVollbild|wsOverlappedWindow)
		lageSetzen(f.hwnd, f.vorVollbild)
		pSetWindowPos.Call(f.hwnd, 0, 0, 0, 0, 0, swpNoMove|swpNoSize|swpNoZOrder|swpNoOwnerZOrder|swpFrameChanged)
	}
	f.vollbild = an
	log.Printf("Vollbild: %v", an)
}

// f11 schaltet das Fenster-Vollbild um. Ist gerade der Player im
// Vollbild, beendet F11 beides.
func (f *fenster) f11() {
	if f.vollbild {
		f.durchF11 = false
		if f.domVollbild {
			f.Skript("document.fullscreenElement&&document.exitFullscreen()")
		}
		f.vollbildSetzen(false)
		return
	}
	f.durchF11 = true
	f.vollbildSetzen(true)
}

func (f *fenster) domVollbildGeaendert(an bool) {
	f.domVollbild = an
	if an {
		f.vollbildSetzen(true)
	} else if !f.durchF11 {
		f.vollbildSetzen(false)
	}
}

// taste: Tastenkürzel der App, bevor die Seite sie sieht.
func (f *fenster) taste(vk uint) bool {
	strg, umschalt, alt := tasteGedrueckt(vkControl), tasteGedrueckt(vkShift), tasteGedrueckt(vkMenu)
	switch {
	case vk == vkF11 && !strg && !alt:
		f.f11()
		return true
	case vk == vkReturn && alt && !strg:
		f.f11()
		return true
	case vk == vkS && strg && umschalt && !alt:
		f.app.ServerWechseln()
		return true
	case !f.debug && (vk == vkF12 || (vk == vkI && strg && umschalt)):
		return true
	}
	return false
}

// ---------------------------------------------------------------- WebView2

func (f *fenster) webviewEinrichten(lokal string) error {
	daten := filepath.Join(lokal, "WebView2")
	os.MkdirAll(daten, 0o700)
	c := edge.NewChromium()
	c.DataPath = daten
	// Medientasten und die Mediensteuerung von Windows (Lautstärke-Overlay,
	// Sperrbildschirm) folgen der Media Session API der Web-App. In
	// WebView2 ist das aus, solange man es nicht einschaltet.
	c.AdditionalBrowserArgs = []string{"--enable-features=HardwareMediaKeyHandling"}
	// Tonausgabe (tonausgabe.go): Geräteliste und setSinkId gibt es nur in
	// einem sicheren Kontext — die gemerkten Server über http gelten als
	// sicher. Ein Server, der erst jetzt dazukommt, ab dem nächsten Start.
	server, _ := f.app.liste.Kopie()
	var dazu []string
	if f.test != nil {
		dazu = append(dazu, "http://"+f.test.adresse)
	}
	if u := UnsichereUrspruenge(server, dazu...); len(u) > 0 {
		c.AdditionalBrowserArgs = append(c.AdditionalBrowserArgs, "--unsafely-treat-insecure-origin-as-secure="+strings.Join(u, ","))
		log.Printf("Als sicher behandelt: %s", strings.Join(u, ", "))
	}
	if f.test != nil {
		// Der Rechner von GitHub spricht Englisch; die Bilder sollen die
		// Seite so zeigen, wie sie hier meist aussieht.
		c.AdditionalBrowserArgs = append(c.AdditionalBrowserArgs, "--lang=de-CH")
	}
	c.SetErrorCallback(func(err error) { log.Printf("WebView2-Fehler: %v", err) })
	c.MessageCallback = func(nachricht string, sender *edge.ICoreWebView2, args *edge.ICoreWebView2WebMessageReceivedEventArgs) {
		quelle, _ := args.GetSource()
		f.app.Nachricht(quelle, nachricht)
	}
	c.WebResourceRequestedCallback = f.anfrage
	c.ContainsFullScreenElementChangedCallback = func(sender *edge.ICoreWebView2, _ *edge.ICoreWebView2ContainsFullScreenElementChangedEventArgs) {
		an, err := sender.GetContainsFullScreenElement()
		if err == nil {
			f.domVollbildGeaendert(an)
		}
	}
	c.AcceleratorKeyCallback = f.taste
	f.chromium = c

	if !c.Embed(f.hwnd) {
		return errors.New("WebView2 liess sich nicht einbetten")
	}
	c.SetBackgroundColour(5, 5, 7, 255)

	if s, err := c.GetSettings(); err == nil {
		s.PutAreDevToolsEnabled(f.debug)
		s.PutIsStatusBarEnabled(false)
		s.PutIsZoomControlEnabled(true)
		// Die Web-App erkennt die Hülle auch am User-Agent. (Direkt über
		// die Tabelle: GetUserAgent in edge gibt den Zeiger falsch weiter.)
		if s2 := s.GetICoreWebView2Settings2(); s2 != nil {
			o := com(unsafe.Pointer(s2))
			ua, ok := comText(o, settingsGetUserAgent)
			if ok && !strings.Contains(ua, "BobcineDesktop/") {
				neu, _ := windows.UTF16PtrFromString(ua + " BobcineDesktop/" + version)
				if hr := comAufruf(o, settingsPutUserAgent, uintptr(unsafe.Pointer(neu))); hr != 0 {
					log.Printf("User-Agent: %#x", hr)
				}
			} else if !ok {
				log.Printf("User-Agent nicht lesbar")
			}
		}
	}

	// Die übrigen Ereignisse direkt über die Methodentabelle
	// (com_windows.go) — edge bietet sie nicht an.
	ew, err := c.GetController().GetCoreWebView2()
	if err != nil {
		return err
	}
	f.wv = com(unsafe.Pointer(ew))
	if !anmelden(f.wv, wvAddNavigationStarting, ereignis(f.navigationBeginnt)) ||
		!anmelden(f.wv, wvAddNavigationCompleted, ereignis(f.navigationFertig)) ||
		!anmelden(f.wv, wvAddNewWindowRequested, ereignis(f.neuesFenster)) ||
		!anmelden(f.wv, wvAddPermissionRequested, ereignis(f.berechtigungGefragt)) {
		return errors.New("WebView2-Ereignisse liessen sich nicht anmelden")
	}

	// Ein Zertifikat, das Windows nicht kennt (WebView2 ab 104): Nur das
	// eine, das den Beweis erbracht hat, gilt (vertrauen.go).
	if wv14, ok := comFrage(f.wv, &iidWebView2_14); ok {
		if !anmelden(wv14, wv14AddZertifikatFehler, ereignis(f.zertifikatUnbekannt)) {
			log.Printf("WebView2: eigene Zertifikate lassen sich nicht prüfen")
		}
		comLos(wv14)
	} else {
		log.Printf("WebView2 ist zu alt für eigene Zertifikate (ab 104)")
	}

	// Jede Anfrage über http kommt hier vorbei (anfrage): die eingebaute
	// Seite beantwortet die App selbst, und an die Adresse zu Hause eines
	// Servers, der dort den Beweis noch schuldet, geht nichts hinaus.
	c.AddWebResourceRequestedFilter("http://*", edge.COREWEBVIEW2_WEB_RESOURCE_CONTEXT_ALL)
	player := ""
	if mpvDa() {
		player = "mpv"
		log.Printf("Eigener Player: libmpv %s (%s)", dieLibmpv.fassung(), dieLibmpv.pfad)
	} else {
		log.Printf("Eigener Player aus: %v", libmpvFehler)
	}
	c.Init(brueckeSkript(player))

	f.bereit = true
	c.Resize()
	c.Navigate(f.app.StartAdresse())
	c.Focus()
	return nil
}

// zertifikatUnbekannt: WebView2 lehnt ein Zertifikat ab und fragt. Ist es
// genau das festgenagelte dieser Adresse, geht es weiter, sonst nie — auch
// nicht über die Warnseite von Chromium („trotzdem fortfahren").
func (f *fenster) zertifikatUnbekannt(_, args com) {
	aktion := uintptr(zertAktionAbbrechen)
	adresse, ok := comText(args, zertFehlerGetUri)
	if ok {
		var p unsafe.Pointer
		if comAufruf(args, zertFehlerGetZertifikat, uintptr(unsafe.Pointer(&p))) == 0 && p != nil {
			z := com(p)
			if text, ok := comText(z, zertifikatPem); ok && zertifikatPasst(adresse, text) {
				aktion = zertAktionErlauben
			}
			comLos(z)
		}
	}
	if aktion != zertAktionErlauben {
		log.Printf("Fremdes Zertifikat abgelehnt")
		f.zertAbgelehnt = adresse
	}
	comAufruf(args, zertFehlerPutAktion, aktion)
}

// anfrage: jede Anfrage des Fensters über http. Die eingebaute Seite
// beantwortet die App selbst; die Adresse zu Hause eines Servers, der dort
// in diesem Netz den Beweis noch schuldet (aussenweg.go, HeimGesperrt),
// bekommt nichts — die Anfrage endet hier mit 503, ohne den Rechner zu
// verlassen. Ein fremdes WLAN mit derselben Adresse sieht so weder das
// Token der Web-App noch eine Seite, die es aus ihrem Speicher lesen
// könnte. Alles andere geht unverändert hinaus.
func (f *fenster) anfrage(req *edge.ICoreWebView2WebResourceRequest, args *edge.ICoreWebView2WebResourceRequestedEventArgs) {
	adresse, err := req.GetUri()
	if err != nil {
		return
	}
	u, err := url.Parse(adresse)
	if err != nil {
		return
	}
	switch {
	case strings.EqualFold(u.Host, seitenHost):
		f.eingebauteSeite(adresse, args)
	case f.app.liste.HeimGesperrt(u):
		f.antworten(adresse, args, nil, 503, "Service Unavailable", "Content-Type: text/plain; charset=utf-8\r\nCache-Control: no-store")
	}
}

// eingebauteSeite beantwortet http://lumen.localhost/… aus der .exe (der
// Name bleibt aus der Zeit, als Bobcine Lumen hiess: er ist der Ursprung
// der eingebauten Seite im WebView2-Profil).
func (f *fenster) eingebauteSeite(adresse string, args *edge.ICoreWebView2WebResourceRequestedEventArgs) {
	inhalt, typ, status := SeitenAntwort(adresse)
	// Poster der Downloads: liegen auf der Platte, nicht in der .exe.
	if u, err := url.Parse(adresse); err == nil && strings.HasPrefix(u.Path, "/dlbild/") {
		if b, t := f.app.dl.Bild(strings.TrimPrefix(u.Path, "/dlbild/")); b != nil && t != "" {
			inhalt, typ, status = b, t, 200
		}
	}
	text := "OK"
	if status != 200 {
		text = "Not Found"
	}
	f.antworten(adresse, args, inhalt, status, text, fmt.Sprintf(seitenKopf, typ))
}

// antworten: die Antwort auf eine Anfrage, die das Fenster selbst gibt.
func (f *fenster) antworten(adresse string, args *edge.ICoreWebView2WebResourceRequestedEventArgs,
	inhalt []byte, status int, text, kopf string) {
	env := f.chromium.Environment()
	antwort, err := env.CreateWebResourceResponse(nil, status, text, kopf)
	if err != nil {
		log.Printf("Antwort für %s: %v", adresse, err)
		return
	}
	defer antwort.Release()
	if inhalt != nil {
		if err := antwort.PutByteContent(inhalt); err != nil {
			log.Printf("Inhalt für %s: %v", adresse, err)
			return
		}
	}
	args.PutResponse(antwort)
}

// navigationBeginnt: Was nicht zur Web-App des Servers oder zur
// eingebauten Seite gehört, öffnet der Standardbrowser (App.Wohin).
func (f *fenster) navigationBeginnt(_, args com) {
	adresse, ok := comText(args, navStartGetUri)
	if !ok {
		return
	}
	switch f.app.Wohin(adresse) {
	case WegErlauben:
		// Die Seite geht weg (Server wechseln, neu laden, F5): Der Film, den
		// sie gerade zeigt, hätte keine Bedienelemente mehr und liefe unter
		// der neuen Seite weiter. (Ansichten der Web-App wechseln nur den
		// Anker — dafür kommt dieses Ereignis nicht.)
		f.spieler.stoppen()
		f.laedt = adresse
		return
	case WegExtern:
		comBoolSetzen(args, navStartPutCancel, true)
		f.Extern(adresse)
	default:
		comBoolSetzen(args, navStartPutCancel, true)
		log.Printf("Navigation gesperrt: %s", adresse)
	}
}

// navigationFertig: Ging das Laden schief, weil der Server nicht
// antwortet, erscheint die Auswahl mit Hinweis statt einer Fehlerseite.
func (f *fenster) navigationFertig(sender, args com) {
	adresse, _ := comText(sender, wvGetSource)
	if adresse == "" {
		// Gleich nach einer gescheiterten Seite nennt WebView2 hier manchmal
		// keine Adresse. Dann ist es die, die eben zu laden begann.
		adresse = f.laedt
	}
	if comBool(args, navEndeIsSuccess) {
		f.zertAbgelehnt = ""
		f.app.Geladen(adresse)
		if f.test != nil {
			f.test.geladen(adresse)
		}
		return
	}
	status := comZahl(args, navEndeErrorStatus)
	log.Printf("Laden fehlgeschlagen (%d): %s", status, adresse)
	if f.zertAbgelehnt != "" {
		// Ein fremdes Zertifikat (zertifikatUnbekannt): WebView2 meldet das
		// je nach Fassung als „abgebrochen" oder mit einer anderen Nummer.
		ziel := f.zertAbgelehnt
		f.zertAbgelehnt = ""
		f.app.LadenFehlgeschlagen(ziel, fehlerZertifikat)
		return
	}
	switch status {
	case webFehlerUnbekannt:
		// Alles, wofür WebView2 keine eigene Nummer hat — vor allem „das Netz
		// hat gerade gewechselt" und ein Reverse-Proxy, hinter dem Bobcine neu
		// startet (502, 503). Sonst stünde da eine Seite, die nicht von
		// Bobcine ist: einmal gleich noch einmal, dann die Auswahl.
		if time.Since(f.nochmalUm) > 15*time.Second {
			f.nochmalUm = time.Now()
			if _, ok := f.app.liste.Gehoert(mussURL(adresse)); ok {
				f.Navigieren(adresse)
			}
			return
		}
		f.app.LadenFehlgeschlagen(adresse, fehlerErreichbar)
	case webFehlerUnerreichbar, webFehlerZeit, webFehlerAbgebrochen, webFehlerZurueckgesetzt,
		webFehlerGetrennt, webFehlerKeineVerbindung, webFehlerNameUnbekannt:
		f.app.LadenFehlgeschlagen(adresse, fehlerErreichbar)
	case webFehlerZertNameFalsch, webFehlerZertAbgelaufen, webFehlerZertWiderrufen, webFehlerZertUngueltig:
		f.app.LadenFehlgeschlagen(adresse, fehlerZertifikat)
	}
}

// neuesFenster: target="_blank" und window.open. Ein zweites Fenster gibt
// es nicht — Fremdes öffnet der Standardbrowser, Eigenes lädt im Fenster.
func (f *fenster) neuesFenster(_, args com) {
	adresse, ok := comText(args, neuFensterGetUri)
	comBoolSetzen(args, neuFensterPutHandled, true)
	if !ok || adresse == "" {
		return
	}
	switch f.app.Wohin(adresse) {
	case WegExtern:
		f.Extern(adresse)
	case WegErlauben:
		if strings.HasPrefix(adresse, "http") {
			f.Navigieren(adresse)
		}
	}
}

// ---------------------------------------------------------------- Host

func (f *fenster) Auftrag(fn func()) {
	f.mu.Lock()
	f.auftraege = append(f.auftraege, fn)
	f.mu.Unlock()
	pPostMessageW.Call(f.hwnd, wmAuftrag, 0, 0)
}

func (f *fenster) auftraegeAbarbeiten() {
	f.mu.Lock()
	liste := f.auftraege
	f.auftraege = nil
	f.mu.Unlock()
	for _, fn := range liste {
		fn()
	}
}

func (f *fenster) Navigieren(adresse string) {
	if f.bereit {
		f.chromium.Navigate(adresse)
	}
}

func (f *fenster) Skript(js string) {
	if f.bereit {
		f.chromium.Eval(js)
	}
}

// Extern öffnet im Standardbrowser — nur http, https und mailto, nie
// eine Datei oder ein anderes Programm.
func (f *fenster) Extern(adresse string) {
	u, err := url.Parse(adresse)
	if err != nil {
		return
	}
	switch strings.ToLower(u.Scheme) {
	case "http", "https", "mailto":
	default:
		return
	}
	if f.test != nil {
		f.test.extern(adresse)
		return
	}
	if err := shellOeffnen(u.String(), ""); err != nil {
		log.Printf("Öffnen von %s: %v", adresse, err)
	}
}

func (f *fenster) InstallerStarten(pfad string) error {
	return shellOeffnen(pfad, "")
}

func (f *fenster) InstallerStill(pfad string) error {
	return shellOeffnen(pfad, "/S")
}

func (f *fenster) Schliessen() {
	pPostMessageW.Call(f.hwnd, wmClose, 0, 0)
}

func (f *fenster) PlayerDa() bool { return mpvDa() }

func (f *fenster) PlayerAbspielen(ursprung string, a PlayerAuftrag) error {
	return f.spieler.abspielen(ursprung, a)
}

func (f *fenster) PlayerBefehl(ursprung string, b PlayerBefehl) error {
	return f.spieler.befehl(ursprung, b)
}

// PlayerNetz: siehe Host.
func (f *fenster) PlayerNetz(frei bool) {
	if frei {
		f.spieler.netzWeiter()
	} else {
		f.spieler.netzAnhalten()
	}
}

// OrdnerWaehlen: die Ordnerauswahl von Windows in einem eigenen Faden —
// sie hält ihren Faden an, bis jemand gewählt hat.
func (f *fenster) OrdnerWaehlen(start string, fertig func(string)) {
	if f.test != nil {
		fertig(f.test.dlZiel)
		return
	}
	go fertig(ordnerDialog(f.hwnd, start))
}
