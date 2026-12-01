// Bobine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobine-Autoren
//
// Veröffentlicht unter der GNU Affero General Public License v3.0.
// Der vollständige Text steht in der Datei LICENSE.
// SPDX-License-Identifier: AGPL-3.0-only

import org.bobine.core.*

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
    var x = ZusammenSitzung.abgleich(laeuft, 0, 60_700, spielt = true, nurDrift = true, jetzt = t0)
    pruefe("kleine Abweichung bleibt", x.nichts)
    // Mehr als eine Sekunde daneben: springen.
    x = ZusammenSitzung.abgleich(laeuft, 0, 58_000, spielt = true, nurDrift = true, jetzt = t0)
    pruefe("Drift: springen", x.springenMs == 60_000L && x.spielen == null)
    // Pausiert beim Server, hier läuft es: anhalten.
    x = ZusammenSitzung.abgleich(laeuft.copy(pausiert = true), 0, 60_000, spielt = true, nurDrift = false, jetzt = t0)
    pruefe("anhalten", x.spielen == false && x.springenMs == null)
    // Läuft beim Server, hier pausiert: abspielen (und springen, wenn nötig).
    x = ZusammenSitzung.abgleich(laeuft, 0, 10_000, spielt = false, nurDrift = false, jetzt = t0 + 1_000)
    pruefe("abspielen und springen", x.spielen == true && x.springenMs == 61_000L)
    // Beim regelmässigen Blick wird ein angehaltener Player nicht angefasst.
    x = ZusammenSitzung.abgleich(laeuft, 0, 10_000, spielt = false, nurDrift = true, jetzt = t0)
    pruefe("Drift fasst Pause nicht an", x.nichts)
    return n to f
}
