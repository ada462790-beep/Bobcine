// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package org.bobcine.core

/**
 * Die Adressen, die „Über Bobcine" nennt — an einer Stelle für Handy und
 * Fernseher. Keine Sätze, darum nicht in Texte.kt; aber auch nicht über
 * die Oberflächen verstreut, wo zwei Abschriften auseinanderlaufen.
 *
 * Die Apps rufen keine davon von selbst auf: Das Handy öffnet sie erst auf
 * einen Tipp im Browser, der Fernseher zeigt sie nur an.
 */
object Verweise {
    /** Die Webseite des Projekts. */
    const val WEBSEITE = "https://bobcine.com"

    /** Die Lizenz, wie sie jeder Veröffentlichung beiliegt. */
    const val LIZENZ = "https://github.com/ada462790-beep/Bobcine/releases/latest/download/LICENSE.txt"

    /** Das Projekt auf GitHub — wo die Lizenz liegt, kurz genug zum Anzeigen. */
    const val PROJEKT = "https://github.com/ada462790-beep/Bobcine"

    /** Eine Adresse zum Anzeigen: ohne „https://" und ohne Schrägstrich am Ende. */
    fun anzeige(adresse: String): String =
        adresse.removePrefix("https://").removePrefix("http://").trimEnd('/')
}
