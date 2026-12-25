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
 * Die Reihenfolge: zuerst die Adresse zu Hause, mit kurzer Frist
 * ([HALLO_FRIST]). Antwortet sie nicht, die von aussen. Was dabei gilt:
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
    /** So lange wartet die App aufs Heimnetz, bevor sie es von aussen versucht. */
    const val HALLO_FRIST = 2_500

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
     * Die Adresse von aussen dieses Servers, wenn die App sie benutzen darf:
     * bekannt, nicht dieselbe wie zu Hause, und mit einer Kennung, die sich
     * dort prüfen lässt. Sonst null — dann gibt es nur den Weg zu Hause.
     */
    fun fuer(s: GespeicherterServer): String? {
        val a = s.adresseAussen ?: return null
        if (s.kennung.isNullOrEmpty()) return null
        if (a.trimEnd('/').equals(s.adresse.trimEnd('/'), ignoreCase = true)) return null
        return a
    }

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

    /** Was beim Wählen herauskam: die Antwort auf /hello, ob von aussen, und
     *  ob der Server zu Hause eben den Beweis erbracht hat — dann merkt sich
     *  die Liste das ([Serverliste.heimBewiesen]). */
    data class Weg(val hello: Hello, val aussen: Boolean, val heimBewiesen: Boolean = false)

    /** Den Client auf die Adresse zu Hause stellen — samt ihrem Fingerabdruck. */
    fun zuHause(client: ApiClient, s: GespeicherterServer) {
        client.weg(s.adresse, s.fingerabdruck)
    }

    /**
     * Den Weg wählen und den Client darauf einstellen. Mit [aussenZuerst]
     * (es ging in dieser Sitzung zuletzt von aussen, und das Netz hat seither
     * nicht gewechselt) kommt die Adresse von aussen zuerst dran.
     *
     * Geprüft wird jeder Weg mit [ApiClient.helloUnter], ohne den Client
     * umzustellen: Was sonst gerade läuft (Bilder, der Medienschlüssel),
     * geht nie mit Token an eine Adresse, deren Kennung noch nicht stimmt.
     * Umgestellt wird erst danach, Adresse und Prüfung in einem Zug.
     *
     * Zu Hause unter http ([heimPruefbar]) verlangt die App mit Token auch
     * dort den Beweis. Gelingt er, steht das in [Weg.heimBewiesen]. Hat der
     * Server ihn dort schon einmal erbracht ([heimPflicht]) und gelingt er
     * jetzt nicht, gilt die Adresse zu Hause nicht: dann die von aussen,
     * sonst [BobcineException.HeimNichtBewiesen]. Nennt /hello zu Hause eine
     * andere Kennung ([fremd]), kommt die Antwort zurück, und der Aufrufer
     * schickt das Token nicht hin.
     *
     * Antwortet keine, steht der Client wieder auf der Adresse zu Hause, und
     * der Fehler von dort kommt zurück — ausser unter der Adresse von aussen
     * antwortet ein anderer Server ([BobcineException.AndererServer]) oder
     * einer ohne Beweis ([BobcineException.ServerZuAlt]).
     *
     * [token]: das Token, das danach mitgeht (Vorgabe: das des Clients) —
     * für den Beweis. Ohne Token nur der Weg zu Hause, ohne Beweis.
     */
    fun waehlen(client: ApiClient, s: GespeicherterServer, aussenZuerst: Boolean = false,
                token: String? = client.token): Weg {
        val aussen = if (token.isNullOrEmpty()) null else fuer(s)
        val heimPruefen = !token.isNullOrEmpty() && heimPruefbar(s)
        if (token.isNullOrEmpty() || (aussen == null && !heimPruefen)) {
            client.wege = emptyList()
            zuHause(client, s)
            return Weg(client.hello(), false)
        }
        // Beide gehören zu diesem Server — die Kennung von aussen wird
        // unten geprüft, bevor der Client dorthin umgestellt wird.
        client.wege = if (aussen != null) listOf(s.adresse.trimEnd('/'), aussen.trimEnd('/')) else emptyList()
        if (aussenZuerst && aussen != null) {
            try {
                return Weg(vonAussen(client, s, aussen, token), true)
            } catch (e: BobcineException.AussenAbgelehnt) {
                throw e
            } catch (e: BobcineException) {
                // Dann eben zu Hause — das Netz kann gewechselt haben.
            }
        }
        val daheim = try {
            val h = client.helloUnter(s.adresse, s.fingerabdruck,
                                      if (aussen != null) HALLO_FRIST else ApiClient.VERBINDUNGSFRIST)
            if (fremd(s, h)) {
                // Antwortet zu Hause ein anderer Server (ein fremdes WLAN mit
                // derselben Adresse), lieber von aussen, wenn es dort klappt.
                // Sonst gilt die Antwort zu Hause — auch für einen neu
                // aufgesetzten Server; das Token geht dort nicht hin.
                if (!aussenZuerst && aussen != null) {
                    try {
                        return Weg(vonAussen(client, s, aussen, token), true)
                    } catch (e: BobcineException) {
                        // dann die Antwort zu Hause
                    }
                }
                zuHause(client, s)
                return Weg(h, false)
            }
            if (!heimPruefen) {
                zuHause(client, s)
                return Weg(h, false)
            }
            val grund = heimBeweisen(client, s, h, token)
            if (grund == null) {
                zuHause(client, s)
                return Weg(h, false, heimBewiesen = true)
            }
            // Noch nie bewiesen (hinter einer Docker-Bridge, ein älterer
            // Server): wie bisher.
            if (!s.heimBeweis) {
                zuHause(client, s)
                return Weg(h, false)
            }
            // Schon einmal bewiesen, jetzt nicht: Was hier antwortet, ist
            // nicht dieser Server — das Token geht nicht hin.
            grund
        } catch (e: BobcineException.Zertifikat) {
            // Ein anderes Zertifikat zu Hause ist ein Grund zum Anhalten,
            // nicht zum Ausweichen.
            zuHause(client, s)
            throw e
        } catch (e: BobcineException) {
            // Keine Antwort — oder eine, die nicht von Bobcine kommt (ein
            // anderes Gerät unter derselben Adresse in einem fremden Netz).
            e
        }
        if (aussenZuerst || aussen == null) {
            zuHause(client, s)
            throw daheim
        }
        return try {
            Weg(vonAussen(client, s, aussen, token), true)
        } catch (e: BobcineException.AussenAbgelehnt) {
            throw if (daheim is BobcineException.HeimNichtBewiesen) daheim else e
        } catch (e: BobcineException) {
            throw daheim
        }
    }

    /**
     * /hello unter der Adresse von aussen: ohne Fingerabdruck und ohne
     * Token. Erst wenn die Kennung stimmt und der Server den Beweis
     * erbracht hat, wird der Client dorthin umgestellt; sonst steht er auf
     * der Adresse zu Hause.
     */
    private fun vonAussen(client: ApiClient, s: GespeicherterServer, aussen: String, token: String): Hello {
        val h = try {
            client.helloUnter(aussen, null)
        } catch (e: BobcineException) {
            zuHause(client, s)
            throw e
        }
        val kennung = s.kennung
        if (h.kennung.isNullOrEmpty() || kennung.isNullOrEmpty() || h.kennung != kennung) {
            zuHause(client, s)
            throw BobcineException.AndererServer()
        }
        try {
            beweisen(client, aussen, token, kennung)
        } catch (e: BobcineException) {
            zuHause(client, s)
            throw e
        }
        client.weg(aussen, null)
        return h
    }

    // ---------------------------------------------------------- Beweis

    private const val BEWEIS_PRAEFIX = "bobcine-beweis-v1|"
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
    fun beweisRechnen(schluessel: ByteArray, nonce: String, kennung: String, adresse: String): String {
        val mac = Mac.getInstance("HmacSHA256")
        mac.init(SecretKeySpec(schluessel, "HmacSHA256"))
        return b64(mac.doFinal("$BEWEIS_PRAEFIX$nonce|$kennung|$adresse".toByteArray(Charsets.UTF_8)))
    }

    /**
     * Beweist der Server unter [adresse], dass er das Token kennt? Eine
     * frische Zufallszahl hin, der HMAC zurück, verglichen in konstanter
     * Zeit. Wirft [BobcineException.AndererServer], wenn nicht, und
     * [BobcineException.ServerZuAlt], wenn der Server den Beweis nicht
     * kennt. Das Token selbst geht dabei nicht über die Leitung.
     */
    fun beweisen(client: ApiClient, adresse: String, token: String, kennung: String) {
        val ziel = adresse.trimEnd('/')
        val nonce = b64(ByteArray(32).also { zufall.nextBytes(it) })
        val schluessel = beweisSchluessel(token)
        val antwort = try {
            client.beweisUnter(ziel, nonce, beweisGeraet(schluessel))
        } catch (e: BobcineException.Server) {
            if (e.status == 404) throw BobcineException.ServerZuAlt()
            throw e
        } catch (e: BobcineException.Mismatch) {
            throw BobcineException.AndererServer()
        }
        val soll = beweisRechnen(schluessel, nonce, kennung, ziel)
        if (!MessageDigest.isEqual(soll.toByteArray(Charsets.US_ASCII), antwort.toByteArray(Charsets.UTF_8))) {
            throw BobcineException.AndererServer()
        }
    }
}
