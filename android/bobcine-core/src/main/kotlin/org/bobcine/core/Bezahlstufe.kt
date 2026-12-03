// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package org.bobcine.core

/**
 * Bobcine Plus und Pro (Server: api/lizenz.go). Ist eine Funktion auf dem
 * Server nicht freigeschaltet, antwortet er mit HTTP 402 und dem Code
 * „plus_noetig" oder „pro_noetig".
 *
 * Die Apps auf Handy und Fernseher sagen dazu nur einen neutralen Satz:
 * Die Funktion gehört zu Plus oder Pro, der Besitzer kann sie freischalten.
 * Bewusst ohne Preise, ohne Link und ohne Kaufknopf — die Regeln von
 * Google Play erlauben keinen Verweis auf einen Kauf ausserhalb des Stores,
 * und verwaltet wird ohnehin nur am Computer.
 */
object Bezahlstufe {
    const val STATUS = 402
    const val PLUS_NOETIG = "plus_noetig"
    const val PRO_NOETIG = "pro_noetig"

    /** Der Satz zur Antwort des Servers — null, wenn es keine solche ist. */
    fun meldung(status: Int, code: String?): String? = when {
        status != STATUS -> null
        code == PRO_NOETIG -> Texte.t(Tx.PRO_NOETIG)
        code == PLUS_NOETIG -> Texte.t(Tx.PLUS_NOETIG)
        else -> null
    }

    /** Gehört der Fehler zu einer fehlenden Stufe? */
    fun istStufe(e: Throwable?): Boolean =
        (e as? BobcineException.Server)?.let { it.status == STATUS && (it.code == PLUS_NOETIG || it.code == PRO_NOETIG) } == true
}
