// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package org.bobcine.app

import android.content.Context
import androidx.annotation.OptIn
import androidx.media3.common.util.UnstableApi
import androidx.media3.datasource.DefaultDataSource
import androidx.media3.datasource.okhttp.OkHttpDataSource
import androidx.media3.exoplayer.source.DefaultMediaSourceFactory
import androidx.media3.exoplayer.source.MediaSource
import okhttp3.Call
import okhttp3.OkHttpClient
import okhttp3.Request
import org.bobcine.core.ApiClient
import org.bobcine.core.Pinnen

/**
 * Aufrufe über OkHttp, die beim eigenen Server das festgenagelte
 * Zertifikat gelten lassen (Pinnen.kt) — für Bildlader und Abspieler.
 *
 * Beide holen ihre Adressen selbst, an [ApiClient] vorbei. Ohne das hier
 * schlugen bei einem Server mit eigenem Zertifikat alle Poster und jeder
 * Film fehl, obwohl die Anmeldung geklappt hatte. Welche Adresse die
 * Prüfung bekommt, entscheidet [ApiClient.pruefungFuer]: nur der eigene
 * Server, nur verschlüsselt. Alles andere läuft über [basis], mit der
 * üblichen Prüfung gegen die Wurzelzertifikate des Geräts.
 */
internal class GepinnteAufrufe(
    private val basis: OkHttpClient,
    private val client: () -> ApiClient?,
) : Call.Factory {

    /** Der zuletzt gebaute Client samt der Prüfung, für die er gilt. */
    @Volatile private var zuletzt: Pair<Pinnen.Pruefer, OkHttpClient>? = null

    override fun newCall(request: Request): Call = fuer(request.url.toString()).newCall(request)

    private fun fuer(adresse: String): OkHttpClient {
        val p = client()?.pruefungFuer(adresse) ?: return basis
        zuletzt?.let { (alt, ok) -> if (alt === p) return ok }
        // newBuilder teilt Verbindungen, Fäden und Abfänger mit [basis].
        val ok = basis.newBuilder()
            .sslSocketFactory(p.fabrik, p.vertrauen)
            .hostnameVerifier(p.namenspruefung)
            .build()
        zuletzt = p to ok
        return ok
    }
}

/**
 * Woher der Abspieler seine Daten holt. Ohne festgenageltes Zertifikat
 * alles wie gewohnt (ExoPlayers eigener HTTP-Zugang); mit einem über
 * [GepinnteAufrufe]. Dateien auf dem Gerät (Downloads) gehen in beiden
 * Fällen.
 */
@OptIn(UnstableApi::class)
internal fun abspielQuelle(context: Context, client: ApiClient): MediaSource.Factory {
    if (client.pruefungFuer(client.baseUrl) == null) return DefaultMediaSourceFactory(context)
    val http = OkHttpDataSource.Factory(GepinnteAufrufe(OkHttpClient()) { client })
    return DefaultMediaSourceFactory(DefaultDataSource.Factory(context, http))
}
