// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package org.bobcine.core

/**
 * Jemand tippt eine Adresse, oft nur einen Namen: herausfinden, unter
 * welchem Schema und Anschluss dort Bobcine steht ([Adresse.kandidaten]) —
 * und ob das Gerät ihm trauen kann, bevor PIN oder Passwort dorthin gehen.
 */
object Serversuche {
    data class Fund(val adresse: String, val fingerabdruck: String?)

    /**
     * Dort steht Bobcine, aber mit einem Zertifikat, das dieses Gerät nicht
     * kennt. Ohne Anmeldung gibt es keinen Beweis, und ein „trotzdem
     * verbinden" gibt es nicht: Wer dazwischen sitzt, läse die PIN mit.
     */
    class NurMitAnmeldung(val adresse: String, val kennung: String?) :
        RuntimeException(Texte.t(Tx.SERVER_NOCH_UNBEKANNT))

    private class Antwort(val hello: Hello, val gesehen: Pinnen.Gesehen)

    /**
     * [gemerkt]: der Fingerabdruck, den die App zu einer Adresse schon kennt.
     * [genau]: nur diese eine https-Adresse, aus einem Link — nichts daneben,
     * und kein http. Blockiert, höchstens ein paar Sekunden.
     */
    fun finden(eingabe: String, fingerabdruck: String? = null, genau: Boolean = false,
               imEigenenNetz: (String) -> Boolean = Adresse::loestPrivatAuf,
               gemerkt: (String) -> String? = { null }): Fund {
        val getippt = Pinnen.saubern(fingerabdruck)
        var stellen = Adresse.kandidaten(eingabe)
        if (genau) stellen = listOfNotNull(Aussenweg.saubern(eingabe)?.takeIf { it.startsWith("https://") })
        if (stellen.isEmpty()) throw BobcineException.Server(Texte.t(Tx.ADRESSE_UNGUELTIG), 0)
        val host = Adresse.host(stellen.first())
        var eigenesNetz = Adresse.zuHause(host)
        if (!eigenesNetz) {
            // Ein Name, der ins eigene Netz zeigt (ein eigener Namensdienst
            // zu Hause), ist zu Hause — auch wenn er nach Internet aussieht.
            val f = Frist.starten { imEigenenNetz(host) }
            Frist.fertigBis(f, System.nanoTime() + NAME_MS * 1_000_000L)
            if (f.isDone && Frist.ergebnis(f)) {
                eigenesNetz = true
                if (!eingabe.contains("://")) stellen = stellen.sortedBy { if (it.startsWith("http://")) 0 else 1 }
            }
        }
        val client = ApiClient("")
        val beginn = System.nanoTime()
        fun um(ms: Int) = beginn + ms * 1_000_000L
        val gesamt = if (genau) LINK_FRIST + 1_000 else GESAMT_MS
        val laeufe = LinkedHashMap<String, java.util.concurrent.Future<Antwort>>()
        fun starten(a: String) { laeufe.getOrPut(a) { Frist.starten { client.helloAnsehen(a, if (genau) LINK_FRIST else Aussenweg.HALLO_FRIST).let { (h, g) -> Antwort(h, g) } } } }
        fun antwort(a: String): Antwort? = laeufe[a]?.takeIf { it.isDone }?.let { try { Frist.ergebnis(it) } catch (e: BobcineException) { null } }
        // Im Internet geht über http keine Anmeldung: Diese Stelle fragt die
        // App nur, um zu erfahren, was der Server dazu sagt. Wer zu einem
        // solchen Namen selbst https:// schrieb, bekommt nie http — auch
        // nicht, wenn der Namensdienst eines fremden WLANs behauptet, er
        // liege im eigenen Netz.
        val nurHttps = genau || eingabe.trim().startsWith("https://", ignoreCase = true) && !Adresse.zuHause(host)
        fun gilt(a: String) = a.startsWith("https://") || !nurHttps && (eigenesNetz || Adresse.privat(host))

        starten(stellen.first())
        Frist.fertigBis(laeufe.getValue(stellen.first()), um(VORSPRUNG_MS))
        var beste: String? = stellen.first().takeIf { gilt(it) && antwort(it) != null }
        if (beste == null) {
            stellen.forEach { starten(it) }
            var da = 0L
            while (System.nanoTime() < um(gesamt)) {
                val jetzt = stellen.firstOrNull { gilt(it) && antwort(it) != null }
                if (jetzt != null && da == 0L) da = System.nanoTime()
                beste = jetzt
                // Eine bessere Stelle bekommt noch einen Augenblick.
                val besserOffen = jetzt != null && stellen.takeWhile { it != jetzt }.any { laeufe.getValue(it).isDone.not() }
                if (jetzt != null && (!besserOffen || System.nanoTime() - da > GEDULD_MS * 1_000_000L)) break
                val offen = laeufe.values.firstOrNull { !it.isDone } ?: break
                Frist.fertigBis(offen, minOf(um(gesamt), System.nanoTime() + 25_000_000L))
            }
        }
        if (beste == null) {
            val fehler = stellen.associateWith { a ->
                try { Frist.ergebnis(laeufe.getValue(a)); null } catch (e: BobcineException) { e }
            }
            // Was der Server selbst sagt, hilft mehr als „nicht erreichbar".
            throw fehler.values.firstOrNull { it is BobcineException.Server }
                ?: (if (fehler.any { it.value == null }) BobcineException.NurVerschluesselt(Texte.t(Tx.NUR_VERSCHLUESSELT), null) else null)
                ?: fehler[stellen.first()] ?: BobcineException.Unreachable(java.net.SocketTimeoutException())
        }
        val g = antwort(beste)!!.gesehen
        if (!beste.startsWith("https://") || (g.vertraut && getippt == null)) return Fund(beste, null)
        val soll = getippt ?: gemerkt(beste)?.let { Pinnen.saubern(it) }
        val ist = g.fingerabdruck
        return when {
            soll == null -> throw NurMitAnmeldung(beste, antwort(beste)!!.hello.kennung)
            ist != null && Pinnen.gleichLang(soll, ist) -> Fund(beste, soll)
            else -> throw BobcineException.Zertifikat(Texte.t(Tx.ZERTIFIKAT_ANDERS))
        }
    }

    /**
     * Ein Link gilt genau einer Adresse: Antwortet dort niemand, kommt noch ein
     * Anlauf, statt beim ersten Aussetzer aufzugeben. Nur dann — ein falsches
     * Zertifikat oder ein anderer Server bleibt ein Nein.
     */
    fun <T> beharrlich(geduldMs: Long = LINK_GEDULD, pauseMs: Long = 1_500, versuch: () -> T): T {
        val beginn = System.nanoTime()
        while (true) {
            try {
                return versuch()
            } catch (e: BobcineException.Unreachable) {
                if (System.nanoTime() - beginn > geduldMs * 1_000_000L) throw e
                Thread.sleep(pauseMs)
            }
        }
    }

    /**
     * Die Frist für die eine Adresse aus einem Link. Es ist das erste Mal:
     * Name und Zertifikat sind noch nirgends gemerkt, das Mobilnetz wacht erst
     * auf, das NAS vielleicht auch.
     */
    const val LINK_FRIST = 10_000
    /** So lange beginnt bei einem Link noch ein neuer Anlauf. */
    const val LINK_GEDULD = 15_000L
    private const val NAME_MS = 2_000
    private const val VORSPRUNG_MS = 300
    private const val GEDULD_MS = 600
    private const val GESAMT_MS = 4_500
}

/**
 * Der Link aus der Verwaltung, „Neues Gerät" oder eine Einladung:
 * `bobcine://verbinden?adresse=https…&zertifikat=…&kennung=…&einladung=…`. Ein
 * Link kann von jeder App kommen — angenommen wird nur, was streng passt, und
 * gefragt wird immer.
 *
 * [einladung] ist der Code, mit dem danach das Profil entsteht. [kennung] ist
 * leer bei einer Einladung für den Browser (`https://…/?einladung=…`): Dort
 * bürgt das anerkannte Zertifikat.
 */
data class Verbindungslink(val adresse: String, val zertifikat: String?, val kennung: String, val einladung: String? = null) {
    val name: String get() = adresse.substringAfter("://")

    companion object {
        fun aus(adresse: String?, zertifikat: String?, kennung: String?, einladung: String? = null): Verbindungslink? {
            if ((adresse?.length ?: 0) > 300 || (zertifikat?.length ?: 0) > 128) return null
            val a = Aussenweg.saubern(adresse)?.takeIf { it.startsWith("https://") } ?: return null
            val k = kennung?.trim()?.lowercase()?.takeIf { it.length in 8..64 && it.all { c -> c in "0123456789abcdef" } } ?: return null
            // Ein unbrauchbarer Fingerabdruck ist kein fehlender.
            val z = if (zertifikat.isNullOrBlank()) null else Pinnen.saubern(zertifikat) ?: return null
            val e = if (einladung.isNullOrBlank()) null else Einladung.codeAusLink(einladung) ?: return null
            return Verbindungslink(a, z, k, e)
        }

        /** Ein ganzer Link, wie ihn das System oder jemand aus einer Nachricht bringt. */
        fun ausLink(link: String?): Verbindungslink? {
            if (link == null || link.length > 900) return null
            val felder = felder(link, "bobcine://verbinden") ?: return null
            return aus(felder["adresse"], felder["zertifikat"], felder["kennung"], felder["einladung"])
        }

        /**
         * Der Link in einer ganzen Nachricht, samt dem, was Messenger darum
         * herum setzen (Datum, Name, Sternchen). Stehen mehrere darin, gilt der
         * letzte: Das ist die neuste Einladung. Null: keiner, der passt.
         */
        fun ausText(text: String?): Verbindungslink? {
            if (text == null || text.length > TEXT_HOECHSTENS) return null
            STELLE.findAll(text).toList().asReversed().forEach { m ->
                val roh = m.value.trimEnd(*SATZZEICHEN)
                (if (roh.startsWith("https", true)) ausBrowserlink(roh) else ausLink(roh))?.let { return it }
            }
            return null
        }

        /** Da steht ein Link von Bobcine, nur ist er nicht ganz. */
        fun angefangen(text: String): Boolean = text.contains("bobcine://", ignoreCase = true)

        /** `https://name/?einladung=CODE`: nur mit einem Zertifikat, das das Gerät anerkennt. */
        private fun ausBrowserlink(link: String): Verbindungslink? {
            if (link.length > 900) return null
            val anfang = link.substringBefore('?')
            val a = Aussenweg.saubern(anfang)?.takeIf { it.startsWith("https://") } ?: return null
            val code = Einladung.codeAusLink(felder(link, anfang)?.get("einladung")) ?: return null
            return Verbindungslink(a, null, "", code)
        }

        /** Die Felder hinter dem Fragezeichen. Null: falscher Anfang, unlesbar, oder eines steht zweimal da. */
        private fun felder(link: String, anfang: String): Map<String, String>? {
            val kopf = link.substringBefore('?').trimEnd('/')
            if (!kopf.equals(anfang.trimEnd('/'), ignoreCase = true) || '?' !in link) return null
            val aus = HashMap<String, String>()
            for (teil in link.substringAfter('?').substringBefore('#').split('&')) {
                if (teil.isEmpty()) continue
                val wert = try {
                    java.net.URLDecoder.decode(teil.substringAfter('=', "").replace("+", "%2B"), "UTF-8")
                } catch (e: IllegalArgumentException) { return null }
                if (aus.put(teil.substringBefore('='), wert) != null) return null
            }
            return aus
        }

        private const val TEXT_HOECHSTENS = 20_000
        private val STELLE = Regex("(?:bobcine://verbinden/?\\?|https://[^\\s<>\"]+[?&]einladung=)[^\\s<>\"„“”«»]+", RegexOption.IGNORE_CASE)
        private val SATZZEICHEN = charArrayOf('.', ',', ';', ':', '!', '?', ')', ']', '}', '*', '_', '~', '\'', '’')
    }
}
