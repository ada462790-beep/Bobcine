// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package org.bobcine.app

import androidx.compose.foundation.layout.*
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import org.bobcine.core.*

/**
 * Das eigene Konto löschen (POST /me/loeschen).
 *
 * Wer ein Konto in der App anlegen kann, muss es dort auch löschen können.
 * Bestätigt wird mit PIN oder Passwort; ein Profil ohne Schutz tippt das
 * Wort „LÖSCHEN". Der Besitzer und Kinderprofile sehen die Zeile
 * ausgegraut, mit dem Grund darunter — der Server lehnt beides ohnehin ab.
 * Danach geht es wie beim Abmelden zurück zur Profilauswahl.
 */
fun kontoLoeschenGesperrt(a: Account): Boolean = a.isOwner || a.isKid

/** Der Hinweis unter „Konto löschen": was geht, oder warum nicht. */
@Composable
fun kontoLoeschenHinweis(a: Account): String = when {
    a.isOwner -> tx(R.string.konto_loeschen_besitzer)
    a.isKid -> tx(R.string.konto_loeschen_kind)
    else -> tx(R.string.konto_loeschen_hinweis)
}

@Composable
fun KontoLoeschenDialog(model: BobcineViewModel, a: Account, onDismiss: () -> Unit) {
    val art = a.lockKind
    val wort = tx(R.string.loeschen_wort)
    var eingabe by remember { mutableStateOf("") }
    var fehler by remember { mutableStateOf<String?>(null) }
    var sendet by remember { mutableStateOf(false) }
    val scope = rememberCoroutineScope()
    val allgemein = tx(R.string.das_hat_nicht_geklappt)
    val context = androidx.compose.ui.platform.LocalContext.current

    fun senden() {
        if (sendet || eingabe.isBlank()) return
        sendet = true
        val serverId = model.aktiverServer?.id
        scope.launch {
            val meldung = withContext(Dispatchers.IO) {
                try {
                    if (art == "none") model.client.kontoLoeschen("", eingabe)
                    else model.client.kontoLoeschen(eingabe, "")
                    // Die Downloads dieses Profils gehören zum Konto — ohne
                    // es zeigt sie keine Liste mehr an.
                    serverId?.let { DownloadAblage.alleEntfernen(context, it, a.id) }
                    null
                } catch (e: BobcineException) {
                    // Der Server sagt in der Sprache des Profils, was nicht
                    // stimmt (falsche PIN, zu viele Versuche, Besitzer).
                    e.message ?: allgemein
                }
            }
            sendet = false
            if (meldung == null) {
                onDismiss()
                // Das Token gilt nicht mehr: erst vergessen, dann abmelden —
                // sonst fragte das Abmelden den Server mit einem toten Token.
                model.client.signOut()
                model.signOut()
            } else {
                fehler = meldung
                eingabe = ""
            }
        }
    }

    AlertDialog(
        onDismissRequest = { if (!sendet) onDismiss() },
        title = { Text(tx(R.string.konto_loeschen_frage)) },
        text = {
            Column(verticalArrangement = Arrangement.spacedBy(12.dp)) {
                Text(tx(R.string.konto_loeschen_text), color = Bobcine.label2)
                Text(tx(R.string.konto_loeschen_unumkehrbar), color = Bobcine.bad, fontWeight = FontWeight.SemiBold,
                     fontSize = 13.sp)
                Field(
                    when (art) {
                        "pin" -> tx(R.string.zur_bestaetigung_pin)
                        "password" -> tx(R.string.zur_bestaetigung_passwort)
                        else -> tx(R.string.zur_bestaetigung_wort, wort)
                    },
                    eingabe, { eingabe = it; fehler = null },
                    secret = art != "none",
                    onFertig = { senden() },
                    pin = art == "pin")
                fehler?.let { Text(it, color = Bobcine.bad, fontSize = 14.sp) }
            }
        },
        confirmButton = {
            if (sendet) CircularProgressIndicator(color = Bobcine.label2, modifier = Modifier.size(24.dp))
            else TextButton(onClick = { senden() }, enabled = eingabe.isNotBlank()) {
                Text(tx(R.string.konto_loeschen), color = if (eingabe.isNotBlank()) Bobcine.bad else Bobcine.label3)
            }
        },
        dismissButton = {
            TextButton(onClick = onDismiss, enabled = !sendet) { Text(tx(R.string.abbrechen)) }
        },
        containerColor = Color(0xFF16161A))
}
