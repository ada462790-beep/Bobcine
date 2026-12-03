# Webseite bobcine.com

Statische Seite: nur HTML, CSS, Bilder. Kein JavaScript, keine Cookies,
keine Tracker, keine fremden Schriften oder CDNs. Alles liegt in diesem
Ordner. Darum braucht es auch keinen Cookie-Hinweis.

Deutsch ist die Hauptsprache (Wurzel `/`), Englisch liegt unter `/en/`.
Eine automatische Umleitung nach Sprache gibt es nicht; oben rechts steht
der Link zur anderen Sprache.

## Hochladen

1. Beim Hoster einen beliebigen Webspace für `bobcine.com` einrichten
   (Apache, Nginx, Caddy – PHP oder eine Datenbank braucht es nicht).
2. **Alle Dateien und Ordner aus diesem Ordner** in das Wurzelverzeichnis
   der Domain laden (oft `public_html`, `htdocs` oder `www`), per SFTP/FTP
   oder mit dem Dateimanager des Hosters. Die Ordnerstruktur muss bleiben:
   `index.html`, `404.html`, `assets/`, `bilder/`, `dateien/`, `download/`,
   `en/` usw. liegen danach direkt unter `https://bobcine.com/`.
   `LIESMICH.md` muss nicht mit hoch (schadet aber nicht).
3. Beim Hoster HTTPS einschalten (meist „Let's Encrypt“ mit einem Klick)
   und „HTTP auf HTTPS umleiten“ aktivieren.
4. Fehlerseite: Damit unbekannte Adressen `404.html` zeigen –
   - Apache: Datei `.htaccess` im Wurzelverzeichnis mit
     `ErrorDocument 404 /404.html`
   - Nginx: `error_page 404 /404.html;`
   - Viele Hoster haben dafür auch eine Einstellung im Kundenmenü.

Die Links innerhalb der Seite sind relativ; die Seite läuft darum auch in
einem Unterordner oder lokal mit `python3 -m http.server -d webseite`.
Nur `404.html` verweist ab der Wurzel (`/assets/…`), weil der Webserver
sie unter beliebigen Adressen ausliefert.

## bobcine.de und bobcine.ch weiterleiten

Am einfachsten beim Domain-Anbieter: für `bobcine.de`, `bobcine.ch` (und
jeweils `www.`) eine **dauerhafte Weiterleitung (301)** auf
`https://bobcine.com` einrichten, mit Pfad („Pfad anhängen“/„Ziel inkl.
Pfad“), damit etwa `bobcine.ch/download/` auf `bobcine.com/download/` geht.
Die englische Seite ist `https://bobcine.com/en/`; die .ch- und
.de-Adressen sollten auf die deutsche Seite zeigen.

Laufen alle Domains auf demselben Apache-Webspace, geht es auch mit einer
`.htaccess` (zusammen mit der Zeile für die Fehlerseite):

```apache
ErrorDocument 404 /404.html
RewriteEngine On
RewriteCond %{HTTP_HOST} !^bobcine\.com$ [NC]
RewriteRule ^(.*)$ https://bobcine.com/$1 [R=301,L]
RewriteCond %{HTTPS} off
RewriteRule ^(.*)$ https://bobcine.com/$1 [R=301,L]
```

Dann braucht jede Domain ein eigenes Zertifikat beim Hoster, sonst warnt
der Browser vor der Weiterleitung.

## Vor dem Livegang ausfüllen

Alle offenen Stellen sind auf der Seite orange und gestrichelt markiert.
Finden mit:

```sh
grep -rn 'class="platzhalter"' webseite --include=*.html
```

- **Impressum** (`impressum/`, `en/legal-notice/`): `[NAME]`, `[ADRESSE]`,
  `[PLZ ORT]`, `[LAND]`, `[E-MAIL]`, UID/Handelsregister und MWST-Nr.
  (oder „entfällt“). Echte Personendaten stehen absichtlich noch keine drin.
- **Datenschutz** (`datenschutz/`, `en/privacy/`): dieselben Angaben, dazu
  der Name des Hosters, wie lange er Server-Protokolle aufbewahrt, ob ein
  Vertrag zur Auftragsbearbeitung besteht, und das Datum.
  Beide Seiten sind Vorlagen – rechtlich prüfen lassen (revDSG/DSGVO).
- **Preise** (`preise/`, `en/pricing/`): „Preis folgt“ ersetzen. Die
  Aufteilung der Funktionen auf Gratis/Plus/Pro/Ultimate ist ein **Entwurf**
  (Liste `VERGLEICH` und `STUFEN` in `tools/webseite_bauen.py`). Die
  Kaufknöpfe sind deaktiviert („Bald verfügbar“); zum Freischalten im
  Skript `disabled` entfernen und aus dem `<button>` einen Link zum Shop
  machen. Den Hinweis „Entwurf“ dann ebenfalls entfernen.
- **Downloads**: Die Knöpfe zeigen auf GitHub-Releases (`…/releases/latest`)
  des Repositorys in `RELEASE_REPO`, die APKs direkt auf
  `…/releases/latest/download/bobcine-handy.apk` und
  `…/bobcine-fernseher.apk`. Prüfen, dass dieses Repository bzw. seine
  Releases **öffentlich** sind und die APKs an der Veröffentlichung hängen –
  sonst bekommen Besucher einen 404.
- **Apple**: Die Seite sagt „folgt“. Sobald die Apps im App Store sind,
  im Skript die Knöpfe/Texte (Download, Startseite `GERAETE`, FAQ) anpassen.
- **Lizenz** (`lizenz/`): zeigt den Text aus `LICENSE` (beim Bauen
  eingelesen). Die LICENSE ist selbst als Entwurf markiert.

## Ändern und neu bauen

Die HTML-Seiten entstehen aus `tools/webseite_bauen.py` (nur
Python-Standardbibliothek):

```sh
python3 tools/webseite_bauen.py
```

- **Downloads umstellen** (etwa auf `ada462790-beep/bobcine-releases`):
  oben im Skript `RELEASE_REPO` ändern, Skript laufen lassen, neu hochladen.
  Das ist die einzige Stelle.
- Texte beider Sprachen stehen im Skript; HTML-Dateien nicht von Hand
  bearbeiten, sie werden überschrieben.
- Stil: `webseite/assets/stil.css` (direkt bearbeiten).
- Bilder: `webseite/bilder/`. Die Bildschirmfotos zeigen die echte Web-App
  mit einer erfundenen Testbibliothek; Titel und Cover sind neutrale
  Platzhalter, keine Poster von Dritten. Für neue Bilder genauso vorgehen
  (Bobcine mit einer Testbibliothek starten, Playwright-Bilder in 1600 bzw.
  780 Pixel Breite als WebP, je hell und dunkel).
- Die Anleitung als PDF (`dateien/`) ist eine Kopie von
  `docs/Bobcine-Installationsanleitung.pdf`; nach einer neuen Fassung
  wieder hineinkopieren.
