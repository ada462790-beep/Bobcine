// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package org.bobcine.core

import java.io.BufferedInputStream
import java.io.ByteArrayOutputStream
import java.io.IOException
import java.io.InputStream
import java.io.OutputStream
import java.net.InetSocketAddress
import java.net.Socket
import java.net.SocketTimeoutException
import java.net.URI
import java.security.MessageDigest
import java.security.SecureRandom
import java.util.Base64
import javax.net.ssl.HttpsURLConnection
import javax.net.ssl.SSLSocket
import javax.net.ssl.SSLSocketFactory
import kotlin.math.abs

/*
 * Gemeinsam schauen (Server: api/zusammen.go).
 *
 * Wer schaut, legt eine Sitzung an und bekommt einen Code aus sechs
 * Ziffern; andere treten mit dem Code bei — wenn ihr Profil den Titel
 * sehen darf. Danach geht alles über einen WebSocket: Abspielen, Pause und
 * Sprünge an alle, die letzte Aktion beim Server gilt. Der Server stempelt
 * jeden Stand mit seiner Uhr; daraus rechnet jedes Gerät, wo der Film
 * jetzt sein müsste. Pause und Abspielen gleicht es immer an, die Stelle
 * mit einem stillen Sprung, wenn sie mehr als eine Sekunde daneben liegt
 * ([ZusammenSitzung.abgleich]).
 *
 * Die Sitzung überdauert den nächsten Titel: Startet hier die nächste
 * Folge, meldet [ZusammenSitzung.titelWechseln] sie an alle. Kommt der
 * Wechsel von einem anderen Gerät, steht der neue Titel in
 * [ZusammenSitzung.wechselZiel], und die App öffnet ihn. Wer ihn nicht
 * sehen darf, bekommt vom Server „ende" mit dem Grund „kein_zugriff".
 *
 * Hier steht, was Telefon und Fernseher gemeinsam brauchen: die Modelle,
 * ein kleiner WebSocket-Client (Android hat keinen, und eine Bibliothek
 * für ein paar Dutzend Bytes je Pause-Knopf wäre zu viel) und die Sitzung
 * samt Abgleich. Die Apps hängen nur ihren Player daran.
 */

/** Wo der Film steht. [zeitMs] ist die Uhr des Servers, zu der [positionMs] galt. */
data class ZusammenStand(
    val positionMs: Long,
    val pausiert: Boolean,
    val zeitMs: Long,
    val von: String?,
) {
    companion object {
        fun from(j: JsonValue): ZusammenStand = ZusammenStand(
            positionMs = j["positionMs"].long ?: 0,
            pausiert = j["pausiert"].bool ?: false,
            zeitMs = j["zeitMs"].long ?: 0,
            von = j["von"].text,
        )
    }
}

data class ZusammenTeilnehmer(
    val name: String,
    val gastgeber: Boolean,
    val ich: Boolean,
) {
    companion object {
        fun from(j: JsonValue): ZusammenTeilnehmer = ZusammenTeilnehmer(
            name = j["name"].text ?: "",
            gastgeber = j["gastgeber"].bool ?: false,
            ich = j["ich"].bool ?: false,
        )
    }
}

/** Die Antwort auf Anlegen und Beitreten. */
data class ZusammenAntwort(
    val sitzung: String,
    val itemId: String,
    val ticket: String,
    val code: String?,
    val bisMs: Long,
    val stand: ZusammenStand?,
    val jetztMs: Long,
) {
    companion object {
        fun from(j: JsonValue): ZusammenAntwort = ZusammenAntwort(
            sitzung = j.requiredText("sitzung"),
            itemId = j.requiredText("itemId"),
            ticket = j.requiredText("ticket"),
            code = j["code"].text,
            bisMs = j["bisMs"].long ?: 0,
            stand = j["stand"]?.let { ZusammenStand.from(it) },
            jetztMs = j["jetztMs"].long ?: System.currentTimeMillis(),
        )
    }
}

/** Was der Player tun soll, damit er beim Stand der Sitzung ist. */
data class ZusammenAbgleich(val springenMs: Long?, val spielen: Boolean?) {
    val nichts: Boolean get() = springenMs == null && spielen == null
}

/**
 * Eine laufende Sitzung dieses Geräts.
 *
 * [beiAenderung] kommt aus einem eigenen Faden — wer die Oberfläche
 * anfasst, wechselt selbst auf den Hauptfaden.
 */
class ZusammenSitzung(
    private val client: ApiClient,
    antwort: ZusammenAntwort,
    val gastgeber: Boolean,
    private val beiAenderung: (ZusammenSitzung) -> Unit,
) {
    val sitzung: String = antwort.sitzung
    /** Der Titel der Sitzung — wechselt mit der nächsten Folge. */
    @Volatile var itemId: String = antwort.itemId
        private set
    /** Ein Titel, zu dem ein anderes Gerät die Sitzung gebracht hat und den
     *  die App noch öffnen muss ([titelGeoeffnet]). */
    @Volatile var wechselZiel: String? = null
        private set

    @Volatile var stand: ZusammenStand? = antwort.stand
        private set
    @Volatile var code: String? = antwort.code
        private set
    @Volatile var bisMs: Long = antwort.bisMs
        private set
    @Volatile var teilnehmer: List<ZusammenTeilnehmer> = emptyList()
        private set
    /** Gesetzt, sobald die Sitzung vorbei ist: gastgeber, leerlauf, aus, verbindung … */
    @Volatile var endeGrund: String? = null
        private set

    private val uhr = Uhrversatz()
    /** Uhr des Servers minus eigene Uhr. */
    @Volatile private var versatzMs: Long = uhr.neu(antwort.jetztMs - System.currentTimeMillis())
    /** Bis dahin gilt nach einem Sprung eine grössere Toleranz — sonst
     *  spränge ein Gerät, das zum Laden etwas braucht, im Kreis. */
    @Volatile private var ruhigBis: Long = 0
    /** Ein Sprung, den der Abgleich selbst angestossen hat: Ziel und bis wann
     *  sein Echo vom Player erwartet wird. Nur dieses Echo geht nicht hinaus. */
    @Volatile private var eigenerSprungMs: Long = -1
    @Volatile private var eigenerSprungBis: Long = 0
    @Volatile private var verbindung: ZusammenVerbindung? = null
    @Volatile private var aus = false
    /** Seit wann eine Antwort des Servers aussteht (nanoTime in ms); 0: keine. */
    @Volatile private var wartetSeit: Long = 0

    /** Der eigene Wechsel zum nächsten Titel, solange der Server ihn nicht bestätigt hat. */
    @Volatile private var titelNachricht: String? = null

    init { laufende = this }

    private val faden = Thread({ laufen(antwort.ticket) }, "bobcine-zusammen").apply {
        isDaemon = true
        start()
    }

    val beendet: Boolean get() = endeGrund != null

    /** Ob der Code noch zum Beitreten taugt. */
    val codeGueltig: Boolean get() = code != null && bisMs > System.currentTimeMillis() + versatzMs

    /** Wo der Film laut Server jetzt steht. */
    fun sollMs(jetzt: Long = System.currentTimeMillis()): Long? {
        val st = stand ?: return null
        return sollMs(st, versatzMs, jetzt)
    }

    /**
     * Was der Player tun soll — bei jedem neuen Stand, wenn der Player
     * bereit wird, und regelmässig. Pause und Abspielen gleicht das immer
     * an (auch einen Stand, der kam, während der Player lud); die Stelle nur,
     * wenn der Player [bereit] ist.
     */
    fun abgleich(istMs: Long, spielt: Boolean, bereit: Boolean, jetzt: Long = System.currentTimeMillis()): ZusammenAbgleich {
        val st = stand ?: return ZusammenAbgleich(null, null)
        val a = abgleich(st, versatzMs, istMs, spielt, bereit, jetzt < ruhigBis, jetzt)
        a.springenMs?.let {
            ruhigBis = jetzt + RUHE_MS
            eigenerSprungMs = it
            eigenerSprungBis = jetzt + ECHO_MS
        }
        return a
    }

    /** Hier ist der Film zu Ende ([istMs]), die Sitzung steht aber weiter vorn. */
    fun zurueckVomEnde(istMs: Long, jetzt: Long = System.currentTimeMillis()): Boolean =
        sollMs(jetzt)?.let { it < istMs - DRIFT_MS } ?: false

    /**
     * Der Player hat angefangen oder aufgehört zu spielen. Stimmt das mit dem
     * Stand überein, war es der Abgleich selbst (oder es ist ohnehin so) —
     * sonst hat jemand hier gedrückt, und es geht an alle.
     */
    fun lokalGespielt(spielt: Boolean, positionMs: Long) {
        val st = stand
        if (st != null && st.pausiert == !spielt) return
        senden(if (spielt) "play" else "pause", positionMs)
    }

    /** Der Player ist gesprungen: Ausser dem Echo eines eigenen Abgleichs hat jemand hier gespult. */
    fun lokalGesprungen(positionMs: Long, jetzt: Long = System.currentTimeMillis()) {
        if (jetzt < eigenerSprungBis && abs(positionMs - eigenerSprungMs) < ECHO_TOLERANZ_MS) {
            eigenerSprungBis = 0
            return
        }
        ruhigBis = jetzt + RUHE_MS
        senden("seek", positionMs)
    }

    /**
     * Hier startet ein anderer Titel (die nächste Folge): Die Sitzung geht
     * mit. Der Server prüft, wer ihn sehen darf; die anderen öffnen ihn.
     */
    fun titelWechseln(neu: String, positionMs: Long, pausiert: Boolean) {
        val pos = maxOf(0L, positionMs)
        itemId = neu
        wechselZiel = null
        stand = ZusammenStand(pos, pausiert, System.currentTimeMillis() + versatzMs, null)
        val text = JsonWriter.obj("art" to "titel", "itemId" to neu, "positionMs" to pos, "pausiert" to pausiert)
        titelNachricht = text
        verbindung?.sendenStill(text)
    }

    /** Die App hat den Titel aus [wechselZiel] geöffnet. */
    fun titelGeoeffnet(id: String) {
        if (wechselZiel == id) wechselZiel = null
    }

    /** Einen frischen Code holen (nur der Gastgeber). */
    fun codeAnfordern() {
        verbindung?.sendenStill(JsonWriter.obj("art" to "code"))
    }

    /** Verlassen — für den Gastgeber heisst das: für alle beenden. */
    fun verlassen() {
        if (aus) return
        aus = true
        if (laufende === this) laufende = null
        verbindung?.sendenStill(JsonWriter.obj("art" to "ende"))
        verbindung?.schliessen()
        faden.interrupt() // wartet vielleicht gerade auf den nächsten Versuch
        if (endeGrund == null) endeGrund = "verlassen"
    }

    private fun senden(art: String, positionMs: Long) {
        val pos = maxOf(0L, positionMs)
        // Bis die Antwort des Servers da ist, gilt die eigene Aktion schon
        // hier — sonst holte der nächste Abgleich den alten Stand zurück.
        val pausiert = when (art) { "pause" -> true; "play" -> false; else -> stand?.pausiert ?: false }
        stand = ZusammenStand(pos, pausiert, System.currentTimeMillis() + versatzMs, null)
        verbindung?.let { antwortErwarten(); it.sendenStill(JsonWriter.obj("art" to art, "positionMs" to pos)) }
    }

    private fun antwortErwarten() { if (wartetSeit == 0L) wartetSeit = uhrMs() }

    /** Das Netz hat gewechselt: nachsehen, ob die Verbindung noch trägt. Das
     *  Gerät merkt es sonst lange nicht, und der Film liefe allein weiter. */
    fun verbindungPruefen() {
        verbindung?.let { antwortErwarten(); it.sendenStill(JsonWriter.obj("art" to "ping")) }
    }

    private fun laufen(erstesTicket: String) {
        var ticket: String? = erstesTicket
        var versuche = 0
        var wegSeit = 0L
        while (!aus && endeGrund == null) {
            val t = ticket ?: try {
                client.zusammenTicket(sitzung)
            } catch (e: BobcineException.Server) {
                // Nur der Server weiss, ob es die Sitzung noch gibt. Ein
                // Vermittler ohne Gegenstelle (502) heisst nicht „vorbei".
                if (e.status == 404 || e.status == 401) { beenden("vorbei"); return }
                null
            } catch (e: Exception) {
                null
            }
            ticket = null
            if (t != null) {
                try {
                    val v = client.zusammenZiel(t).let { (adresse, pruefer) -> ZusammenVerbindung.oeffnen(adresse, pruefer) }
                    wartetSeit = 0
                    verbindung = v
                    if (aus) { v.schliessen(); return }
                    versuche = 0
                    wegSeit = 0
                    lesen(v)
                } catch (e: IOException) {
                    // weiter unten: neu versuchen
                } catch (e: RuntimeException) {
                    // Kaputter Rahmen, unerwartete Antwort: wie ein Abriss behandeln,
                    // statt den Faden mitsamt App abstürzen zu lassen.
                } finally {
                    verbindung?.schliessen()
                    verbindung = null
                }
            }
            if (aus || endeGrund != null) return
            // Kurz weg (Netzwechsel): Auf den Gastgeber wartet der Server eine
            // Minute; ein Gast findet die Sitzung auch später noch.
            if (wegSeit == 0L) wegSeit = uhrMs()
            if (uhrMs() - wegSeit > ZURUECK_MS) { beenden("verbindung"); return }
            try { Thread.sleep(minOf(1000L * ++versuche, 5000L)) } catch (e: InterruptedException) { return }
        }
    }

    private fun lesen(v: ZusammenVerbindung) {
        var zuletzt = uhrMs()
        var frisch = true
        while (!aus) {
            val text = try {
                v.lesen()
            } catch (e: SocketTimeoutException) {
                // Länger nichts: ein Ping hält die Leitung offen. Kommt
                // darauf (oder auf eine Pause, einen Sprung) nichts, ist sie tot.
                val offen = wartetSeit
                if (offen != 0L && uhrMs() - offen > ANTWORT_MS) throw IOException("keine antwort") // sprache: fest
                if (offen == 0L && uhrMs() - zuletzt >= PING_MS) {
                    antwortErwarten()
                    v.senden(JsonWriter.obj("art" to "ping"))
                }
                continue
            } ?: return
            zuletzt = uhrMs()
            wartetSeit = 0
            val j = try { Json.parse(text) } catch (e: JsonException) { continue }
            j["jetztMs"].long?.let { versatzMs = uhr.neu(it - System.currentTimeMillis()) }
            when (j["art"].text) {
                "stand" -> {
                    val id = j["itemId"].text
                    val erster = frisch
                    frisch = false
                    if (id == null || id == itemId) {
                        titelNachricht = null
                        j["stand"]?.let { stand = ZusammenStand.from(it) }
                    } else if (erster) {
                        // Nach einem Abriss: Unser Wechsel kam nicht an — oder
                        // die Sitzung schaut inzwischen einen anderen Titel.
                        val meiner = titelNachricht
                        if (meiner != null) v.sendenStill(meiner)
                        else titelLesen(j)?.let { (neu, st) -> stand = st; itemId = neu; wechselZiel = neu }
                    }
                    // Sonst ein Stand des vorigen Titels: gilt nicht mehr.
                }
                "titel" -> {
                    val (neu, st) = titelLesen(j) ?: continue
                    titelNachricht = null
                    stand = st
                    if (neu != itemId) { itemId = neu; wechselZiel = neu }
                }
                "teilnehmer" -> teilnehmer = j["teilnehmer"].list.map { ZusammenTeilnehmer.from(it) }
                "code" -> { code = j["code"].text; bisMs = j["bisMs"].long ?: 0 }
                "ende" -> { beenden(j["grund"].text ?: "vorbei"); return }
                else -> continue
            }
            beiAenderung(this)
        }
    }

    private fun beenden(grund: String) {
        if (endeGrund != null) return
        if (laufende === this) laufende = null
        endeGrund = grund
        if (!aus) beiAenderung(this)
    }

    companion object {
        /** Die Sitzung dieses Geräts, falls eine läuft (Netzwechsel). */
        @Volatile internal var laufende: ZusammenSitzung? = null

        /** So lange darf es still sein, bevor ein Ping geht. */
        const val PING_MS = 25_000L
        /** So lange darf der Server auf Ping, Pause oder Sprung schweigen. Auf
         *  einer vollen Leitung kommt eine Antwort auch zehn Sekunden zu spät. */
        const val ANTWORT_MS = 15_000L
        /** So lange versucht ein Gerät, nach einem Abriss zurückzukommen. */
        const val ZURUECK_MS = 300_000L
        private fun uhrMs(): Long = System.nanoTime() / 1_000_000

        const val DRIFT_MS = 1000L
        /** Toleranz kurz nach einem Sprung (Hysterese). */
        const val DRIFT_NACH_SPRUNG_MS = 2500L
        const val RUHE_MS = 3000L
        const val ECHO_MS = 3000L
        const val ECHO_TOLERANZ_MS = 500L

        fun sollMs(st: ZusammenStand, versatzMs: Long, jetzt: Long): Long =
            st.positionMs + if (st.pausiert) 0 else maxOf(0L, jetzt + versatzMs - st.zeitMs)

        /** Der reine Abgleich, ohne Zustand — so lässt er sich prüfen. */
        fun abgleich(st: ZusammenStand, versatzMs: Long, istMs: Long, spielt: Boolean,
                     bereit: Boolean, nachSprung: Boolean, jetzt: Long): ZusammenAbgleich {
            val spielen = when {
                st.pausiert && spielt -> false
                !st.pausiert && !spielt -> true
                else -> null
            }
            if (!bereit) return ZusammenAbgleich(null, spielen)
            val soll = sollMs(st, versatzMs, jetzt)
            val grenze = if (nachSprung) DRIFT_NACH_SPRUNG_MS else DRIFT_MS
            val springen = if (abs(soll - istMs) > grenze) soll else null
            return ZusammenAbgleich(springen, spielen)
        }

        /** Eine Nachricht „titel": der neue Titel und sein Stand. */
        fun titelLesen(j: JsonValue): Pair<String, ZusammenStand>? {
            val id = j["itemId"].text?.takeIf { it.isNotBlank() } ?: return null
            val st = j["stand"]?.let { ZusammenStand.from(it) } ?: ZusammenStand(0, false, j["jetztMs"].long ?: 0, null)
            return id to st
        }

        /** „482913" → „482 913" zum Anzeigen. */
        fun codeAnzeige(code: String?): String =
            if (code != null && code.length == 6) code.substring(0, 3) + " " + code.substring(3) else code ?: ""
    }
}

/**
 * Der Unterschied der Uhren, geschätzt aus der Zeit in den Nachrichten des
 * Servers. Jede kommt mit der Verzögerung der Leitung an, und die schwankt:
 * Lädt der Film auf einer langsamen Leitung, sind es schnell ein, zwei
 * Sekunden. Verspätung macht den Wert nur kleiner — also gilt der grösste
 * der letzten paar. Sonst spränge der Film dort dauernd vor und zurück.
 */
class Uhrversatz {
    private val letzte = ArrayDeque<Long>()

    @Synchronized fun neu(ms: Long): Long {
        letzte.addLast(ms)
        if (letzte.size > ANZAHL) letzte.removeFirst()
        return letzte.max()
    }

    private companion object { const val ANZAHL = 12 }
}

/**
 * Ein kleiner WebSocket-Client nach RFC 6455: Textnachrichten, Ping, Pong,
 * Schliessen. Mit demselben festgenagelten Zertifikat wie [ApiClient].
 */
class ZusammenVerbindung private constructor(
    private val socket: Socket,
    private val ein: InputStream,
    private val raus: OutputStream,
) {
    private val zufall = SecureRandom()
    private val schreibSperre = Any()
    @Volatile private var zu = false

    /** Die nächste Textnachricht; null, wenn die Gegenseite schliesst. */
    fun lesen(): String? {
        val nachricht = ByteArrayOutputStream()
        while (true) {
            val b0 = ein.read()
            if (b0 < 0) return null
            try {
                val b1 = lesenByte()
                val fin = b0 and 0x80 != 0
                val op = b0 and 0x0F
                var laenge = (b1 and 0x7F).toLong()
                if (laenge == 126L) laenge = ((lesenByte() shl 8) or lesenByte()).toLong()
                else if (laenge == 127L) { laenge = 0; repeat(8) { laenge = (laenge shl 8) or lesenByte().toLong() } }
                // 64-Bit-Länge mit gesetztem obersten Bit wird negativ.
                if (laenge < 0 || laenge > GROESSTE) throw IOException("nachricht zu gross") // sprache: fest
                val maske = if (b1 and 0x80 != 0) ByteArray(4).also { voll(it) } else null
                val inhalt = ByteArray(laenge.toInt()).also { voll(it) }
                if (maske != null) for (i in inhalt.indices) inhalt[i] = (inhalt[i].toInt() xor maske[i % 4].toInt()).toByte()
                when (op) {
                    0x9 -> rahmen(0xA, inhalt)
                    0xA -> {}
                    0x8 -> { schliessen(); return null }
                    0x1, 0x0 -> {
                        nachricht.write(inhalt)
                        if (nachricht.size() > GROESSTE) throw IOException("nachricht zu gross") // sprache: fest
                        if (fin) return nachricht.toString(Charsets.UTF_8.name())
                    }
                    else -> {}
                }
            } catch (e: SocketTimeoutException) {
                // Mitten im Rahmen: Weiterlesen begänne an der falschen Stelle.
                throw IOException("rahmen abgerissen", e) // sprache: fest
            }
        }
    }

    fun senden(text: String) = rahmen(0x1, text.toByteArray(Charsets.UTF_8))

    /**
     * Alles, was die Oberfläche auslöst (Pause, Spulen, Code, Verlassen), geht
     * über diesen Faden: Android bricht die App ab, wenn der Hauptfaden ins
     * Netz schreibt. Einer allein, damit die Reihenfolge stimmt.
     */
    private val schreiber = java.util.concurrent.Executors.newSingleThreadExecutor { r ->
        Thread(r, "bobcine-zusammen-senden").apply { isDaemon = true }
    }

    /** Senden, ohne dass ein Fehler stört — die Leseschleife merkt ihn ohnehin. */
    fun sendenStill(text: String) {
        spaeter { try { senden(text) } catch (e: IOException) { trennen() } }
    }

    /** Schliessen — nachdem hinaus ist, was noch wartet. */
    fun schliessen() {
        spaeter { trennen() }
        schreiber.shutdown()
    }

    private fun spaeter(arbeit: () -> Unit) {
        try { schreiber.execute(arbeit) } catch (e: java.util.concurrent.RejectedExecutionException) { /* schon zu */ }
    }

    private fun trennen() {
        if (zu) return
        try { rahmen(0x8, byteArrayOf(0x03, 0xE8.toByte())) } catch (e: IOException) {}
        zu = true
        try { socket.close() } catch (e: IOException) {}
    }

    private fun rahmen(op: Int, inhalt: ByteArray) = synchronized(schreibSperre) {
        if (zu) throw IOException("geschlossen") // sprache: fest
        val kopf = ByteArrayOutputStream()
        kopf.write(0x80 or op)
        val n = inhalt.size
        when {
            n < 126 -> kopf.write(0x80 or n)
            n <= 0xFFFF -> { kopf.write(0x80 or 126); kopf.write(n shr 8); kopf.write(n and 0xFF) }
            else -> { kopf.write(0x80 or 127); for (i in 7 downTo 0) kopf.write(((n.toLong() shr (8 * i)) and 0xFF).toInt()) }
        }
        val maske = ByteArray(4).also { zufall.nextBytes(it) }
        kopf.write(maske)
        val verdeckt = ByteArray(n) { (inhalt[it].toInt() xor maske[it % 4].toInt()).toByte() }
        kopf.write(verdeckt)
        raus.write(kopf.toByteArray())
        raus.flush()
    }

    private fun lesenByte(): Int {
        val b = ein.read()
        if (b < 0) throw IOException("verbindung zu") // sprache: fest
        return b
    }

    private fun voll(b: ByteArray) {
        var n = 0
        while (n < b.size) {
            val r = ein.read(b, n, b.size - n)
            if (r < 0) throw IOException("verbindung zu") // sprache: fest
            n += r
        }
    }

    companion object {
        private const val GROESSTE = 64 * 1024
        private const val GUID = "258EAFA5-E914-47DA-95CA-C5AB0DC85B11"
        /** So oft sieht die Leseschleife nach, ob etwas aussteht. */
        const val LESEFRIST_MS = 3_000

        /** Verbinden und den Handschlag machen. [adresse]: http(s)://…/verbindung?ticket=… */
        fun oeffnen(adresse: String, pruefer: Pinnen.Pruefer?): ZusammenVerbindung {
            val u = URI(adresse)
            val tls = u.scheme.equals("https", ignoreCase = true)
            val host = u.host ?: throw IOException("keine adresse") // sprache: fest
            val port = if (u.port > 0) u.port else if (tls) 443 else 80
            val roh = Socket()
            roh.connect(InetSocketAddress(host, port), ApiClient.VERBINDUNGSFRIST)
            // Gilt schon für den TLS-Handschlag: Der wartete sonst ohne Ende.
            roh.soTimeout = ApiClient.HALLO_ANTWORTFRIST
            val socket: Socket = if (tls) {
                val fabrik = pruefer?.fabrik ?: SSLSocketFactory.getDefault() as SSLSocketFactory
                val s = fabrik.createSocket(roh, host, port, true) as SSLSocket
                s.startHandshake()
                // Ohne festgenageltes Zertifikat gilt die übliche Namensprüfung.
                val namen = pruefer?.namenspruefung ?: HttpsURLConnection.getDefaultHostnameVerifier()
                if (!namen.verify(host, s.session)) {
                    s.close()
                    throw javax.net.ssl.SSLPeerUnverifiedException(Texte.t(Tx.ZERTIFIKAT_UNBEKANNT))
                }
                s
            } else roh
            socket.soTimeout = ApiClient.HALLO_ANTWORTFRIST
            val ein = BufferedInputStream(socket.getInputStream())
            val raus = socket.getOutputStream()
            val schluessel = Base64.getEncoder().encodeToString(ByteArray(16).also { SecureRandom().nextBytes(it) })
            val pfad = (u.rawPath ?: "/") + (u.rawQuery?.let { "?$it" } ?: "")
            val hostKopf = if (u.port > 0) "$host:${u.port}" else host
            val anfrage = "GET $pfad HTTP/1.1\r\nHost: $hostKopf\r\nUpgrade: websocket\r\nConnection: Upgrade\r\n" +
                "Sec-WebSocket-Key: $schluessel\r\nSec-WebSocket-Version: 13\r\n" +
                "Accept-Language: ${Texte.sprache}\r\n\r\n"
            raus.write(anfrage.toByteArray(Charsets.ISO_8859_1))
            raus.flush()
            val status = zeile(ein)
            val koepfe = HashMap<String, String>()
            while (true) {
                val z = zeile(ein)
                if (z.isEmpty()) break
                val i = z.indexOf(':')
                if (i > 0) koepfe[z.substring(0, i).trim().lowercase()] = z.substring(i + 1).trim()
            }
            val erwartet = Base64.getEncoder().encodeToString(
                MessageDigest.getInstance("SHA-1").digest((schluessel + GUID).toByteArray(Charsets.ISO_8859_1)))
            if (!status.startsWith("HTTP/1.1 101") || koepfe["sec-websocket-accept"] != erwartet) {
                socket.close()
                throw IOException("kein websocket: $status") // sprache: fest
            }
            socket.soTimeout = LESEFRIST_MS
            return ZusammenVerbindung(socket, ein, raus)
        }

        private fun zeile(ein: InputStream): String {
            val b = StringBuilder()
            while (true) {
                val c = ein.read()
                if (c < 0) throw IOException("verbindung zu") // sprache: fest
                if (c == '\n'.code) break
                if (c != '\r'.code) b.append(c.toChar())
                if (b.length > 8192) throw IOException("kopf zu lang") // sprache: fest
            }
            return b.toString()
        }
    }
}
