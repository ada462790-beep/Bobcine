// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

import org.bobcine.core.*

/**
 * Tests für bobcine-core.
 *
 * Bewusst ohne JUnit: bobcine-core hat keine Abhängigkeiten, und das soll
 * auch für seine Tests gelten. Ein `main` mit Behauptungen genügt, läuft
 * überall und braucht kein Gradle.
 *
 *     kotlinc src/main/kotlin src/test/kotlin -include-runtime -d tests.jar
 *     java -jar tests.jar [adresse-eines-laufenden-servers]
 *     java -jar tests.jar --code adresse [zweite-adresse]
 *
 * Ohne Adresse laufen nur die Tests, die keinen Server brauchen. Mit
 * `--code` geht es gegen einen frisch gestarteten, noch leeren Server:
 * Besitzer einrichten, Anmelden mit Code, und — mit einer zweiten
 * Adresse — der Wechsel zwischen zwei Servern.
 */

private var geprueft = 0
private val fehler = mutableListOf<String>()

private fun pruefe(was: String, bedingung: Boolean) {
    geprueft++
    if (!bedingung) fehler.add(was)
}

private fun <T> gleich(was: String, erwartet: T, bekommen: T) {
    geprueft++
    if (erwartet != bekommen) fehler.add("$was: erwartet <$erwartet>, bekommen <$bekommen>")
}

private fun wirftFehler(was: String, block: () -> Unit) {
    geprueft++
    try {
        block()
        fehler.add("$was: es kam kein Fehler")
    } catch (e: Exception) {
        // genau so soll es sein
    }
}

fun main(args: Array<String>) {
    if (args.firstOrNull() == "--labor") {
        laborTests()
        fehler.forEach { println("✗ $it") }
        println("$geprueft Behauptungen im Labor, ${fehler.size} nicht erfüllt.")
        kotlin.system.exitProcess(if (fehler.isEmpty()) 0 else 1)
    }
    jsonTests()
    modellTests()
    reihenListenTests()
    amStueckTests()
    abgleichWebTests()
    startvorschlagTests()
    spurenTests()
    markenTests()
    sucheTests()
    adressTests()
    anzeigeTests()
    uhrTests()
    abzeichenTests()
    technikTests()
    untertitelStilTests()
    profilbildTests()
    neuigkeitenTests()
    titelseiteTests()
    wunschTests()
    wunschGruppenTests()
    suchverlaufTests()
    kleineVerwaltungTests()
    reiheFehlendTests()
    staffelLueckenTests()
    folgenWuenschenTests()
    qualitaetTests()
    specialTests()
    fassungenTests()
    rasterTests()
    einladungTests()
    einstellungenTests()

    lizenzTests()
    drittsoftwareTests()
    reiheTeilTests()
    pinTests()
    verwaltungTests()
    medienschluesselTests()
    unterwegsTests()
    neuerSchutzTests()
    anmeldungBehaltenTests()
    hlsUndUntertitelTests()
    adresswarnungTests()
    wiedergabenTests()
    jahresTests()
    personTests()
    stoebernTests()
    serverlisteTests()
    anmeldecodeTests()
    trickplayTests()
    herunterladenTests()
    profilschutzTests()
    downloadStolpersteineTests()
    downloadRegelnTests()
    verdrehteAntwortenTests()
    neueSchnittstellenTests()
    castTests()
    aussenwegTests()
    aussenwegGleichzeitigTests()
    heimBeweisTests()
    ohneServerTests()
    direktVonAussenTests()
    spracheTests()
    zusammenTests().let { (n, f) -> geprueft += n; fehler += f }
    stufenTests().let { (n, f) -> geprueft += n; fehler += f }

    val server = args.firstOrNull()
    if (server == "--code") {
        val adresse = args.getOrNull(1) ?: error("--code braucht eine Adresse")
        println("Anmelden mit Code gegen: $adresse")
        codeServerTests(adresse, args.getOrNull(2))
    } else if (server != null) {
        println("Gegen den laufenden Server: $server")
        serverTests(server)
    } else {
        println("Kein Server angegeben — die Tests dagegen bleiben aus.")
    }

    // Zweites und drittes Argument: die verschluesselte Adresse und der
    // Fingerabdruck, den der Server beim Start ausgibt.
    if (server != "--code" && args.size >= 3) pinServerTests(args[1], args[2])

    println()
    if (fehler.isEmpty()) {
        println("✓ $geprueft Behauptungen, alle erfüllt.")
    } else {
        fehler.forEach { println("✗ $it") }
        println("\n${fehler.size} von $geprueft fehlgeschlagen.")
        kotlin.system.exitProcess(1)
    }
}

// ---------------------------------------------------------------- JSON

private fun jsonTests() {
    gleich("Zeichenkette", "hallo", Json.parse("\"hallo\"").text)
    gleich("Zahl", 42, Json.parse("42").int)
    gleich("Kommazahl", 7.8, Json.parse("7.8").double)
    gleich("negative Zahl", -3, Json.parse("-3").int)
    gleich("Exponent", 1500.0, Json.parse("1.5e3").double)
    gleich("wahr", true, Json.parse("true").bool)
    pruefe("null", Json.parse("null") == JsonValue.Null)

    val obj = Json.parse("""{"a":1,"b":{"c":"tief"},"d":[1,2,3]}""")
    gleich("verschachtelt", "tief", obj["b"]["c"].text)
    gleich("Liste", 3, obj["d"].list.size)
    pruefe("fehlendes Feld ist null", obj["gibtsnicht"] == null)
    pruefe("Feld mit null ist null", Json.parse("""{"x":null}""")["x"] == null)

    // Umlaute und Fluchtzeichen — daran scheitern einfache Leser gern.
    gleich("Umlaute", "Grüsse", Json.parse("\"Grüsse\"").text)
    gleich("Fluchtzeichen", "a\"b\\c\nd", Json.parse("\"a\\\"b\\\\c\\nd\"").text)
    gleich("\\u", "ü", Json.parse("\"\\u00fc\"").text)
    gleich("Pfeil aus dem Server", "4K hevc → 1080p h264",
        Json.parse("\"4K hevc → 1080p h264\"").text)

    gleich("leeres Objekt", 0, (Json.parse("{}") as JsonValue.Obj).fields.size)
    gleich("leere Liste", 0, Json.parse("[]").list.size)
    gleich("Leerzeichen egal", 1, Json.parse("  {  \"a\" :  1  }  ")["a"].int)

    wirftFehler("abgeschnittenes Objekt") { Json.parse("""{"a":1""") }
    wirftFehler("Komma zu viel") { Json.parse("""{"a":1,}""") }
    wirftFehler("unbeendete Zeichenkette") { Json.parse("\"abc") }
    wirftFehler("Müll am Ende") { Json.parse("""{"a":1} dazu""") }
    wirftFehler("gar nichts") { Json.parse("") }

    // Schreiben
    gleich("schreiben", """{"a":1,"b":"x","c":true}""",
        JsonWriter.obj("a" to 1, "b" to "x", "c" to true))
    gleich("schreiben mit Anführungszeichen", """{"t":"er sagte \"ja\""}""",
        JsonWriter.obj("t" to "er sagte \"ja\""))
    gleich("schreiben mit Karte", """{"prefs":{"a":"1"}}""",
        JsonWriter.obj("prefs" to mapOf("a" to "1")))

    // Hin und zurück: was wir schreiben, müssen wir auch lesen können.
    val rund = JsonWriter.obj("titel" to "Grüsse \"aus\" dem Süden\n", "jahr" to 2019)
    gleich("hin und zurück", "Grüsse \"aus\" dem Süden\n", Json.parse(rund)["titel"].text)
}

// ---------------------------------------------------------------- Modelle

private fun modellTests() {
    // So knapp, wie der Server einen frisch gescannten Titel schickt.
    val knapp = Item.from(Json.parse("""
        {"id":"it_1","libraryId":"lib_1","kind":"movie","title":"Nordlicht",
         "matchState":"pending","addedAt":"2026-10-23T13:35:52.1+02:00"}
    """))
    gleich("Titel", "Nordlicht", knapp.title)
    pruefe("kein Jahr", knapp.year == null)
    pruefe("nicht gesehen", !knapp.finished)
    gleich("kein Fortschritt", 0.0, knapp.progress)
    gleich("keine Genres", 0, knapp.genres.size)

    val voll = Item.from(Json.parse("""
        {"id":"it_1","libraryId":"lib_1","kind":"movie","title":"Die Bucht",
         "year":2019,"runtimeMs":7080000,"ageYears":16,"genres":["Drama","Mystery"],
         "imdbRating":7.8,"imdbVotes":48213,"matchState":"matched",
         "addedAt":"2026-10-23T13:35:52.1+02:00",
         "progress":42.5,"finished":false,"myRating10":7,"myRating":4,"onList":true,
         "resumeMs":1800000,"poster":"/api/v1/art/it_1/poster"}
    """))
    gleich("Fortschritt", 42.5, voll.progress)
    gleich("Merkliste", true, voll.onList)
    gleich("Bewertung 1–10", 7, voll.myRating)
    // Ein älterer Server kennt nur Sterne 1–5: die zählen doppelt.
    val alt = Item.from(Json.parse("""{"id":"a","libraryId":"l","kind":"movie","title":"A","myRating":4}"""))
    gleich("Sterne vom älteren Server", 8, alt.myRating)
    val geteilt = SharedRating.from(Json.parse("""{"name":"Ben","avatar":"av-b","rating":9,"stars":5}"""))
    gleich("geteilte Bewertung", 9, geteilt.rating)
    gleich("geteilt, älterer Server", 6, SharedRating.from(Json.parse("""{"name":"Ben","stars":3}""")).rating)
    gleich("Weiterschauen", 1800.0, voll.resumeSeconds)
    gleich("Untertitelzeile", "2019 · 1 Std. 58 Min. · ab 16 · Drama · Mystery",
        voll.subtitleLine)

    // Ein Pflichtfeld, das fehlt, heisst: App und Server passen nicht
    // zusammen. Das muss auffallen, nicht stillschweigend null werden.
    wirftFehler("Titel fehlt") {
        Item.from(Json.parse("""{"id":"x","kind":"movie"}"""))
    }

}

// ---------------------------------------------------------------- Reihen und Listen

private fun reihenListenTests() {
    // Eine Reihe, wie GET /collections sie schickt — ohne Beschreibung und
    // ohne "hidden": das lässt der Server weg, solange es falsch ist.
    val reihe = Reihe.from(Json.parse("""
        {"id":"col_1","name":"Die Bucht – Reihe","source":"tmdb","anzahl":2,
         "items":[{"id":"it_1","kind":"movie","title":"Die Bucht","year":2019},
                  {"id":"it_2","kind":"movie","title":"Die Bucht II","year":2022}]}
    """))
    gleich("Reihe: Name", "Die Bucht – Reihe", reihe.name)
    gleich("Reihe: Anzahl", 2, reihe.anzahl)
    gleich("Reihe: Filme in Reihenfolge", listOf("it_1", "it_2"), reihe.items.map { it.id })
    pruefe("Reihe: ohne Beschreibung", reihe.overview == null)
    pruefe("Reihe: nicht aufgelöst, wenn das Feld fehlt", !reihe.hidden)
    gleich("Reihe: Anzahl als Text", "2 Filme", reihe.anzahlText)
    wirftFehler("Reihe ohne Namen") { Reihe.from(Json.parse("""{"id":"col_1"}""")) }

    // Die Titelseite eines Films mit und ohne Reihe.
    val mit = ItemDetail.from(Json.parse("""
        {"item":{"id":"it_1","kind":"movie","title":"Die Bucht"},"files":[],
         "sharedRatings":[],"collection":{"id":"col_1","name":"Reihe","source":"auto",
         "anzahl":2,"items":[]}}
    """))
    gleich("Titelseite kennt ihre Reihe", "col_1", mit.collection?.id)
    val ohne = ItemDetail.from(Json.parse("""
        {"item":{"id":"it_1","kind":"movie","title":"Die Bucht"},"files":[]}
    """))
    pruefe("Titelseite ohne Reihe", ohne.collection == null)

    // Eine Liste aus der Übersicht: mit Vorschau, ohne Titel.
    val liste = Liste.from(Json.parse("""
        {"id":"pl_1","name":"Filmabend","von":{"id":"acc_1","name":"Mara","avatar":"av-b"},
         "meine":false,"geteilt":true,"gemeinsam":true,"darfAendern":true,"anzahl":3,
         "erstelltAm":"2026-10-23T13:35:52+02:00",
         "vorschau":[{"id":"it_1","kind":"movie","title":"Die Bucht"}]}
    """))
    gleich("Liste: Name", "Filmabend", liste.name)
    gleich("Liste: von", "Mara", liste.von.name)
    pruefe("Liste: nicht meine", !liste.meine)
    pruefe("Liste: gemeinsam", liste.gemeinsam && liste.darfAendern)
    pruefe("Liste: ohne ?item= kein Haken", !liste.enthaelt)
    gleich("Liste: Vorschau", 1, liste.vorschau.size)
    gleich("Liste: keine Titel in der Übersicht", 0, liste.items.size)

    // Eine einzelne Liste: mit Titeln, und wer sie hineingelegt hat.
    val voll = Liste.from(Json.parse("""
        {"id":"pl_1","name":"Filmabend","von":{"id":"acc_1","name":"Mara","avatar":"av-b"},
         "meine":true,"geteilt":false,"gemeinsam":false,"darfAendern":true,"anzahl":2,
         "erstelltAm":"2026-10-23T13:35:52+02:00","enthaelt":true,
         "items":[{"id":"it_1","kind":"movie","title":"Die Bucht","hinzugefuegtVon":"Jonas"},
                  {"id":"it_2","kind":"series","title":"Nordlicht"}]}
    """))
    pruefe("Liste: Haken mit ?item=", voll.enthaelt)
    gleich("Liste: Titel", 2, voll.items.size)
    gleich("Liste: hineingelegt von", "Jonas", voll.items[0].hinzugefuegtVon)
    pruefe("Liste: ohne Angabe niemand", voll.items[1].hinzugefuegtVon == null)
    pruefe("Liste: ohne Vorschau", voll.vorschau.isEmpty())
    wirftFehler("Liste ohne Namen") { Liste.from(Json.parse("""{"id":"pl_1"}""")) }

    // Das Standbild springt ein, wo Poster oder Hintergrund fehlen.
    val nurBild = Item.from(Json.parse("""
        {"id":"it_9","kind":"movie","title":"Ohne Poster","frame":"/api/v1/art/it_9/frame"}
    """))
    gleich("ohne Poster das Standbild", "frame", nurBild.posterKind)
    gleich("ohne Hintergrund das Standbild", "frame", nurBild.wideKind)
    val mitPoster = Item.from(Json.parse("""
        {"id":"it_8","kind":"movie","title":"Mit Poster","poster":"/api/v1/art/it_8/poster",
         "frame":"/api/v1/art/it_8/frame"}
    """))
    gleich("mit Poster das Poster", "poster", mitPoster.posterKind)
    gleich("ohne Hintergrund lieber Standbild als Poster", "frame", mitPoster.wideKind)
    val allesDa = Item.from(Json.parse("""
        {"id":"it_7","kind":"movie","title":"Alles da","poster":"/p","backdrop":"/b"}
    """))
    gleich("mit Hintergrund der Hintergrund", "backdrop", allesDa.wideKind)
    val folge = Item.from(Json.parse("""
        {"id":"it_6","kind":"episode","title":"Folge","poster":"/p","frame":"/f"}
    """))
    gleich("Folge: das Standbild von TMDb geht dem Bild aus der Datei vor", "poster", folge.wideKind)
    gleich("ganz ohne Bilder bleibt es beim Poster", "poster",
        Item.from(Json.parse("""{"id":"x","title":"Leer"}""")).wideKind)

    val client = ApiClient("http://nas:8097", "TOKEN")
    client.medienSchluesselSetzen("KEY")
    gleich("Standbild-Adresse samt Schlüssel",
        "http://nas:8097/api/v1/art/it_9/frame?key=KEY", client.posterUrl(nurBild))
    gleich("Hintergrund-Adresse samt Schlüssel",
        "http://nas:8097/api/v1/art/it_7/backdrop?key=KEY", client.wideUrl(allesDa))
    pruefe("ohne Anmeldung keine Bildadresse", ApiClient("http://nas:8097").posterUrl(nurBild) == null)
}

// ---------------------------------------------------------------- Am Stück

/** Ein Titel, so knapp wie nötig — für die Wiedergabe am Stück. */
private fun titel(id: String, kind: String, name: String, staffel: Int? = null,
                  folge: Int? = null, gesehen: Boolean = false): Item =
    Item.from(Json.parse(JsonWriter.obj(
        "id" to id, "kind" to kind, "title" to name,
        "seasonNo" to staffel, "episodeNo" to folge, "finished" to gesehen)))

private fun amStueckTests() {
    // Staffel 0 sind Specials: die kommen nach der letzten Staffel.
    val specials = titel("s0", "season", "Specials", staffel = 0)
    val erste = titel("s1", "season", "Staffel 1", staffel = 1)
    val zweite = titel("s2", "season", "Staffel 2", staffel = 2)
    gleich("Staffeln: Specials zuletzt", listOf("s1", "s2", "s0"),
        AmStueck.staffelnOrdnen(listOf(specials, zweite, erste)).map { it.id })

    // Welche Staffel beim Öffnen einer Serie offen ist (wie im Browser).
    val alle = listOf(specials, zweite, erste)
    gleich("Start: Staffel der nächsten Folge", "s2", AmStueck.startStaffel(alle, "s2")?.id)
    gleich("Start: gemerkte Staffel vor der nächsten Folge", "s0", AmStueck.startStaffel(alle, "s2", gemerkt = "s0")?.id)
    gleich("Start: ohne nächste Folge die erste reguläre", "s1", AmStueck.startStaffel(alle, null)?.id)
    gleich("Start: unbekannte Staffel zählt nicht", "s1", AmStueck.startStaffel(alle, "weg", gemerkt = "auch weg")?.id)
    gleich("Start: gemerkte fremde Staffel, dann die der nächsten Folge", "s2",
        AmStueck.startStaffel(alle, "s2", gemerkt = "andere-serie")?.id)
    gleich("Start: ohne Staffeln nichts", null, AmStueck.startStaffel(emptyList(), "s2")?.id)
    val wahl = ApiClient("http://nas:8097", "TOKEN")
    gleich("anfangs keine gemerkte Staffel", null, wahl.gemerkteStaffel("serie"))
    wahl.staffelMerken("serie", "s3")
    gleich("gemerkte Staffel der Serie", "s3", wahl.gemerkteStaffel("serie"))
    gleich("gemerkt nur für diese Serie", null, wahl.gemerkteStaffel("andere"))
    wahl.staffelMerken("andere", "a2")
    gleich("wie im Browser: nur die zuletzt gewählte Serie", null, wahl.gemerkteStaffel("serie"))

    // Nordlicht: Folge 1 gesehen, 2 offen. Staffel 2 hat eine Folge.
    val folgen = mapOf(
        "s1" to listOf(
            titel("e3", "episode", "Das Ende", 1, 3),
            titel("e1", "episode", "Der Anfang", 1, 1, gesehen = true),
            titel("e2", "episode", "Die Mitte", 1, 2)),
        "s2" to listOf(titel("e4", "episode", "Neu", 2, 1)),
        "s0" to listOf(titel("x1", "episode", "Hinter den Kulissen", 0, 1)),
    )
    val geholt = mutableListOf<String>()
    val nordlicht = AmStueck.folgenDerSerie(listOf(specials, zweite, erste)) { s ->
        geholt.add(s.id)
        folgen[s.id] ?: emptyList()
    }
    gleich("Folgen in Reihenfolge, über Staffeln hinweg",
        listOf("e1", "e2", "e3", "e4", "x1"), nordlicht.map { it.id }.toList())

    geholt.clear()
    gleich("erste offene Folge", "e2", AmStueck.ersteOffeneFolge(nordlicht)?.id)
    gleich("dafür reicht die erste Staffel", listOf("s1"), geholt.toList())
    gleich("ohne Datei zur nächsten offenen", "e3",
        AmStueck.ersteOffeneFolge(nordlicht) { it.id != "e2" }?.id)

    gleich("nach Folge 2 kommt Folge 3", "e3", AmStueck.folgeNach(nordlicht, "e2")?.id)
    gleich("nach Staffelende die nächste Staffel", "e4", AmStueck.folgeNach(nordlicht, "e3")?.id)
    gleich("auch nach einer gesehenen Folge die nächste", "e2",
        AmStueck.folgeNach(nordlicht, "e1")?.id)
    gleich("eine Folge ohne Datei wird übersprungen", "e4",
        AmStueck.folgeNach(nordlicht, "e2") { it.id != "e3" }?.id)
    pruefe("aus der letzten Staffel nicht von selbst in die Specials",
        AmStueck.folgeNach(nordlicht, "e4") == null)
    pruefe("auch nicht über eine Folge ohne Datei hinweg",
        AmStueck.folgeNach(nordlicht, "e3") { it.id != "e4" } == null)
    gleich("Folgen ohne Nummer ans Ende der Staffel", listOf("e1", "e2", "o"),
        AmStueck.folgenOrdnen(listOf(titel("o", "episode", "Ohne", 1, 0), titel("e2", "episode", "Zwei", 1, 2),
            titel("e1", "episode", "Eins", 1, 1))).map { it.id })
    pruefe("nach der letzten Folge nichts", AmStueck.folgeNach(nordlicht, "x1") == null)
    pruefe("unbekannte Folge: nichts", AmStueck.folgeNach(nordlicht, "gibtsnicht") == null)

    // Eine Liste: Film, Serie, Film ohne Datei, fertige Serie, leere Serie, Film.
    val alleGesehen = titel("se2", "series", "Fertig")
    val leer = titel("se3", "series", "Leer")
    val liste = listOf(
        titel("m1", "movie", "Die Bucht", gesehen = true),
        titel("se1", "series", "Nordlicht"),
        titel("m2", "movie", "Ohne Datei"),
        alleGesehen,
        leer,
        titel("m3", "movie", "Abspann"),
    )
    val serien = mapOf(
        "se1" to nordlicht,
        "se2" to sequenceOf(titel("f1", "episode", "Alt", 1, 1, gesehen = true)),
    )
    val folgenVon: (Item) -> Sequence<Item> = { serien[it.id] ?: emptySequence() }
    val spielbar: (Item) -> Boolean = { it.id != "m2" }

    val a = AmStueck.naechstes(liste, 0, folgenVon, spielbar)
    gleich("Liste: ein gesehener Film läuft trotzdem", "m1", a?.titel?.id)
    gleich("Liste: an erster Stelle", 0, a?.index)
    gleich("Liste: Film heisst wie der Film", "Die Bucht", a?.beschriftung)

    val b = AmStueck.naechstes(liste, 1, folgenVon, spielbar)
    gleich("Liste: Serie spielt ihre erste offene Folge", "e2", b?.titel?.id)
    gleich("Liste: und bleibt an ihrem Platz", 1, b?.index)
    gleich("Liste: Folge mit Serie und Nummer",
        "Nordlicht · Staffel 1, Folge 2: Die Mitte", b?.beschriftung)

    val c = AmStueck.naechstes(liste, 2, folgenVon, spielbar)
    gleich("Liste: ohne Datei, fertig und leer übersprungen", "m3", c?.titel?.id)
    gleich("Liste: am Ende der Liste", 5, c?.index)

    pruefe("Liste: nach dem letzten nichts mehr",
        AmStueck.naechstes(liste, 6, folgenVon, spielbar) == null)
    pruefe("leere Liste: nichts",
        AmStueck.naechstes(emptyList(), 0, folgenVon, spielbar) == null)
    gleich("Liste: ein Anfang vor null zählt als null", "m1",
        AmStueck.naechstes(liste, -3, folgenVon, spielbar)?.titel?.id)

    gleich("Beschriftung ohne Serie", "Staffel 2, Folge 1: Neu",
        AmStueck.beschriftung(titel("e4", "episode", "Neu", 2, 1), null))
    gleich("Beschriftung ohne Nummern", "Nordlicht: Pilot",
        AmStueck.beschriftung(titel("e9", "episode", "Pilot"), "Nordlicht"))
}

// ---------------------------------------------------------------- Spuren

/** Eine Spur, so wie der Server sie in files[].tracks schickt. */
private fun spur(index: Int, kind: String, sprache: String? = null, titel: String? = null,
                 kanaele: Int = 0, erzwungen: Boolean = false, hoer: Boolean = false,
                 extern: Boolean = false, bitmap: Boolean = false): Track =
    Track.from(Json.parse(JsonWriter.obj(
        "index" to index, "kind" to kind, "language" to sprache, "title" to titel,
        "channels" to kanaele, "forced" to erzwungen, "hearingImpaired" to hoer,
        "external" to extern, "bitmap" to bitmap)))

private fun spurenTests() {
    // Die Datei einer Folge: zwei Tonspuren, Untertitel in drei Fassungen,
    // Bild-Untertitel, eine .srt daneben.
    val spuren = listOf(
        spur(1, "audio", "de", kanaele = 6),
        spur(2, "audio", "en", titel = "Kommentar", kanaele = 2),
        spur(3, "subtitle", "de"),
        spur(4, "subtitle", "de", erzwungen = true),
        spur(5, "subtitle", "en", hoer = true),
        spur(6, "subtitle", "de", bitmap = true),
        spur(1000, "subtitle", "fr", extern = true),
    )

    // Anzeigenamen — dieselben wie im Browser und in der HLS-Liste.
    gleich("Name mit 5.1", "Deutsch (5.1)", spuren[0].anzeigename)
    gleich("Name mit Titel", "Englisch (Kommentar)", spuren[1].anzeigename)
    gleich("Name schlicht", "Deutsch", spuren[2].anzeigename)
    gleich("Name erzwungen", "Deutsch (erzwungen)", spuren[3].anzeigename)
    gleich("Name für Hörgeschädigte", "Englisch (für Hörgeschädigte)", spuren[4].anzeigename)
    gleich("Name Datei", "Französisch (Datei)", spuren[6].anzeigename)
    gleich("unbekannte Sprache in Grossbuchstaben", "XX", Spuren.sprache("xx"))
    gleich("ohne Sprache", "Unbekannt", Spuren.sprache(null))
    gleich("und ist auch unbekannt", "Unbekannt", Spuren.sprache("und"))
    gleich("Titel gleich Sprache wird nicht doppelt genannt", "Deutsch",
        spur(9, "audio", "de", titel = "deutsch").anzeigename)

    // Was angeboten wird: Bild-Untertitel nicht.
    gleich("Tonspuren", listOf(1, 2), Spuren.ton(spuren).map { it.index })
    gleich("Textspuren ohne Bitmap", listOf(3, 4, 5, 1000), Spuren.text(spuren).map { it.index })
    pruefe("wählbar", Spuren.waehlbar(spuren))
    pruefe("eine Tonspur, keine Untertitel: nichts zu wählen",
        !Spuren.waehlbar(listOf(spur(1, "audio", "de"), spur(6, "subtitle", "de", bitmap = true))))
    gleich("Stelle der Tonspur", 1, Spuren.tonPosition(spuren, 2))
    gleich("Stelle einer fremden Spur", -1, Spuren.tonPosition(spuren, 7))

    // Vorbelegen nach den gemerkten Sprachen.
    val ohne = Spuren.vorbelegen(spuren, emptyMap())
    gleich("ohne Prefs: Ton in der Sprache des Profils", 1, ohne.ton)
    gleich("ohne Prefs: erzwungene Untertitel zur ersten Tonspur", 4, ohne.untertitel)

    val englisch = Spuren.vorbelegen(spuren, mapOf("tonSprache" to "en"))
    gleich("gemerkte Tonsprache", 2, englisch.ton)
    // Englischer Ton, deutsches Profil: deutsche Untertitel (die vollständigen), wie im Browser.
    gleich("fremder Ton: Untertitel in der Profilsprache", 3, englisch.untertitel)
    pruefe("fremder Ton, Untertitel aus: keine",
        Spuren.vorbelegen(spuren, mapOf("tonSprache" to "en", "untertitel" to "aus")).untertitel == null)

    val mitText = Spuren.vorbelegen(spuren, mapOf("tonSprache" to "en", "untertitel" to "de"))
    gleich("gemerkte Untertitel: lieber die vollständige Spur", 3, mitText.untertitel)
    gleich("gemerkte Untertitel: nur erzwungen da, dann die", 4,
        Spuren.vorbelegen(spuren.filter { it.index != 3 }, mapOf("untertitel" to "de")).untertitel)
    // „aus" heisst: keine gewählten — die erzwungenen zur Tonsprache laufen
    // trotzdem, denn ohne sie versteht man die fremdsprachigen Stellen nicht.
    gleich("Untertitel aus: erzwungene laufen trotzdem mit", 4,
        Spuren.vorbelegen(spuren, mapOf("untertitel" to "aus")).untertitel)
    gleich("unbekannte Sprache gemerkt: nur die erzwungenen zur Tonsprache", 4,
        Spuren.vorbelegen(spuren, mapOf("tonSprache" to "ja", "untertitel" to "ja")).untertitel)
    // Fremde Untertitel nie von selbst: Ton Deutsch, Profil Deutsch, gemerkt Englisch.
    gleich("Ton in Profilsprache: gemerkte fremde Untertitel nicht", 4,
        Spuren.vorbelegen(spuren, mapOf("untertitel" to "en")).untertitel)
    // Profil auf Englisch: englischer Ton, keine Untertitel (es gibt keine erzwungenen auf Englisch).
    val englischesProfil = Spuren.vorbelegen(spuren, emptyMap(), eigen = "en")
    gleich("englisches Profil: englischer Ton", 2, englischesProfil.ton)
    pruefe("englisches Profil: keine Untertitel", englischesProfil.untertitel == null)
    // „Originalton": die als Original markierte Spur, sonst die erste.
    val mitOriginal = listOf(spur(1, "audio", "de"), spur(2, "audio", "en", titel = "Original"))
    gleich("Originalton: markierte Spur", 2,
        Spuren.vorbelegen(mitOriginal, mapOf("tonWahl" to "original")).ton)
    gleich("Originalton ohne Markierung: erste Spur", 1,
        Spuren.vorbelegen(spuren, mapOf("tonWahl" to "original")).ton)
    gleich("gemerkte Tonsprache schlägt Originalton", 2,
        Spuren.vorbelegen(spuren, mapOf("tonWahl" to "original", "tonSprache" to "en")).ton)
    gleich("unbekannte Tonsprache: Vorgabe", -1,
        Spuren.vorbelegen(spuren, mapOf("tonSprache" to "ja")).ton)
    pruefe("Bild-Untertitel werden nie vorbelegt",
        Spuren.vorbelegen(listOf(spur(6, "subtitle", "de", bitmap = true)),
            mapOf("untertitel" to "de")).untertitel == null)

    // Was in die Prefs kommt.
    gleich("Pref Ton", "en", Spuren.prefWertTon(spuren[1]))
    pruefe("Pref Ton ohne Sprache: nichts", Spuren.prefWertTon(spur(7, "audio")) == null)
    gleich("Pref Untertitel", "de", Spuren.prefWertUntertitel(spuren[3]))
    gleich("Pref Untertitel ohne Sprache", "und", Spuren.prefWertUntertitel(spur(8, "subtitle")))
    gleich("Pref Untertitel aus", "aus", Spuren.prefWertUntertitel(null))

    // Ton und Untertitel je Serie — wie im Browser unter „spuren:<Serie>".
    val serienPrefs = mapOf("spuren:se_1" to """{"ton":"en","ut":"en"}""", "untertitel" to "aus")
    val inSerie = Spuren.vorbelegen(spuren, serienPrefs, seriesId = "se_1")
    gleich("Serie: gemerkter Ton", 2, inSerie.ton)
    gleich("Serie: gemerkte Untertitel gelten, auch wenn das Profil „aus\" sagt", 5, inSerie.untertitel)
    gleich("andere Serie: Profil", 1, Spuren.vorbelegen(spuren, serienPrefs, seriesId = "se_2").ton)
    gleich("Film: Profil", 1, Spuren.vorbelegen(spuren, serienPrefs).ton)
    gleich("Serie mit „aus\": erzwungene laufen mit", 4,
        Spuren.vorbelegen(spuren, mapOf("spuren:se_1" to """{"ut":"aus"}""", "untertitel" to "de",
            "tonSprache" to "de"), seriesId = "se_1").untertitel)
    gleich("Serie nur mit Ton: Untertitel nach dem Profil", 3,
        Spuren.vorbelegen(spuren, mapOf("spuren:se_1" to """{"ton":"en"}"""), seriesId = "se_1").untertitel)
    pruefe("unlesbarer Serieneintrag: kein Absturz",
        Spuren.serienWahl(mapOf("spuren:se_1" to "kaputt{"), "se_1") == null)
    gleich("Ton in einer Serie merken", mapOf("spuren:se_1" to """{"ton":"en"}"""),
        Spuren.tonMerken(emptyMap(), "se_1", spuren[1]))
    gleich("Untertitel dazu: der Ton bleibt", mapOf("spuren:se_1" to """{"ton":"en","ut":"aus"}"""),
        Spuren.untertitelMerken(mapOf("spuren:se_1" to """{"ton":"en"}"""), "se_1", null))
    gleich("Film: ins Profil", mapOf("tonSprache" to "en"), Spuren.tonMerken(emptyMap(), null, spuren[1]))
    gleich("Film: Untertitel ins Profil", mapOf("untertitel" to "de"),
        Spuren.untertitelMerken(emptyMap(), "", spuren[2]))
    gleich("Ton ohne Sprache: nichts zu merken", emptyMap<String, String>(),
        Spuren.tonMerken(emptyMap(), "se_1", spur(7, "audio")))

    // Die Datei trägt ihre Spuren; eine ältere Antwort ohne bleibt lesbar.
    val datei = MediaFile.from(Json.parse("""
        {"id":"f1","itemId":"it_1","path":"/x/y.mkv","durationMs":2700000,
         "tracks":[{"index":1,"kind":"audio","language":"de","channels":2},
                   {"index":3,"kind":"subtitle","language":"de","forced":true}],
         "chapters":[{"index":0,"startMs":0,"endMs":60000,"title":"Intro","kind":"intro"},
                     {"index":1,"startMs":60000,"endMs":2600000,"kind":"normal"}]}
    """))
    gleich("Datei kennt Spuren", 2, datei.tracks.size)
    gleich("Datei kennt Kapitel", "intro", datei.chapters[0].kind)
    pruefe("Datei ohne Spuren", MediaFile.from(Json.parse("""{"id":"f2"}""")).tracks.isEmpty())

    // Die Adressen: Tonspur am Strom, Untertitel als WebVTT.
    val client = ApiClient("http://nas:8097", "TOKEN")
    client.medienSchluesselSetzen("KEY")
    val direkt = PlaybackPlan.from(Json.parse("""{"direct":true,"videoCodec":"h264"}"""))
    val umgewandelt = PlaybackPlan.from(Json.parse("""{"direct":false,"videoCodec":"h264"}"""))
    val mp4 = MediaFile.from(Json.parse("""{"id":"f1","container":"mp4"}"""))
    pruefe("Strom ohne Spur ohne Parameter", !client.streamUrl(mp4, direkt).contains("spur="))
    pruefe("Strom mit Spur", client.streamUrl(mp4, direkt, 2).contains("spur=2"))
    pruefe("HLS mit Spur", client.streamUrl(mp4, umgewandelt, 2).let {
        it.contains("/hls/master.m3u8") && it.contains("spur=2") })
    pruefe("direkt heisst direkt", client.istDirekt(mp4, direkt) && !client.istDirekt(mp4, umgewandelt))
    gleich("Untertitel-Adresse",
        "http://nas:8097/api/v1/stream/f1/subtitles/4.vtt?key=KEY", client.subtitleUrl("f1", 4))
    gleich("Standbild-Adresse", "http://nas:8097/api/v1/art/it_1/frame?key=KEY",
        client.frameUrl("it_1"))
}

// ---------------------------------------------------------------- Vorspann und Abspann

private fun markenTests() {
    val detail = ItemDetail.from(Json.parse("""
        {"item":{"id":"e1","kind":"episode","title":"Der Anfang","parentId":"s1"},
         "files":[],"intro":{"vonMs":30000,"bisMs":90000,"quelle":"serie"},
         "creditsMs":2500000,"seriesId":"se1"}
    """))
    gleich("Vorspann von", 30000L, detail.intro?.vonMs)
    pruefe("Vorspann von der Serie", detail.intro?.vonSerie == true)
    gleich("Abspann ab", 2500000L, detail.creditsMs)
    gleich("Serie der Folge", "se1", detail.seriesId)
    val film = ItemDetail.from(Json.parse("""
        {"item":{"id":"m1","kind":"movie","title":"Die Bucht"},"files":[],"creditsMs":0}
    """))
    pruefe("Film ohne Vorspann", film.intro == null)
    pruefe("creditsMs 0 heisst unbekannt", film.creditsMs == null)

    val intro = detail.intro
    pruefe("vor dem Vorspann nicht drin", !Marken.imVorspann(intro, 10_000))
    pruefe("ganz am Anfang noch nicht — sonst flackert es", !Marken.imVorspann(intro, 30_200))
    pruefe("im Vorspann", Marken.imVorspann(intro, 45_000))
    pruefe("kurz vor dem Ende nicht mehr", !Marken.imVorspann(intro, 89_500))
    pruefe("ohne Vorspann nie", !Marken.imVorspann(null, 45_000))
    pruefe("Spanne gültig", Marken.vorspannGueltig(30_000, 90_000))
    pruefe("Spanne rückwärts ungültig", !Marken.vorspannGueltig(90_000, 30_000))
    pruefe("Spanne zu lang ungültig", !Marken.vorspannGueltig(0, 11 * 60 * 1000))

    gleich("Abspann laut Kapitel", 2_500_000L, Marken.abspannAb(2_500_000, 2_700_000))
    gleich("Abspann ohne Kapitel: 40 s vor dem Ende", 2_660_000L, Marken.abspannAb(null, 2_700_000))
    gleich("Abspann ohne Dauer: unbekannt", 0L, Marken.abspannAb(null, 0))
    pruefe("vor dem Abspann nichts", !Marken.imAbspann(null, 2_700_000, 2_000_000))
    pruefe("zurückgespult: vor dem Abspann", Marken.vorAbspann(null, 1_800_000, 10_000) && !Marken.vorAbspann(null, 1_800_000, 1_795_000) && !Marken.vorAbspann(null, 0, 0))
    pruefe("im Abspann", Marken.imAbspann(null, 2_700_000, 2_670_000))
    pruefe("in den letzten zwei Sekunden nicht mehr — das Ende regelt das",
        !Marken.imAbspann(null, 2_700_000, 2_699_000))
    pruefe("ohne Dauer nie", !Marken.imAbspann(null, 0, 100))
    gleich("Countdown ist die Restzeit", 40, Marken.countdown(2_700_000, 2_660_000))
    gleich("Countdown mindestens zehn Sekunden", 10, Marken.countdown(2_700_000, 2_697_000))
}

// ---------------------------------------------------------------- Suche

private fun sucheTests() {
    val ergebnis = Suchergebnis.from(Json.parse("""
        {"items":[{"id":"it_1","kind":"movie","title":"Forrest Gump","year":1994},
                  {"id":"it_2","kind":"movie","title":"Apollo 13","year":1995}],
         "personen":[{"name":"Tom Hanks","anzahl":7,"itemId":"it_1","bild":"/api/v1/art/it_1/cast00"},
                     {"name":"Tom Hardy","anzahl":1}],
         "genres":["Drama"],
         "deutung":{"person":"Tom Hanks","jahrVon":1990,"jahrBis":1999}}
    """))
    gleich("Treffer", 2, ergebnis.items.size)
    gleich("Personen", "Tom Hanks", ergebnis.personen[0].name)
    gleich("Person: Anzahl als Text", "7 Titel", ergebnis.personen[0].anzahlText)
    gleich("Person: Anfangsbuchstabe", "T", ergebnis.personen[1].initial)
    pruefe("Person ohne Bild", ergebnis.personen[1].bild == null)
    gleich("Porträt-Adresse samt Schlüssel", "http://nas:8097/api/v1/art/it_1/cast00?key=KEY",
        ApiClient("http://nas:8097", "TOKEN").also { it.medienSchluesselSetzen("KEY") }
            .bildUrl(ergebnis.personen[0].bild))
    pruefe("ohne Bild keine Adresse", ApiClient("http://nas:8097", "TOKEN").bildUrl(null) == null)
    pruefe("ohne Anmeldung keine Adresse", ApiClient("http://nas:8097").bildUrl("/api/v1/art/x/cast00") == null)
    gleich("Genres", listOf("Drama"), ergebnis.genres)
    pruefe("gedeutet", ergebnis.deutung?.gedeutet == true)
    gleich("Trefferzeile", "2 Treffer · mit Tom Hanks · 1990–1999", ergebnis.trefferZeile)
    pruefe("nicht leer", !ergebnis.leer)

    gleich("Deutung nur Genre und Jahr", "Komödie · 2019",
        Deutung.from(Json.parse("""{"genre":"Komödie","jahrVon":2019,"jahrBis":2019}""")).beschreibung)
    gleich("Deutung mit Resttext", "Drama · „Bucht“",
        Deutung.from(Json.parse("""{"text":"Bucht","genre":"Drama"}""")).beschreibung)
    pruefe("blosser Text ist nicht gedeutet",
        !Deutung.from(Json.parse("""{"text":"Bucht"}""")).gedeutet)

    // Ohne Deutung steht nur die Zahl; ein Treffer in der Einzahl.
    val einer = Suchergebnis.from(Json.parse("""
        {"items":[{"id":"it_1","kind":"movie","title":"Die Bucht"}],"personen":[],"genres":[]}
    """))
    gleich("ein Treffer", "1 Treffer", einer.trefferZeile)
    pruefe("leeres Ergebnis",
        Suchergebnis.from(Json.parse("""{"items":[],"personen":[],"genres":[]}""")).leer)
    wirftFehler("Person ohne Namen") { PersonTreffer.from(Json.parse("""{"anzahl":1}""")) }

    // Filmreihen und eigene Sammlungen in der Suche. Eine Reihe ohne
    // Kennung fällt weg, statt die Suche scheitern zu lassen.
    val mitReihen = Suchergebnis.from(Json.parse("""
        {"items":[],"personen":[],"genres":[],
         "reihen":[{"id":"col_1","name":"Alien","source":"auto","anzahl":2,"items":[]},{"name":"kaputt"}],
         "sammlungen":[{"id":"sm_1","name":"Weltraum","sortierung":"hand","aufStart":false,"anzahl":5,
                        "bild":"/api/v1/art/sm_1/poster","items":[{"id":"it_1","kind":"movie","title":"Alien"}],
                        "regel":{"genre":"Science-Fiction"}}],
         "meintest":""}
    """))
    gleich("Reihen in der Suche", listOf("col_1"), mitReihen.reihen.map { it.id })
    gleich("Sammlung in der Suche", "Weltraum", mitReihen.sammlungen.single().name)
    gleich("Sammlung: Anzahl als Text", "5 Titel", mitReihen.sammlungen.single().anzahlText)
    pruefe("eine Reihe allein ist ein Treffer", !mitReihen.leer && mitReihen.hatReihenOderSammlungen)
    gleich("Bild einer Sammlung: ihr eigenes", "http://nas:8097/api/v1/art/sm_1/poster?key=KEY",
        ApiClient("http://nas:8097", "TOKEN").also { it.medienSchluesselSetzen("KEY") }
            .sammlungBildUrl(mitReihen.sammlungen.single()))
    val ohneBild = Sammlung.from(Json.parse("""{"id":"sm_2","name":"Leer","items":[]}"""))
    gleich("Sammlung ohne Anzahl zählt ihre Titel", 0, ohneBild.anzahl)
    pruefe("Sammlung ohne Bild und Titel: kein Bild",
        ApiClient("http://nas:8097", "TOKEN").sammlungBildUrl(ohneBild) == null)
    pruefe("älterer Server: keine Reihen",
        !Suchergebnis.from(Json.parse("""{"items":[],"personen":[],"genres":[]}""")).hatReihenOderSammlungen)

    // Vorspann und Abspann je Fassung; neue Quellen lesen sich wie die alten.
    val fassungen = ItemDetail.from(Json.parse("""
        {"item":{"id":"ep_1","kind":"episode","title":"X"},"files":[],
         "intro":{"vonMs":5000,"bisMs":65000,"quelle":"automatisch"},"creditsMs":2400000,
         "jeDatei":{"f_1":{"intro":{"vonMs":5000,"bisMs":65000,"quelle":"automatisch"},"creditsMs":2400000},
                    "f_2":{"intro":{"vonMs":7000,"bisMs":70000,"quelle":"folge"},"creditsMs":2500000},
                    "f_3":{}},
         "vonHand":"x"}
    """))
    gleich("Vorspann der zweiten Fassung", 7000L, fassungen.marken("f_2").intro?.vonMs)
    gleich("Abspann der zweiten Fassung", 2_500_000L, fassungen.marken("f_2").creditsMs)
    pruefe("Fassung ohne Marken", fassungen.marken("f_3").intro == null && fassungen.marken("f_3").creditsMs == null)
    gleich("unbekannte Datei: die Angaben oben", 5000L, fassungen.marken("f_9").intro?.vonMs)
    gleich("neue Quelle wird gelesen", "folge", fassungen.marken("f_2").intro?.quelle)

    // Bildschirmzeit eines Kinderprofils.
    val bz = Bildschirmzeit.from(Json.parse("""
        {"aktiv":true,"erlaubt":true,"genutztMinuten":35,"budgetMinuten":60,"restMinuten":25,"von":"16:00","bis":"19:00"}
    """))
    gleich("Bildschirmzeit: Rest", "Heute noch 25 Min.", bz.hauptzeile)
    gleich("Bildschirmzeit: Zeile darunter", "35 von 60 Min. gebraucht · heute 16:00 bis 19:00", bz.nebenzeile)
    val schluss = Bildschirmzeit.from(Json.parse("""{"aktiv":true,"erlaubt":false,"genutztMinuten":60,"meldung":"Für heute ist die Zeit um."}"""))
    gleich("Bildschirmzeit: Satz des Servers", "Für heute ist die Zeit um.", schluss.hauptzeile)
    val frei = Bildschirmzeit.from(Json.parse("""{"aktiv":true,"erlaubt":true,"genutztMinuten":10}"""))
    gleich("Bildschirmzeit ohne Grenze", "Heute ohne Grenze", frei.hauptzeile)
    pruefe("ohne Grenze und Fenster keine Zeile darunter", frei.nebenzeile == null)
    pruefe("Profil ohne Regel", !Bildschirmzeit.from(Json.parse("""{"aktiv":false}""")).aktiv)

    // Der Stand einer Serie auf der Karte — nur die eigenen Folgen.
    val serie = Item.from(Json.parse("""
        {"id":"se1","kind":"series","title":"Nordlicht","gesehen":4,"folgen":10,"progress":40}
    """))
    gleich("Serienstand", "4 von 10 Folgen", serie.serienStand)
    gleich("alle gesehen", "alle 10 Folgen gesehen",
        Item.from(Json.parse("""{"id":"se1","kind":"series","title":"N","gesehen":10,"folgen":10,"finished":true}"""))
            .serienStand)
    pruefe("nichts gesehen: kein Stand",
        Item.from(Json.parse("""{"id":"se1","kind":"series","title":"N","folgen":10}""")).serienStand == null)
    pruefe("ein Film hat keinen Serienstand",
        Item.from(Json.parse("""{"id":"m1","kind":"movie","title":"N","gesehen":1,"folgen":1}""")).serienStand == null)
}

// ---------------------------------------------------------------- Adressen

private fun adressTests() {
    gleich("ftp ist keine Adresse für Bobcine", null, ApiClient.normalizeAddress("ftp://nas"))
    gleich("file ist keine Adresse für Bobcine", null, ApiClient.normalizeAddress("file://nas/film"))
    gleich("HTTP gross geschrieben", "http://nas:8097", ApiClient.normalizeAddress("HTTP://nas"))
    gleich("HTTPS gross geschrieben", "https://nas", ApiClient.normalizeAddress("HTTPS://nas"))
    val faelle = listOf(
        "192.168.1.20" to "http://192.168.1.20:8097",
        "192.168.1.20:8097" to "http://192.168.1.20:8097",
        "bobcine.local" to "http://bobcine.local:8097",
        "  bobcine.local:8097  " to "http://bobcine.local:8097",
        "http://nas:9000" to "http://nas:9000",
        "https://bobcine.example.com" to "https://bobcine.example.com",
        "http://nas:8097/irgendwo" to "http://nas:8097",
    )
    for ((eingabe, erwartet) in faelle) {
        gleich("Adresse „$eingabe“", erwartet, ApiClient.normalizeAddress(eingabe))
    }
    for (unsinn in listOf("", "   ", "http://")) {
        pruefe("Unsinn „$unsinn“ wird abgelehnt", ApiClient.normalizeAddress(unsinn) == null)
    }
}

// ---------------------------------------------------------------- Anzeige

private fun anzeigeTests() {
    gleich("Laufzeit lang", "1 Std. 58 Min.", Item.duration(7_080_000))
    gleich("Laufzeit kurz", "48 Min.", Item.duration(2_880_000))

    pruefe("MP4 geht direkt", DeviceProfile.playsDirectly("mp4"))
    pruefe("MKV geht direkt (ExoPlayer liest Matroska)", DeviceProfile.playsDirectly("MKV"))
    pruefe("AVI geht nicht direkt", !DeviceProfile.playsDirectly("avi"))
    pruefe("nichts geht nicht direkt", !DeviceProfile.playsDirectly(null))

    val q = DeviceProfile.current.query()
    pruefe("Gerät nennt Codecs", !q["codecs"].isNullOrEmpty())
    pruefe("Gerät nennt Höhe", !q["maxHeight"].isNullOrEmpty())
}

// ---------------------------------------------------------------- Server

/**
 * Der Durchstich: derselbe Weg, den die App auf dem Telefon geht.
 *
 * Hier zeigt sich, ob Pfade, Feldnamen und Fehlerbehandlung wirklich zum
 * Server passen — und nicht nur zu dem, was ich mir darunter vorgestellt habe.
 */
private fun serverTests(adresse: String) {
    val client = ApiClient(ApiClient.normalizeAddress(adresse)!!)

    val hello = client.hello()
    pruefe("Server meldet sich (Lumen oder Bobcine)", hello.istBobcine)
    pruefe("Server ist eingerichtet", hello.setUp)
    println("  Server " + hello.version)

    // Seit v0.1.44 ist Bobcine proprietär; der Server nennt seine Lizenz
    // als SPDX-Kennung und keine Fundstelle des Quelltexts mehr.
    pruefe("Server nennt seine Lizenz", hello.license == "LicenseRef-Bobcine-Proprietary")
    println("  Lizenz " + hello.license)

    val profile = client.profiles()
    pruefe("es gibt Profile", profile.isNotEmpty())
    val besitzer = profile.first()

    // Falscher Code muss scheitern — und zwar mit der Meldung des Servers.
    try {
        client.unlock(besitzer.id, "falsch", "Testgerät")
        fehler.add("falscher Code wurde angenommen")
        geprueft++
    } catch (e: BobcineException.Server) {
        geprueft++
        pruefe("falscher Code gibt 401", e.status == 401)
    }

    val konto = client.unlock(besitzer.id, "einsehrgutespasswort", "Testgerät")
    pruefe("angemeldet", client.isSignedIn)
    pruefe("Besitzer erkannt", konto.isOwner)

    val me = client.me()
    gleich("Konto stimmt", konto.id, me.account.id)
    pruefe("Grenzen gelesen", me.limits.maxStreams > 0)

    val reihen = client.home()
    pruefe("Startseite hat Reihen", reihen.isNotEmpty())
    val titel = reihen.flatMap { it.items }.firstOrNull { it.kind == "movie" }
    pruefe("mindestens ein Film", titel != null)

    if (titel != null) {
        val detail = client.item(titel.id)
        gleich("Titelseite", titel.id, detail.item.id)
        pruefe("Beschreibung da", !detail.item.overview.isNullOrEmpty())
        pruefe("Poster da", detail.item.poster != null)

        val datei = detail.playable
        pruefe("abspielbare Datei", datei != null)

        if (datei != null) {
            val plan = client.plan(datei.id)
            pruefe("Abspielplan", plan.videoCodec.isNotEmpty())
            // Vor dem Abspielen: frischer Medienschlüssel. Das Token
            // gehört in keine Adresse.
            client.wiedergabeVorbereiten(datei.id)
            val adresseStrom = client.streamUrl(datei, plan)
            pruefe("Strom-Adresse enthält den Schlüssel", adresseStrom.contains("key="))
            pruefe("Strom-Adresse ohne Token", !adresseStrom.contains("token=") &&
                !adresseStrom.contains(client.token!!))
            pruefe("Strom-Adresse zeigt auf die Datei", adresseStrom.contains(datei.id))
            println("  Wiedergabe: ${if (plan.direct) "direkt" else "umwandeln (${plan.reason})"}")
        }

        // Mein Stand — und die Gegenprobe, dass er wirklich ankommt.
        client.saveProgress(titel.id, 90.0, 3600.0)
        val nachher = client.item(titel.id).item
        pruefe("Fortschritt gespeichert", nachher.resumeMs in 89_000..91_000)

        client.addToWatchlist(titel.id)
        pruefe("auf der Merkliste", client.item(titel.id).item.onList)
        client.removeFromWatchlist(titel.id)
        pruefe("von der Merkliste runter", !client.item(titel.id).item.onList)

        client.markFinished(titel.id)
        pruefe("als gesehen markiert", client.item(titel.id).item.finished)
        client.clearFinished(titel.id)
        pruefe("Haken zurückgenommen", !client.item(titel.id).item.finished)

        client.rate(titel.id, 4, shared = false)
        gleich("Bewertung gespeichert", 4, client.item(titel.id).item.myRating)
        pruefe("Bewertung bleibt privat", client.item(titel.id).sharedRatings.isEmpty())
    }

    val suche = client.items(search = "gibtsganzsicherniemals")
    gleich("Suche ohne Treffer", 0, suche.size)

    // Das Raster mit Genre-Knöpfen und die eigenen Geräte — beides holt
    // der Browser genauso.
    val seite = client.seite("movie", limit = 2)
    pruefe("Seite: höchstens zwei Titel", seite.items.size <= 2)
    pruefe("Seite: Gesamtzahl passt", seite.gesamt >= seite.items.size)
    gleich("Seite: weiter, wenn mehr da ist", seite.gesamt > seite.items.size, seite.weiter)
    if (seite.weiter) {
        val zweite = client.seite("movie", limit = 2, offset = seite.naechsterOffset)
        pruefe("zweite Seite beginnt dahinter", zweite.offset == seite.naechsterOffset)
        pruefe("zusammen nichts doppelt", seite.mit(zweite).items.map { it.id }.toSet().size ==
            seite.mit(zweite).items.size)
    }
    seite.genres.firstOrNull()?.let { g ->
        val gefiltert = client.seite("movie", genre = g)
        pruefe("Genre-Filter: alles mit dem Genre", gefiltert.items.all { g in it.genres })
        gleich("Genre-Filter: die Knöpfe bleiben alle", seite.genres, gefiltert.genres)
    }
    val geraete = client.devices()
    pruefe("das eigene Gerät steht in der Liste", geraete.any { it.name == "Testgerät" })

    val wunsch = client.wish("Ein Testwunsch")
    pruefe("Wunsch angelegt", wunsch.title == "Ein Testwunsch")
    pruefe("Wunsch ist meiner", wunsch.mine)
    pruefe("Wunsch in der Liste", client.wishes().any { it.id == wunsch.id })

    // Der Ablauf von „nichts eingerichtet" bis zur Mediathek, so wie die
    // App ihn geht.
    ablaufTests(adresse)

    // Verwaltung gibt es auf Android nicht mehr — die Gegenprobe bleibt:
    // abgemeldet kommt man an nichts heran, was eine Anmeldung braucht.
    client.signOut()
    pruefe("abgemeldet", !client.isSignedIn)
    try {
        client.devices()
        fehler.add("Geräteliste ohne Anmeldung erreichbar")
        geprueft++
    } catch (e: BobcineException) {
        geprueft++
    }
}

// ---------------------------------------------------------------- Ablauf

/** Der Weg durch die Schritte, die ein Mensch beim ersten Start geht. */
private fun ablaufTests(adresse: String) {
    val ablage = MemoryTokenStore()
    val fuehrung = SessionController(ablage)

    fuehrung.start()
    pruefe("ohne Adresse wird nach dem Server gefragt",
        fuehrung.stage is Stage.NeedsServer)

    fuehrung.useServer("ganz.sicher.kein.server.invalid")
    val gescheitert = fuehrung.stage
    pruefe("unerreichbarer Server wird gemeldet", gescheitert is Stage.NeedsServer)
    pruefe("mit einer Begründung",
        (gescheitert as? Stage.NeedsServer)?.message?.isNotEmpty() == true)

    fuehrung.useServer(adresse)
    val gewaehlt = fuehrung.stage
    pruefe("eingerichteter Server führt zur Profilwahl", gewaehlt is Stage.ChoosingProfile)
    pruefe("Adresse gemerkt", ablage.serverUrl != null)

    val karten = (gewaehlt as Stage.ChoosingProfile).profiles
    pruefe("Profile da", karten.isNotEmpty())

    val besitzer = karten.first()
    fuehrung.chooseProfile(besitzer)
    pruefe("geschütztes Profil fragt nach dem Code",
        if (besitzer.needsCode) fuehrung.stage is Stage.Unlocking else true)

    fuehrung.unlock(besitzer, "falsch")
    pruefe("falscher Code meldet einen Fehler", fuehrung.lastError != null)
    pruefe("und meldet nicht „abgemeldet“",
        fuehrung.lastError?.contains("abgelaufen") != true &&
        fuehrung.lastError?.contains("gilt nicht mehr") != true)

    fuehrung.unlock(besitzer, "einsehrgutespasswort")
    pruefe("richtiger Code führt hinein", fuehrung.stage is Stage.SignedIn)
    pruefe("Token gemerkt", ablage.token != null)
    pruefe("Besitzer erkannt", fuehrung.isOwner)

    // Neu starten mit gemerktem Token: es darf nicht wieder gefragt werden.
    val zweiteSitzung = SessionController(ablage)
    zweiteSitzung.start()
    pruefe("gemerktes Token trägt über einen Neustart",
        zweiteSitzung.stage is Stage.SignedIn)

    // Ein ungültiges Token darf nicht in eine Sackgasse führen.
    val kaputt = MemoryTokenStore(serverUrl = ablage.serverUrl, token = "UNFUG")
    val dritte = SessionController(kaputt)
    dritte.start()
    pruefe("ungültiges Token führt zurück zur Profilwahl",
        dritte.stage is Stage.ChoosingProfile)
    pruefe("und wird weggeräumt", kaputt.token == null)

    // Einstellungen ändern. Steht hier, weil dieser Weg als einziger PATCH
    // benutzt — und PATCH kennt HttpURLConnection auf Android nicht. Die
    // App schickt stattdessen POST, und der Server nimmt beides entgegen.
    // Ohne diesen Test wäre genau das ungeprüft geblieben.
    val vorher = fuehrung.client.me().prefs["autoplay"]
    val gewechselt = if (vorher == "0") "1" else "0"
    val nachAenderung = fuehrung.client.updatePrefs(mapOf("autoplay" to gewechselt))
    gleich("Einstellung geändert", gewechselt, nachAenderung.prefs["autoplay"])
    gleich("und sie bleibt auch nach erneutem Nachfragen",
        gewechselt, fuehrung.client.me().prefs["autoplay"])
    // Wieder zurück, damit der Testlauf nichts hinterlässt.
    fuehrung.client.updatePrefs(mapOf("autoplay" to (vorher ?: "1")))

    fuehrung.signOut()
    pruefe("abgemeldet führt zur Profilwahl", fuehrung.stage is Stage.ChoosingProfile)
    pruefe("Token weg", ablage.token == null)
}

private fun uhrTests() {
    gleich("Uhr null", "0:00", clock(0.0))
    gleich("Uhr Minuten", "1:12", clock(72.0))
    gleich("Uhr Stunden", "1:24:07", clock(5047.0))
    gleich("Uhr Unfug", "0:00", clock(Double.NaN))
    gleich("Uhr unendlich", "0:00", clock(Double.POSITIVE_INFINITY))
}

// ---------------------------------------------------------------- Lizenz

/** Der Server nennt seine Lizenz als SPDX-Kennung. Ein Server bis v0.1.43
 *  schickte daneben noch „sourceUrl" (AGPL) — die App liest das nicht mehr
 *  und kommt mit beidem zurecht, auch ganz ohne Lizenz (sehr alte Server). */
private fun lizenzTests() {
    gleich("proprietäre Lizenz wird gelesen", "LicenseRef-Bobcine-Proprietary",
        Hello.from(Json.parse("""{"server":"Lumen","license":"LicenseRef-Bobcine-Proprietary"}""")).license)
    gleich("alter Server mit sourceUrl stört nicht", "AGPL-3.0-only",
        Hello.from(Json.parse("""{"server":"Lumen","license":"AGPL-3.0-only","sourceUrl":"https://example.org/x"}""")).license)
    gleich("ohne Lizenz bleibt leer", null, Hello.from(Json.parse("""{"server":"Lumen"}""")).license)
}

// ---------------------------------------------------------------- Drittsoftware

private fun drittsoftwareTests() {
    val d = Drittsoftware.lesen("""
        {"bibliotheken":[
          {"gruppe":"com.squareup.okhttp3","artefakt":"okhttp","fassung":"4.12.0","name":"okhttp",
           "url":"https://square.github.io/okhttp/",
           "lizenzen":[{"name":"The Apache Software License, Version 2.0","url":"https://www.apache.org/licenses/LICENSE-2.0.txt","texte":["Apache-2.0"]}],
           "hinweise":[{"datei":"okhttp3/internal/publicsuffix/NOTICE","text":"h1"}]},
          {"gruppe":"androidx.core","artefakt":"core","fassung":"1.15.0","name":"Core",
           "url":"","lizenzen":[{"name":"Apache-2.0","url":"javascript:alert(1)","texte":["Apache-2.0","Fehlt"]}],
           "hinweise":[]}],
         "lizenztexte":{"Apache-2.0":"Apache License\nVersion 2.0"},
         "hinweistexte":{"h1":"Public Suffix List, MPL-2.0"}}
    """)
    gleich("Drittsoftware: zwei Bibliotheken", 2, d.bibliotheken.size)
    gleich("Drittsoftware: nach Namen sortiert", "Core", d.bibliotheken[0].name)
    val ok = d.bibliotheken[1]
    gleich("Drittsoftware: Kennung", "com.squareup.okhttp3:okhttp 4.12.0", ok.kennung)
    gleich("Drittsoftware: Hinweis aus hinweistexte", "Public Suffix List, MPL-2.0", ok.hinweise.single().text)
    gleich("Drittsoftware: Lizenztext da", listOf("Apache-2.0"), ok.texte(d.lizenztexte).map { it.first })
    gleich("Drittsoftware: unbekannter Text fällt weg", 1, d.bibliotheken[0].texte(d.lizenztexte).size)
    gleich("Drittsoftware: kein javascript-Link", null, d.bibliotheken[0].lizenzen[0].sichereUrl)
    pruefe("Drittsoftware: https-Link bleibt", ok.lizenzen[0].sichereUrl != null)
    gleich("Drittsoftware: kaputtes Asset → leer", 0, Drittsoftware.lesen("{kaputt").bibliotheken.size)
    gleich("Drittsoftware: fehlendes Asset → leer", 0, Drittsoftware.lesen(null).bibliotheken.size)
}

private fun reiheTeilTests() {
    fun detail(zusatz: String) = ItemDetail.from(Json.parse("""
        {"item":{"id":"it_1","libraryId":"lib_1","kind":"movie","title":"Teil zwei",
                 "matchState":"matched","addedAt":"2026-10-23T13:35:52.1+02:00"},
         "files":[],"sharedRatings":[]$zusatz}
    """))
    gleich("reiheTeil gelesen", ReiheTeil(2, 5), detail(""","reiheTeil":{"nummer":2,"gesamt":5}""").reiheTeil)
    gleich("reiheTeil fehlt", null, detail("").reiheTeil)
    gleich("reiheTeil unsinnig", null, detail(""","reiheTeil":{"nummer":6,"gesamt":5}""").reiheTeil)
    gleich("reiheTeil von 1", null, detail(""","reiheTeil":{"nummer":1,"gesamt":1}""").reiheTeil)
    pruefe("maschinell übersetzt", detail(""","beschreibungMaschinell":true""").beschreibungMaschinell)
    pruefe("maschinell übersetzt (älterer Server)", detail(""","overviewMaschinell":"deepl"""").beschreibungMaschinell)
    pruefe("nicht maschinell", !detail("").beschreibungMaschinell)
}

// ---------------------------------------------------------------- Pinnen

/** Der Fingerabdruck wird abgetippt oder aus der Verwaltung kopiert — mit
 *  Doppelpunkten, in Grossbuchstaben, mit Leerzeichen. Alles soll gehen,
 *  aber nichts Falsches soll durchrutschen. */
private fun pinTests() {
    val echt = "60:62:a4:8f:38:e8:ea:99:e9:62:26:ef:27:d8:f4:d1:" +
               "eb:91:ea:94:85:17:3c:45:7e:4a:4d:03:bc:91:f2:81"
    val blank = echt.replace(":", "")

    gleich("Doppelpunkte fallen weg", blank, Pinnen.saubern(echt))
    gleich("Grossbuchstaben werden klein", blank, Pinnen.saubern(echt.uppercase()))
    gleich("Leerzeichen stoeren nicht", blank, Pinnen.saubern("  $echt  "))
    gleich("ohne Eingabe nichts", null, Pinnen.saubern(null))
    gleich("leer ist nichts", null, Pinnen.saubern(""))
    gleich("zu kurz wird abgelehnt", null, Pinnen.saubern("60:62:a4"))
    gleich("etwas anderes als Hex wird abgelehnt", null, Pinnen.saubern("z".repeat(64)))

    // Derselbe Vergleichswert steht im Swift-Test. Weichen die beiden ab,
    // passt ein Fingerabdruck aus der Verwaltung auf einem der beiden
    // Geraete nicht — und niemand kaeme darauf, warum.
    //   echo -n bobcine | sha256sum
    gleich("SHA-256 wie ueberall sonst",
        "706fcc52659b60541159666f70f19a542158dce03d474ac5f0844de7291835d6",
        java.security.MessageDigest.getInstance("SHA-256")
            .digest("bobcine".toByteArray()).joinToString("") { "%02x".format(it) })
    pruefe("gleiche Zeichenketten gelten als gleich", Pinnen.gleichLang(blank, blank))
    pruefe("ein abweichendes Zeichen faellt auf",
        !Pinnen.gleichLang(blank, blank.dropLast(1) + "0"))
    pruefe("verschiedene Laengen fallen auf", !Pinnen.gleichLang(blank, blank.dropLast(2)))

    // Ohne brauchbaren Fingerabdruck gibt es keine Pruefung — dann gilt
    // die uebliche. Es darf auf keinen Fall eine herauskommen, die alles
    // durchwinkt.
    gleich("ohne Fingerabdruck keine Pruefung", null, Pinnen.pruefer(null))
    gleich("mit Unsinn keine Pruefung", null, Pinnen.pruefer("keinfingerabdruck"))
    pruefe("mit Fingerabdruck eine Pruefung", Pinnen.pruefer(echt) != null)
    // Die Namenspruefung winkt bewusst durch — der Fingerabdruck hat die
    // Gegenstelle schon bewiesen. Festhalten, dass sie nur zusammen mit
    // der Fabrik herauskommt: einzeln waere sie gefaehrlich.
    pruefe("die Namenspruefung gilt fuer jeden Namen",
        Pinnen.pruefer(echt)!!.namenspruefung.verify("irgendwas.example", null))
    // Der TrustManager (fuer OkHttp) prueft genauso: ein fremdes
    // Zertifikat faellt durch, ohne Kette sowieso.
    val tm = Pinnen.pruefer(echt)!!.vertrauen
    pruefe("der TrustManager lehnt eine leere Kette ab",
        try { tm.checkServerTrusted(emptyArray(), "RSA"); false }
        catch (e: java.security.cert.CertificateException) { true })

    // Bildlader und Abspieler bekommen die Pruefung nur fuer den eigenen
    // Server — und nur verschluesselt. Ein Bild von TMDb muss sich weiter
    // oeffentlich ausweisen.
    val c = ApiClient("https://nas.example:8920")
    gleich("ohne Fingerabdruck keine Pruefung fuer Bilder", null,
        c.pruefungFuer("https://nas.example:8920/api/v1/bild"))
    c.pinnen(echt)
    pruefe("eigener Server: Pruefung",
        c.pruefungFuer("https://nas.example:8920/api/v1/stream/1/master.m3u8?key=x") != null)
    pruefe("Name in Grossbuchstaben: derselbe Server",
        c.pruefungFuer("https://NAS.example:8920/api/v1/x") != null)
    gleich("anderer Anschluss: keine Pruefung", null, c.pruefungFuer("https://nas.example:443/x"))
    gleich("anderer Rechner: keine Pruefung", null, c.pruefungFuer("https://image.tmdb.org/t/p/w500/a.jpg"))
    gleich("unverschluesselt: keine Pruefung", null, c.pruefungFuer("http://nas.example:8920/x"))
    gleich("Unsinn: keine Pruefung", null, c.pruefungFuer("::nichts"))
    val ohnePort = ApiClient("https://nas.example")
    ohnePort.pinnen(echt)
    pruefe("443 ausdruecklich oder nicht: derselbe Anschluss",
        ohnePort.pruefungFuer("https://nas.example:443/x") != null)
    gleich("http-Server bekommt nie eine Pruefung", null,
        ApiClient("http://nas.example:8097").also { it.pinnen(echt) }.pruefungFuer("http://nas.example:8097/x"))
}

// ---------------------------------------------------------------- Verwaltung

/** Vollzugriff: was das Konto darüber sagt. */
private fun verwaltungTests() {
    // Ein älterer Server kennt isAdmin nicht: dann darf, wer Besitzer ist.
    val alt = Account.from(Json.parse("""
        {"id":"acc_1","name":"Alex","avatar":"av-a","isOwner":true,"isKid":false,
         "lockKind":"password","disabled":false}
    """))
    pruefe("ohne isAdmin gilt isOwner", alt.isAdmin)
    gleich("ohne adminLock keine Sperre", "none", alt.adminLock)
    pruefe("und damit auch keine zu öffnen", !alt.hatVerwaltungssperre)
    pruefe("ohne Gruppe keine Gruppe", alt.groupName == null)

    // Ein Mitverwalter: nicht Besitzer, aber Verwaltung — über die Gruppe.
    val mit = Account.from(Json.parse("""
        {"id":"acc_2","name":"Mara","avatar":"av-b","isOwner":false,"isKid":false,
         "lockKind":"pin","disabled":false,"groupId":"grp_1","groupName":"Eltern",
         "isAdmin":true,"adminLock":"totp"}
    """))
    pruefe("Mitverwalter darf in die Verwaltung", mit.isAdmin && !mit.isOwner)
    gleich("Gruppe", "Eltern", mit.groupName)
    gleich("Sperre", "totp", mit.adminLock)
    pruefe("Sperre ist zu öffnen", mit.hatVerwaltungssperre)

    // Ein gewöhnliches Mitglied: der Server schickt isAdmin ausdrücklich falsch.
    val normal = Account.from(Json.parse("""
        {"id":"acc_3","name":"Jonas","isOwner":false,"isAdmin":false}
    """))
    pruefe("Haushalt darf nicht in die Verwaltung", !normal.isAdmin)

}

/**
 * Das Pinnen gegen den wirklich laufenden Server.
 *
 * Die Pruefungen oben rechnen nur mit Zeichenketten. Ob die Verbindung
 * danach auch wirklich steht oder wirklich scheitert, zeigt sich erst an
 * einem Server mit selbst ausgestelltem Zertifikat — und genau der Fall
 * ist der Grund, warum es das Pinnen ueberhaupt gibt.
 */
private fun pinServerTests(httpsAdresse: String, fingerabdruck: String) {
    println("Gegen den verschluesselten Eingang: $httpsAdresse")

    // 1. Mit dem richtigen Fingerabdruck geht es.
    val richtig = ApiClient(ApiClient.normalizeAddress(httpsAdresse)!!)
    richtig.pinnen(fingerabdruck)
    try {
        val hello = richtig.hello()
        pruefe("mit dem richtigen Fingerabdruck kommt man durch", hello.istBobcine)
    } catch (e: Exception) {
        fehler.add("mit dem richtigen Fingerabdruck: ${e.message}")
        geprueft++
    }

    // 2. Mit einem abgewandelten nicht. Genau das soll das Pinnen leisten:
    //    ein anderes Zertifikat ist ein anderer Server.
    val blank = Pinnen.saubern(fingerabdruck)!!
    val verdreht = blank.dropLast(1) + (if (blank.last() == '0') '1' else '0')
    val falsch = ApiClient(ApiClient.normalizeAddress(httpsAdresse)!!)
    falsch.pinnen(verdreht)
    wirftFehler("ein abgewandelter Fingerabdruck wird abgewiesen") { falsch.hello() }

    // 3. Ganz ohne gilt die gewoehnliche Pruefung — und die schlaegt bei
    //    einem selbst ausgestellten Zertifikat fehl. Wichtig: sie schlaegt
    //    fehl und winkt nicht still durch.
    val ohne = ApiClient(ApiClient.normalizeAddress(httpsAdresse)!!)
    wirftFehler("ohne Fingerabdruck wird ein eigenes Zertifikat abgewiesen") { ohne.hello() }
}

// ---------------------------------------------------------------- Abzeichen, Technik, Profil

private fun titel(json: String): Item = Item.from(Json.parse(json))

private fun abzeichenTests() {
    val neu = titel("""{"id":"a","title":"A","neu":true,"neueFolgen":12,"qualitaet":"4K","hdr":"DV"}""")
    gleich("Neue Serie heisst Neu, nicht 12 neue Folgen", "Neu", neu.abzeichenLinks)
    gleich("4K und Dolby Vision rechts", listOf("4K", "Dolby Vision"), neu.abzeichenRechts)

    val eine = titel("""{"id":"b","title":"B","neueFolgen":1,"qualitaet":"HD","hdr":"HDR10"}""")
    gleich("Eine neue Folge", "Neue Folge", eine.abzeichenLinks)
    gleich("HD ist kein Abzeichen, HDR10 schon", listOf("HDR10"), eine.abzeichenRechts)

    val drei = titel("""{"id":"c","title":"C","neueFolgen":3}""")
    gleich("Drei neue Folgen", "3 neue Folgen", drei.abzeichenLinks)

    val nichts = titel("""{"id":"d","title":"D"}""")
    gleich("Ohne Angaben kein Abzeichen links", null, nichts.abzeichenLinks)
    pruefe("Ohne Angaben keins rechts", nichts.abzeichenRechts.isEmpty())
    gleich("Kanäle gelesen", 6, titel("""{"id":"e","title":"E","kanaele":6}""").kanaele)

    // Ähnliche Titel und Besetzung auf der Titelseite.
    val d = ItemDetail.from(Json.parse("""{"item":{"id":"m","title":"M","kind":"movie"},
        "cast":[{"name":"Alex Muster","rolle":"Hauptrolle","bild":"/api/v1/art/m/cast00"},{"name":"Bo"}],
        "similar":[{"id":"s1","title":"S1","neu":true},{"id":"s2","title":"S2"}]}"""))
    gleich("Zwei aus der Besetzung", 2, d.cast.size)
    gleich("Rolle gelesen", "Hauptrolle", d.cast[0].rolle)
    gleich("Ohne Bild null", null, d.cast[1].bild)
    gleich("Ähnliche gelesen", listOf("s1", "s2"), d.similar.map { it.id })
    pruefe("Ähnliche tragen Abzeichen", d.similar[0].neu)
    val alt = ItemDetail.from(Json.parse("""{"item":{"id":"m","title":"M"}}"""))
    pruefe("Älterer Server: keine Besetzung, keine Ähnlichen", alt.cast.isEmpty() && alt.similar.isEmpty())
}

private fun technikTests() {
    val datei = MediaFile.from(Json.parse("""{"id":"f","hdr":"HDR10","tracks":[
        {"index":1,"kind":"audio","language":"de","channels":6},
        {"index":2,"kind":"audio","language":"en","channels":2},
        {"index":3,"kind":"audio","language":"und","channels":2},
        {"index":4,"kind":"subtitle","language":"de"},
        {"index":5,"kind":"subtitle","language":"en","bitmap":true}]}"""))
    val film = titel("""{"id":"m","title":"M","qualitaet":"4K","hdr":"HDR10"}""")
    val zeile = Technik.abzeichen(film, datei, direkt = true)
    gleich("Technik-Zeile",
        listOf("4K", "HDR10", "5.1", "DE · EN", "Untertitel DE", "Direkt abspielbar"),
        zeile.map { it.text })
    pruefe("Untertitel mit Symbol", zeile.first { it.text.startsWith("Untertitel") }.untertitel)
    gleich("Direkt ist grün", "gut", zeile.last().art)
    gleich("Umgewandelt ist blau", "Wird umgewandelt",
        Technik.abzeichen(film, datei, direkt = false).last().text)
    pruefe("Ohne Plan kein Urteil",
        Technik.abzeichen(film, datei, direkt = null).none { it.art != "normal" })
    val ab12 = titel("""{"id":"m","title":"M","year":2010,"qualitaet":"4K","hdr":"HDR10","ageYears":12}""")
    gleich("Ausgeschrieben: Freigabe vorn, Sprachen als Wort",
        listOf("ab 12", "4K", "HDR10", "5.1", "Deutsch · Englisch", "Untertitel Deutsch"),
        Technik.abzeichen(ab12, datei, null, ausgeschrieben = true).map { it.text })
    gleich("Eckdaten ohne Freigabe", "2010", Titelseite.eckdaten(ab12, mitAlter = false))
    val englisch = MediaFile.from(Json.parse("""{"id":"g","tracks":[
        {"index":1,"kind":"audio","language":"en","channels":2}]}"""))
    val deutsch = MediaFile.from(Json.parse("""{"id":"h","tracks":[
        {"index":1,"kind":"audio","language":"de","channels":2}]}"""))
    gleich("Zwei Fassungen: beide Sprachen, die gewählte zuerst", "DE · EN",
        Technik.abzeichen(film, deutsch, null, listOf(deutsch, englisch)).first { "·" in it.text }.text)
    gleich("Stereo", "Stereo", Technik.tonName(2))
    gleich("7.1", "7.1", Technik.tonName(8))
    gleich("Mono nichts", null, Technik.tonName(1))
    pruefe("Ohne Datei und Qualität nichts",
        Technik.abzeichen(titel("""{"id":"x","title":"X"}"""), null, null).isEmpty())
    gleich("Ohne Datei: Kanäle aus der Karte", listOf("HD", "Stereo"),
        Technik.abzeichen(titel("""{"id":"x","title":"X","qualitaet":"HD","kanaele":2}"""), null, null)
            .map { it.text })
}

private fun untertitelStilTests() {
    val leer = UntertitelStil.aus(emptyMap())
    gleich("Vorgabe normal", "normal", leer.groesse)
    pruefe("Vorgabe mit Hintergrund", leer.hintergrund)
    gleich("Normal wie Media3", UntertitelStil.GRUNDGROESSE, leer.textAnteil)
    val gross = UntertitelStil.aus(mapOf("utGroesse" to "gross", "utHintergrund" to "0"))
    pruefe("Gross ist grösser", gross.textAnteil > leer.textAnteil)
    pruefe("Ohne Hintergrund", !gross.hintergrund)
    pruefe("Klein ist kleiner", UntertitelStil.aus(mapOf("utGroesse" to "klein")).textAnteil < leer.textAnteil)
    gleich("Unbekannte Grösse wird normal", "normal", UntertitelStil.aus(mapOf("utGroesse" to "riesig")).groesse)
}

private fun profilbildTests() {
    gleich("Zwölf Figuren", 12, Figuren.reihenfolge.size)
    gleich("Figur gefunden", "eule", Profilbild.figur("fig-eule")?.name)
    gleich("Farbe ist keine Figur", null, Profilbild.figur("av-b"))
    gleich("Unbekannte Figur", null, Profilbild.figur("fig-einhorn"))
    pruefe("Bild erkannt", Profilbild.istBild("bild") && !Profilbild.istBild("av-a"))
    gleich("Kreis als Pfad", "M9 13a1 1 0 1 0 2 0a1 1 0 1 0 -2 0z", Figuren.kreis(10.0, 13.0, 1.0))
    gleich("Kleiner Kreis", "M8.7 13a0.8 0.8 0 1 0 1.6 0a0.8 0.8 0 1 0 -1.6 0z", Figuren.kreis(9.5, 13.0, 0.8))
    gleich("Server bestimmt die Auswahl", listOf("wal", "fuchs"),
        Figuren.angeboten(listOf("wal", "unbekannt", "fuchs")).map { it.name })
    gleich("Ohne Liste alle", 12, Figuren.angeboten(emptyList()).size)
    // Jeder Pfad nur aus SVG-Befehlen und Zahlen.
    pruefe("Pfade sauber", Figuren.reihenfolge.all { f ->
        f.formen.all { it.pfad.matches(Regex("[MmLlHhVvCcSsAaZz0-9 .,-]+")) } })

    val c = ApiClient("http://nas:8097", "tok")
    gleich("Profilbild-Adresse ohne Schlüssel", "http://nas:8097/api/v1/avatar/acc_1?v=5",
        c.profilbildUrl("acc_1", "bild", 5))
    gleich("Profilbild vor der Anmeldung ohne alles", "http://nas:8097/api/v1/avatar/acc_1?v=5",
        ApiClient("http://nas:8097").profilbildUrl("acc_1", "bild", 5))
    c.medienSchluesselSetzen("k")
    gleich("Profilbild angemeldet mit Schlüssel", "http://nas:8097/api/v1/avatar/acc_1?key=k&v=5",
        c.profilbildUrl("acc_1", "bild", 5))
    gleich("Ohne eigenes Bild keine Adresse", null, c.profilbildUrl("acc_1", "fig-wal"))
    pruefe("Vorschau mit Schlüssel", c.vorschauUrl("it_1")?.endsWith("/api/v1/art/it_1/vorschau?key=k") == true)

    val me = Me.from(Json.parse("""{"account":{"id":"a","name":"Alex","avatar":"fig-wal"},
        "neuigkeiten":3,"figuren":["fuchs","eule"]}"""))
    gleich("Ungelesene aus /me", 3, me.neuigkeiten)
    gleich("Figuren aus /me", listOf("fuchs", "eule"), me.figuren)
    gleich("Specials", "Specials", AmStueck.staffelName(titel("""{"id":"s0","title":"Staffel 0","seasonNo":0}""")))
    gleich("Staffel", "Staffel 2", AmStueck.staffelName(titel("""{"id":"s2","title":"Staffel 2","seasonNo":2}""")))
}

private fun neuigkeitenTests() {
    val n = Neuigkeiten.from(Json.parse("""{"eintraege":[
        {"art":"folgen","itemId":"se_1","titel":"Nordlicht","text":"2 neue Folgen","at":"2026-10-29T09:20:40.5+01:00","anzahl":2},
        {"art":"neu","titel":"12 neue Titel","text":"zuletzt: X","at":"2026-10-20T08:00:00Z","anzahl":12}],
        "ungelesen":1,"gelesenBis":"2026-10-25T00:00:00Z"}"""))
    gleich("Zwei Einträge", 2, n.eintraege.size)
    gleich("Ungelesen", 1, n.ungelesen)
    pruefe("Erster ist neu", n.istNeu(n.eintraege[0]))
    pruefe("Zweiter ist gelesen", !n.istNeu(n.eintraege[1]))
    gleich("Ohne Titel-Kennung null", null, n.eintraege[1].itemId)
    pruefe("ohne Liste nicht klappbar", !n.eintraege[1].klappbar)
    val mitListe = Neuigkeiten.from(Json.parse("""{"eintraege":[{"art":"neu","titel":"5 neue Titel","text":"x",
        "at":"2026-10-20T08:00:00Z","anzahl":5,"titelListe":[{"id":"a","title":"A","kind":"movie","poster":"/p/a"},
        {"id":"b","title":"B","kind":"series"}]}],"ungelesen":0}""")).eintraege[0]
    pruefe("mit Liste klappbar", mitListe.klappbar)
    gleich("Liste gelesen", listOf("a", "b"), mitListe.titelListe.map { it.id })
    gleich("weitere", 3, mitListe.weitere)
    pruefe("einzelner Titel klappt nicht", !mitListe.copy(itemId = "x").klappbar)
    val nie = Neuigkeiten.from(Json.parse("""{"eintraege":[{"art":"neu","titel":"T","text":"x","at":"2026-10-20T08:00:00Z"}],
        "ungelesen":1,"gelesenBis":"0001-01-01T00:00:00Z"}"""))
    pruefe("Nie gelesen: alles neu", nie.istNeu(nie.eintraege[0]))
    gleich("Kurzes Datum", "29. Okt.", Zeitpunkt.kurz("2026-10-29T09:20:40+01:00", java.time.ZoneId.of("Europe/Zurich")))
    gleich("Kaputtes Datum leer", "", Zeitpunkt.kurz("gestern"))
}

// ---------------------------------------------------------------- Titelseite, Raster, Einladung

// ---------------------------------------------------------------- Fassungen und Teile

private fun datei(json: String) = MediaFile.from(Json.parse(json))

private fun fassungenTests() {
    // „American Psycho (2000)": MKV in 1080p und AVI in 400p — zwei Fassungen.
    // Der Server schickt sie schon geordnet, die beste vorn.
    val mkv = datei("""{"id":"mkv","path":"/f/American Psycho (2000).mkv","partNo":1,"container":"mkv",
        "height":1080,"sizeBytes":7900000000,"durationMs":6120000,"preferred":true}""")
    val avi = datei("""{"id":"avi","path":"/f/American Psycho (2000).avi","partNo":1,"container":"avi",
        "height":400,"sizeBytes":700000000,"durationMs":6120000}""")
    val weg = datei("""{"id":"weg","partNo":1,"height":2160,"missing":true}""")
    gleich("partNo gelesen", 1, mkv.partNo)
    pruefe("preferred gelesen", mkv.preferred && !avi.preferred)
    gleich("ohne partNo: Teil 1", 1, datei("""{"id":"x"}""").partNo)

    gleich("Fassungen ohne fehlende", listOf("mkv", "avi"), Fassungen.liste(listOf(mkv, avi, weg)).map { it.id })
    pruefe("zwei Fassungen: fragen", Fassungen.mehrere(listOf(mkv, avi)))
    pruefe("eine Fassung: nicht fragen", !Fassungen.mehrere(listOf(mkv, weg)))
    gleich("Name 1080p", "1080p · MKV · 7.9 GB", Fassungen.name(mkv))
    gleich("Name klein, in MB", "400p · AVI · 700 MB", Fassungen.name(avi))
    gleich("4K", "4K", Fassungen.aufloesung(2160))
    gleich("720p", "720p", Fassungen.aufloesung(720))
    gleich("ohne Höhe nichts", null, Fassungen.aufloesung(null))
    gleich("ganze GB ohne Komma", "8 GB", Fassungen.groesse(8_000_000_000L))
    gleich("winzig: 1 MB", "1 MB", Fassungen.groesse(1234L))
    gleich("ohne Grösse nichts", "1080p", Fassungen.name(datei("""{"id":"y","height":1080}""")))

    gleich("gewählte Datei", "avi", Fassungen.datei(listOf(mkv, avi), "avi")?.id)
    gleich("ohne Wahl: die erste", "mkv", Fassungen.datei(listOf(mkv, avi), null)?.id)
    gleich("Wahl fehlt: die erste vorhandene", "mkv", Fassungen.datei(listOf(weg, mkv), "weg")?.id)

    // Defekte Dateien (leer, gesperrt, kaputt) sind keine Fassung, kein
    // Standard und nicht „playable" — auch wenn ein älterer Server sie vorn schickt.
    val kaputt = datei("""{"id":"kaputt","partNo":1,"height":2160,"container":"mkv","defekt":"kaputt"}""")
    gleich("defekt gelesen", "kaputt", kaputt.defekt)
    gleich("ohne defekt: null", null, mkv.defekt)
    pruefe("defekt nicht nutzbar", !kaputt.nutzbar && mkv.nutzbar)
    gleich("Fassungen ohne defekte", listOf("mkv", "avi"), Fassungen.liste(listOf(kaputt, mkv, avi)).map { it.id })
    pruefe("defekt + eine: nicht fragen", !Fassungen.mehrere(listOf(kaputt, avi)))
    gleich("Standard überspringt defekte", "mkv", Fassungen.datei(listOf(kaputt, mkv), null)?.id)
    gleich("defekte Wahl: Standard", "mkv", Fassungen.datei(listOf(kaputt, mkv), "kaputt")?.id)
    gleich("playable ohne defekte", "avi",
        ItemDetail.from(Json.parse("""{"item":{"id":"m","title":"M"},"files":[
            {"id":"kaputt","partNo":1,"defekt":"leer"},{"id":"avi","partNo":1}]}""")).playable?.id)
    gleich("Edition gelesen", "Director's Cut", datei("""{"id":"e","edition":"Director's Cut"}""").edition)

    val einzeln = Fassungen.teile(listOf(mkv, avi), avi)
    pruefe("Fassungen sind keine Teile", !einzeln.mehrere)
    gleich("eine Datei: Stelle wie gegeben", FilmTeile.Stelle(0, 0.0, 300.0), einzeln.stelle(300.0))
    gleich("eine Datei: keine Beschriftung", null, einzeln.beschriftung(0))

    // „Apocalypse Now (1979) a/b/c.avi": ein Film in drei Teilen.
    val a = datei("""{"id":"a","partNo":1,"durationMs":3000000}""")
    val b = datei("""{"id":"b","partNo":2,"durationMs":2000000}""")
    val c = datei("""{"id":"c","partNo":3,"durationMs":1000000}""")
    val teile = Fassungen.teile(listOf(c, a, b), a)
    gleich("Teile der Reihe nach", listOf("a", "b", "c"), teile.dateien.map { it.id })
    gleich("Dauer aller Teile", 6000.0, teile.gesamtSekunden)
    gleich("Anfang: Teil 1", FilmTeile.Stelle(0, 0.0, 0.0), teile.stelle(0.0))
    gleich("mitten in Teil 1", FilmTeile.Stelle(0, 0.0, 2999.0), teile.stelle(2999.0))
    gleich("genau an der Grenze: Teil 2", FilmTeile.Stelle(1, 3000.0, 0.0), teile.stelle(3000.0))
    gleich("in Teil 3", FilmTeile.Stelle(2, 5000.0, 600.0), teile.stelle(5600.0))
    gleich("hinter dem Ende: von vorn", FilmTeile.Stelle(0, 0.0, 0.0), teile.stelle(5998.0))
    gleich("Teil 2 beginnt nach Teil 1", 3000.5, teile.weiterAb(0))
    gleich("weiterAb landet in Teil 2", 1, teile.stelle(teile.weiterAb(0)).teil)
    gleich("weiterAb landet in Teil 3", 2, teile.stelle(teile.weiterAb(1)).teil)
    gleich("Beschriftung", "Teil 2 von 3", teile.beschriftung(1))
    pruefe("Teil 3 ist der letzte", teile.istLetzter(2) && !teile.istLetzter(1))
    gleich("vor Teil 3", 5000.0, teile.vorher(2))
    // Fehlt Teil 2, läuft nur Teil 1 — wie im Browser.
    gleich("Lücke: bis dahin", listOf("a"), Fassungen.teile(listOf(a, c), a).dateien.map { it.id })
    // Wer mit Teil 2 beginnt (etwa weil Teil 1 fehlt), spielt ihn allein.
    gleich("nur Teil 2", listOf("b"), Fassungen.teile(listOf(b), b).dateien.map { it.id })
}

private fun wunschTests() {
    val w = { j: String -> Wish.from(Json.parse(j)) }
    gleich("neu gewünscht", "Wunsch an den Besitzer geschickt",
        w("""{"id":"w","title":"Dune","state":"open","mine":true}""").rueckmeldung)
    gleich("schon eigen", "Das hast du dir schon gewünscht",
        w("""{"id":"w","title":"Dune","state":"open","mine":true,"vorhanden":true}""").rueckmeldung)
    gleich("angeschlossen", "Schon gewünscht – du bist jetzt mit dabei",
        w("""{"id":"w","title":"Dune","state":"open","mine":false,"dabei":true,"vorhanden":true}""").rueckmeldung)
    gleich("eigener offener: löschen", WunschWeg.LOESCHEN, w("""{"id":"w","title":"D","state":"open","mine":true}""").wegArt)
    gleich("eigener in Arbeit: nichts", null, w("""{"id":"w","title":"D","state":"working","mine":true}""").wegArt)
    gleich("angeschlossen: austreten", WunschWeg.AUSTRETEN, w("""{"id":"w","title":"D","state":"working","dabei":true}""").wegArt)
    gleich("fremder: nichts", null, w("""{"id":"w","title":"D","state":"open"}""").wegArt)
}

/** Issue #3: fehlende Filme einer Reihe — tolerant lesen, Reihenfolge, Hinweis, Wunsch, Poster. */
private fun reiheFehlendTests() {
    // Alter Server: keine Felder — es bleibt bei den vorhandenen Filmen.
    val alt = Reihe.from(Json.parse("""{"id":"r","name":"R","anzahl":2,
        "items":[{"id":"a","title":"A"},{"id":"b","title":"B"}]}"""))
    gleich("alt: keine fehlenden", 0, alt.fehlend.size)
    gleich("alt: keine Reihenfolge", null, alt.reihenfolge)
    gleich("alt: Einträge wie items", listOf("a", "b"), alt.eintraege.map { it.schluessel })
    pruefe("alt: alle vorhanden", alt.eintraege.all { it is ReihenEintrag.Vorhanden })

    val r = Reihe.from(Json.parse("""{"id":"col_1","name":"47 Ronin","source":"tmdb","anzahl":2,
        "items":[{"id":"it_1","title":"47 Ronin"},{"id":"it_3","title":"Eigener"},{"id":"it_2","title":"Teil 3"}],
        "reihenfolge":["it_1","tmdb:1234","it_2","tmdb:5678","tmdb:999","it_weg"],
        "fehlend":[
          {"tmdbId":1234,"titel":"47 Ronin 2","originaltitel":"Blade of the 47 Ronin","jahr":2022,
           "erscheint":"2022-10-25","erschienen":true,"poster":"/api/v1/collections/col_1/fehlend/1234/poster",
           "beschreibung":"","wunsch":null},
          {"tmdbId":5678,"titel":"47 Ronin 4","jahr":0,"erscheint":"2027-03-05","erschienen":false,
           "poster":"","wunsch":{"id":"w_abc","state":"working"}},
          {"titel":"ohne Kennung"},
          {"tmdbId":"999","titel":"","originaltitel":"Nur Original","erschienen":false,"erscheint":""}
        ]}"""))
    gleich("anzahl bleibt", 2, r.anzahl)
    gleich("unlesbarer fehlender fällt weg", 3, r.fehlend.size)
    gleich("Reihenfolge zusammengeführt", listOf("it_1", "tmdb:1234", "it_2", "tmdb:5678", "tmdb:999", "it_3"),
        r.eintraege.map { it.schluessel })
    val f1 = r.fehlend[0]
    gleich("fehlend: Titel", "47 Ronin 2", f1.titel)
    gleich("fehlend: Titelzeile", "47 Ronin 2 (2022)", f1.titelZeile)
    gleich("fehlend: Hinweis erschienen", "Nicht vorhanden", f1.hinweis)
    gleich("fehlend: ohne Wunsch", null, f1.wunschText)
    gleich("fehlend: kein Poster bei leer", null, r.fehlend[1].poster)
    gleich("fehlend: Erscheint am", "Erscheint am 5.3.2027", r.fehlend[1].hinweis)
    gleich("fehlend: Wunsch in Arbeit", "Gewünscht · in Arbeit", r.fehlend[1].wunschText)
    gleich("fehlend: Titelzeile ohne Jahr", "47 Ronin 4", r.fehlend[1].titelZeile)
    gleich("fehlend: Kennung als Text", 999L, r.fehlend[2].tmdbId)
    gleich("fehlend: Originaltitel statt leerem Titel", "Nur Original", r.fehlend[2].titel)
    gleich("fehlend: ohne Datum", "Noch nicht erschienen", r.fehlend[2].hinweis)
    gleich("Wunsch offen", "Gewünscht", WunschStand("w", "open").text)
    gleich("Wunsch abgelehnt (declined)", "Gewünscht · abgelehnt", WunschStand("w", "declined").text)
    gleich("Wunsch abgelehnt (rejected)", "Gewünscht · abgelehnt", WunschStand("w", "rejected").text)
    gleich("Wunsch erfüllt", "Gewünscht · erfüllt", WunschStand("w", "done").text)
    gleich("Wunsch aus Antwort", WunschStand("w_1", "open"),
        WunschStand.aus(Wish.from(Json.parse("""{"id":"w_1","title":"X","state":"open","mine":true}"""))))
    // Doppelte Schlüssel in der Reihenfolge: nur einmal.
    gleich("doppelt nur einmal", listOf("a", "b"),
        ReihenEintrag.zusammenfuehren(alt.items, emptyList(), listOf("a", "a", "b")).map { it.schluessel })
    // Fehlende ohne Reihenfolge (eigenwilliger Server): hinten an, nichts geht verloren.
    gleich("fehlend ohne Reihenfolge hinten", listOf("a", "b", "tmdb:1234"),
        ReihenEintrag.zusammenfuehren(alt.items, listOf(f1), null).map { it.schluessel })
    // Leere Reihenfolge wie fehlende.
    gleich("leere Reihenfolge", listOf("a", "b"),
        Reihe.from(Json.parse("""{"id":"r","name":"R","items":[{"id":"a","title":"A"},{"id":"b","title":"B"}],
            "reihenfolge":[]}""")).eintraege.map { it.schluessel })

    // Datum in der Sprache der Oberfläche.
    val vorher = Texte.sprache
    try {
        Texte.uebersetzer = object : Uebersetzer {
            override fun text(k: Tx, args: Array<out Any?>) = when (k) {
                Tx.MUSTER_DATUM -> "M/d/yyyy"
                Tx.REIHE_ERSCHEINT_AM -> "Coming %1\$s"
                else -> k.vorgabe
            }.let { Texte.formatieren(it, args) }
            override fun mehrzahl(k: TxN, anzahl: Int, args: Array<out Any?>) = k.mehr
        }
        Texte.sprache = "en-US"
        gleich("Erscheint en-US", "Coming 3/5/2027", r.fehlend[1].hinweis)
    } finally {
        Texte.uebersetzer = null
        Texte.sprache = vorher
    }

    // Poster: Server-Adresse, Schlüssel, Breite.
    val c = ApiClient("http://nas:8097", "tok")
    c.medienSchluesselSetzen("k")
    gleich("fehlend: Poster ohne Breite", "http://nas:8097/api/v1/collections/col_1/fehlend/1234/poster?key=k",
        c.fehlendPosterUrl(f1, breite = null))
    gleich("fehlend: Poster mit Breite", "http://nas:8097/api/v1/collections/col_1/fehlend/1234/poster?key=k&w=342",
        c.fehlendPosterUrl(f1, breite = 300))
    gleich("fehlend: ohne Poster keine Adresse", null, c.fehlendPosterUrl(r.fehlend[1]))

    // Wünschen gegen einen kleinen Testserver: Felder, und 409 „schon da".
    val server = com.sun.net.httpserver.HttpServer.create(java.net.InetSocketAddress("127.0.0.1", 0), 0)
    val koerper = mutableListOf<String>()
    server.createContext("/api/v1/wishes") { ex ->
        val k = ex.requestBody.readBytes().toString(Charsets.UTF_8)
        synchronized(koerper) { koerper.add(k) }
        if ("\"9999\"" in k) fakeAntwort(ex, 409, """{"error":"Steht schon in der Bibliothek.","code":"schon_da","itemId":"it_9"}""")
        else fakeAntwort(ex, 200, """{"id":"w_neu","title":"47 Ronin 2","state":"open","mine":true}""")
    }
    server.start()
    try {
        val api = ApiClient("http://127.0.0.1:${server.address.port}", "TOKEN")
        val a = api.wuenschen(f1.titel, f1.jahr, art = "movie", tmdbId = f1.tmdbId, originaltitel = f1.originaltitel)
        gleich("gewünscht: Kennung", "w_neu", a.wunsch?.id)
        val body = Json.parse(koerper.last())
        gleich("Wunsch: Titel", "47 Ronin 2", body["title"].text)
        gleich("Wunsch: Jahr", 2022, body["year"].int)
        gleich("Wunsch: Art", "movie", body["art"].text)
        gleich("Wunsch: TMDb als Text", "1234", body["tmdbId"].text)
        gleich("Wunsch: Originaltitel", "Blade of the 47 Ronin", body["originaltitel"].text)
        val da = api.wuenschen("X", art = "movie", tmdbId = 9999)
        gleich("409 schon da: Titel", "it_9", da.schonDa?.itemId)
        api.wuenschen("Nur Name")
        gleich("ohne Kennung: keine TMDb-Felder", null, Json.parse(koerper.last())["tmdbId"])
    } finally {
        server.stop(0)
    }
}

private fun specialTests() {
    val sp = titel("""{"id":"e","title":"The Last Watch","kind":"episode","seasonNo":0,"episodeNo":1001}""")
    pruefe("Special ab 1000 ohne Nummer", sp.specialOhneNummer)
    gleich("Special: keine Nummer in der Liste", "", sp.folgenNummer)
    gleich("Special: Kennung", "Special", Titelseite.folgenKennung(sp))
    gleich("Special: Als Nächstes", "Serie · Special: The Last Watch", AmStueck.beschriftung(sp, "Serie"))
    val echt = titel("""{"id":"e","title":"Pilot","kind":"episode","seasonNo":0,"episodeNo":2}""")
    pruefe("echtes S00E02 hat eine Nummer", !echt.specialOhneNummer)
    gleich("echtes S00E02: Nummer", "2", echt.folgenNummer)
    gleich("echtes S00E02: Kennung", "Staffel 0, Folge 2", Titelseite.folgenKennung(echt))
    pruefe("Staffel 1 Folge 1001 ist kein Special",
        !titel("""{"id":"e","title":"X","kind":"episode","seasonNo":1,"episodeNo":1001}""").specialOhneNummer)
    pruefe("special ohne Nummer gemeldet",
        titel("""{"id":"e","title":"X","kind":"episode","seasonNo":0,"special":true}""").specialOhneNummer)
}

private fun qualitaetTests() {
    gleich("Stufen bis 1080p", listOf("1080", "720", "480", "360"), Qualitaet.stufenFuer(1080).map { it.id })
    gleich("Stufen 4K", 5, Qualitaet.stufenFuer(2160).size)
    gleich("Stufen 400p", listOf("360"), Qualitaet.stufenFuer(400).map { it.id })
    gleich("unbekannte Höhe wie 1080p", 4, Qualitaet.stufenFuer(null).size)
    gleich("gemerkt und da", "720", Qualitaet.wirksam("720", 1080))
    gleich("gemerkt, aber über der Quelle: Auto", "auto", Qualitaet.wirksam("1080", 400))
    gleich("Original bleibt", "original", Qualitaet.wirksam("original", 400))
    gleich("nichts gemerkt: Auto", "auto", Qualitaet.wirksam(null, 1080))
    val basis = DeviceProfile.fallback
    val p720 = Qualitaet.profil("720", 1080, basis)
    gleich("720p: maxHeight", 720, p720.maxHeight)
    gleich("720p: maxBitrate", "4000000", p720.query()["maxBitrate"])
    gleich("Auto: Profil unverändert", basis, Qualitaet.profil("auto", 1080, basis))
    gleich("Auto: keine Bitrate", null, basis.query()["maxBitrate"])
    val orig = Qualitaet.profil("original", 1080, basis)
    gleich("Original: Grenze aufgehoben", 4320, orig.maxHeight)
    gleich("Original: keine Bitrate", null, orig.query()["maxBitrate"])
    gleich("Name 1080", "1080p · 8 Mbit/s", Qualitaet.name("1080"))
    gleich("Name 4K", "4K · 20 Mbit/s", Qualitaet.name("2160"))
    gleich("Name Original", "Original", Qualitaet.name("original"))
    gleich("Name Auto", "Auto", Qualitaet.name("auto"))

    // Fassungsnamen wie im Player des Browsers.
    val en = datei("""{"id":"en","partNo":1,"height":1080,"container":"mkv","sizeBytes":8000000000,
        "tracks":[{"index":1,"kind":"audio","language":"en","channels":6}]}""")
    val de = datei("""{"id":"de","partNo":1,"height":1080,"container":"mkv","sizeBytes":4000000000,
        "tracks":[{"index":1,"kind":"audio","language":"de","channels":2}]}""")
    val dc = datei("""{"id":"dc","partNo":1,"height":720,"container":"mp4","edition":"Director's Cut"}""")
    gleich("Fassungsnamen", listOf("1080p · Englisch · MKV", "1080p · Deutsch · MKV", "720p · MP4 · Director's Cut"),
        Fassungen.namen(listOf(en, de, dc)))
    val zwilling = datei("""{"id":"z","partNo":1,"height":1080,"container":"mkv","sizeBytes":4000000000,
        "tracks":[{"index":1,"kind":"audio","language":"en","channels":2}]}""")
    gleich("gleiche Namen: mit Grösse", listOf("1080p · Englisch · MKV · 8 GB", "1080p · Englisch · MKV · 4 GB"),
        Fassungen.namen(listOf(en, zwilling)))
    gleich("ohne alles: Fassung N", listOf("Fassung 1"), Fassungen.namen(listOf(datei("""{"id":"x"}"""))))

    // Ton und Untertitel nach Sprache in die neue Fassung übernehmen.
    val alt = listOf(spur(1, "audio", "de"), spur(2, "audio", "en"), spur(3, "subtitle", "de"), spur(4, "subtitle", "en"))
    val neu = listOf(spur(0, "audio", "en"), spur(5, "audio", "de"), spur(7, "subtitle", "en"), spur(8, "subtitle", "fr"))
    gleich("Ton Englisch übernommen", 0, Spuren.uebernehmen(alt, Spuren.Wahl(2, null), neu, Spuren.Wahl(5, 8)).ton)
    gleich("Untertitel aus bleibt aus", null, Spuren.uebernehmen(alt, Spuren.Wahl(2, null), neu, Spuren.Wahl(5, 8)).untertitel)
    gleich("Untertitel Englisch übernommen", 7, Spuren.uebernehmen(alt, Spuren.Wahl(1, 4), neu, Spuren.Wahl(-1, null)).untertitel)
    gleich("Untertitel-Sprache fehlt: Vorbelegung", 8, Spuren.uebernehmen(alt, Spuren.Wahl(1, 3), neu, Spuren.Wahl(-1, 8)).untertitel)
    gleich("ohne Wahl: erste Tonspur zählt", 5, Spuren.uebernehmen(alt, Spuren.Wahl(-1, null), neu, Spuren.Wahl(-1, null)).ton)
}

private fun titelseiteTests() {
    val film = titel("""{"id":"m","title":"M","kind":"movie","year":2019,"ageYears":12,
        "runtimeMs":7080000,"genres":["Drama","Thriller","Krimi"],"imdbRating":7.8,"imdbVotes":12345,
        "resumeMs":4324000}""")
    gleich("Meta-Zeile wie im Browser",
        "2019 · ab 12 · 1 Std. 58 Min. · Drama · Thriller · Krimi · IMDb 7.8 (12’345)",
        Titelseite.metaZeile(film))
    gleich("TMDb in der Meta-Zeile", "2019 · TMDb 75 %",
        Titelseite.metaZeile(titel("""{"id":"t","title":"T","year":2019,"tmdbRating":75,"tmdbVotes":1200}""")))
    gleich("TMDb-Stimmen gelesen", 1200, titel("""{"id":"t","title":"T","tmdbRating":75,"tmdbVotes":1200}""").tmdbVotes)
    gleich("TMDb 0 zählt nicht", null, titel("""{"id":"t","title":"T","tmdbRating":0}""").tmdbRating)
    pruefe("Stand über einer Minute", Titelseite.hatStand(film))
    gleich("Weiter bei", "Weiter bei 1:12:04", Titelseite.abspielText(film))
    val frisch = titel("""{"id":"n","title":"N","resumeMs":30000}""")
    gleich("Unter einer Minute: Ansehen", "Ansehen", Titelseite.abspielText(frisch))
    pruefe("und kein Von vorn", !Titelseite.hatStand(frisch))
    gleich("ohne alles leer", "", Titelseite.metaZeile(titel("""{"id":"x","title":"X"}""")))

    val serie = titel("""{"id":"s","title":"S","kind":"series","gesehen":3,"folgen":10}""")
    gleich("Serie angefangen", "Weiterschauen", Titelseite.serienText(serie))
    gleich("Serie neu", "Ansehen", Titelseite.serienText(titel("""{"id":"t","title":"T","kind":"series"}""")))
    gleich("Serie: angefangene Folge zählt",
        "Weiterschauen", Titelseite.serienText(titel("""{"id":"t","title":"T","kind":"series"}"""),
            listOf(titel("""{"id":"e","title":"E","progress":30}"""))))
    pruefe("Serienstand in der Meta-Zeile", Titelseite.metaZeile(serie).endsWith("3 von 10 Folgen"))

    val folge = titel("""{"id":"e","title":"E","kind":"episode","runtimeMs":2880000,"premiered":"2019-04-14"}""")
    gleich("Folgenzeile", "48 Min. · 14.4.2019", Titelseite.folgenZeile(folge))
    gleich("Erstausstrahlung gelesen", "2019-04-14", folge.premiered)
    gleich("Datum mit Uhrzeit", "1.12.2020", Titelseite.datum("2020-12-01T00:00:00Z"))
    gleich("Unsinn als Datum", null, Titelseite.datum("bald"))
    gleich("Folge angefangen", "Weiter", Titelseite.folgenKnopf(titel("""{"id":"e","title":"E","progress":40}""")))
    gleich("Folge gesehen", "Ansehen",
        Titelseite.folgenKnopf(titel("""{"id":"e","title":"E","progress":40,"finished":true}""")))

    val datei = MediaFile.from(Json.parse("""{"id":"f","path":"/m/Film (2019).mkv","height":1080,
        "videoCodec":"hevc","hdr":"HDR10","sizeBytes":4200000000}"""))
    gleich("Dateizeile", "1080p · hevc · HDR10 · 4.2 GB", Titelseite.dateiZeile(datei))
    gleich("Dateiname ohne Pfad", "Film (2019).mkv", datei.fileName)
    gleich("fehlende Datei", "fehlt",
        Titelseite.dateiZeile(MediaFile.from(Json.parse("""{"id":"g","missing":true}"""))))
    gleich("Tausender klein", "999", Titelseite.tausender(999))
    gleich("Tausender gross", "1’234’567", Titelseite.tausender(1234567))

    // Specials: der Server lässt die Nummer 0 weg.
    val ohneNummer = titel("""{"id":"s0","title":"Staffel 0","kind":"season"}""")
    gleich("Staffel ohne Nummer heisst Specials", "Specials", AmStueck.staffelName(ohneNummer))
    gleich("Specials ans Ende", listOf("s1", "s2", "s0"), AmStueck.staffelnOrdnen(listOf(ohneNummer,
        titel("""{"id":"s2","title":"Staffel 2","seasonNo":2}"""),
        titel("""{"id":"s1","title":"Staffel 1","seasonNo":1}"""))).map { it.id })

    // Filmreihe: Knopf, Unterzeile, eigenes Bild.
    val reihe = Reihe.from(Json.parse("""{"id":"col_1","name":"Dune","source":"tmdb","anzahl":3,
        "poster":"/api/v1/art/col_1/poster",
        "items":[{"id":"a","title":"Teil 1","finished":true},{"id":"b","title":"Teil 2"},{"id":"c","title":"Teil 3"}]}"""))
    gleich("Reihe: gesehen", 1, reihe.gesehen)
    gleich("Reihe: weiter mit", "b", reihe.naechster?.id)
    gleich("Reihe: Knopf", "Weiter mit Teil 2", reihe.abspielText)
    gleich("Reihe: Unterzeile", "3 Filme · 1 gesehen · zusammengestellt nach TMDb", reihe.unterzeile)
    gleich("Reihe: eigenes Poster", "/api/v1/art/col_1/poster", reihe.poster)
    gleich("Reihe aus NFO", "1 Film · aus den NFO-Dateien (Sammlung aus Emby, Jellyfin oder Kodi)",
        Reihe.from(Json.parse("""{"id":"r","name":"R","source":"nfo","anzahl":1}""")).unterzeile)
    gleich("Reihe aus Emby", "1 Film · aus Emby oder Jellyfin übernommen",
        Reihe.from(Json.parse("""{"id":"r","name":"R","source":"emby","anzahl":1}""")).unterzeile)
    gleich("Reihe automatisch", "1 Film · von Bobcine am Titel erkannt",
        Reihe.from(Json.parse("""{"id":"r","name":"R","source":"auto","anzahl":1}""")).unterzeile)
    val c = ApiClient("http://nas:8097", "tok")
    c.medienSchluesselSetzen("k")
    gleich("Reihe: Bild mit Schlüssel", "http://nas:8097/api/v1/art/col_1/poster?key=k", c.reiheBildUrl(reihe))
    pruefe("Reihe ohne Hintergrund nimmt den ersten Film",
        c.reiheBildUrl(reihe, breit = true)?.contains("/art/a/") == true)
    val alle = reihe.copy(items = reihe.items.map { it.copy(finished = true) })
    gleich("Reihe ganz gesehen: wieder von vorn", "a", alle.naechster?.id)
    gleich("Reihe ganz gesehen: Ansehen", "Ansehen", alle.abspielText)
    gleich("Reihe ohne Bilder", null, Reihe.from(Json.parse("""{"id":"r","name":"R"}""")).poster)
}

private fun rasterTests() {
    val s = Seite.from(Json.parse("""{"items":[{"id":"a","title":"A"},{"id":"b","title":"B"}],
        "gesamt":5,"offset":0,"weiter":true,"genres":["Drama","Komödie"]}"""))
    gleich("Seite: Titel", 2, s.items.size)
    gleich("Seite: nächster Offset", 2, s.naechsterOffset)
    gleich("Seite: Zeile", "5 Titel", s.zeile(null))
    gleich("Seite: Zeile mit Genre", "5 Titel · Komödie", s.zeile("Komödie"))
    val n = Seite.from(Json.parse("""{"items":[{"id":"b","title":"B"},{"id":"c","title":"C"}],
        "gesamt":5,"offset":2,"weiter":false,"genres":[]}"""))
    val zusammen = s.mit(n)
    gleich("Anhängen ohne Doppelte", listOf("a", "b", "c"), zusammen.items.map { it.id })
    pruefe("am Ende kein weiter", !zusammen.weiter)
    gleich("Genres bleiben", listOf("Drama", "Komödie"), zusammen.genres)
    gleich("Offset bleibt der erste", 0, zusammen.offset)

    val g = Device.from(Json.parse("""{"accountId":"a","name":"Wohnzimmer","kind":"tv",
        "createdAt":"2026-10-01T10:00:00Z","lastSeen":"2026-10-29T10:00:00Z"}"""))
    gleich("Gerät", "Wohnzimmer", g.name)
    gleich("Gerät: Art", "Fernseher", g.artText)
    gleich("Gerät: unbekannte Art", "konsole", Device("x", "konsole", "", "").artText)

    val w = Wish.from(Json.parse("""{"id":"w","by":"Mara","title":"Dune","year":2021,"state":"working","mine":true}"""))
    gleich("Wunsch: von", "von Mara (du)", w.vonText)
    gleich("Wunsch: Titel", "Dune (2021)", w.titelZeile)
    gleich("Wunsch: Stand", "in Arbeit", w.stateLabel)
    gleich("Wunsch ohne Jahr", "X", Wish("w", "A", "av-a", "X", 0, "open", false).titelZeile)
}

private fun einladungTests() {
    gleich("alles da", null, Einladung.pruefen("ABC123", "Mara", "password", "langesgeheimnis"))
    pruefe("ohne Code", Einladung.pruefen("  ", "Mara", "none", "") != null)
    pruefe("ohne Name", Einladung.pruefen("ABC", " ", "none", "") != null)
    pruefe("PIN zu kurz", Einladung.pruefen("ABC", "Mara", "pin", "123") != null)
    pruefe("PIN nur Ziffern", Einladung.pruefen("ABC", "Mara", "pin", "12a4") != null)
    gleich("PIN gut", null, Einladung.pruefen("ABC", "Mara", "pin", "1234"))
    pruefe("Passwort zu kurz", Einladung.pruefen("ABC", "Mara", "password", "kurz") != null)
    gleich("ohne Code offen", null, Einladung.pruefen("ABC", "Mara", "none", ""))
    pruefe("unbekannte Art", Einladung.pruefen("ABC", "Mara", "totp", "123456") != null)
    gleich("Code ohne Leerzeichen", "ABCD1234", Einladung.codeSaubern(" ABCD 1234 "))
    gleich("Link: Code", "AbC-123", Einladung.codeAusLink(" AbC-123 "))
    gleich("Link: leer", null, Einladung.codeAusLink(""))
    gleich("Link: ohne", null, Einladung.codeAusLink(null))
    gleich("Link: zu lang", null, Einladung.codeAusLink("A".repeat(65)))
    gleich("Link: 64 geht", "A".repeat(64), Einladung.codeAusLink("A".repeat(64)))
    gleich("Link: Text statt Code", null, Einladung.codeAusLink("Bitte hier dein Passwort eingeben"))
    gleich("Link: keine Umlaute", null, Einladung.codeAusLink("ÄBC"))
    gleich("Link: kein Pfad", null, Einladung.codeAusLink("../x"))

    // Der Controller prüft vorab und verbraucht keinen Code beim Server.
    val s = SessionController(MemoryTokenStore(serverUrl = "http://127.0.0.1:1"))
    s.redeemInvite("ABC", "Mara", "pin", "12")
    gleich("zu kurzer PIN gemeldet", "Ein PIN hat mindestens vier Ziffern.", s.lastError)
    pruefe("und nicht angemeldet", s.stage !is Stage.SignedIn)
}

private fun einstellungenTests() {
    val leer = emptyMap<String, String>()
    pruefe("Autoplay ist voreingestellt an", Einstellungen.autoplay(leer))
    pruefe("Vorspann ist voreingestellt aus", !Einstellungen.vorspann(leer))
    pruefe("Bewertungen bleiben voreingestellt privat", !Einstellungen.bewertungenTeilen(leer))
    pruefe("Autoplay aus", !Einstellungen.autoplay(mapOf("autoplay" to "0")))
    gleich("Ton ohne Wahl", "Profilsprache", Einstellungen.tonText(leer))
    gleich("Originalton gewählt", "Originalton", Einstellungen.tonText(mapOf("tonWahl" to "original")))
    gleich("Originalton schreibt tonWahl und löscht die Sprache",
        mapOf("tonSprache" to "", "tonWahl" to "original"), Einstellungen.tonPrefs("original"))
    gleich("Profilsprache schreibt tonWahl profil",
        mapOf("tonSprache" to "", "tonWahl" to "profil"), Einstellungen.tonPrefs(""))
    gleich("eine Sprache schreibt nur die Sprache", mapOf("tonSprache" to "en"), Einstellungen.tonPrefs("en"))
    gleich("Originalton ist gewählt", "original", Einstellungen.tonAktuell(mapOf("tonWahl" to "original")))
    gleich("gemerkte Sprache ist gewählt", "fr", Einstellungen.tonAktuell(mapOf("tonWahl" to "original", "tonSprache" to "fr")))
    gleich("Ton Deutsch", "Deutsch", Einstellungen.tonText(mapOf("tonSprache" to "de")))
    gleich("Untertitel aus", "Aus", Einstellungen.untertitelText(mapOf("untertitel" to "aus")))
    gleich("Untertitel Englisch", "Englisch", Einstellungen.untertitelText(mapOf("untertitel" to "en")))
    gleich("Ton: erste Wahl ist die Datei", "", Einstellungen.TON_WAHL.first().first)
    gleich("Untertitel: erste Wahl ist aus", "aus", Einstellungen.UNTERTITEL_WAHL.first().first)
    gleich("weiterschalten", "en", Einstellungen.naechste(Einstellungen.TON_WAHL, "de"))
    gleich("vom Ende an den Anfang", "",
        Einstellungen.naechste(Einstellungen.TON_WAHL, Einstellungen.TON_WAHL.last().first))
    gleich("unbekannt fängt vorn an", "", Einstellungen.naechste(Einstellungen.TON_WAHL, "xx"))
    // Die gemerkte Sprache wirkt auf die Vorbelegung im Player.
    val spuren = listOf(
        Track(1, "audio", null, "en", null, 2, false, false, false, false),
        Track(2, "audio", null, "de", null, 6, false, false, false, false),
        Track(3, "subtitle", null, "en", null, 0, false, false, false, false))
    gleich("gemerkter Ton gilt", 2, Spuren.vorbelegen(spuren, mapOf("tonSprache" to "de")).ton)
    gleich("gemerkte Untertitel in der Tonsprache gelten", 3,
        Spuren.vorbelegen(spuren, mapOf("untertitel" to "en"), eigen = "en").untertitel)

    val besitzer = Account.from(Json.parse("""{"id":"a","name":"Y","isOwner":true}"""))
    gleich("Rolle Besitzer", "Besitzer dieses Servers", Einstellungen.rolle(besitzer))
    val kind = Account.from(Json.parse("""{"id":"b","name":"K","isKid":true,"isAdmin":false}"""))
    gleich("Rolle Kind", "Kinderprofil", Einstellungen.rolle(kind))
}

// ---------------------------------------------------------------- Mehrere Server

private fun serverlisteTests() {
    // Früher: genau ein Server, Schlüssel server/token/fingerabdruck. Beim
    // ersten Start wird daraus der erste Eintrag — ohne neue Anmeldung.
    val fp = "ab".repeat(32)
    val alt = MemorySchluesselablage(mapOf(
        "server" to "http://nas.local:8097", "token" to "ALTES-TOKEN", "fingerabdruck" to fp))
    val liste = Serverliste(alt)
    gleich("übernommen: ein Eintrag", 1, liste.server.size)
    val erster = liste.server.first()
    gleich("übernommen: Adresse", "http://nas.local:8097", erster.adresse)
    gleich("übernommen: Name aus der Adresse", "nas", erster.name)
    gleich("übernommen: Fingerabdruck", fp, erster.fingerabdruck)
    gleich("übernommen: gewählt", erster.id, liste.aktiv?.id)
    gleich("übernommen: Token bleibt", "ALTES-TOKEN", liste.token)
    gleich("übernommen: TokenStore-Adresse", "http://nas.local:8097", liste.serverUrl)
    pruefe("alte Schlüssel weg", alt.lesen("server") == null && alt.lesen("token") == null &&
        alt.lesen("fingerabdruck") == null)
    pruefe("Token steht nicht in der Liste", alt.lesen(Serverliste.LISTE)?.contains("ALTES-TOKEN") == false)

    // Ein zweiter Start übernimmt nichts doppelt.
    val nochmal = Serverliste(alt)
    gleich("zweiter Start: weiterhin ein Eintrag", 1, nochmal.server.size)
    gleich("zweiter Start: Token da", "ALTES-TOKEN", nochmal.token)

    // Fernseher: die alten Daten lagen unverschlüsselt woanders.
    val klar = MemorySchluesselablage(mapOf("server" to "http://192.168.1.20:8097", "token" to "TV"))
    val sicher = MemorySchluesselablage()
    val tv = Serverliste(sicher, alt = klar)
    gleich("aus anderer Ablage übernommen", "TV", tv.token)
    gleich("Name ist die Adresse", "192.168.1.20", tv.aktiv?.name)
    pruefe("unverschlüsselte Ablage ist leer", klar.schluessel().isEmpty())

    // Nichts Altes: leere Liste, keiner gewählt.
    val leer = Serverliste(MemorySchluesselablage())
    pruefe("leer", leer.server.isEmpty() && leer.aktiv == null && leer.token == null)

    // Ein zweiter Server: eigenes Token, das erste bleibt unberührt.
    var zeit = 1000L
    val l = Serverliste(MemorySchluesselablage(mapOf("server" to "http://a:8097", "token" to "TA")),
                        uhr = { zeit })
    val a = l.aktiv!!
    zeit = 2000L
    val b = l.merken("http://b:8097", name = "Ferienhaus")
    gleich("zwei Server", 2, l.server.size)
    gleich("der neue ist gewählt", b.id, l.aktiv?.id)
    pruefe("der neue hat noch kein Token", l.token == null)
    l.token = "TB"
    pruefe("Token getrennt je Server", l.angemeldet(a.id) && l.angemeldet(b.id))
    l.waehlen(a.id)
    gleich("zurück zum ersten: sein Token", "TA", l.token)
    gleich("zuletzt benutzt aktualisiert", 2000L, l.aktiv?.zuletzt)
    gleich("Reihenfolge bleibt", listOf("a", "Ferienhaus"), l.server.map { it.name })

    // Dieselbe Adresse noch einmal: derselbe Eintrag, Token bleibt.
    val wieder = l.merken("HTTP://B:8097/")
    gleich("gleiche Adresse, gleicher Eintrag", b.id, wieder.id)
    gleich("kein dritter Eintrag", 2, l.server.size)
    gleich("Token des wiedergefundenen", "TB", l.token)

    // Umbenennen hält; der Name vom Server überschreibt es nicht.
    l.umbenennen(a.id, "  Wohnzimmer  ")
    gleich("umbenannt", "Wohnzimmer", l.finde(a.id)?.name)
    l.nameVomServer(a.id, "anders")
    gleich("Name vom Server ändert umbenannten nicht", "Wohnzimmer", l.finde(a.id)?.name)
    l.umbenennen(a.id, "")
    gleich("leerer Name: zurück zum Standard", "a", l.finde(a.id)?.name)
    l.nameVomServer(a.id, "Keller")
    gleich("dann gilt wieder der vom Server", "Keller", l.finde(a.id)?.name)
    l.umbenennen(a.id, "x".repeat(80))
    gleich("Name gekürzt", Serverliste.NAME_LAENGE, l.finde(a.id)?.name?.length)

    // Fingerabdruck gehört zum Eintrag.
    l.waehlen(b.id)
    l.fingerabdruck = fp
    gleich("Fingerabdruck am Eintrag", fp, l.finde(b.id)?.fingerabdruck)
    pruefe("der andere hat keinen", l.finde(a.id)?.fingerabdruck == null)
    pruefe("von unterwegs erkannt", l.finde(b.id)!!.vonUnterwegs)
    gleich("Adresse kurz", "b:8097", l.finde(b.id)?.adresseKurz)

    // Entfernen: samt Token, und der gewählte ist dann keiner mehr.
    l.entfernen(b.id)
    gleich("einer weniger", 1, l.server.size)
    pruefe("keiner gewählt", l.aktiv == null && l.serverUrl == null && l.token == null)
    pruefe("Token des entfernten weg", !l.angemeldet(b.id))
    pruefe("Token des anderen bleibt", l.angemeldet(a.id))

    // Kaputt gespeichert: die App startet trotzdem.
    val kaputt = Serverliste(MemorySchluesselablage(mapOf(Serverliste.LISTE to "{nicht json")))
    pruefe("kaputte Liste ergibt leere", kaputt.server.isEmpty())

    gleich("Standardname: Hostname", "192.168.1.20", Serverliste.standardName("http://192.168.1.20:8097"))
    gleich("Standardname: .local weg", "nas", Serverliste.standardName("http://nas.local:8097"))
    gleich("Standardname: eigener Name vom Server", "Keller",
        Serverliste.standardName("http://x:1", Hello("Keller", "1", true, true)))
    gleich("Standardname: der vom Besitzer gesetzte geht vor", "Mein NAS",
        Serverliste.standardName("http://x:1", Hello.from(Json.parse(
            """{"server":"Lumen","name":"Mein NAS","version":"1","setUp":true}"""))))
    pruefe("leerer Name zählt nicht", Hello.from(Json.parse("""{"server":"Lumen","name":"  "}""")).name == null)
    gleich("Standardname: „Bobcine\" sagt nichts", "x",
        Serverliste.standardName("http://x:1", Hello("Bobcine", "1", true, true)))
    gleich("Standardname: „Lumen\" (älterer Server) sagt auch nichts", "x",
        Serverliste.standardName("http://x:1", Hello("Lumen", "1", true, true)))

    // Umbenennungen Lumen → Bobine → Bobcine: ältere Server melden nur "server":"Lumen",
    // neuere zusätzlich "produkt":"Bobcine" — beides ist einer von uns.
    pruefe("alter Server wird erkannt",
        Hello.from(Json.parse("""{"server":"Lumen","version":"1","setUp":true}""")).istBobcine)
    val neuer = Hello.from(Json.parse("""{"server":"Lumen","produkt":"Bobcine","version":"2","setUp":true}"""))
    pruefe("neuer Server wird erkannt", neuer.istBobcine)
    gleich("produkt gelesen", "Bobcine", neuer.produkt)
    pruefe("reiner Bobcine-Server wird erkannt",
        Hello.from(Json.parse("""{"server":"Bobcine","version":"3","setUp":true}""")).istBobcine)
    pruefe("Server einer Bobine-Fassung wird erkannt",
        Hello.from(Json.parse("""{"server":"Lumen","produkt":"Bobine","version":"0.1.42","setUp":true}""")).istBobcine)
    pruefe("Server, der sich Bobine nennt, wird erkannt",
        Hello.from(Json.parse("""{"server":"Bobine","version":"3","setUp":true}""")).istBobcine)
    gleich("Standardname: „Bobine\" sagt auch nichts", "x",
        Serverliste.standardName("http://x:1", Hello("Bobine", "1", true, true)))
    pruefe("fremder Dienst wird nicht erkannt",
        !Hello.from(Json.parse("""{"server":"Emby","version":"4"}""")).istBobcine)
    gleich("Standardname: produkt Bobcine, server Lumen sagt nichts", "nas",
        Serverliste.standardName("http://nas.local:8097", neuer))

    // Der Controller ohne erreichbaren Server: die Liste mit Meldung,
    // nicht die leere Adresseingabe.
    val ablage = MemorySchluesselablage(mapOf("server" to "http://127.0.0.1:1", "token" to "T"))
    val sl = Serverliste(ablage)
    val c = SessionController(sl)
    c.start()
    val st = c.stage
    pruefe("unerreichbar beim Start: Serverliste", st is Stage.ChoosingServer)
    pruefe("mit Meldung", (st as? Stage.ChoosingServer)?.message?.isNotEmpty() == true)
    gleich("der gewählte ist markiert", sl.aktiv?.id, (st as? Stage.ChoosingServer)?.aktivId)
    pruefe("Token bleibt dabei", sl.token == "T")
    c.serverHinzufuegen()
    pruefe("hinzufügen: Adresseingabe", c.stage is Stage.NeedsServer)
    c.useServer("127.0.0.1:2")
    pruefe("unerreichbare neue Adresse wird nicht gemerkt", sl.server.size == 1)
    pruefe("Token wandert nicht zur neuen Adresse", c.client.token == null)
    c.serverWahl()
    pruefe("zurück zur Liste", c.stage is Stage.ChoosingServer)
    c.serverUmbenennen(sl.aktiv!!.id, "Daheim")
    gleich("umbenannt in der Ansicht", "Daheim", (c.stage as Stage.ChoosingServer).server.first().name)
    c.serverEntfernen(sl.server.first().id)
    pruefe("letzter entfernt: Adresseingabe", c.stage is Stage.NeedsServer)
    pruefe("und nichts mehr gespeichert", sl.server.isEmpty() && sl.token == null)

    // Mit gewöhnlichem TokenStore bleibt alles wie früher.
    val einfach = SessionController(MemoryTokenStore())
    einfach.start()
    pruefe("ohne Liste: Adresseingabe", einfach.stage is Stage.NeedsServer)
    pruefe("ohne Liste: keine Server", einfach.server.isEmpty())
}

private fun anmeldecodeTests() {
    gleich("Code anzeigen", "482 913", Anmeldecode.anzeige("482913"))
    gleich("unvollständig bleibt", "4829", Anmeldecode.anzeige("4829"))
    gleich("Eingabe säubern", "482913", Anmeldecode.saubern(" 482 9-13 7"))
    pruefe("vollständig", Anmeldecode.vollstaendig("482 913"))
    pruefe("unvollständig", !Anmeldecode.vollstaendig("48291"))
    gleich("Rest", "4:59", Anmeldecode.rest(299))
    gleich("Rest nie negativ", "0:00", Anmeldecode.rest(-5))
    gleich("Rest-Text", "Noch 0:07 gültig", Anmeldecode.restText(7))
    pruefe("abgelaufen-Text", Anmeldecode.restText(0).startsWith("Abgelaufen"))
    gleich("Meldung", "Wohnzimmer ist angemeldet", Anmeldecode.angemeldetText("Wohnzimmer"))
    gleich("Meldung ohne Namen", "Das Gerät ist angemeldet", Anmeldecode.angemeldetText(""))
    val c = AnmeldeCode.from(Json.parse("""{"code":"004711","geheim":"g","gueltigSek":300}"""))
    gleich("Code gelesen", "004 711", c.anzeige)
    gleich("Gültigkeit gelesen", 300, c.gueltigSek)
    wirftFehler("ohne Geheimnis geht es nicht") { AnmeldeCode.from(Json.parse("""{"code":"1"}""")) }

    // Freigeben prüft vorab, ohne den Server zu fragen.
    val s = SessionController(MemoryTokenStore(serverUrl = "http://127.0.0.1:1"))
    gleich("zu kurzer Code", null, s.codeFreigeben("123"))
    gleich("mit Meldung", "Der Code hat sechs Ziffern.", s.lastError)
}

/**
 * Gegen einen frisch gestarteten Server: einrichten, ein „Handy" meldet
 * einen „Fernseher" mit Code an. Mit [zweite] dazu der Wechsel zwischen
 * zwei Servern, jeder mit eigenem Token.
 */
private fun codeServerTests(adresse: String, zweite: String?) {
    val passwort = "einsehrgutespasswort"

    // Das Handy: richtet den Server ein (oder meldet sich an).
    val handy = ApiClient(ApiClient.normalizeAddress(adresse)!!)
    if (!handy.hello().setUp) {
        handy.setUpOwner("Alex", passwort, "Testhandy")
    } else {
        handy.unlock(handy.profiles().first().id, passwort, "Testhandy")
    }
    pruefe("Handy angemeldet", handy.isSignedIn)
    val besitzer = handy.me().account

    // Der Medienschlüssel gegen den echten Server: mit ihm kommt man an
    // Bilder (hier gibt es keine — also 404, nicht 401), ohne ihn nicht.
    val mk = handy.medienSchluesselHolen()
    pruefe("Medienschlüssel vom Server", mk.key.isNotEmpty() && mk.gueltigSek in 21000..21600)
    fun status(adresse: String): Int {
        val c = java.net.URI(adresse).toURL().openConnection() as java.net.HttpURLConnection
        return c.responseCode.also { c.disconnect() }
    }
    val bild = handy.artworkUrl("gibtsnicht")!!
    pruefe("Bildadresse mit Schlüssel, ohne Token", bild.contains("key=") && !bild.contains(handy.token!!))
    pruefe("mit Schlüssel angemeldet", status(bild) != 401)
    gleich("falscher Schlüssel: 401", 401, status(bild.replace(Regex("key=[^&]*"), "key=falsch")))
    gleich("ohne Schlüssel: 401", 401, status(bild.substringBefore('?')))
    gleich("nach 401 derselbe Weg, neuer Schlüssel", true,
        handy.nachAbgelaufenemSchluessel(bild.replace(Regex("key=[^&]*"), "key=falsch"))?.let { status(it) != 401 })
    gleich("nichts läuft", 0, handy.meineWiedergaben().size)
    try {
        handy.wiedergabeBeenden("gibtsnicht")
        fehler.add("unbekannte Wiedergabe beendet")
        geprueft++
    } catch (e: BobcineException.Server) {
        geprueft++
        gleich("unbekannte Wiedergabe: 404", 404, e.status)
    }
    // Der Besitzer gibt dem Server einen Namen — den nimmt die Serverliste.
    rohSenden("PUT", handy.baseUrl + "/api/v1/admin/server-name", handy.token!!, """{"name":"Mein NAS"}""")
    gleich("hello nennt den Namen", "Mein NAS", handy.hello().name)

    // Der Fernseher: Adresse, dann Code statt Profilwahl.
    val tvAblage = MemorySchluesselablage()
    val tvListe = Serverliste(tvAblage)
    val tv = SessionController(tvListe)
    tv.start()
    pruefe("Fernseher fragt nach dem Server", tv.stage is Stage.NeedsServer)
    // Was für ein Gerät sich anmeldet, sagt das Geräteprofil — hier ein Fernseher.
    val vorher = DeviceProfile.current
    DeviceProfile.install(vorher.copy(name = "Testfernseher", kind = "tv"))
    tv.useServer(adresse)
    pruefe("Fernseher bei der Profilwahl", tv.stage is Stage.ChoosingProfile)
    gleich("Server gemerkt", 1, tvListe.server.size)
    gleich("mit dem Namen vom Besitzer", "Mein NAS", tvListe.aktiv?.name)

    val code = tv.codeStarten("Wohnzimmer")
    pruefe("Code geholt", code != null)
    if (code == null) { DeviceProfile.install(vorher); return }
    pruefe("sechs Ziffern", code.code.length == 6 && code.code.all { it.isDigit() })
    pruefe("Geheimnis ist lang", code.geheim.length >= 24)
    gleich("fünf Minuten gültig", 300, code.gueltigSek)
    DeviceProfile.install(vorher)
    gleich("noch nicht freigegeben", CodeStand.WARTET, tv.codeNachfragen(code.geheim))
    pruefe("dabei nicht angemeldet", tv.stage !is Stage.SignedIn)

    // Ein falscher Code findet nichts — und das Handy bleibt angemeldet.
    val falsch = if (code.code == "000000") "000001" else "000000"
    try {
        handy.codeFreigeben(falsch)
        fehler.add("falscher Code wurde freigegeben"); geprueft++
    } catch (e: BobcineException.Server) {
        gleich("falscher Code gibt 404", 404, e.status)
    }
    pruefe("Handy nach falschem Code noch angemeldet", handy.isSignedIn)

    // Ohne Anmeldung lässt sich nichts freigeben.
    try {
        ApiClient(handy.baseUrl).codeFreigeben(code.code)
        fehler.add("Freigeben ohne Anmeldung ging"); geprueft++
    } catch (e: BobcineException) {
        geprueft++
    }

    // Mit Leerzeichen eingegeben, wie man ihn abliest.
    val geraet = handy.codeFreigeben(Anmeldecode.anzeige(code.code))
    gleich("Gerätename zurück", "Wohnzimmer", geraet)
    gleich("Meldung am Handy", "Wohnzimmer ist angemeldet", Anmeldecode.angemeldetText(geraet))

    gleich("Fernseher angemeldet", CodeStand.ANGEMELDET, tv.codeNachfragen(code.geheim))
    val drin = tv.stage
    pruefe("Fernseher in der Mediathek", drin is Stage.SignedIn)
    gleich("mit dem Profil des Handys", besitzer.id, (drin as? Stage.SignedIn)?.me?.account?.id)
    pruefe("Token gemerkt, je Server", tvListe.token != null && tvListe.angemeldet(tvListe.aktiv!!.id))
    pruefe("ein eigenes Token, nicht das des Handys", tvListe.token != handy.token)
    gleich("ein zweites Abholen geht nicht", CodeStand.ABGELAUFEN, tv.codeNachfragen(code.geheim))
    pruefe("und lässt die Anmeldung stehen", tv.stage is Stage.SignedIn)
    val geraete = handy.devices()
    pruefe("Fernseher in den eigenen Geräten", geraete.any { it.name == "Wohnzimmer" && it.kind == "tv" })

    // Ein schon freigegebener Code geht nicht ein zweites Mal.
    try {
        handy.codeFreigeben(code.code)
        fehler.add("Code liess sich zweimal freigeben"); geprueft++
    } catch (e: BobcineException.Server) {
        geprueft++
    }
    gleich("unbekanntes Geheimnis ist abgelaufen", CodeStand.ABGELAUFEN, tv.codeNachfragen("gibtsnicht"))

    // Neustart: der Fernseher ist gleich wieder drin.
    val neu = SessionController(Serverliste(tvAblage))
    neu.start()
    pruefe("Token trägt über den Neustart", neu.stage is Stage.SignedIn)

    // Das Handy meldet sich selbst mit Code an — derselbe Weg.
    val zweitesHandy = SessionController(Serverliste(MemorySchluesselablage()))
    zweitesHandy.useServer(adresse)
    val c2 = zweitesHandy.codeStarten("Tablet")!!
    handy.codeFreigeben(c2.code)
    gleich("Tablet mit Code angemeldet", CodeStand.ANGEMELDET, zweitesHandy.codeNachfragen(c2.geheim))

    if (zweite == null) {
        println("  Keine zweite Adresse — der Wechsel zwischen Servern bleibt aus.")
        return
    }

    // Zweiter Server: hinzufügen, einrichten, wechseln — jedes Token für sich.
    val ersterId = tvListe.aktiv!!.id
    val ersterToken = tvListe.token
    tv.serverWahl()
    pruefe("Serverliste aus der Mediathek", tv.stage is Stage.ChoosingServer)
    tv.serverHinzufuegen()
    tv.useServer(zweite)
    gleich("zweiter Server gemerkt", 2, tvListe.server.size)
    val zweiterId = tvListe.aktiv!!.id
    pruefe("zweiter ist gewählt", zweiterId != ersterId)
    pruefe("zweiter ohne Token", tvListe.token == null)
    if (tv.stage is Stage.NeedsSetup) {
        tv.setUpOwner("Ferien", passwort, "Wohnzimmer")
    } else {
        val k = (tv.stage as Stage.ChoosingProfile).profiles.first()
        tv.unlock(k, passwort)
    }
    pruefe("am zweiten angemeldet", tv.stage is Stage.SignedIn)
    val zweiterToken = tvListe.token
    pruefe("zweites Token", zweiterToken != null && zweiterToken != ersterToken)
    gleich("erstes Token unberührt", ersterToken, tvAblage.lesen(Serverliste.tokenSchluessel(ersterId)))

    tv.verbinden(ersterId)
    val zurueck = tv.stage
    pruefe("zurück am ersten, ohne Anmeldung", zurueck is Stage.SignedIn)
    gleich("mit dem richtigen Konto", besitzer.id, (zurueck as? Stage.SignedIn)?.me?.account?.id)
    gleich("Client trägt das erste Token", ersterToken, tv.client.token)

    tv.verbinden(zweiterId)
    pruefe("und wieder am zweiten", tv.stage is Stage.SignedIn)
    gleich("Client trägt das zweite Token", zweiterToken, tv.client.token)

    // Neustart: der zuletzt benutzte kommt von selbst.
    val dritter = SessionController(Serverliste(tvAblage))
    dritter.start()
    pruefe("Neustart: zuletzt benutzter", dritter.stage is Stage.SignedIn)
    gleich("Neustart: am zweiten", zweiterId, dritter.aktiverServer?.id)

    // Abmelden am zweiten lässt den ersten angemeldet — und meldet das
    // Gerät beim Server ab: das alte Token gilt dort nicht mehr.
    tv.signOut()
    pruefe("am zweiten abgemeldet", tvListe.token == null)
    wirftFehler("Token nach dem Abmelden beim Server ungültig") {
        ApiClient(ApiClient.normalizeAddress(zweite)!!, zweiterToken).me()
    }
    pruefe("am ersten noch angemeldet", tvListe.angemeldet(ersterId))
    tv.serverEntfernen(zweiterId)
    gleich("zweiter entfernt", 1, tvListe.server.size)
    pruefe("Liste bleibt sichtbar", tv.stage is Stage.ChoosingServer)
    tv.verbinden(ersterId)
    pruefe("erster weiterhin ohne Anmeldung", tv.stage is Stage.SignedIn)

    // Entfernen meldet das Gerät erst beim Server ab, dann ist es vergessen.
    tv.serverEntfernen(ersterId)
    pruefe("letzter entfernt: Adresseingabe", tv.stage is Stage.NeedsServer)
    wirftFehler("Token nach dem Entfernen beim Server ungültig") {
        ApiClient(ApiClient.normalizeAddress(adresse)!!, ersterToken).me()
    }
    pruefe("Handy bleibt angemeldet", runCatching { handy.me() }.isSuccess)
}

/** Eine Anfrage ohne den Client — für das, was die App selbst nie schickt. */
private fun rohSenden(methode: String, adresse: String, token: String, body: String): Int {
    val c = java.net.URI(adresse).toURL().openConnection() as java.net.HttpURLConnection
    c.requestMethod = methode
    c.setRequestProperty("Authorization", "Bearer $token")
    c.setRequestProperty("Content-Type", "application/json")
    c.doOutput = true
    c.outputStream.use { it.write(body.toByteArray()) }
    return c.responseCode.also { c.disconnect() }
}

// ---------------------------------------------------------------- Medienschlüssel

/** Eine JSON-Antwort für die kleinen Testserver. */
private fun fakeAntwort(ex: com.sun.net.httpserver.HttpExchange, code: Int, body: String) {
    val roh = body.toByteArray()
    ex.responseHeaders.add("Content-Type", "application/json")
    ex.sendResponseHeaders(code, if (roh.isEmpty()) -1L else roh.size.toLong())
    ex.responseBody.use { if (roh.isNotEmpty()) it.write(roh) }
}

/**
 * POST /hello/beweis wie der Server (hallo_beweis.go): Kennt der Testserver
 * das Token [token], rechnet er den Beweis für die Adresse, die die App
 * nennt — sonst (oder mit [adresseStatt]: für eine andere Adresse, wie ein
 * echter Server, dem ein falscher die Frage weiterreicht) etwas anderes.
 */
private fun fakeBeweis(ex: com.sun.net.httpserver.HttpExchange, token: String?, kennung: String,
                       adresseStatt: String? = null) {
    val j = Json.parse(ex.requestBody.readBytes().toString(Charsets.UTF_8))
    val nonce = j["nonce"].text ?: ""
    val adresse = adresseStatt ?: j["adresse"].text ?: ""
    val schluessel = Aussenweg.beweisSchluessel(token ?: "geraten")
    val passt = token != null && j["geraet"].text == Aussenweg.beweisGeraet(schluessel)
    val beweis = Aussenweg.beweisRechnen(if (passt) schluessel else ByteArray(32), nonce, kennung, adresse)
    fakeAntwort(ex, 200, """{"beweis":"$beweis"}""")
}

private const val ME_JSON = """{"account":{"id":"acc_1","name":"Alex","isOwner":false}}"""

/**
 * Der Medienschlüssel statt des Tokens in den Adressen — gegen einen
 * kleinen Testserver, der Schlüssel durchnummeriert ausgibt.
 */
private fun medienschluesselTests() {
    val server = com.sun.net.httpserver.HttpServer.create(
        java.net.InetSocketAddress("127.0.0.1", 0), 0)
    var ausgegeben = 0
    val koepfe = mutableListOf<String?>()
    server.createContext("/api/v1/") { ex ->
        val pfad = ex.requestURI.path
        val kopf = ex.requestHeaders.getFirst("Authorization")
        when (pfad) {
            "/api/v1/me/media-key" -> {
                koepfe.add(kopf)
                if (kopf != "Bearer TOKEN") {
                    fakeAntwort(ex, 401, """{"error":"anmeldung abgelaufen"}""")
                } else {
                    val n = synchronized(koepfe) { ++ausgegeben }
                    fakeAntwort(ex, 200,
                        """{"key":"K$n","gueltigBis":"2026-11-03T20:00:00Z","gueltigSek":21600}""")
                }
            }
            "/api/v1/stream/f1/plan" -> fakeAntwort(ex, 200, """{"plan":{"direct":false,"videoCodec":"h264"}}""")
            else -> fakeAntwort(ex, 404, """{"error":"nicht gefunden"}""")
        }
    }
    server.start()
    try {
        val adresse = "http://127.0.0.1:${server.address.port}"
        val client = ApiClient(adresse, "TOKEN")
        client.imHintergrundErneuern = false
        var jetzt = 1_000_000_000L
        client.uhr = { jetzt }

        gleich("Modell: Schlüssel", "abc", Medienschluessel.from(Json.parse(
            """{"key":"abc","gueltigBis":"2026-11-03T20:00:00Z","gueltigSek":21600}""")).key)
        gleich("Modell: Dauer", 21600L, Medienschluessel.from(Json.parse(
            """{"key":"abc","gueltigSek":21600}""")).gueltigSek)

        // Ohne Schlüssel: die Adresse ohne — nie mit dem Token.
        gleich("ohne Schlüssel ohne alles", "$adresse/api/v1/art/it_1/poster", client.artworkUrl("it_1"))

        pruefe("Schlüssel geholt", client.medienSchluesselSichern())
        gleich("erster Schlüssel", "K1", client.medienSchluessel)
        gleich("nur mit dem Token im Kopf", "Bearer TOKEN", koepfe.last())
        gleich("Bild mit Schlüssel", "$adresse/api/v1/art/it_1/poster?key=K1", client.artworkUrl("it_1"))
        pruefe("kein Token in der Adresse", client.artworkUrl("it_1")?.contains("TOKEN") == false)

        // Noch lange gültig: nicht noch einmal fragen.
        client.medienSchluesselSichern()
        gleich("kein zweites Mal geholt", 1, ausgegeben)

        // Weniger als eine Stunde übrig: neu holen.
        jetzt += 5 * 60 * 60 * 1000L + 1
        client.medienSchluesselSichern()
        gleich("nach fünf Stunden ein neuer", "K2", client.medienSchluessel)

        // 401 auf ein Bild (Server neu gestartet): einmal neu holen, neu bauen.
        val alt = client.artworkUrl("it_1")!!
        gleich("nach 401 neue Adresse", "$adresse/api/v1/art/it_1/poster?key=K3",
            client.nachAbgelaufenemSchluessel(alt))
        // Ein zweites Bild mit dem alten Schlüssel holt keinen weiteren.
        gleich("gleichzeitige 401: kein weiterer Schlüssel", "$adresse/api/v1/stream/f1/subtitles/2.vtt?key=K3",
            client.nachAbgelaufenemSchluessel("$adresse/api/v1/stream/f1/subtitles/2.vtt?key=K2"))
        gleich("dabei nur einmal geholt", 3, ausgegeben)
        gleich("Adresse ohne Schlüssel bekommt einen", "$adresse/api/v1/avatar/acc_1?key=K3&v=5",
            client.nachAbgelaufenemSchluessel("$adresse/api/v1/avatar/acc_1?v=5"))
        gleich("fremde Adresse: nichts", null,
            client.nachAbgelaufenemSchluessel("http://anderswo:8097/api/v1/art/it_1/poster?key=K3"))
        gleich("keine Medienadresse: nichts", null,
            client.nachAbgelaufenemSchluessel("$adresse/api/v1/items?key=K3"))

        // Vor der Wiedergabe: ein frischer Schlüssel nur für den Film; die
        // Bilder behalten ihren (sonst lüde der Bildlader alles neu).
        val plan = client.wiedergabeVorbereiten("f1")
        pruefe("Plan gelesen", !plan.direct)
        val strom = client.streamUrl(MediaFile.from(Json.parse("""{"id":"f1","container":"mkv"}""")), plan)
        pruefe("Strom mit frischem Schlüssel", strom.contains("key=K4") && strom.contains("/hls/master.m3u8"))
        pruefe("Strom ohne Token", !strom.contains("token=") && !strom.contains("TOKEN"))
        pruefe("Untertitel mit dem Schlüssel des Films", client.subtitleUrl("f1", 3).endsWith("key=K4"))
        pruefe("Bilder behalten ihren Schlüssel", client.artworkUrl("it_1")!!.endsWith("key=K3"))
        client.wiedergabeVorbereiten("f1")
        pruefe("jeder Film bekommt einen neuen", client.subtitleUrl("f1", 3).endsWith("key=K5"))

        // Anderer Server: der Schlüssel des alten gilt dort nicht.
        val zweiter = ApiClient(adresse, "TOKEN").also { it.imHintergrundErneuern = false }
        zweiter.medienSchluesselSetzen("X")
        zweiter.baseUrl = "http://anderswo:8097"
        gleich("neuer Server, kein Schlüssel", null, zweiter.medienSchluessel)

        // Neues Token: der alte Schlüssel ist weg. Gilt das Token nicht,
        // gibt es auch keinen neuen.
        client.token = "ANDERS"
        gleich("anderes Token, kein Schlüssel", null, client.medienSchluessel)
        pruefe("abgelehntes Token: kein Schlüssel", !client.medienSchluesselSichern())
        pruefe("und abgemeldet", !client.isSignedIn)
        gleich("abgemeldet: keine Bildadresse", null, client.artworkUrl("it_1"))

        // Von selbst: Der Adressbauer stösst das Holen im Hintergrund an.
        val vonSelbst = ApiClient(adresse, "TOKEN")
        vonSelbst.artworkUrl("it_1")
        val bis = System.currentTimeMillis() + 3000
        while (vonSelbst.medienSchluessel == null && System.currentTimeMillis() < bis) Thread.sleep(20)
        pruefe("im Hintergrund geholt", vonSelbst.medienSchluessel != null)
    } finally {
        server.stop(0)
    }
}

// ---------------------------------------------------------------- Von unterwegs

/** Keine Profilauswahl von aussen: Anmelden mit Name und PIN. */
private fun unterwegsTests() {
    val server = com.sun.net.httpserver.HttpServer.create(
        java.net.InetSocketAddress("127.0.0.1", 0), 0)
    val koerper = mutableListOf<String>()
    server.createContext("/api/v1/") { ex ->
        val pfad = ex.requestURI.path
        when (pfad) {
            "/api/v1/hello" -> fakeAntwort(ex, 200, """{"server":"Lumen","version":"t","setUp":true}""")
            "/api/v1/profiles" -> fakeAntwort(ex, 403,
                """{"error":"von unterwegs gibt es keine profilauswahl","code":"unterwegs"}""")
            "/api/v1/unlock" -> {
                val text = ex.requestBody.readBytes().toString(Charsets.UTF_8)
                koerper.add(text)
                val j = Json.parse(text)
                when {
                    j["name"].text == "Zu" ->
                        fakeAntwort(ex, 429, """{"error":"Zu viele Versuche. Versuch es in 5 Minuten wieder."}""")
                    j["name"].text == "Alex" && j["secret"].text == "1234" ->
                        fakeAntwort(ex, 200, """{"token":"T","account":{"id":"acc_1","name":"Alex"}}""")
                    else -> fakeAntwort(ex, 401, """{"error":"das stimmt nicht"}""")
                }
            }
            "/api/v1/me" -> fakeAntwort(ex, 200, ME_JSON)
            "/api/v1/me/media-key" -> fakeAntwort(ex, 200, """{"key":"MK","gueltigSek":21600}""")
            "/api/v1/news" -> fakeAntwort(ex, 403, """{"error":"verboten"}""")
            else -> fakeAntwort(ex, 404, """{"error":"nicht gefunden"}""")
        }
    }
    server.start()
    try {
        val adresse = "http://127.0.0.1:${server.address.port}"
        try {
            ApiClient(adresse).profiles()
            fehler.add("Profile von unterwegs kamen durch")
            geprueft++
        } catch (e: BobcineException.Unterwegs) {
            geprueft++
            gleich("unterwegs ist eine 403", 403, e.status)
        }

        val store = MemoryTokenStore(serverUrl = adresse)
        val s = SessionController(store)
        s.start()
        val stand = s.stage
        pruefe("von unterwegs: Anmelden mit Name", stand is Stage.ChoosingProfile && stand.unterwegs &&
            stand.profiles.isEmpty())

        s.unlockByName("Zu", "1")
        gleich("429: die Meldung des Servers", "Zu viele Versuche. Versuch es in 5 Minuten wieder.", s.lastError)
        s.unlockByName("Alex", "falsch")
        gleich("falscher PIN", "das stimmt nicht", s.lastError)
        pruefe("noch nicht angemeldet", s.stage is Stage.ChoosingProfile)
        s.unlockByName("Alex", "")
        pruefe("ohne PIN gar nicht erst gefragt", s.lastError != null && koerper.size == 2)

        s.unlockByName(" Alex ", "1234", "Testhandy")
        pruefe("angemeldet", s.stage is Stage.SignedIn)
        gleich("Token gemerkt", "T", store.token)
        gleich("Schlüssel vor dem ersten Bildschirm", "MK", s.client.medienSchluessel)
        val j = Json.parse(koerper.last())
        gleich("mit Namen, getrimmt", "Alex", j["name"].text)
        gleich("ohne Kennung", null, j["profileId"].text)
        gleich("mit Gerätenamen", "Testhandy", j["deviceName"].text)
        pruefe("mit Geräteart", j["deviceKind"].text != null)

        // Eine gewöhnliche 403 bleibt eine gewöhnliche.
        wirftFehler("andere 403 ist kein unterwegs") {
            try { ApiClient(adresse, "T").news() } catch (e: BobcineException.Unterwegs) { }
            throw IllegalStateException("erwartet")
        }
    } finally {
        server.stop(0)
    }
}

// ---------------------------------------------------------------- Neuer Schutz nach Zurücksetzen

/**
 * Nach einem Zurücksetzen mit Passwort: Die App fragt das neue Passwort
 * zweimal, schickt es erst bei gleichen Eingaben, mit neuArt „password",
 * und zeigt die Meldung des Servers, wenn es nicht passt.
 */
private fun neuerSchutzTests() {
    val server = com.sun.net.httpserver.HttpServer.create(
        java.net.InetSocketAddress("127.0.0.1", 0), 0)
    val koerper = mutableListOf<String>()
    server.createContext("/api/v1/") { ex ->
        when (ex.requestURI.path) {
            "/api/v1/hello" -> fakeAntwort(ex, 200, """{"server":"Lumen","version":"t","setUp":true}""")
            "/api/v1/profiles" -> fakeAntwort(ex, 403,
                """{"error":"von unterwegs gibt es keine profilauswahl","code":"unterwegs"}""")
            "/api/v1/unlock" -> {
                val text = ex.requestBody.readBytes().toString(Charsets.UTF_8)
                koerper.add(text)
                val j = Json.parse(text)
                val neu = j["neu"].text
                when {
                    j["secret"].text != "einmalcode" -> fakeAntwort(ex, 401, """{"error":"das stimmt nicht"}""")
                    neu == null -> fakeAntwort(ex, 409,
                        """{"error":"Lege jetzt dein eigenes Passwort fest.","code":"neue_pin_noetig","art":"password"}""")
                    neu.length < 8 -> fakeAntwort(ex, 400,
                        """{"error":"Ein Passwort braucht mindestens acht Zeichen.","code":"neue_pin_ungueltig","art":"password"}""")
                    else -> fakeAntwort(ex, 200, """{"token":"T","account":{"id":"acc_1","name":"Alex"}}""")
                }
            }
            "/api/v1/me" -> fakeAntwort(ex, 200, ME_JSON)
            "/api/v1/me/media-key" -> fakeAntwort(ex, 200, """{"key":"MK","gueltigSek":21600}""")
            else -> fakeAntwort(ex, 404, """{"error":"nicht gefunden"}""")
        }
    }
    server.start()
    try {
        val s = SessionController(MemoryTokenStore(serverUrl = "http://127.0.0.1:${server.address.port}"))
        s.start()
        s.unlockByName("Alex", "einmalcode")
        gleich("Meldung des Servers", "Lege jetzt dein eigenes Passwort fest.", s.lastError)
        gleich("Art vom Server", "password", s.neuerSchutz?.art)
        gleich("Überschrift erste Eingabe", "Neues Passwort festlegen", s.neuerSchutz?.titel)
        s.unlockByName("Alex", "meinpasswort")
        gleich("erste Eingabe geht nicht zum Server", 1, koerper.size)
        gleich("Überschrift zweite Eingabe", "Noch einmal", s.neuerSchutz?.titel)
        s.unlockByName("Alex", "meinpasswrt")
        gleich("Tippfehler: nichts geschickt", 1, koerper.size)
        gleich("Tippfehler gemeldet", "Die beiden Eingaben stimmen nicht überein.", s.lastError)
        gleich("Tippfehler: von vorn", "Neues Passwort festlegen", s.neuerSchutz?.titel)
        s.unlockByName("Alex", "kurz")
        s.unlockByName("Alex", "kurz")
        gleich("zu kurz: Meldung des Servers", "Ein Passwort braucht mindestens acht Zeichen.", s.lastError)
        gleich("zu kurz: mit neuArt password", "password", Json.parse(koerper.last())["neuArt"].text)
        gleich("zu kurz: mit dem Einmal-Code", "einmalcode", Json.parse(koerper.last())["secret"].text)
        gleich("zu kurz: von vorn", "Neues Passwort festlegen", s.neuerSchutz?.titel)
        s.unlockByName("Alex", "meinpasswort")
        s.unlockByName("Alex", "meinpasswort")
        pruefe("angemeldet mit eigenem Passwort", s.stage is Stage.SignedIn && s.neuerSchutz == null)
        val j = Json.parse(koerper.last())
        gleich("neues Passwort", "meinpasswort", j["neu"].text)
        gleich("neuArt", "password", j["neuArt"].text)
    } finally {
        server.stop(0)
    }
}

// ---------------------------------------------------------------- Anmeldung behalten

/**
 * Nur eine 401 kostet die Anmeldung. Ein überlasteter Server (503, 429)
 * beim Start darf das gespeicherte Token nicht löschen. Und eine späte 401
 * für ein altes Token löscht nicht das neue.
 */
private fun anmeldungBehaltenTests() {
    var meStatus = 503
    var spaete401 = false
    val server = com.sun.net.httpserver.HttpServer.create(
        java.net.InetSocketAddress("127.0.0.1", 0), 0)
    server.createContext("/api/v1/") { ex ->
        when (ex.requestURI.path) {
            "/api/v1/hello" -> fakeAntwort(ex, 200, """{"server":"Lumen","version":"t","setUp":true}""")
            "/api/v1/profiles" -> fakeAntwort(ex, 200, "[]")
            "/api/v1/me" -> when (meStatus) {
                200 -> fakeAntwort(ex, 200, ME_JSON)
                401 -> fakeAntwort(ex, 401, """{"error":"abgemeldet"}""")
                else -> fakeAntwort(ex, meStatus, """{"error":"gerade nicht"}""")
            }
            "/api/v1/me/media-key" -> fakeAntwort(ex, 200, """{"key":"MK","gueltigSek":21600}""")
            "/api/v1/news" -> {
                if (spaete401) Thread.sleep(300)
                fakeAntwort(ex, 401, """{"error":"abgemeldet"}""")
            }
            else -> fakeAntwort(ex, 404, """{"error":"nicht gefunden"}""")
        }
    }
    server.start()
    try {
        val adresse = "http://127.0.0.1:${server.address.port}"
        val store = MemoryTokenStore(serverUrl = adresse, token = "ALT")

        // 503 beim Start: Token bleibt, zurück zur Adresse mit Meldung.
        val s = SessionController(store)
        s.start()
        pruefe("503: zurück zur Adresse", s.stage is Stage.NeedsServer)
        gleich("503: Token bleibt gespeichert", "ALT", store.token)
        pruefe("503: Client behält das Token", s.client.isSignedIn)

        meStatus = 429
        s.start()
        gleich("429: Token bleibt gespeichert", "ALT", store.token)

        // Server wieder da: mit demselben Token hinein.
        meStatus = 200
        s.start()
        pruefe("danach angemeldet", s.stage is Stage.SignedIn)

        // 401: jetzt ist das Token wirklich weg.
        meStatus = 401
        s.start()
        gleich("401: Token gelöscht", null, store.token)
        pruefe("401: Profilwahl", s.stage is Stage.ChoosingProfile)

        // Rückruf bei 401 — genau einmal, und das Token ist danach weg.
        var gerufen = 0
        val c = ApiClient(adresse, "T1")
        c.beiAbmeldung = { gerufen++ }
        try { c.news(); fehler.add("401 ohne Fehler"); geprueft++ } catch (e: BobcineException.SignedOut) { geprueft++ }
        gleich("Rückruf bei 401", 1, gerufen)
        pruefe("Token nach 401 weg", !c.isSignedIn)

        // Späte 401 für ein altes Token: das neue bleibt, kein Rückruf.
        spaete401 = true
        val d = ApiClient(adresse, "ALT")
        var dGerufen = 0
        d.beiAbmeldung = { dGerufen++ }
        val faden = Thread {
            try { d.news() } catch (e: BobcineException) { /* erwartet */ }
        }
        faden.start()
        Thread.sleep(100)
        d.token = "NEU"
        faden.join(5000)
        gleich("späte 401: neues Token bleibt", "NEU", d.token)
        gleich("späte 401: kein Rückruf", 0, dGerufen)
    } finally {
        server.stop(0)
    }
}

// ---------------------------------------------------------------- HLS-Sitzung, Untertitel

/** Die HLS-Sitzung beenden und auf Untertitel warten, die noch gezogen werden. */
private fun hlsUndUntertitelTests() {
    gleich("Kennung aus der Medienliste", "s_42",
        HlsSitzung.kennung("http://nas:8097/api/v1/stream/f_1/hls/s_42/media.m3u8?key=K", "f_1"))
    gleich("Kennung aus einem Segment", "s_42", HlsSitzung.kennung("/api/v1/stream/f_1/hls/s_42/17.ts", "f_1"))
    gleich("Hauptliste hat keine", null, HlsSitzung.kennung("/api/v1/stream/f_1/hls/master.m3u8?key=K", "f_1"))
    gleich("andere Datei", null, HlsSitzung.kennung("/api/v1/stream/f_2/hls/s_42/media.m3u8", "f_1"))
    gleich("kein HLS", null, HlsSitzung.kennung("/api/v1/stream/f_1?key=K", "f_1"))

    var versuche = 0
    val geloescht = mutableListOf<String>()
    val server = com.sun.net.httpserver.HttpServer.create(
        java.net.InetSocketAddress("127.0.0.1", 0), 0)
    server.createContext("/api/v1/") { ex ->
        val pfad = ex.requestURI.path
        when {
            ex.requestMethod == "DELETE" -> { geloescht.add(pfad); fakeAntwort(ex, 204, "") }
            pfad == "/api/v1/stream/f_1/subtitles/2.vtt" -> {
                versuche++
                val kurz = ex.requestURI.query?.contains("warten=1") == true
                when {
                    versuche >= 3 -> { ex.responseHeaders.add("Content-Type", "text/vtt")
                                       val b = "WEBVTT\n".toByteArray()
                                       ex.sendResponseHeaders(200, b.size.toLong())
                                       ex.responseBody.use { it.write(b) } }
                    kurz -> fakeAntwort(ex, 503, """{"code":"wird_vorbereitet","fortschritt":0.2}""")
                    else -> fakeAntwort(ex, 202, """{"code":"wird_vorbereitet","fortschritt":0.5}""")
                }
            }
            else -> fakeAntwort(ex, 404, """{"error":"diese untertitelspur gibt es nicht"}""")
        }
    }
    server.start()
    try {
        val c = ApiClient("http://127.0.0.1:${server.address.port}", "T")
        pruefe("kurz: 503 heisst noch nicht", !c.untertitelBereit("f_1", 2, kurz = true))
        pruefe("202 heisst noch nicht", !c.untertitelBereit("f_1", 2))
        pruefe("dann fertig", c.untertitelBereit("f_1", 2))
        wirftFehler("Spur gibt es nicht") { c.untertitelBereit("f_1", 9) }

        c.hlsBeenden("f_1", "s_42")
        gleich("DELETE der Sitzung", listOf("/api/v1/stream/f_1/hls/s_42"), geloescht)
    } finally {
        server.stop(0)
    }
}

// ---------------------------------------------------------------- Unverschlüsselt nach draussen

private fun adresswarnungTests() {
    for (a in listOf("192.168.1.20", "10.0.0.5:8097", "172.20.1.1", "nas", "bobcine.local:8097",
                     "localhost", "127.0.0.1", "100.101.102.103", "http://[fd00::1]:8097", "nas.lan",
                     "https://bobcine.example.org", "https://203.0.113.5:8443")) {
        pruefe("keine Warnung: $a", !Adresswarnung.unverschluesseltAusserhalb(a))
    }
    for (a in listOf("bobcine.example.org", "http://203.0.113.5:8097", "8.8.8.8", "172.32.0.1",
                     "100.128.0.1", "http://[2001:db8::1]:8097")) {
        pruefe("Warnung: $a", Adresswarnung.unverschluesseltAusserhalb(a))
    }
    pruefe("leer: keine Warnung", !Adresswarnung.unverschluesseltAusserhalb(""))
}

// ---------------------------------------------------------------- Eigene Wiedergaben

private fun wiedergabenTests() {
    val liste = Json.parse("""[
        {"id":"w1","deviceName":"Wohnzimmer","deviceKind":"tv","mode":"transcode","detail":"4K hevc → 1080p h264"},
        {"id":"w2","deviceName":"","deviceKind":"phone","mode":"direct","detail":"1080p h264"},
        {"id":"w3","deviceName":"Mac","deviceKind":"mac","mode":"direct","detail":""}
    ]""").list.map { EigeneWiedergabe.from(it) }
    gleich("drei Wiedergaben", 3, liste.size)
    gleich("Kennung", "w1", liste[0].id)
    gleich("Gerät", "Wohnzimmer", liste[0].geraet)
    pruefe("umgewandelt", liste[0].wirdUmgewandelt && !liste[1].wirdUmgewandelt)
    gleich("Zeile umgewandelt", "wird umgewandelt · 4K hevc → 1080p h264", liste[0].zeile)
    gleich("Zeile direkt", "direkt · 1080p h264", liste[1].zeile)
    gleich("ohne Namen die Art", "Handy", liste[1].geraet)
    gleich("ohne Detail nur die Art", "direkt", liste[2].zeile)
    wirftFehler("ohne Kennung unbrauchbar") { EigeneWiedergabe.from(Json.parse("""{"mode":"direct"}""")) }

    // Gegen einen Testserver: holen und beenden.
    val server = com.sun.net.httpserver.HttpServer.create(
        java.net.InetSocketAddress("127.0.0.1", 0), 0)
    val laufend = mutableListOf("w1", "w2")
    server.createContext("/api/v1/me/playbacks") { ex ->
        val pfad = ex.requestURI.path
        when {
            ex.requestMethod == "GET" && pfad == "/api/v1/me/playbacks" -> fakeAntwort(ex, 200,
                laufend.joinToString(",", "[", "]") { """{"id":"$it","deviceName":"G $it","deviceKind":"tv","mode":"direct","detail":"720p h264"}""" })
            ex.requestMethod == "DELETE" -> {
                val id = pfad.substringAfterLast('/')
                if (laufend.remove(id)) fakeAntwort(ex, 204, "")
                else fakeAntwort(ex, 404, """{"error":"diese wiedergabe läuft nicht mehr"}""")
            }
            else -> fakeAntwort(ex, 404, """{"error":"nicht gefunden"}""")
        }
    }
    server.start()
    try {
        val c = ApiClient("http://127.0.0.1:${server.address.port}", "TOKEN")
        gleich("zwei laufen", listOf("w1", "w2"), c.meineWiedergaben().map { it.id })
        c.wiedergabeBeenden("w1")
        gleich("eine beendet", listOf("w2"), c.meineWiedergaben().map { it.id })
        try {
            c.wiedergabeBeenden("w1")
            fehler.add("zweites Beenden ohne Fehler")
            geprueft++
        } catch (e: BobcineException.Server) {
            geprueft++
            gleich("schon beendet: Meldung des Servers", "diese wiedergabe läuft nicht mehr", e.message)
        }
    } finally {
        server.stop(0)
    }
}

// ---------------------------------------------------------------- Jahr, Person, Stöbern

/** Bei Serien der Zeitraum, sonst das Jahr. */
private fun jahresTests() {
    fun serie(rest: String) = titel("""{"id":"s","title":"S","kind":"series","year":2014$rest}""")
    gleich("läuft noch", "seit 2014", serie(""","laeuftNoch":true""").jahresText)
    gleich("abgeschlossen", "2014–2020", serie(""","laeuftNoch":false,"endYear":2020""").jahresText)
    gleich("abgeschlossen im selben Jahr", "2014", serie(""","laeuftNoch":false,"endYear":2014""").jahresText)
    gleich("abgeschlossen ohne Ende", "2014", serie(""","laeuftNoch":false""").jahresText)
    gleich("Serie ohne Angabe", "2014", serie(""","endYear":2020""").jahresText)
    gleich("Film bleibt ein Jahr", "1999",
        titel("""{"id":"m","title":"M","kind":"movie","year":1999,"laeuftNoch":false,"endYear":2005}""").jahresText)
    gleich("ohne Jahr nichts", null, titel("""{"id":"m","title":"M"}""").jahresText)
    gleich("Zeile unter dem Titel", "seit 2014",
        serie(""","laeuftNoch":true""").subtitleLine)
    pruefe("Titelseite nimmt den Zeitraum",
        Titelseite.metaZeile(serie(""","laeuftNoch":false,"endYear":2020""")).startsWith("2014–2020"))

    // Das Herz
    pruefe("Favorit gelesen", titel("""{"id":"a","title":"A","favorite":true}""").favorite)
    pruefe("ohne Angabe kein Favorit", !titel("""{"id":"a","title":"A"}""").favorite)
}

/** Die Personenseite. */
private fun personTests() {
    // Issue #9: weitere Filme und Serien — tolerant lesen, Rolle und Folgen.
    val fg = Filmografie.from(Json.parse("""{"verfuegbar":true,
        "vorhanden":[{"id":"it_1","title":"Da"}],
        "fehlend":[
          {"art":"series","tmdbId":4004,"titel":"Hauptrolle","originaltitel":"Main Part","jahr":2020,
           "erscheint":"2020-01-01","erschienen":true,"poster":"/api/v1/wishes/poster/w185/haupt.jpg",
           "rolle":"Kommissarin","folgen":12,"beschreibung":"","wunsch":{"id":"w1","state":"open"}},
          {"art":"movie","tmdbId":"3003","titel":"Kommt","erscheint":"2099-03-01","erschienen":false,
           "rolle":"","folgen":0,"wunsch":null},
          {"art":"movie","titel":"ohne Kennung"}]}"""))
    pruefe("Filmografie verfügbar", fg.verfuegbar)
    gleich("Filmografie: vorhanden", listOf("it_1"), fg.vorhanden.map { it.id })
    gleich("Filmografie: kaputter Eintrag fällt weg", listOf("series:4004", "movie:3003"), fg.fehlend.map { it.schluessel })
    gleich("Filmografie: Rolle und Folgen", "als Kommissarin · 12 Folgen", fg.fehlend[0].rollenZeile)
    gleich("Filmografie: ohne Rolle", null, fg.fehlend[1].rollenZeile)
    gleich("Filmografie: Wunsch", "open", fg.fehlend[0].wunsch?.state)
    gleich("Filmografie: Hinweis kommend", "Erscheint am 1.3.2099", fg.fehlend[1].alsFehlend().hinweis)
    gleich("Filmografie: leer", 0, Filmografie.from(Json.parse("{}")).fehlend.size)
    val p = PersonInfo.from(Json.parse("""{"name":"Jude Law","bio":"Ein Schauspieler.","bioSprache":"en",
        "geboren":"1972-12-29","geburtsort":"London","gestorben":"",
        "quellen":[{"name":"TMDb","url":"https://www.themoviedb.org/person/9642"},
                   {"name":"Wikipedia","url":"javascript:alert(1)"}],
        "bild":"/api/v1/persons/Jude%20Law/bild"}"""))
    gleich("Name", "Jude Law", p.name)
    gleich("Lebensdaten", "geboren 29.12.1972 in London", p.lebensZeile)
    gleich("Quellen", "Quelle: TMDb, Wikipedia", p.quellenZeile)
    pruefe("nur Englisch", p.nurEnglisch)
    gleich("https taugt als Link", "https://www.themoviedb.org/person/9642", p.quellen[0].sichereUrl)
    gleich("javascript: nicht", null, p.quellen[1].sichereUrl)
    gleich("intent: nicht", null, Quelle("x", "intent://x#Intent;end").sichereUrl)
    gleich("http ohne Host nicht", null, Quelle("x", "http:///x").sichereUrl)
    val tot = PersonInfo.from(Json.parse("""{"name":"X","bio":"Text","bioSprache":"de",
        "geboren":"1920-01-02","gestorben":"2001-03-04"}"""))
    gleich("mit Tod, ohne Ort", "geboren 2.1.1920 · gestorben 4.3.2001", tot.lebensZeile)
    pruefe("deutsch: kein Hinweis", !tot.nurEnglisch)
    val leer = PersonInfo.from(Json.parse("""{"name":"Y"}"""))
    gleich("ohne Daten keine Zeile", null, leer.lebensZeile)
    gleich("ohne Quellen keine Zeile", null, leer.quellenZeile)
    pruefe("ohne Bio kein Hinweis", !leer.nurEnglisch)
}

/** Herz und Stöbern gegen einen kleinen Testserver: was die App fragt. */
private fun stoebernTests() {
    gleich("Sortierungen wie im Browser",
        listOf("title", "added", "premiered", "rating", "runtime", "lastwatched", "unwatched", "random"),
        Sortierung.entries.map { it.schluessel })
    pruefe("Laufzeit nur bei Filmen", Sortierung.LAUFZEIT in Sortierung.faelle("movie") &&
        Sortierung.LAUFZEIT !in Sortierung.faelle("series"))
    gleich("Aufschrift", "Ungesehene zuerst", Sortierung.UNGESEHEN.titel("series"))
    pruefe("Leiste nur nach Titel", Sortierung.TITEL.mitLeiste && !Sortierung.HINZUGEFUEGT.mitLeiste)
    gleich("gemerkt gelesen", Sortierung.HINZUGEFUEGT to false, Sortierung.aus("added:asc", "movie"))
    gleich("ohne Richtung die übliche", Sortierung.BEWERTUNG to true, Sortierung.aus("rating", "movie"))
    gleich("Laufzeit gibt es bei Serien nicht", null, Sortierung.aus("runtime:asc", "series"))
    gleich("alter Wert unbekannt", null, Sortierung.aus("year-asc", "movie"))
    gleich("zum Merken", "title:desc", Sortierung.TITEL.wert(true))
    gleich("Profilschlüssel", "sort.series", Sortierung.prefSchluessel("series"))
    gleich("absteigend von Z", "Z", Buchstaben.reihe(true).first())
    gleich("absteigend die Raute zuletzt", Buchstaben.RAUTE, Buchstaben.reihe(true).last())
    gleich("27 Buchstaben", 27, Buchstaben.ALLE.size)
    gleich("zuerst die Raute", Buchstaben.RAUTE, Buchstaben.ALLE.first())
    val b = Buchstaben.from(Json.parse("""{"A":12,"#":3,"Q":"x"}"""))
    gleich("A gezählt", 12, b.anzahl("A"))
    pruefe("Raute wählbar", b.waehlbar(Buchstaben.RAUTE))
    pruefe("Z nicht wählbar", !b.waehlbar("Z"))
    pruefe("Unlesbares fällt weg", !b.waehlbar("Q"))

    val server = com.sun.net.httpserver.HttpServer.create(
        java.net.InetSocketAddress("127.0.0.1", 0), 0)
    val anfragen = mutableListOf<String>()
    val favoriten = mutableListOf<String>()
    server.createContext("/api/v1/") { ex ->
        val pfad = ex.requestURI.rawPath
        val frage = ex.requestURI.rawQuery ?: ""
        synchronized(anfragen) { anfragen.add("${ex.requestMethod} $pfad?$frage") }
        when {
            pfad.startsWith("/api/v1/favorites/") -> {
                val id = pfad.substringAfterLast('/')
                if (ex.requestMethod == "PUT") favoriten.add(id) else favoriten.remove(id)
                fakeAntwort(ex, 204, "")
            }
            pfad == "/api/v1/items/letters" -> fakeAntwort(ex, 200, """{"A":2,"#":1}""")
            pfad == "/api/v1/items" && "offset=0" in frage && "liste=" in frage ->
                fakeAntwort(ex, 200, """{"items":[{"id":"a","title":"A","favorite":true}],
                    "gesamt":2,"offset":0,"weiter":true,"genres":[]}""")
            pfad == "/api/v1/items" && "liste=" in frage ->
                fakeAntwort(ex, 200, """{"items":[{"id":"b","title":"B","favorite":true}],
                    "gesamt":2,"offset":1,"weiter":false,"genres":[]}""")
            pfad == "/api/v1/items" -> fakeAntwort(ex, 200,
                """{"items":[],"gesamt":0,"offset":0,"weiter":false,"genres":[]}""")
            pfad == "/api/v1/wishes/vorschlaege" -> fakeAntwort(ex, 200,
                """{"vorschlaege":[
                    {"art":"movie","titel":"Dune","originaltitel":"Dune: Part One","jahr":2021,"tmdbId":"438631",
                     "imdbId":"tt1160419","poster":"/api/v1/wishes/poster/w92/d.jpg","schonDa":false,"schonGewuenscht":true},
                    {"art":"series","titel":"Dune: Prophecy","jahr":2024,"tmdbId":"90228","schonDa":true,"itemId":"s1","schonGewuenscht":false},
                    {"art":"movie","jahr":1984,"tmdbId":"841"}]}""")
            pfad == "/api/v1/untertitel/verfuegbar" -> fakeAntwort(ex, 200, """{"verfuegbar":true,"sprachen":["de","en"]}""")
            pfad == "/api/v1/items/film1/untertitel/suche" -> fakeAntwort(ex, 200,
                """{"treffer":[
                    {"id":"1","dateiId":11,"sprache":"en","downloads":900,"release":"Film.2021.WEB"},
                    {"id":"2","dateiId":22,"sprache":"de","downloads":10,"hashTreffer":true,"dateiname":"film.de.srt","hoergeschaedigt":true},
                    {"id":"3","dateiId":0,"sprache":"de"}],
                   "datei":"mp4","sprachen":["de","en"],"hash":true}""")
            pfad == "/api/v1/items/film1/untertitel" && ex.requestMethod == "POST" -> {
                val koerper = ex.requestBody.readBytes().toString(Charsets.UTF_8)
                synchronized(anfragen) { anfragen.add("KÖRPER $koerper") }
                fakeAntwort(ex, 200, """{"tracks":[{"index":0,"kind":"video"},
                    {"index":3,"kind":"subtitle","language":"de","external":true}],"neu":3,"rest":17}""")
            }
            // Zwei Fassungen: der Server stellt die direkt abspielbare vorn.
            pfad == "/api/v1/items/film1" -> fakeAntwort(ex, 200,
                """{"item":{"id":"film1","title":"F","kind":"movie"},"files":[
                    {"id":"mp4","container":"mp4","partNo":1},
                    {"id":"mkv","container":"mkv","partNo":1}]}""")
            pfad == "/api/v1/persons/Tom%20Hanks" -> fakeAntwort(ex, 200,
                """{"name":"Tom Hanks","bio":"B","bioSprache":"de","bild":"/api/v1/persons/Tom%20Hanks/bild"}""")
            else -> fakeAntwort(ex, 404, """{"error":"nicht gefunden"}""")
        }
    }
    server.start()
    try {
        val adresse = "http://127.0.0.1:${server.address.port}"
        val c = ApiClient(adresse, "TOKEN")
        c.imHintergrundErneuern = false
        c.medienSchluesselSetzen("K1")

        c.addFavorite("it_1")
        gleich("Herz gesetzt", listOf("it_1"), favoriten.toList())
        c.removeFavorite("it_1")
        gleich("Herz weg", emptyList<String>(), favoriten.toList())
        pruefe("PUT und DELETE", anfragen.any { it.startsWith("PUT /api/v1/favorites/it_1") } &&
            anfragen.any { it.startsWith("DELETE /api/v1/favorites/it_1") })

        val fav = c.listeGanz("favoriten", "movie")
        gleich("Favoriten über zwei Seiten", listOf("a", "b"), fav.items.map { it.id })
        pruefe("Favoriten: Liste, Art, Grösse", anfragen.any {
            "liste=favoriten" in it && "kind=movie" in it && "limit=200" in it && "seite=1" in it })
        pruefe("Liste ohne eigene Sortierung", anfragen.filter { "liste=" in it }.none { "sort=" in it })
        c.liste("merkliste")
        pruefe("Merkliste vom Server", anfragen.any { "liste=merkliste" in it && "kind=" !in it })

        c.seite("movie", sort = "title", buchstabe = Buchstaben.RAUTE)
        pruefe("Raute kodiert", anfragen.any { "buchstabe=%23" in it && "sort=title" in it })
        c.seite("series", sort = "premiered", dir = "asc")
        pruefe("Älteste zuerst", anfragen.any { "sort=premiered" in it && "dir=asc" in it && "kind=series" in it && "buchstabe" !in it })
        c.seite("movie", sort = "random", offset = 60, seed = 4711L)
        pruefe("Zufall mit Samen", anfragen.any { "sort=random" in it && "seed=4711" in it })

        val bs = c.buchstaben("movie", "Drama")
        gleich("Leiste gezählt", 2, bs.anzahl("A"))
        pruefe("Leiste mit Art und Genre", anfragen.any {
            it.startsWith("GET /api/v1/items/letters?") && "kind=movie" in it && "genre=Drama" in it })

        // Fassungen: die App meldet, was sie kann, und startet, was der Server vorn hinstellt.
        val profil = DeviceProfile("T", "phone", listOf("h264", "hevc"), listOf("mp4", "mkv"),
            listOf("aac"), 2160, true)
        val film = c.item("film1", profil)
        gleich("Start: die erste Fassung des Servers", "mp4", Fassungen.datei(film.files, null)?.id)
        gleich("gewählte Fassung bleibt", "mkv", Fassungen.datei(film.files, "mkv")?.id)
        pruefe("Titel mit Fähigkeiten des Geräts", anfragen.any {
            it.startsWith("GET /api/v1/items/film1?") && "codecs=h264%2Chevc" in it &&
                "containers=mp4%2Cmkv" in it && "maxHeight=2160" in it && "hdr=1" in it })

        // Wünschen mit Vorschlägen: was TMDb kennt, über den Server.
        val vs = c.wunschVorschlaege("  dune ")
        pruefe("Vorschläge: Suche getrimmt", anfragen.any { it.startsWith("GET /api/v1/wishes/vorschlaege?q=dune") })
        gleich("Vorschläge: kaputter Eintrag fällt weg", listOf("438631", "90228"), vs.liste.map { it.tmdbId })
        gleich("Vorschlag: Originaltitel", "Dune: Part One", vs.liste[0].originaltitel)
        pruefe("Vorschlag: schon gewünscht", vs.liste[0].schonGewuenscht && !vs.liste[0].schonDa)
        pruefe("Vorschlag: Serie schon da", vs.liste[1].istSerie && vs.liste[1].schonDa && vs.liste[1].itemId == "s1")
        gleich("Vorschlag: Poster mit Schlüssel", "$adresse/api/v1/wishes/poster/w92/d.jpg?key=K1",
            c.bildUrl(vs.liste[0].poster))
        pruefe("ohne Schlüssel erkannt", WunschVorschlaege.from(Json.parse("""{"vorschlaege":[],"ohneSchluessel":true}""")).ohneSchluessel)
        pruefe("ein Zeichen: nicht fragen", !WunschVorschlaege.fragen(" d "))
        pruefe("zwei Zeichen: fragen", WunschVorschlaege.fragen("du"))

        // Untertitel suchen und holen.
        val ut = c.untertitelVerfuegbar()
        pruefe("Untertitel verfügbar", ut.verfuegbar && ut.sprachen == listOf("de", "en"))
        val su = c.untertitelSuchen("film1", "mp4")
        pruefe("Untertitelsuche mit Datei, ohne Sprachen", anfragen.any {
            it.startsWith("GET /api/v1/items/film1/untertitel/suche?") && "datei=mp4" in it && "sprachen" !in it })
        gleich("Treffer: passender zuerst, unvollständiger weg", listOf(22, 11), su.treffer.map { it.dateiId })
        gleich("Treffer: Name aus Release", "Film.2021.WEB", su.treffer[1].name)
        gleich("Treffer: sonst Dateiname", "film.de.srt", su.treffer[0].name)
        c.untertitelSuchen("film1", null, listOf("de", "fr"), "Dune")
        pruefe("Untertitelsuche mit Sprachen und Name", anfragen.any {
            "untertitel/suche?" in it && "sprachen=de%2Cfr" in it && "name=Dune" in it && "datei" !in it })
        val geholt = c.untertitelHolen("film1", su.datei, su.treffer[0])
        gleich("geholte Spur", 3, geholt.spur?.index)
        gleich("Rest heute", 17, geholt.rest)
        pruefe("Holen schickt Datei, Treffer und Art", anfragen.any {
            it.startsWith("KÖRPER ") && "\"datei\":\"mp4\"" in it && "\"dateiId\":22" in it &&
                "\"sprache\":\"de\"" in it && "\"hoergeschaedigt\":true" in it && "\"erzwungen\":false" in it })

        val p = c.person("Tom Hanks")
        gleich("Person mit Leerzeichen im Pfad", "Tom Hanks", p?.name)
        gleich("Foto mit Schlüssel", "$adresse/api/v1/persons/Tom%20Hanks/bild?key=K1",
            p?.let { c.personBildUrl(it) })
        pruefe("Foto ohne Token", p?.let { c.personBildUrl(it) }?.contains("TOKEN") == false)
        gleich("unbekannte Person: null", null, c.person("Niemand"))
    } finally {
        server.stop(0)
    }
}

// ---------------------------------------------------------------- Neue Nutzerfunktionen

/** Trickplay: Einheit des Abstands, die Kachel für eine Stelle, Ränder. */
private fun trickplayTests() {
    val t = Trickplay.from(Json.parse("""
        {"intervall":10000,"breite":320,"hoehe":180,"spalten":10,"zeilen":10,"bilder":250,
         "blaetter":["/api/v1/stream/f1/trickplay/0.jpg","/api/v1/stream/f1/trickplay/1.jpg",
                     "/api/v1/stream/f1/trickplay/2.jpg"]}
    """))
    pruefe("Trickplay brauchbar", t.brauchbar)
    gleich("Millisekunden erkannt", 10.0, t.intervallSekunden)
    gleich("Sekunden bleiben Sekunden", 5.0, t.copy(intervall = 5.0).intervallSekunden)
    gleich("Anfang", Trickplay.Kachel(0, 0, 0, 320, 180), t.kachel(0.0))
    // 125 s → Bild 12 → Blatt 0, Spalte 2, Zeile 1
    gleich("mitten im ersten Blatt", Trickplay.Kachel(0, 640, 180, 320, 180), t.kachel(125.0))
    // 1005 s → Bild 100 → Blatt 1, erste Kachel
    gleich("zweites Blatt", Trickplay.Kachel(1, 0, 0, 320, 180), t.kachel(1005.0))
    gleich("hinter dem Ende das letzte Bild", 2, t.kachel(99_999.0)?.blatt)
    gleich("vor dem Anfang das erste", 0, t.kachel(-5.0)?.blatt)
    pruefe("NaN gibt nichts", t.kachel(Double.NaN) == null)
    pruefe("ohne Blätter unbrauchbar", !t.copy(blaetter = emptyList()).brauchbar)
    pruefe("leere Antwort unbrauchbar", !Trickplay.from(Json.parse("{}")).brauchbar)
}

/** Herunterladen: Grössen, Namen, Meldungen und die gespeicherten Angaben. */
private fun herunterladenTests() {
    gleich("Gesamt aus Content-Range", 1000L, Herunterladen.gesamtGroesse("bytes 100-999/1000", 900, 100))
    gleich("Gesamt ohne Range", 1100L, Herunterladen.gesamtGroesse(null, 1000, 100))
    gleich("Gesamt unbekannt", 0L, Herunterladen.gesamtGroesse("bytes 0-9/*", -1, 0))
    gleich("MB", "850 MB", Herunterladen.groesse(850_000_000))
    gleich("GB mit Dezimalpunkt (de-CH)", "4.2 GB", Herunterladen.groesse(4_200_000_000))
    gleich("sicherer Name", "Der_Film_2020_.mkv", Herunterladen.sichererName("Der/Film:2020?.mkv"))
    pruefe("kein Punkt vorne", !Herunterladen.sichererName("..geheim").startsWith("."))

    val info = DownloadInfo.from(Json.parse("""
        {"erlaubt":true,"dateien":[{"fileId":"f1","dateiname":"Film.mkv","groesse":4200000000,"hoehe":1080},
                                   {"dateiname":"ohne Kennung"}]}
    """))
    pruefe("erlaubt", info.erlaubt)
    gleich("Datei ohne Kennung fällt weg", 1, info.dateien.size)
    gleich("Beschriftung", "1080p · 4.2 GB", info.dateien[0].beschriftung)
    pruefe("ohne Angabe nicht erlaubt", !DownloadInfo.from(Json.parse("{}")).erlaubt)

    gleich("kein_download", "Für dieses Profil sind Downloads nicht freigegeben.",
        Herunterladen.meldung(BobcineException.Server("x", 403, "kein_download")))
    gleich("zu_viele_downloads", "Es laufen gerade zu viele Downloads. Versuch es später noch einmal.",
        Herunterladen.meldung(BobcineException.Server("x", 429, "zu_viele_downloads")))

    // Alte Einträge kennen Staffel und Folge nur als Satz, neue als Zahlen.
    fun folge(id: String, serie: String, unten: String, s: Int? = null, f: Int? = null, t: String = "") =
        Heruntergeladen(id, "f", serie, unten, "x.mkv", 1, Heruntergeladen.FERTIG, staffel = s, folge = f, folgenTitel = t)
    val alt = folge("a", "Dark", "Staffel 1, Folge 3 · Vergangenheit")
    gleich("Download: alter Eintrag als Folge", Heruntergeladen.Folge(1, 3, "Vergangenheit"), alt.alsFolge)
    gleich("Download: Film ist keine Folge", null, folge("m", "Film", "2010").alsFolge)
    val neu = folge("b", "Dark", "S1 F2 · Lügen", 1, 2, "Lügen")
    gleich("Download: Folge übersteht das Speichern", neu, Heruntergeladen.aus(neu.alsJson()))
    val gruppen = Herunterladen.gruppen(listOf(alt, folge("m", "Film", "2010"), neu))
    gleich("Downloads: eine Serie ist eine Gruppe", listOf("Dark", "Film"), gruppen.map { it.titel })
    gleich("Downloads: Folgen der Reihe nach", listOf("b", "a"), gruppen[0].eintraege.map { it.itemId })
    gleich("Download: Höhe der Originaldatei", "360p", neu.copy(stufe = "original", hoehe = 360).qualitaet)
    gleich("Download: gewählte Stufe", "720p", neu.copy(stufe = "720p", hoehe = 1080).qualitaet)
    gleich("Download: Qualität unbekannt", null, neu.qualitaet)
    val d = Heruntergeladen("it1", "f1", "Film", "2020", "Film.mkv", 1000, Heruntergeladen.FERTIG,
        geladen = 1000, stelle = 61.5, dauer = 5400.0, stelleOffen = true, kontoId = "a", serverId = "s")
    gleich("hin und zurück", d, Heruntergeladen.aus(d.alsJson()))
    gleich("Prozent", 50, d.copy(geladen = 500).prozent)
    pruefe("Unsinn gibt null", Heruntergeladen.aus("{kaputt") == null)

    // Vorbereitete Downloads: Stufen, Auftrag, Ablage.
    val mitStufen = DownloadInfo.from(Json.parse("""
        {"erlaubt":true,"vorbereiten":true,"dateien":[{"fileId":"f1","dateiname":"Film.mkv","groesse":9000000000,"hoehe":1080,
          "stufen":[{"id":"original","hoehe":1080,"groesse":9000000000},{"id":"720p","hoehe":720,"groesse":2800000000,"groesseHevc":1800000000}]}]}
    """))
    pruefe("vorbereiten", mitStufen.vorbereiten)
    gleich("Stufen", listOf("original", "720p"), mitStufen.dateien[0].stufen.map { it.id })
    pruefe("original erkannt", mitStufen.dateien[0].stufen[0].original)
    gleich("HEVC kleiner", 1_800_000_000L, mitStufen.dateien[0].stufen[1].groesseFuer(true))
    gleich("ohne HEVC", 2_800_000_000L, mitStufen.dateien[0].stufen[1].groesseFuer(false))
    pruefe("älterer Server: keine Stufen", info.dateien[0].stufen.isEmpty() && !info.vorbereiten)
    val auftrag = DownloadAuftrag.from(Json.parse("""
        {"id":"d1","fileId":"f1","itemId":"it1","stufe":"720p","dringend":false,"zustand":"laeuft","prozent":42,
         "groesse":1234,"dateiname":"Film (720p).mp4","adresse":null}
    """))
    gleich("Auftrag Prozent", 42, auftrag?.prozent)
    pruefe("Auftrag nicht fertig", auftrag?.fertig == false && auftrag?.gescheitert == false)
    pruefe("Auftrag ohne Kennung", DownloadAuftrag.from(Json.parse("{}")) == null)
    val v = d.copy(auftragId = "d1", stufe = "720p", dringend = true, vorbereitet = 42, zustand = Heruntergeladen.VORBEREITEN)
    gleich("vorbereitet hin und zurück", v, Heruntergeladen.aus(v.alsJson()))
    gleich("alter Eintrag ohne Auftrag", "", Heruntergeladen.aus(d.alsJson())?.auftragId)
}

/** Profil schützen: was vor dem Server schon auffällt, und seine Codes. */
private fun profilschutzTests() {
    pruefe("bisheriger PIN fehlt", Profilschutz.pruefen("pin", "", "pin", "1234", "1234") != null)
    pruefe("offenes Profil braucht keinen alten", Profilschutz.pruefen("none", "", "pin", "1234", "1234") == null)
    pruefe("PIN zu kurz", Profilschutz.pruefen("none", "", "pin", "12", "12") != null)
    pruefe("PIN nur Ziffern", Profilschutz.pruefen("none", "", "pin", "12ab", "12ab") != null)
    pruefe("Passwort zu kurz", Profilschutz.pruefen("none", "", "password", "kurz", "kurz") != null)
    pruefe("Wiederholung stimmt nicht", Profilschutz.pruefen("none", "", "password", "langesgeheim", "anderes") != null)
    pruefe("ohne Schutz keine Wiederholung", Profilschutz.pruefen("pin", "1234", "none", "", "") == null)
    gleich("falsch", "Der bisherige PIN oder das bisherige Passwort stimmt nicht.",
        Profilschutz.meldung(BobcineException.Server("x", 403, "falsch")))
    pruefe("Vollzugriff braucht Schutz",
        Profilschutz.meldung(BobcineException.Server("x", 409, "verwaltung_braucht_sperre")).contains("Vollzugriff"))
    pruefe("404 ohne Code: Server kennt es nicht", Profilschutz.fehltBeimServer(BobcineException.Server("x", 404)))
}

/**
 * Die neuen Schnittstellen gegen einen kleinen Testserver: PIN ändern,
 * Gesehen mit Staffel, Trickplay mit 200/202/404 und ein Download, der
 * nach einem Abbruch fortgesetzt wird.
 */
/**
 * Herunterladen, wenn etwas dazwischenkommt: die App starb nach dem letzten
 * Byte, die Datei beim Server ist inzwischen eine andere, das Gerät ist voll,
 * die Leitung reisst mitten im Film ab.
 */
private fun downloadStolpersteineTests() {
    val inhalt = ByteArray(200_000) { (it % 241).toByte() }
    var antworten = 0
    val server = com.sun.net.httpserver.HttpServer.create(java.net.InetSocketAddress("127.0.0.1", 0), 0)
    server.createContext("/api/v1/") { ex ->
        val pfad = ex.requestURI.path
        if (pfad == "/api/v1/me/media-key") { fakeAntwort(ex, 200, """{"key":"MK","gueltigSek":21600}"""); return@createContext }
        antworten++
        val ab = ex.requestHeaders.getFirst("Range")?.removePrefix("bytes=")?.removeSuffix("-")?.toLong() ?: 0L
        if (ab >= inhalt.size) {
            // Genau wie http.ServeContent von Go.
            ex.responseHeaders.add("Content-Range", "bytes */${inhalt.size}")
            fakeAntwort(ex, 416, "invalid range: failed to overlap")
            return@createContext
        }
        if (ab > 0) ex.responseHeaders.add("Content-Range", "bytes $ab-${inhalt.size - 1}/${inhalt.size}")
        ex.sendResponseHeaders(if (ab > 0) 206 else 200, inhalt.size - ab)
        ex.responseBody.use { it.write(inhalt, ab.toInt(), inhalt.size - ab.toInt()) }
    }
    server.start()
    val ordner = java.nio.file.Files.createTempDirectory("bobcine-dl").toFile()
    try {
        val client = ApiClient("http://127.0.0.1:${server.address.port}", "TOKEN")
        fun laden(ziel: java.io.File, erwartet: Long = 0): BobcineException? = try {
            client.herunterladen("f1", ziel, erwartet = erwartet); null
        } catch (e: BobcineException) { e }

        val ganz = java.io.File(ordner, "ganz.mp4").also { it.writeBytes(inhalt) }
        gleich("Download: schon alles da ist kein Fehler", null, laden(ganz))
        pruefe("Download: schon alles da bleibt unverändert", ganz.readBytes().contentEquals(inhalt))

        val zuLang = java.io.File(ordner, "zulang.mp4").also { it.writeBytes(ByteArray(inhalt.size + 5)) }
        gleich("Download: eine längere Datei beginnt von vorn", null, laden(zuLang))
        pruefe("Download: danach stimmt der Inhalt", zuLang.readBytes().contentEquals(inhalt))

        // Der Anfang stammt von einer anderen Fassung (damals 999 000 Bytes gross).
        val gemischt = java.io.File(ordner, "gemischt.mp4").also { it.writeBytes(ByteArray(50_000)) }
        gleich("Download: andere Datei beim Server", null, laden(gemischt, erwartet = 999_000))
        pruefe("Download: nicht aus zwei Dateien zusammengesetzt", gemischt.readBytes().contentEquals(inhalt))

        // /dev/full nimmt nichts an: „No space left on device".
        val voll = java.io.File("/dev/full")
        if (voll.exists()) pruefe("Download: Gerät voll ist nicht „Server nicht erreichbar“",
            laden(voll) is BobcineException.KeinPlatz)
    } finally {
        server.stop(0)
        ordner.deleteRecursively()
    }

    // Ein Server, der mitten im Film auflegt.
    val roh = java.net.ServerSocket(0, 5, java.net.InetAddress.getByName("127.0.0.1"))
    val t = Thread {
        try {
            while (true) roh.accept().use { s ->
                val zeilen = s.getInputStream().bufferedReader()
                val erste = zeilen.readLine() ?: return@use
                while (!zeilen.readLine().isNullOrEmpty()) { /* Kopf */ }
                val aus = s.getOutputStream()
                if ("media-key" in erste) {
                    val k = """{"key":"MK","gueltigSek":21600}"""
                    aus.write("HTTP/1.1 200 OK\r\nContent-Length: ${k.length}\r\nConnection: close\r\n\r\n$k".toByteArray())
                } else {
                    aus.write("HTTP/1.1 200 OK\r\nContent-Length: 200000\r\nConnection: close\r\n\r\n".toByteArray())
                    aus.write(ByteArray(70_000))
                }
                aus.flush()
            }
        } catch (e: java.io.IOException) { /* zu */ }
    }
    t.isDaemon = true
    t.start()
    try {
        val ziel = java.io.File.createTempFile("bobcine-halb", ".mp4").also { it.delete() }
        val f = try {
            ApiClient("http://127.0.0.1:${roh.localPort}", "TOKEN").herunterladen("f1", ziel); null
        } catch (e: BobcineException) { e }
        pruefe("Download: abgerissen heisst nicht fertig", f is BobcineException.Unreachable)
        ziel.delete()
    } finally {
        roh.close()
    }
}

/**
 * Verdrehte Antworten: jede Stelle einmal weggelassen und einmal durch etwas
 * Unsinniges ersetzt. Heraus kommt ein Wert, mit dem sich rechnen lässt, oder
 * eine [JsonException], die die App als Meldung zeigt — nie ein Absturz.
 */
private fun verdrehteAntwortenTests() {
    val titel = """{"id":"it","kind":"episode","parentId":"p","title":"T","originalTitle":"O","year":2020,"endYear":2022,"laeuftNoch":false,
        "seasonNo":1,"episodeNo":2,"special":false,"overview":"x","ageRating":"FSK 12","ageYears":12,"runtimeMs":60000,"premiered":"2020-01-02",
        "imdbId":"tt1","imdbRating":7.5,"imdbVotes":12,"rottenTomatoes":80,"tmdbRating":70,"addedAt":"2026-01-01T10:00:00Z","genres":["Drama"],
        "progress":12.5,"finished":false,"myRating10":7,"onList":true,"favorite":false,"resumeMs":5000,"poster":"/api/v1/art/it/poster?v=1",
        "seriesId":"s","seriesTitle":"S","neu":true,"neueFolgen":3,"gesehen":2,"folgen":10,"qualitaet":"4K","hdr":"HDR10","kanaele":6}"""
    val datei = """{"id":"f","path":"/x/f.mp4","sizeBytes":1000000,"partNo":1,"container":"mp4","durationMs":60000,"width":1920,"height":1080,
        "videoCodec":"hevc","hdr":"","preferred":true,"tracks":[{"index":1,"kind":"audio","codec":"aac","language":"de","title":"","channels":6,"forced":false}]}"""
    fun rechne(i: Item) {
        listOf(i.jahresText, i.kartenTitel, i.resumeSeconds, i.runtimeSeconds, Titelseite.eckdaten(i, mitAlter = false),
            Titelseite.abspielText(i), Titelseite.folgenKennung(i), Titelseite.folgenKennungKurz(i), Titelseite.hatStand(i),
            clock(i.resumeSeconds), Item.duration((i.runtimeSeconds * 1000).toLong()))
    }
    val faelle: List<Pair<String, (JsonValue) -> Unit>> = listOf(
        titel to { j -> rechne(Item.from(j)) },
        """{"rows":[{"key":"resume","title":"W","wide":true,"items":[$titel]}]}""" to { j ->
            val r = j["rows"].list.map { HomeRow.from(it) }
            HomeRow.vorDenFilmreihen(r); Suchempfehlung.aus(r); Startvorschlag.waehlen(r); r.flatMap { it.items }.forEach { rechne(it) } },
        """{"item":$titel,"files":[$datei],"seasons":[$titel],"intro":{"vonMs":1000,"bisMs":5000},"creditsMs":50000,"cast":[{"name":"N","rolle":"R"}],
            "similar":[$titel],"sharedRatings":[{"name":"N","rating":8}],"jeDatei":{"f":{"creditsMs":3}},"reiheTeil":{"nummer":1,"gesamt":3}}""" to { j ->
            val d = ItemDetail.from(j); rechne(d.item); d.marken("f"); d.wertungen; d.reiheTeil?.text; Titelseite.nichtAbspielbar(d)
            Fassungen.namen(Fassungen.liste(d.files)); d.files.forEach { Titelseite.dateiZeile(it); it.durationSeconds }
            Fassungen.datei(d.files, null)?.let { Fassungen.teile(d.files, it).stelle(1e12) } },
        """{"account":{"id":"a","name":"N","isOwner":true,"isAdmin":true,"isKid":false,"lockKind":"pin"},"limits":{"maxAge":12,"maxStreams":2},"prefs":{"a":"b"},
            "libraries":["l"],"neuigkeiten":3}""" to { j -> Me.from(j).account.initial },
        """{"server":"Lumen","version":"0.1.71","setUp":true,"ffmpeg":true,"name":"NAS","sprachen":[{"id":"de-CH","name":"D"}],"adresseAussen":"https://x.example","kennung":"k"}""" to { j ->
            val h = Hello.from(j); Serverliste.standardName("http://nas:1", h); Aussenweg.saubern(h.adresseAussen) },
        """{"eintraege":[{"art":"neu","itemId":"","titel":"T","text":"x","at":"2026-01-01T10:00:00Z","anzahl":5}],"ungelesen":2}""" to { j -> Neuigkeiten.from(j) },
        """{"items":[$titel],"personen":[{"name":"N","anzahl":3}],"genres":["D"],"folgen":[$titel],"meintest":"M"}""" to { j -> Suchergebnis.from(j) },
        """{"id":"r","name":"R","anzahl":2,"items":[$titel],"fehlend":[{"tmdbId":5,"titel":"F","jahr":2020}],"teileGesamt":3}""" to { j -> Reihe.from(j).anzahlText },
        """{"intervall":10,"breite":320,"hoehe":180,"spalten":5,"zeilen":4,"bilder":300,"blaetter":["a"]}""" to { j ->
            val t = Trickplay.from(j); if (t.brauchbar) listOf(0.0, 12.5, 1e12, -3.0).forEach { t.kachel(it) } },
        """{"aktiv":true,"erlaubt":true,"genutztMinuten":5,"budgetMinuten":60,"restMinuten":55,"von":"07:00","bis":"20:00"}""" to { j -> Bildschirmzeit.from(j).let { it.hauptzeile + it.nebenzeile } },
        """{"erlaubt":true,"dateien":[{"fileId":"f","dateiname":"a.mkv","groesse":1000,"hoehe":1080,"stufen":[{"id":"original","hoehe":1080,"groesse":1000}]}]}""" to { j ->
            DownloadInfo.from(j).dateien.forEach { it.beschriftung; it.stufen.forEach { s -> s.groesseFuer(true) } } },
        """{"sitzung":"s","itemId":"it","ticket":"t","code":"123456","bisMs":1700000000000,"stand":{"positionMs":1000,"pausiert":false,"zeitMs":1700000000000},"jetztMs":1700000000000}""" to { j ->
            val z = ZusammenAntwort.from(j); z.stand?.let { ZusammenSitzung.sollMs(it, z.jetztMs - 5, 5) }; z.code?.let { ZusammenSitzung.codeAnzeige(it) } },
        """{"id":"l","name":"L","kind":"movie","count":5,"scanning":true,"scannedAt":"2026-01-01T10:00:00Z","stand":{"fertig":4,"gesamt":10}}""" to { j ->
            val b = VerwaltungsBibliothek.from(j); b.anteil; KleineVerwaltung.letztePruefung(listOf(b)) },
        """[{"id":"w","by":"N","title":"T","year":2020,"state":"open","createdAt":"2026-01-01T10:00:00Z","mine":true,"staffel":1,"folge":2,"art":"series","tmdbId":5,"auch":["M"]}]""" to { j ->
            WunschGruppen.buendeln(j.list.map { Wish.from(it) }).forEach { it.schluessel; it.offen } },
        """{"installiert":"0.1.71","neuer":true,"neueste":{"version":"9"},"laeuft":false,"container":true,"protokoll":[{"at":"2026-01-01T10:00:00Z","ergebnis":"fehler","notiz":"n"}]}""" to { j ->
            val u = UpdateStand.from(j); u.weg; u.gescheitertSeit(null) },
    )
    val seltsam = listOf("null", "\"\"", "\"x\"", "-1", "0", "9223372036854775807", "-9223372036854775808", "1e300", "-1e300", "true", "[]", "{}", "[null]",
        "{\"x\":1}", "\"0001-01-01T00:00:00Z\"", "\"9999-99-99\"", "\"" + "ü".repeat(3000) + "\"").map { Json.parse(it) }
    fun abarten(w: JsonValue): List<JsonValue> = when (w) {
        is JsonValue.Obj -> w.fields.flatMap { (k, v) ->
            listOf<JsonValue>(JsonValue.Obj(w.fields - k)) + (seltsam + abarten(v)).map { JsonValue.Obj(w.fields + (k to it)) } }
        is JsonValue.Arr -> if (w.items.isEmpty()) emptyList() else
            listOf<JsonValue>(JsonValue.Arr(w.items + w.items)) + (seltsam + abarten(w.items[0])).map { JsonValue.Arr(listOf(it) + w.items.drop(1)) }
        else -> emptyList()
    }
    var gelesen = 0
    val kaputt = linkedSetOf<String>()
    for ((muster, lesen) in faelle) {
        val j = Json.parse(muster)
        lesen(j)
        for (a in abarten(j)) {
            try { lesen(a); gelesen++ } catch (e: JsonException) { gelesen++ } catch (e: Throwable) {
                kaputt.add("${e.javaClass.simpleName} ${e.stackTrace.firstOrNull { "core" in it.className }}: ${muster.take(40)}")
            }
        }
    }
    pruefe("Verdrehte Antworten: genug probiert", gelesen > 2000)

    // Unter der Adresse antwortet etwas anderes als Bobcine — ein Drucker, ein
    // Router —, aber in lesbarem JSON: eine Meldung, kein Absturz.
    var antwort = "{}"
    val server = com.sun.net.httpserver.HttpServer.create(java.net.InetSocketAddress("127.0.0.1", 0), 0)
    server.createContext("/") { ex -> ex.requestBody.readBytes(); fakeAntwort(ex, 200, antwort) }
    server.start()
    try {
        val adresse = "http://127.0.0.1:${server.address.port}"
        for (a in listOf("{}", "[]", "5", "null", "[{}]", "[".repeat(200_000), "1e", "{\"account\":".repeat(50_000))) {
            antwort = a
            val was = try {
                val c = ApiClient(adresse, "T")
                SessionController(Serverliste(MemorySchluesselablage())).useServer(adresse)
                listOf<(ApiClient) -> Any?>({ it.hello() }, { it.profiles() }, { it.me() }, { it.item("x") }, { it.home() },
                    { it.beweisUnter(adresse, "n", "g") }, { it.medienSchluesselSichern() }, { it.collections() }, { it.playlists() }).forEach { f ->
                    try { f(c) } catch (e: BobcineException) { /* eine Meldung */ }
                }
                null
            } catch (e: Throwable) { e.toString() }
            gleich("Fremdes Gerät antwortet ${a.take(20)}", null, was)
        }
    } finally {
        server.stop(0)
    }
    gleich("Verdrehte Antworten: keine bringt die App aus dem Tritt", emptySet<String>(), kaputt)
}

/** Offline Geschautes nachreichen, ohne einen weiteren Stand zu überschreiben; und was für Kinder gilt. */
private fun downloadRegelnTests() {
    fun d(stelle: Double, basis: Double = 0.0, offen: Boolean = true) = Heruntergeladen("it1", "f1", "Film", "2020", "Film.mkv",
        1000, Heruntergeladen.FERTIG, stelle = stelle, dauer = 1000.0, stelleOffen = offen, basis = basis, kontoId = "a", serverId = "s")
    gleich("Download: angefangen geht weiter", 400.0, d(400.0).startStelle)
    gleich("Download: fertig geschaut beginnt von vorn", 0.0, d(1000.0).startStelle)
    gleich("Download: im Abspann aufgehört beginnt von vorn", 0.0, d(930.0).startStelle)
    gleich("Download: Basis und Sperre überstehen das Speichern", d(1.0, basis = 7.0).copy(gesperrt = true),
        Heruntergeladen.aus(d(1.0, basis = 7.0).copy(gesperrt = true).alsJson()))

    var dort = 0L
    var status = 200
    var bz = """{"aktiv":true,"erlaubt":true,"restMinuten":20}"""
    var bzStatus = 200
    val gesehen = mutableListOf<String>()
    val server = com.sun.net.httpserver.HttpServer.create(java.net.InetSocketAddress("127.0.0.1", 0), 0)
    server.createContext("/api/v1/") { ex ->
        val pfad = ex.requestURI.path.removePrefix("/api/v1")
        val body = ex.requestBody.readBytes().toString(Charsets.UTF_8)
        if (ex.requestMethod == "POST") gesehen.add("$pfad $body".trim())
        when (pfad) {
            "/items/it1" -> if (status != 200) fakeAntwort(ex, status, """{"error":"nicht gefunden"}""")
                else fakeAntwort(ex, 200, """{"item":{"id":"it1","title":"Film","kind":"movie","resumeMs":$dort,"runtimeMs":1000000},"files":[]}""")
            "/me/bildschirmzeit" -> fakeAntwort(ex, bzStatus, bz)
            "/hello" -> fakeAntwort(ex, 200, """{"server":"x","version":"0.1.72","setUp":true}""")
            "/profiles" -> fakeAntwort(ex, 200, """[{"id":"k","name":"Kind","needsCode":false,"lockKind":"none"}]""")
            "/unlock" -> fakeAntwort(ex, 200, """{"token":"T","account":{"id":"k","name":"Kind","isKid":true}}""")
            "/me" -> fakeAntwort(ex, 200, """{"account":{"id":"k","name":"Kind","isKid":true}}""")
            "/me/media-key" -> fakeAntwort(ex, 200, """{"key":"MK","gueltigSek":21600}""")
            else -> fakeAntwort(ex, 204, "")
        }
    }
    server.start()
    try {
        val adresse = "http://127.0.0.1:${server.address.port}"
        val c = ApiClient(adresse, "TOKEN")
        var neu = Herunterladen.abgleichen(c, d(400.0), kind = false)
        pruefe("Abgleich: der Stand geht zum Server", gesehen.any { it.startsWith("/items/it1/progress") } && !neu.stelleOffen)
        gleich("Abgleich: der Server weiss es jetzt", 400.0, neu.basis)

        gesehen.clear(); dort = 700_000
        neu = Herunterladen.abgleichen(c, d(400.0), kind = false)
        pruefe("Abgleich: ein weiterer Stand am Fernseher bleibt", gesehen.isEmpty())
        gleich("Abgleich: und gilt danach auch hier", 700.0, neu.stelle)

        gesehen.clear()
        neu = Herunterladen.abgleichen(c, d(100.0, basis = 700.0), kind = false)
        pruefe("Abgleich: zurückgespult gilt, wenn dort nichts geschah", gesehen.isNotEmpty() && neu.stelle == 100.0)

        gesehen.clear()
        neu = Herunterladen.abgleichen(c, d(950.0, basis = 700.0), kind = false)
        pruefe("Abgleich: zu Ende geschaut gilt als gesehen", gesehen.any { it.startsWith("/items/it1/finished") })

        status = 404
        pruefe("Abgleich: ein Kinderprofil sieht den Titel nicht mehr", Herunterladen.abgleichen(c, d(1.0), kind = true).gesperrt)
        pruefe("Abgleich: ein gelöschter Film bleibt den Erwachsenen", !Herunterladen.abgleichen(c, d(1.0), kind = false).gesperrt)

        // Bildschirmzeit: gemerkt bei der Anmeldung, gilt auch ohne Server.
        val ablage = MemorySchluesselablage()
        val liste = Serverliste(ablage)
        val sitzung = SessionController(liste)
        sitzung.useServer(adresse)
        sitzung.unlock((sitzung.stage as Stage.ChoosingProfile).profiles.first(), "")
        pruefe("Kind angemeldet", sitzung.stage is Stage.SignedIn)
        gleich("Schauzeit: erlaubt, mit Rest", Schauzeit.Frei(20, gilt = true), sitzung.schauzeit("k"))
        bz = """{"aktiv":true,"erlaubt":false,"meldung":"Für heute ist Schluss."}"""
        gleich("Schauzeit: um", Schauzeit.Schluss("Für heute ist Schluss."), sitzung.schauzeit("k"))
        bzStatus = 502
        pruefe("Schauzeit: Server weg", sitzung.schauzeit("k") is Schauzeit.OhneServer)
        val neuGestartet = SessionController(Serverliste(ablage))
        pruefe("Schauzeit: nach einem Neustart ohne Server gesperrt", neuGestartet.schauzeit("k") is Schauzeit.OhneServer)
        bzStatus = 200; bz = """{"aktiv":false}"""
        gleich("Schauzeit: keine Regel mehr", Schauzeit.Frei(), sitzung.schauzeit("k"))
        gleich("Schauzeit: gilt dann auch ohne Server", Schauzeit.Frei(), neuGestartet.schauzeit("k"))
        liste.entfernen(liste.server.first().id)
        pruefe("Schauzeit: mit dem Server vergessen", ablage.schluessel().none { it.startsWith("bildschirmzeit.") })
    } finally {
        server.stop(0)
    }
}

private fun neueSchnittstellenTests() {
    val server = com.sun.net.httpserver.HttpServer.create(java.net.InetSocketAddress("127.0.0.1", 0), 0)
    val gesehen = mutableListOf<String>()
    val inhalt = ByteArray(300_000) { (it % 251).toByte() }
    server.createContext("/api/v1/") { ex ->
        val pfad = ex.requestURI.path
        val anfrage = ex.requestURI.rawQuery
        gesehen.add("${ex.requestMethod} $pfad${anfrage?.let { "?$it" } ?: ""}")
        when {
            pfad == "/api/v1/me/media-key" -> fakeAntwort(ex, 200, """{"key":"MK","gueltigSek":21600}""")
            pfad == "/api/v1/me/sperre" -> {
                val j = Json.parse(ex.requestBody.readBytes().toString(Charsets.UTF_8))
                when {
                    j["alt"].text != "1234" -> fakeAntwort(ex, 403, """{"error":"stimmt nicht","code":"falsch"}""")
                    j["art"].text == "none" -> fakeAntwort(ex, 409, """{"error":"nein","code":"verwaltung_braucht_sperre"}""")
                    else -> fakeAntwort(ex, 204, "")
                }
            }
            pfad == "/api/v1/invite/redeem" -> {
                val j = Json.parse(ex.requestBody.readBytes().toString(Charsets.UTF_8))
                gleich("Einladung nennt die Geräteart", DeviceProfile.current.kind, j["deviceKind"].text)
                gleich("Einladung nennt das Gerät", DeviceProfile.current.name, j["deviceName"].text)
                fakeAntwort(ex, 200, """{"token":"NEU","account":{"id":"a","name":"Mara"}}""")
            }
            pfad.endsWith("/finished") -> fakeAntwort(ex, 204, "")
            pfad.endsWith("/weiter-aus") -> fakeAntwort(ex, 204, "")
            pfad == "/api/v1/stream/fertig/trickplay" -> fakeAntwort(ex, 200,
                """{"intervall":10,"breite":160,"hoehe":90,"spalten":5,"zeilen":5,"bilder":20,"blaetter":["/api/v1/stream/fertig/trickplay/0.jpg"]}""")
            pfad == "/api/v1/stream/wird/trickplay" -> fakeAntwort(ex, 202, "")
            pfad == "/api/v1/stream/f1/download" -> {
                pruefe("Download mit Schlüssel", anfrage?.contains("key=MK") == true)
                val range = ex.requestHeaders.getFirst("Range")
                val ab = range?.removePrefix("bytes=")?.removeSuffix("-")?.toIntOrNull() ?: 0
                if (ab > 0) ex.responseHeaders.add("Content-Range", "bytes $ab-${inhalt.size - 1}/${inhalt.size}")
                ex.sendResponseHeaders(if (ab > 0) 206 else 200, (inhalt.size - ab).toLong())
                ex.responseBody.use { it.write(inhalt, ab, inhalt.size - ab) }
            }
            pfad == "/api/v1/stream/gesperrt/download" ->
                fakeAntwort(ex, 403, """{"error":"nein","code":"kein_download"}""")
            else -> fakeAntwort(ex, 404, """{"error":"nicht gefunden"}""")
        }
    }
    server.start()
    try {
        val client = ApiClient("http://127.0.0.1:${server.address.port}", "TOKEN")

        client.sperreAendern("1234", "pin", "5678")
        pruefe("PIN geändert", gesehen.last() == "PUT /api/v1/me/sperre")
        try {
            client.sperreAendern("0000", "pin", "5678")
            fehler.add("falscher alter PIN angenommen"); geprueft++
        } catch (e: BobcineException.Server) {
            geprueft++
            gleich("Code falsch", "falsch", e.code)
        }
        try {
            client.sperreAendern("1234", "none", "")
            fehler.add("Schutz entfernt trotz Vollzugriff"); geprueft++
        } catch (e: BobcineException.Server) {
            geprueft++
            gleich("409", 409, e.status)
            gleich("Code verwaltung_braucht_sperre", "verwaltung_braucht_sperre", e.code)
        }

        ApiClient(client.baseUrl).redeemInvite("ABC", "Mara", "none", "")
        client.markFinished("serie1", staffel = 2)
        gleich("Staffel in der Abfrage", "POST /api/v1/items/serie1/finished?staffel=2", gesehen.last())
        client.clearFinished("folge1")
        gleich("ohne Staffel ohne Abfrage", "DELETE /api/v1/items/folge1/finished", gesehen.last())

        // „Weiterschauen" ausblenden (das × im Browser) und „Rückgängig".
        client.weiterAusblenden("folge1")
        gleich("ausblenden", "POST /api/v1/items/folge1/weiter-aus", gesehen.last())
        client.weiterEinblenden("folge1")
        gleich("rückgängig", "DELETE /api/v1/items/folge1/weiter-aus", gesehen.last())

        val fertig = client.trickplay("fertig")
        pruefe("Trickplay bereit", fertig is TrickplayStand.Bereit)
        gleich("Trickplay 202", TrickplayStand.WirdErstellt, client.trickplay("wird"))
        gleich("Trickplay 404", TrickplayStand.Keins, client.trickplay("fehlt"))
        val blatt = client.trickplayBlattUrl("/api/v1/stream/fertig/trickplay/0.jpg")
        pruefe("Blatt mit Schlüssel", blatt?.endsWith("/api/v1/stream/fertig/trickplay/0.jpg?key=MK") == true)

        // Download: erst nach 100 000 Bytes abbrechen, dann fortsetzen.
        val ziel = java.io.File.createTempFile("bobcine-test", ".bin")
        ziel.delete()
        var gelesen = 0L
        client.herunterladen("f1", ziel, fortschritt = { g, _ -> gelesen = g }, weiter = { ziel.length() < 100_000 })
        pruefe("abgebrochen, aber angefangen", ziel.length() in 1 until inhalt.size)
        var gesamt = 0L
        client.herunterladen("f1", ziel, fortschritt = { g, t -> gelesen = g; gesamt = t })
        gleich("fortgesetzt bis zum Ende", inhalt.size.toLong(), ziel.length())
        gleich("Gesamtgrösse aus Content-Range", inhalt.size.toLong(), gesamt)
        pruefe("Inhalt stimmt", ziel.readBytes().contentEquals(inhalt))
        ziel.delete()

        try {
            client.herunterladen("gesperrt", java.io.File.createTempFile("bobcine-test", ".bin"))
            fehler.add("gesperrter Download kam durch"); geprueft++
        } catch (e: BobcineException.Server) {
            geprueft++
            gleich("kein_download", "kein_download", e.code)
        }
    } finally {
        server.stop(0)
    }
}

/** Chromecast: welche Adresse er bekommt — oder warum keine. */
private fun castTests() {
    fun im(e: CastAdresse.Ergebnis) = (e as? CastAdresse.Ergebnis.Im)?.basis
    gleich("IP bleibt", "http://192.168.1.20:8097",
        im(CastAdresse.fuer("http://192.168.1.20:8097", false) { null }))
    gleich("Name wird zur IP", "http://192.168.1.20:8097",
        im(CastAdresse.fuer("http://nas.local:8097", false) { "192.168.1.20" }))
    pruefe("Name ohne Auflösung geht nicht",
        CastAdresse.fuer("http://nas.local:8097", false) { null } is CastAdresse.Ergebnis.Nicht)
    pruefe("öffentliche Adresse geht nicht",
        CastAdresse.fuer("http://8.8.8.8:8097", false) { null } is CastAdresse.Ergebnis.Nicht)
    gleich("unterwegs geht nicht", CastAdresse.Ergebnis.Nicht(CastAdresse.UNTERWEGS),
        CastAdresse.fuer("https://vermittler.example:443", true) { "192.168.1.20" })
    gleich("https behält den Namen", "https://bobcine.zuhause.example",
        im(CastAdresse.fuer("https://bobcine.zuhause.example", false) { "10.0.0.5" }))
    pruefe("172.16/12 ist Heimnetz", CastAdresse.imHeimnetz("172.20.1.1"))
    pruefe("172.32 nicht", !CastAdresse.imHeimnetz("172.32.1.1"))
    pruefe("kein IPv4", !CastAdresse.istIPv4("1.2.3"))
    gleich("umschreiben", "http://192.168.1.20:8097/api/v1/stream/f/hls/master.m3u8?key=K",
        CastAdresse.umschreiben("http://nas.local:8097/api/v1/stream/f/hls/master.m3u8?key=K",
            "http://nas.local:8097", "http://192.168.1.20:8097"))
    gleich("HLS-Typ", "application/x-mpegURL", CastAdresse.inhaltsTyp(false, "mkv"))
    gleich("MP4-Typ", "video/mp4", CastAdresse.inhaltsTyp(true, "mp4"))

    // Ein MKV läuft auf dem Telefon direkt, auf dem Chromecast nicht.
    val mkv = MediaFile.from(Json.parse("""{"id":"f","container":"mkv","videoCodec":"h264"}"""))
    val direkt = PlaybackPlan(true, null, "h264", 1080, 0)
    val client = ApiClient("http://192.168.1.20:8097", "T")
    pruefe("MKV direkt fürs Telefon", client.istDirekt(mkv, direkt))
    pruefe("MKV nicht direkt für den Chromecast", !client.istDirekt(mkv, direkt, DeviceProfile.chromecast))
    pruefe("Chromecast bekommt HLS", client.streamUrl(mkv, direkt, profil = DeviceProfile.chromecast)
        .contains("/hls/master.m3u8"))
}

/**
 * Sprachen: Kennungen lesen, die Vorgabe ohne Übersetzer und was mit
 * der Sprache der Oberfläche wechselt (Daten, Zahlen, Sprachnamen).
 */
fun spracheTests() {
    gleich("normalisieren", "de-CH", Sprachen.normalisieren("de_ch"))
    gleich("normalisieren gross", "en-GB", Sprachen.normalisieren("EN-gb"))
    gleich("unbekannt ist null", null, Sprachen.normalisieren("fr-FR"))
    gleich("leer ist null", null, Sprachen.normalisieren(" "))

    val hello = Hello.from(Json.parse("""{"server":"Lumen","version":"1","setUp":true,"ffmpeg":true,
        "sprache":"de-AT","sprachen":[{"id":"de-AT","name":"Deutsch (Österreich)"},{"id":"en-US"}]}"""))
    gleich("Hello: Vorgabe", "de-AT", hello.sprache)
    gleich("Hello: Liste", listOf(Sprache("de-AT", "Deutsch (Österreich)"), Sprache("en-US", "English (United States)")),
           hello.sprachen)
    val alt = Hello.from(Json.parse("""{"server":"Lumen","version":"1","setUp":true,"ffmpeg":true}"""))
    gleich("älterer Server: keine Vorgabe", null, alt.sprache)
    gleich("älterer Server: die fünf zur Wahl", Sprachen.UNTERSTUETZT, Sprachen.wahl(alt.sprachen).map { it.id })

    // Ohne Übersetzer: die Schweizer Vorgaben, mit Platzhaltern.
    val vorher = Texte.sprache
    try {
        gleich("Vorgabe", "Staffel 2", Texte.t(Tx.STAFFEL_N, 2))
        gleich("Mehrzahl eins", "1 Film", Texte.n(TxN.FILME_ANZAHL, 1))
        gleich("Mehrzahl mehr", "3 Filme", Texte.n(TxN.FILME_ANZAHL, 3))
        gleich("Prozent", "93 % Rotten Tomatoes", Texte.t(Tx.TOMATEN, 93))

        // Ein Übersetzer, wie ihn die Apps setzen.
        Texte.uebersetzer = object : Uebersetzer {
            override fun text(k: Tx, args: Array<out Any?>) = when (k) {
                Tx.STAFFEL_N -> "Season %1\$s"
                Tx.MUSTER_TAG_MONAT -> "MMM d"
                Tx.MUSTER_DATUM -> "M/d/yyyy"
                Tx.DEZIMALZEICHEN -> "."
                Tx.TAUSENDERZEICHEN -> ","
                else -> k.vorgabe
            }.let { Texte.formatieren(it, args) }
            override fun mehrzahl(k: TxN, anzahl: Int, args: Array<out Any?>) =
                if (anzahl == 1) "1 movie" else "$anzahl movies"
        }
        Texte.sprache = "en-US"
        gleich("übersetzt", "Season 2", Texte.t(Tx.STAFFEL_N, 2))
        gleich("Mehrzahl übersetzt", "3 movies", Texte.n(TxN.FILME_ANZAHL, 3))
        gleich("Datum en-US", "4/14/2019", Titelseite.datum("2019-04-14"))
        gleich("Kurzdatum en-US", "Oct 29",
               Zeitpunkt.kurz("2026-10-29T09:20:40+01:00", java.time.ZoneId.of("Europe/Zurich")))
        gleich("Komma en", "7.8", Titelseite.komma(7.8))
        gleich("Tausender en", "12,345", Titelseite.tausender(12345))
        gleich("Sprachname en", "German", Spuren.sprache("de"))
        Texte.sprache = "de-AT"
        Texte.uebersetzer = null
        gleich("Jänner in de-AT", "3. Jän.",
               Zeitpunkt.kurz("2026-01-03T09:00:00+01:00", java.time.ZoneId.of("Europe/Vienna")))
    } finally {
        Texte.uebersetzer = null
        Texte.sprache = vorher
    }
}


/** Der Vorschlag oben auf der Startseite (app.js: heldWahl) und das Ausblenden aus „Weiterschauen". */
private fun startvorschlagTests() {
    fun t(id: String, kind: String = "movie", extra: String = ""","backdrop":"/api/v1/art/$id/backdrop?v=1"""") =
        titel("""{"id":"$id","kind":"$kind","title":"T $id"$extra}""")
    fun reihe(key: String, titel: String, vararg items: Item) = HomeRow(key, titel, false, items.toList())
    val zufall = kotlin.random.Random(7)

    val weiter = reihe("resume", "Weiterschauen",
        titel("""{"id":"e1","kind":"episode","title":"F","seriesId":"s1","seriesTitle":"S"}"""), t("m9"))
    val rows = listOf(
        weiter,
        reihe("neu", "Irgendwas", t("x1")),
        reihe("fuerdich", "Für dich",
            t("s1", "series"),                                   // steht über ihre Folge in „Weiterschauen"
            t("m9"),                                             // selbst in „Weiterschauen"
            t("m1", extra = ""),                                 // ohne Hintergrund
            t("m2", extra = ""","backdrop":"/b","progress":12"""), // angefangen
            t("m3", extra = ""","backdrop":"/b","finished":true"""),
            t("s2", "series", ""","backdrop":"/b","gesehen":2,"folgen":9"""),
            t("e5", "episode"),                                  // keine Folgen
            t("m4"), t("s3", "series")),
        reihe("top", "Gut bewertet", t("m7")))
    val w = Startvorschlag.waehlen(rows, null, zufall)
    pruefe("nur m4 oder s3 passen", w?.item?.id in setOf("m4", "s3"))
    gleich("Überschrift der Reihe", "Für dich", w?.quelle)
    gleich("bisheriger bleibt", "s3", Startvorschlag.waehlen(rows, "s3", zufall)?.item?.id)
    gleich("bisheriger, der nicht mehr passt, zählt nicht", "Für dich",
        Startvorschlag.waehlen(rows, "m2", zufall)?.quelle)

    // Ohne passende in „Für dich" weiter mit „Gut bewertet", dann „Neu", dann „Noch nicht angefangen".
    val ohneFuerDich = listOf(reihe("fuerdich", "Für dich", t("m1", extra = "")),
        reihe("unberuehrt", "Noch nicht angefangen", t("u1")), reihe("new", "Neu dazugekommen", t("n1")))
    gleich("Reihenfolge der Quellen", "n1", Startvorschlag.waehlen(ohneFuerDich, null, zufall)?.item?.id)
    pruefe("ohne Kandidaten kein Vorschlag",
        Startvorschlag.waehlen(listOf(weiter, reihe("neu", "x", t("x1"))), null, zufall) == null)

    // Gelost wird nur unter den ersten acht.
    val viele = reihe("top", "Gut bewertet", *(1..20).map { t("v$it") }.toTypedArray())
    val gewaehlt = (1..200).map { Startvorschlag.waehlen(listOf(viele), null, kotlin.random.Random(it))!!.item.id }.toSet()
    pruefe("nur die ersten acht", gewaehlt.all { it.removePrefix("v").toInt() <= Startvorschlag.KANDIDATEN })
    pruefe("und nicht immer derselbe", gewaehlt.size > 1)

    // Mit Gedächtnis: neu laden wechselt nicht.
    Startvorschlag.vergessen()
    val erst = Startvorschlag.waehlen(listOf(viele))?.item?.id
    pruefe("gemerkt über neu laden", (1..20).all { Startvorschlag.waehlen(listOf(viele))?.item?.id == erst })
    Startvorschlag.vergessen()

    // Logo aus dem Titel, mit Stand und ohne ?w=.
    val mitLogo = titel("""{"id":"m","title":"M","logo":"/api/v1/art/m/logo?v=ab"}""")
    gleich("Logo gelesen", "/api/v1/art/m/logo?v=ab", mitLogo.logo)
    val logo = ApiClient("http://x", "TOKEN").logoUrl(mitLogo)
    pruefe("Logo-Adresse mit Stand", logo?.contains("/api/v1/art/m/logo") == true && logo.contains("v=ab") && !logo.contains("w="))
    pruefe("ohne Logo keine Adresse", ApiClient("http://x", "TOKEN").logoUrl(t("m")) == null)

    // Ausblenden: die Karte ist sofort weg, eine leere Reihe fällt weg.
    val danach = HomeRow.ohneWeiter(rows, "e1")
    gleich("nur noch m9 in Weiterschauen", listOf("m9"), danach.first { it.key == "resume" }.items.map { it.id })
    gleich("andere Reihen bleiben", rows.drop(1), danach.drop(1))
    pruefe("leere Reihe fällt weg", HomeRow.ohneWeiter(HomeRow.ohneWeiter(rows, "e1"), "m9").none { it.key == "resume" })
}

/** Was die Web-App schon konnte und die Apps jetzt ebenso (Abgleich Android ↔ Web). */
private fun abgleichWebTests() {
    // Wertungen: genau eine Nachkommastelle, Tomate nach dem echten Prozentwert.
    val film = titel("""{"id":"m","kind":"movie","title":"M","imdbRating":6.799,"imdbVotes":12345,
        "rottenTomatoes":59,"tmdbRating":71}""")
    val w = Titelseite.wertungen(film)
    gleich("drei Wertungen", listOf(Titelseite.WertungArt.IMDB, Titelseite.WertungArt.TOMATE_FAUL, Titelseite.WertungArt.TMDB),
        w.map { it.art })
    gleich("IMDb mit einer Nachkommastelle", "6.8", w[0].wert)
    gleich("IMDb-Stimmen", "12’345", w[0].zusatz)
    gleich("59 % ist faul", "Rotten Tomatoes: 59 % (faul)", w[1].beschreibung)
    gleich("60 % ist frisch", Titelseite.WertungArt.TOMATE_FRISCH,
        Titelseite.wertungen(titel("""{"id":"m","title":"M","rottenTomatoes":60}""")).single().art)
    gleich("NFO-Note ohne Quelle: neutral", Titelseite.WertungArt.NOTE, Titelseite.wertungen(film, neutral = true).first().art)
    gleich("6.75 rundet wie der Browser auf", "6.8", Titelseite.komma(6.75))
    gleich("Kachel: ★ mit einer Stelle", "★ 6.8", Titelseite.kachelNote(film))
    pruefe("Eckdaten ohne Wertungen", !Titelseite.eckdaten(film).contains("IMDb"))
    gleich("Detail: bewertungQuelle nfo heisst neutral", Titelseite.WertungArt.NOTE,
        ItemDetail.from(Json.parse("""{"item":{"id":"m","title":"M","imdbRating":7.4},"bewertungQuelle":"nfo"}""")).wertungen.first().art)

    // Folgen in „Weiterschauen": unter dem Namen der Serie, Mehr Infos führt zur Serie.
    val folge = titel("""{"id":"e","kind":"episode","title":"Pilot","seasonNo":1,"episodeNo":3,
        "seriesId":"s","seriesTitle":"Serie X","naechsteFolge":true}""")
    gleich("Karte zeigt die Serie", "Serie X", folge.kartenTitel)
    gleich("darunter Kennung und Titel", "S1 F3 · Pilot", folge.folgenUnterzeile)
    gleich("Mehr Infos führt zur Serie", "s", folge.seiteId)
    pruefe("nächste Folge erkannt", folge.naechsteFolge)
    gleich("Film bleibt bei sich", "m", film.seiteId)
    pruefe("Film hat keine Folgenzeile", film.folgenUnterzeile == null)

    // Staffeln: „Staffel 3" statt des TMDb-Titels, viele Staffeln kompakt.
    gleich("Staffelname aus der Nummer", "Staffel 3",
        AmStueck.staffelName(titel("""{"id":"s3","title":"Season 3","seasonNo":3}""")))
    val viele = (0..8).map { titel("""{"id":"st$it","title":"S","seasonNo":$it}""") }
    pruefe("acht reguläre Staffeln: kompakt", AmStueck.staffelnKompakt(viele))
    pruefe("drei Staffeln: nicht kompakt", !AmStueck.staffelnKompakt(viele.take(4)))
    gleich("kompakt: nur die Zahl", "5", AmStueck.staffelKnopf(viele[5], true))
    gleich("kompakt: Specials bleiben ausgeschrieben", "Specials", AmStueck.staffelKnopf(viele[0], true))

    // Fassungen: deutsche und englische Datei heissen „2 Sprachen".
    fun datei(id: String, h: Int, sprache: String, container: String = "mkv") = MediaFile.from(Json.parse(
        """{"id":"$id","partNo":1,"height":$h,"container":"$container",
            "tracks":[{"index":1,"kind":"audio","language":"$sprache"}]}"""))
    gleich("nur die Sprache anders", "2 Sprachen", Fassungen.hinweis(listOf(datei("a", 1080, "de"), datei("b", 1080, "en"))))
    gleich("nur die Auflösung anders", "2 Qualitäten", Fassungen.hinweis(listOf(datei("a", 1080, "de"), datei("b", 480, "de"))))
    gleich("beides anders", "2 Fassungen", Fassungen.hinweis(listOf(datei("a", 1080, "de"), datei("b", 480, "en"))))
    pruefe("eine Fassung: kein Hinweis", Fassungen.hinweis(listOf(datei("a", 1080, "de"))) == null)
    gleich("Breitformat 1920 × 800 ist 1080p", "1080p", Fassungen.aufloesung(800, 1920))

    // Bilder in passender Grösse und mit Stand.
    gleich("Poster auf die nächste Stufe", 500, Bildgroesse.breite("poster", 412))
    gleich("über der grössten Stufe: die grösste", 1920, Bildgroesse.breite("backdrop", 2400))
    pruefe("Logos nie verkleinert", Bildgroesse.breite("logo", 300) == null)
    pruefe("Standbilder nicht", Bildgroesse.breite("frame", 300) == null)
    pruefe("ohne Angabe kein w", Bildgroesse.breite("poster", null) == null)
    gleich("Stand aus der Adresse", "abc_1", Bildgroesse.stand("/api/v1/art/it_1/poster?v=abc_1"))
    pruefe("ohne Stand nichts", Bildgroesse.stand("/api/v1/art/it_1/poster") == null)
    gleich("Speicherschlüssel ohne Medienschlüssel", "http://x/api/v1/art/a/poster?v=1&w=500",
        bildSpeicherSchluessel("http://x/api/v1/art/a/poster?key=geheim&v=1&w=500"))
    gleich("nur der Schlüssel: ohne Fragezeichen", "http://x/api/v1/art/a/poster",
        bildSpeicherSchluessel("http://x/api/v1/art/a/poster?key=geheim"))
    gleich("Bildpfad des Posters", "/api/v1/art/m/poster?v=9",
        titel("""{"id":"m","title":"M","poster":"/api/v1/art/m/poster?v=9"}""").bildPfad("poster"))

    // Filmreihen auf der Startseite: erst ab zwei Filmen, höchstens zwölf.
    fun reihe(id: String, n: Int) = Reihe.from(Json.parse("""{"id":"$id","name":"R","source":"nfo","anzahl":$n,"items":[]}"""))
    val reihen = listOf(reihe("a", 1), reihe("b", 2)) + (1..20).map { reihe("c$it", 3) }
    val start = Reihen.fuerStartseite(reihen, 12)
    pruefe("Reihe mit einem Film nicht auf der Startseite", start.none { it.id == "a" })
    gleich("höchstens zwölf", 12, start.size)

    // Seite Filmreihen: suchen (auch in den Titeln, ohne Akzente) und sortieren.
    fun r2(id: String, name: String, n: Int, neu: Long, titel: String = "x") = Reihe.from(Json.parse(
        """{"id":"$id","name":"$name","source":"tmdb","anzahl":$n,"zuletztNeu":$neu,
            "items":[{"id":"i$id","title":"$titel"}]}"""))
    val alle = listOf(r2("m", "Matrix", 4, 10, "Matrix Reloaded"), r2("a", "Alien", 6, 30), r2("z", "Zorro", 2, 20, "Café"))
    gleich("A–Z", listOf("a", "m", "z"), ReihenAuswahl.auswahl(alle, "", ReihenSortierung.NAME).map { it.id })
    gleich("zuletzt hinzugefügt", listOf("a", "z", "m"), ReihenAuswahl.auswahl(alle, "", ReihenSortierung.NEU).map { it.id })
    gleich("Anzahl", listOf("a", "m", "z"), ReihenAuswahl.auswahl(alle, "", ReihenSortierung.ANZAHL).map { it.id })
    gleich("Titel darin zählen", listOf("m"), ReihenAuswahl.auswahl(alle, "reloaded", ReihenSortierung.NAME).map { it.id })
    gleich("ohne Akzente", listOf("z"), ReihenAuswahl.auswahl(alle, "cafe", ReihenSortierung.NAME).map { it.id })

    // Wünsche: fremde löscht nur die Verwaltung am Computer — hier nie.
    val fremd = Wish.from(Json.parse("""{"id":"w","title":"T","state":"done","by":"Kim"}"""))
    pruefe("fremder erledigter Wunsch: nicht löschbar", fremd.wegArt == null)
    val fremdOffen = Wish.from(Json.parse("""{"id":"w","title":"T","state":"open","by":"Kim"}"""))
    pruefe("fremder offener Wunsch: nicht löschbar", fremdOffen.wegArt == null)
    val dabei = Wish.from(Json.parse("""{"id":"w","title":"T","state":"open","by":"Kim","dabei":true}"""))
    gleich("angeschlossen: austreten", WunschWeg.AUSTRETEN, dabei.wegArt)
}

// ---------------------------------------------------------------- Fehlende Staffeln

private fun staffelLueckenTests() {
    val d = ItemDetail.from(Json.parse("""{"item":{"id":"se","kind":"series","title":"Stick","year":2025},
        "seasons":[{"id":"s1","kind":"season","title":"Staffel 1","seasonNo":1},
                   {"id":"s0","kind":"season","title":"Specials"},
                   {"id":"s4","kind":"season","title":"Staffel 4","seasonNo":4}],
        "tmdbId":"500",
        "fehlendeStaffeln":[{"staffel":2,"name":"Staffel 2","folgen":3,"datum":"2026-05-01","erschienen":true,"poster":"/api/v1/wishes/poster/w185/s2.jpg","wunsch":null},
                            {"staffel":4,"folgen":2,"erschienen":true,"wunsch":{"id":"w1","state":"open"}},
                            {"staffel":3,"datum":"2099-01-01","erschienen":false,"wunsch":null}],
        "fehlendeFolgen":[{"staffel":1,"anzahl":1,"folgen":[{"nr":3,"titel":"Drei","datum":"2025-06-11","erschienen":true},
                                                          {"nr":5,"datum":"2099-02-01","erschienen":false}]}]}"""))
    gleich("Staffeln: Kennung der Serie", "500", d.tmdbId)
    gleich("Staffeln: drei fehlende", 3, d.fehlendeStaffeln.size)
    val leiste = StaffelLuecken.eintraege(d.seasons, d.fehlendeStaffeln)
    gleich("Staffeln: Leiste nach Nummer, Specials zuletzt", listOf("s1", "fehlt:2", "fehlt:3", "s4", "s0"), leiste.map { it.id })
    pruefe("Staffeln: leere Staffel 4 ausgegraut", leiste.first { it.id == "s4" }.fehlt?.wunsch?.id == "w1")
    pruefe("Staffeln: Staffel 1 nicht ausgegraut", leiste.first().fehlt == null)
    gleich("Staffeln: fehlende Staffel zur Kennung", 2, StaffelLuecken.fehltZu(d, "fehlt:2")?.staffel)
    gleich("Staffeln: leere Staffel zur Kennung", 4, StaffelLuecken.fehltZu(d, "s4")?.staffel)
    pruefe("Staffeln: vorhandene Staffel fehlt nicht", StaffelLuecken.fehltZu(d, "s1") == null)
    pruefe("Staffeln: kommende nicht wünschbar", !d.fehlendeStaffeln.first { it.staffel == 3 }.wuenschbar)
    pruefe("Staffeln: kommende nennt das Datum", d.fehlendeStaffeln.first { it.staffel == 3 }.hinweis.contains("2099"))

    val folgen = listOf(titel("e1", "episode", "Eins", 1, 1), titel("e2", "episode", "Zwei", 1, 2), titel("e4", "episode", "Vier", 1, 4))
    val zeilen = StaffelLuecken.folgenMitLuecken(folgen, 1, d.fehlendeFolgen)
    gleich("Staffeln: fehlende Folgen an ihrem Platz", listOf("folge:e1", "folge:e2", "fehlt:3", "folge:e4", "fehlt:5"),
           zeilen.map { it.schluessel })
    gleich("Staffeln: andere Staffel ohne Lücken", 3, StaffelLuecken.folgenMitLuecken(folgen, 2, d.fehlendeFolgen).size)

    gleich("Staffeln: Liste kurz", "1–3, 5", StaffelLuecken.liste(listOf(5, 2, 1, 3)))
    gleich("Staffeln: zwei nebeneinander", "1, 2", StaffelLuecken.liste(listOf(1, 2)))
    val v = WunschVorschlag.from(Json.parse("""{"art":"series","titel":"Stick","jahr":2025,"tmdbId":"500","schonDa":true,"itemId":"se",
        "schonGewuenscht":false,"staffeln":{"vorhanden":[1],"fehlend":[{"nr":2,"folgen":3,"schonGewuenscht":true}],"kommend":[{"nr":3}]}}"""))
    gleich("Staffeln: Stand im Vorschlag", "Staffel 1 da · Staffel 2 fehlt · Staffel 3 angekündigt", v.staffeln?.stand)
    pruefe("Staffeln: schon gewünscht", v.staffeln?.fehlend?.first()?.schonGewuenscht == true)
    val w = Wish.from(Json.parse("""{"id":"w","title":"Stick","year":2025,"state":"open","staffel":2}"""))
    gleich("Staffeln: Name des Wunschs", "Stick – Staffel 2 (2025)", w.titelZeile)
    val alt = ItemDetail.from(Json.parse("""{"item":{"id":"x","kind":"series","title":"Alt"}}"""))
    pruefe("Staffeln: älterer Server ohne Felder", alt.fehlendeStaffeln.isEmpty() && alt.tmdbId == null)
}

// Wünsche für eine einzelne Folge (wunsch_folge.go) und „Fehlende Folgen wünschen".
private fun folgenWuenschenTests() {
    val d = ItemDetail.from(Json.parse("""{"item":{"id":"se","kind":"series","title":"Stick","year":2025},
        "seasons":[{"id":"s1","kind":"season","title":"Staffel 1","seasonNo":1}],
        "tmdbId":"500",
        "fehlendeStaffeln":[{"staffel":2,"erschienen":true,"wunsch":null},{"staffel":3,"erschienen":false,"wunsch":null}],
        "fehlendeFolgen":[{"staffel":1,"anzahl":2,"folgen":[{"nr":3,"erschienen":true,"wunsch":{"id":"w","state":"open"}},
                                                          {"nr":4,"erschienen":true,"wunsch":null},
                                                          {"nr":5,"erschienen":false,"wunsch":null}]}]}"""))
    val folgen = d.fehlendeFolgen.first().folgen
    gleich("Folgen: Wunsch an der Folge", listOf("w", null, null), folgen.map { it.wunsch?.id })
    gleich("Folgen: wünschbar", listOf(false, true, false), folgen.map { it.wuenschbar })
    gleich("Folgen: Staffel 2 und Folge 4 offen", 2, StaffelLuecken.offenZuWuenschen(d))
    gleich("Folgen: Name", "S03E06", StaffelLuecken.folgenName(3, 6))
    val w = Wish.from(Json.parse("""{"id":"w","title":"9-1-1: Lone Star","state":"open","staffel":3,"folge":6}"""))
    gleich("Folgen: Name des Wunschs", "9-1-1: Lone Star – S03E06", w.name)
    val n = FehlendeGewuenscht.from(Json.parse("""{"staffeln":1,"folgen":12,"schonGewuenscht":3}"""))
    gleich("Folgen: Antwort der Sammelaktion", 12, n.folgen)
    pruefe("Folgen: Satz nennt die Zahl", n.satz.contains("12"))
    pruefe("Folgen: nichts Neues", FehlendeGewuenscht().satz.isNotEmpty())
}

/**
 * Zwei Wege zum selben Server (Aussenweg): zu Hause zuerst, sonst die
 * eigene Adresse von aussen — das Token erst nach geprüfter Kennung, der
 * Fingerabdruck nie dort. Gegen zwei kleine Testserver.
 */
private fun aussenwegTests() {
    // Was der Server nennt, in Normalform — oder gar nicht.
    gleich("https bleibt", "https://kino.example.ch", Aussenweg.saubern(" https://kino.example.ch/ "))
    gleich("Port bleibt", "https://kino.example.ch:8443", Aussenweg.saubern("https://kino.example.ch:8443"))
    gleich("http nur, weil genannt", "http://kino.example.ch", Aussenweg.saubern("http://kino.example.ch"))
    pruefe("kein Pfad", Aussenweg.saubern("https://kino.example.ch/x") == null)
    pruefe("kein Benutzer", Aussenweg.saubern("https://a@kino.example.ch") == null)
    pruefe("kein anderes Schema", Aussenweg.saubern("ftp://kino.example.ch") == null)
    pruefe("leer", Aussenweg.saubern("") == null && Aussenweg.saubern(null) == null)

    // Ohne Kennung oder mit derselben Adresse: kein zweiter Weg.
    val ohne = GespeicherterServer("1", "NAS", "http://nas:8097", adresseAussen = "https://kino.example.ch")
    pruefe("ohne Kennung kein Weg von aussen", Aussenweg.fuer(ohne) == null)
    pruefe("mit Kennung", Aussenweg.fuer(ohne.copy(kennung = "k1")) == "https://kino.example.ch")
    pruefe("gleiche Adresse zählt nicht",
        Aussenweg.fuer(ohne.copy(kennung = "k1", adresseAussen = "http://NAS:8097/")) == null)
    pruefe("alter Server: kein Weg", Aussenweg.fuer(GespeicherterServer("2", "x", "http://x:8097", kennung = "k")) == null)

    // Der Beweis rechnet genau wie der Server — derselbe Testwert wie in
    // server/internal/api/hallo_beweis_test.go, Aussenweg.swift und aussenweg.go.
    val sk = Aussenweg.beweisSchluessel("TOK")
    gleich("Beweis: Gerät", "07d76087f29916ff", Aussenweg.beweisGeraet(sk))
    gleich("Beweis: Testwert", "MuE31DfpEZxTLDw5fr6a5dmJr1yrU2rNTLcT23wkQZ0",
        Aussenweg.beweisRechnen(sk, "A".repeat(43), "0123456789abcdef01234567", "https://kino.example.ch"))

    // Nicht angemeldet: kein Beweis möglich, also nur der Weg zu Hause.
    run {
        val heimLeer = java.net.ServerSocket(0, 1, java.net.InetAddress.getByName("127.0.0.1"))
        val heim = "http://127.0.0.1:${heimLeer.localPort}"
        heimLeer.close()
        var aussenGefragt = false
        val aussenSrv = com.sun.net.httpserver.HttpServer.create(java.net.InetSocketAddress("127.0.0.1", 0), 0)
        aussenSrv.createContext("/api/v1/") { ex -> aussenGefragt = true; fakeAntwort(ex, 404, "{}") }
        aussenSrv.start()
        try {
            val s = GespeicherterServer("o", "NAS", heim, adresseAussen = "http://127.0.0.1:${aussenSrv.address.port}", kennung = "k")
            val c = ApiClient(heim)
            try { Aussenweg.waehlen(c, s) } catch (e: BobcineException) { }
            pruefe("ohne Token: nicht nach aussen", !aussenGefragt && c.baseUrl == heim)
        } finally {
            aussenSrv.stop(0)
        }
    }

    // Die Liste merkt sich beides und liest eine alte Liste ohne die Felder.
    val ablage = MemorySchluesselablage(mapOf(Serverliste.LISTE to
        """{"server":[{"id":"s1","name":"NAS","adresse":"http://nas:8097"}]}"""))
    val l = Serverliste(ablage)
    pruefe("alte Liste: ohne Adresse von aussen", l.finde("s1")?.adresseAussen == null && l.finde("s1")?.kennung == null)
    l.aussenVomServer("s1", "https://kino.example.ch/")
    l.kennungVomServer("s1", "k1")
    val wieder = Serverliste(ablage).finde("s1")
    gleich("gespeichert: Adresse", "https://kino.example.ch", wieder?.adresseAussen)
    gleich("gespeichert: Kennung", "k1", wieder?.kennung)
    gleich("kurz", "kino.example.ch", wieder?.adresseAussenKurz)
    l.aussenVomServer("s1", "javascript:alert(1)")
    pruefe("Unbrauchbares heisst: keine", l.finde("s1")?.adresseAussen == null)
    l.kennungVomServer("s1", null)
    gleich("leere Kennung ändert nichts", "k1", l.finde("s1")?.kennung)

    // Zwei Testserver: „zu Hause" und „von aussen".
    // kenntToken: der echte Server (er kennt den Prüfwert von TOK).
    // beweis = false: ein alter Server ohne /hello/beweis (404).
    class Fake(val kennung: String, val aussen: String?, val kenntToken: Boolean = true,
               val beweis: Boolean = true, val beweisFuer: String? = null) {
        val gesehen = java.util.Collections.synchronizedList(mutableListOf<String>())
        val server = com.sun.net.httpserver.HttpServer.create(java.net.InetSocketAddress("127.0.0.1", 0), 0)
        init {
            server.createContext("/api/v1/") { ex ->
                val pfad = ex.requestURI.path
                val auth = ex.requestHeaders.getFirst("Authorization")
                gesehen.add("$pfad ${auth ?: "-"}")
                val a = aussen?.let { ",\"adresseAussen\":\"$it\"" } ?: ""
                when (pfad) {
                    "/api/v1/hello" -> fakeAntwort(ex, 200,
                        """{"server":"Lumen","produkt":"Bobcine","version":"1","setUp":true,"ffmpeg":true,"kennung":"$kennung"$a}""")
                    "/api/v1/hello/beweis" -> if (beweis) fakeBeweis(ex, if (kenntToken) "TOK" else null, kennung, beweisFuer)
                                              else fakeAntwort(ex, 404, "404 page not found")
                    "/api/v1/me" -> if (auth == "Bearer TOK") fakeAntwort(ex, 200, ME_JSON)
                                    else fakeAntwort(ex, 401, """{"error":"nein"}""")
                    "/api/v1/me/media-key" -> fakeAntwort(ex, 200, """{"key":"MK","gueltigSek":21600}""")
                    "/api/v1/unlock" -> fakeAntwort(ex, 200,
                        """{"token":"TOK","account":{"id":"acc_1","name":"Alex"}$a}""")
                    "/api/v1/profiles" -> fakeAntwort(ex, 200, """[{"id":"acc_1","name":"Alex","lockKind":"pin"}]""")
                    else -> fakeAntwort(ex, 404, """{"error":"nicht gefunden"}""")
                }
            }
            server.start()
        }
        val adresse get() = "http://127.0.0.1:${server.address.port}"
        fun tokenGesehen() = gesehen.any { !it.endsWith(" -") }
    }

    val draussen = Fake("k-echt", null)
    val daheim = Fake("k-echt", draussen.adresse)
    try {
        val store = Serverliste(MemorySchluesselablage())
        val c = SessionController(store)
        c.useServer(daheim.adresse)
        val id = store.aktiv!!.id
        gleich("zu Hause: Adresse von aussen gemerkt", draussen.adresse, store.aktiv?.adresseAussen)
        gleich("zu Hause: Kennung gemerkt", "k-echt", store.aktiv?.kennung)
        pruefe("zu Hause: nicht von aussen", !c.ueberAussen)
        c.unlock(ProfileCard.from(Json.parse("""{"id":"acc_1","name":"Alex","lockKind":"pin"}""")), "1234", "Test")
        pruefe("angemeldet", c.stage is Stage.SignedIn)
        pruefe("hello ohne Token", daheim.gesehen.filter { it.startsWith("/api/v1/hello") }.all { it.endsWith(" -") })

        // Zu Hause weg: von aussen, das Token erst nach dem Hallo.
        val heimAdresse = daheim.adresse
        daheim.server.stop(0)
        c.verbinden(id)
        pruefe("von aussen angemeldet: ${c.stage}", c.stage is Stage.SignedIn)
        pruefe("über aussen", c.ueberAussen)
        gleich("Weg: von aussen", true, c.weg)
        gleich("Client spricht mit aussen", draussen.adresse, c.client.baseUrl)
        gleich("erste Anfrage dort: hello ohne Token", "/api/v1/hello -", draussen.gesehen.firstOrNull())
        gleich("dann der Beweis, ohne Token", "/api/v1/hello/beweis -", draussen.gesehen.getOrNull(1))
        pruefe("danach mit Token", draussen.gesehen.any { it == "/api/v1/me Bearer TOK" })
        gleich("aktive Adresse", draussen.adresse.substringAfter("://"), c.aktiveAdresseKurz)
        pruefe("Medienadressen von aussen", c.client.avatarUrl("acc_1").startsWith(draussen.adresse))
        gleich("Kennung von aussen überschreibt nichts", "k-echt", store.aktiv?.kennung)
        gleich("Adresse von aussen bleibt", draussen.adresse, store.aktiv?.adresseAussen)

        // Zurück im Heimnetz: nach einem Netzwechsel wieder zu Hause.
        val zurueck = com.sun.net.httpserver.HttpServer.create(
            java.net.InetSocketAddress("127.0.0.1", java.net.URI(heimAdresse).port), 0)
        zurueck.createContext("/api/v1/") { ex ->
            when (ex.requestURI.path) {
                "/api/v1/hello" -> fakeAntwort(ex, 200,
                    """{"server":"Lumen","version":"1","setUp":true,"ffmpeg":true,"kennung":"k-echt","adresseAussen":"${draussen.adresse}"}""")
                // Derselbe Server wie bei der Anmeldung: Er beweist es wieder.
                "/api/v1/hello/beweis" -> fakeBeweis(ex, "TOK", "k-echt")
                "/api/v1/me/media-key" -> fakeAntwort(ex, 200, """{"key":"MK2","gueltigSek":21600}""")
                else -> fakeAntwort(ex, 404, """{"error":"x"}""")
            }
        }
        zurueck.start()
        try {
            c.netzGewechselt()
            pruefe("nach dem Netzwechsel zu Hause", !c.ueberAussen)
            gleich("Weg: zu Hause", false, c.weg)
            gleich("Client wieder zu Hause", heimAdresse, c.client.baseUrl)
            pruefe("weiter angemeldet", c.stage is Stage.SignedIn)
        } finally {
            zurueck.stop(0)
        }

        // Ein anderer Server unter der Adresse von aussen: kein Token dorthin.
        val fremd = Fake("k-fremd", null)
        try {
            store.aussenVomServer(id, fremd.adresse)
            c.verbinden(id)
            pruefe("anderer Server: nicht angemeldet", c.stage !is Stage.SignedIn)
            pruefe("anderer Server: Meldung", (c.stage as? Stage.ChoosingServer)?.message == Texte.t(Tx.AUSSEN_ANDERER_SERVER))
            pruefe("anderer Server: kein Token", !fremd.tokenGesehen())
            pruefe("zurück auf zu Hause", !c.ueberAussen && c.client.baseUrl == heimAdresse)
            gleich("anderer Server: kein Weg verbunden", null, c.weg)
        } finally {
            fremd.server.stop(0)
        }

        // Ein Fälscher: dieselbe (öffentliche) Kennung, aber er kennt das
        // Token nicht und kann den Beweis nicht rechnen — kein Token dorthin.
        val faelscher = Fake("k-echt", null, kenntToken = false)
        try {
            store.aussenVomServer(id, faelscher.adresse)
            c.verbinden(id)
            pruefe("Fälscher: nicht angemeldet", c.stage !is Stage.SignedIn)
            pruefe("Fälscher: Meldung", (c.stage as? Stage.ChoosingServer)?.message == Texte.t(Tx.AUSSEN_ANDERER_SERVER))
            pruefe("Fälscher: kein Token: ${faelscher.gesehen}", !faelscher.tokenGesehen())
            pruefe("Fälscher: Beweis verlangt", faelscher.gesehen.any { it == "/api/v1/hello/beweis -" })
            pruefe("Fälscher: zurück auf zu Hause", !c.ueberAussen && c.client.baseUrl == heimAdresse)
        } finally {
            faelscher.server.stop(0)
        }

        // Ein Fälscher reicht die Frage an den echten Server weiter: Der
        // rechnet den Beweis für seine eigene Adresse, nicht für die des
        // Fälschers — passt nicht, kein Token.
        val weiterreicher = Fake("k-echt", null, beweisFuer = "https://kino.example.ch")
        try {
            store.aussenVomServer(id, weiterreicher.adresse)
            c.verbinden(id)
            pruefe("weitergereicht: nicht angemeldet", c.stage !is Stage.SignedIn)
            pruefe("weitergereicht: kein Token", !weiterreicher.tokenGesehen())
        } finally {
            weiterreicher.server.stop(0)
        }

        // Ein Server ohne Beweis (zu alt): Die Kennung allein genügt nicht.
        val ohneBeweis = Fake("k-echt", null, beweis = false)
        try {
            store.aussenVomServer(id, ohneBeweis.adresse)
            c.verbinden(id)
            pruefe("ohne Beweis: nicht angemeldet", c.stage !is Stage.SignedIn)
            pruefe("ohne Beweis: Hinweis", (c.stage as? Stage.ChoosingServer)?.message == Texte.t(Tx.AUSSEN_SERVER_ZU_ALT))
            pruefe("ohne Beweis: kein Token", !ohneBeweis.tokenGesehen())
        } finally {
            ohneBeweis.server.stop(0)
        }

        // Ein alter Server ohne Adresse von aussen: wie bisher.
        val alt = Fake("", null)
        try {
            val s2 = Serverliste(MemorySchluesselablage())
            val c2 = SessionController(s2)
            c2.useServer(alt.adresse)
            pruefe("alter Server: keine Adresse von aussen", s2.aktiv?.adresseAussen == null)
            pruefe("alter Server: Profilwahl", c2.stage is Stage.ChoosingProfile)
        } finally {
            alt.server.stop(0)
        }
    } finally {
        draussen.server.stop(0)
        daheim.server.stop(0)
    }

    // Beim Anmelden nennt der Server die Adresse von aussen — gemerkt.
    val mitAdresse = Fake("k9", "https://kino.example.ch")
    try {
        val s3 = Serverliste(MemorySchluesselablage())
        val c3 = SessionController(s3)
        c3.useServer(mitAdresse.adresse)
        s3.aussenVomServer(s3.aktiv!!.id, null)
        c3.unlock(ProfileCard.from(Json.parse("""{"id":"acc_1","name":"Alex","lockKind":"pin"}""")), "1234", "Test")
        gleich("nach dem Anmelden gemerkt", "https://kino.example.ch", s3.aktiv?.adresseAussen)
    } finally {
        mitAdresse.server.stop(0)
    }
}

/**
 * Aussenweg, während andere Anfragen laufen: Solange die Kennung unter der
 * Adresse von aussen nicht geprüft ist, geht dort keine Anfrage mit Token
 * hin — auch keine, die gleichzeitig aus einem anderen Faden kommt (Bilder,
 * Medienschlüssel). Und der Fingerabdruck gilt nur zu Hause.
 */
private fun aussenwegGleichzeitigTests() {
    val gesehen = java.util.Collections.synchronizedList(mutableListOf<String>())
    val draussen = com.sun.net.httpserver.HttpServer.create(java.net.InetSocketAddress("127.0.0.1", 0), 0)
    // Mehrere Fäden: sonst warteten gleichzeitige Anfragen hinter /hello.
    draussen.executor = java.util.concurrent.Executors.newCachedThreadPool()
    draussen.createContext("/api/v1/") { ex ->
        val auth = ex.requestHeaders.getFirst("Authorization")
        when (ex.requestURI.path) {
            "/api/v1/hello" -> {
                gesehen.add("hello ${auth ?: "-"}")
                // Langsam: ein breites Fenster für gleichzeitige Anfragen.
                Thread.sleep(500)
                gesehen.add("hello-ende")
                fakeAntwort(ex, 200, """{"server":"Lumen","produkt":"Bobcine","version":"1","setUp":true,"kennung":"k-r"}""")
            }
            "/api/v1/hello/beweis" -> {
                gesehen.add("beweis ${auth ?: "-"}")
                fakeBeweis(ex, "TOK", "k-r")
            }
            else -> {
                gesehen.add("${ex.requestURI.path} ${auth ?: "-"}")
                fakeAntwort(ex, 200, ME_JSON)
            }
        }
    }
    draussen.start()
    // Zu Hause: ein Anschluss, an dem niemand antwortet.
    val leer = java.net.ServerSocket(0, 1, java.net.InetAddress.getByName("127.0.0.1"))
    val heim = "http://127.0.0.1:${leer.localPort}"
    leer.close()
    val aussen = "http://127.0.0.1:${draussen.address.port}"
    try {
        val s = GespeicherterServer("s1", "NAS", heim, fingerabdruck = "ab".repeat(32),
                                    adresseAussen = aussen, kennung = "k-r")
        val c = ApiClient(heim, "TOK")
        Aussenweg.zuHause(c, s)
        pruefe("zu Hause festgenagelt", c.festgenagelt)

        // helloUnter stellt den Client nicht um.
        val h = c.helloUnter(aussen, null)
        gleich("helloUnter: Kennung", "k-r", h.kennung)
        gleich("helloUnter: Client bleibt zu Hause", heim, c.baseUrl)
        pruefe("helloUnter: Prüfung bleibt", c.festgenagelt)
        gleich("helloUnter: ohne Token", "hello -", gesehen.firstOrNull())
        gesehen.clear()

        // Ein Faden fragt die ganze Zeit mit Token, während der Weg gewählt wird.
        val laeuft = java.util.concurrent.atomic.AtomicBoolean(true)
        val faden = Thread {
            while (laeuft.get()) {
                try { c.me() } catch (e: BobcineException) { /* zu Hause niemand */ }
                Thread.sleep(20)
            }
        }
        faden.start()
        val weg = try { Aussenweg.waehlen(c, s) } finally {
            Thread.sleep(200)
            laeuft.set(false)
            faden.join(5_000)
        }
        pruefe("von aussen", weg.aussen)
        gleich("Client steht aussen", aussen, c.baseUrl)
        pruefe("aussen nie festgenagelt", !c.festgenagelt)
        val ende = gesehen.indexOf("hello-ende")
        val ersteMitToken = gesehen.indexOfFirst { it.endsWith("Bearer TOK") }
        pruefe("kein Token vor der geprüften Kennung: $gesehen", ende >= 0 && (ersteMitToken < 0 || ersteMitToken > ende))
        pruefe("hello aussen ohne Token", gesehen.filter { it.startsWith("hello ") }.all { it == "hello -" })
        val beweisAt = gesehen.indexOf("beweis -")
        pruefe("Beweis ohne Token, vor dem ersten Token: $gesehen", beweisAt > ende && (ersteMitToken < 0 || ersteMitToken > beweisAt))

        // Bildadressen vom alten Weg gehen über den neuen; gemerkt wird
        // unter dem Weg zu Hause. Fremde Adressen bleiben, wie sie sind.
        gleich("beide Wege bekannt", listOf(heim, aussen), c.wege)
        gleich("alte Bildadresse über aussen", "$aussen/api/v1/art/i1/poster?key=K",
               c.aufAktuellenWeg("$heim/api/v1/art/i1/poster?key=K"))
        gleich("gemerkt unter zu Hause", "$heim/api/v1/art/i1/poster?key=K",
               c.kanonisch("$aussen/api/v1/art/i1/poster?key=K"))
        gleich("fremde Adresse bleibt", "https://image.tmdb.org/t/p/w342/x.jpg",
               c.aufAktuellenWeg("https://image.tmdb.org/t/p/w342/x.jpg"))
        gleich("nur unter /api/v1/", "${heim}0/api/v1/art", c.aufAktuellenWeg("${heim}0/api/v1/art"))

        // Zurück nach Hause: wieder festgenagelt.
        Aussenweg.zuHause(c, s)
        pruefe("zu Hause wieder festgenagelt", c.festgenagelt)
        gleich("zu Hause wieder Adresse", heim, c.baseUrl)
        gleich("Bildadresse von aussen wieder zu Hause", "$heim/api/v1/art/i1/poster",
               c.aufAktuellenWeg("$aussen/api/v1/art/i1/poster"))

        // Eine andere Kennung von aussen: zu Hause, festgenagelt, kein Token.
        gesehen.clear()
        val fremd = s.copy(kennung = "k-anders")
        var anderer = false
        try { Aussenweg.waehlen(c, fremd) } catch (e: BobcineException.AndererServer) { anderer = true } catch (e: BobcineException) { }
        pruefe("anderer Server erkannt", anderer)
        pruefe("anderer Server: zu Hause und festgenagelt", c.baseUrl == heim && c.festgenagelt)
        pruefe("anderer Server: kein Token", gesehen.none { it.endsWith("Bearer TOK") })
    } finally {
        draussen.stop(0)
        (draussen.executor as? java.util.concurrent.ExecutorService)?.shutdownNow()
    }
}

/**
 * Direkt von aussen, mit dem Zertifikat, das der Server sich selbst
 * ausstellt: Der Beweis ist an das Zertifikat der Leitung gebunden. Wer
 * dazwischen sitzt und die Antworten des echten Servers weiterreicht,
 * bekommt kein Token.
 */
private fun direktVonAussenTests() {
    /** Ein Schlüssel samt selbst ausgestelltem Zertifikat, frisch aus keytool. */
    class Ausweis(name: String) {
        val speicher: java.security.KeyStore
        init {
            val datei = java.io.File.createTempFile("bobcine-test", ".p12").also { it.delete() }
            ProcessBuilder(System.getProperty("java.home") + "/bin/keytool", "-genkeypair", "-alias", "s", "-keyalg", "EC",
                "-groupname", "secp256r1", "-dname", "CN=$name", "-validity", "30", "-storetype", "PKCS12",
                "-storepass", "geheim", "-keystore", datei.path).redirectErrorStream(true).start().let { it.inputStream.readBytes(); it.waitFor() }
            speicher = java.security.KeyStore.getInstance("PKCS12").apply { datei.inputStream().use { load(it, "geheim".toCharArray()) } }
            datei.delete()
        }
        val abdruck = Pinnen.fingerabdruck(speicher.getCertificate("s") as java.security.cert.X509Certificate)
        fun kontext(): javax.net.ssl.SSLContext {
            val k = javax.net.ssl.KeyManagerFactory.getInstance(javax.net.ssl.KeyManagerFactory.getDefaultAlgorithm())
            k.init(speicher, "geheim".toCharArray())
            return javax.net.ssl.SSLContext.getInstance("TLS").apply { init(k.keyManagers, null, null) }
        }
    }
    /** Ein Server unter https. [beweisMit]: an welches Zertifikat er den Beweis bindet. */
    class Fern(ausweis: Ausweis, val kennung: String = "k-echt", val beweisMit: String? = ausweis.abdruck,
               val alt: Boolean = false, port: Int = 0, val neueAdressen: String? = null) {
        val gesehen: MutableList<String> = java.util.Collections.synchronizedList(mutableListOf<String>())
        val server: com.sun.net.httpserver.HttpsServer =
            com.sun.net.httpserver.HttpsServer.create(java.net.InetSocketAddress("127.0.0.1", port), 0).apply {
                httpsConfigurator = com.sun.net.httpserver.HttpsConfigurator(ausweis.kontext())
                executor = java.util.concurrent.Executors.newCachedThreadPool { r -> Thread(r).apply { isDaemon = true } }
            }
        val adresse get() = "https://127.0.0.1:${server.address.port}"
        init {
            server.createContext("/api/v1/") { ex ->
                val auth = ex.requestHeaders.getFirst("Authorization")
                val rumpf = ex.requestBody.readBytes().toString(Charsets.UTF_8)
                gesehen.add("${ex.requestURI.path} ${auth ?: "-"}")
                when (ex.requestURI.path) {
                    "/api/v1/hello" -> fakeAntwort(ex, 200,
                        """{"server":"Lumen","produkt":"Bobcine","version":"1","setUp":true,"ffmpeg":true,"unterwegs":true,"kennung":"$kennung"}""")
                    "/api/v1/hello/beweis" -> {
                        val j = Json.parse(rumpf)
                        if (alt && j["v"].long == 2L) fakeAntwort(ex, 400, """{"error":"unbekanntes feld"}""")
                        else {
                            val v2 = if (j["v"].long == 2L) beweisMit.orEmpty() else null
                            fakeAntwort(ex, 200, """{"beweis":"${Aussenweg.beweisRechnen(Aussenweg.beweisSchluessel("TOK"),
                                j["nonce"].text!!, kennung, j["adresse"].text!!, v2)}"}""")
                        }
                    }
                    "/api/v1/me" -> fakeAntwort(ex, if (auth == "Bearer TOK") 200 else 401, if (auth == "Bearer TOK") ME_JSON else """{"error":"nein"}""")
                    "/api/v1/me/media-key" -> fakeAntwort(ex, 200, """{"key":"MK","gueltigSek":21600}""")
                    "/api/v1/me/verbindung" -> if (neueAdressen == null) fakeAntwort(ex, 404, "{}")
                        else fakeAntwort(ex, 200, """{"kennung":"$kennung","adressenAussen":$neueAdressen}""")
                    "/api/v1/profiles" -> fakeAntwort(ex, 403, """{"error":"Von unterwegs keine Profile","code":"unterwegs"}""")
                    else -> fakeAntwort(ex, 404, """{"error":"nicht gefunden"}""")
                }
            }
            server.start()
        }
        fun tokenGesehen() = gesehen.any { !it.endsWith(" -") }
        fun stop() = server.stop(0)
    }
    fun frei(): String = java.net.ServerSocket(0, 1, java.net.InetAddress.getByName("127.0.0.1")).use { "http://127.0.0.1:${it.localPort}" }
    fun liste(vararg aussen: String): Serverliste {
        val l = Serverliste(MemorySchluesselablage())
        val e = l.merken(frei())
        l.kennungVomServer(e.id, "k-echt")
        l.verbindungVomServer(e.id, Verbindungsangaben("k-echt", aussen.toList()))
        l.token = "TOK"
        return l
    }

    gleich("Beweis v2: Prüfwert aus dem Vertrag", "Rr6SNPqH1ysTzKvi1zwI6ozCSPd4xZgghukF9rbhE0c",
        Aussenweg.beweisRechnen(Aussenweg.beweisSchluessel("bob_test"), "A".repeat(43), "0123456789abcdef01234567",
                                "https://name.example:8097", "a".repeat(64)))
    gleich("Beweis v2: Gerät", "bdb24f4f3b12f6d5", Aussenweg.beweisGeraet(Aussenweg.beweisSchluessel("bob_test")))

    val a = Ausweis("nas"); val b = Ausweis("dazwischen")
    val echt = Fern(a)
    try {
        val c = SessionController(liste(echt.adresse)).also { it.start() }
        pruefe("direkt: angemeldet von aussen", c.stage is Stage.SignedIn && c.ueberAussen)
        pruefe("direkt: ab da nur dieses Zertifikat", c.client.festgenagelt)
        val beweis = echt.gesehen.indexOfFirst { it.startsWith("/api/v1/hello/beweis") }
        val token = echt.gesehen.indexOfFirst { !it.endsWith(" -") }
        pruefe("direkt: Token erst nach dem Beweis", beweis in 0 until token)
        gleich("direkt: Adresse in der Anzeige", echt.adresse.removePrefix("https://"), c.aktiveAdresseKurz)
    } finally { echt.stop() }

    // Jemand dazwischen zeigt sein eigenes Zertifikat und reicht die Antworten
    // des echten Servers weiter: Dessen Beweis nennt das echte Zertifikat.
    val dazwischen = Fern(b, beweisMit = a.abdruck)
    try {
        val c = SessionController(liste(dazwischen.adresse)).also { it.start() }
        pruefe("dazwischen: nicht angemeldet", c.stage !is Stage.SignedIn)
        pruefe("dazwischen: kein Token: ${dazwischen.gesehen}", !dazwischen.tokenGesehen())
        gleich("dazwischen: Token bleibt auf dem Gerät", true, c.aktiverServer?.let { c.serverliste?.angemeldet(it.id) })
    } finally { dazwischen.stop() }

    // Ein älterer Server kennt den gebundenen Beweis nicht: kein Token.
    val alt = Fern(a, alt = true)
    try {
        val c = SessionController(liste(alt.adresse)).also { it.start() }
        pruefe("älterer Server direkt: kein Token", c.stage !is Stage.SignedIn && !alt.tokenGesehen())
    } finally { alt.stop() }

    // Der Besitzer setzte den Server neu auf, mit derselben Datenbank und
    // einem neuen Zertifikat: geht ohne Zutun weiter.
    val neu = Fern(b)
    try {
        val l = liste(neu.adresse)
        val c = SessionController(l).also { it.start() }
        pruefe("neues Zertifikat: geht weiter", c.stage is Stage.SignedIn)
    } finally { neu.stop() }

    // Die erste Adresse schluckt nur: die zweite gewinnt, ohne deren Frist.
    java.net.ServerSocket(0, 50, java.net.InetAddress.getByName("127.0.0.1")).use { stumm ->
        val zweite = Fern(a, neueAdressen = """["https://neu.example:8097","http://offen.example","http://100.64.1.2:8097"]""")
        try {
            val l = liste("https://127.0.0.1:${stumm.localPort}", zweite.adresse)
            val t0 = System.nanoTime()
            val c = SessionController(l).also { it.start() }
            val ms = (System.nanoTime() - t0) / 1_000_000
            pruefe("zwei Adressen: die zweite, rasch ($ms ms)", c.stage is Stage.SignedIn && ms < 2_500)
            gleich("unterwegs erfahren: neue Adressen, http nur privat",
                   listOf("https://neu.example:8097", "http://100.64.1.2:8097"), l.aktiv?.adressenAussen)
        } finally { zweite.stop() }
    }

    // Gespeichert ist http im Internet; der Server nennt dieselbe Stelle mit https.
    val fern = Fern(a)
    val offen = com.sun.net.httpserver.HttpServer.create(java.net.InetSocketAddress("127.0.0.1", 0), 0)
    val anOffen = java.util.Collections.synchronizedList(mutableListOf<String>())
    offen.createContext("/") { ex ->
        anOffen.add("${ex.requestURI.path} ${ex.requestHeaders.getFirst("Authorization") ?: "-"}")
        fakeAntwort(ex, 403, """{"error":"Von unterwegs nur verschlüsselt","code":"nur_verschluesselt","adresse":"${fern.adresse}"}""")
    }
    offen.start()
    try {
        val l = Serverliste(MemorySchluesselablage())
        l.merken("http://127.0.0.1:${offen.address.port}"); l.token = "TOK"
        val c = SessionController(l).also { it.start() }
        pruefe("nur verschlüsselt: über https drin", c.stage is Stage.SignedIn && c.client.festgenagelt)
        pruefe("nur verschlüsselt: nie ein Token über http", anOffen.isNotEmpty() && anOffen.all { it.endsWith(" -") })
    } finally { offen.stop(0); fern.stop() }

    // Liste: leer heisst aus, fehlend heisst älterer Server; überlebt das Speichern.
    run {
        val ablage = MemorySchluesselablage()
        val l = Serverliste(ablage); val e = l.merken("http://nas:8097"); l.kennungVomServer(e.id, "k")
        l.verbindungVomServer(e.id, Verbindungsangaben.aus(Json.parse("""{"adressenAussen":["https://A.example:8097/","https://a.example"]}"""))!!)
        gleich("Liste gespeichert", listOf("https://A.example:8097", "https://a.example"), Serverliste(ablage).finde(e.id)?.adressenAussen)
        gleich("Liste: alte Angabe = die beste", "https://A.example:8097", Serverliste(ablage).finde(e.id)?.adresseAussen)
        l.verbindungVomServer(e.id, Verbindungsangaben.aus(Json.parse("""{"adressenAussen":[]}"""))!!)
        gleich("Fernzugriff aus: keine Wege", emptyList(), Aussenweg.alle(l.finde(e.id)!!))
        gleich("älterer Server: keine Angabe", null, Verbindungsangaben.aus(Json.parse("""{"adresseAussen":"https://a"}""")))
    }

    // Eine getippte Adresse mit unbekanntem Zertifikat: keine PIN dorthin.
    val unbekannt = Fern(a)
    try {
        val c = SessionController(Serverliste(MemorySchluesselablage()))
        c.useServer(unbekannt.adresse)
        gleich("unbekanntes Zertifikat: erst zu Hause anmelden", Texte.t(Tx.SERVER_NOCH_UNBEKANNT), (c.stage as? Stage.NeedsServer)?.message)
        gleich("unbekanntes Zertifikat: nichts gemerkt", 0, c.server.size)
        c.useServer(unbekannt.adresse, b.abdruck)
        gleich("falscher Fingerabdruck", Texte.t(Tx.ZERTIFIKAT_ANDERS), (c.stage as? Stage.NeedsServer)?.message)
        c.useServer(unbekannt.adresse, a.abdruck)
        pruefe("mit Fingerabdruck: gemerkt und festgenagelt", c.aktiverServer?.fingerabdruck == a.abdruck && c.client.festgenagelt)
        pruefe("ohne Schema: https gefunden", Serversuche.finden(unbekannt.adresse.removePrefix("https://"), a.abdruck) ==
            Serversuche.Fund(unbekannt.adresse, a.abdruck))
        // Zu Hause schon angemeldet: Der Server beweist sich, ohne Fingerabdruck.
        val l = liste("https://127.0.0.1:1")
        val c2 = SessionController(l)
        c2.useServer(unbekannt.adresse)
        pruefe("bekannter Server unter neuer Adresse: angemeldet", c2.stage is Stage.SignedIn && c2.ueberAussen && c2.server.size == 1)
    } finally { unbekannt.stop() }

    val k24 = "0123456789abcdef01234567"
    // Der erste Aussetzer ist noch kein Nein, ein falscher Server schon.
    var anlauf = 0
    gleich("Link: gibt nicht gleich auf", "da", Serversuche.beharrlich(2_000, 5) {
        if (++anlauf < 3) throw BobcineException.Unreachable(java.io.IOException("weg")) else "da"
    })
    gleich("Link: beim dritten Anlauf", 3, anlauf)
    anlauf = 0
    gleich("Link: ein Nein bleibt ein Nein", "Zertifikat", try {
        Serversuche.beharrlich(2_000, 5) { anlauf++; throw BobcineException.Zertifikat("x") }
    } catch (e: BobcineException.Zertifikat) { "Zertifikat" })
    gleich("Link: dabei nur einmal gefragt", 1, anlauf)
    gleich("Link: irgendwann ist Schluss", "weg", try {
        Serversuche.beharrlich(30, 5) { throw BobcineException.Unreachable(java.io.IOException("weg")) }
    } catch (e: BobcineException.Unreachable) { "weg" })
    gleich("Link: gut", Verbindungslink("https://a.example:8097", "a".repeat(64), k24), Verbindungslink.aus("https://a.example:8097/", "A".repeat(64), k24))
    gleich("Link: ohne Zertifikat", null, Verbindungslink.aus("https://a.example", null, k24)?.zertifikat)
    gleich("Link: http nicht", null, Verbindungslink.aus("http://a.example", null, k24))
    gleich("Link: mit Benutzer nicht", null, Verbindungslink.aus("https://x@a.example", null, k24))
    gleich("Link: kaputtes Zertifikat nicht", null, Verbindungslink.aus("https://a.example", "zz", k24))
    gleich("Link: ohne Kennung nicht", null, Verbindungslink.aus("https://a.example", null, null))

    // Der Link mit Einladung, und die ganze Nachricht, in der er steckt.
    val z64 = "a".repeat(64)
    val roh = "bobcine://verbinden?adresse=https%3A%2F%2Fa.example%3A8097&einladung=AB12CD34EF56GH78&kennung=$k24&zertifikat=$z64"
    val gut = Verbindungslink("https://a.example:8097", z64, k24, "AB12CD34EF56GH78")
    gleich("Link: mit Einladung", gut, Verbindungslink.ausLink(roh))
    gleich("Link: ohne Einladung wie bisher", gut.copy(einladung = null), Verbindungslink.ausLink(roh.replace("einladung=AB12CD34EF56GH78&", "")))
    for ((name, nachricht) in listOf(
        "ganze Nachricht" to "Du bist zu Bobcine eingeladen.\n\n1. Installiere …\n2. … „Einladung einfügen“.\n\n$roh\n\nDie Einladung gilt 7 Tage und nur einmal.",
        "Kopf des Messengers" to "[02.01.27, 14:05] Alex: $roh",
        "Zeilen zu Leerzeichen" to "eingeladen. $roh Die Einladung gilt",
        "Satzzeichen danach" to "Hier: $roh.", "in Anführungszeichen" to "„$roh“", "in Klammern" to "<$roh>", "fett" to "*$roh*",
        "gross geschrieben" to roh.replace("bobcine://verbinden", "Bobcine://Verbinden"),
        "zwei Einladungen: die neuere" to roh.replace("AB12", "ALT1") + "\n" + roh,
        "eine kaputte danach" to roh + "\nbobcine://verbinden?adresse=https%3A%2F%2Fb.example")) gleich("Nachricht: $name", gut, Verbindungslink.ausText(nachricht))
    for ((name, nachricht) in listOf(
        "leer" to "", "kein Link" to "Kommst du heute?", "abgeschnitten" to roh.dropLast(7), "umgebrochen" to roh.replace("&kennung", "\n&kennung"),
        "http" to roh.replace("https%3A", "http%3A"), "mit Benutzer" to roh.replace("a.example", "x%40a.example"), "mit Pfad" to roh.replace("%3A8097", "%3A8097%2Fx"),
        "doppeltes Feld" to "$roh&adresse=https%3A%2F%2Fboese.example", "Code mit Zeichen" to roh.replace("AB12CD34", "AB%2F..%2F"),
        "anderes Schema" to roh.replace("bobcine:", "xbobcine:").replace("xbobcine", "evil"), "zu lang" to "x".repeat(20_001) + roh,
        "Browserlink ohne Verschlüsselung" to "http://a.example/?einladung=AB12CD34EF56GH78")) gleich("Nachricht nicht: $name", null, Verbindungslink.ausText(nachricht))
    gleich("Browserlink: Adresse und Code, das Zertifikat muss anerkannt sein",
           Verbindungslink("https://a.example", null, "", "AB12CD34EF56GH78"), Verbindungslink.ausText("Schau: https://a.example/?einladung=AB12CD34EF56GH78 bis bald"))
    pruefe("angefangener Link", Verbindungslink.angefangen(roh.dropLast(7)) && !Verbindungslink.angefangen("hallo"))

    // Mit dem Link zu einem Server, den dieses Gerät noch nie sah.
    val neuer = Fern(a)
    try {
        fun link(zertifikat: String? = a.abdruck, kennung: String = "aaaaaaaaaaaaaaaaaaaaaaaa", adresse: String = neuer.adresse) =
            Verbindungslink(adresse, zertifikat, kennung, "AB12CD34EF56GH78")
        fun versuch(l: Verbindungslink, liste: Serverliste = Serverliste(MemorySchluesselablage())): Pair<SessionController, SessionController.LinkErgebnis> {
            val c = SessionController(liste); return c to c.linkOeffnen(l)
        }
        fun meldung(c: SessionController) = (c.stage as? Stage.NeedsServer)?.message
        val kennung = neuer.kennung
        versuch(link(kennung = kennung)).let { (c, e) ->
            pruefe("Link: verbunden, mit genau diesem Zertifikat", e == SessionController.LinkErgebnis.VERBUNDEN && c.aktiverServer?.fingerabdruck == a.abdruck && c.client.festgenagelt)
        }
        versuch(link(kennung = "bbbbbbbbbbbbbbbbbbbbbbbb")).let { (c, e) ->
            pruefe("Link: anderer Server unter der Adresse", e == SessionController.LinkErgebnis.GESCHEITERT && meldung(c) == Texte.t(Tx.LINK_ANDERER_SERVER) && c.server.isEmpty())
        }
        versuch(link(b.abdruck, kennung)).let { (c, e) ->
            pruefe("Link: Zertifikat passt nicht", e == SessionController.LinkErgebnis.GESCHEITERT && meldung(c) == Texte.t(Tx.LINK_ZERTIFIKAT) && c.server.isEmpty())
        }
        versuch(link(null, kennung)).let { (c, e) ->
            pruefe("Link: ohne Fingerabdruck nur mit anerkanntem Zertifikat", e == SessionController.LinkErgebnis.GESCHEITERT && meldung(c) == Texte.t(Tx.LINK_ZERTIFIKAT))
        }
        versuch(link(kennung = kennung, adresse = "https://127.0.0.1:1")).let { (c, e) ->
            pruefe("Link: niemand da", e == SessionController.LinkErgebnis.GESCHEITERT && meldung(c) == Texte.t(Tx.LINK_NICHT_ERREICHBAR, "127.0.0.1:1"))
        }
        // Nie auf http ausweichen, auch wenn dort ein Bobcine antwortet.
        val klar = com.sun.net.httpserver.HttpServer.create(java.net.InetSocketAddress("127.0.0.1", 0), 0)
        val anKlar = java.util.concurrent.atomic.AtomicInteger()
        klar.createContext("/") { ex -> anKlar.incrementAndGet(); fakeAntwort(ex, 200, """{"server":"Lumen","produkt":"Bobcine","version":"1","setUp":true,"ffmpeg":true,"kennung":"$kennung"}""") }
        klar.start()
        try {
            val e = versuch(link(kennung = kennung, adresse = "https://127.0.0.1:${klar.address.port}")).second
            pruefe("Link: kein Ausweichen auf http", e == SessionController.LinkErgebnis.GESCHEITERT && anKlar.get() == 0)
        } finally { klar.stop(0) }
        // Schon angemeldet, bei einem anderen Server: Die Anmeldung dort bleibt.
        val ablage = Serverliste(MemorySchluesselablage())
        val alt = ablage.merken("http://127.0.0.1:1"); ablage.kennungVomServer(alt.id, "cccccccccccccccccccccccc"); ablage.token = "ALT"
        versuch(link(kennung = kennung), ablage).let { (c, e) ->
            pruefe("Link: zweiter Server dazu", e == SessionController.LinkErgebnis.VERBUNDEN && c.server.size == 2 && ablage.angemeldet(alt.id) && c.client.token == null)
        }
    } finally { neuer.stop() }

    // Aufstieg von 0.1.71: Die Ablage, wie jene Fassung sie schrieb. Nur über
    // den Vermittler (der Server kennt keine eigene Adresse von aussen und
    // nennt ab 0.1.72 eine leere Liste), und zu Hause mit Reverse-Proxy.
    val vermittler = Fern(a)
    val daheim = com.sun.net.httpserver.HttpServer.create(java.net.InetSocketAddress("127.0.0.1", 0), 0)
    var heimHallo = """{"server":"Lumen","produkt":"Bobcine","version":"1","setUp":true,"ffmpeg":true,"kennung":"k-heim"}"""
    daheim.createContext("/") { ex ->
        when (ex.requestURI.path) {
            "/api/v1/hello" -> fakeAntwort(ex, 200, heimHallo)
            "/api/v1/me" -> fakeAntwort(ex, if (ex.requestHeaders.getFirst("Authorization") == "Bearer TOK2") 200 else 401, ME_JSON)
            "/api/v1/me/media-key" -> fakeAntwort(ex, 200, """{"key":"MK","gueltigSek":21600}""")
            "/api/v1/unlock" -> fakeAntwort(ex, 200, """{"token":"TOK2","account":{"id":"acc_1","name":"Alex"},"adressenAussen":[]}""")
            else -> fakeAntwort(ex, 404, "{}")
        }
    }
    daheim.start()
    try {
        val alt = MemorySchluesselablage(mapOf(
            Serverliste.LISTE to """{"server":[
                {"id":"s1","name":"Ferien","adresse":"${vermittler.adresse}","fingerabdruck":"${a.abdruck}","umbenannt":false,"zuletzt":5,
                 "adresseAussen":null,"kennung":"k-echt","heimBeweis":false},
                {"id":"s2","name":"Zu Hause","adresse":"http://127.0.0.1:${daheim.address.port}","fingerabdruck":null,"umbenannt":true,"zuletzt":4,
                 "adresseAussen":"https://kino.example.ch","kennung":"k-heim","heimBeweis":false}]}""",
            Serverliste.AKTIV to "s1", Serverliste.tokenSchluessel("s1") to "TOK", Serverliste.tokenSchluessel("s2") to "TOK2"))
        val l = Serverliste(alt)
        val c = SessionController(l)
        c.start()
        pruefe("Aufstieg: über den Vermittler noch angemeldet", c.stage is Stage.SignedIn && c.client.festgenagelt)
        gleich("Aufstieg: Adresse des Vermittlers bleibt", vermittler.adresse to a.abdruck, l.finde("s1")?.let { it.adresse to it.fingerabdruck })
        c.verbinden("s2")
        pruefe("Aufstieg: zu Hause noch angemeldet", c.stage is Stage.SignedIn)
        gleich("älterer Server ohne Liste: seine Angabe gilt", null, l.finde("s2")?.adresseAussen)
        heimHallo = heimHallo.dropLast(1) + ""","adressenAussen":["https://kino.example.ch"],"adresseAussen":"https://kino.example.ch"}"""
        c.verbinden("s2")
        gleich("neuer Server: Adresse des Proxys bleibt", listOf("https://kino.example.ch"), l.finde("s2")?.let { Aussenweg.alle(it) })
        // Eine leere Liste („Fernzugriff aus") vergisst die Adressen von
        // aussen, nie den Server selbst.
        heimHallo = heimHallo.replace("""["https://kino.example.ch"],"adresseAussen":"https://kino.example.ch"""", "[]")
        c.verbinden("s2"); c.verbinden("s1")
        gleich("leere Liste: beide Server bleiben", listOf(vermittler.adresse, "http://127.0.0.1:${daheim.address.port}"), l.server.map { it.adresse })
        pruefe("leere Liste: über den Vermittler weiter angemeldet", c.stage is Stage.SignedIn && l.angemeldet("s1") && l.angemeldet("s2"))
    } finally { vermittler.stop(); daheim.stop(0) }

    // Im fremden WLAN behauptet der Namensdienst, der Name liege im eigenen
    // Netz, und dort spricht jemand nur http. (0.0.0.0: gilt als Internet und
    // führt trotzdem auf dieses Gerät — je nach Java über eine andere seiner
    // Adressen, darum horcht er auf allen.)
    val hotspot = com.sun.net.httpserver.HttpServer.create(java.net.InetSocketAddress(0), 0)
    hotspot.createContext("/") { fakeAntwort(it, 200, """{"server":"Lumen","produkt":"Bobcine","version":"1","setUp":true,"ffmpeg":true,"kennung":"k-echt"}""") }
    hotspot.start()
    try {
        fun finden(e: String) = Serversuche.finden(e, imEigenenNetz = { true })
        val stelle = "0.0.0.0:${hotspot.address.port}"
        gleich("getippt: https bleibt https", null, try { finden("https://$stelle") } catch (e: BobcineException) { null })
        gleich("getippt: HTTPS gross bleibt https", null, try { finden(" HTTPS://$stelle/") } catch (e: BobcineException) { null })
        gleich("getippt: eigener Name zu Hause, ohne Schema", "http://$stelle", finden(stelle).adresse)
    } finally {
        hotspot.stop(0)
    }

    // Was jemand tippt, und was gemeint sein kann.
    gleich("getippt: Name im Internet", listOf("https://kino.example:8097", "https://kino.example", "http://kino.example:8097"), Adresse.kandidaten("kino.example"))
    gleich("getippt: mit Port", listOf("https://kino.example:9000", "http://kino.example:9000"), Adresse.kandidaten(" kino.example:9000/web "))
    gleich("getippt: zu Hause", listOf("http://192.168.1.20:8097", "https://192.168.1.20:8097"), Adresse.kandidaten("192.168.1.20"))
    gleich("getippt: Rechnername", listOf("http://nas:8097", "https://nas:8097"), Adresse.kandidaten("nas"))
    gleich("getippt: mit Schema", listOf("https://kino.example", "http://kino.example:8097"), Adresse.kandidaten("https://kino.example"))
    gleich("getippt: Unsinn", emptyList(), Adresse.kandidaten("ftp://x"))
    for ((h, soll) in listOf("10.1.2.3" to true, "172.16.0.1" to true, "172.32.0.1" to false, "192.168.0.9" to true, "100.64.0.1" to true,
                             "100.128.0.1" to false, "8.8.8.8" to false, "box.ts.net" to true, "kino.example" to false, "fd12::1" to true,
                             "fdwerbung.example" to false, "10.example.com" to false, "192.168.1.1.example" to false))
        gleich("privat: $h", soll, Adresse.privat(h))
}

/**
 * Ohne erreichbaren Server: Nach wenigen Sekunden steht fest, dass es nicht
 * geht, und warum. Ein Anschluss mit voller Warteschlange nimmt keine
 * Verbindung an und weist auch keine zurück — wie ein Router, der Pakete
 * verwirft (so stand ein Besitzer vor einem Ladekreis ohne Ende).
 */
private fun ohneServerTests() {
    class Loch : AutoCloseable {
        private val schlange = java.net.ServerSocket(0, 1, java.net.InetAddress.getByName("127.0.0.1"))
        private val voll = (1..4).map {
            java.nio.channels.SocketChannel.open().apply {
                configureBlocking(false)
                connect(java.net.InetSocketAddress("127.0.0.1", schlange.localPort))
            }
        }
        val adresse = "http://127.0.0.1:${schlange.localPort}"
        override fun close() { voll.forEach { it.close() }; schlange.close() }
    }
    /** Nimmt an und schweigt ([bytes] null) oder legt gleich auf. */
    class Stumm(private val auflegen: Boolean) : AutoCloseable {
        private val s = java.net.ServerSocket(0, 50, java.net.InetAddress.getByName("127.0.0.1"))
        private val offen = java.util.Collections.synchronizedList(mutableListOf<java.net.Socket>())
        val port = s.localPort
        init {
            Thread { try { while (true) s.accept().let { if (auflegen) it.close() else offen.add(it) } } catch (e: java.io.IOException) { } }
                .apply { isDaemon = true }.start()
        }
        override fun close() { s.close(); offen.forEach { it.close() } }
    }
    fun frei(): String = java.net.ServerSocket(0, 1, java.net.InetAddress.getByName("127.0.0.1"))
        .use { "http://127.0.0.1:${it.localPort}" }
    fun liste(heim: String, aussen: String?): Serverliste {
        val l = Serverliste(MemorySchluesselablage())
        val e = l.merken(heim)
        l.kennungVomServer(e.id, "k-echt")
        if (aussen != null) l.aussenVomServer(e.id, aussen)
        l.token = "TOK"
        return l
    }
    fun start(l: Serverliste): Pair<SessionController, Long> {
        val c = SessionController(l)
        val t0 = System.nanoTime()
        c.start()
        return c to (System.nanoTime() - t0) / 1_000_000
    }
    fun gruende(c: SessionController) = (c.stage as? Stage.ChoosingServer)?.versucht?.map { it.grund }
    val K = Versuch.Grund.KEINE_ANTWORT

    Loch().use { a -> Loch().use { b ->
        val (c, ms) = start(liste(a.adresse, b.adresse))
        pruefe("ohne Server: beide Wege verworfen in höchstens 4,5 s ($ms ms)", ms < 4_500)
        gleich("ohne Server: beide Gründe", listOf(K, K), gruende(c))
        pruefe("ohne Server: die Seite nennt den Server", (c.stage as? Stage.ChoosingServer)?.unerreichbar != null)
    } }
    Loch().use { a ->
        val (c, ms) = start(liste(a.adresse, null))
        pruefe("ohne Server: nur zu Hause, verworfen ($ms ms)", ms < 4_500)
        gleich("ohne Server: ein Grund", listOf(K), gruende(c))
        pruefe("ohne Server: Token bleibt", c.aktiverServer?.let { s -> c.serverliste?.angemeldet(s.id) } == true)
    }
    run {
        val (c, ms) = start(liste(frei(), frei()))
        pruefe("ohne Server: abgelehnt, sofort ($ms ms)", ms < 1_500)
        gleich("ohne Server: abgelehnt", listOf(Versuch.Grund.ABGELEHNT, Versuch.Grund.ABGELEHNT), gruende(c))
    }
    run {
        val (c, ms) = start(liste("http://gibt-es-nicht.invalid:8097", null))
        pruefe("ohne Server: Name unbekannt ($ms ms)", ms < 12_500)
        gleich("ohne Server: Name", listOf(Versuch.Grund.NAME_UNBEKANNT), gruende(c))
    }
    // Der Vermittler steht, der Server zu Hause nicht: Die Leitung geht auf
    // und gleich wieder zu, mitten im Handschlag. Kein Zertifikatsfehler.
    Stumm(auflegen = true).use { v ->
        val (c, ms) = start(liste("https://127.0.0.1:${v.port}", null))
        pruefe("ohne Server: Vermittler legt auf ($ms ms)", ms < 4_500)
        gleich("ohne Server: Vermittler, kein Zertifikat", listOf(K), gruende(c))
    }
    Stumm(auflegen = false).use { v ->
        val (c, ms) = start(liste("http://127.0.0.1:${v.port}", null))
        pruefe("ohne Server: schweigt, endet trotzdem ($ms ms)", ms < 13_000)
        gleich("ohne Server: schweigt", listOf(K), gruende(c))
    }
    // Antwortet erst nach sieben Sekunden: Beim Start steht vorher die Seite
    // ohne Server da, im Hintergrund klappt es dann doch.
    val lahm = com.sun.net.httpserver.HttpServer.create(java.net.InetSocketAddress("127.0.0.1", 0), 0)
    lahm.createContext("/api/v1/") { ex ->
        when (ex.requestURI.path) {
            "/api/v1/hello" -> { Thread.sleep(7_000); fakeAntwort(ex, 200, """{"server":"Lumen","version":"1","setUp":true,"ffmpeg":true}""") }
            "/api/v1/me" -> fakeAntwort(ex, 200, ME_JSON)
            else -> fakeAntwort(ex, 404, "{}")
        }
    }
    lahm.executor = java.util.concurrent.Executors.newCachedThreadPool { r -> Thread(r).apply { isDaemon = true } }
    lahm.start()
    try {
        val l = Serverliste(MemorySchluesselablage())
        val e = l.merken("http://127.0.0.1:${lahm.address.port}"); l.token = "TOK"
        val (c, ms) = start(l)
        pruefe("langsam: nach sechs Sekunden die Seite ($ms ms)", ms < 6_500 && gruende(c) == listOf(K))
        c.verbinden(e.id, geduldig = true)
        pruefe("langsam: mit Geduld drin", c.stage is Stage.SignedIn)
    } finally { lahm.stop(0) }

    // Zu Hause verworfen, von aussen da: in gut zwei Sekunden drin.
    val fern = HeimFake("k-echt")
    try {
        Loch().use { a ->
            val (c, ms) = start(liste(a.adresse, fern.adresse))
            pruefe("unterwegs: schnell drin ($ms ms)", ms < 3_000)
            pruefe("unterwegs: angemeldet, von aussen", c.stage is Stage.SignedIn && c.ueberAussen)
        }
        // Zu Hause schweigt etwas (ein fremdes Gerät): ebenso.
        Stumm(auflegen = false).use { v ->
            val (c, ms) = start(liste("http://127.0.0.1:${v.port}", fern.adresse))
            pruefe("unterwegs: zu Hause schweigt ($ms ms)", ms < 4_000 && c.ueberAussen)
        }
        // Zu Hause antwortet sofort: Von aussen fragt niemand.
        val nah = HeimFake("k-echt")
        try {
            fern.gesehen.clear()
            val (c, ms) = start(liste(nah.adresse, fern.adresse))
            pruefe("zu Hause: sofort ($ms ms)", ms < 1_500 && c.stage is Stage.SignedIn && !c.ueberAussen)
            gleich("zu Hause: von aussen keine Anfrage", 0, fern.gesehen.size)
        } finally { nah.stop() }
    } finally { fern.stop() }

    // Der Server verschwindet und kommt wieder: still wieder verbunden.
    val s1 = HeimFake("k-echt")
    val port = s1.port
    val (c, _) = start(liste(s1.adresse, null))
    pruefe("wieder da: erst angemeldet", c.stage is Stage.SignedIn)
    pruefe("wieder da: solange er da ist, wahr", c.wiederDa())
    pruefe("nimmt ab: da", c.client.nimmtAb())
    Loch().use { l -> val t = System.nanoTime(); pruefe("nimmt ab: verworfen, rasch", !ApiClient(l.adresse).nimmtAb() && (System.nanoTime() - t) / 1_000_000 < 3_200) }
    s1.stop()
    pruefe("wieder da: weg", !c.wiederDa())
    pruefe("wieder da: die Ansicht bleibt", c.stage is Stage.SignedIn)
    val s2 = HeimFake("k-echt", port = port)
    try {
        pruefe("wieder da: zurück", c.wiederDa())
        pruefe("wieder da: mit Token", c.client.isSignedIn)
    } finally { s2.stop() }
}

/**
 * Ein kleiner Server unter der Adresse zu Hause (http, 127.0.0.1): mit
 * Kennung, Beweis ([kenntToken]: kennt er den Prüfwert von TOK?; [beweis]
 * false: alter Server, 404) und /me, das jedes Token annimmt — gezählt wird,
 * was mit Token ankam.
 */
private class HeimFake(val kennung: String, val kenntToken: Boolean = true, val beweis: Boolean = true,
                       port: Int = 0) {
    /** Das Token, das der Server kennt — nach einer Anmeldung das neue. */
    @Volatile private var token = "TOK"
    val gesehen: MutableList<String> = java.util.Collections.synchronizedList(mutableListOf<String>())
    val server: com.sun.net.httpserver.HttpServer =
        com.sun.net.httpserver.HttpServer.create(java.net.InetSocketAddress("127.0.0.1", port), 0)
    init {
        server.createContext("/api/v1/") { ex ->
            val pfad = ex.requestURI.path
            val auth = ex.requestHeaders.getFirst("Authorization")
            gesehen.add("$pfad ${auth ?: "-"}")
            when (pfad) {
                "/api/v1/hello" -> fakeAntwort(ex, 200,
                    """{"server":"Lumen","produkt":"Bobcine","version":"1","setUp":true,"ffmpeg":true,"kennung":"$kennung"}""")
                "/api/v1/hello/beweis" -> if (beweis) fakeBeweis(ex, if (kenntToken) token else null, kennung)
                                          else fakeAntwort(ex, 404, "404 page not found")
                "/api/v1/me" -> if (auth != null) fakeAntwort(ex, 200, ME_JSON)
                                else fakeAntwort(ex, 401, """{"error":"nein"}""")
                "/api/v1/me/media-key" -> fakeAntwort(ex, 200, """{"key":"MK","gueltigSek":21600}""")
                "/api/v1/me/device" -> fakeAntwort(ex, 200, "{}")
                "/api/v1/profiles" -> fakeAntwort(ex, 200, """[{"id":"acc_1","name":"Alex","lockKind":"pin"}]""")
                "/api/v1/unlock" -> { token = "TOK-NEU"; fakeAntwort(ex, 200, """{"token":"$token","account":{"id":"acc_1","name":"Alex"}}""") }
                else -> fakeAntwort(ex, 404, """{"error":"nicht gefunden"}""")
            }
        }
        server.start()
    }
    val port: Int get() = server.address.port
    val adresse: String get() = "http://127.0.0.1:$port"
    fun tokenGesehen() = gesehen.any { !it.endsWith(" -") }
    fun beweise() = gesehen.count { it.startsWith("/api/v1/hello/beweis ") }
    fun stop() = server.stop(0)
}

/**
 * Der Beweis unter der Adresse zu Hause (Aussenweg.heimPflicht): einmal
 * gelernt, dann verlangt. Ein Fälscher mit der kopierten Kennung unter
 * derselben Adresse (ein fremdes WLAN) bekommt kein Token; ein Server, bei
 * dem der Beweis nie klappt (Docker-Bridge), bleibt wie bisher.
 */
private fun heimBeweisTests() {
    /** Eine Liste mit einem Server unter [adresse], Kennung k-echt, Token TOK. */
    fun liste(adresse: String): Serverliste {
        val l = Serverliste(MemorySchluesselablage())
        val e = l.merken(adresse)
        l.kennungVomServer(e.id, "k-echt")
        l.token = "TOK"
        return l
    }

    // Alte Liste ohne das Feld: nicht markiert; gespeichert bleibt es.
    run {
        val ablage = MemorySchluesselablage(mapOf(Serverliste.LISTE to
            """{"server":[{"id":"s1","name":"NAS","adresse":"http://nas:8097","kennung":"k"}]}"""))
        val l = Serverliste(ablage)
        pruefe("Heimbeweis: alte Liste unmarkiert", l.finde("s1")?.heimBeweis == false)
        l.heimBewiesen("s1")
        pruefe("Heimbeweis: gespeichert", Serverliste(ablage).finde("s1")?.heimBeweis == true)
        l.kennungVomServer("s1", "k")
        pruefe("Heimbeweis: gleiche Kennung lässt ihn", l.finde("s1")?.heimBeweis == true)
        l.kennungVomServer("s1", "k-neu")
        pruefe("Heimbeweis: neue Kennung setzt ihn zurück", l.finde("s1")?.heimBeweis == false)
        val s = GespeicherterServer("x", "NAS", "http://nas:8097", kennung = "k")
        pruefe("prüfbar: http", Aussenweg.heimPruefbar(s))
        pruefe("nicht prüfbar: https", !Aussenweg.heimPruefbar(s.copy(adresse = "https://nas.local:8920")))
        pruefe("nicht prüfbar: festgenagelt", !Aussenweg.heimPruefbar(s.copy(fingerabdruck = "ab".repeat(32))))
        pruefe("nicht prüfbar: ohne Kennung", !Aussenweg.heimPruefbar(s.copy(kennung = null)))
        pruefe("Pflicht erst markiert", !Aussenweg.heimPflicht(s) && Aussenweg.heimPflicht(s.copy(heimBeweis = true)))
    }

    // (c) Der echte Server: beim ersten Verbinden markiert, und es geht.
    val echt = HeimFake("k-echt")
    val port = echt.port
    val store = liste(echt.adresse)
    val c = SessionController(store)
    try {
        c.start()
        pruefe("echt: angemeldet (${c.stage})", c.stage is Stage.SignedIn)
        pruefe("echt: markiert", store.aktiv?.heimBeweis == true)
        val beweisAt = echt.gesehen.indexOfFirst { it.startsWith("/api/v1/hello/beweis ") }
        val ersteMitToken = echt.gesehen.indexOfFirst { !it.endsWith(" -") }
        pruefe("echt: Beweis vor dem ersten Token: ${echt.gesehen}", beweisAt >= 0 && ersteMitToken > beweisAt)
        pruefe("echt: nichts zurückgehalten", c.client.zurueckhaltenFuer == null)

        // (d) Ein Netzwechsel verlangt den Beweis neu.
        val vorher = echt.beweise()
        c.netzGewechselt()
        gleich("Netzwechsel: neuer Beweis", vorher + 1, echt.beweise())
        pruefe("Netzwechsel: weiter angemeldet", c.stage is Stage.SignedIn)
        pruefe("Netzwechsel: freigegeben", c.client.zurueckhaltenFuer == null)
    } finally {
        echt.stop()
    }

    // Frisch angemeldet, noch nie neu gestartet, und dann ins fremde WLAN.
    run {
        val daheim = HeimFake("k-echt")
        val p = daheim.port
        val l = Serverliste(MemorySchluesselablage())
        val s = SessionController(l)
        try {
            s.useServer(daheim.adresse)
            s.unlock(ProfileCard.from(Json.parse("""{"id":"acc_1","name":"Alex","lockKind":"pin"}""")), "1234", "Test")
            pruefe("frisch angemeldet: ${s.stage}", s.stage is Stage.SignedIn)
            pruefe("frisch angemeldet: der Beweis gilt sofort", l.aktiv?.heimBeweis == true)
        } finally {
            daheim.stop()
        }
        val fremd = HeimFake("k-echt", kenntToken = false, port = p)
        try {
            SessionController(l).start()
            pruefe("frisch angemeldet, fremdes WLAN: kein Token: ${fremd.gesehen}", fremd.gesehen.isNotEmpty() && !fremd.tokenGesehen())
        } finally {
            fremd.stop()
        }
    }

    // (a) Ein fremdes WLAN: dieselbe Adresse, die kopierte Kennung, aber
    // der Beweis gelingt nicht — kein Token, auch nicht nebenher.
    val faelscher = HeimFake("k-echt", kenntToken = false, port = port)
    try {
        c.netzWechselBeginnt()
        pruefe("Fälscher: zurückgehalten", c.client.zurueckhaltenFuer != null)
        var gehalten = false
        try { c.client.me() } catch (e: BobcineException.Unreachable) { gehalten = true }
        pruefe("Fälscher: Anfrage nebenher scheitert ohne zu senden", gehalten && faelscher.gesehen.isEmpty())
        c.netzGewechselt()
        pruefe("Fälscher: nicht mehr angemeldet (${c.stage})", c.stage !is Stage.SignedIn)
        gleich("Fälscher: Meldung", Texte.t(Tx.HEIM_NICHT_BEWIESEN), (c.stage as? Stage.ChoosingServer)?.message)
        pruefe("Fälscher: kein Token: ${faelscher.gesehen}", !faelscher.tokenGesehen())
        pruefe("Fälscher: Beweis verlangt", faelscher.beweise() > 0)
        gleich("Fälscher: Token bleibt gespeichert", "TOK", store.token)
        pruefe("Fälscher: Markierung bleibt", store.aktiv?.heimBeweis == true)

        // Neu starten, neu wählen, die Adresse neu eintippen: nie ein Token.
        val c2 = SessionController(store)
        c2.start()
        pruefe("Fälscher, Neustart: nicht angemeldet", c2.stage !is Stage.SignedIn)
        c2.verbinden(store.aktiv!!.id)
        pruefe("Fälscher, verbinden: nicht angemeldet", c2.stage !is Stage.SignedIn)
        c2.useServer(faelscher.adresse)
        pruefe("Fälscher, Adresse eingetippt: nicht angemeldet", c2.stage !is Stage.SignedIn)
        gleich("Fälscher, Adresse eingetippt: Meldung", Texte.t(Tx.HEIM_NICHT_BEWIESEN), (c2.stage as? Stage.NeedsServer)?.message)
        pruefe("Fälscher, Neustart: kein Token: ${faelscher.gesehen}", !faelscher.tokenGesehen())

        // Entfernen meldet nicht beim Fälscher ab.
        val l3 = liste(faelscher.adresse)
        l3.heimBewiesen(l3.aktiv!!.id)
        val c3 = SessionController(l3)
        c3.serverEntfernen(l3.aktiv!!.id)
        pruefe("Fälscher, entfernen: kein Token: ${faelscher.gesehen}", !faelscher.tokenGesehen())
    } finally {
        faelscher.stop()
    }

    // Zurück zu Hause: wieder bewiesen und angemeldet.
    val wieder = HeimFake("k-echt", port = port)
    try {
        val c4 = SessionController(store)
        c4.start()
        pruefe("wieder zu Hause: angemeldet (${c4.stage})", c4.stage is Stage.SignedIn)
    } finally {
        wieder.stop()
    }

    // (b) Docker-Bridge: Der Beweis klappt nie (der Server sieht das
    // Gateway und antwortet mit der Attrappe), oder ein alter Server ohne
    // Beweis. Nie markiert, angemeldet wie bisher — auch nach Netzwechseln.
    for ((name, fake) in listOf("Bridge" to HeimFake("k-echt", kenntToken = false),
                                "alter Server" to HeimFake("k-echt", beweis = false))) {
        try {
            val l = liste(fake.adresse)
            val cb = SessionController(l)
            cb.start()
            pruefe("$name: angemeldet wie bisher (${cb.stage})", cb.stage is Stage.SignedIn)
            pruefe("$name: nicht markiert", l.aktiv?.heimBeweis == false)
            cb.netzWechselBeginnt()
            pruefe("$name: nichts zurückgehalten", cb.client.zurueckhaltenFuer == null)
            cb.netzGewechselt()
            pruefe("$name: nach dem Netzwechsel angemeldet", cb.stage is Stage.SignedIn)
            pruefe("$name: weiter nicht markiert", l.aktiv?.heimBeweis == false)
        } finally {
            fake.stop()
        }
    }

    // Ein anderer Bobcine-Server zu Hause (andere Kennung, neu aufgesetzt):
    // kein Token, Profilwahl; nach dem Anmelden gilt seine Kennung, und
    // die Markierung des früheren nicht mehr. (Dieser hier kann den Beweis
    // nicht — sonst verdiente er sie sich mit dem Anmelden gleich selbst.)
    val neu = HeimFake("k-neu", beweis = false)
    try {
        val l = liste(neu.adresse)
        l.heimBewiesen(l.aktiv!!.id)
        val cn = SessionController(l)
        cn.start()
        pruefe("anderer Server: Profilwahl (${cn.stage})", cn.stage is Stage.ChoosingProfile)
        pruefe("anderer Server: kein Token: ${neu.gesehen}", !neu.tokenGesehen())
        gleich("anderer Server: Kennung bleibt", "k-echt", l.aktiv?.kennung)
        cn.unlock(ProfileCard.from(Json.parse("""{"id":"acc_1","name":"Alex","lockKind":"pin"}""")), "1234", "Test")
        pruefe("anderer Server: angemeldet (${cn.stage})", cn.stage is Stage.SignedIn)
        gleich("anderer Server: seine Kennung", "k-neu", l.aktiv?.kennung)
        pruefe("anderer Server: Markierung zurückgesetzt", l.aktiv?.heimBeweis == false)
    } finally {
        neu.stop()
    }
}

// ---------------------------------------------------------------- v0.1.71

/** Wünsche bündeln (WunschGruppen.kt): derselbe Titel eine Zeile, Folgen als Bereiche. */
private fun wunschGruppenTests() {
    fun w(id: String, felder: String) = Wish.from(Json.parse("""{"id":"$id",$felder}"""))
    val liste = buildList {
        for (f in 4..24) add(w("k$f", """"title":"Küstenlinie","year":2021,"art":"series","tmdbId":"9","staffel":1,"folge":$f,"by":"Nina""""))
        add(w("k2", """"title":"Küstenlinie – Staffel 2","year":2021,"art":"series","tmdbId":"9","staffel":2,"by":"Kim","state":"working""""))
        add(w("a", """"title":" Nordlicht ","year":2023,"by":"Nina","state":"done","itemId":"it_1""""))
        add(w("b", """"title":"NORDLICHT","year":2023,"by":"Kim","state":"done""""))
        add(w("c", """"title":"Nordlicht","year":1999,"by":"Kim","poster":"/api/v1/wishes/poster/w185/x.jpg""""))
        add(w("m", """"title":"Dune","year":2021,"art":"movie","tmdbId":438631,"by":"Admin","mine":true"""))
        add(w("d", """"title":"Arrival","art":"movie","tmdbId":"1","dabei":true"""))
    }
    val (meine, andere) = WunschGruppen.teilen(liste)
    gleich("Wünsche: meine und angeschlossene", listOf("Dune", "Arrival"), meine.map { it.titel })
    gleich("Wünsche: Zahl unter „Ich“", 2, WunschGruppen.eigeneOffene(liste))
    gleich("Wünsche: Offenes vor Erledigtem", listOf("Küstenlinie", "Nordlicht", "Nordlicht"), andere.map { it.titel })
    val k = andere.first()
    gleich("Wünsche: 22 Einträge, eine Zeile", 22, k.wuensche.size)
    gleich("Wünsche: Bereich", "S1: 4–24 · S2", k.umfang)
    gleich("Wünsche: Folgen gezählt", 21, k.folgen)
    gleich("Wünsche: Zeile einer Serie ohne Jahr", "S1: 4–24 · S2 · 21 Folgen", k.zeile("Serie"))
    gleich("Wünsche: Jahr in der Zeile, nicht im Titel", "Dune" to "2021 · Film", meine[0].titel to meine[0].zeile("Film"))
    gleich("Wünsche: Zeile ohne Jahr", "Film", meine[1].zeile("Film"))
    gleich("Wünsche: Zeile ohne Art", "1999", andere[1].zeile(""))
    gleich("Wünsche: gemischter Stand", "21 offen · 1 in Arbeit", k.standText)
    gleich("Wünsche: kein gemeinsamer Stand", null, k.stand)
    gleich("Wünsche: Namen einmal", listOf("Nina", "Kim"), k.namen)
    pruefe("Wünsche: fremde nicht löschbar", k.loeschbar.isEmpty())
    gleich("Wünsche: eigener löschbar", listOf("m"), meine[0].loeschbar.map { it.id })
    gleich("Wünsche: Jahr trennt", 1999, andere[1].jahr)
    gleich("Wünsche: ohne Kennung nach Name und Jahr", listOf("a", "b"), andere[2].wuensche.map { it.id })
    gleich("Wünsche: erfüllt führt zum Titel", "it_1", andere[2].itemId)
    gleich("Wünsche: Kennung als Zahl", "movie:438631", meine[0].schluessel)
    gleich("Wünsche: ganzer Titel ohne Umfang", "", meine[0].umfang)
    gleich("Bereiche: leer", "", WunschGruppen.bereiche(emptyList()))
    gleich("Bereiche: gemischt", "1, 3–5, 9", WunschGruppen.bereiche(listOf(9, 3, 1, 4, 5, 4)))
    gleich("Zusatz „S01E04“ fällt weg", "Stick",
        WunschGruppen.titelVon(w("x", """"title":"Stick – S01E04","staffel":1,"folge":4""")))
    gleich("Zusatz bleibt ohne Staffel", "Akte X – Staffel 1", WunschGruppen.titelVon(w("x", """"title":"Akte X – Staffel 1"""")))
    gleich("Zu ändern: nur, was anders ist", 21, KleineVerwaltung.zuAendern(k, "working").size)
}

/** Der Suchverlauf (Suchverlauf.kt): nur auf dem Gerät, je Server und Profil. */
private fun suchverlaufTests() {
    var v = emptyList<String>()
    for (i in 1..12) v = Suchverlauf.dazu(v, "Suche $i")
    gleich("Verlauf: höchstens zehn", 10, v.size)
    gleich("Verlauf: das Neueste zuerst", "Suche 12", v.first())
    v = Suchverlauf.dazu(v, "  suche   5 ")
    gleich("Verlauf: keine Doppel, nach vorn", listOf("suche 5", "Suche 12"), v.take(2))
    gleich("Verlauf: Doppel zählen nicht mit", 10, v.size)
    gleich("Verlauf: Leeres ändert nichts", v, Suchverlauf.dazu(v, "   "))
    gleich("Verlauf: eine weg", 9, Suchverlauf.ohne(v, "Suche 12").size)

    val ablage = MemorySchluesselablage()
    val liste = Serverliste(ablage)
    val a = liste.merken("http://nas:8097")
    val b = liste.merken("http://zwei:8097")
    liste.suchverlaufSetzen(a.id, "ich", listOf("Dune", "Sagt \"Hallo\""))
    liste.suchverlaufSetzen(a.id, "kind", listOf("Biene"))
    liste.suchverlaufSetzen(b.id, "ich", listOf("Arrival"))
    gleich("Verlauf: je Profil", listOf("Dune", "Sagt \"Hallo\""), liste.suchverlauf(a.id, "ich"))
    gleich("Verlauf: Kinderprofil eigen", listOf("Biene"), liste.suchverlauf(a.id, "kind"))
    gleich("Verlauf: je Server", listOf("Arrival"), liste.suchverlauf(b.id, "ich"))
    liste.suchverlaufSetzen(a.id, "ich", emptyList())
    gleich("Verlauf: gelöscht", emptyList<String>(), liste.suchverlauf(a.id, "ich"))
    liste.entfernen(a.id)
    pruefe("Verlauf: mit dem Server weg", ablage.schluessel().none { a.id in it })
    liste.suchverlaufSetzen(a.id, "ich", listOf("spät"))
    pruefe("Verlauf: nicht für einen entfernten Server", ablage.schluessel().none { a.id in it })
    gleich("Verlauf: Unlesbares ist leer", emptyMap<String, List<String>>(), Suchverlauf.ausText("{kaputt"))

    // Abmelden löscht den Verlauf und das Profil für die Downloads ohne Netz.
    val c = liste.merken("http://127.0.0.1:9")
    liste.token = "t"
    liste.offlineKontoMerken(c.id, "ich")
    gleich("Ohne Netz: das zuletzt angemeldete Profil", "ich", liste.offlineKonto(c.id))
    liste.token = null
    gleich("Ohne Netz: abgemeldet keines", null, liste.offlineKonto(c.id))

    val rows = { k: String, ids: List<String> -> HomeRow(k, k, false, ids.map { Item.from(Json.parse("""{"id":"$it","title":"$it","kind":"movie"}""")) }) }
    gleich("Empfohlen: für dich, dann top, dann neu, ohne Doppel", listOf("a", "b", "c"),
        Suchempfehlung.aus(listOf(rows("new", listOf("c", "a")), rows("fuerdich", listOf("a", "b")))).map { it.id })
    gleich("Empfohlen: begrenzt", 1, Suchempfehlung.aus(listOf(rows("top", listOf("a", "b"))), 1).size)
}

/** Die kleine Verwaltung (KleineVerwaltung.kt). */
private fun kleineVerwaltungTests() {
    val konto = { j: String -> Account.from(Json.parse("""{"id":"a","name":"A",$j}""")) }
    val besitzer = konto(""""isOwner":true""")
    val mit = konto(""""isAdmin":true""")
    val voll = konto(""""isAdmin":true,"vollzugriff":true""")
    pruefe("Verwaltung: Besitzer am Telefon", KleineVerwaltung.zeigen("phone", besitzer))
    pruefe("Verwaltung: nicht am Tablet", !KleineVerwaltung.zeigen("tablet", besitzer))
    pruefe("Verwaltung: nicht am Fernseher", !KleineVerwaltung.zeigen("tv", besitzer))
    pruefe("Verwaltung: nicht für andere", !KleineVerwaltung.zeigen("phone", konto(""""isAdmin":false""")))
    pruefe("Update: Mitverwalter nicht", !KleineVerwaltung.darfAktualisieren(mit))
    pruefe("Update: Vollzugriff schon", KleineVerwaltung.darfAktualisieren(voll) && KleineVerwaltung.darfAktualisieren(besitzer))

    val u = { j: String -> UpdateStand.from(Json.parse(j)) }
    gleich("Weg: selbst", UpdateStand.Weg.SELBST, u("""{"installiert":"0.1.70"}""").weg)
    gleich("Weg: Container", UpdateStand.Weg.CONTAINER, u("""{"container":true,"aktualisierer":true}""").weg)
    gleich("Weg: Container ohne Aktualisierer", UpdateStand.Weg.KEINER, u("""{"container":true}""").weg)
    gleich("Weg: Synology-Paket", UpdateStand.Weg.KEINER, u("""{"paket":"synology"}""").weg)
    val vorher = u("""{"protokoll":[{"at":"2026-12-01T00:00:00Z","ergebnis":"fehler","notiz":"alt"}]}""")
    gleich("Update: alter Fehler zählt nicht", null, vorher.gescheitertSeit(vorher))
    gleich("Update: neuer Fehler zählt", "neu",
        u("""{"protokoll":[{"at":"2026-12-02T00:00:00Z","ergebnis":"fehler","notiz":"neu"}]}""").gescheitertSeit(vorher))
    gleich("Update: läuft noch", null,
        u("""{"laeuft":true,"protokoll":[{"at":"2026-12-02T00:00:00Z","ergebnis":"fehler"}]}""").gescheitertSeit(vorher))

    val b = VerwaltungsBibliothek.from(Json.parse(
        """{"id":"l","name":"Filme","scanning":true,"stand":{"fertig":5,"gesamt":20},"scannedAt":"2026-12-01T10:00:00Z"}"""))
    gleich("Durchlauf: Anteil", 0.25f, b.anteil)
    gleich("Durchlauf: ohne Gesamtzahl kein Anteil", null, b.copy(gesamt = 0).anteil)
    gleich("Letzte Prüfung: die neueste", 5L, KleineVerwaltung.letztePruefung(listOf(b.copy(zuletzt = 5), b.copy(zuletzt = 3), b.copy(zuletzt = null))))
    gleich("Zeit: Jahr 1 heisst nie", null, KleineVerwaltung.zeit("0001-01-01T00:00:00Z"))

    val h = { st: Int, code: String? -> KleineVerwaltung.hindernis(BobcineException.Server("x", st, code)) }
    gleich("Hindernis: gesperrt", KleineVerwaltung.Hindernis.GESPERRT, h(423, "verwaltung_gesperrt"))
    gleich("Hindernis: nicht hier", KleineVerwaltung.Hindernis.NICHT_HIER, h(403, "verwaltung_nur_desktop"))
    gleich("Hindernis: ohne Schutz", KleineVerwaltung.Hindernis.PROFIL_OHNE_SCHUTZ, h(403, "profil_sperre_fehlt"))
    gleich("Hindernis: nicht erlaubt", KleineVerwaltung.Hindernis.NICHT_ERLAUBT, h(404, null))
    gleich("Protokoll als Text", "1970-01-01T00:00:00Z  WARN  scan  Ordner fehlt",
        KleineVerwaltung.alsText(listOf(Protokollzeile(0, "warn", "scan", "Ordner fehlt"))))
}

// ------------------------------------------------------------------ Labor

/**
 * Von unterwegs, gegen einen echten Server mit selbst ausgestelltem Zertifikat:
 * `tools/simulator/fern_labor.py <bobcine> <daten> -- java … TestsKt --labor`.
 * Wie EchterServerTests auf Apple.
 */
private fun laborTests() {
    val u = System.getenv()
    val heim = u.getValue("BOBCINE_LABOR_HEIM")
    fun labor(weg: String) = java.net.URI(u.getValue("BOBCINE_LABOR_BEFEHLE") + weg).toURL().readText()

    // Zu Hause anmelden, dann ist die Adresse dort nicht mehr da.
    fun unterwegs(aussen: String): Pair<SessionController, Serverliste> {
        val ablage = MemorySchluesselablage()
        val l = Serverliste(ablage)
        val s = SessionController(l)
        s.useServer(heim)
        val karte = (s.stage as Stage.ChoosingProfile).profiles.first { it.name == "Admin" }
        s.unlock(karte, "lumen-sim-2026")
        pruefe("Labor: zu Hause angemeldet", s.stage is Stage.SignedIn)
        val id = l.aktiv!!.id
        l.verbindungVomServer(id, Verbindungsangaben(l.aktiv!!.kennung, listOf(aussen)))
        ablage.schreiben(Serverliste.LISTE, ablage.lesen(Serverliste.LISTE)!!.replace(heim, "http://192.0.2.7:8097"))
        val fort = Serverliste(ablage)
        gleich("Labor: unterwegs", listOf("http://192.0.2.7:8097", aussen), listOf(fort.aktiv!!.adresse) + Aussenweg.alle(fort.aktiv!!))
        return SessionController(fort) to fort
    }

    // Wie die App: ein Versuch, und danach geduldig weiter, während die Seite steht.
    fun hinein(s: SessionController, l: Serverliste, runden: Int): Long {
        val beginn = System.nanoTime()
        s.start()
        println("  nach dem ersten Versuch: ${s.stage::class.simpleName} (${(System.nanoTime() - beginn) / 1_000_000} ms)")
        repeat(runden) { if (s.stage !is Stage.SignedIn) { Thread.sleep(2_000); s.verbinden(l.aktiv!!.id, geduldig = true); println("  noch einmal: ${s.stage}".take(600)) } }
        return (System.nanoTime() - beginn) / 1_000_000
    }

    val name = u.getValue("BOBCINE_LABOR_IP")
    val sechs = u["BOBCINE_LABOR_SECHS"].orEmpty()
    if (sechs.isNotEmpty()) {
        labor("/ueber-sechs")
        val (s, l) = unterwegs("https://$sechs:8193")
        val ms = hinein(s, l, 1)
        println("[labor] nur IPv6: ${s.stage::class.simpleName} nach $ms ms")
        pruefe("Labor: hinein über einen Namen, der nur zu IPv6 führt", s.stage is Stage.SignedIn)
    }
    labor("/ueber-zaeh")
    unterwegs("https://$name:8193").let { (s, l) ->
        println("[labor] flink: ${s.also { hinein(it, l, 0) }.stage::class.simpleName}")
        pruefe("Labor: hinein, wenn er flink ist", s.stage is Stage.SignedIn)
    }
    val (s, l) = unterwegs("https://$name:8193")
    labor("/zaeh/0/0/6")
    val ms = hinein(s, l, 4)
    println("[labor] sechs Sekunden je Antwort: ${s.stage::class.simpleName} nach $ms ms")
    pruefe("Labor: hinein, auch wenn jede Antwort sechs Sekunden braucht", s.stage is Stage.SignedIn)
    labor("/zaeh/0/0")
    labor("/ohne-leitung")
}
