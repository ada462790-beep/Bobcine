// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package org.bobcine.core

import java.time.Instant

/**
 * Die kleine Verwaltung am Telefon: Zustand, Update, Mediathek prüfen,
 * Protokoll und die Wünsche der Familie. Alles andere bleibt am Computer —
 * der Server lässt ein Telefon an nichts sonst heran (gruppen.go,
 * verwaltungDarf), und Tablets und Fernseher gar nicht.
 */
data class VerwaltungsSperre(
    /** pin, password oder totp — welche Tastatur es braucht. */
    val art: String,
    val entsperrt: Boolean,
    /** none: Das Profil hat keinen Schutz, dann bleibt die Verwaltung zu. */
    val profilSperre: String,
    /** Der Server kennt die kleine Verwaltung (ab 0.1.71). */
    val kleineVerwaltung: Boolean,
) {
    companion object {
        fun from(j: JsonValue?) = VerwaltungsSperre(
            art = j["sperre"].text ?: "none",
            entsperrt = j["entsperrt"].bool ?: false,
            profilSperre = j["profilSperre"].text ?: "none",
            kleineVerwaltung = j["kleineVerwaltung"].bool ?: false,
        )
    }
}

/** GET /admin/overview, soweit das Telefon es zeigt. */
data class VerwaltungsZustand(
    val version: String,
    val laufzeitMs: Long,
    /** Absichtlich grob: 0, 1, 5, 10, 20 oder 50 — nie, wer was schaut. */
    val wiedergaben: Int,
    /** 0 heisst unbekannt. */
    val freiMB: Long,
) {
    companion object {
        fun from(j: JsonValue?) = VerwaltungsZustand(
            version = j["version"].text ?: "",
            laufzeitMs = j["uptimeMs"].long ?: 0,
            wiedergaben = j["load"]["total"].int ?: 0,
            freiMB = j["platz"]["datenMB"].long ?: 0,
        )
    }
}

/** Eine Bibliothek mit dem Stand ihres Durchlaufs. */
data class VerwaltungsBibliothek(
    val id: String,
    val name: String,
    /** movie oder series. */
    val art: String,
    val anzahl: Int,
    val zuletzt: Long?,
    val laeuft: Boolean,
    val wartet: Boolean,
    val fertig: Int,
    val gesamt: Int,
    val erreichbar: Boolean,
    val problem: String?,
) {
    val beschaeftigt: Boolean get() = laeuft || wartet

    /** 0 bis 1 — null, solange die Gesamtzahl fehlt. */
    val anteil: Float? get() = if (laeuft && gesamt > 0) (fertig.toFloat() / gesamt).coerceIn(0f, 1f) else null

    companion object {
        fun from(j: JsonValue?) = VerwaltungsBibliothek(
            id = j.requiredText("id"),
            name = j["name"].text ?: "",
            art = j["kind"].text ?: "",
            anzahl = j["count"].int ?: 0,
            zuletzt = KleineVerwaltung.zeit(j["scannedAt"].text),
            laeuft = j["scanning"].bool ?: false,
            wartet = j["wartet"].bool ?: false,
            fertig = j["stand"]["fertig"].int ?: 0,
            gesamt = j["stand"]["gesamt"].int ?: 0,
            erreichbar = j["erreichbar"].bool ?: true,
            problem = j["problem"].text?.takeIf { it.isNotBlank() },
        )
    }
}

/** Eine Zeile des Server-Protokolls. */
data class Protokollzeile(val at: Long?, val stufe: String, val bereich: String, val text: String) {
    companion object {
        fun from(j: JsonValue?) = Protokollzeile(
            at = KleineVerwaltung.zeit(j["at"].text),
            stufe = j["level"].text ?: "info",
            bereich = j["area"].text ?: "",
            text = j["message"].text ?: "",
        )
    }
}

/** GET /admin/update: was installiert ist, was es Neues gibt, und wie man es einspielt. */
data class UpdateStand(
    val installiert: String,
    val neuer: Boolean,
    val neueste: String?,
    val geprueft: Long?,
    val fehler: String?,
    val laeuft: Boolean,
    val container: Boolean,
    val aktualisierer: Boolean,
    val paket: String,
    val anleitung: String?,
    val aktualisiererCode: String?,
    /** Der letzte Eintrag im Verlauf der Updates. */
    val letztesErgebnis: String?,
    val letzteNotiz: String?,
    /** Woran sich ein neuer Eintrag erkennen lässt — die Zeiten der letzten. */
    val marke: String = "",
) {
    enum class Weg { KEINER, CONTAINER, SELBST }

    /** Ob und wie der Knopf „Jetzt aktualisieren" geht. */
    val weg: Weg get() = when {
        paket.isNotEmpty() || (container && !aktualisierer) -> Weg.KEINER
        container -> Weg.CONTAINER
        else -> Weg.SELBST
    }

    /**
     * Ob das Update, das nach [vorher] begann, gescheitert ist — dann die
     * Notiz dazu, sonst null. Ein alter Fehler im Verlauf zählt nicht.
     */
    fun gescheitertSeit(vorher: UpdateStand?): String? {
        if (laeuft || marke == vorher?.marke) return null
        val code = aktualisiererCode.orEmpty()
        return if (letztesErgebnis == "fehler" || (code.isNotEmpty() && code != "ok"))
            letzteNotiz?.takeIf { it.isNotBlank() } ?: Texte.t(Tx.FEHLER_ALLGEMEIN)
        else null
    }

    companion object {
        fun from(j: JsonValue?): UpdateStand {
            val letzter = j["protokoll"].list.firstOrNull()
            return UpdateStand(
                installiert = j["installiert"].text ?: "",
                neuer = j["neuer"].bool ?: false,
                neueste = j["neueste"]["version"].text,
                geprueft = KleineVerwaltung.zeit(j["geprueft"].text),
                fehler = j["fehler"].text?.takeIf { it.isNotBlank() },
                laeuft = j["laeuft"].bool ?: false,
                container = j["container"].bool ?: false,
                aktualisierer = j["aktualisierer"].bool ?: false,
                paket = j["paket"].text ?: "",
                anleitung = j["anleitung"].text?.takeIf { it.isNotBlank() },
                aktualisiererCode = j["aktualisiererStand"]["code"].text,
                letztesErgebnis = letzter["ergebnis"].text,
                letzteNotiz = letzter["notiz"].text,
                marke = letzter["at"].text.orEmpty() + "|" + j["aktualisiererStand"]["seit"].text.orEmpty(),
            )
        }
    }
}

object KleineVerwaltung {
    /**
     * Ob „Verwaltung" unter „Ich" steht: nur am Telefon — entschieden nach
     * der Geräteart, mit der sich die App anmeldet — und nur für Verwalter.
     */
    fun zeigen(geraeteart: String, konto: Account?): Boolean =
        geraeteart == "phone" && konto?.isAdmin == true

    /** Updates: nur mit den Rechten des Besitzers. */
    fun darfAktualisieren(konto: Account?): Boolean = konto?.isOwner == true || konto?.vollzugriff == true

    /** Was der Server mit dieser Antwort verlangt. */
    enum class Hindernis { GESPERRT, NICHT_HIER, PROFIL_OHNE_SCHUTZ, NICHT_ERLAUBT, ANDERES }

    fun hindernis(e: BobcineException): Hindernis {
        val s = e as? BobcineException.Server ?: return Hindernis.ANDERES
        return when {
            s.status == 423 -> Hindernis.GESPERRT
            s.code == "verwaltung_nur_desktop" -> Hindernis.NICHT_HIER
            s.code == "profil_sperre_fehlt" -> Hindernis.PROFIL_OHNE_SCHUTZ
            s.status == 404 -> Hindernis.NICHT_ERLAUBT
            else -> Hindernis.ANDERES
        }
    }

    /** Die letzte Prüfung über alle Bibliotheken. */
    fun letztePruefung(b: List<VerwaltungsBibliothek>): Long? = b.mapNotNull { it.zuletzt }.maxOrNull()

    /** Welche Wünsche einer Gruppe auf [stand] zu setzen sind — nur, was noch anders ist. */
    fun zuAendern(g: WunschGruppe, stand: String): List<Wish> = g.wuensche.filter { it.state != stand }

    /** Das Protokoll als Text zum Teilen, das Neueste zuerst wie auf der Seite. */
    fun alsText(zeilen: List<Protokollzeile>): String = zeilen.joinToString("\n") { z ->
        listOfNotNull(z.at?.let { Instant.ofEpochMilli(it).toString() }, z.stufe.uppercase(),
            z.bereich.takeIf { it.isNotBlank() }, z.text).joinToString("  ")
    }

    /** RFC 3339 → Millisekunden seit 1970; Unlesbares und das Jahr 1 von Go heissen: keine Angabe. */
    fun zeit(text: String?): Long? = text?.takeIf { !it.startsWith("0001-") }?.let { Zeitpunkt.ms(it) }
}
