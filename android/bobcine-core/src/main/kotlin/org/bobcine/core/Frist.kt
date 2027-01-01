// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package org.bobcine.core

import java.net.SocketTimeoutException
import java.util.concurrent.ExecutionException
import java.util.concurrent.Executors
import java.util.concurrent.Future
import java.util.concurrent.TimeUnit
import java.util.concurrent.TimeoutException

/**
 * Etwas Blockierendes mit einer Frist, die wirklich gilt. Die Fristen einer
 * Verbindung reichen dafür nicht: Das Auflösen eines Namens kennt gar keine,
 * und die fürs Verbinden gilt je Adresse hinter dem Namen von Neuem. Was zu
 * spät kommt, läuft in seinem Faden zu Ende, und niemand wartet darauf.
 */
internal object Frist {
    private val faeden = Executors.newCachedThreadPool { r ->
        Thread(r, "bobcine-weg").apply { isDaemon = true }
    }

    fun <T> starten(block: () -> T): Future<T> = faeden.submit(block)

    /** Ist das bis [bis] ([System.nanoTime]) fertig? Auch ein Fehler gilt als fertig. */
    fun fertigBis(f: Future<*>, bis: Long): Boolean {
        if (f.isDone) return true
        try {
            f.get((bis - System.nanoTime()).coerceAtLeast(0), TimeUnit.NANOSECONDS)
        } catch (e: TimeoutException) {
            return false
        } catch (e: ExecutionException) {
            // fertig, mit einem Fehler — den holt [ergebnis]
        }
        return true
    }

    /** Das Ergebnis, oder der Fehler von dort; noch nicht fertig heisst: keine Antwort. */
    fun <T> ergebnis(f: Future<T>): T {
        if (!f.isDone) throw BobcineException.Unreachable(SocketTimeoutException("Frist"))  // sprache: fest
        try {
            return f.get()
        } catch (e: ExecutionException) {
            throw e.cause ?: e
        }
    }
}

/**
 * Ein Weg zum Server, der nicht ging — für die Seite „Dein Server ist nicht
 * erreichbar": welche Adresse, und was dort geschah.
 */
data class Versuch(val aussen: Boolean, val adresse: String, val grund: Grund) {
    enum class Grund { KEINE_ANTWORT, ABGELEHNT, NAME_UNBEKANNT, KEIN_NETZ, ANDERES_GERAET, ZERTIFIKAT, AUS, FEHLER }

    /** Der Grund als Satzteil in der Sprache der App. */
    val text: String
        get() = Texte.t(when (grund) {
            Grund.KEINE_ANTWORT -> Tx.VERSUCH_KEINE_ANTWORT
            Grund.ABGELEHNT -> Tx.VERSUCH_ABGELEHNT
            Grund.NAME_UNBEKANNT -> Tx.VERSUCH_NAME_UNBEKANNT
            Grund.KEIN_NETZ -> Tx.VERSUCH_KEIN_NETZ
            Grund.ANDERES_GERAET -> Tx.VERSUCH_ANDERES_GERAET
            Grund.ZERTIFIKAT -> Tx.VERSUCH_ZERTIFIKAT
            Grund.AUS -> Tx.VERSUCH_AUS
            Grund.FEHLER -> Tx.VERSUCH_FEHLER
        })

    companion object {
        /** Hat das Gerät überhaupt ein Netz? Die App sagt es — aus einem
         *  gescheiterten Verbinden liest es sich auf Android nicht heraus. */
        @Volatile var netzDa: () -> Boolean = { true }

        fun aus(aussen: Boolean, adresse: String, e: Throwable): Versuch {
            val kette = generateSequence(e) { it.cause }.toList()
            val grund = when {
                e is BobcineException.Zertifikat -> Grund.ZERTIFIKAT
                (e as? BobcineException.Server)?.code == "fernzugriff_aus" -> Grund.AUS
                e is BobcineException.AussenAbgelehnt || e is BobcineException.HeimNichtBewiesen ||
                    e is BobcineException.Mismatch || e is JsonException -> Grund.ANDERES_GERAET
                e is BobcineException.Unreachable && !netzDa() -> Grund.KEIN_NETZ
                kette.any { it is java.net.UnknownHostException } -> Grund.NAME_UNBEKANNT
                // Flugmodus, kein WLAN: „Network is unreachable", „No route to host".
                kette.any { it is java.net.NoRouteToHostException ||
                            it.message?.contains("ENETUNREACH") == true ||
                            it.message?.contains("unreachable", ignoreCase = true) == true &&
                                it is java.net.SocketException } -> Grund.KEIN_NETZ
                kette.any { it is SocketTimeoutException } -> Grund.KEINE_ANTWORT
                kette.any { it is java.net.ConnectException } ->
                    if (kette.any { it.message?.contains("ETIMEDOUT") == true }) Grund.KEINE_ANTWORT else Grund.ABGELEHNT
                e is BobcineException.Unreachable -> Grund.KEINE_ANTWORT
                else -> Grund.FEHLER
            }
            return Versuch(aussen, adresse.removePrefix("http://").trimEnd('/'), grund)
        }
    }
}
