# Was Bobcine über dich weiss

Bobcine läuft auf dem Rechner oder NAS von jemandem aus deinem Haushalt, dem
**Besitzer**. Diese Seite sagt genau, was Bobcine über jedes Profil speichert,
was der Besitzer davon in der Verwaltung sieht und was nicht. Sie sagt auch,
was jemand mit vollem Zugriff auf das NAS trotzdem herausfinden könnte.

Die Grundregel: **Der Besitzer sieht nicht, wer wann was wie lange schaut.**
Bobcine speichert keinen Verlauf, die Verwaltung zeigt es nicht, und es gibt
keine Abfrage dafür. Tests im Code schlagen fehl, sobald jemand das ändert.

---

## Was Bobcine über dein Profil speichert

| Was | Wozu | Sieht der Besitzer es? |
|---|---|---|
| Name, Profilbild | damit du dein Profil findest | ja |
| PIN oder Passwort | nur als Prüfwert (PBKDF2), nicht im Klartext | nein |
| Kinderprofil ja/nein, Altersfreigabe, freigegebene Bibliotheken, Gruppe | legt der Besitzer fest | ja, er stellt es ein |
| Deine Geräte: Name, Art (Fernseher, Handy …), **Tag** der Anmeldung, **Tag** der letzten Nutzung | damit du ein verlorenes Gerät abmelden kannst | nur die Anzahl deiner Geräte |
| Wo du in einem Film stehst, ob du ihn gesehen hast | für „Weiterschauen" und die Haken auf den Postern | **nein** |
| Reihenfolge von „Weiterschauen" | eine laufende Nummer, **keine Uhrzeit**; sie zählt nur weiter, wenn du einen anderen Titel anfängst, nicht mit der Zeit, die du schaust | **nein** |
| Marker je Fortschritt | eine **Zufallszahl**, die sich bei jeder Änderung neu würfelt — damit ein Stand, den die Web-App unterwegs nicht loswurde, beim Nachreichen nichts Neueres überschreibt; keine Uhrzeit, keine Reihenfolge, keine Dauer | **nein** |
| Bewertungen (1 bis 10), mit **Tag** statt Uhrzeit | für dich; im Haushalt nur sichtbar, wenn du das Häkchen setzt | nur freigegebene, wie alle im Haushalt |
| Nur wenn du TMDb oder Trakt verbindest: das **Token** des Dienstes, dein Name dort, die Richtung (senden/holen), je Titel der zuletzt abgeglichene Wert mit **Tag**, und was noch gesendet werden muss | für den Abgleich deiner Bewertungen | nur, **ob** dein Profil verbunden ist — nicht das Token, nicht deinen Namen dort, keine Bewertung |
| Merkliste und eigene Listen | für dich | **nein** |
| Wünsche („bitte diesen Film besorgen") | damit der Besitzer sie erfüllen kann | ja, mit deinem Namen — das ist der Sinn eines Wunsches |
| Neuigkeiten („2 neue Folgen") | für dich | **nein** |
| Einstellungen (Untertitel-Stil, Sprache …) | für dich | **nein** |
| Nur bei Kinderprofilen mit Bildschirmzeit: die Regel (Zeitfenster, Minuten am Tag) und **eine Zahl für heute** — wie viele Sekunden schon geschaut sind; ältere Tage werden gelöscht (gestern spätestens am Tag danach) | damit die Bildschirmzeit gilt | die Regel ja, die Minuten von heute nur **ungefähr, in Viertelstunden abgerundet, und als älteren Stand**: Die Zahl erneuert sich erst eine Weile (10–25 Min.), nachdem das Kind aufgehört hat, oder spätestens nach einer Stunde — so lässt sich auch durch wiederholtes Nachsehen nicht ablesen, wann geschaut wurde; **nicht**, was in diesen Minuten lief |

Was Bobcine **nicht** speichert: wann du etwas geschaut hast, wie lange
(ausser den Minuten von heute bei einer Bildschirmzeit, siehe oben), wie
oft, auf welchem Gerät du welchen Titel geschaut hast, einen Verlauf, eine
Statistik.

## Was der Besitzer in der Verwaltung sieht

- **Aktive Wiedergaben:** wie viele gerade laufen und für jede nur, ob direkt
  abgespielt oder umgewandelt wird. Dazu den Knopf „Beenden". **Nicht:**
  Titel, Profil, Gerät, Ort, Startzeit, Qualität, Bandbreite. Jede
  Wiedergabe hat dort eine eigene Zufallskennung, die sich bei jedem Abruf
  ändert, darum lässt sich auch nicht erkennen, ob zwei Wiedergaben aus
  demselben Profil kommen.
  **Ehrlich gesagt:** Diese Liste ist genau und aktuell — sie muss es sein,
  denn dort beendet man eine Wiedergabe, die den Server überlastet. Wer die
  Verwaltung öffnet, sieht also, *ob* und *wie viele* Wiedergaben in diesem
  Moment laufen, und kann durch wiederholtes Öffnen sehen, wann eine
  beginnt oder endet. In einem kleinen Haushalt lässt sich daraus manchmal
  erraten, wer gerade schaut — nicht aber, was.
  Überall sonst ist die Zahl nur grob: Die **Übersicht**, die Seite
  **Updates** („Wiedergaben laufen") und die Seite **Downloads**
  (laufende Umwandlungen) zeigen sie als Stufe (0, 1, 5, 10, 20, 50 —
  „mindestens so viele"), je Fünf-Minuten-Block aufgenommen, damit man an
  einer offen gelassenen Seite nicht ablesen kann, wann jemand zu schauen
  beginnt oder aufhört. Nur wer ein Update startet, während etwas läuft,
  bekommt die Rückfrage „es laufen Wiedergaben" mit der genauen Zahl.
- **Protokoll:** Serverereignisse wie „Umwandlung gestartet · Bandbreite" oder
  „eine Datei liess sich nicht ausmessen". Dauert eine Anfrage länger als
  eine Sekunde, steht dort ihr Weg als Muster („GET /api/v1/items/{id}") mit
  der Dauer — ohne Kennung, ohne Titel, höchstens einmal je Weg und Minute.
  **Nicht:** welches Gerät, welche Person, welche Datei. Das Protokoll wird
  nach 14 Tagen gelöscht.
- **Konten:** Namen, Gruppen, Freigaben, Anzahl der Geräte.
- **Mitverwaltung mit einem Teil der Bibliotheken** (etwa nur „Kinder")
  sieht und ändert nur Konten, deren Bibliotheken ganz in ihrem Bereich
  liegen, und sieht in Übersicht, Protokoll und Wünschen nur ihren Bereich.
  Kinderschutz und Altersgrenze eines Erwachsenen ändert nur, wer
  Besitzerrechte hat. Wünsche tragen nur den Tag, keine Uhrzeit. Unter
  „auch" stehen nur die Namen aus ihrem Bereich; einen Wunsch von
  ausserhalb, dem sich jemand aus ihrem Bereich angeschlossen hat, sieht
  sie ohne den Namen der Person von ausserhalb.
- **Gemeinsame Wünsche:** „Schon gewünscht" sagt nicht, wer. In einem
  kleinen Haushalt lässt sich aber manchmal erraten, wer es war — ein
  geteilter Wunsch kann also Interesse an einem Titel verraten. Wer sich
  anschliesst, sieht die Notiz der Verwaltung an die erste Person nicht,
  nur den allgemeinen Stand („Ist jetzt in der Bibliothek"). Ein Wunsch
  meldet sich nur bei denen als erfüllt, die den Titel sehen dürfen.

- **PIN zurücksetzen:** Hast du deine PIN vergessen, kann die Verwaltung sie
  zurücksetzen. Sie wählt dabei keine PIN, sondern bekommt einmal einen
  Einmal-Code. Mit ihm meldest du dich an und legst sofort deine eigene PIN
  fest — ohne sie gibt es keine Anmeldung, und die Verwaltung kennt sie
  nicht. Damit sie in der Zwischenzeit nicht mit dem Code als du deinen
  Stand lesen kann, löscht Bobcine dabei alles Private deines Profils:
  Fortschritt, Gesehen-Haken, Merkliste, Favoriten, Bewertungen, deine
  privaten Listen und die gemerkten Spuren je Serie — auch aus der
  WAL-Datei der Datenbank und aus den beiden Sicherungen. Alle deine Geräte
  werden abgemeldet; was gerade läuft, endet nach einer zufälligen Weile
  (damit die Zahl der Wiedergaben nicht im selben Augenblick fällt).
  Geteilte Listen bleiben, die sieht der Haushalt ohnehin. Wenn du deine
  eigene PIN festlegst, sagt Bobcine dir, dass das passiert ist. Hat jemand
  den Einmal-Code vor dir benutzt, funktioniert er bei dir nicht mehr —
  dann weisst du es. Der Code gilt 72 Stunden, danach braucht es einen
  neuen von der Verwaltung. App-Versionen vor dieser Version können das
  Festlegen der eigenen PIN nicht abschliessen; nimm dann die Web-App oder
  aktualisiere die App.
- **Geteilte Bewertungen und Listen:** sieht nur der Haushalt, mit Namen.
  Wer eine Einladung von unterwegs einlöst, ist Gast und sieht sie nicht
  (die Verwaltung kann das am Konto ändern). Schaltest du „Bewertungen im
  Haushalt zeigen" aus, nimmt Bobcine auch deine bisher geteilten zurück.
- **Profile ohne PIN:** Ein Profil ohne PIN öffnet zu Hause jede Person,
  auch Geschwister — dort steht darum „alle in diesem Profil sehen das",
  nicht „nur du".

Unter **Ich → Geräte** siehst nur du, was gerade in deinem Profil läuft, und
kannst es dort selbst beenden (etwa einen vergessenen Fernseher).

## Was trotzdem möglich ist — ehrlich gesagt

Bobcine läuft auf Hardware, die dem Besitzer gehört. Wer dort **vollen Zugriff
(root)** hat, kann Dinge sehen, die Bobcine nicht zeigt:

- **Laufende Programme und offene Dateien.** Während ein Film läuft, hat Bobcine
  die Filmdatei geöffnet; das Betriebssystem kann das anzeigen. Wird
  umgewandelt, ist in der Prozessliste der Pfad der Datei zu sehen.
- **Die Datenbank selbst.** Darin stehen die Dinge aus der Tabelle oben, also
  auch, wo du in welchem Film stehst. Uhrzeiten zum Schauen stehen dort nicht.
- **Netzwerkverkehr im Heimnetz** (mit Werkzeugen am Router oder NAS).
- **Sicherungen der Datenbank.** Bobcine legt vor jedem Umbau der Datenbank bei
  einem Update eine Sicherung an (`bobcine.db.vor-umbau`, nur für den Besitzer
  lesbar). Sie enthält denselben Stand wie die Datenbank zu diesem Zeitpunkt.
  Die täglichen Sicherungen (`sicherungen/bobcine-1.db`, `bobcine-2.db`)
  bereinigt Bobcine beim Zurücksetzen einer PIN und beim Entfernen eines
  Kontos; die Sicherung vor einem Umbau und Kopien, die du selbst machst
  (etwa mit Hyper Backup), erreicht Bobcine nicht — dort steht der alte Stand
  weiter. Wiederherstellen verlangt die Bestätigung mit deinem Code.

Was Bobcine dagegen tut: Zwischendateien beim Umwandeln liegen in Ordnern mit
Zufallsnamen ohne Bezug zum Film oder zur Wiedergabe und werden danach
gelöscht. Untertitel werden im Arbeitsspeicher gewandelt, nicht als Datei mit
Zeitstempel abgelegt. Untertitel, die jemand von OpenSubtitles holt, legt
Bobcine nicht neben den Film, sondern im Datenordner ab, mit festem Datum für
Datei und Ordner. Vorschaubilder fürs
Spulen entstehen nur im Durchgang über die ganze Mediathek, nicht beim
Abspielen eines bestimmten Films. Standbilder und Vorschau-Clips, die beim ersten Ansehen
einer Karte entstehen, bekommen ein festes Datum statt der echten Uhrzeit.
(Das Dateisystem selbst merkt sich trotzdem, wann eine Datei angelegt
wurde — wer root hat, kann das lesen.) Fehlermeldungen verlieren Dateipfade, bevor sie ins
Protokoll kommen.

Wenn dir das nicht reicht, ist die ehrliche Antwort: Schau auf einem Server,
den du selbst betreibst.

## Empfehlungen („Für dich", „Weil du … geschaut hast")

Die Reihen auf der Startseite rechnet Bobcine aus dem, was ohnehin in
deinem Profil steht: was du gesehen oder angefangen hast (mit der
laufenden Nummer von „Weiterschauen" als „wie kürzlich", keiner Uhrzeit),
deine Sterne, Favoriten und die Merkliste — verglichen mit Genres,
Besetzung, Regie, Filmreihe und Jahr der Titel in der Mediathek.

- Gerechnet wird **nur auf deinem Server** und nur, wenn deine Startseite
  geladen oder im Voraus gerechnet wird. Es wird nichts zusätzlich
  gespeichert; das Ergebnis liegt höchstens als Teil deiner Startseite im
  Arbeitsspeicher, bis sich etwas ändert.
- Es geht **nichts nach aussen**: keine Anfrage an TMDb oder einen anderen
  Dienst mit deinen Titeln.
- Es wird **nicht über Profile hinweg** verglichen („Leute, die … schauten,
  mochten auch …"). Was andere im Haushalt schauen oder bewerten, ändert an
  deinen Empfehlungen nichts — und deines nichts an ihren.
- Der Besitzer sieht deine Empfehlungen in der Verwaltung nicht, und
  **kein Protokolleintrag** nennt Titel daraus.
- Kinderprofile bekommen Empfehlungen nur aus dem, was sie sehen dürfen.

## Gemeinsam schauen

Bei „Gemeinsam schauen" sehen alle, die mit dem Code beigetreten sind:

- die **Profilnamen** aller Teilnehmer und wer Gastgeber ist,
- den **Titel**, der läuft (jeder Teilnehmer sieht ihn ohnehin auf dem
  eigenen Bildschirm),
- jede **Aktion mit Namen** („Mara hat angehalten", wohin gespult wurde).

Beitreten kann nur, wer den Titel auch selbst sehen darf (Bibliothek,
Altersfreigabe). Wer ihn nicht sehen darf, bekommt dieselbe Antwort wie bei
einem falschen Code — so verrät die Antwort nicht, dass es eine Sitzung
gibt. Falsche Codes werden je Profil und Gerät gebremst.

Wechselt die Sitzung zum nächsten Titel (die nächste Folge), prüft der
Server für jedes Mitglied erneut, ob es ihn sehen darf. Wer nicht darf,
verlässt die Sitzung mit einer Meldung und sieht den neuen Titel nicht;
die übrigen Teilnehmer sehen nur, dass er nicht mehr dabei ist. Darf der
Gastgeber den neuen Titel nicht sehen, bleibt die Sitzung beim alten, und
wer gewechselt hat, schaut allein weiter.

Der Server hält das alles **nur im Arbeitsspeicher**: kein Protokolleintrag
mit Titel, Code oder Namen, kein Verlauf. Wenn die Sitzung endet, ist es weg
— bis auf den Code selbst, den sich der Server noch 15 Minuten merkt (ohne
Titel und ohne Namen), damit wer ihn gleich danach eingibt „Diese Sitzung
ist vorbei" hört statt eines Fehlversuchs. Die Verwaltung sieht nur, wie
viele Sitzungen laufen, nie wer mit wem was schaut. Den Fortschritt schreibt
jedes Gerät selbst, für sein eigenes Profil, wie bei jeder Wiedergabe.

## Vorbereitete Downloads

Lässt du einen Download in kleinerer Qualität vorbereiten, wandelt der
Server den Film vorher um und legt die fertige Datei in seinem
**Datenordner** ab (`downloads-vorbereitet`). Dort liegt sie, bis du sie
abgeholt hast (danach noch 15 Minuten), höchstens **72 Stunden**; nach
einem Neustart wird der Ordner geleert. Die Dateien heissen zufällig und
tragen kein echtes Datum.

Die Aufträge selbst stehen nur im Arbeitsspeicher; die Verwaltung sieht nur
Zahlen (wie viele warten, laufen, fertig sind, wie viel Platz das belegt),
keine Titel, keine Profile. **Aber:** Wer auf den Datenordner zugreifen kann
— etwa über eine Freigabe des NAS oder mit root —, kann eine solche Datei
öffnen und sieht dann, welcher Film es ist (ihre Grösse und Auflösung
verraten es ohnehin oft). Wer das nicht möchte, lädt die Originaldatei
herunter: Die wird nicht kopiert.

## Downloads in Bobcine für Windows

Bobcine für Windows legt heruntergeladene Filme auf dem Computer ab, je
Server und Profil in einem eigenen Ordner, und führt daneben eine Liste
(`downloads.json`): Titel, Folge, Grösse, Poster, wo du stehst und der Name
deines Profils. Das Token der Anmeldung steht nicht darin. Die App zeigt
jedem Profil nur seine eigenen Downloads. **Aber:** Die Dateien sind nicht
verschlüsselt — wer dasselbe Windows-Konto benutzt, sieht sie im Explorer.
Was du ohne Verbindung schaust, merkt sich die App dort und meldet deinem
Server beim nächsten Mal nur die Stelle, wie jede Wiedergabe.

Beim Abmelden bleiben die Dateien liegen, die App zeigt sie aber erst wieder
nach dem Anmelden. Gelöscht werden sie auf der Seite *Downloads*, mit deinem
Konto (wenn du es in Bobcine für Windows löschst) oder wenn du den Server aus
der App entfernst.

## Fernzugriff über den Vermittler

Wer von unterwegs schaut, geht über den Vermittler (einen kleinen Server mit
öffentlicher Adresse). Bobcine verschlüsselt selbst, der Schlüssel bleibt zu
Hause. Der Vermittler reicht verschlüsselte Bytes durch: Titel, Namen,
Profile, Wege in der API und Inhalte sieht er nicht.

Was wer den Vermittler betreibt trotzdem sehen kann — nicht mit dem
Programm `bobcine-relay`, das davon nichts aufschreibt, wohl aber mit einem
eigenen Programm oder einem Netzwerkmitschnitt auf derselben Maschine:

- die **IP-Adresse** jedes Geräts, das sich von unterwegs verbindet, und
  die des Heimservers — daraus lassen sich ungefähr Ort und Anbieter
  ablesen;
- **wann** eine Verbindung beginnt und endet und wie lange sie dauert;
- **wie viele Daten** in jede Richtung fliessen. Ein Film sieht dabei
  anders aus als das Blättern in der Mediathek; aus Menge und Dauer lässt
  sich grob schätzen, dass und wie lange etwas geschaut wurde — nicht was;
- den unverschlüsselten Anfang des Verbindungsaufbaus (TLS), darin den
  Namen, unter dem das Gerät den Vermittler anspricht.

Mehrere Geräte hinter demselben Anschluss (etwa ein Hotel-WLAN) sind für
den Vermittler nicht zu unterscheiden; wer welches Profil benutzt, sieht er
nicht. Betreibst du den Vermittler nicht selbst, vertraust du dem, der es
tut, mit genau diesen Angaben.

Eine Einschränkung, ehrlich gesagt: Das gilt sicher für die Apps, weil sie
den Fingerabdruck des Zertifikats deines Servers festnageln. Im **Browser**
klickt man beim selbst ausgestellten Zertifikat einmal eine Warnung weg.
Wer den Vermittler betreibt, könnte in diesem Moment ein eigenes
Zertifikat unterschieben und mitlesen. Wenn du den Vermittler nicht selbst
betreibst, nimm unterwegs die Apps — oder gib Bobcine ein öffentliches
Zertifikat (`--tls-cert`), dann gibt es keine Warnung zum Wegklicken.

## Untertitel von OpenSubtitles

Hat der Besitzer OpenSubtitles eingerichtet (Schlüssel, auf Wunsch ein
OpenSubtitles-Konto), fragt **der Server** bei OpenSubtitles nach — nie das
Gerät. Dabei geht an OpenSubtitles:

- die **IP-Adresse deines Anschlusses zu Hause** (die des Servers) und der
  Zeitpunkt der Anfrage;
- **welcher Titel**: die IMDb- oder TMDb-Kennung des Films bzw. der Serie
  mit Staffel und Folge, sonst Name und Jahr, dazu ein Prüfwert der Datei
  (der „Moviehash" aus Grösse und den ersten und letzten 64 KiB — er
  erkennt genau diese Datei wieder);
- die gewünschten **Sprachen**;
- beim Herunterladen die Kennung der Untertitel-Datei. Mit OpenSubtitles-
  Konto zählt OpenSubtitles den Download diesem Konto (dem des Besitzers)
  zu und kann ihn dort anzeigen.

**Nicht** an OpenSubtitles geht, welches Profil fragt: kein Profilname,
keine Profil- oder Gerätekennung. Die Tagesgrenze je Profil zählt Bobcine
nur bei sich. OpenSubtitles sieht also „dieser Haushalt wollte um diese
Zeit Untertitel zu diesem Titel" — in einem Ein-Personen-Haushalt ist das
trotzdem eine Aussage über eine Person. Holt Bobcine Untertitel von selbst
(Einstellung der Verwaltung), geschieht das für die ganze Mediathek, nicht
beim Abspielen.

Wer das nicht möchte, lässt OpenSubtitles ausgeschaltet; ohne Schlüssel
geht keine Anfrage hinaus. Was OpenSubtitles mit den Angaben tut, regeln
dessen Bedingungen.

## Bewertungen: IMDb, TMDb und Trakt

Bewertet wird von 1 bis 10. Wer möchte, holt seine Bewertungen von IMDb
oder gleicht sie mit TMDb oder Trakt ab — **jedes Profil nur für sich**:

- **IMDb** nur als Import: Du lädst den Export „Your Ratings" (CSV) hoch,
  Bobcine ordnet ihn über die IMDb-Nummer zu und vergisst die Datei
  danach. Es geht nichts an IMDb. Bobcine meldet sich nicht mit deinem
  IMDb-Konto an — IMDb hat dafür keine Schnittstelle, und dein Passwort
  soll Bobcine nicht kennen.
- **TMDb und Trakt:** Du meldest dich auf der Seite des Dienstes an;
  Bobcine bekommt ein Token (kein Passwort) und behält es in der Datenbank
  im Datenordner, nur für den Benutzer lesbar, unter dem Bobcine läuft.
  Über die Schnittstelle geht es nie hinaus. Der **Server** spricht mit
  dem Dienst, nicht dein Gerät. Dabei gehen an TMDb (`api.themoviedb.org`)
  bzw. Trakt (`api.trakt.tv`): die IP-Adresse deines Anschlusses zu Hause,
  das Token und — je nach Richtung — deine Bewertungen mit TMDb- oder
  IMDb-Kennung der Titel. Bobcine holt dort einmal am Tag deine
  Bewertungen und schickt neue sofort.
- Bewertungen bei TMDb und Trakt fliessen dort in **öffentliche
  Durchschnitte** ein; TMDb nimmt einen bewerteten Titel von deiner
  dortigen Merkliste. Was die Dienste mit den Angaben tun, regeln ihre
  Bedingungen.
- Den Abgleich mit Trakt gibt es nur, wenn der Besitzer eine eigene App bei
  Trakt eingerichtet hat; für TMDb braucht es den TMDb-Schlüssel des
  Servers. Verbinden kann **nur das Profil selbst**, nicht der Besitzer
  für andere; **Kinderprofile** können keine Dienste verbinden. Die
  Verwaltung zeigt nur, ob ein Profil verbunden ist.
- **Trennen** löscht das Token in Bobcine und meldet es beim Dienst ab.
  Setzt die Verwaltung deine PIN zurück, fallen auch Token und Abgleich-Stand
  weg (beim Dienst abmelden kannst du dich dann dort selbst).

## Zugriffszeiten auf dem NAS

Jede Datei trägt eine Zugriffszeit: wann sie zuletzt gelesen wurde. Wer an
die Medienfreigabe kommt, könnte daraus ablesen, welcher Film wann lief.
Bobcine öffnet Mediendateien unter Linux darum ohne diese Spur
(`O_NOATIME`), soweit Linux es erlaubt — nur bei Dateien, die dem Benutzer
gehören, unter dem Bobcine läuft. FFmpeg (Umwandeln, Umpacken) und ffprobe
(Ausmessen beim Scan und vor dem Abspielen) lesen die Dateien aber selbst,
ohne `O_NOATIME`; ebenso die Prüfung unter Aufräumen, ob eine defekte Datei
nur aus Nullbytes besteht. Sicher ist es erst, wenn der Medienordner mit
`noatime` eingehängt ist; wie, steht in der README unter „Die Ordner".

## Chromecast

Wer in der Android-App auf einen Chromecast schickt, benutzt dafür den
**Default Media Receiver von Google** — die Empfänger-App, die Google für
Chromecast-Geräte bereitstellt und die der Chromecast von Google lädt. Eine
eigene Empfänger-App hat Bobcine nicht.

Das Telefon gibt dem Chromecast dafür:

- den **Titel** des Films oder der Folge und die Adresse des Hintergrundbilds,
- die **Adresse des Stroms** und der Untertitel. Darin steht ein eigener
  **Cast-Schlüssel**, nicht dein Token und nicht dein gewöhnlicher
  Medienschlüssel: Er öffnet nur den Strom und die Untertitel **genau
  dieses einen Titels** und läuft ab (eine Stunde nach der letzten
  Benutzung, spätestens nach 12 Stunden, nach einem Neustart des Servers
  sofort).
- die Adresse des Hintergrundbilds mit dem **Bildschlüssel**: Er öffnet nur
  Bilder (Poster, Hintergründe, Profilbilder) der Titel deines Profils, aber
  keine Filme und keine Untertitel, und gilt bis zu zwei Wochen.

Zum Vergleich: Der gewöhnliche Medienschlüssel, mit dem die Apps selbst
abspielen, öffnet alle Wege unter `/stream` (Ströme, Untertitel, Downloads)
für **alle Titel, die dein Profil sehen darf**, bis zu 48 Stunden lang (6
Stunden nach der letzten Benutzung). Darum geht er nicht an den Chromecast.
App-Versionen vor dieser schickten noch ihn — aktualisiere die App.

Den Film holt der Chromecast selbst bei deinem Server im Heimnetz; über
Google läuft er nicht. Was Google und der Chromecast mit dem Titel und den
Angaben zur Wiedergabe tun, bestimmen Google und dessen Bedingungen für
Chromecast — darauf hat Bobcine keinen Einfluss. Wer das nicht möchte, schaut
ohne Chromecast: Bobcine schickt nichts dorthin, solange niemand „Abspielen"
mit verbundenem Chromecast wählt.

### Chromecast im Browser

In der Web-App gibt es Chromecast nur in Chrome (und anderen
Chromium-Browsern), und es ist **aus**, bis du es unter **Einstellungen ›
Wiedergabe › Chromecast im Browser** für diesen Browser einschaltest. Der
Grund: Das Cast-Programm für Webseiten (Google Cast Web Sender) liegt nicht
in Bobcine, sondern muss von Google geladen werden (`www.gstatic.com`). Dabei
sieht Google deine IP-Adresse, die Uhrzeit und deinen Browser — keinen
Titel, kein Profil (die Seite schickt keinen Referer mit).

Auch eingeschaltet lädt die Seite nichts von Google, bis du im Player auf das
Cast-Symbol drückst. Erst dann kommt das Programm, und Chrome zeigt die
Chromecasts im Netz. Der Chromecast bekommt danach dasselbe wie von der
Android-App, nur ohne Bild: den Titel (bei einer Folge auch den Namen der
Serie) und die Adressen von Strom und gewähltem Untertitel mit dem
Cast-Schlüssel nur für diesen Titel. Die Ausnahme steht so eng wie möglich in der
Content-Security-Policy der Web-App (nur die Pfade des Cast-Programms auf
`www.gstatic.com`); ein Test im Code schlägt fehl, wenn eine andere Datei
als `cast.js` etwas von dort lädt.

Damit der Chromecast den Server findet, muss die Web-App über die
IP-Adresse im Heimnetz geöffnet sein (etwa `http://192.168.1.20:8097`) oder
über https mit einem echten Namen. Von unterwegs geht es nicht.

### Chromecast auf iPhone und iPad

In der App für iPhone und iPad steckt dafür das **Google Cast SDK** — ein
Programm von Google, dessen Quelltext nicht offen ist. Es ist **aus**, bis du
unter **Ich › Einstellungen › Wiedergabe › Chromecast** einschaltest (gilt
für dieses Gerät). Vorher startet die App keinen Code von Google.

Eingeschaltet sucht das SDK erst nach Chromecasts, wenn du im Player auf das
Cast-Symbol tippst; iOS fragt dann nach dem Zugriff aufs lokale Netzwerk.
Bobcine schaltet das Analytics-Protokoll des SDK ab. Nach Googles eigenen
Angaben schickt das SDK trotzdem Diagnosedaten (etwa zur Leistung) an Google
und, wenn du seine Bedienelemente benutzt, Angaben zur Bedienung — nicht mit
deinem Profil verknüpft, ohne Tracking (die Datenschutz-Angaben des SDK
liegen dem Framework bei). Der Chromecast bekommt dasselbe wie aus dem
Browser: den Titel und die Adressen von Strom und gewähltem Untertitel mit
dem Cast-Schlüssel nur für diesen Titel, kein Bild. Den Stand meldet das
iPhone, solange der Titel auf dem Chromecast läuft.

Wie im Browser braucht der Chromecast eine Adresse, die er erreicht: eine
IP-Adresse im Heimnetz (einen Namen wie `nas.local` löst das iPhone dafür
selbst auf) oder https mit einem echten Namen. Von unterwegs geht es nicht.
Am Mac und auf dem Apple TV gibt es kein Chromecast und kein Cast-SDK.

## Bobcine Plus und Pro

Ein Lizenzschlüssel wird offline geprüft: Er ist unterschrieben, und der
Server kennt den öffentlichen Schlüssel. Eintragen und Prüfen schickt nichts
irgendwohin. Auch die Stufen (Gratis, Plus, Pro) prüft der Server selbst.

Nur wenn der Besitzer in der Verwaltung **„Automatisch verlängern“**
einschaltet (Vorgabe: aus), fragt der Server nach einem neuen Schlüssel —
und auch dann nur, wenn ein Abo in weniger als sieben Tagen abläuft (oder
schon abgelaufen ist), höchstens einmal am Tag, und nur, wenn ohnehin
jemand Bobcine benutzt. Gesendet wird an `BOBCINE_LIZENZ_URL` (Vorgabe
`https://bobcine.com/api/lizenz/erneuern`) genau das:

```json
{"lizenz": "<Lizenz-ID>"}
```

Dazu kommt, was jede Verbindung mitbringt (die IP-Adresse des Anschlusses)
und der User-Agent `Bobcine` ohne Fassung. Nicht gesendet werden: Name des
Servers, Server-Kennung, Profile, Anzahl Profile, was geschaut wird,
welche Funktionen laufen. Antwortet die Adresse nicht oder mit einem
Fehler, bleibt der alte Schlüssel, ohne Meldung. `BOBCINE_LIZENZ_URL=aus`
schaltet die Verbindung ganz ab.

Die Server-Kennung in der Verwaltung ist eine Zufallszahl dieses Servers.
Sie verlässt den Server nur, wenn du sie selbst kopierst — etwa beim Kauf,
damit der Schlüssel nur auf diesem Server gilt.

## Die Webseite bobcine.com

Bobcine hat eine Webseite, [bobcine.com](https://bobcine.com). Server und
Apps nennen sie unter „Über Bobcine“ nur als Link: Weder der Server noch
eine App fragen dort von selbst an — keine Abfragen, keine Statistik, keine
Update-Prüfung. Eine Verbindung dorthin entsteht nur, wenn du den Link selbst
anklickst. Einzige Ausnahme, und nur wenn du es einschaltest: „Automatisch
verlängern“ für Bobcine Plus und Pro (siehe oben). Nach neuen Fassungen sieht der Server (wenn eingeschaltet) und
die Windows-App bei GitHub nach, im öffentlichen Release-Repository
`ada462790-beep/bobcine-releases` — nicht bei bobcine.com. Dabei geht nur
die übliche Anfrage nach der neuesten Veröffentlichung hinaus, mit der
Fassung im User-Agent, ohne Kennung des Servers.

Ebenso nur Links sind „Lizenz“ und „Drittsoftware“ unter „Über Bobcine“:
Sie öffnen die Dateien der neuesten Veröffentlichung auf GitHub, wenn du
sie anklickst.

## Woran du das prüfen kannst

Bis und mit v0.1.43 lag der Quelltext offen (AGPL). Ab v0.1.44 ist Bobcine
proprietär und der Quelltext nicht mehr öffentlich; die Zusagen oben gelten
unverändert und sind weiter durch Tests abgesichert. Was ein Server ins
Netz schickt, lässt sich jederzeit von aussen beobachten (etwa mit einem
Proxy oder dem Netzwerk-Protokoll des Routers). Die Tests, die die Zusagen
festhalten — für alle, die den Quelltext einsehen dürfen, etwa für eine
Prüfung:

- `server/internal/store/privacy_test.go`: Keine Abfrage auf Fortschritt,
  Bewertungen oder Merkliste ohne festes Konto, kein Zusammenzählen über
  Profile.
- `server/internal/stream/live_test.go`: Die Ansicht des Besitzers hat genau
  zwei Felder (Einmalkennung, direkt/umgewandelt).
- `server/internal/api/wiedergabe_test.go`: Nach dem Abspielen liegt keine
  Datei auf der Platte, deren Name auf den Film zeigt.
- `server/internal/store/umbau_test.go`: Fortschritt ohne Uhrzeit, Geräte nur
  mit dem Tag.
