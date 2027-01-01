// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package org.bobcine.tv

import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.layout.widthIn
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberUpdatedState
import androidx.compose.runtime.setValue
import androidx.compose.runtime.staticCompositionLocalOf
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.focus.FocusRequester
import androidx.compose.ui.focus.focusRequester
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.compose.LocalLifecycleOwner
import androidx.lifecycle.repeatOnLifecycle
import kotlinx.coroutines.delay
import org.bobcine.core.Versuch

/** So lange darf ein Ladekreis allein stehen — wie am Telefon. */
internal const val GEDULD_MS = 4_500L

private val PAUSEN = longArrayOf(2_000, 5_000, 15_000, 30_000)

/** Wie es um die Verbindung steht, für jede Seite darunter. */
internal class TvVerbindung(val weg: Boolean, val wiederDa: Int, val erneut: () -> Unit, val nachsehen: suspend () -> Unit)

internal val LocalTvVerbindung = staticCompositionLocalOf<TvVerbindung?> { null }

/** Solange sichtbar: nach einer Pause wieder versuchen, immer seltener. */
@Composable
internal fun TvVonSelbstVersuchen(versuchen: suspend () -> Unit) {
    val besitzer = LocalLifecycleOwner.current
    val jetzt by rememberUpdatedState(versuchen)
    LaunchedEffect(besitzer) {
        var zurueck = false
        besitzer.repeatOnLifecycle(Lifecycle.State.STARTED) {
            if (zurueck) jetzt()
            zurueck = true
            var i = 0
            while (true) {
                delay(PAUSEN[minOf(i++, PAUSEN.lastIndex)])
                jetzt()
            }
        }
    }
}

/** „Dein Server ist nicht erreichbar" — Wortlaut wie am Telefon. Am
 *  Fernseher gibt es keine Downloads, dafür gleich die anderen Server. */
@Composable
internal fun TvUnerreichbar(versucht: List<Versuch>, hinweis: String? = null, onErneut: () -> Unit, onServer: (() -> Unit)? = null) {
    val anfang = remember { FocusRequester() }
    LaunchedEffect(Unit) { delay(120); runCatching { anfang.requestFocus() } }
    Mitte {
        Column(Modifier.widthIn(max = 860.dp), horizontalAlignment = Alignment.CenterHorizontally) {
            Text(tx(R.string.server_unerreichbar), fontSize = 36.sp, fontWeight = FontWeight.Bold, textAlign = TextAlign.Center)
            Spacer(Modifier.height(12.dp))
            Text(hinweis ?: tx(R.string.server_unerreichbar_text), color = Tv.label2, fontSize = 20.sp, textAlign = TextAlign.Center)
            if (versucht.isNotEmpty()) {
                Spacer(Modifier.height(18.dp))
                // Dieselbe Stelle mit http und https ist hier eine Zeile.
                versucht.distinctBy { Triple(it.aussen, it.adresse.substringAfter("://"), it.grund) }.forEach { v ->
                    Text(tx(if (v.aussen) R.string.unterwegs_x else R.string.zu_hause_x, v.adresse.substringAfter("://")) + " – " + v.text,
                         color = Tv.label3, fontSize = 17.sp, textAlign = TextAlign.Center, modifier = Modifier.padding(vertical = 2.dp))
                }
            }
            Spacer(Modifier.height(28.dp))
            Row {
                // Bleibt immer wählbar: Ein gesperrter Knopf verlöre den Fokus.
                TvButton(tx(R.string.erneut_versuchen), Modifier.focusRequester(anfang)) { onErneut() }
                if (onServer != null) {
                    Spacer(Modifier.width(16.dp))
                    TvButton(tx(R.string.anderer_server)) { onServer() }
                }
            }
        }
    }
}

/** Die Meldung einer Seite, die nicht laden konnte. Kommt der Server
 *  wieder, lädt sie von selbst. */
@Composable
internal fun TvFehler(text: String, onNochmal: (() -> Unit)?) {
    val v = LocalTvVerbindung.current
    Column(horizontalAlignment = Alignment.CenterHorizontally) {
        if (v?.weg == true) {
            Text(tx(R.string.server_unerreichbar), fontSize = 26.sp, fontWeight = FontWeight.Bold, textAlign = TextAlign.Center)
            Spacer(Modifier.height(8.dp))
            Text(tx(R.string.server_unerreichbar_text), color = Tv.label2, fontSize = 18.sp, textAlign = TextAlign.Center)
        } else {
            Text(text, color = Tv.bad, fontSize = 20.sp, textAlign = TextAlign.Center)
        }
        if (onNochmal != null) {
            Spacer(Modifier.height(20.dp))
            TvButton(tx(R.string.erneut_versuchen)) { v?.erneut?.invoke(); onNochmal() }
        }
    }
    TvNeuWennWiederDa(true, onNochmal)
}

/** Lädt neu, sobald der Server wieder da ist — falls gerade ein Fehler steht. */
@Composable
internal fun TvNeuWennWiederDa(fehler: Boolean, onNochmal: (() -> Unit)?) {
    val v = LocalTvVerbindung.current
    val anfangs = remember { v?.wiederDa }
    LaunchedEffect(v?.wiederDa) { if (v?.wiederDa != anfangs && fehler) onNochmal?.invoke() }
}

/** Ein Ladekreis, der nicht stumm bleibt, wenn es lange dauert. */
@Composable
internal fun TvKreis() {
    var lange by remember { mutableStateOf(false) }
    val v = LocalTvVerbindung.current
    // Lädt es auffällig lange: Ist überhaupt noch jemand da?
    LaunchedEffect(Unit) { delay(2_000); v?.nachsehen?.invoke() }
    LaunchedEffect(Unit) { delay(GEDULD_MS); lange = true }
    Column(horizontalAlignment = Alignment.CenterHorizontally) {
        CircularProgressIndicator(color = Tv.label2)
        if (v?.weg == true) {
            Spacer(Modifier.height(18.dp))
            Text(tx(R.string.server_unerreichbar), fontSize = 26.sp, fontWeight = FontWeight.Bold)
            Spacer(Modifier.height(6.dp))
            Text(tx(R.string.server_unerreichbar_text), color = Tv.label2, fontSize = 18.sp)
        } else if (lange) {
            Spacer(Modifier.height(18.dp))
            Text(tx(R.string.dauert_laenger), color = Tv.label2, fontSize = 18.sp)
        }
    }
}
