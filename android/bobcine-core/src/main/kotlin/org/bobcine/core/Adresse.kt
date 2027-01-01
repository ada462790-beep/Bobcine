// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package org.bobcine.core

import java.net.InetAddress
import java.net.URI

/** Was an einer Adresse abzulesen ist: eigenes Netz oder Internet, und
 *  welche Stellen gemeint sein können, wenn jemand nur einen Namen tippt. */
object Adresse {
    private val EIGENE_ENDUNGEN = listOf(".local", ".lan", ".home", ".internal", ".home.arpa", ".localdomain",
                                         ".fritz.box", ".intranet", ".private")

    fun host(adresse: String): String =
        try { URI(adresse).host?.trim('[', ']') } catch (e: Exception) { null } ?: ""

    /** Eine IP des eigenen Netzes oder eines VPN (auch Tailscale) — dorthin
     *  darf es http sein. Ein Name nur, wenn er zu Tailscale gehört. */
    fun privat(host: String): Boolean {
        val h = host.lowercase().trimEnd('.')
        if (h.endsWith(".ts.net")) return true
        ipv4(h)?.let { return privat4(it) }
        // fd00::/8 — und nichts anderes, was wie eine IPv6 aussieht.
        return h.contains(':') && (h.startsWith("fd"))
    }

    private fun ipv4(h: String): List<Int>? =
        h.split('.').takeIf { it.size == 4 }?.map { t -> t.toIntOrNull()?.takeIf { it in 0..255 && t.length <= 3 } ?: return null }

    private fun privat4(b: List<Int>): Boolean =
        b[0] == 10 || (b[0] == 172 && b[1] in 16..31) || (b[0] == 192 && b[1] == 168) || (b[0] == 100 && b[1] in 64..127)

    /** Sieht nach zu Hause aus: private IP, kein Punkt, eine Endung fürs Heimnetz. */
    fun zuHause(host: String): Boolean {
        val h = host.lowercase().trimEnd('.')
        return privat(h) || h == "localhost" || h.startsWith("127.") || h == "::1" || !h.contains('.') && !h.contains(':') ||
            EIGENE_ENDUNGEN.any { h.endsWith(it) }
    }

    /** Zeigt der Name ins eigene Netz? Blockiert (fragt den Namensdienst). */
    fun loestPrivatAuf(host: String): Boolean =
        try {
            InetAddress.getAllByName(host).let { a ->
                a.isNotEmpty() && a.all { it.isSiteLocalAddress || it.isLoopbackAddress || it.isLinkLocalAddress || privat(it.hostAddress.orEmpty().substringBefore('%')) }
            }
        } catch (e: Exception) {
            false
        }

    /**
     * Die Stellen, die gemeint sein können, die beste zuerst. Mit Schema
     * zuerst genau das, dann dieselbe Stelle mit dem anderen; ohne Schema zu
     * Hause http vor https, im Internet nur https — und http ganz am Ende,
     * bloss um zu erfahren, was der Server dazu sagt ([nurFragen]).
     */
    fun kandidaten(eingabe: String): List<String> {
        val text = eingabe.trim()
        val normal = ApiClient.normalizeAddress(text) ?: return emptyList()
        val u = URI(normal)
        val h = if (u.host.contains(':') && !u.host.startsWith("[")) "[${u.host}]" else u.host
        val getippt = try { URI(if (text.contains("://")) text else "http://$text").port } catch (e: Exception) { -1 }
        val heim = zuHause(host(normal))
        if (text.contains("://")) {
            val anderes = if (normal.startsWith("https://")) "http://$h:${if (getippt > 0) getippt else 8097}"
                          else "https://$h:${if (getippt > 0) getippt else 8097}"
            return listOf(normal, anderes).distinct()
        }
        val port = if (getippt > 0) getippt else 8097
        return if (heim) listOf("http://$h:$port", "https://$h:$port")
               else if (getippt > 0) listOf("https://$h:$port", "http://$h:$port")
               else listOf("https://$h:8097", "https://$h", "http://$h:8097")
    }
}
