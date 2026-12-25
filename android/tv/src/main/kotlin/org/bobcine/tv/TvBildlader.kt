// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package org.bobcine.tv

import android.content.Context
import coil.ImageLoader
import okhttp3.Interceptor
import okhttp3.OkHttpClient
import okhttp3.Response
import org.bobcine.core.ApiClient
import org.bobcine.core.bildSpeicherSchluessel

/**
 * Der Bildlader des Fernsehers für alle Poster, Standbilder und Profilbilder.
 *
 * Die Bildadressen tragen den Medienschlüssel (?key=…). Der lebt beim
 * Server nur im Arbeitsspeicher: Nach einem Neustart des Servers — oder
 * wenn der Fernseher eine Nacht im Standby war — antwortet er auf jeden
 * Schlüssel mit 401. Dann holt dieser Lader einmal einen neuen und
 * versucht dasselbe Bild noch einmal, statt eine Wand leerer Kacheln zu
 * zeigen. Einmal, nicht öfter: Hilft der neue Schlüssel nicht, liegt es
 * nicht am Schlüssel.
 *
 * [client] liefert den Client der App, sobald es einen gibt — gefragt wird
 * erst beim ersten 401, nicht beim Bauen des Laders.
 */
internal fun bobcineBildlader(context: Context, client: () -> ApiClient?): ImageLoader =
    ImageLoader.Builder(context)
        // Über GepinnteAufrufe: bei einem Server mit eigenem Zertifikat
        // gilt das festgenagelte auch für die Bilder.
        .callFactory {
            GepinnteAufrufe(OkHttpClient.Builder()
                .addInterceptor(SchluesselErneuern(client))
                .build(), client)
        }
        .components { add(OhneSchluesselMerken(client)) }
        .build()

/**
 * Bilder unter ihrer Adresse ohne Medienschlüssel merken (Speicher und
 * Platte) — der Schlüssel wechselt, das Bild nicht. Siehe [bildSpeicherSchluessel].
 */
private class OhneSchluesselMerken(private val client: () -> ApiClient?) : coil.intercept.Interceptor {
    override suspend fun intercept(chain: coil.intercept.Interceptor.Chain): coil.request.ImageResult {
        val anfrage = chain.request
        val adresse = anfrage.data as? String
        if (adresse == null || anfrage.memoryCacheKey != null) return chain.proceed(anfrage)
        // Nach einem Wechsel zwischen zu Hause und von aussen (Aussenweg):
        // eine Adresse, die noch mit dem alten Weg gebaut wurde, geht über
        // den neuen — sonst blieben die Bilder leer, bis die Ansicht neu
        // zeichnet. Gemerkt wird unter dem Weg zu Hause: ein Bild, das schon
        // da ist, kommt nicht über die mobilen Daten noch einmal.
        val c = client()
        val jetzt = c?.aufAktuellenWeg(adresse) ?: adresse
        if ("key=" !in jetzt && jetzt == adresse && (c == null || c.kanonisch(jetzt) == jetzt)) return chain.proceed(anfrage)
        val schluessel = bildSpeicherSchluessel(c?.kanonisch(jetzt) ?: jetzt)
        return chain.proceed(anfrage.newBuilder()
            .data(jetzt)
            .memoryCacheKey(schluessel)
            .diskCacheKey(schluessel)
            .build())
    }
}

private class SchluesselErneuern(private val client: () -> ApiClient?) : Interceptor {
    override fun intercept(chain: Interceptor.Chain): Response {
        val anfrage = chain.request()
        val antwort = chain.proceed(anfrage)
        if (antwort.code != 401) return antwort
        val c = client() ?: return antwort
        // Läuft schon auf einem Hintergrundfaden des Laders — hier darf
        // blockiert werden.
        val neu = c.nachAbgelaufenemSchluessel(anfrage.url.toString()) ?: return antwort
        antwort.close()
        return chain.proceed(anfrage.newBuilder().url(neu).build())
    }
}
