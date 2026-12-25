// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package org.bobcine.core

import java.net.URI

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
 *    wie zu Hause. /hello selbst geht immer ohne Token.
 *  - Eine http://-Adresse nimmt die App nur, weil der Server sie genannt
 *    hat — die Verwaltung warnt den Besitzer davor deutlich.
 *  - Ohne Adresse von aussen (ältere Server, nichts eingetragen) bleibt
 *    alles wie bisher: eine Adresse, die gewohnte Frist.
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

    /** Was beim Wählen herauskam: die Antwort auf /hello und ob von aussen. */
    data class Weg(val hello: Hello, val aussen: Boolean)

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
     * Antwortet keine, steht der Client wieder auf der Adresse zu Hause, und
     * der Fehler von dort kommt zurück — ausser unter der Adresse von aussen
     * antwortet ein anderer Server ([BobcineException.AndererServer]).
     */
    fun waehlen(client: ApiClient, s: GespeicherterServer, aussenZuerst: Boolean = false): Weg {
        val aussen = fuer(s)
        if (aussen == null) {
            client.wege = emptyList()
            zuHause(client, s)
            return Weg(client.hello(), false)
        }
        // Beide gehören zu diesem Server — die Kennung von aussen wird
        // unten geprüft, bevor der Client dorthin umgestellt wird.
        client.wege = listOf(s.adresse.trimEnd('/'), aussen.trimEnd('/'))
        if (aussenZuerst) {
            try {
                return Weg(vonAussen(client, s, aussen), true)
            } catch (e: BobcineException.AndererServer) {
                throw e
            } catch (e: BobcineException) {
                // Dann eben zu Hause — das Netz kann gewechselt haben.
            }
        }
        val daheim = try {
            val h = client.helloUnter(s.adresse, s.fingerabdruck, HALLO_FRIST)
            // Antwortet zu Hause ein anderer Server (ein fremdes WLAN mit
            // derselben Adresse), lieber von aussen, wenn es dort klappt.
            // Sonst gilt die Antwort zu Hause — auch für einen neu
            // aufgesetzten Server, dessen Kennung sich geändert hat.
            if (h.kennung.isNullOrEmpty() || h.kennung == s.kennung || aussenZuerst) {
                zuHause(client, s)
                return Weg(h, false)
            }
            try {
                return Weg(vonAussen(client, s, aussen), true)
            } catch (e: BobcineException) {
                zuHause(client, s)
                return Weg(h, false)
            }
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
        if (aussenZuerst) {
            zuHause(client, s)
            throw daheim
        }
        return try {
            Weg(vonAussen(client, s, aussen), true)
        } catch (e: BobcineException.AndererServer) {
            throw e
        } catch (e: BobcineException) {
            throw daheim
        }
    }

    /**
     * /hello unter der Adresse von aussen: ohne Fingerabdruck und ohne
     * Token. Erst wenn die Kennung stimmt, wird der Client dorthin
     * umgestellt; sonst steht er auf der Adresse zu Hause.
     */
    private fun vonAussen(client: ApiClient, s: GespeicherterServer, aussen: String): Hello {
        val h = try {
            client.helloUnter(aussen, null)
        } catch (e: BobcineException) {
            zuHause(client, s)
            throw e
        }
        if (h.kennung.isNullOrEmpty() || h.kennung != s.kennung) {
            zuHause(client, s)
            throw BobcineException.AndererServer()
        }
        client.weg(aussen, null)
        return h
    }
}
