// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package org.bobcine.app

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.widthIn
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.CloudOff
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.Icon
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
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
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.compose.LocalLifecycleOwner
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.lifecycle.repeatOnLifecycle
import kotlinx.coroutines.delay
import org.bobcine.core.Versuch

/** So lange darf ein Ladekreis allein stehen — danach steht da, was los ist. */
const val GEDULD_MS = 4_500L

/** Ab hier sieht die App nach, ob überhaupt noch jemand da ist. */
private const val NACHSEHEN_MS = 2_000L

/** Die Pausen, in denen es die App ohne Server von selbst wieder versucht. */
private val PAUSEN = longArrayOf(2_000, 5_000, 15_000, 30_000)

/**
 * Wie es um die Verbindung steht, für jede Seite darunter: ob der Server
 * gerade fehlt, was dann zu tun ist, und wie oft er schon wiederkam (daran
 * laden Seiten mit einem Fehler von selbst neu).
 */
class Verbindung(val weg: Boolean, val wiederDa: Int, val erneut: () -> Unit, val onDownloads: () -> Unit,
                 /** Nachsehen, ob der Server noch da ist, wenn eine Seite lange lädt. */
                 val nachsehen: suspend () -> Unit)

val LocalVerbindung = staticCompositionLocalOf<Verbindung?> { null }

/** Solange sichtbar: erst nach einer Pause, dann immer seltener. Kommt die
 *  App aus dem Hintergrund zurück, gleich. */
@Composable
fun VonSelbstVersuchen(versuchen: suspend () -> Unit) {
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

/**
 * „Dein Server ist nicht erreichbar": welche Wege es gab und woran jeder
 * scheiterte, und was jetzt geht. Derselbe Wortlaut wie auf dem iPhone.
 */
@Composable
fun Unerreichbar(
    versucht: List<Versuch>,
    hinweis: String? = null,
    onErneut: () -> Unit,
    onDownloads: (() -> Unit)?,
    onServer: (() -> Unit)? = null,
) {
    // Der Knopf zeigt, dass etwas geschieht — aber nie länger als die Geduld.
    var sucht by remember { mutableStateOf(0) }
    LaunchedEffect(sucht) { if (sucht > 0) { delay(GEDULD_MS); sucht = 0 } }
    Icon(Icons.Outlined.CloudOff, null, tint = Bobcine.label3, modifier = Modifier.size(44.dp))
    Spacer(Modifier.height(16.dp))
    Text(tx(R.string.server_unerreichbar), fontSize = 22.sp, fontWeight = FontWeight.Bold, textAlign = TextAlign.Center,
         modifier = Modifier.semantics { heading() })
    Spacer(Modifier.height(8.dp))
    Text(hinweis ?: tx(R.string.server_unerreichbar_text), color = Bobcine.label2, fontSize = 15.sp, textAlign = TextAlign.Center)
    if (versucht.isNotEmpty()) {
        Spacer(Modifier.height(16.dp))
        // Dieselbe Stelle mit http und https ist hier eine Zeile.
        versucht.distinctBy { Triple(it.aussen, it.adresse.substringAfter("://"), it.grund) }.forEach { v ->
            Text(tx(if (v.aussen) R.string.unterwegs_x else R.string.zu_hause_x, v.adresse.substringAfter("://")) + " – " + v.text,
                 color = Bobcine.label3, fontSize = 13.sp, textAlign = TextAlign.Center, modifier = Modifier.padding(vertical = 2.dp))
        }
    }
    Spacer(Modifier.height(22.dp))
    PrimaryButton(tx(R.string.erneut_versuchen), enabled = sucht == 0, modifier = Modifier.heightIn(min = 48.dp)) { sucht++; onErneut() }
    if (onDownloads != null) {
        Spacer(Modifier.height(10.dp))
        QuietButton(tx(R.string.zu_den_downloads), modifier = Modifier.heightIn(min = 48.dp), onClick = onDownloads)
    }
    if (onServer != null) {
        Spacer(Modifier.height(4.dp))
        TextButton(onClick = onServer) { Text(tx(R.string.anderer_server), color = Bobcine.label2) }
    }
}

/**
 * Ein Ladekreis, der nicht ewig allein bleibt: Dauert es länger als sonst,
 * steht darunter, dass der Server langsam antwortet, und was man tun kann.
 * Zu Ende kommt jede Anfrage von selbst — spätestens mit ihrer Frist.
 */
@Composable
fun Laden(modifier: Modifier = Modifier, onErneut: (() -> Unit)? = null) {
    var lange by remember { mutableStateOf(false) }
    val v = LocalVerbindung.current
    LaunchedEffect(Unit) { delay(NACHSEHEN_MS); v?.nachsehen?.invoke() }
    LaunchedEffect(Unit) { delay(GEDULD_MS); lange = true }
    if (v?.weg == true) {
        Column(modifier.fillMaxWidth().padding(horizontal = 28.dp), Arrangement.Center, Alignment.CenterHorizontally) {
            Unerreichbar(emptyList(), onErneut = { v.erneut(); onErneut?.invoke() }, onDownloads = v.onDownloads)
        }
        return
    }
    Column(modifier.fillMaxWidth(), Arrangement.Center, Alignment.CenterHorizontally) {
        CircularProgressIndicator(color = Bobcine.label2)
        if (lange) {
            Spacer(Modifier.height(18.dp))
            Text(tx(R.string.dauert_laenger), color = Bobcine.label2, textAlign = TextAlign.Center)
            if (onErneut != null) {
                Spacer(Modifier.height(14.dp))
                QuietButton(tx(R.string.erneut_versuchen), onClick = { lange = false; onErneut() })
            }
            if (v != null) {
                Spacer(Modifier.height(8.dp))
                QuietButton(tx(R.string.zu_den_downloads), onClick = v.onDownloads)
            }
        }
    }
}

/**
 * Die Seite statt der Serverliste, wenn der gewählte Server nicht
 * antwortet — und statt des Ladekreises beim Start, wenn es zu lange dauert
 * (dann ist [versucht] noch leer, und die Suche läuft weiter).
 */
@Composable
fun UnerreichbarSeite(model: BobcineViewModel, versucht: List<Versuch>, hinweis: String?, onDownloads: () -> Unit, onServer: (() -> Unit)?) {
    if (versucht.isNotEmpty()) VonSelbstVersuchen { model.stillVerbinden() }
    MittigeSeite {
        Unerreichbar(versucht, hinweis, onErneut = { model.nebenbei { model.stillVerbinden() } },
                     onDownloads = onDownloads, onServer = onServer)
    }
}

/** Angemeldet, und der Server fehlt: im Hintergrund weiter suchen. */
@Composable
fun VerbindungHalten(model: BobcineViewModel) {
    val weg by model.serverWeg.collectAsStateWithLifecycle()
    if (weg) VonSelbstVersuchen { model.wiederVerbinden() }
}
