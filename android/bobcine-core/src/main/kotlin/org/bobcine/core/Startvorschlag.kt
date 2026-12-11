// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package org.bobcine.core

import kotlin.random.Random

/**
 * Der Vorschlag oben auf der Startseite — wie im Browser (app.js:
 * heldWahl, HELD_QUELLEN): ein Film oder eine Serie, die man noch nicht
 * angefangen hat, statt der Folge, die ohnehin unter „Weiterschauen" steht.
 *
 * Der Reihe nach aus „Für dich", „Gut bewertet", „Neu dazugekommen",
 * „Noch nicht angefangen"; nur Titel mit grossem Bild (Hintergrund).
 * Gewählt wird zufällig unter den ersten acht — und behalten, solange die
 * App läuft und der Titel noch passt: Neu laden (etwa nach einem Film)
 * wechselt ihn nicht. Ohne passenden Titel null — dann bleibt es beim
 * ersten Titel der ersten Reihe, wie bisher.
 *
 * Steht hier, damit Telefon und Fernseher dasselbe wählen und Tests.kt es
 * ohne Gerät prüfen kann.
 */
object Startvorschlag {

    /** Die Reihen, aus denen gewählt wird — in dieser Reihenfolge. */
    val QUELLEN = listOf("fuerdich", "top", "new", "unberuehrt")

    /** Unter so vielen passenden Titeln einer Reihe wird gelost. */
    const val KANDIDATEN = 8

    /** Der Vorschlag und die Überschrift seiner Reihe (vom Server schon übersetzt). */
    data class Wahl(val item: Item, val quelle: String)

    /** Der zuletzt gewählte Titel — für die ganze App, solange sie läuft. */
    @Volatile private var gemerkt: String? = null

    /**
     * Wählen und merken. Wer die Startseite neu lädt, bekommt denselben
     * Titel wieder, solange er noch unter den Kandidaten ist.
     */
    fun waehlen(rows: List<HomeRow>, zufall: Random = Random.Default): Wahl? {
        val wahl = waehlen(rows, gemerkt, zufall) ?: return null
        gemerkt = wahl.item.id
        return wahl
    }

    /** Ohne Gedächtnis: [bisher] gewinnt, wenn er noch unter den Kandidaten der ersten passenden Reihe ist. */
    fun waehlen(rows: List<HomeRow>, bisher: String?, zufall: Random): Wahl? {
        val imWeiter = rows.firstOrNull { it.key == "resume" }?.items.orEmpty()
            .flatMap { listOfNotNull(it.id, it.seriesId) }.toSet()
        for (key in QUELLEN) {
            val reihe = rows.firstOrNull { it.key == key } ?: continue
            val kandidaten = reihe.items.filter { passt(it, imWeiter) }.distinctBy { it.id }.take(KANDIDATEN)
            if (kandidaten.isEmpty()) continue
            val item = kandidaten.firstOrNull { it.id == bisher } ?: kandidaten[zufall.nextInt(kandidaten.size)]
            return Wahl(item, reihe.title)
        }
        return null
    }

    /** Ein Film oder eine Serie mit Hintergrund, nicht angefangen, nicht gesehen, nicht in „Weiterschauen". */
    fun passt(item: Item, imWeiter: Set<String>): Boolean =
        (item.kind == "movie" || item.kind == "series") && !item.backdrop.isNullOrBlank() &&
            !item.finished && item.progress <= 0.0 && item.gesehen <= 0 && item.id !in imWeiter

    /** Nur für Tests und den Wechsel von Server oder Profil. */
    fun vergessen() { gemerkt = null }
}
