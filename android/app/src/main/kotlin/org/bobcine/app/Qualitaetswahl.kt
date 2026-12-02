// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package org.bobcine.app

import android.content.Context
import org.bobcine.core.Qualitaet

/**
 * Die gewählte Stufe unter „Qualität" im Player — für dieses Gerät, nicht
 * fürs Konto (wie im Browser in localStorage). Kein Geheimnis, darum in
 * den gewöhnlichen Einstellungen der App.
 */
internal object Qualitaetswahl {
    private const val DATEI = "bobcine-geraet"
    private const val SCHLUESSEL = "qualitaet"

    fun lesen(context: Context): String =
        context.getSharedPreferences(DATEI, Context.MODE_PRIVATE).getString(SCHLUESSEL, null) ?: Qualitaet.AUTO

    fun merken(context: Context, id: String) {
        context.getSharedPreferences(DATEI, Context.MODE_PRIVATE).edit().putString(SCHLUESSEL, id).apply()
    }
}
