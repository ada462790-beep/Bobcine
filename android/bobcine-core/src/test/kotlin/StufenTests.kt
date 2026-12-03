// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

import com.sun.net.httpserver.HttpServer
import java.net.InetSocketAddress
import org.bobcine.core.*

/**
 * Bobcine Plus und Pro: Eine 402 des Servers wird zum neutralen Satz der
 * App (ohne Preis, ohne Link). Gibt die Zahl der Behauptungen und die
 * Fehlschläge zurück (Tests.kt zählt sie mit).
 */
fun stufenTests(): Pair<Int, List<String>> {
    var n = 0
    val f = mutableListOf<String>()
    fun pruefe(was: String, ok: Boolean) { n++; if (!ok) f.add(was) }

    pruefe("Pro-Satz", Bezahlstufe.meldung(402, "pro_noetig") == Tx.PRO_NOETIG.vorgabe)
    pruefe("Plus-Satz", Bezahlstufe.meldung(402, "plus_noetig") == Tx.PLUS_NOETIG.vorgabe)
    pruefe("andere Antworten bleiben", Bezahlstufe.meldung(403, "pro_noetig") == null && Bezahlstufe.meldung(402, "x") == null)
    pruefe("kein Kauf-Hinweis", listOf(Tx.PLUS_NOETIG, Tx.PRO_NOETIG).none {
        it.vorgabe.contains("bobcine.com") || it.vorgabe.contains("kaufen") || it.vorgabe.contains("Preis") })

    val server = HttpServer.create(InetSocketAddress("127.0.0.1", 0), 0)
    server.createContext("/") { ex ->
        val (status, body) = when (ex.requestURI.path) {
            "/api/v1/zusammen" -> 402 to """{"error":"Diese Funktion gehört zu Bobcine Pro. Der Besitzer kann sie in der Verwaltung freischalten.","code":"pro_noetig","stufe":"pro","funktion":"zusammen"}"""
            else -> 404 to """{"error":"nicht gefunden"}"""
        }
        val roh = body.toByteArray()
        ex.responseHeaders.add("Content-Type", "application/json")
        ex.sendResponseHeaders(status, roh.size.toLong())
        ex.responseBody.use { it.write(roh) }
    }
    server.start()
    try {
        val client = ApiClient("http://127.0.0.1:${server.address.port}", "TOKEN")
        try {
            client.zusammenAnlegen("i1", 0, false)
            pruefe("402 ohne Fehler", false)
        } catch (e: BobcineException.Server) {
            pruefe("402: Status und Code", e.status == 402 && e.code == "pro_noetig")
            pruefe("402: neutraler Satz der App", e.message == Texte.t(Tx.PRO_NOETIG))
            pruefe("402: als Stufe erkannt", Bezahlstufe.istStufe(e))
        }
    } finally {
        server.stop(0)
    }
    return n to f
}
