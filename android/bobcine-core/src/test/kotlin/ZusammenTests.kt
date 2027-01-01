// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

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

    // Die Uhr: Verspätete Nachrichten (volle Leitung) ändern nichts.
    val u = Uhrversatz()
    pruefe("Uhr: erster Wert", u.neu(500) == 500L)
    pruefe("Uhr: zwei Sekunden verspätet", u.neu(-1_500) == 500L)
    pruefe("Uhr: eine schnellere Nachricht gilt", u.neu(540) == 540L)
    repeat(12) { u.neu(100) }
    pruefe("Uhr: Altes verfällt", u.neu(90) == 100L)

    netzwechsel(::pruefe)
    return n to f
}

/**
 * Nach einem Netzwechsel ist die Verbindung tot, ohne dass es jemand sagt:
 * Der Server schweigt. Die Sitzung merkt es an der ausbleibenden Antwort,
 * übersteht Fehler unterwegs und kommt mit einem neuen Ticket zurück. Sagt
 * der Server „404", ist sie vorbei.
 */
private fun netzwechsel(pruefe: (String, Boolean) -> Unit) {
    val verbindungen = java.util.concurrent.LinkedBlockingQueue<String>()
    val tickets = java.util.concurrent.atomic.AtomicInteger()
    val vorbei = java.util.concurrent.atomic.AtomicBoolean()
    val offen = java.util.Collections.synchronizedList(mutableListOf<java.net.Socket>())
    val tuer = java.net.ServerSocket(0, 50, java.net.InetAddress.getLoopbackAddress())
    fun bedienen(s: java.net.Socket) {
        val ein = s.getInputStream().bufferedReader(Charsets.ISO_8859_1)
        val raus = s.getOutputStream()
        val erste = ein.readLine() ?: return
        val koepfe = HashMap<String, String>()
        while (true) { val l = ein.readLine() ?: return; if (l.isEmpty()) break; koepfe[l.substringBefore(':').lowercase()] = l.substringAfter(':').trim() }
        if ("/zusammen/ticket" in erste) {
            val nr = tickets.incrementAndGet()
            val (status, text) = when {
                vorbei.get() -> "404 Not Found" to """{"error":"vorbei","code":"zusammen_vorbei"}"""
                nr == 1 -> "502 Bad Gateway" to """{"error":"Zu Hause antwortet gerade niemand."}"""
                else -> "200 OK" to """{"ticket":"neu$nr","jetztMs":1}"""
            }
            raus.write("HTTP/1.1 $status\r\nContent-Type: application/json\r\nContent-Length: ${text.toByteArray().size}\r\nConnection: close\r\n\r\n$text".toByteArray())
            s.close()
            return
        }
        val zu = java.util.Base64.getEncoder().encodeToString(java.security.MessageDigest.getInstance("SHA-1")
            .digest((koepfe["sec-websocket-key"] + "258EAFA5-E914-47DA-95CA-C5AB0DC85B11").toByteArray()))
        raus.write("HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Accept: $zu\r\n\r\n".toByteArray())
        // Ein Stand, und dann nie wieder etwas — die Leitung bleibt offen.
        val stand = """{"art":"stand","itemId":"${if ("erst" in erste) "i1" else "i2"}","stand":{"positionMs":1000,"pausiert":false,"zeitMs":1},"jetztMs":1}""".toByteArray()
        raus.write(byteArrayOf(0x81.toByte(), stand.size.toByte()) + stand)
        raus.flush()
        verbindungen.add(erste.substringAfter("ticket=").substringBefore(' '))
    }
    Thread { while (true) { val s = try { tuer.accept() } catch (e: java.io.IOException) { return@Thread }; offen.add(s); Thread { try { bedienen(s) } catch (e: java.io.IOException) {} }.apply { isDaemon = true }.start() } }
        .apply { isDaemon = true }.start()
    val sitzung = ZusammenSitzung(ApiClient("http://127.0.0.1:${tuer.localPort}", "tok"),
        ZusammenAntwort("s1", "i1", "erst", null, 0, null, System.currentTimeMillis()), gastgeber = false) {}
    try {
        pruefe("Netzwechsel: verbunden", verbindungen.poll(5, java.util.concurrent.TimeUnit.SECONDS) == "erst")
        while (sitzung.stand == null) Thread.sleep(20)
        val t0 = System.nanoTime()
        sitzung.verbindungPruefen() // wie SessionController.netzWechselBeginnt
        val wieder = verbindungen.poll(40, java.util.concurrent.TimeUnit.SECONDS)
        val sek = (System.nanoTime() - t0) / 1e9
        pruefe("Netzwechsel: mit neuem Ticket zurück, trotz 502 ($wieder nach $sek s)", wieder == "neu2" && sek in 14.0..26.0 && !sitzung.beendet)
        // Die anderen sind inzwischen bei der nächsten Folge.
        while (sitzung.wechselZiel == null && !sitzung.beendet && System.nanoTime() - t0 < 60e9) Thread.sleep(20)
        pruefe("Netzwechsel: die Folge, die inzwischen läuft, kommt mit", sitzung.wechselZiel == "i2" && sitzung.itemId == "i2")
        // Auch eine Pause, auf die keine Antwort kommt, verrät die tote Leitung.
        vorbei.set(true)
        sitzung.lokalGespielt(false, 5_000)
        pruefe("Netzwechsel: die eigene Pause gilt hier sofort", sitzung.stand?.pausiert == true)
        pruefe("am Ende: zurück, wenn die anderen weiter vorn sind", sitzung.zurueckVomEnde(150_000))
        pruefe("am Ende: sonst bleibt es dabei", !sitzung.zurueckVomEnde(5_500))
        val bis = System.nanoTime() + 40_000_000_000
        while (!sitzung.beendet && System.nanoTime() < bis) Thread.sleep(100)
        pruefe("Netzwechsel: der Server sagt, dass sie vorbei ist", sitzung.endeGrund == "vorbei")
    } finally {
        sitzung.verlassen()
        tuer.close()
        offen.toList().forEach { it.close() }
    }
}
