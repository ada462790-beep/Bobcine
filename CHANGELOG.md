# Änderungen

Was sich von Fassung zu Fassung geändert hat, neueste zuerst. Die Programme
liegen bei den [Veröffentlichungen](https://github.com/ada462790-beep/Bobcine/releases).

Diese Datei entsteht mit `tools/changelog_bauen.py` aus den Notizen in
`docs/versionen/` bzw. aus den Commits zwischen zwei Fassungen.

## [0.1.72](https://github.com/ada462790-beep/Bobcine/releases/tag/v0.1.72) – 2027-01-02

### Server

- **Spulen mit umgewandeltem Film:** Nach einem Sprung begann der Ton im ersten Stück bis zu zehn Sekunden zu früh, auf manchen Geräten standen Zeit und Untertitel danach daneben. Jetzt beginnen Bild und Ton zusammen.
- **HEVC auf iPhone, iPad, Mac und Apple TV:** Spielt so ein Film unverändert, kam der Ton knapp eine Zehntelsekunde vor dem Bild. Jetzt liegen beide gleich.
- **Aufnahmen und alte Dateien (.ts, .m2ts, .mpg, .wmv):** Die Zeitleiste lag beim Umwandeln vier Sekunden daneben, und im Browser kam nach dem Spulen in Aufnahmen manchmal nur Ton. Beides stimmt jetzt.
- **Apple TV, Untertitel:** Wandelt der Server den Film um, nennt er dem Player jetzt die genaue Lage der Untertitel. Vorher konnten sie gut zehn Sekunden zu früh kommen.
- **H.264 mit 10 Bit (viele Anime):** Solche Dateien wandelt der Server jetzt um, statt sie als direkt abspielbar zu melden. Auf Android-Geräten kam sonst ein Fehler statt des Films.
- **Downloads:** Wird der Platz auf dem Server während des Vorbereitens knapp, steht das als Grund da. Reste nach einem Absturz räumt der Server gleich beim Start weg. Dateien, die sich nicht als Film lesen lassen, gibt er nicht mehr heraus.
- **Sicherer:** Verbindungen, die eine Anfrage ankündigen und nie fertig schicken, trennt der Server nach einer Minute. Eine beschädigte Blu-ray kann ihn beim Umwandeln nicht mehr zum Absturz bringen.
- **Sicherungen:** Eine leere Datei, etwa nach einem Stromausfall, nimmt der Server nicht mehr als Sicherung an. Vorher hätte das Wiederherstellen alle Profile gelöscht. Neue Sicherungen schreibt er erst ganz auf die Platte, bevor sie eine ältere ersetzen.
- **Datenbank:** Öffnete ein anderes Programm auf dem NAS (ein älteres sqlite3 oder ein Skript) die Datenbank des laufenden Servers, antwortete Bobcine danach manchmal nur noch mit einem Fehler, bis zum Neustart. Das kann nicht mehr passieren.
- **Angemeldet bleiben, auch wenn die Datenbank hakt:** Konnte der Server kurz nicht aus seiner Datenbank lesen, hielten alle Geräte ihre Anmeldung für abgelaufen. Jetzt versuchen sie es einfach noch einmal.
- **Protokoll:** Es nennt auch bei Fehlern von TMDb keinen Titel mehr. Wer nur einen Teil der Bibliotheken verwaltet, sieht nur Zeilen zu genau diesen.
- **Meldungen:** Die Grenzen für Downloads und gleichzeitiges Schauen gibt es jetzt auch auf Englisch, und deutsche Meldungen schreiben Hauptwörter gross.

### Web-App

- **Angemeldet bleiben:** Startet der Server neu oder antwortet er kurz nicht, meldet dich Bobcine nicht mehr ab. Stattdessen steht dort, was los ist, mit «Nochmal versuchen». Das gilt auch hinter einem Reverse-Proxy, der sonst seine eigene Fehlerseite zeigte.
- **Zwei Tabs:** Ein alter Tab mit abgelaufener Anmeldung warf das Profil hinaus, das sich inzwischen in einem anderen Tab angemeldet hatte. Behoben.
- **Nichts vom vorigen Profil:** Nach einer abgelaufenen Anmeldung verschwindet auch der Suchverlauf, und das nächste Profil landet auf seiner eigenen Startseite statt auf der Seite des vorigen.
- **Player:** Springst du mehrmals schnell hintereinander, gilt der letzte Sprung, und der Film läuft danach weiter.
- **Bildschirmzeit:** Ging beim Start des Films eine Anfrage verloren, endete er nicht mit der Schauzeit. Jetzt schon.
- **Anzeige:** Auf der Startseite liess sich die Seite manchmal seitlich verschieben. Bei doppelter Schriftgrösse überlappen Marken und Knöpfe nicht mehr.
- **Lange Listen in Filme und Serien:** Ging beim Weiterblättern etwas schief, drehte sich unten ein Rad ohne Ende. Jetzt steht dort, was los ist, mit «Nochmal versuchen», auch in den Apps. Auf hohen Bildschirmen lädt die Liste jetzt bis zum Schluss.

### Windows-App

- **Von unterwegs verbinden:** Die App probiert zu Hause und unterwegs gleichzeitig, sagt nach höchstens sechs Sekunden, wenn nichts antwortet, und versucht es dann von selbst weiter. Ein Server mit eigenem Zertifikat funktioniert ohne Warnung, auch im Player und bei Downloads.
- **Wechseln beendet den Film:** Bei «Server wechseln» oder beim Neuladen lief der Film unter der neuen Seite weiter. Jetzt hört er auf.
- **Player:** Bleibt ein Film beim Start hängen, hilft die App nach einigen Sekunden selbst nach. Wechselst du das Netz, hält er kurz an und läuft weiter, sobald die App deinen Server wiedererkannt hat.
- **Downloads:** Filme aus mehreren Dateien kommen jetzt vollständig an, auch wenn du eine kleinere Qualität wählst; sie werden dann im Original geladen. Ist der Server gerade gestört, steht das auch so da, statt «ausgeschaltet».
- **Verlauf löschen bleibt gelöscht:** Nach dem Schauen eines Downloads konnte ein gelöschter Verlauf wieder auftauchen. Behoben.
- **Leere Seite beim Start:** Kommt beim Laden nichts an, versucht es die App einmal neu und zeigt dann die Serverauswahl.

### Android (Telefon und Tablet)

- **Kein Ladekreis ohne Ende mehr:** Ist der Server nicht erreichbar, steht das nach wenigen Sekunden da, mit den Adressen, die Bobcine versucht hat, und den Knöpfen „Erneut versuchen“ und „Zu den Downloads“. Sobald der Server oder das Netz wieder da ist, geht es von selbst weiter, auch mitten in der App und im Film.
- **Schneller verbunden:** Zu Hause und unterwegs probiert die App die Adressen gleichzeitig statt nacheinander. Die direkte Verbindung von unterwegs läuft verschlüsselt und nur, wenn sich der Server als deiner ausweist. Dafür genügt eine einzige Anmeldung zu Hause; einzustellen gibt es nichts.
- **Server hinzufügen:** Es genügt der Name; Anschluss und Verschlüsselung findet die App selbst. Der Link „Neues Gerät“ aus der Verwaltung öffnet die App gleich mit der richtigen Adresse.
- **Läuft jetzt auch auf Android 8 bis 12:** Auf diesen Geräten stürzte die App gleich nach der Anmeldung ab.
- **Downloads:** Ein fertig geschauter Titel beginnt beim nächsten Mal wieder von vorn, statt am Ende stehen zu bleiben. Ist der Speicher voll oder die Grenze für heute erreicht, steht das jetzt da; bisher hiess es nur „Wartet auf den Server“. Stirbt die App kurz vor Schluss, wird der Download trotzdem fertig. Hast du auf einem anderen Gerät weitergeschaut, setzt ein alter Download den Stand nicht mehr zurück.
- **Bildschirmzeit gilt auch für Downloads:** Hat ein Kinderprofil eine Bildschirmzeit, hält auch ein heruntergeladener Film an, wenn sie um ist. Ohne Verbindung zum Server läuft er dann nicht. Titel, die für das Profil nicht mehr freigegeben sind, bleiben zu.
- **Downloads bleiben unter sich:** Unter Android 8 bis 10 liegen neue Downloads dort, wo andere Apps nicht hinkommen. Ein Download, der bei einem Profilwechsel noch läuft, wartet, bis dieses Profil wieder angemeldet ist.
- **Fremdes WLAN:** Bobcine prüft jetzt schon direkt nach der ersten Anmeldung, ob an der Adresse zu Hause wirklich dein Server antwortet, und gibt sonst nichts preis. Antwortet dort ein anderes Gerät, stürzt die App nicht mehr ab.
- **Kleine Verwaltung:** Sie erscheint nicht mehr als Vorschaubild in der Übersicht der letzten Apps und ist auf älteren Geräten nach der Rückkehr zuverlässig wieder zu.
- **Einladung:** Ein Gerät, das mit einer Einladung angemeldet wurde, stand in der Geräteliste als Browser. Jetzt steht dort Handy, Tablet oder Fernseher.
- **Gemeinsam schauen:** Der Knopf fehlte bis zum Neustart der App, wenn der Server einmal kurz nicht antwortete. Und die Tafel mit dem Code bleibt jetzt stehen: Bei laufendem Film ging sie nach drei Sekunden mit der Steuerung wieder zu. Beim Beitreten gerieten von Hand getippte Ziffern durcheinander, und der Code galt als falsch. Behoben.
- **Als Nächstes:** Die Karte verschwindet wieder, wenn du zurückspulst.
- **Player:** Meldungen wie „Für heute ist Schluss“ stehen frei im Bild; die Steuerung lag bisher darüber. Heruntergeladene Titel halten an, wenn du den Kopfhörer ausziehst oder ein Anruf kommt.
- **Server kurz weg:** Startet der Server mitten im Film neu, geht es danach weiter. Bleibt er weg, steht da ein verständlicher Satz statt eines Fehlercodes.
- **Drehen:** Nach dem Drehen rutschte der Inhalt auf Geräten mit Kamera im Bildschirm manchmal unter die Statusleiste, und die Leiste unten stand schief. Jetzt stimmen die Ränder in jeder Lage.
- **Bildschirmleser:** Alle Eingabefelder haben einen Namen.

### Android TV

- **Kein Ladekreis ohne Ende mehr:** Ist der Server nicht erreichbar, steht das nach wenigen Sekunden da. Sobald er wieder antwortet, geht es von selbst weiter.
- **Läuft jetzt auch auf Android 8 bis 12:** Viele Fernseher und Boxen haben eine dieser Fassungen; dort stürzte die App gleich nach der Anmeldung ab.
- **Filmseite:** „Technische Angaben“ steht vor „Ähnliche Titel“, wie in den anderen Apps.
- **Behoben:** Antwortet unter der Adresse des Servers ein anderes Gerät, stürzt die App nicht mehr ab. Bei einer Meldung im Player ist „Zurück“ gleich angewählt. Startet der Server mitten im Film neu, geht es danach weiter.

### iPhone, iPad und Mac

- **Server nicht erreichbar:** Antwortete der Server nicht, drehte sich bis zu einer Minute lang nur das Rad, manchmal auch für immer. Jetzt steht nach höchstens vier Sekunden da, was los ist und was Bobcine versucht hat, mit «Erneut versuchen» und «Zu den Downloads». Sobald der Server wieder antwortet, geht es von selbst weiter, auch auf einer offenen Seite.
- **Von unterwegs verbinden:** Die App probiert zu Hause und unterwegs gleichzeitig und merkt sich, was ging. Wer einmal zu Hause angemeldet war, muss unterwegs nichts einrichten, auch wenn der Server sein Zertifikat selbst ausstellt. Beim Hinzufügen genügt der Name des Servers; Port und Verschlüsselung findet die App. Stellt der Server sein Zertifikat selbst aus, laden Downloads unterwegs nur, solange die App offen ist, und über AirPlay kommt nur der Ton.
- **Einladungen einlösen:** Ein Einladungslink öffnete zwar die App, sie fragte danach aber nie nach dem Code. Jetzt geht das Formular auf, und an der Profilwahl steht «Einladung einlösen».
- **Downloads bleiben nicht mehr hängen:** Wurde die App mitten im Laden beendet, stand der Download danach für immer bei «Wird geladen». Jetzt lädt er weiter oder steht unter «Hat nicht geklappt», mit einem Tipp für den nächsten Versuch.
- **Server entfernen löscht seine Downloads:** Vorher blieben sie unerreichbar auf dem Gerät und belegten Platz. Die Rückfrage sagt es dazu.
- **Kinderprofile:** Bildschirmzeit und Altersgrenze gelten jetzt auch für Heruntergeladenes. Mit einer Bildschirmzeit spielen Downloads nur, wenn der Server erreichbar ist.
- **Player:** Fällt der Server mitten im Film aus, sagt der Player das, statt schwarz stehen zu bleiben, und «Zurück» schliesst ihn sofort. Ist der Server gleich wieder da, läuft der Film von selbst an derselben Stelle weiter. Manche HEVC-Filme in MP4 hatten Ton, aber kein Bild; Filme ganz ohne Tonspur begannen nie. Beides spielt jetzt. Wechselst du bei Pause die Tonspur, bleibt der Film angehalten. Der Knopf «Bild im Bild» ist auch nach einer anderen Tonspur oder der nächsten Folge da.
- **Gemeinsam schauen:** Die Tafel mit dem Code bleibt jetzt stehen: Bei laufendem Film ging sie nach wenigen Sekunden mit der Steuerung wieder zu. Und beim schnellen Tippen des Codes gehen keine Ziffern mehr verloren.
- **Filme und Serien:** Wer die Liste verliess, bevor sie geladen war, fand beim Zurückkommen eine unverständliche Fehlermeldung. Jetzt lädt sie einfach neu.
- **Kleine Verwaltung am iPhone:** Im App-Umschalter sind weder der Code noch die Seite zu sehen, und nach drei Minuten im Hintergrund ist sie ganz zu.
- **Mac, unterwegs:** Über den Vermittler spielte am Mac kein Film. Jetzt schon.

### Apple TV

- **Server nicht erreichbar:** wie am iPhone eine klare Seite nach höchstens vier Sekunden, und er verbindet sich von selbst wieder. Im Player steht die Meldung allein da, und die Menü-Taste schliesst ihn sofort.

### Fernzugriff und Updates

- **Von unterwegs schauen, mit einem Schalter:** In der Verwaltung gibt es dafür jetzt einen Schalter und eine Ampel. Bobcine prüft selbst, ob es von aussen erreichbar ist, öffnet wenn möglich den Port im Router und sagt sonst in einem Satz, was fehlt. Zum Testen scannst du mit dem Handy einen Code.
- **Ausschalten heisst aus:** Schaltest du «Von unterwegs schauen» aus, endet auch ein Film, der gerade unterwegs läuft.
- **Ein einziger Port genügt:** Port 8097 spricht jetzt auch verschlüsselt. Ist er im Router schon weitergeleitet, musst du nichts ändern, auch ohne eigenes Zertifikat.
- **Die Apps finden den Weg selbst:** Der Server nannte ihnen bisher oft eine Adresse, unter der niemand antwortete; dann luden sie endlos. Jetzt nennt er zuerst, was nachweislich funktioniert. Dafür braucht es auch die Apps ab 0.1.72.
- **Unverschlüsselt von aussen geht nicht mehr:** Wer `http://…:8097` von unterwegs benutzt hat, schickte PIN und Passwort offen durchs Internet. Solche Anfragen lehnt Bobcine ab und nennt die richtige Adresse. Zu Hause und im VPN (Tailscale, WireGuard) bleibt alles wie bisher.
- **VPN-Adresse in einem fremden WLAN:** Ist für unterwegs eine `http://`-Adresse aus deinem VPN eingetragen, weist sich der Server unter ihr nur noch Geräten aus, die wirklich im VPN oder zu Hause sind. Ein fremdes WLAN mit derselben Adresse konnte sich sonst als dein Server ausgeben.
- **Zu Hause unter dem Namen von aussen:** Wer Bobcine auch im eigenen WLAN über den DDNS-Namen öffnet, bleibt verbunden. Die Ampel wird dadurch nicht grün, erst ein Besuch von unterwegs zählt.
- **Nach aussen verrät der Server weniger:** Wer den Port findet, sieht den Namen deines Servers nicht mehr, und das neue Zertifikat nennt keine Adressen aus deinem Heimnetz. Auch der Name deines Anschlusses steht nicht mehr in der Seite, die Fremde laden können.
- **Update geht nicht mehr schief und lässt dich ohne Server stehen:** Ohne Docker startet Bobcine die neue Fassung jetzt erst einmal zur Probe. Läuft sie auf diesem Rechner nicht oder gibt sie beim ersten Start auf, kommt die vorige von selbst zurück, und unter «Updates» steht, warum. Das gilt auch, wenn du das Update unterwegs vom Handy aus startest.
- **Updates auch an langsamen Anschlüssen:** Der Download durfte bisher nur 30 Sekunden dauern (Windows-App: 60 Sekunden für über 100 MB). Jetzt bricht er nur noch ab, wenn gar nichts mehr ankommt.
- **Von unterwegs schneller wieder da:** Nach einem kurzen Aussetzer der Leitung zum Vermittler wählt der Server gleich neu. Lief er schon länger, dauerte das bisher zwei Minuten und mehr. Dafür genügt das Update zu Hause.
- **Auch der direkte Weg lässt sich nicht zusperren:** Halten wenige fremde Rechner alle Verbindungen besetzt, macht der Server für deine Geräte trotzdem Platz.
- **Von unterwegs schwerer auszusperren:** Mit wenigen Rechnern liessen sich alle Plätze am Vermittler minutenlang belegen, und kein Gerät kam mehr nach Hause. Bitte auch den Vermittler auf dem Mietserver aktualisieren.
- **Sauber beenden:** Läuft beim Stoppen noch ein Film, endet Bobcine nach 20 statt 25 Sekunden und ohne die falsche Meldung «konnte nicht starten».
- **Gemeinsam schauen von unterwegs:** Wechselt ein Gerät vom WLAN ins Mobilnetz, blieb die Sitzung still stehen: Pause und Sprünge kamen nicht mehr an, und niemand merkte es. Jetzt kommt das Gerät nach ein paar Sekunden von selbst zurück, auch nach über einer Minute, und geht zur nächsten Folge mit, falls die anderen schon dort sind. Auf einer langsamen Leitung fand der Browser nie zu den anderen und lud dauernd neu; jetzt läuft er auf unter eine Sekunde genau mit. Hinter einem Reverse-Proxy, der den Hostnamen umschreibt, geht es nun auch im Browser.

### Umwandlungs-Helfer

- **Hält wackliges WLAN aus:** Der Helfer gab einen grossen Film nach acht Abrissen auf, auch wenn es jedes Mal weiterging. Jetzt zählt nur, wenn gar nichts mehr vorankommt – beim Laden wie beim Hochladen. Und eine Verbindung, die zwar steht, aber nichts mehr liefert, hält ihn nicht mehr fest.

### Anleitungen

- **Richtige Links und Befehle:** Die PDF-Anleitung verwies für Downloads und Fragen auf eine Seite, die es nicht gibt, und der Befehl zum Zurücksetzen der PIN war am Rand abgeschnitten. Neu steht im README auch, wie man Bobcine ohne Docker zum ersten Mal einrichtet.

## [0.1.71](https://github.com/ada462790-beep/Bobcine/releases/tag/v0.1.71) – 2026-12-28

### Server

- **Kleine Verwaltung fürs Handy:** Der Server lässt die Handy-Apps jetzt an wenige Wege der Verwaltung: Zustand, Mediathek prüfen, Update, Protokoll und Wünsche. Dafür braucht es dort immer den Code der Verwaltung oder, wenn keine eigene Sperre gesetzt ist, die PIN des Profils. Alles andere (Konten, Rechte, Bibliotheken, Sicherungen, laufende Wiedergaben) bleibt am Computer, und Tablets und Fernseher kommen weiterhin gar nicht hinein. Antworten ans Handy nennen keine Pfade auf dem Server.
- **Eigene Wünsche finden (Verwalter):** Wer verwaltet und etwas wünschte, das schon jemand anders wollte, sah «Schon gewünscht – du bist jetzt mit dabei», fand den Wunsch danach aber nirgends unter den eigenen. Jetzt steht er dort, und man kann wieder austreten.

### Web-App

- **Wünsche nach Titel:** Statt jeder einzelnen Folge steht jetzt eine Zeile je Titel, etwa «S1: 4–24 · 21 Folgen». Zuerst kommen «Meine Wünsche», dann «Von allen». Ein Tipp öffnet die einzelnen Wünsche zum Löschen oder Austreten.
- **Verwaltung › Wünsche:** «In Arbeit» (früher «Annehmen»), «Erfüllt», «Ablehnen» und «Löschen» gelten auf Wunsch für alle Folgen eines Titels auf einmal; einzelne Wünsche lassen sich im Fenster weiterhin für sich ändern.
- **Suche:** Ohne Eingabe zeigt die Suche «Zuletzt gesucht» (die letzten zehn, einzeln oder ganz löschbar) und «Empfohlen» mit Bild und Abspielknopf. Der Verlauf bleibt in diesem Browser, getrennt je Profil, geht nie an den Server und verschwindet beim Abmelden.
- **Startseite am Handy:** Das grosse Bild trägt nur noch Titel, eine Zeile Angaben und zwei Knöpfe; darüber schweben das Bobcine-Zeichen und die Glocke für Neuigkeiten. Die Karten sind etwas kleiner, die Reihen laufen bis an den Bildschirmrand.
- **Handy quer:** Die Seitenleiste mit abgeschnittenen Einträgen und die breiten Ränder sind weg: Bild bis an die Kanten, Leiste unten, und die erste Reihe schaut hervor. Texte und Knöpfe bleiben neben der Kerbe.
- **«Ich» am Handy:** Neuigkeiten und Wünsche (mit der Zahl der offenen) stehen gleich oben, darunter Weiterschauen, Merkliste, Favoriten und zuletzt Gesehenes als kleine Reihen, dann Filmreihen, Listen und Einstellungen. Keine Zeile ist mehr abgeschnitten.
- **Titelseite am Handy:** Die runden Knöpfe teilen sich eine Zeile, statt dass «Herunterladen» allein auf der nächsten steht.
- **Lesbarer:** Die roten Knöpfe in Rückfragen hatten im dunklen Design zu wenig Kontrast.
- **Alles einmal durchgesehen, vom kleinen Handy bis zum grossen Bildschirm:** Lange Titel in den Reihen nutzen die ganze Kartenbreite, statt als «Das…» zu enden. Die leere Fläche zwischen Knöpfen und Beschreibung ist weg, «Zurück» sitzt auf jeder Seite am selben Ort, und Meldungen erscheinen unten statt über dem Seitentitel.
- **Wünsche am Computer:** links die eigenen mit dem Suchfeld, rechts die von allen. Vorher blieb der halbe Bildschirm leer.
- **Verwaltung in Klartext:** Ist der Vermittler nicht erreichbar oder fehlt die Hardware zum Umwandeln, steht dort ein verständlicher Satz. Die technische Meldung lässt sich beim Umwandeln aufklappen.
- **Wie die Apps:** Bei Serien stehen die Folgen gleich unter der Beschreibung, am Handy als Zeilen mit dem Bild links. «Listen» hat einen eigenen Eintrag in der Seitenleiste, «Von vorn» steht neben «Weiter bei …», und der Knopf neben dem eigenen Namen heisst «Profil wechseln».

### Windows-App

- **Downloads:** Filme, einzelne Folgen und ganze Staffeln lassen sich in Bobcine für Windows herunterladen, als Originaldatei oder kleiner, wenn der Server das kann. Die neue Seite «Downloads» zeigt Fortschritt, Tempo und freien Platz; anhalten, fortsetzen und löschen geht dort. Reisst die Verbindung ab oder startest du neu, geht es an derselben Stelle weiter.
- **Schauen ohne Server:** Antwortet der Server nicht, stehen deine Downloads auf der Startseite der App und laufen im eigenen Player, mit Tonspuren, Untertiteln und nächster Folge. Wo du stehst, erfährt der Server, sobald er wieder da ist.
- **Es gelten die Regeln des Servers:** Jedes Profil sieht nur seine eigenen Downloads. Ohne Recht zum Herunterladen geht nichts, und mit einer Bildschirmzeit spielt die App ohne Server nichts ab.
- **Zielordner:** Auf der Startseite der App wählbar; er gilt für neue Downloads. Die Dateien sind nicht verschlüsselt. Beim Deinstallieren fragt Bobcine, ob sie weg sollen.
- **Ohne Server klarer:** Neben «nicht erreichbar» steht kein grüner Punkt mehr. Der Player ohne Server hat dieselben Zeichen wie der andere.
- **Player:** Die Knöpfe zum Spulen zeigen, wie weit sie springen: 10 Sekunden zurück oder vor.
- **Behoben, Bildschirmzeit:** Fiel der Server mitten in einem heruntergeladenen Film weg, lief er über das Ende der Schauzeit hinaus. Jetzt hält er kurz nach dem Abbruch an.

### Android (Telefon und Tablet)

- **Startseite:** Das grosse Bild reicht von Rand zu Rand, auch unter der Statusleiste und im Querformat hinter der Kamera. Oben schweben nur noch das Zeichen, Übertragen, Downloads und Neuigkeiten. Die Bilder in den Reihen sind ein wenig kleiner, die Abstände enger.
- **Fünf Reiter wie auf dem iPhone:** Startseite, Filme, Serien, Suchen und Ich. Quer liegt die Leiste am Telefon flach unten statt am Rand.
- **Suche:** Unter dem leeren Feld stehen die letzten zehn Suchen zum Antippen, einzeln oder ganz zu löschen, und „Empfohlen“. Der Verlauf bleibt auf dem Gerät, gilt je Server und Profil und verschwindet beim Abmelden.
- **Ich:** Neuigkeiten und Downloads stehen gleich oben, darunter Weiterschauen, Merkliste, Favoriten und Zuletzt gesehen als Reihen mit „Alle“. Die Einstellungen haben eine eigene Seite.
- **Wünsche:** Nach Titeln gebündelt – eine Serie mit 21 gewünschten Folgen ist eine Zeile („S1: 4–24“). Zuerst „Meine Wünsche“, dann „Von allen“. Ein Tipp zeigt die einzelnen Wünsche. Beim Wünschen dreht sich an der Zeile ein Kreis, danach steht dort „Gewünscht“.
- **Downloads:** Neu auch für einzelne Folgen und ganze Staffeln; höchstens zwei laufen gleichzeitig, der Rest wartet. Ist das Herunterladen für ein Profil ausgeschaltet, steht der Knopf grau da, mit dem Grund. Die Liste zeigt Bilder, Grösse und freien Platz.
- **Ohne Server schauen:** Antwortet beim Start kein Server, führt die Serverliste direkt zu den Downloads. Bisher kam man dann nicht an sie heran.
- **Kleine Verwaltung am Telefon:** Unter „Ich“ sehen Verwalter Zustand, Update, Mediathek prüfen, Protokoll und die Wünsche der Familie. Nur am Telefon, immer mit Code; auf Tablets nicht. Braucht den Server ab 0.1.71.
- **Behoben:** Nach einem Profilwechsel standen auf der Startseite einen Moment lang noch die Reihen des vorigen Profils. Zwei Profile auf demselben Gerät können jetzt denselben Titel herunterladen; bisher fehlte dem zweiten der Knopf.
- **Feinschliff:** Unter „Ich“ stehen die Wünsche oben bei Neuigkeiten und Downloads. Die Knöpfe auf der Titelseite heissen „Merken“ (danach „Gemerkt“) und „Zur Liste“. „Neu“ steht nicht mehr auf Titeln, die man schon angefangen hat. Jede Unterseite beginnt gleich unter der Statusleiste, mit dem Pfeil an derselben Stelle; die Einstellungen stehen an einer Kante.
- **Telefon quer:** Das Bild der Startseite ist flacher, die Knöpfe stehen neben dem Titel, die Leiste unten ist niedriger – die erste Reihe ist samt Titeln zu sehen. Auch auf kleinen Telefonen. Unter „Filme“ und „Serien“ sind quer wieder Poster zu sehen statt nur Knöpfe.
- **Player:** Oben links steht ein Zurück-Pfeil; die Knöpfe für Untertitel, Ton und Qualität haben Namen für Bildschirmleser.
- **Ebenfalls behoben:** Nach dem Schauen stand der Titel in „Weiterschauen“ nur als Streifen am linken Rand; jetzt steht er vorn. Ein gescheitertes Update meldet sich in verständlichen Worten, die Einzelheiten stehen im Protokoll.
- **Gleich wie Browser und iPhone:** „Weiterschauen“ spielt mit einem Tipp gleich an der gemerkten Stelle weiter und nennt sie („S1 F2 · Weiter bei 0:12“); zur Titelseite führt das ⓘ auf der Karte. Unter „Downloads“ stehen die Folgen einer Serie zusammen und der Reihe nach. Die Einstellungen haben dieselben sechs Gruppen, die Merkliste lässt sich auf „Gesehen“ umschalten, und im Player springen beide Knöpfe 10 Sekunden; rechts steht, wie lange es noch dauert.
- **Tablet quer:** Links steht eine Leiste mit allem, von der Startseite über Merkliste und Wünsche bis zum Profil. Beim Drehen bleiben Suche und Seite, wie sie waren.

### iPhone, iPad und Mac

- **Startseite ohne Titelleiste (iPhone, iPad):** Das grosse Bild läuft jetzt bis unter die Statusleiste und an beide Ränder, auch quer. „Startseite“ steht nicht mehr darüber. Oben sind nur noch das Bobcine-Zeichen, Chromecast (wenn eingeschaltet), Downloads und Neuigkeiten. Beim Scrollen bekommt die Leiste einen weichen Grund.
- **Karten etwas kleiner (iPhone):** In den Reihen der Startseite sind die Poster einen Tick schmaler, die Abstände enger, und zwischen Titel und Jahr klafft kein Loch mehr. „Filme“ und „Serien“ behalten ihre Grösse. Auf kleinen iPhones stand dort nur ein Poster je Zeile, jetzt sind es zwei.
- **Suche mit Verlauf:** Solange nichts im Suchfeld steht, zeigt die Seite „Zuletzt gesucht“ (die letzten zehn, einzeln oder alle löschbar) und „Empfohlen“. Der Verlauf bleibt auf dem Gerät, gilt nur für das eigene Profil und verschwindet beim Abmelden.
- **„Ich“ neu geordnet (iPhone):** Oben stehen Neuigkeiten, Downloads und Wünsche, darunter Weiterschauen, Merkliste, Favoriten und Zuletzt gesehen als Reihen mit „Alle“, dann Filmreihen und Listen, zuunterst Einstellungen und Server. „Profil wechseln“ sitzt neben dem Namen.
- **Wünsche funktionieren wieder:** Ein Tipp auf einen Vorschlag wirkte nur auf Bild und Text, nicht in der leeren Mitte der Zeile. Jetzt reagiert die ganze Zeile, zeigt, dass es arbeitet, und meldet „Gewünscht“.
- **Wünsche übersichtlich:** Zuerst kommen die eigenen, dann die der anderen, und je Titel gibt es eine Zeile mit Poster („S1: 4–24 · 21 Folgen“) statt einer pro Folge. Ein Tipp zeigt die einzelnen Wünsche, die sich dort einzeln oder alle auf einmal entfernen lassen.
- **Download-Knopf ist da:** Der Knopf auf der Titelseite erschien nie, weil die App den Server gar nicht erst fragte. Jetzt steht er auf jeder Film- und Folgenseite und neben jeder Folge, dazu „Staffel herunterladen“. Darf ein Profil nicht laden, ist der Knopf blass und sagt, warum.
- **Was geladen ist, läuft auch ohne Netz:** Die App bietet nur noch an, was das Gerät selbst abspielen kann. Eine MKV-Datei bereitet der Server vorher als MP4 vor.
- **MKV-Filme in Originalqualität herunterladen:** Viele Filme liessen sich gar nicht oder nur in 480p laden, weil der Server nur Fassungen anbot, die kleiner sind als das Original. Jetzt gibt es dafür „Original“: Der Server packt die Datei um, ohne das Bild neu zu rechnen. Kann das Gerät ein altes Bildformat nicht, bereitet der Server eine Fassung in gleicher Auflösung vor (höchstens 1080p). Solange du lädst, liegt auf dem Server eine zweite Kopie; danach löscht er sie, spätestens nach drei Tagen. Braucht Server und App ab 0.1.71 und FFmpeg auf dem Server.
- **Downloads ohne Server:** Antwortet der Server beim Start nicht, führt ein Knopf direkt zu den geladenen Titeln. Die Liste zeigt nur noch die Downloads des eigenen Profils.
- **Kleine Verwaltung (iPhone):** Wer verwalten darf, findet unter „Ich“ den Zustand des Servers, Updates, „Mediathek prüfen“, das Protokoll und die Wünsche der Familie. Die App fragt immer nach dem Code. Alles Weitere bleibt am Computer.
- **„Gemeinsam schauen“ erscheint zuverlässig:** Der Knopf im Player und „Sitzung beitreten“ unter Suchen blieben aus demselben Grund unsichtbar wie der Download-Knopf (auch auf Apple TV).
- **Kein „Neu“ mehr in „Weiterschauen“ (Apple TV):** Was angefangen ist, trägt die rote Marke nicht mehr.
- **Feinschliff an jeder Seite:** Ein Rand für Überschriften, Knöpfe und Karten; Seitentitel stehen nur noch einmal da; der Knopf heisst „Download“ statt „Laden“, geladene Folgen tragen einen gefüllten Pfeil statt eines zweiten Hakens. Auf hellen Bildern bleibt die Schrift der Titelseite lesbar, und bei sehr grosser Schrift ragt nichts mehr über den Bildschirm hinaus.
- **iPhone quer:** Unter dem grossen Bild ist jetzt die ganze erste Reihe zu sehen, mit Bild und Titel.
- **Mac, Startseite:** Der Inhalt rückte um die Breite der Seitenleiste nach rechts und liess links einen leeren Streifen. Behoben.
- **Mac, Verwaltung › Wünsche:** Je Titel eine Zeile statt einer pro Folge. „Annehmen“, „Erfüllt“, „Ablehnen“ und Löschen gelten dort für alle Wünsche zum Titel; ein Klick auf die Zeile zeigt die einzelnen.
- **Mac wie die anderen Apps:** Das grosse Bild läuft bis an den oberen Rand, „Startseite“ steht nicht mehr darüber. „Ich“, Wünsche, Neuigkeiten, Downloads und Einstellungen sind Karten in gut lesbarer Schrift. Der Player springt 10 Sekunden und zeigt die Restzeit.
- **Gleich auf allen Geräten:** In „Hell“ läuft das grosse Bild weich in die Seite aus. Downloads stehen nach Serie geordnet, bei „Staffel herunterladen“ lässt sich die Qualität wählen, und unter „Von allen“ steht, wer sich etwas gewünscht hat.

### Fernseher (Apple TV und Android TV)

- **Beide Apps durchgesehen:** Reihen laufen bis an den Bildschirmrand, statt mitten in einer Karte zu enden, und die Karte im Fokus ist nicht mehr angeschnitten. Auf Android TV passen jetzt sechs Karten nebeneinander statt dreieinhalb, und in „Weiterschauen“ steht kein „Neu“ mehr.
- **Wünsche nach Titel:** Wie am Handy eine Zeile je Titel („S1: 4–24 · 21 Folgen“), zuerst „Meine Wünsche“, dann „Von allen“.
- **Player auf Android TV:** Nach dem Ausblenden der Steuerung ging der nächste Tastendruck verloren; jetzt wirkt er sofort. Die Zeitleiste ist dicker und hält Abstand zum Bildrand, und über dem gewählten Knopf steht sein Name.
- **„Gemeinsam schauen“ auf Android:** „Code erzeugen“ liess die App abstürzen. Behoben für Fernseher, Telefon und Tablet.
- **„Sitzung beitreten“:** Auf Android TV war die Null nicht zu lesen, auf dem Apple TV lag das Ziffernfeld durchsichtig über der Suche. Beides stimmt jetzt.
- **Lesbarer:** Titel und Erklärungen in den Einstellungen des Apple TV heben sich besser vom Schwarz ab; Schalter zeigen „Ein“ und „Aus“ statt „On“ und „Off“. Auf Android TV öffnet sich für die PIN die Zifferntastatur.
- **Wie auf dem Handy:** Die Titelseite zeigt auf beiden Fernsehern dieselben runden Knöpfe in derselben Reihenfolge, mit dem Wort darunter: Merken, Favorit, Gesehen, Zur Liste, Bewerten. Im Player von Android TV geht es zehn Sekunden zurück und vor, und rechts steht die Restzeit. „Neu“ steht nicht mehr in Merkliste, Favoriten und Listen.

## [0.1.70](https://github.com/ada462790-beep/Bobcine/releases/tag/v0.1.70) – 2026-12-25

### Android und Android TV: zweite Prüfung

- **Unterwegs sicherer umschalten:** Beim Prüfen der Adresse von aussen stellt die App ihre Verbindung erst um, wenn sich dort derselbe Server gemeldet hat. Bisher konnten Anfragen, die genau in diesem Moment liefen (Bilder, der Medienschlüssel), mit der Anmeldung an die noch ungeprüfte Adresse gehen. Adresse und Zertifikatsprüfung wechseln jetzt immer gemeinsam, und mehrere Netzwechsel kurz hintereinander lösen nur eine Wahl auf einmal aus.
- **Serverwechsel ohne fremde Anmeldung:** Beim Wechsel zu einem anderen Server ging eine gerade startende Anfrage im falschen Moment noch mit der Anmeldung des bisherigen Servers an den neuen. Jetzt wird die alte zuerst vergessen.
- **Film läuft nach dem Netzwechsel weiter:** Reisst der Strom ab, weil das Handy vom WLAN auf mobile Daten wechselt, setzt der Film über die neue Adresse an derselben Stelle wieder an, statt mit «Der Strom ist abgerissen» stehen zu bleiben (Handy und Fernseher).
- **Bilder nach dem Netzwechsel:** Poster, die noch über die alte Adresse angefragt wurden, kommen jetzt über die neue, statt leer zu bleiben, und Bilder, die schon geladen sind, holt die App nicht noch einmal über die mobilen Daten.
- **Downloads im Hintergrund:** Liegt die App im Hintergrund und wechselt das Netz, wählt der Download den Weg selbst neu, statt immer wieder an der alten Adresse zu scheitern.
- **Serverliste:** «verbunden» steht nur noch, wenn der Server tatsächlich antwortet, und «angemeldet» ist jetzt übersetzt.
- **Kein Absturz mehr beim ersten Start:** Die Handy-App 0.1.69 konnte sich nach dem Installieren beim allerersten Öffnen sofort schliessen, noch bevor man eine Adresse eingeben konnte. Behoben.
- **Titelseite aufgeräumt (Handy):** Statt bis zu sechs runder Knöpfe, die über drei Zeilen umbrachen, steht oben die Hauptaktion breit («Ansehen», daneben «Von vorn»), darunter eine ruhige Reihe Symbole mit kurzem Wort: Merkliste, Favorit, Liste, Gesehen, Download. Der Chromecast-Knopf sitzt oben rechts im Bild, wie in anderen Streaming-Apps.
- **Startseite neu laden (Handy):** Herunterziehen lädt die Startseite neu.
- **Gerätename stimmt (Handy):** Unter «Geräte» hiess jedes heutige Telefon «Tablet». Jetzt zählt wie bei Android selbst die Breite in dp.
- **Fernseher: Knopfreihe bis an den Bildrand:** Auf der Titelseite endete die Reihe der Knöpfe am Seitenrand und schnitt den letzten Knopf mitten im Wort ab. Jetzt läuft sie bis an den Bildschirmrand, wie auf Apple TV. «Konto löschen» ist im Dialog rot, und eine PIN tippt man auf der Zifferntastatur.
- **Hinweis beim Anmeldecode:** Er nennt den richtigen Weg: Geräte → Fernseher anmelden.
- **Download-Knopf (Handy):** Lag ein Titel schon als Download eines anderen Profils auf dem Gerät, zeigte der Knopf ihn als eigenen an – ein Tipp führte zu einer Liste ohne ihn, und ein neuer Download überschrieb ihn. Jetzt zählt nur der eigene.
- **Downloads verschwinden mit dem Konto (Handy):** Nach dem Löschen des eigenen Kontos oder dem Entfernen eines Servers blieben dessen Downloads unsichtbar auf dem Gerät liegen – oft Gigabytes, die sich in der App nicht mehr löschen liessen. Jetzt werden sie mitgelöscht; der Dialog sagt das vorher.

### Web-App, Windows und TestFlight: zweite Prüfung

- **Windows vertraut der Adresse von aussen erst nach der Prüfung:** Bisher galt die Adresse für unterwegs schon als «dieser Server», sobald der Server sie genannt hatte – noch bevor sich dort derselbe Server gemeldet hatte. Jetzt gehört sie erst dazu, wenn /hello unter ihr dieselbe Kennung nennt, und das wird nach jedem Start neu geprüft. Ändert sich die Adresse, gilt die alte Prüfung nicht mehr.
- **Abmelden schliesst die Verwaltung:** Wer sich in der Web-App abmeldet oder das Profil wechselt, muss die Verwaltung danach wieder entsperren. Bisher blieb sie im selben Tab bis zu 15 Minuten offen.
- **Konto löschen räumt auf:** Nach dem Löschen des eigenen Kontos bleiben keine noch nicht gemeldeten Wiedergabestände im Browser zurück, und ein Doppelklick schickt die Löschung nicht zweimal. Alte Stände längst abgemeldeter Profile verschwinden ebenfalls.
- **TestFlight-Stand:** «ablaufen» schützt jetzt die neueste Version jeder Plattform einzeln (vorher nur die zuletzt hochgeladene über alle Plattformen) und versteht 1, 1.0 und 1.0.0 als dieselbe Version.
- **Windows-Player prüft das Zertifikat:** Beim Abspielen über https prüft der eingebaute Player (mpv) jetzt das Zertifikat des Servers. Bisher tat er das nicht – über die Adresse von aussen hätte jemand im selben fremden WLAN die Anmeldung mitlesen können.
- **Verwaltung «Von aussen erreichbar» übersichtlicher:** Hinweise und Warnungen nutzen die ganze Breite statt einer schmalen Spalte neben «Testen», «Eigene Adresse entfernen» steht sauber unter dem Feld, und doppelte Sätze sind weg.
- **Tastatur:** Die Textfelder für den Servernamen, die eigene Adresse, den Bobcine-Plus-Schlüssel und in Rückfragen zeigen jetzt einen sichtbaren Fokusrahmen.
- **Windows-Serverauswahl:** Neben dem Weg zu Hause bzw. unterwegs steht «zuletzt gewählt» statt «verbunden» – die Auswahl erscheint ja gerade, wenn keine Verbindung besteht.

### Server: zweite Prüfung

- **Gemeinsam schauen nach dem Abmelden:** Wer sich überall abmeldet, ein Gerät abmeldet, die PIN ändert, von der Verwaltung zurückgesetzt wird oder das eigene Konto löscht, ist jetzt auch aus einer laufenden gemeinsamen Sitzung draussen. Bisher blieb die Verbindung offen, und das Gerät hörte weiter mit. Betrifft es den Gastgeber, endet die Sitzung für alle.
- **Konto löschen räumt Downloads weg:** Vorbereitete Downloads eines gelöschten Kontos werden abgebrochen, fertige Dateien sofort gelöscht.
- **Anmelden mit Code von unterwegs nur mit PIN:** Ein Code, den ein Gerät von unterwegs anfragt, lässt sich nur noch von einem Profil mit PIN oder Passwort freigeben – wie beim Anmelden von unterwegs. Ein freigegebener Code, den der Fernseher nie abholt, hinterlässt keine gültige Anmeldung mehr.
- **Verwaltung entsperrt nur an einem Gerät:** Das Entsperren der Verwaltung gilt nur noch am Gerät, an dem es geschah. «Überall abmelden» und das Löschen des Kontos schliessen die Verwaltung sofort.
- **Eigene Adresse strenger geprüft:** Ein Name, der schon als Punycode eingetippt wird («xn--…»), muss gültig sein. Die Gesundheitsabfrage (/health) ist nur noch für Seiten lesbar, unter denen Bobcine selbst läuft – fremde Webseiten können im Heimnetz nicht mehr nach Bobcine suchen.
- **Gelöschte Konten kommen nicht zurück:** Wer das eigene Konto löscht (oder von der Verwaltung entfernt wird), verschwindet jetzt auch aus den beiden Sicherungen – samt Name und PIN. Bisher holte «Wiederherstellen» ein gelöschtes Konto zurück.
- **Erfüllte Wünsche bleiben sichtbar:** Ein Wunsch, der kurz nach Mitternacht erfüllt wurde, verschwand schon im Nachtlauf derselben Nacht. Jetzt bleibt er mindestens bis zum Nachtlauf nach dem Tag, an dem er erfüllt wurde.
- **Bildschirmzeit gilt auch für vorbereitete Downloads:** Kommt nach dem Vorbereiten eine Tagesgrenze dazu, lässt sich die fertige Datei nicht mehr abholen – wie beim gewöhnlichen Download.
- **Authenticator-Code nur einmal:** Ein eben benutzter Code aus der Authenticator-App liess sich mit Leerzeichen dazwischen («123 456») ein zweites Mal verwenden. Behoben.

### iPhone, iPad, Mac und Apple TV: zweite Prüfung

- **Unterwegs sicherer umschalten:** Beim Prüfen der Adresse von aussen stellt die App ihre Verbindung erst um, wenn sich dort derselbe Server gemeldet hat. Bisher konnten Anfragen, die genau in diesem Moment liefen (Bilder, Listen), mit der Anmeldung an die noch ungeprüfte Adresse gehen. Wer währenddessen den Server wechselt, bleibt beim neuen.
- **Fremder Server unter der Heimadresse:** Meldet sich unter der Adresse zu Hause ein anderer Bobcine-Server mit eigener Kennung (etwa in einem fremden WLAN mit derselben Adresse), bekommt er die Anmeldung nicht mehr; die App zeigt dessen Profilwahl. Gegen ein Gerät, das die Kennung deines Servers kopiert, hilft erst der Beweis zu Hause (siehe «Dritte Durchsicht»).
- **Film läuft nach dem Netzwechsel weiter:** Wechselt das Gerät zwischen WLAN und mobilen Daten, spielt ein laufender Film an derselben Stelle über die neue Adresse weiter. Bilder, die noch für die alte Adresse gebaut waren, laden über die neue.
- **Konto löschen räumt auf:** Nach dem Löschen des eigenen Kontos verschwinden auch dessen Downloads auf diesem Gerät. Ein leeres Feld sagt jetzt, was fehlt.
- **Apple TV, erster Start:** In der Profilwahl steht der Fokus gleich beim ersten Profil (vorher auf «Mit Code anmelden» – ein Klick führte zurück). Die PIN tippt man auf der Zifferntastatur, die Menü-Taste führt von der PIN-Eingabe zurück zu den Profilen statt aus der App, und nach einer falschen PIN ist das Feld wieder leer. Der Hinweis beim Code nennt den richtigen Weg: Geräte → Fernseher anmelden.
- **Apple TV, Player:** Die Info oben im Player zeigt auch die Altersfreigabe. Lange Titel werden kleiner statt abgeschnitten.
- **iPhone, iPad, Mac:** Ein einzelnes Profil steht mittig unter «Wer schaut?»; VoiceOver liest den Namen statt zuerst den Anfangsbuchstaben. Kurzes haptisches Feedback bei Merkliste, Favorit, «gesehen» und bei falscher PIN. Am Mac ist die Seitenleiste breit genug für «Neuigkeiten». In der Serverliste am iPhone steht «verbunden · angemeldet» auf zwei Zeilen statt abgeschnitten.
- **iPhone, sehr grosse Schrift:** Bei den grössten Schriften der Bedienungshilfen steht der Vorschlag oben unter dem Bild, die Knöpfe untereinander – «Ansehen» war vorher als «Anse…» abgeschnitten. Zeilen mit Bezeichnung und Wert zeigen den Wert darunter statt abgeschnitten daneben.

### Wechsel nach unterwegs: doppelt geschützt

- **Die Anmeldung geht nur an den echten Server:** Bevor eine App ihre Anmeldung an die Adresse von aussen schickt, muss der Server dort jetzt beweisen, dass er die Anmeldung dieses Geräts kennt – ohne dass sie dabei über die Leitung geht. Bisher genügte, dass er dieselbe Kennung nannte; die ist aber öffentlich. Wer im Heimnetz eine falsche Adresse unterschob und dort die echte Kennung zeigte, hätte die Anmeldung unterwegs abfangen können. Gilt für Handy, Fernseher, iPhone, iPad, Mac, Apple TV und Windows.
- **Nur angemeldet nach unterwegs:** Eine App, die noch nicht angemeldet ist, wechselt nicht mehr von selbst zur Adresse von aussen – PIN und Passwort gingen sonst ungeprüft dorthin. Anmelden von unterwegs geht weiter über den Vermittler oder die eigene Adresse als Serveradresse.
- **Server zuerst aktualisieren:** Ein Server ohne diesen Beweis bekommt von unterwegs keine Anmeldung mehr; die App sagt dann «Server zu alt für den Wechsel nach unterwegs – Bobcine auf dem Server aktualisieren». Windows braucht dafür einmal eine Anmeldung zu Hause.

### Dritte Durchsicht

- **Unterwegs nicht aussperrbar:** Wer die Adresse von aussen mit Anfragen flutet, sperrt die Apps nicht mehr aus. Bisher genügten 600 Anfragen je Minute, und kein Gerät bekam mehr seinen Beweis – der Wechsel nach unterwegs ging dann für alle nicht. Bekannte Geräte kommen jetzt trotzdem durch.
- **Windows nach dem Abmelden von aussen:** Wer sich in Bobcine für Windows unter der Adresse von aussen abmeldete, sah danach unterwegs bis zum nächsten Mal zu Hause nur «Unter der Adresse für unterwegs antwortet ein anderer Server». Jetzt gilt weiter die Anmeldung von zu Hause.
- **Namen auf .box:** Nur noch Namen unter fritz.box gelten als Heimnetz, nicht mehr alles auf .box – .box ist eine öffentliche Endung, die jeder kaufen kann. Wer Bobcine unter einem anderen Namen auf .box erreicht, trägt ihn in BOBCINE_HOSTS oder als eigene Adresse ein.
- **/health und öffentliche IP-Adressen:** Auch eine fremde Seite unter einer öffentlichen IP-Adresse kann /health nicht mehr lesen, ausser die Adresse ist eingetragen.
- **TestFlight-Stand:** Ist eine Version nur auf einer Plattform noch die neueste, bleibt sie dort stehen und läuft auf den anderen ab – vorher brach «ablaufen» dann ganz ab.
- **Fremdes WLAN mit derselben Heimadresse:** Hat dein Server unter der Adresse zu Hause einmal bewiesen, dass er deine Anmeldung kennt, verlangen die Apps diesen Beweis dort nach jedem Start und Netzwechsel, bevor sie die Anmeldung schicken. Bisher genügte die Kennung des Servers – die ist aber öffentlich: Ein Gerät in einem fremden WLAN unter derselben Adresse (etwa 192.168.1.10) konnte sie kopieren und bekam die Anmeldung; unter Windows hätte seine Seite sie sogar aus dem Speicher der Web-App lesen können. Jetzt sagen die Apps «Unter der Heimadresse antwortet ein Gerät, das sich nicht als dein Server ausweisen kann – Anmeldung nicht gesendet» und schicken nichts, auch keine Bilder oder Listen nebenher und kein Abmelden beim Entfernen; mit eigener Adresse von aussen geht es dort weiter. Server hinter einer Docker-Bridge erbringen den Beweis zu Hause nie und bleiben wie bisher. Wer seinen Server anders einrichtet und danach diese Meldung sieht, entfernt ihn in der App und fügt ihn neu hinzu. Gilt für Handy, Fernseher, iPhone, iPad, Mac, Apple TV und Windows.
- **Android: anderer Server unter der Heimadresse:** Meldet sich unter der Adresse zu Hause ein anderer Bobcine-Server (andere Kennung), bekommt er die Anmeldung nicht mehr; die App zeigt seine Profilwahl – wie auf Apple. Nach dem Anmelden dort gilt er als der Server unter dieser Adresse.
- **Beweis zu Hause, Nachbesserung:** Die Meldung nennt jetzt auch den häufigsten harmlosen Grund – dieses Gerät wurde anderswo abgemeldet (etwa nach einer PIN-Änderung) – und sagt, dass Entfernen und neu Hinzufügen nur zu Hause im eigenen WLAN richtig ist. Windows: Ein gebremster oder kurz gestörter Server (zu viele Anfragen, Fehler 5xx) gilt beim Beweis als «nicht erreichbar» statt als fremdes Gerät; und der Start wartet nicht mehr auf den Server, solange der Beweis dort noch nicht gelernt ist (bisher stand das Fenster unterwegs ohne Adresse von aussen einige Sekunden still) – gelernt wird er beim Anmelden der Web-App.

## [0.1.69](https://github.com/ada462790-beep/Bobcine/releases/tag/v0.1.69) – 2026-12-24

### Server: eigene Adresse von aussen

- **Eigene Adresse in der Verwaltung:** Wer Bobcine über einen eigenen Namen erreicht (DDNS wie `name.synology.me`, eigene Domain hinter einem Reverse-Proxy, Tailscale), trägt ihn unter *Verwaltung › Von aussen erreichbar* ein. Bobcine nimmt den Namen dann an – wie mit `BOBCINE_HOSTS`, nur ohne die `docker-compose.yml` anzufassen. Ändern darf nur der Besitzer, mit dem Code noch einmal. Die Adresse wird streng geprüft (Name oder IP, wahlweise Port und https://, kein Pfad, kein Benutzername).
- **Bobcine erkennt den Weg:** «Von aussen erreichbar» zeigt jetzt alle Wege – den Vermittler und die eigene Adresse samt den Namen aus `BOBCINE_HOSTS` – mit Stand: eingetragen, oder wann zuletzt eine Anfrage von aussen ankam. Bisher stand dort mit einem funktionierenden Reverse-Proxy trotzdem «Fernzugriff nicht eingerichtet».
- **Deutliche Warnungen:** Kommen Anfragen ohne `X-Forwarded-For` von aussen an (Portfreigabe statt Proxy) oder ist die Adresse `http://`, sagt die Verwaltung das deutlich – unverschlüsselt gingen PIN und Passwort durchs Internet.
- **«Testen»:** Ein Knopf fragt die Adresse direkt aus dem Browser ab. Klappt es im Heimnetz nicht, liegt es oft am Router – dann vom Handy ohne WLAN prüfen.
- **Einladungen für unterwegs:** Eine neue Einladung bietet den Link über die eigene Adresse an, darunter den fürs Heimnetz. Geräte, die sich zu Hause anmelden, erfahren die Adresse für unterwegs gleich mit.
- **Zu Hause bleibt zu Hause:** Eine Anfrage über den eigenen Namen gilt nie als «zu Hause», nur weil der Name bekannt ist. Die Regeln für unterwegs bleiben genau so streng wie bisher.

### Apps: unterwegs von selbst über die eigene Adresse

- **Zu Hause zuerst, sonst von aussen:** Hat der Besitzer eine eigene Adresse von aussen eingetragen, merken sich die Apps fürs iPhone, iPad, den Mac, Apple TV, Android, Android TV und Windows sie beim nächsten Verbinden zu Hause. Antwortet das Heimnetz nicht (nach 2–3 Sekunden), verbinden sie sich über die Adresse von aussen – ohne neue Anmeldung (Windows: die Web-App fragt unter der neuen Adresse einmal nach der Anmeldung).
- **Nach einem Netzwechsel wieder übers Heimnetz:** Wechselt das Handy zwischen WLAN und mobilen Daten, versucht die App zuerst wieder das Heimnetz. Windows prüft das bei jedem Start.
- **Sicher von unterwegs:** Unter der Adresse von aussen gilt das gewöhnliche Zertifikat (Let's Encrypt) – der festgenagelte Fingerabdruck des Vermittlers gilt dort nie. Die Anmeldung geht erst dorthin, wenn sich unter der Adresse derselbe Server meldet; antwortet ein anderer, sagt die App das und schickt nichts.
- **Beide Adressen im Blick:** Die Serverliste zeigt «Zu Hause: …» und «Unterwegs: …» und über welche die App gerade verbunden ist.

## [0.1.68](https://github.com/ada462790-beep/Bobcine/releases/tag/v0.1.68) – 2026-12-24

### Windows-App: dichter gegen Fremdes

- **Updates nur noch über https:** Die App lädt Prüfsummen, Unterschrift und Installer eines Updates nur noch über verschlüsselte Verbindungen und folgt keiner Weiterleitung auf eine unverschlüsselte.
- **Alte Update-Installer räumen sich weg:** Nach einem Update bleiben die Installer früherer Fassungen nicht mehr im Ordner der App liegen (je bis 200 MB).
- **Keine unnötigen Fragen mehr:** Will eine Seite im Fenster den Standort, Mitteilungen, die Zwischenablage, Dateien oder Ähnliches, lehnt die App das gleich ab – die Web-App braucht nichts davon. Mikrofon und Kamera lehnte sie schon bisher ab.
- **Programmbibliotheken nur aus dem Programmordner und Windows:** Die App lädt keine DLL mehr aus dem Arbeitsordner oder aus Ordnern im PATH.

### Server: Sicherheit

- **Protokoll ohne erfundene Zeilen:** Enthält ein Name (Gruppe, Bibliothek, Datei) einen Zeilenumbruch oder andere Steuerzeichen, schreibt Bobcine ihn ins Protokoll jetzt als eine Zeile. Vorher hätte so ein Name im heruntergeladenen Protokoll eine zusätzliche, erfundene Zeile vortäuschen können.
- **Docker etwas dichter:** Die mitgelieferten Vorlagen `docker-compose.yml` und `docker-compose.helfer.yml` setzen `no-new-privileges`: Kein Prozess im Container kann sich später mehr Rechte holen. Der Vermittler (`docker-compose.relay.yml`) läuft zusätzlich mit schreibgeschütztem Dateisystem und ohne Sonderrechte. Bestehende Installationen laufen unverändert weiter; wer will, übernimmt die Zeilen in die eigene Datei.
- **Synology-Paket:** DSM bietet die Ports 8097 und 8920 nicht mehr zur Freigabe im Router an. Für unterwegs gibt es den Vermittler.
- **Umwandlungs-Helfer unter Windows:** Der Schlüssel, mit dem sich der Helfer beim Server anmeldet, steht nicht mehr im Klartext in helfer.json, sondern ist mit Windows (DPAPI) an dein Konto gebunden. Bestehende Helfer stellen beim nächsten Start von selbst um. Wer helfer.json auf einen anderen PC kopiert, muss den Helfer dort neu koppeln.
- **Helfer prüft Aufträge:** Der Helfer nimmt vom Server nur Spurpläne an, die er kennt. Unbekannte Angaben führen zu einer Fehlermeldung statt an FFmpeg weiterzugehen.
- **Helfer liest nur Mediendateien:** Die Quelle eines Auftrags öffnet der Server wie beim Abspielen – ein Verweis, der nachträglich in den Datenordner zeigt, liefert nichts aus.
- **OMDb-Schlüssel nicht mehr in Fehlermeldungen:** Ist OMDb nicht erreichbar, nennt die Meldung (und damit das Protokoll) die Adresse samt Schlüssel nicht mehr.
- **Medienschlüssel begrenzt:** Ein Gerät hält höchstens 64 Medienschlüssel gleichzeitig; vorher konnte ein angemeldetes Gerät mit vielen Abfragen den Speicher des Servers füllen.

### Android-Apps

- **Server mit eigenem Zertifikat:** Wer sich von unterwegs mit dem Fingerabdruck verbindet, sieht jetzt auch Poster und Bilder und kann Filme abspielen – am Handy und am Fernseher. Bisher klappte nur die Anmeldung.
- **Anruf oder Kopfhörer:** Kommt ein Anruf oder spielt eine andere App, hält der Film an. Zieht man die Kopfhörer ab, hält er ebenfalls an, statt laut weiterzuspielen.
- **Kein Bildschirmschoner mitten im Film:** Am Fernseher springt während der Wiedergabe der Bildschirmschoner nicht mehr an (auf Fire TV kam er nach fünf Minuten und hielt den Film an).
- **Besser lesbar:** Hinweise und Nebentexte sind etwas heller und erreichen jetzt den empfohlenen Kontrast, wie im Browser.
- **Fehlende Folgen wünschen am Fernseher:** Während der Wunsch unterwegs ist, steht «Wünschen …». Danach bleibt der Fokus auf dem Stand («Gewünscht», «Schon alles gewünscht»), statt im Leeren zu landen.
- **Raster wie aus einem Guss:** In Filme, Serien, Merkliste, Favoriten, Filmreihen und auf Personenseiten füllen die Poster ihre Spalte. Vorher blieb rechts neben jedem Poster ein Streifen frei, und die Abstände waren ungleich.
- **«Wer schaut?»:** Die Profile stehen mittig unter der Überschrift, lange Namen enden mit «…».
- **Tastatur bei der Anmeldung:** PIN und Passwort tippt man in ein echtes Passwortfeld, die Tastatur merkt sie sich nicht mehr und schlägt sie nicht später vor. Adressen und Codes werden nicht mehr automatisch «korrigiert». Am Handy meldet die Eingabetaste gleich an.
- **Fernseher: Titelseite und Startseite ganz zu sehen:** Beim Öffnen eines Films rutschten Titel und Wertungen oben aus dem Bild, auf der Startseite verschwand der Schriftzug halb unter der Leiste. Jetzt scrollt die Seite nur noch, wenn das gewählte Element wirklich verdeckt ist.
- **Fernseher: sauberer Fokus:** Hinter runden Knöpfen, Profilen und Karten sass beim Fokus ein graues Rechteck. Es ist weg; das gewählte Profil ist jetzt hell hinterlegt.
- **Fernseher: «Mit Code anmelden»:** Die Überschrift stand mit ihren zwei Zeilen ineinander, und «Server wechseln» war zu einer leeren Pille gequetscht. Grosse Titel, die umbrechen, haben jetzt überall genug Zeilenabstand (auch am Handy).
- **Handy: Titelseite beim Scrollen:** Hinter Uhr und Akku liegt ein dunkler Streifen, sobald Text darunter durchläuft – der Text schien vorher durch.
- **Handy: Wiedergabe quer:** Das Bild steht in der Mitte, und die Zeitleiste reicht nicht mehr bis an den Rand, auch wenn die Kamera-Aussparung auf einer Seite liegt.
- **Handy: Profil:** «Neuigkeiten» steht gleich oben statt scheinbar unter «Profil schützen». Schalter sind weiss statt violett.
- **Schriftzug ganz:** Der Schriftzug eines Vorschlags auf der Startseite wird nicht mehr oben abgeschnitten (Handy und Fernseher).
- **Einladungslinks:** Ein Link füllt nur noch etwas ins Feld, das wie ein Einladungscode aussieht (wie in den Apple-Apps). Ein seltsamer Link lässt die App nicht mehr abstürzen.
- **Handy: Bild im Bild ab Android 12:** Wischt man während des Films nach Hause, geht das kleine Fenster mit dem Übergang des Systems auf, statt erst danach.
- **App-Fassung:** Unter «Über Bobcine» steht neben der Fassung des Servers jetzt auch die der App (Handy und Fernseher).
- **Fernseher: Folgenleiste springt nicht mehr:** Geht man in die Folgen, wuchs die Leiste um die Inhaltsangabe, und alles darunter sprang. Der Platz ist jetzt immer da.
- **Fernseher: Startseite ruhiger:** Der Kopf der Startseite bleibt gleich hoch, wenn man durch die Reihen geht – vorher rückte alles nach oben, und die Überschrift der ersten Reihe verschwand unter der Leiste. Die gewählte erste Folge einer Staffel wird nicht mehr links abgeschnitten.

### Apps für iPhone, iPad, Mac und Apple TV

- **Server mit eigenem Zertifikat:** Wer sich von unterwegs mit dem Fingerabdruck verbindet, sieht jetzt auch Poster und Bilder, kann Filme abspielen und herunterladen. Bisher klappte nur die Anmeldung. Geprüft wird dabei genau das Zertifikat mit diesem Fingerabdruck.
- **Apple TV: Titel im Player:** Wischt man im Player nach unten, stehen dort Titel, Serie und Folge, Inhalt und Bild – ebenso in «Jetzt läuft» im Kontrollzentrum und in der Fernbedienung auf dem iPhone.
- **Apple TV: scharfes Bild ganz oben:** Das Bobcine-Bild in der obersten Reihe (Top Shelf) gibt es jetzt in voller 4K-Auflösung.
- **Fehlende Folgen wünschen:** Während der Wunsch unterwegs ist, dreht sich ein Rad (iPhone, iPad, Mac) bzw. steht «Wird gewünscht …» (Apple TV).
- **Fehler beim Neuladen:** Schlägt das Neuladen einer Titelseite fehl, bleibt die Seite stehen, und der Fehler kommt als Hinweis – statt mitten über dem Inhalt. Wer eine Seite verlässt, während sie noch lädt, sieht keine Fehlermeldung mehr.
- **App-Fassung:** Unter «Über Bobcine» steht neben der Fassung des Servers jetzt auch die der App (mit Build-Nummer).
- **Einladungslinks:** Ein Link füllt nur noch etwas ins Feld, das wie ein Einladungscode aussieht.
- **Besser lesbar:** Nebentexte (Jahr und Wertung unter den Postern, Hinweise) sind heller und erreichen den empfohlenen Kontrast, wie im Browser und auf Android. In «Ich» bricht «Über Bobcine» nicht mehr in zwei Zeilen um.
- **Erstes Verbinden im Heimnetz:** Fragt iPhone, iPad oder Mac, ob Bobcine ins lokale Netzwerk darf, wartet die App die Antwort ab, statt gleich «nicht erreichbar» zu melden. Wurde es abgelehnt, sagt die Meldung, wo man es erlaubt.
- **Anmeldung auf kleinen Bildschirmen:** Die Schritte bis zum Profil lassen sich scrollen, wenn sie nicht passen (kleines iPhone mit Tastatur, quer, grosse Schrift). Beim Einrichten darf der Schlüsselbund ein starkes Passwort vorschlagen.

### Web-App: Feinschliff

- **Bewertung in einer Zeile:** Die zehn Sterne unter «Deine Bewertung» stehen jetzt immer in einer Zeile. Am Laptop und am Handy rutschten der neunte und zehnte Stern bisher allein in eine zweite Zeile.
- **Lange Titel auf der Startseite:** Ein langer Titel im grossen Bild oben ist jetzt kleiner und höchstens drei Zeilen lang, wie auf der Titelseite. Am Handy füllte er bisher bis zu sechs Zeilen.
- **Kopieren sagt, was kopiert wurde:** Nach dem Kopieren eines Pfads, eines Einladungslinks oder der Server-Kennung stand bisher immer «Fingerabdruck kopiert». Die Server-Kennung unter «Bobcine Plus» kopiert jetzt ein Symbol, damit «Server-Kennung» nicht mehr umbricht.
- **Leere Startseite wie die anderen leeren Seiten:** Mit Symbol, Satz und Knopf in der Mitte.
- **Protokoll:** «Herunterladen» ist jetzt ein Knopf mit Symbol am rechten Rand und sieht nicht mehr aus wie ein weiterer Filter.
- **Wünsche am Handy:** Stand, «IMDb» und «Löschen» stehen in einer Zeile unter dem Titel; die Karte ist nur noch halb so hoch. In der Verwaltung ist «Löschen» so hoch wie «Annehmen» und «Ablehnen».
- **Fehlende Folgen wünschen** sieht jetzt aus wie die Knöpfe daneben.
- Auf der Seite «Die Verwaltung gibt es am Computer» steht jetzt auch die App für Windows.
- **Besser lesbar und bedienbar:** Fehlende Folgen und blaue Verweise in Fenstern («Zu Sammlung hinzufügen») erreichen jetzt den empfohlenen Kontrast, auch in der hellen Darstellung. Poster und Besetzung tragen für Bildschirmleser und Sprachsteuerung denselben Namen, den man sieht; der Tempo-Knopf im Player heisst «Wiedergabetempo: 1×». In Auswahllisten (etwa beim Zuordnen zu einer Sammlung) zeigt ein Rahmen, wo die Tastatur steht. Die PIN-Seite trägt den Namen des Profils als Überschrift und im Tab.
- **Meldungen am Handy in einer Zeile:** Kurze Meldungen wie «Zu den Favoriten hinzugefügt» brachen am Handy in zwei Zeilen um, weil sie höchstens halb so breit wie der Bildschirm sein durften. Dasselbe galt für Fehlermeldungen im Player.
- **«Neu» nur, wo es etwas sagt:** Wie schon auf der Startseite fällt die Plakette «Neu» jetzt auch in Merkliste, Favoriten, Suche, auf Personenseiten, in Filmreihen und bei «Ähnliche Titel» weg, wenn ohnehin mehr als ein Drittel neu ist.
- Leere Seiten sagen nicht mehr «Noch keine Listen» und darunter noch einmal «Noch keine.»; ihre Überschriften enden ohne Punkt.
- **Tastatur und Handy:** Die Pfeile neben den Reihen der Startseite sind nur noch für die Maus da; mit Tab landete man sonst auf unsichtbaren Pfeilen. Am Handy fängt eine Meldung oben keinen Tipp auf den Zurück-Knopf darunter mehr ab.
- Unter «Updates» steht vor der ersten Prüfung «noch nie geprüft» statt «zuletzt geprüft –».

### Konto

- **Konto selbst löschen:** Unter «Ich» lässt sich das eigene Konto jetzt löschen (Abschnitt «Konto») – im Browser, auf iPhone, iPad, Mac, Apple TV und Android. Zur Bestätigung braucht es die PIN oder das Passwort, ein Profil ohne Schutz tippt «LÖSCHEN». Verlauf, Merkliste, Favoriten, Bewertungen, eigene Listen, Profilbild und alle Anmeldungen gehen mit; ein Wunsch, dem sich jemand angeschlossen hat, bleibt für diese Person stehen. Der Besitzer und Kinderprofile sehen den Punkt ausgegraut, mit dem Grund darunter.

## [0.1.67](https://github.com/ada462790-beep/Bobcine/releases/tag/v0.1.67) – 2026-12-21

### Fehlende Folgen wünschen

- **Eine fehlende Folge wünschen:** Fehlt in einer Staffel eine Folge (etwa Folge 6 von «9-1-1: Lone Star»), steht in ihrer Zeile statt «Ansehen» jetzt «Wünschen». Danach zeigt sie «Gewünscht» und später den Stand des Wunschs. Ist die Folge da, erfüllt sich der Wunsch von selbst. In der Wunschliste heisst er zum Beispiel «9-1-1: Lone Star – S03E06».
- **Alle fehlenden Folgen auf einmal:** Neben «Staffel als gesehen markieren» gibt es «Fehlende Folgen wünschen». Der Knopf wünscht jede schon ausgestrahlte Staffel, die ganz fehlt, und jede fehlende Folge in den vorhandenen Staffeln. Was du schon gewünscht hast, bleibt, wie es ist. Danach steht da, wie viel gewünscht wurde.
- Ist schon die ganze Staffel gewünscht, gelten ihre Folgen als gewünscht. Wünscht jemand anders dieselbe Folge, schliesst er sich deinem Wunsch an, wie bei Filmen.
- Das geht im Browser, in den Android-Apps (Handy und Fernseher) und in den Apps für iPhone, iPad, Mac und Apple TV. Am Fernseher wünscht OK auf der Karte der fehlenden Folge sie.

### Jeden Morgen aufgeräumt

- **Erfüllte Wünsche verschwinden von selbst:** Beim geplanten Durchlauf in der Nacht (Vorgabe 4 Uhr) räumt Bobcine erfüllte Wünsche weg. Ein erfüllter Wunsch bleibt bis zum nächsten nächtlichen Durchlauf sichtbar, mit «Dein Wunsch ist da» in den Neuigkeiten. Abgelehnte Wünsche bleiben stehen, damit man die Absage lesen kann.
- **Neuigkeiten beginnen jeden Tag von vorn:** Die Neuigkeiten zeigen, was seit dem letzten nächtlichen Durchlauf dazugekommen ist. Was der Durchlauf um 4 Uhr bringt, steht also einen Tag lang da. Meldungen des Servers bleiben, bis sie erledigt sind.
- **Protokoll herunterladen:** In der Verwaltung unter «Protokoll» speichert «Herunterladen» das Protokoll als Textdatei (eine Zeile je Eintrag: Zeit, Stufe, Bereich, Text), mit dem gewählten Filter. Das Protokoll selbst leert sich nicht; Einträge fallen wie bisher nach 14 Tagen weg.

### Nur noch unter dem Namen bobcine

- **Neue Versionen erscheinen nur noch als bobcine:** das Abbild `ghcr.io/ada462790-beep/bobcine`, der Vermittler `bobcine-relay` und unter Windows `Bobcine-Setup`. Wer noch `bobine` oder `lumen-media` bezieht, ändert die Zeile mit dem Abbild auf `ghcr.io/ada462790-beep/bobcine`. Die alten Namen bleiben auf v0.1.66 stehen.

## [0.1.66](https://github.com/ada462790-beep/Bobcine/releases/tag/v0.1.66) – 2026-12-21

### Fehlende Filme wieder da

- **Ein Film, der an einem fremden Titel hing, wird wieder ein eigener Film:** Bobcine erkannte zwar, dass eine Datei nicht zum Film passte, an dem sie hing (etwa «Tron Ares (2025)» an «Timeline»), hängte sie aber beim Abtrennen über ihren eigenen Ordner gleich wieder dort an. Der Film fehlte darum in der Mediathek, obwohl die Datei da war. Beim nächsten Durchlauf bekommt er seinen eigenen Eintrag.

## [0.1.65](https://github.com/ada462790-beep/Bobcine/releases/tag/v0.1.65) – 2026-12-20

### Ruhigere Nächte für die NAS

- **Kein Nachladen der Datenbank im Minutentakt mehr:** Liest auf der NAS etwas anderes Gigabytes (etwa eine Sicherung oder die Datenträgerprüfung), wird die Datenbank aus dem Arbeitsspeicher verdrängt. Bobcine lud sie dann bei fast jeder Anfrage am Stück zurück (5 bis 20 Sekunden), die ganze Nacht, angestossen von den Anfragen des Umwandlungs-Helfers. Jetzt lädt Bobcine höchstens alle 15 Minuten nach und meldet im Protokoll einmal, dass der Arbeitsspeicher knapp ist.
- **Helfer und Gesundheitsprüfung wecken nichts mehr:** Die Anfrage «Gibt es Arbeit?» des Umwandlungs-Helfers und die Gesundheitsprüfung von Docker laden die Datenbank nicht mehr nach und warten nicht darauf.
- **Ältere Dateiformate und Neu kodieren öffnen schneller:** Die Listen prüften jede Datei einzeln auf der Platte (über 20 Sekunden bei schlafenden Platten). Jetzt genügt der Name; gründlich geprüft wird beim Umwandeln.
- **Weniger Lärm im Protokoll:** Filmübertragungen zum Helfer und zurück stehen nicht mehr als «Langsame Anfrage» darin.

## [0.1.64](https://github.com/ada462790-beep/Bobcine/releases/tag/v0.1.64) – 2026-12-17

### Wieder schnell, auch nach Hintergrundarbeit

- **Startseite, Wünsche und Verwaltung brauchten wieder 10 bis 20 Sekunden:** Liest die NAS im Hintergrund Gigabytes (VOB in MKV umpacken, Neu kodieren, der nächtliche Durchlauf), schiebt sie die Datenbank aus dem Arbeitsspeicher. Bobcine lud sie bisher nur nach 30 Minuten ganz ohne Anfrage am Stück zurück — dazwischen las jede Seite ihre Teile einzeln von der Platte. Jetzt schaut Bobcine bei Anfragen höchstens einmal pro Minute nach, wie viel der Datenbank noch im Speicher liegt, ohne die Platte zu lesen. Fehlt ein guter Teil, lädt Bobcine sie am Stück zurück (ein, zwei Sekunden) und die Anfrage wartet so lange. Läuft Hintergrundarbeit, holt Bobcine die Datenbank gleich nach, weil die Platten dann ohnehin laufen. Im Leerlauf dürfen sie weiter schlafen.
- **VOB-Dateien, deren automatisches Umpacken scheitert, bleiben draussen, auch nach einem Neustart:** Bisher merkte sich Bobcine das nur bis zum nächsten Start. Nach jedem Update las die NAS darum dieselben Dutzend VOBs nachts wieder stundenlang ganz durch. Wird die Datei ersetzt, kommt sie wieder dran. Von Hand (Aufräumen › Ältere Dateiformate) geht es weiterhin.

## [0.1.63](https://github.com/ada462790-beep/Bobcine/releases/tag/v0.1.63) – 2026-12-15

### Umwandlungs-Helfer: Korrekturen und klarere Anzeige

- **Fertig umgewandelte Filme kamen nicht an:** Der Helfer verwarf das Ergebnis bei langen Filmen in seiner eigenen Prüfung («die Datei endet bei …» bzw. «Laufzeit … statt …»). Ursache war die Prüfung, nicht der Film: Nach dem Springen ans Dateiende lieferte FFmpeg manchmal keine Pakete, und die Laufzeit im Kopf alter AVI stimmt oft nicht. Jetzt liest die Prüfung im Zweifel die ganze Datei und vergleicht mit dem echten Ende der Quelle.
- **Grafikkarten der GTX-10er-Reihe (z. B. 1080 Ti) werden erkannt:** Die Windows-App bringt FFmpeg 8.1 mit (NVENC für Treiber ab 570) statt 9.1 (verlangte Treiber 610, den es für diese Karten nicht gibt).
- **Grund statt Rätsel:** Kann eine Grafikkarte nicht kodieren, steht in der App und in der Verwaltung, warum (etwa «Grafiktreiber zu alt»). Gescheiterte Versuche zeigen ihren Grund in der Warteschlange; im Protokoll steht er nicht mehr abgeschnitten.
- **Verwaltung › Neu kodieren:** Oben steht «Jetzt»: welcher Film gerade auf welchem PC gerechnet wird (mit Fortschritt), oder warum nichts passiert. Jede Datei hat einen eigenen Knopf «Neu kodieren». Einstellungen gelten sofort. Die Automatik reiht beim Einschalten gleich ein und sagt, wie viele. Darf Bobcine nicht in die Medienordner schreiben, steht das oben.
- **Windows-App:** Der Helfer zeigt den Film, an dem er rechnet, was zuletzt fertig wurde und warum er gerade nichts tut. Neu im Systemmenü (Alt+Leertaste): «Umwandlungs-Helfer …».
- **Umpacken in MKV:** Bei langen VOB-Filmen fiel die Prüfung schon bei gut einer Sekunde Unterschied durch; jetzt gilt 0,05 % der Laufzeit (mindestens 1 s).

## [0.1.62](https://github.com/ada462790-beep/Bobcine/releases/tag/v0.1.62) – 2026-12-15

- Rundgang Player: Interstellar und Dark notfalls über die Suche (am iPad nach dem iPhone-Lauf)
- Player: Verläufe nur so hoch, wie Platz ist — im Querformat rutschte die untere Leiste hinaus
- Rundgang: Player als eigener Test in frischem Start, längere Wartezeiten im Test
- iPhone/iPad: eigene Player-Steuerung statt AVPlayerViewController
- Rundgang: „Der Pate“ durch Hinunterscrollen finden; Zurück vor der Wiedergabe nur am iPhone
- Rundgang: „Der Pate“ über die Buchstabenleiste, Wiedergabe erst nach dem Zurück an den Anfang der Startseite
- Testbibliothek: Hintergründe ohne Titel in der Mitte, freigestellte Schriftzüge (logo.png) für vier Filme; Rundgang: vor „Der Pate“ an den Anfang des Rasters
- Ich: Zähler der Neuigkeiten nur einmal; Filmreihen: Suchfeld fest oben; Rundgang: Besetzung vor dem Tippen in die Mitte
- Bewertungen-Abschnitt: Kopf vor Fuss; Kinderprofile: Band, wenn die Bildschirmzeit aufgebraucht ist
- Titelseite: Freigabe und ausgeschriebene Sprachen bei den Abzeichen, Links, „Noch nicht bewertet“; Bewertungen unter Privatsphäre wie im Browser; Test korrigiert
- iPhone/iPad auf Stand der Web-App: Weiterschauen als Poster, Titelseite mit Schriftzug und runden Aktionen, Einstellungen in Bereichen, Bewertungen abgleichen

## [0.1.61](https://github.com/ada462790-beep/Bobcine/releases/tag/v0.1.61) – 2026-12-15

### Neu kodieren mit dem Umwandlungs-Helfer

**Neu kodieren:** Filme mit alten Bildformaten (DivX/XviD, MPEG-2, WMV …) lassen sich nach HEVC oder H.264 in MKV umwandeln – auf einem zweiten Rechner (Umwandlungs-Helfer in der Windows-App oder als Docker-Container) oder nachts auf dem Server selbst. Zu finden unter Verwaltung › Neu kodieren.

- Der Helfer erkennt die Grafikkarte selbst (NVIDIA, Intel, AMD, sonst rechnet der Prozessor).
- Das Original kommt 14 Tage in einen Papierkorb (`.bobcine-papierkorb` im selben Ordner) oder bleibt als zweite Fassung erhalten.
- Gesehen-Status, Bewertungen und Listen bleiben erhalten.
- Während in der Windows-App etwas läuft, pausiert der Helfer dort.
- Helfer als Docker-Container: Vorlage `docker-compose.helfer.yml` hängt an dieser Veröffentlichung.
- **Hinweis:** Wer eine NVIDIA-Karte hat, nimmt besser den Helfer in der Windows-App. Im Docker-Abbild (Alpine) geht NVENC wahrscheinlich nicht.
- Teil von Bobcine Plus. Solange es keine Bezahlstufen gibt, ist die Funktion für alle frei.

**Wichtig – Datenbank:** Mit dieser Fassung steigt die Datenbank auf Schema-Stand 24. Eine ältere Bobcine-Fassung startet danach nicht mehr mit dieser Datenbank. Zurück geht es nur mit einer Sicherung von vor dem Update (Bobcine legt beim Umbau selbst eine an; Verwaltung › Sicherung).

Der Quelltext des FFmpeg, das der Helfer unter Windows mitbringt (GPL), hängt als `bobcine-v0.1.61-ffmpeg-windows-quellen.tar.teil00`, `.teil01` … (zusammenfügen mit `cat`) an der Veröffentlichung.

## [0.1.60](https://github.com/ada462790-beep/Bobcine/releases/tag/v0.1.60) – 2026-12-14

- Doku: Bewertungen 1 bis 10, Abgleich mit TMDb und Trakt, IMDb-Import
- Android und Apple: Bewertung 1 bis 10
- Web: Bewertung 1 bis 10, Ich › Bewertungen (IMDb, TMDb, Trakt), Trakt-App in der Verwaltung
- Bewertungen 1 bis 10, Abgleich mit TMDb und Trakt, IMDb-Import (Server, Issue #10)
- Personenseite: weitere Filme und Serien laut TMDb, fehlende wünschen (Issue #9)
- Synology-Paket (SPK) für DSM 7.2 — Bobcine ohne Docker im Paket-Zentrum (#1)
- Abbilder: :latest direkt vor dem Schieben neu prüfen — ein Neustart fehlgeschlagener Jobs einer alten Fassung schob sonst :latest zurück
- wsl-einrichten.sh: zip mitinstallieren, swiftly-Hinweis bricht nicht mehr ab
- Test Besitzer-Ansicht: Zufallskennungen nicht auf Lecks prüfen
- iPhone-App ohne Mac bauen: xtool unter Windows (WSL) und Linux

## [0.1.59](https://github.com/ada462790-beep/Bobcine/releases/tag/v0.1.59) – 2026-12-11

- Android: AGP 9.5.3, Gradle 9.6.1, Kotlin 2.5.0, Compose BOM 2026.12, Cast 23, WorkManager 2.12 (Dependabot #8); eingebautes Kotlin, compileSdk 37.2
- Rauchtest: Untertitel-Datei über docker exec -i schreiben; Drittsoftware-Liste auf Alpine 3.25 (FFmpeg 9.1, x265 4.2, 7-Zip 26.06, oneVPL)
- Alpine 3.25 (FFmpeg 9.1): Abbild-Prüfung in der CI mit seinem eigenen FFmpeg und Rauchtest; GPL-Quellen folgen der Alpine-Fassung des Abbilds

## [0.1.58](https://github.com/ada462790-beep/Bobcine/releases/tag/v0.1.58) – 2026-12-11

- Go 1.27.5 (sechs Sicherheits-Fixes in net/http, encoding/json, mime/multipart); Swift-Fix
- Apps mit Weiterschauen ausblenden und Vorschlag oben; doppelte Serien vorschlagen
- Bauteil-Liste: go-sqlite3 1.14.53 (SQLite 3.54.1), x/sys 0.51.0
- Abgleich: Titel mit Untertitel bei passendem Jahr sicher, keine Artikel zusammenschreiben
- Bump the actions group across 1 directory with 11 updates
- Bump the go group across 2 directories with 2 updates
- Seitenleiste: Bobcine-Zeichen neben dem Namen, Klick zur Startseite

## [0.1.57](https://github.com/ada462790-beep/Bobcine/releases/tag/v0.1.57) – 2026-12-10

- Nicht erkannt: mehr Titel automatisch; Serien mit Film-Angaben; Seite lädt nach Updates neu
- Lizenzkopf in fünf neuen Testdateien
- Sicherheitsprüfung, zweite Runde: Funde behoben
- Besetzung: Hauptrollen und Fotos von TMDb, auch wenn NFO-Werte vorgehen

## [0.1.56](https://github.com/ada462790-beep/Bobcine/releases/tag/v0.1.56) – 2026-12-10

- Server: Funde der Prüfung behoben (Datenverlust, Platten, Rechte, Rennen)
- Verwaltung: Funde der Prüfung behoben, Treffer und Verschobenes besser erkannt
- Ohne Treffer: „So behalten“ für Titel, die TMDb nicht kennt
- Startseite: oben ein Vorschlag statt der laufenden Folge

## [0.1.55](https://github.com/ada462790-beep/Bobcine/releases/tag/v0.1.55) – 2026-12-09

- Fehlende Dateien: gleicher Film als zweiter Eintrag, Film→Folge, leere alte Ordner

## [0.1.54](https://github.com/ada462790-beep/Bobcine/releases/tag/v0.1.54) – 2026-12-09

- Fehlende Dateien: umbenannt und verschoben in einem; Ordner ganz weg

## [0.1.53](https://github.com/ada462790-beep/Bobcine/releases/tag/v0.1.53) – 2026-12-09

- Fehlende Dateien: verschobene Dateien erkennen (Ordner umbenannt)

## [0.1.52](https://github.com/ada462790-beep/Bobcine/releases/tag/v0.1.52) – 2026-12-09

- Weiterschauen: Filme und Serien ausblenden
- Fehlende Dateien: umgewandelte Dateien erkennen (AVI fehlt, MKV daneben)

## [0.1.51](https://github.com/ada462790-beep/Bobcine/releases/tag/v0.1.51) – 2026-12-08

- Weiterschauen als Poster; umbenannte Dateien sofort austragen
- Weiterschauen: Folgen zeigen das Bild der Serie, darunter die Folge

## [0.1.50](https://github.com/ada462790-beep/Bobcine/releases/tag/v0.1.50) – 2026-12-08

- Windows-App: zwei Tests mit gofmt aus Go 1.27 neu formatiert (Ausrichtung der Tabellen)
- Sicherheitsprüfung: Go 1.27, Bremse im Protokoll, HSTS unterwegs, Geheimnisse aus der Hilfe, Prüfung in CI

## [0.1.49](https://github.com/ada462790-beep/Bobcine/releases/tag/v0.1.49) – 2026-12-06

- Übernahme aus Emby: kleinere Seiten (100) und grössere Grenzen – Emby schickt je Datei alle Spuren mit, grosse Mediatheken scheiterten mit „unerwartet grosse Antwort“

## [0.1.48](https://github.com/ada462790-beep/Bobcine/releases/tag/v0.1.48) – 2026-12-06

- Antwort-Vorlagen gleich mit 0600 anlegen (kein kurzes Fenster mit 0644)
- Player: „Als Nächstes“ im Abspann wie bei Netflix – kleiner Knopf, der sich füllt, ohne die ganze Leiste

## [0.1.47](https://github.com/ada462790-beep/Bobcine/releases/tag/v0.1.47) – 2026-12-03

- Merge arbeit/fuerdich; Server-Katalog: Meldung zu „endung“
- Startseite: „Für dich" bleibt unter „Weiterschauen", vor den Filmreihen
- Startseite: „Für dich" und „Weil du … geschaut hast"
- Aufräumen: „Alle AVI/VOB/… umwandeln“ – Knöpfe je Format für das Umwandeln in MKV

## [0.1.46](https://github.com/ada462790-beep/Bobcine/releases/tag/v0.1.46) – 2026-12-03

- Morgens schnell: Startseite, Reihen und Listen im Voraus rechnen
- Bilder nach Läufen auf Vorrat verkleinern
- Vorspann-Erkennung: nach drei Fehlschlägen aufgeben, in der Verwaltung zeigen
- Protokoll: überholte Update-Fehler als behoben, Wartung nur nach Läufen
- Nächtlicher Durchlauf ohne Änderung: nichts aktualisiert, kein Stand weiter
- Simulator: continue-on-error für die Rundgänge bleibt (Intel-Mac zu unzuverlässig)
- Simulator: Rundgänge auf iPhone und iPad ohne continue-on-error, Fehlschlag macht den Lauf rot
- Browser-Test Gemeinsam schauen: längere Testfolgen und Nachgleich-Zeit statt Augenblicksbild – keine Wackler mehr
- Mac: Rechteprüfung fürs Entfernen ausdrücklich auf dem Hauptfaden
- Simulator-Rundgang: ohne Übergangsanimationen im Test, Stichproben im Hintergrund
- Android: Lizenzen der Drittsoftware in der App, Teil n von m, maschinell übersetzt
- Web: Teil n von m, Hinweis „maschinell übersetzt“, Einstellungen auf dem Tablet
- Server: reiheTeil und beschreibungMaschinell an der Titelseite
- Doku: Bobcine Plus und Pro in README und DATENSCHUTZ
- Apple: 402 als neutraler Hinweis, Mac-Verwaltung Bobcine Plus (Link per BOBCINE_APP_STORE abschaltbar)
- Android: 402 plus_noetig/pro_noetig als neutraler Hinweis ohne Kauf-Link
- Web und Windows: Abschnitt Bobcine Plus, Abzeichen und Blatt bei 402
- Werkzeug bobcine-lizenz: Schlüsselpaare erzeugen, Lizenzen ausstellen
- Paywall im Server: Lizenzschlüssel, Stufen, 402 (BOBCINE_PAYWALL, Vorgabe aus)
- Webseite bobcine.com: statische Seite auf Deutsch und Englisch
- Mac-Verwaltung: Bibliotheken mit Ordnerwähler des Servers, Einladungen für Kinderprofile und Zurückziehen, Profile entfernen, In MKV umwandeln
- Apple: Seite „Lizenzen der Drittsoftware“ unter Einstellungen › Über
- Titelseite: „Teil n von m“ in der Reihe und Hinweis „maschinell übersetzt“
- Mac: grober Wiedergabe-Zähler als „mindestens n“ wie im Browser
- iPhone: Filmreihe ohne leeres Element in der Navigationsleiste; Simulator-Stichproben finden die App

## [0.1.45](https://github.com/ada462790-beep/Bobcine/releases/tag/v0.1.45) – 2026-12-03

- Apple: fehlende Staffeln und Folgen, Staffeln wünschen
- Android: fehlende Staffeln und Folgen, Staffeln wünschen
- Fehlende Staffeln und Folgen: Server und Web

## [0.1.44](https://github.com/ada462790-beep/Bobcine/releases/tag/v0.1.44) – 2026-12-02

- Windows-App: LGPL-libmpv libmpv-20261202 statt der GPL-Fassung
- Lizenz: CLA als Archiv behalten, Hinweis „einsehbar, aber nicht frei nutzbar“ in README und LICENSE
- Doku: Lizenz, Release-Repository und Datenschutz nach der Umstellung
- Drittsoftware: Lizenz-Audit, libmpv als LGPL-Fassung, Quellen öffentlich
- Über-Seiten: Lizenz und Drittsoftware statt Quelltext-Link
- Updates: aus dem öffentlichen Release-Repository, einstellbar
- Lizenz: Bobcine wird ab v0.1.44 proprietär (EULA statt AGPL)
- Kopfzeilen: eigener Code proprietär statt AGPL

## [0.1.43](https://github.com/ada462790-beep/Bobcine/releases/tag/v0.1.43) – 2026-12-01

- Doku und Wortmarke: Aus Bobine wird Bobcine, Webseite bobcine.com
- Apple: Bobine-Server erkennen, Mac übernimmt die Daten der Bobine-App
- Android: Bobine-Server und bobine://-Einladungen weiter erkennen
- Windows-App: übernimmt Bobine- und Lumen-Installationen
- Server, Docker und Veröffentlichung: Bobine-Installationen laufen unter Bobcine weiter
- Bobine heisst jetzt Bobcine: Namen, Pfade und Module (mechanisch)
- Filmreihen: Filme, die laut TMDb zur Sammlung gehören, stehen in der Reihe, auch ohne eigene Zuordnung

## [0.1.42](https://github.com/ada462790-beep/Bobcine/releases/tag/v0.1.42) – 2026-12-01

- iPhone/iPad: Cast-Benachrichtigung unter ihrem Swift-Namen
- iPhone/iPad: Cast-Benachrichtigung ist schon ein Notification.Name
- Android: compileSdk/targetSdk 36, AGP 8.9.3, versionCode aus dem Versions-Tag
- Android 16: Ränder samt Kamera-Aussparung, Zurück auf dem Fernseher nur über BackHandler
- iPhone/iPad: Spul-Regler der Chromecast-Fernbedienung mit ausdrücklichem onEditingChanged
- Apple TV: Spulen mit Vorschaubild — eigene Leiste für die Siri Remote aus den Trickplay-Blättern
- iPhone/iPad: Chromecast über das Google Cast SDK — erst nach dem Einschalten, wie im Browser und auf Android
- Gemeinsam schauen auf Apple: Folgenwechsel, Filme in Teilen über alle Teile
- Gemeinsam schauen auf Android: Folgenwechsel auf Telefon und Fernseher
- Gemeinsam schauen im Browser: nächste Folge nimmt die Sitzung mit
- Gemeinsam schauen: Sitzung überdauert den Wechsel zur nächsten Folge (Server)
- Mac: Übernahme in die App Sandbox — Einstellungen und Downloads ziehen um, Hinweis bei verlorener Anmeldung

## [0.1.41](https://github.com/ada462790-beep/Bobcine/releases/tag/v0.1.41) – 2026-12-01

- Windows-Update: war ein zweiter Ladevorgang schneller, dessen geprüften Installer nehmen statt zu scheitern
- Windows-Update: eigene Teildatei je Ladevorgang, damit zwei gleichzeitige Downloads sich nicht sperren
- Windows-Test: Hintergrund-Download der ersten App abwarten, bevor die zweite lädt
- Web: Abdunkler im hellen Kopfbild auf dem Tablet ohne harte Kante
- Bewertung: fehlendes „stars" ist ein Fehler, Fehlertext richtig geschrieben
- Verwaltung: Warteschlange der vorbereiteten Downloads, grober Zähler als „mindestens"
- „Standard" bei Fassungen nur, wenn die Verwaltung eine festgelegt hat
- Gemeinsam schauen auf Android und Apple: dieselben Logikfehler behoben
- Gemeinsam schauen im Browser: verlässlicher Abgleich von Stelle, Pause und Spulen
- Chromecast: eigener Schlüssel nur für eine Datei (Web und Android); DATENSCHUTZ: Gemeinsam schauen, vorbereitete Downloads, Medien- und Cast-Schlüssel, genaue Liste der Wiedergaben, ffprobe ohne O_NOATIME
- Web: Design-Prüfung umgesetzt – Kopfbild, Folgenliste, Player am Handy, Raster, Kleinigkeiten
- Web: Fenster als Blatt am Handy, sauberer Fuss, im Player immer dunkel; Download mit Primärknopf
- CI Windows: Signatur-Secrets nur auf main und Versions-Tags
- Anspielen mit eigenem Kurzzeit-Ticket statt Verwaltungs-Token in der Adresse; Personenseite: Geburtsdatum escapen
- Vorbereitete Downloads: Laufzeit schätzen oder keine Stufe, FFmpeg mit -fs, Prüfen und Eintragen in einem Sperrabschnitt, dringend ein Platz je Profil, keine Stufe grösser als das Original, Kontingent erst beim Fertig …
- Gemeinsam schauen: kein Zugriff wie falscher Code, Bremse in einem Sperrabschnitt, beendete Codes ohne Fehlversuch, Tickets gebremst, zwei Verbindungen je Mitglied; Android: negative Rahmenlänge abfangen
- gofmt
- Bremse: Proxy wie Vermittler, Obergrenze sperrt keine bekannten Profile, TV-Codes verdrängen statt ablehnen, 10 Fehlversuche je Profil und Tag von unterwegs, grobe Live-Zähler
- Apple: Gerätefähigkeiten bei /items/{id} mitschicken, damit der Server die direkt abspielbare Fassung vorn stellt
- CI-Fehler nach dem Zusammenführen: gofmt, Swift-Test, Browser-Ablauf mit gegliederten Handy-Einstellungen
- Android Handy und TV: Gemeinsam schauen
- Web: Zurück-Knopf auf dem Kopfbild lesbar, README zur Fassungswahl im Player
- Android: Downloads in wählbarer Qualität auf dem Handy
- Apple: Gemeinsam schauen auf iPhone, iPad, Mac und Apple TV, Schalter in der Mac-Verwaltung
- Web: Nachspringen nicht gleich nach eigener Aktion, Ruhefenster nur nach echtem Abgleich
- Apple: vorbereitete Downloads in wählbarer Qualität (iPhone, iPad, Mac)
- Android: Store-Bereitschaft — Release-Signatur, App Bundles, Fire TV
- Web: Qualität und Dringlichkeit beim Herunterladen wählen
- Server: Downloads in wählbarer Qualität vorbereiten
- CI: go test -race und Oberflächentest im Browser
- Apple: Store-Bereitschaft — Datenschutz-Angaben, Mac-Sandbox, iPad-Ausrichtungen
- apple/README: Verwaltung nur am Mac, Downloads vorhanden, Stand der Funktionen
- Mac-Verwaltung auf Stand der Web-Verwaltung
- Doku: Fassungen, noatime, Datenschutz; Beispieladresse 192.168.1.x
- Server: Rechte, Fassungswahl, Bewertung, grober Zähler, Bremse unterwegs
- Mediendateien ohne Zugriffszeit-Spur öffnen (O_NOATIME)
- Aktualisierer: Startzeit unter dem Schloss lesen (Data Race)
- Web: Verwaltung nur am Computer, NFO-Genres escapen, Seitenleiste ohne Hover-Reste, ruhigeres Design
- Apple: Untertitel von OpenSubtitles holen, TMDB-Hinweis in den Einstellungen
- Android: Wunsch-Vorschläge, Untertitel holen, TMDb-Hinweis; Fassung wählt der Server
- Web und Windows-App: Gemeinsam schauen im Player, Beitreten auf der Suchseite, Schalter in der Verwaltung
- Docker-Abbilder mit cosign signieren (keyless)
- Windows: Authenticode vorbereiten, Updates optional automatisch
- Gemeinsam schauen: Sitzungen mit Code, WebSocket-Abgleich, Schalter der Verwaltung
- Chromecast im Browser (Web Sender), standardmässig aus
- Android: Verwaltungsaktionen raus aus Handy und TV
- Apple TV: tote Verwaltungsaktionen aus dem Player entfernt

## [0.1.40](https://github.com/ada462790-beep/Bobcine/releases/tag/v0.1.40) – 2026-11-30

- Datenbank im Arbeitsspeicher halten, ohne schlafende Platten zu wecken

## [0.1.39](https://github.com/ada462790-beep/Bobcine/releases/tag/v0.1.39) – 2026-11-30

- Filmreihen: Doppel zusammenfassen, einheitliche Namen, „1 von 3 Filmen"
- Lumen heisst jetzt Bobine: Server, Web-App, Windows-App, CI und Doku
- Apple-Apps: neues Bobine-Symbol (iOS, macOS, tvOS-Ebenen, Top Shelf); Hello-Feld doppelt behoben
- Android: Bobine-Logo (runde Filmspule) eingebaut
- Android: Lumen heisst jetzt Bobine
- Apple-Apps: Lumen heisst jetzt Bobine

## [0.1.38](https://github.com/ada462790-beep/Bobcine/releases/tag/v0.1.38) – 2026-11-29

- Beschreibungen in der eingestellten Sprache: Sprachkette, NFO-Spracherkennung, Nachhol-Lauf
- Filmreihen: fehlende Filme auch bei NFO- und Emby-Reihen ohne Kennung

## [0.1.37](https://github.com/ada462790-beep/Bobcine/releases/tag/v0.1.37) – 2026-11-29

- Filmreihen: TMDb-Reihen mit einem Film zeigen, wenn die Sammlung mehr hat
- Filmreihen vollständig: fehlende Filme aus der TMDb-Sammlung zeigen und wünschen
- Android: Filmreihen vollständig anzeigen, fehlende Filme wünschen
- LumenKit-Test: Hinweis auf Englisch nur am Datum prüfen
- Apple: Filmreihen vollständig zeigen, fehlende Filme wünschen
- Scan: RealMedia, OGV, F4V, WTV/DVR-MS, M2V, MOD/TOD und MXF als Filme aufnehmen; ausser RealMedia auch in MKV umwandelbar

## [0.1.36](https://github.com/ada462790-beep/Bobcine/releases/tag/v0.1.36) – 2026-11-29

- Einzelne .vob-Dateien als Film erkennen, spät beginnende Spuren finden, VOB automatisch in MKV umpacken

## [0.1.35](https://github.com/ada462790-beep/Bobcine/releases/tag/v0.1.35) – 2026-11-27

- Aufräumen: ältere Dateiformate (AVI, WMV, MPG, VOB, MOV, TS …) verlustfrei in MKV umwandeln
- Wünsche: Knopf «IMDb ↗» (sonst TMDb) bei jedem Wunsch, um vor dem Annehmen nachzuschauen

## [0.1.34](https://github.com/ada462790-beep/Bobcine/releases/tag/v0.1.34) – 2026-11-26

- Test: feste statt zufälliger Bytes für die kaputte Datei, damit FFmpeg nicht zufällig etwas Lesbares findet
- libmpv: auf die Vorab-Veröffentlichung libmpv-20261126 festlegen
- Test: auf Wunsch-Poster im Hintergrund warten, bevor der Testordner gelöscht wird
- Doku: Installer rund 20 MB, Zeilen umbrochen
- Rundgang Apple TV: Tastatur nach dem Wunsch mit „Fertig“ schliessen
- libmpv: selbst gebaute DLL aus Lauf 45673501629 pinnen
- libmpv: Prüfung der Importe genauer (AVRT.dll ist Windows); mpv-Funktionen ins LIESMICH
- libmpv: SPIRV-Cross-Teilbibliotheken in der pkg-config-Datei; Doku: selbst gebaute libmpv, offener Punkt 5 erledigt
- libmpv: dlltool in der Cross-Datei (libplacebo)
- libmpv: shaderc mit Install-Regeln konfigurieren; Shader-Teile zuerst bauen
- Eigener Player: Protokoll ohne leere Bildausgabe beim Schliessen, Postergrösse in Bytes
- Eigener Player: Mediensteuerung von Windows, Hardware-Beschleunigung und HDR
- libmpv: Laden aus eigener Veröffentlichung/Lauf, Quellen aus demselben Lauf; Host-GCC für FFmpeg
- Abgleich: falsche eigene Treffer beim Neuladen nach dem Dateinamen nachprüfen
- libmpv selbst bauen: feste Quellen (pakete.txt), Bau im gepinnten Debian-Container (libmpv.yml)
- Apple: Ton und Untertitel je Serie merken, Wunschvorschläge und „Schon da“ auf dem Apple TV
- libmpv-Quellen: Tag ohne Git-Namen nicht als Commit weiterreichen, fehlende Pakete nicht als Abbruch

## [0.1.32](https://github.com/ada462790-beep/Bobcine/releases/tag/v0.1.32) – 2026-11-24

- Eigener Player: Untertitel über der Leiste, Geräte nur WASAPI, Medientaste im Selbsttest
- Eigener Player: WebView2 zieht in eine durchsichtige Ebene über dem Video
- Selbsttest: Abspielen-Knopf in #app (dort hört die Web-App)
- Selbsttest: Player-Teil lädt die Web-App neu; Scream 3.6
- Windows-App: libmpv gepinnt, Quellen der libmpv, Doku
- Windows-App: eigener Player mit libmpv (Lumen.exe spielt den Ton)
- Tonausgabe: Erlaubnis nur, solange ein Gerät gewählt ist
- Windows-App: Tonausgabe wählen (Lautsprecher, Kopfhörer, MIXLINE)

## [0.1.31](https://github.com/ada462790-beep/Bobcine/releases/tag/v0.1.31) – 2026-11-22

- Windows-App: Titelleiste folgt Hell/Dunkel von Windows; kein Doppellauf bei Tags
- Windows-App: Selbsttest als Ablauf, mit der echten Web-App
- Windows-App: User-Agent direkt setzen, Selbsttest klickt das Player-Vollbild
- Windows-App: WebView2-Ereignisse direkt über die Methodentabellen
- Windows-App: Zeilenenden beim Auschecken unter Windows nicht umwandeln
- Windows-App: Lumen als eigenes Programm mit Installer

## [0.1.30](https://github.com/ada462790-beep/Bobcine/releases/tag/v0.1.30) – 2026-11-17

- Mac/iPad: Plakate heben sich unter dem Zeiger wie im Browser
- Web: Plakate von Filmen und Serien heben sich beim Darüberfahren wie die Filmreihen

## [0.1.29](https://github.com/ada462790-beep/Bobcine/releases/tag/v0.1.29) – 2026-11-17

- Lizenz-Kopfzeile in fünf Testdateien ergänzt
- Rundgang Apple TV: über „Staffel gesehen“ hinunter bis auf die nächste Folge
- Rundgang: am TV über „Staffel als gesehen“ hinunter bis auf die nächste Folge
- Apple: Serie öffnet mit der Staffel der nächsten Folge (iPhone, iPad, Mac, Apple TV)
- Serie öffnet mit der Staffel der nächsten Folge (Android Handy und TV)
- Rundgang: Staffel 2 am Handy an ihrer Folge erkennen (der gewählte Chip meldet sich nicht als selected)
- Folge im Bild: Effekt nicht mit dem eigenen Merker neu starten, TV fasst den Fokus nach; Folgenzeile mit Fortschritt in fester Grösse; Rundgang liest „checked“
- Android: Hoch aus der Zeitleiste zu Lumens Leiste, Zurück schliesst erst die Steuerung; Folge öffnet die Serie mit ihrer Staffel; Wunsch „schon da“ mit Ansehen; Ton und Untertitel je Serie
- Android: Dezimalpunkt für de-CH wie im Browser und in den Apple-Apps (7.9), de-DE bleibt beim Komma
- Apple TV: Punkt am Reiter „Ich" statt badge (gibt es auf tvOS nicht)
- Abläufe: weitere Mac-Rechner wählbar (macos-26, macos-15), wenn die üblichen keine Maschine bekommen
- TV: Vorschauvideo als View beschnitten, Hoch aus der Zeitleiste zur Leiste, Tastenmodus für den Startfokus; Rundgang: Foto mit Tastatur
- Startseite: kein Titel als Platzhalter im grossen Bild (stand doppelt da)
- Rundgang: UIKit für das Aufrichten der iPad-Fotos
- TV: Startfokus mit Nachfassen, Platz für vergrösserte Karten; Media3-Zahnrad ausgeblendet; Rundgang scrollt am TV weiter
- Apple-Apps: Knöpfe am Fernseher, beide Sprachen, „Ich", Folgenzeilen, Titel am Mac, Rundgang robuster
- Android: Fehler aus dem Emulator-Rundgang behoben
- Simulator: Systemdialoge des Emulators wegklicken [nur android]
- Simulator: FFmpeg auf dem Mac-Rechner für die Wiedergabe [nur android]
- Simulator: Zurück-Knopf am iPad, keine value-Abfrage am Mac [nur apple]
- Simulator: iPad ohne isHittable, Mac-Seitenleiste über value, Anhänge lesbar benennen, Absturzberichte [nur apple]
- Simulator: Teilläufe per Commit-Nachricht, Startseite am Fernseher von oben [nur android]
- Simulator: Passwort mit Knopf bestätigen, Player verlassen, hochkant bleiben
- Simulator: App wieder nach vorn holen, Hänger nach Verbinden am Fernseher umgehen
- Simulator: schnellere UI-Tests, Android-Schritte mit Scrollen; iOS-App mit UILaunchScreen
- Apple-Apps: Wünschen mit Vorschlägen von TMDb (iPhone, iPad, Mac)
- Simulator: Tastatur schliessen, nur in der eigenen App suchen, Intel-Mac beim Hochschieben
- Android: .kotlin-Protokolle nicht mehr im Repo
- Android-Apps: Filmreihen suchen und sortieren, Specials als gesehen markieren
- Apple-Apps: Heimnetz am Mac, Folgen bis hier, Startseite wie im Browser
- Android-Apps: Lücken zur Web-App geschlossen (Wertungen, Staffeln, Bilder, Filmreihen, Spuren, Wünsche)
- Apple-Apps: Abgleich mit der Web-App
- Simulator-Ablauf: Apps im Emulator und Simulator mit Bildschirmfotos
- Kalte Datenbank: schmale Indizes, Gemerktes je Stand, Startseite nach Ruhe

## [0.1.28](https://github.com/ada462790-beep/Bobcine/releases/tag/v0.1.28) – 2026-11-15

- Beiwerk: Samples und Trailer von Folgen bleiben Beiwerk; de-DE-Text mit ß
- Sammelordner-Sprachfassungen, Specials „- Extra", .divx, leere Downloads

## [0.1.27](https://github.com/ada462790-beep/Bobcine/releases/tag/v0.1.27) – 2026-11-15

- Fehlende Dateien: ganzer Pfad lesbar (umbrochen), wie gewünscht
- Englische Texte für das Zusammenlegen von Fassungen
- Aussehen: eigene Bedienelemente, helles Design, Rückfragen und einheitliche Knöpfe
- Weniger erwartete Fehler in der Konsole: Bestätigung, defekt, Bildschirmzeit
- Aufräumen schlägt Sprachfassungen mit verschiedenen Titeln vor
- createdAt der Wünsche überall als Tag in UTC
- Umbenennen im selben Ordner zählt als „umbenannt"
- Als Teile zusammenfügen übernimmt das Jahr, Abtrennen mit addedAt
- Rückfragen vor Zusammenführen und Endgültig-Entfernen, klarere Fassungsnamen
- Bewegte Vorschau im Hintergrund vorbereiten
- Standbild „noch nicht fertig" ohne 503 für die Web-App
- Suche sagt auch Personen, Reihen und Sammlungen als Treffer an
- Tonspur nach Profilsprache vorwählen, Wahl „Originalton" im Profil
- Bildadressen mit Stand: neues Poster sofort überall sichtbar
- Fehlende Teile nach DVD-Umwandlung und Zusammenführen austragen
- Wertungen in Kacheln mit genau einer Nachkommastelle (6.8 statt 6.799)
- Erstes Öffnen: keine Wartezeit auf die Schreibsperre, Startseite aus dem Speicher, Poster in passender Grösse
- Aufräumen: Fassungen nur mit Titel oder anderer Sprache, Zweiteiler als Teile, Anspielen, gründlicheres Messen, umbenannte Folgen
- Aufräumen: ISO und DVD-/Blu-ray-Ordner „In MKV umwandeln"
- Vorschaukarte gibt das Mausrad weiter, Auswahllisten dunkel

## [0.1.26](https://github.com/ada462790-beep/Bobcine/releases/tag/v0.1.26) – 2026-11-14

- Apps: „Ansehen" startet die Standard-Fassung, Wahl im Player
- Meldung beim Einrichten am Rechner selbst: Gross- und Kleinschreibung
- Befunde aus dem Browser-Durchgang v0.1.25 behoben
- Apps gegen Server 0.1.25: Fassungen, Qualität, Wünsche, Neuigkeiten, TMDb, Specials
- Update-Weg und Vorlage: Befunde der Robustheitsprüfung
- Review 0.1.25: Specials, Sprachfassungen, Wünsche, Heimnetz und Kleinigkeiten

## [0.1.25](https://github.com/ada462790-beep/Bobcine/releases/tag/v0.1.25) – 2026-11-14

- Tempo: Metadaten staffelweise und gedrosselt, Bilder ohne Wettlauf, Bedienung zuerst
- Abtrennen: verschiedene Zahlen ja, deutscher/englischer Name nein
- Heimnetz-Anzeige, Host-Netz-Vorlage, Filmreihen aus Emby, Wünsche pflegen
- Zuordnung: Specials, strenge Fassungen, stabile Serien, Defekte nur einmal
- Oberfläche: Suche, Staffeln, Wertungen, Neuigkeiten, Reihen, Aufräumen
- Player: Qualität und Fassung über das Zahnrad wählen
- Untertitel: unbrauchbare Spuren nicht mehr anbieten und umwandeln
- GPL-Quellen: Rezepte ohne set -u einlesen
- GPL-Quellen: aports vom GitHub-Spiegel holen
- App-Store-Erlaubnis nach AGPL §7 und TMDB-Logo
- GPL-Quellen des Abbilds an jede Veröffentlichung hängen
- Zusätzliche Erlaubnis nach AGPL §7 für Google Cast
- Lizenzen: Drittsoftware aufgelistet, TMDB-Hinweis in der App
- Relay-Test: Wiederverbinden ohne Wettlauf prüfen
- Installationsanleitung als PDF

## [0.1.24](https://github.com/ada462790-beep/Bobcine/releases/tag/v0.1.24) – 2026-11-12

- Aktualisierer in der Vorlage ausgeschaltet
- Updates: Hinweis „anleitung" für die Mac-App behalten
- Web: Warten aufs Update sichtbar machen
- README: Updates per Knopfdruck Schritt für Schritt
- docker-compose.yml: Aktualisierer statt auskommentiertem Watchtower
- Web: „Jetzt aktualisieren" im Container über den Aktualisierer
- Updates im Container per Knopfdruck über einen Aktualisierer

## [0.1.23](https://github.com/ada462790-beep/Bobcine/releases/tag/v0.1.23) – 2026-11-12

- Bildschirmzeit: Verlängerung in der Zeitzone des Servers anzeigen
- Web: letzte Schriftgrössen in px auf rem
- DATENSCHUTZ: Marker je Fortschritt beschrieben
- Stand-Ausgang: veraltete Stände verwerfen, ohne Uhrzeit zu speichern
- Sicherungen: eine Sperre für Sichern, Bereinigen und Wiederherstellen
- Packer: Medienwege nicht einwickeln, ReadFrom durchreichen
- Wünsche: Bereich der Mitverwaltung, Sichtbarkeit und Angeschlossene
- Umbenennen: bewusste Neuzuordnung nicht rückgängig machen
- Apps: neuen Schutz nach dem Zurücksetzen zweimal abfragen
- Einmal-Code: läuft nach 72 Stunden ab und nennt die Art des Schutzes
- Kinderdrossel: Luft für Szenen mit hoher Bitrate
- Bremse: eigener Zähler für alles, was unterwegs ist
- README: Wünsche mit Titelvorschlägen beschrieben
- Web: Wünschen mit Vorschlägen von TMDb
- Wunsch-Vorschläge von TMDb über die Schnittstelle
- Wünsche mit Kennung: Speicher und Schema (Stand 14)
- Zusammenführen: doppelte Bestätigungstexte bereinigt
- Aufräumen: Duplicates liefert wieder Fassungen und Teile, die Zahl nur Teile
- Scan: geänderte NFO über den Merker des Durchlaufs zählen
- Kinderdrossel auch für sparsam kodierte Filme, „heute mehr" richtig begrenzt
- Scan: Aussetzer beim Messen macht Dateien nicht defekt
- Vorschaubilder durch Springen: -copyts; Service Worker sicher anmelden
- Scan: FFprobe mit Helfern messen, Bremse nur vor echten Messungen
- Übersetzungen nach dem Zusammenführen bereinigt
- Doku: Einmal-Code, Sicherungen, Gäste, Bildschirmzeit, Aktive Wiedergaben
- Standbilder: nur warten, wenn das Bild gleich drankommt; Reihenfolge nach Seiten
- Kinder, Bildschirmzeit und Mitverwaltung: Texte, „heute mehr", Seitenkanäle
- Titel- und Startseite: eine Hauptaktion, weniger „Neu“, keine Doppelreihen
- Verwaltung: Sicherung, offene Einladungen, Aufräumen, Bestätigen
- Datenbank: Kennzahlen ohne OR-Join, Statistik heilt sich, Aufräumen und Suche gebunden
- Barrierefreiheit: Haken, Schrift, Tastatur, Fernbedienung, Kontraste
- Web: Logo, Tagline, NFO-Angaben, Extras; ehrliche Hinweise ohne TMDb
- Hausmeister: Arbeitssperre vergibt der Reihe nach
- Scan: verlinkten Ordnern folgen, Zählung prüfen
- Geteilte Bewertungen ehrlich, Gäste ausserhalb des Haushalts
- Scan: umbenannte Filme behalten ihren Eintrag, fehlende und defekte Titel
- Geräte an der Anmeldung erkennen, Bremse ohne Umweg, keine Richtungszeichen
- API: NFO-Angaben, Logo, Extras, Kennungen ohne TMDb-Schlüssel
- Browser: VP9, VP8 und AV1 nur umpacken statt neu rechnen
- Hintergrund: grosse Dateien nicht ganz lesen, Neues zuerst, Pause bei jeder Wiedergabe, Vorrat je Fassung
- Standbilder: Warteschlange mit niedriger Priorität, Verbindung bleibt frei
- Schriftgrössen in rem statt px (rein mechanisch)
- Bildschirmzeit: Kinderdrossel und Zählen nach ausgelieferter Filmzeit
- Player: Untertitel, Abspann, Vorspann, Bild im Bild, Filme in Teilen
- Neue Profile bekommen verschiedene Farben
- Rechte: Mitverwaltung bleibt im Bereich, PIN-Zurücksetzen mit Einmal-Code
- NFO: Besetzung, Regie, Sammlung; ohne TMDb-Schlüssel gilt die NFO
- Scan: Fassungen und Teile im Filmordner bleiben ein Film, auch mit NFO-Titel
- Umwandlungen: Vorgabe nach Rechner, auf Zweikernern eine
- Web-App unterwegs: Stand geht nicht verloren, Fristen, weiter nach Funkloch
- Bilder: Bildschlüssel statt wechselndem Medienschlüssel, ETag
- Web-App: Fassung in jeder Adresse, ein Jahr aufbewahren, gzip, Service Worker
- Scan: CD1/CD2-Ordner sind Teile eines Films und behalten das Jahr
- Umlaute aus macOS-Dateinamen (NFD) zusammensetzen
- Teile zusammenführen: Durchlauf startet, Herunterfahren wartet auf Hintergrundarbeit
- Scan: Lesefehler und Aussetzer der Freigabe vermerken nichts als fehlend
- Jugendschutz: Emby-Freigaben „DE-18", „CH-16", „AT-14", „GB-15" erkennen
- Scan: Folgen ohne Nummer behalten ihre Nummer, leere Folgen verschwinden
- Folgen mit strengerer Freigabe auch in Listen verbergen
- README: Kapitel, Folgen in der Suche, Konten bearbeiten und entfernen
- Player am Handy: der erste Tipp zeigt nur die Leiste
- TMDb-Schlüssel beim Speichern prüfen
- Web: Kleinigkeiten aus dem Durchgang
- Suche findet Folgen über ihren Titel
- Player: Kapitel; Updates: Scheitern sichtbar
- Verwaltung: Konten wieder entfernen
- Meldungen des Servers: Substantive gross
- Startseite: „Gut bewertet“ nur mit guten Noten; Sammlungswahl zählt richtig
- Verwaltung: Grenzen eines Kontos nachträglich ändern
- Suche: Sammlungen ohne Bearbeitungsliste, ab zwei Zeichen
- Android: „gemeinsam" an einer Liste übersetzen
- Serien bekommen ihre Altersfreigabe; Zuweisen räumt die alte Zuordnung ab
- Qualitäts-Abzeichen: 720p und Breitformat sind HD
- Android: Filmreihen und Sammlungen in der Suche, Sammlungen, Bildschirmzeit
- Apple: Filmreihen und Sammlungen in der Suche, Sammlungen, Bildschirmzeit
- Schnittstellenprüfung: Routen aus allen Dateien des API-Pakets
- Suche findet Filmreihen und eigene Sammlungen
- Web: Dateien mit festem Pfad laden
- README: Zuordnen, Kennungen im Namen, Zuweisen über IMDb/TMDb/TVDb, Zuordnungen aus Emby
- Web: nicht erkannte Titel mit Grund, Suchen/ID eingeben; Umzug übernimmt Zuordnungen
- Umzug: Zuordnungen (IMDb/TMDb/TVDb) aus Emby/Jellyfin übernehmen; Aufräumen zeigt Gründe
- Scanner: ausgelassene Dateien des letzten Durchlaufs merken
- Zuordnung: Leiter mit Schreibweisen, Englisch, Alternativtiteln; Kennungen aus dem Namen
- Kennungen im Datei- und Ordnernamen lesen ({imdb-tt…}, [tmdbid-…], {tvdb-…})

## [0.1.22](https://github.com/ada462790-beep/Bobcine/releases/tag/v0.1.22) – 2026-11-10

- Apple: Tonspurwechsel scheitert nur an der Bildschirmzeit
- Vorspann und Abspann: „keiner" von Hand, Abspann-Beginn, Zeiten je Fassung
- Vorspann-Erkennung: Lesefehler nicht für immer, Vorrang für jede Wiedergabe, nachts
- Datenbank-Umbau: Sicherung bleibt sauber, Reste nur einmal und nur eigene
- Bildschirmzeit: Web-App und Texte passend zum Server
- Bildschirmzeit: Schautag, Sekunden, Viertelstunden, keine Downloads mit Grenze
- Bildschirmzeit: Hinweise auf Musik und Fotos entfernt
- Bildschirmzeit in Web-App und Apps zeigen, im README beschreiben
- Bildschirmzeit auf dem Server durchsetzen
- Bildschirmzeit: Regel, Tageszähler und Schema-Stand 12
- Vorspann-Erkennung als Schema-Stand 11
- Web-App und Lesemich: Vorspann-Erkennung
- Vorspann-Erkennung im Hintergrund, gespeichert je Datei
- Vorspann und Abspann am Ton erkennen: Abdruck, Vergleich, Abstimmung
- Doku: Lumen ist für Filme und Serien
- Web: Musik und Fotos entfernen
- Server: Musik und Fotos entfernen

## [0.1.21](https://github.com/ada462790-beep/Bobcine/releases/tag/v0.1.21) – 2026-11-10

- Nachbesserungen aus der Schlussprüfung
- Web: Fehler aus der Durchsicht der Oberfläche behoben
- Android: neue Sortierungen mit Richtung, im Profil gemerkt; Folgen wie überall
- Datenschutz: Chromecast erwähnen
- tvOS: Menüs im Player übersetzen
- Apple: Untertitel, die noch gezogen werden, später noch einmal holen
- iOS: Audio-Sitzung für Filme und Bild-in-Bild
- Android: Hinweis bei unverschlüsseltem http nach draussen
- Android-Player: Untertitel erst wenn fertig, HLS-Sitzung beenden, Stand sparsamer
- Android: Anmeldung nur bei 401 verwerfen, 401 überall melden
- Apple: neue Sortierungen mit Richtung, im Profil gemerkt; Folgen wie überall
- Zuweisen und Neu laden holen alle Folgen dieser Serie
- Web: Sortierung je Ansicht wählen, Richtung umkehren, Wahl merken
- Neustart nach Update oder Wiederherstellen erst nach sauberem Beenden
- Betrieb: Grenzen, Standbilder, Wiederherstellen, Healthcheck
- Stabile Sortierungen mit Richtung, eindeutiger Reihenfolge und Relevanz
- Sicherheit und Betrieb: Lücken aus der Durchsicht geschlossen
- Neue Sortierschlüssel für Titel und Musik, Umbau auf Stand 9
- Folgenbilder und -titel: das TMDb-Standbild statt eines Zufallsbilds
- Sortierschlüssel nach DIN 5007-1 mit natürlicher Zahlenfolge

## [0.1.20](https://github.com/ada462790-beep/Bobcine/releases/tag/v0.1.20) – 2026-11-09

- Verwalter sehen den vollen Dateipfad im Bearbeiten-Fenster
- Vergessenen PIN per SSH zurücksetzen: lumen zuruecksetzen

## [0.1.19](https://github.com/ada462790-beep/Bobcine/releases/tag/v0.1.19) – 2026-11-09

Erste Fassung mit Tag.
