// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package org.bobcine.core

import java.net.URI
import java.security.MessageDigest
import java.security.SecureRandom
import java.util.Base64
import javax.crypto.Mac
import javax.crypto.spec.SecretKeySpec

/**
 * Zwei Wege zum selben Server: die Adresse im Heimnetz (oder über den
 * Vermittler) und die eigene Adresse von aussen, die der Besitzer in der
 * Verwaltung einträgt („https://name.synology.me" hinter einem
 * Reverse-Proxy). Der Server nennt sie zu Hause in /hello und beim
 * Anmelden als „adresseAussen".
 *
 * Die Reihenfolge: zuerst die Adresse zu Hause; antwortet sie nicht gleich,
 * daneben die von aussen ([waehlen]). Was dabei gilt:
 *
 *  - Das festgenagelte Zertifikat gehört zur Adresse zu Hause. Unter der
 *    Adresse von aussen gilt die gewöhnliche Prüfung des Geräts (Let's
 *    Encrypt über die Synology) — nie der Fingerabdruck des Vermittlers.
 *  - Das Token geht erst dorthin, wenn /hello dort dieselbe Kennung nennt
 *    wie zu Hause UND der Server dort bewiesen hat, dass er das Token
 *    kennt ([beweisen], POST /hello/beweis). Die Kennung allein ist
 *    öffentlich — wer zu Hause ein falsches /hello unterschiebt, könnte
 *    sonst eine eigene Adresse mit der echten Kennung eintragen lassen.
 *    /hello und der Beweis gehen immer ohne Token.
 *  - Ohne Token (nicht angemeldet) gibt es keinen Beweis — und darum auch
 *    keinen Wechsel nach aussen: PIN, Passwort und Anmeldecodes gingen
 *    sonst ungeprüft dorthin.
 *  - Ein Server ohne den Beweis (404, zu alt) bekommt kein Token von
 *    aussen ([BobcineException.ServerZuAlt]), auch wenn die Kennung stimmt.
 *  - Eine http://-Adresse nimmt die App nur, weil der Server sie genannt
 *    hat — die Verwaltung warnt den Besitzer davor deutlich.
 *  - Ohne Adresse von aussen (ältere Server, nichts eingetragen) bleibt
 *    alles wie bisher: eine Adresse, die gewohnte Frist.
 *  - Zu Hause unter http genügt die Kennung ebenso wenig: In einem fremden
 *    WLAN mit derselben Adresse kann jemand die kopierte Kennung zeigen.
 *    Hat der Server dort einmal bewiesen, dass er das Token kennt
 *    ([heimPflicht]), verlangt die App den Beweis in jedem neuen Netz,
 *    bevor das Token hingeht. Wo er nie gelingt (Docker-Bridge, ältere
 *    Server), bleibt es wie bisher — niemand wird ausgesperrt.
 */
object Aussenweg {
    /** So lange wartet die App je Adresse auf die Verbindung. Auf die Antwort
     *  länger: Ein NAS, das eben aufwacht, braucht ein paar Sekunden. */
    const val HALLO_FRIST = 3_000

    /**
     * Was der Server als „adresseAussen" nennt, in Normalform — oder null.
     * Nur http und https, ein Name, kein Benutzer, kein Pfad.
     */
    fun saubern(roh: String?): String? {
        val t = roh?.trim()?.trimEnd('/') ?: return null
        if (t.isEmpty() || t.length > 300) return null
        return try {
            val u = URI(t)
            val schema = u.scheme?.lowercase() ?: return null
            if (schema != "https" && schema != "http") return null
            val host = u.host?.takeIf { it.isNotEmpty() } ?: return null
            if (u.rawUserInfo != null || !u.rawPath.isNullOrEmpty() || u.rawQuery != null || u.rawFragment != null) return null
            if (u.port > 0) "$schema://$host:${u.port}" else "$schema://$host"
        } catch (e: Exception) {
            null
        }
    }

    /**
     * Die Adressen von aussen dieses Servers, die die App benutzen darf, die
     * beste zuerst: bekannt, nicht dieselbe wie zu Hause, und mit einer
     * Kennung, die sich dort prüfen lässt. Leer: Es gibt nur den Weg zu Hause.
     */
    fun alle(s: GespeicherterServer): List<String> {
        if (s.kennung.isNullOrEmpty()) return emptyList()
        return s.adressenAussen.ifEmpty { listOfNotNull(s.adresseAussen) }
            .filter { !it.trimEnd('/').equals(s.adresse.trimEnd('/'), ignoreCase = true) }
    }

    /** Die beste davon, oder null. */
    fun fuer(s: GespeicherterServer): String? = alle(s).firstOrNull()

    /**
     * Ob der Beweis unter der Adresse zu Hause etwas bedeutet: http ohne
     * festgenageltes Zertifikat (über https prüft schon das Zertifikat) und
     * eine gemerkte Kennung. Der Server erbringt ihn dort nur für Anfragen,
     * die nachweislich von zu Hause kommen — hinter einer Docker-Bridge etwa
     * nie. Darum ist er erst Pflicht, wenn er einmal geklappt hat
     * ([GespeicherterServer.heimBeweis], [heimPflicht]); vorher versucht
     * die App ihn nur, um das zu lernen.
     */
    fun heimPruefbar(s: GespeicherterServer): Boolean =
        s.fingerabdruck.isNullOrEmpty() && !s.kennung.isNullOrEmpty() &&
            s.adresse.trim().startsWith("http://", ignoreCase = true)

    /** Muss der Server unter der Adresse zu Hause den Beweis erbringen,
     *  bevor das Token hingeht? Ja, wenn er es dort schon einmal tat. */
    fun heimPflicht(s: GespeicherterServer): Boolean = s.heimBeweis && heimPruefbar(s)

    /** Nennt /hello zu Hause eine andere Kennung als gemerkt — ein anderer
     *  Bobcine-Server (ein fremdes Netz, oder der eigene, neu aufgesetzt)? */
    fun fremd(s: GespeicherterServer, h: Hello): Boolean =
        !h.kennung.isNullOrEmpty() && !s.kennung.isNullOrEmpty() && h.kennung != s.kennung

    /**
     * Der Beweis unter der Adresse zu Hause ([beweisen]); [h] ist die
     * Antwort auf /hello dort. Null heisst: erbracht. Sonst der Grund —
     * [BobcineException.HeimNichtBewiesen], wenn dort etwas antwortet, das
     * ihn nicht erbringt (keine oder eine andere Kennung, ein falscher
     * Beweis, keiner (404), eine unlesbare Antwort), oder der Fehler der
     * Leitung. Das Token geht dabei nicht über die Leitung.
     */
    fun heimBeweisen(client: ApiClient, s: GespeicherterServer, h: Hello, token: String): BobcineException? {
        val k = s.kennung
        if (k.isNullOrEmpty() || h.kennung != k) return BobcineException.HeimNichtBewiesen()
        return try {
            beweisen(client, s.adresse, token, k)
            null
        } catch (e: BobcineException.AussenAbgelehnt) {
            BobcineException.HeimNichtBewiesen()
        } catch (e: BobcineException) {
            e
        }
    }

    /**
     * Darf das Token an die Adresse zu Hause, ausserhalb der Wegwahl —
     * etwa zum Abmelden eines Servers, der gerade entfernt wird? Ja, wenn
     * dort kein Beweis Pflicht ist ([heimPflicht]) oder er jetzt gelingt.
     * Fragt mit einem eigenen Client, ohne Token.
     */
    fun heimSicher(s: GespeicherterServer, token: String): Boolean {
        if (!heimPflicht(s)) return true
        return try {
            val c = ApiClient(s.adresse)
            heimBeweisen(c, s, c.helloUnter(s.adresse, null, HALLO_FRIST), token) == null
        } catch (e: BobcineException) {
            false
        }
    }

    /** Was beim Wählen herauskam: die Antwort auf /hello, ob von aussen (und
     *  unter welcher [adresse]), und ob der Server zu Hause eben den Beweis
     *  erbracht hat — dann merkt sich die Liste das ([Serverliste.heimBewiesen]). */
    data class Weg(val hello: Hello, val aussen: Boolean, val heimBewiesen: Boolean = false,
                   val adresse: String? = null)

    /** Den Client auf die Adresse zu Hause stellen — samt ihrem Fingerabdruck. */
    fun zuHause(client: ApiClient, s: GespeicherterServer) {
        client.weg(s.adresse, s.fingerabdruck)
    }

    /**
     * Den Weg wählen und den Client darauf einstellen.
     *
     * Die Adresse zu Hause bekommt einen kleinen [VORSPRUNG]; antwortet sie
     * bis dahin nicht, laufen alle von aussen gleichzeitig daneben. So kostet
     * eine Adresse, die Pakete nur schluckt, nicht ihre ganze Frist. Zu Hause
     * geht vor; ist einer von aussen zuerst da, wartet die App noch [GEDULD].
     * [zuletzt]: die Adresse von aussen, über die es zuletzt ging, solange
     * das Netz nicht gewechselt hat — sie braucht keinen Vorsprung abzuwarten.
     *
     * Geprüft wird jeder Weg ohne den Client umzustellen: Was sonst gerade
     * läuft (Bilder, der Medienschlüssel), geht nie mit Token an eine
     * Adresse, deren Kennung noch nicht stimmt. Umgestellt wird erst danach,
     * Adresse und Prüfung in einem Zug.
     *
     * Zu Hause unter http ([heimPruefbar]) verlangt die App mit Token auch
     * dort den Beweis. Gelingt er, steht das in [Weg.heimBewiesen]. Hat der
     * Server ihn dort schon einmal erbracht ([heimPflicht]) und gelingt er
     * jetzt nicht, gilt die Adresse zu Hause nicht: dann eine von aussen,
     * sonst [BobcineException.HeimNichtBewiesen]. Nennt /hello zu Hause eine
     * andere Kennung ([fremd]), kommt die Antwort zurück, und der Aufrufer
     * schickt das Token nicht hin.
     *
     * Antwortet keine, steht der Client wieder auf der Adresse zu Hause, und
     * der Fehler von dort kommt zurück — ausser unter einer Adresse von aussen
     * antwortet ein anderer Server ([BobcineException.AndererServer]) oder
     * einer ohne Beweis ([BobcineException.ServerZuAlt]). Was versucht
     * wurde und woran es lag, steht danach in [versucht].
     *
     * [token]: das Token, das danach mitgeht (Vorgabe: das des Clients) —
     * für den Beweis. Ohne Token nur der Weg zu Hause, ohne Beweis.
     * [frist]: nach so vielen Millisekunden ist Schluss.
     */
    fun waehlen(client: ApiClient, s: GespeicherterServer, zuletzt: String? = null,
                token: String? = client.token, versucht: MutableList<Versuch> = mutableListOf(),
                frist: Int = GESAMTFRIST): Weg {
        versucht.clear()
        val ferne = if (token.isNullOrEmpty()) emptyList() else alle(s)
        val heimPruefen = !token.isNullOrEmpty() && heimPruefbar(s)
        // Alle gehören zu diesem Server — die Kennung von aussen wird
        // unten geprüft, bevor der Client dorthin umgestellt wird.
        client.wege = if (ferne.isEmpty()) emptyList() else (listOf(s.adresse) + ferne).map { it.trimEnd('/') }
        val beginn = System.nanoTime()
        fun um(ms: Int) = beginn + ms * 1_000_000L

        val heim = Frist.starten { daheimPruefen(client, s, token, heimPruefen) }
        val weit = LinkedHashMap<String, java.util.concurrent.Future<Fern>>()
        fun aussenStarten(a: String) { weit.getOrPut(a) { Frist.starten { aussenPruefen(client, s, a, token!!) } } }
        fun <T> gut(f: java.util.concurrent.Future<T>): T? =
            if (!f.isDone) null else try { Frist.ergebnis(f) } catch (e: BobcineException) { null }
        fun heimGut() = gut(heim)?.let { it.grund == null && !it.fremd } == true

        zuletzt?.takeIf { it in ferne }?.let { aussenStarten(it) }
        Frist.fertigBis(heim, um(VORSPRUNG))
        var ersteFerne: Pair<String, Fern>? = null
        if (!heimGut()) {
            // Ein anderes Zertifikat zu Hause ist ein Grund zum Anhalten,
            // nicht zum Ausweichen.
            if (heim.isDone) try { Frist.ergebnis(heim) } catch (e: BobcineException.Zertifikat) {
                zuHause(client, s)
                versucht += Versuch.aus(false, s.adresse, e)
                throw e
            } catch (e: BobcineException) { /* unten */ }
            ferne.forEach { aussenStarten(it) }
            var da = 0L
            var gefragt = false
            while (System.nanoTime() < um(frist)) {
                if (heimGut()) break
                // Die gespeicherte Adresse liegt im Internet und geht über
                // http: Der Server nimmt dort nur https und nennt die Stelle.
                if (heim.isDone && !gefragt && !token.isNullOrEmpty()) {
                    gefragt = true
                    verschluesselt(s, heim)?.let { aussenStarten(it) }
                }
                if (ersteFerne == null) {
                    ersteFerne = weit.entries.firstNotNullOfOrNull { (a, f) -> gut(f)?.let { a to it } }
                    if (ersteFerne != null) da = System.nanoTime()
                }
                if (ersteFerne != null && (heim.isDone || System.nanoTime() - da > GEDULD * 1_000_000L)) break
                val offen = (listOf<java.util.concurrent.Future<*>>(heim) + weit.values).filter { !it.isDone }
                if (offen.isEmpty()) break
                Frist.fertigBis(offen.first(), minOf(um(frist), System.nanoTime() + 25_000_000L))
            }
        }
        val f = ersteFerne
        if (f != null && !heimGut()) {
            // Ab jetzt nur noch dieses Zertifikat — das, an das der Beweis
            // gebunden war; null: eines, dem das Gerät von sich aus traut.
            client.weg(f.first, f.second.zertifikat)
            return Weg(f.second.hello, true, adresse = f.first)
        }
        zuHause(client, s)
        val zuhaus: BobcineException = try {
            val d = Frist.ergebnis(heim)
            // Antwortet zu Hause ein anderer Server (ein fremdes WLAN mit
            // derselben Adresse), gilt seine Antwort erst, wenn es von
            // aussen nicht ging — auch für einen neu aufgesetzten Server;
            // das Token geht dort nicht hin.
            d.grund ?: return Weg(d.hello, false, heimBewiesen = d.bewiesen)
        } catch (e: BobcineException.Zertifikat) {
            versucht += Versuch.aus(false, s.adresse, e)
            throw e
        } catch (e: BobcineException) {
            // Keine Antwort — oder eine, die nicht von Bobcine kommt (ein
            // anderes Gerät unter derselben Adresse in einem fremden Netz).
            e
        }
        versucht += Versuch.aus(false, s.adresse, zuhaus)
        var abgelehnt: BobcineException? = null
        for ((a, w) in weit) {
            val e = try { Frist.ergebnis(w); continue } catch (e: BobcineException) { e }
            versucht += Versuch.aus(true, a, e)
            if (e is BobcineException.AussenAbgelehnt || (e as? BobcineException.Server)?.code == "fernzugriff_aus") abgelehnt = abgelehnt ?: e
        }
        throw abgelehnt?.takeIf { zuhaus !is BobcineException.HeimNichtBewiesen } ?: zuhaus
    }

    /** Nannte der Server statt einer Antwort dieselbe Stelle mit https? */
    private fun verschluesselt(s: GespeicherterServer, heim: java.util.concurrent.Future<*>): String? {
        val e = try { Frist.ergebnis(heim); return null } catch (e: BobcineException) { e }
        val a = saubern((e as? BobcineException.NurVerschluesselt)?.adresse) ?: return null
        return a.takeIf { it.startsWith("https://") && Adresse.host(it).equals(Adresse.host(s.adresse), ignoreCase = true) }
    }

    /** So lange läuft die Adresse zu Hause allein. Dort antwortet ein Server
     *  in Millisekunden; von aussen merkt dann niemand etwas. */
    private const val VORSPRUNG = 300

    /** Ist eine Adresse von aussen da, wartet die App so lange noch auf zu Hause. */
    private const val GEDULD = 600

    /** Danach gilt ein Weg als tot, woran auch immer es liegt. */
    const val GESAMTFRIST = 6_000

    /** Beim Weiterversuchen im Hintergrund: Ein Server, der nur sehr langsam
     *  antwortet, soll irgendwann doch drankommen. */
    const val LANGE_FRIST = 20_000

    /** Die Antwort zu Hause: [grund] heisst, der nötige Beweis fehlt. */
    private class Daheim(val hello: Hello, val fremd: Boolean, val bewiesen: Boolean, val grund: BobcineException?)

    private fun daheimPruefen(client: ApiClient, s: GespeicherterServer, token: String?, heimPruefen: Boolean): Daheim {
        val h = client.helloUnter(s.adresse, s.fingerabdruck, HALLO_FRIST)
        if (token.isNullOrEmpty() || fremd(s, h)) return Daheim(h, fremd(s, h), false, null)
        if (!heimPruefen) return Daheim(h, false, false, null)
        val grund = heimBeweisen(client, s, h, token) ?: return Daheim(h, false, true, null)
        // Noch nie bewiesen (hinter einer Docker-Bridge, ein älterer
        // Server): wie bisher. Schon einmal bewiesen, jetzt nicht: Was hier
        // antwortet, ist nicht dieser Server — das Token geht nicht hin.
        return Daheim(h, false, false, if (s.heimBeweis) grund else null)
    }

    /** Ein geprüfter Weg von aussen; [zertifikat]: nur noch dieses, oder
     *  null, wenn das Gerät ihm ohnehin traut. */
    private class Fern(val hello: Hello, val zertifikat: String?)

    /**
     * /hello unter einer Adresse von aussen: ohne Token und ohne Geheimnis.
     * Gilt erst, wenn die Kennung stimmt und der Server den Beweis erbracht
     * hat. Traut das Gerät dem Zertifikat (ein richtiges, auch hinter einem
     * Reverse-Proxy), genügt der Beweis wie bisher. Sonst — der Server
     * stellt es sich selbst aus — muss er an genau das Zertifikat gebunden
     * sein, das diese Leitung zeigt: Wer dazwischen sitzt, zeigt ein anderes
     * und kann den Beweis des echten Servers nicht weiterreichen. Stellt den
     * Client nicht um.
     */
    private fun aussenPruefen(client: ApiClient, s: GespeicherterServer, aussen: String, token: String): Fern {
        val (h, gesehen) = try {
            client.helloAnsehen(aussen, HALLO_FRIST)
        } catch (e: BobcineException.NurVerschluesselt) {
            throw BobcineException.Unreachable(e)
        }
        // Ohne gemerkte Kennung (nur über [verschluesselt]) zählt der Beweis allein.
        val kennung = s.kennung?.takeIf { it.isNotEmpty() } ?: h.kennung
        if (h.kennung.isNullOrEmpty() || kennung.isNullOrEmpty() || h.kennung != kennung) {
            throw BobcineException.AndererServer()
        }
        val zert = if (!aussen.startsWith("https://") || gesehen.vertraut) null
                   else gesehen.fingerabdruck ?: throw BobcineException.AndererServer()
        beweisen(client, aussen, token, kennung, zert)
        return Fern(h, zert)
    }

    // ---------------------------------------------------------- Beweis

    private const val BEWEIS_PRAEFIX = "bobcine-beweis-v1|"
    private const val BEWEIS_PRAEFIX_2 = "bobcine-beweis-v2|"
    private val zufall = SecureRandom()

    private fun sha256(b: ByteArray): ByteArray = MessageDigest.getInstance("SHA-256").digest(b)

    private fun b64(b: ByteArray): String = Base64.getUrlEncoder().withoutPadding().encodeToString(b)

    /** Der Schlüssel des Beweises: SHA-256 über das Token — genau das, was
     *  der Server statt des Tokens speichert. */
    fun beweisSchluessel(token: String): ByteArray = sha256(token.toByteArray(Charsets.UTF_8))

    /** Unter diesem Namen findet der Server das Token: die ersten 8 Byte von
     *  SHA-256 über den Schlüssel, als Hex. Verrät den Schlüssel nicht. */
    fun beweisGeraet(schluessel: ByteArray): String =
        sha256(schluessel).copyOf(8).joinToString("") { "%02x".format(it.toInt() and 0xff) }

    /** Der Beweis, wie der Server ihn rechnet (server/internal/api/hallo_beweis.go). */
    fun beweisRechnen(schluessel: ByteArray, nonce: String, kennung: String, adresse: String,
                      gesehen: String? = null): String {
        val mac = Mac.getInstance("HmacSHA256")
        mac.init(SecretKeySpec(schluessel, "HmacSHA256"))
        val text = if (gesehen == null) "$BEWEIS_PRAEFIX$nonce|$kennung|$adresse"
                   else "$BEWEIS_PRAEFIX_2$nonce|$kennung|$adresse|$gesehen"
        return b64(mac.doFinal(text.toByteArray(Charsets.UTF_8)))
    }

    /**
     * Beweist der Server unter [adresse], dass er das Token kennt? Eine
     * frische Zufallszahl hin, der HMAC zurück, verglichen in konstanter
     * Zeit. Wirft [BobcineException.AndererServer], wenn nicht, und
     * [BobcineException.ServerZuAlt], wenn der Server den Beweis nicht
     * kennt. Das Token selbst geht dabei nicht über die Leitung.
     *
     * [gesehen]: das Zertifikat, das die Leitung zeigte, wenn das Gerät ihm
     * nicht traut. Dann ist der Beweis daran gebunden, und die Frage geht nur
     * an eine Stelle mit genau diesem.
     */
    fun beweisen(client: ApiClient, adresse: String, token: String, kennung: String, gesehen: String? = null) {
        val ziel = adresse.trimEnd('/')
        val nonce = b64(ByteArray(32).also { zufall.nextBytes(it) })
        val schluessel = beweisSchluessel(token)
        val antwort = try {
            client.beweisUnter(ziel, nonce, beweisGeraet(schluessel), gesehen)
        } catch (e: BobcineException.Server) {
            if (e.status == 404 || (gesehen != null && e.status == 400)) throw BobcineException.ServerZuAlt()
            throw e
        } catch (e: BobcineException.Mismatch) {
            throw BobcineException.AndererServer()
        }
        val soll = beweisRechnen(schluessel, nonce, kennung, ziel, gesehen)
        if (!MessageDigest.isEqual(soll.toByteArray(Charsets.US_ASCII), antwort.toByteArray(Charsets.UTF_8))) {
            throw BobcineException.AndererServer()
        }
    }
}
