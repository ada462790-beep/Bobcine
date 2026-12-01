// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren
//
// Veröffentlicht unter der GNU Affero General Public License v3.0.
// Der vollständige Text steht in der Datei LICENSE.
// SPDX-License-Identifier: AGPL-3.0-only

import org.bobcine.core.*

/**
 * Gemeinsam schauen: Modelle und der Abgleich mit dem Stand des Servers.
 * Gibt die Zahl der Behauptungen und die Fehlschläge zurück (Tests.kt
 * zählt sie mit).
 */
fun zusammenTests(): Pair<Int, List<String>> {
    var n = 0
    val f = mutableListOf<String>()
    fun pruefe(was: String, ok: Boolean) { n++; if (!ok) f.add(was) }

    val a = ZusammenAntwort.from(Json.parse("""{"sitzung":"s1","itemId":"i1","ticket":"t1","code":"482913",
        "bisMs":1700000900000,"stand":{"positionMs":60000,"pausiert":false,"zeitMs":1700000000000,"von":"Mara"},
        "jetztMs":1700000000500}"""))
    pruefe("Antwort gelesen", a.sitzung == "s1" && a.itemId == "i1" && a.ticket == "t1" && a.code == "482913")
    pruefe("Stand gelesen", a.stand == ZusammenStand(60000, false, 1700000000000, "Mara"))
    pruefe("grosse Zeitstempel bleiben genau", a.jetztMs == 1700000000500)
    pruefe("Teilnehmer", ZusammenTeilnehmer.from(Json.parse("""{"name":"Alex","gastgeber":true,"ich":false}""")) ==
        ZusammenTeilnehmer("Alex", true, false))
    pruefe("Code zum Anzeigen", ZusammenSitzung.codeAnzeige("482913") == "482 913")

    val t0 = 1_000_000L
    val laeuft = ZusammenStand(60_000, false, t0, null)
    // Läuft seit 3 s laut Server: Soll 63 s. Uhr des Geräts 500 ms nach.
    pruefe("Soll läuft weiter", ZusammenSitzung.sollMs(laeuft, 500, t0 + 2_500) == 63_000L)
    pruefe("Soll pausiert steht", ZusammenSitzung.sollMs(laeuft.copy(pausiert = true), 0, t0 + 9_000) == 60_000L)
    // Innerhalb einer Sekunde: nichts tun.
    var x = ZusammenSitzung.abgleich(laeuft, 0, 60_700, spielt = true, bereit = true, nachSprung = false, jetzt = t0)
    pruefe("kleine Abweichung bleibt", x.nichts)
    // Mehr als eine Sekunde daneben: springen.
    x = ZusammenSitzung.abgleich(laeuft, 0, 58_000, spielt = true, bereit = true, nachSprung = false, jetzt = t0)
    pruefe("Drift: springen", x.springenMs == 60_000L && x.spielen == null)
    // Kurz nach einem Sprung: grössere Toleranz, kein Springen im Kreis.
    x = ZusammenSitzung.abgleich(laeuft, 0, 58_000, spielt = true, bereit = true, nachSprung = true, jetzt = t0)
    pruefe("nach Sprung: Toleranz", x.nichts)
    x = ZusammenSitzung.abgleich(laeuft, 0, 50_000, spielt = true, bereit = true, nachSprung = true, jetzt = t0)
    pruefe("nach Sprung: weit daneben springt doch", x.springenMs == 60_000L)
    // Pausiert beim Server, hier läuft es: anhalten.
    x = ZusammenSitzung.abgleich(laeuft.copy(pausiert = true), 0, 60_000, spielt = true, bereit = true, nachSprung = false, jetzt = t0)
    pruefe("anhalten", x.spielen == false && x.springenMs == null)
    // Läuft beim Server, hier pausiert: abspielen und springen.
    x = ZusammenSitzung.abgleich(laeuft, 0, 10_000, spielt = false, bereit = true, nachSprung = false, jetzt = t0 + 1_000)
    pruefe("abspielen und springen", x.spielen == true && x.springenMs == 61_000L)
    // Der Player lädt noch: Pause gilt trotzdem, die Stelle danach.
    x = ZusammenSitzung.abgleich(laeuft.copy(pausiert = true), 0, 10_000, spielt = true, bereit = false, nachSprung = false, jetzt = t0)
    pruefe("Pause auch beim Laden", x.spielen == false && x.springenMs == null)
    // Pausiert und an der falschen Stelle: auch dann springen.
    x = ZusammenSitzung.abgleich(laeuft.copy(pausiert = true), 0, 20_000, spielt = false, bereit = true, nachSprung = false, jetzt = t0)
    pruefe("pausiert springen", x.springenMs == 60_000L && x.spielen == null)
    // Die Sitzung wechselt zur nächsten Folge.
    val w = ZusammenSitzung.titelLesen(Json.parse("""{"art":"titel","itemId":"f2",
        "stand":{"positionMs":5000,"pausiert":true,"zeitMs":1700000000000,"von":"Mara"},"jetztMs":1700000000100}"""))
    pruefe("titel gelesen", w == ("f2" to ZusammenStand(5000, true, 1700000000000, "Mara")))
    pruefe("titel ohne Stand beginnt vorn",
        ZusammenSitzung.titelLesen(Json.parse("""{"art":"titel","itemId":"f3","jetztMs":9}""")) == ("f3" to ZusammenStand(0, false, 9, null)))
    pruefe("titel ohne Kennung zählt nicht", ZusammenSitzung.titelLesen(Json.parse("""{"art":"titel"}""")) == null)
    return n to f
}
