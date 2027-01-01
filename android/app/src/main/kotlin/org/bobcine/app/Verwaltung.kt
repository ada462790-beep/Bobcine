// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package org.bobcine.app

import android.content.Intent
import androidx.activity.compose.BackHandler
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Lock
import androidx.compose.material.icons.filled.SaveAlt
import androidx.compose.material.icons.filled.Share
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.compose.LifecycleEventEffect
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import org.bobcine.core.*
import java.time.Instant
import java.time.ZoneId
import java.time.format.DateTimeFormatter
import java.time.format.FormatStyle

/**
 * Die kleine Verwaltung am Telefon: sehen, ob alles läuft, ein Update
 * einspielen, die Mediathek prüfen, das Protokoll lesen und Wünsche der
 * Familie beantworten. Nichts, was löscht oder am Aufbau etwas ändert —
 * das bleibt am Computer.
 *
 * Was ein Telefon darf, entscheidet der Server (gruppen.go); er verlangt
 * dafür immer PIN, Passwort oder Code. Das Token danach liegt nur im
 * Arbeitsspeicher ([ApiClient.verwaltungOeffnen]).
 */
@Composable
internal fun VerwaltungScreen(model: BobcineViewModel, onBack: () -> Unit, onSperre: () -> Unit) {
    val scope = rememberCoroutineScope()
    val v = remember { VerwaltungsZentrale(model) }
    var seite by rememberSaveable { mutableStateOf(Seite.HAUPT) }
    OhneVorschaubild()
    LaunchedEffect(Unit) { v.nachsehen() }
    // Hier geladen, nicht im Formular: Das verschwindet mit dem Aufschliessen,
    // und mit ihm bräche alles ab, was es angestossen hat.
    val aufgeschlossen = v.zugang == Zugang.Offen
    LaunchedEffect(aufgeschlossen) { if (aufgeschlossen) v.nachOeffnen() }
    // War die App lange weg, ist wieder zugeschlossen (MainActivity.onStart) —
    // dann soll auch nicht mehr dastehen, was zuletzt zu sehen war.
    LifecycleEventEffect(Lifecycle.Event.ON_START) {
        if (v.zugang == Zugang.Offen && !model.client.verwaltungOffen) scope.launch { v.nachsehen() }
    }
    BackHandler(enabled = seite != Seite.HAUPT) { seite = Seite.HAUPT }

    SchmaleSeite {
        when (val z = v.zugang) {
            Zugang.Laedt, is Zugang.Zu -> LazyColumn(contentPadding = SeitenRand) {
                item { SeitenKopf(tx(R.string.verwaltung), onBack) }
                item {
                    if (z is Zugang.Zu) Column(Modifier.fillMaxWidth().padding(vertical = 40.dp, horizontal = 8.dp),
                                               horizontalAlignment = Alignment.CenterHorizontally) {
                        Icon(Icons.Filled.Lock, null, tint = Bobcine.label3, modifier = Modifier.size(40.dp))
                        Spacer(Modifier.height(14.dp))
                        Text(z.grund, color = Bobcine.label2, textAlign = TextAlign.Center)
                        Spacer(Modifier.height(18.dp))
                        if (z.schutzFehlt) PrimaryButton(tx(R.string.profil_schuetzen), onClick = onSperre)
                        else QuietButton(tx(R.string.nochmal_versuchen)) { scope.launch { v.nachsehen() } }
                    } else Box(Modifier.fillMaxWidth().height(200.dp), Alignment.Center) {
                        CircularProgressIndicator(color = Bobcine.label2)
                    }
                }
            }
            is Zugang.Gesperrt -> Aufschliessen(z.art, onBack) { v.aufschliessen(it) }
            Zugang.Offen -> when (seite) {
                Seite.HAUPT -> VerwaltungHaupt(v, onBack, onProtokoll = { seite = Seite.PROTOKOLL }, onWuensche = { seite = Seite.WUENSCHE })
                Seite.PROTOKOLL -> ProtokollSeite(v) { seite = Seite.HAUPT }
                Seite.WUENSCHE -> FamilienWuensche(model, v) { seite = Seite.HAUPT }
            }
        }
    }
}

private enum class Seite { HAUPT, PROTOKOLL, WUENSCHE }

/** Ob die Verwaltung offen ist — und wenn nicht, warum. */
private sealed interface Zugang {
    data object Laedt : Zugang
    data class Zu(val grund: String, val schutzFehlt: Boolean = false) : Zugang
    /** [art]: pin, password oder totp. */
    data class Gesperrt(val art: String) : Zugang
    data object Offen : Zugang
}

/** Wo ein Update gerade steht. */
private sealed interface UpdateLauf {
    data object Frage : UpdateLauf
    data object LaufendeWiedergaben : UpdateLauf
    data class Code(val trotzdem: Boolean, val fehler: String?) : UpdateLauf
    data class Unterwegs(val nach: String?) : UpdateLauf
    data class Fertig(val version: String) : UpdateLauf
    /** [grund]: ein Satz der App (etwa „meldet sich nicht"); null, wenn der Server es gemeldet hat. */
    data class Gescheitert(val grund: String?) : UpdateLauf
}

/**
 * Hält zusammen, was die Seiten der Verwaltung zeigen, und fragt den
 * Server. Läuft die Sperre mittendrin ab (423), fragt sie nach dem Code und
 * wiederholt danach, was gerade nicht ging.
 */
@Stable
private class VerwaltungsZentrale(private val model: BobcineViewModel) {
    var zugang by mutableStateOf<Zugang>(Zugang.Laedt)
        private set
    var zustand by mutableStateOf<VerwaltungsZustand?>(null)
        private set
    var bibliotheken by mutableStateOf<List<VerwaltungsBibliothek>>(emptyList())
        private set
    var update by mutableStateOf<UpdateStand?>(null)
        private set
    var updateSucht by mutableStateOf(false)
        private set
    var lauf by mutableStateOf<UpdateLauf?>(null)
    var wuensche by mutableStateOf<List<Wish>?>(null)
        private set
    /** Der letzte Fehler, als Satz des Servers. */
    var fehler by mutableStateOf<String?>(null)

    val darfAktualisieren: Boolean get() = KleineVerwaltung.darfAktualisieren(model.me?.account)

    private var nochmal: (suspend () -> Unit)? = null

    /**
     * Eine Anfrage. Null heisst: ging nicht — die Meldung steht in [fehler],
     * oder die Seite zeigt den Grund ([zugang]). [behandeln]: was der Aufrufer selbst
     * auffängt (true zurück).
     */
    private suspend fun <T> frage(wiederholen: (suspend () -> Unit)? = null,
                                  behandeln: (BobcineException.Server) -> Boolean = { false },
                                  block: (ApiClient) -> T): T? {
        val e: BobcineException = withContext(Dispatchers.IO) {
            try { return@withContext Result.success(block(model.client)) }
            catch (e: BobcineException) { Result.failure(e) }
        }.let { r -> r.exceptionOrNull() as BobcineException? ?: return r.getOrNull() }
        if (e is BobcineException.SignedOut) { model.fetch<Unit> { throw e }; return null }
        if (e is BobcineException.Server && behandeln(e)) return null
        when (KleineVerwaltung.hindernis(e)) {
            KleineVerwaltung.Hindernis.GESPERRT -> { nochmal = wiederholen; sperreZeigen() }
            KleineVerwaltung.Hindernis.NICHT_HIER -> zugang = Zugang.Zu(e.message ?: "")
            KleineVerwaltung.Hindernis.PROFIL_OHNE_SCHUTZ -> zugang = Zugang.Zu(e.message ?: "", schutzFehlt = true)
            else -> fehler = e.message
        }
        return null
    }

    private suspend fun sperreZeigen() {
        val s = frage { it.verwaltungsSperre() }
        zugang = Zugang.Gesperrt(s?.art ?: model.me?.account?.lockKind ?: "pin")
    }

    /** Beim Öffnen der Seite: Kennt der Server das, und ist die Sperre offen? */
    suspend fun nachsehen() {
        zugang = Zugang.Laedt
        fehler = null
        var s = frage { it.verwaltungsSperre() }
        // Eben aus dem Hintergrund zurück: Das Netz trägt erst nach einem
        // Moment wieder, und nach einem Netzwechsel steht der Beweis des
        // Servers noch aus (ApiClient.zurueckhaltenFuer).
        for (i in 1..3) {
            if (s != null || zugang != Zugang.Laedt) break
            delay(1500)
            fehler = null
            s = frage { it.verwaltungsSperre() }
        }
        if (s == null) {
            if (zugang == Zugang.Laedt) zugang = Zugang.Zu(fehler ?: tx(R.string.das_hat_nicht_geklappt))
            return
        }
        when {
            !s.kleineVerwaltung -> zugang = Zugang.Zu(tx(R.string.verwaltung_server_zu_alt))
            s.profilSperre == "none" -> zugang = Zugang.Zu(tx(R.string.verwaltung_erst_schuetzen), schutzFehlt = true)
            !s.entsperrt -> zugang = Zugang.Gesperrt(s.art)
            else -> zugang = Zugang.Offen
        }
    }

    /** Null: offen. Sonst der Satz des Servers — falsch, oder wie lange man warten muss. */
    suspend fun aufschliessen(code: String): String? {
        fehler = null
        val antwort = model.abfragen { it.verwaltungOeffnen(code) }
        if (antwort.fehler != null) return antwort.fehler
        zugang = Zugang.Offen
        return null
    }

    /** Alles laden — und wiederholen, was an der Sperre hängen blieb. */
    suspend fun nachOeffnen() {
        val rest = nochmal
        nochmal = null
        laden()
        rest?.invoke()
    }

    private suspend fun laden() {
        fehler = null
        frage { it.verwaltungsZustand() }?.let { zustand = it }
        if (zugang != Zugang.Offen) return
        bibliothekenLaden()
        frage { it.familienWuensche() }?.let { wuensche = it }
        if (darfAktualisieren) frage(behandeln = { it.status == 404 }) { it.updateStand() }?.let {
            update = it
            // Ein Update läuft schon (hier angestossen oder am Computer): mitgehen.
            if (it.laeuft && lauf == null) lauf = UpdateLauf.Unterwegs(it.neueste)
        }
    }

    suspend fun bibliothekenLaden() { frage { it.verwaltungsBibliotheken() }?.let { bibliotheken = it } }

    /** Alle Bibliotheken nacheinander einreihen — der Server arbeitet sie ab. */
    suspend fun pruefen() {
        fehler = null
        for (b in bibliotheken.filter { !it.beschaeftigt }) {
            frage(wiederholen = { pruefen() }) { it.bibliothekPruefen(b.id) }
            if (zugang != Zugang.Offen) return
        }
        val f = fehler
        bibliothekenLaden()
        if (f != null) fehler = f
    }

    suspend fun protokoll(stufe: String): List<Protokollzeile>? = frage { it.serverProtokoll(stufe) }

    /** Jeden Wunsch der Gruppe einzeln setzen; beim ersten Fehler Schluss. */
    suspend fun standSetzen(g: WunschGruppe, stand: String) {
        fehler = null
        for (w in KleineVerwaltung.zuAendern(g, stand)) {
            frage(wiederholen = { standSetzen(g, stand) }) { it.wunschStandSetzen(w.id, stand); true } ?: break
        }
        val f = fehler
        if (zugang == Zugang.Offen) frage { it.familienWuensche() }?.let { wuensche = it }
        if (f != null) fehler = f
    }

    suspend fun wuenscheLaden() { frage { it.familienWuensche() }?.let { wuensche = it } }

    // ------------------------------------------------------------ Update

    suspend fun nachUpdatesSehen() {
        updateSucht = true
        fehler = null
        frage(wiederholen = { nachUpdatesSehen() }) { it.updatePruefen() }?.let { update = it }
        updateSucht = false
    }

    suspend fun aktualisieren(trotzdem: Boolean = false, code: String? = null) {
        val u = update ?: return
        lauf = null
        fehler = null
        var gestartet = false
        val nach = frage(
            wiederholen = { lauf = UpdateLauf.Frage },
            behandeln = { e ->
                when (e.code) {
                    "wiedergaben_laufen" -> { lauf = UpdateLauf.LaufendeWiedergaben; true }
                    // 428: der Server will den Code noch einmal; 403: er stimmte nicht.
                    "bestaetigen" -> { lauf = UpdateLauf.Code(trotzdem, e.message.takeIf { code != null }); true }
                    "update_laeuft" -> { gestartet = true; true }
                    else -> false
                }
            }) { it.updateStarten(u.weg, trotzdem, code).also { gestartet = true } }
        if (gestartet) lauf = UpdateLauf.Unterwegs(nach ?: u.neueste)
    }

    /**
     * Mitgehen, bis die neue Fassung antwortet. Dass der Server dazwischen
     * weg ist, gehört dazu. Gescheitert ist es erst, wenn er es selbst
     * sagt — oder nach zehn Minuten.
     */
    suspend fun mitgehen(nach: String?) {
        val vorher = update
        val alt = vorher?.installiert
        val bis = android.os.SystemClock.elapsedRealtime() + 10 * 60_000L
        while (android.os.SystemClock.elapsedRealtime() < bis) {
            delay(3000)
            val version = withContext(Dispatchers.IO) { oderNull { model.client.hello().version } }?.removePrefix("v") ?: continue
            if (if (nach != null) version == nach.removePrefix("v") else alt != null && version != alt.removePrefix("v")) {
                lauf = UpdateLauf.Fertig(version)
                // Mit dem Neustart ist die Sperre meist wieder zu: dann fragt laden nach dem Code.
                laden()
                return
            }
            // Nach dem Neustart ist die Sperre wieder zu — dann genügt die Fassung oben.
            val stand = withContext(Dispatchers.IO) { oderNull { model.client.updateStand() } } ?: continue
            // Was der Server dazu notiert, ist ein technischer Satz („für
            // linux/amd64 gibt es in v9.9.9 kein Paket") — der gehört ins
            // Protokoll, nicht auf die Karte.
            if (stand.gescheitertSeit(vorher) != null) {
                update = stand
                lauf = UpdateLauf.Gescheitert(null)
                return
            }
        }
        lauf = UpdateLauf.Gescheitert(tx(R.string.update_dauert_zu_lange))
    }
}

/** PIN, Passwort oder Code — jedes Mal, auch wenn am Computer keine Sperre gesetzt ist. */
@Composable
private fun Aufschliessen(art: String, onBack: () -> Unit, onCode: suspend (String) -> String?) {
    // Mit Absicht nicht rememberSaveable: Der Code gehört in keinen gesicherten Zustand.
    var code by remember { mutableStateOf("") }
    var fehler by remember { mutableStateOf<String?>(null) }
    var prueft by remember { mutableStateOf(false) }
    val scope = rememberCoroutineScope()
    fun los() {
        if (prueft || code.isEmpty()) return
        prueft = true
        scope.launch {
            fehler = onCode(code)
            code = ""
            prueft = false
        }
    }
    LazyColumn(contentPadding = SeitenRand) {
        item { SeitenKopf(tx(R.string.verwaltung_entsperren), onBack, tx(R.string.verwaltung_aufschliessen)) }
        item {
            Column(Modifier.widthIn(max = 420.dp).padding(top = 8.dp)) {
                Field(when (art) {
                          "password" -> tx(R.string.passwort)
                          "totp" -> tx(R.string.code_authenticator)
                          else -> tx(R.string.pin)
                      }, code, { code = it; fehler = null }, secret = art != "totp", pin = art != "password",
                      onFertig = { los() })
                fehler?.let { Text(it, color = Bobcine.bad, fontSize = 14.sp, modifier = Modifier.padding(top = 8.dp)) }
                Spacer(Modifier.height(18.dp))
                if (prueft) CircularProgressIndicator(color = Bobcine.label2)
                else PrimaryButton(tx(R.string.entsperren), code.isNotEmpty(), Modifier.fillMaxWidth().heightIn(min = 48.dp)) { los() }
            }
        }
    }
}

@Composable
private fun VerwaltungHaupt(v: VerwaltungsZentrale, onBack: () -> Unit, onProtokoll: () -> Unit, onWuensche: () -> Unit) {
    val scope = rememberCoroutineScope()
    // Nur, solange die Seite offen ist und etwas läuft.
    val arbeitet = v.bibliotheken.any { it.beschaeftigt }
    LaunchedEffect(arbeitet) {
        while (arbeitet) { delay(2000); v.bibliothekenLaden() }
    }
    val lauf = v.lauf
    LaunchedEffect(lauf) { if (lauf is UpdateLauf.Unterwegs) v.mitgehen(lauf.nach) }

    LazyColumn(contentPadding = SeitenRand) {
        item(key = "kopf") {
            SeitenKopf(tx(R.string.verwaltung), onBack)
            v.fehler?.let { Text(it, color = Bobcine.bad, fontSize = 14.sp, modifier = Modifier.padding(bottom = 12.dp)) }
        }
        item(key = "zustand") {
            // Dieselben Zeilen in derselben Folge wie auf dem iPhone.
            Karte(tx(R.string.zustand)) {
                val z = v.zustand
                Wert(tx(R.string.server), if (z == null) tx(R.string.wird_geladen) else tx(R.string.server_laeuft),
                     farbe = if (z == null) Bobcine.label2 else Bobcine.good)
                z?.version?.takeIf { it.isNotEmpty() }?.let { Wert(tx(R.string.fassung), it) }
                z?.let {
                    laufzeit(it.laufzeitMs)?.let { t -> Wert(tx(R.string.laeuft_seit), t) }
                    // Der Server rundet mit Absicht grob ab: nie, wer gerade was schaut.
                    Wert(tx(R.string.laufende_wiedergaben), when (it.wiedergaben) {
                        0 -> tx(R.string.keine)
                        1 -> "1"
                        else -> tx(R.string.mindestens_x, it.wiedergaben)
                    })
                    if (it.freiMB > 0) Wert(tx(R.string.freier_platz), Herunterladen.groesse(it.freiMB * 1024 * 1024))
                }
            }
        }
        if (v.darfAktualisieren) item(key = "update") { UpdateKarte(v) }
        item(key = "mediathek") {
            Karte(tx(R.string.mediathek)) {
                // Filme und Serien zusammengezählt; wie viele Bibliotheken es
                // sind, gehört an den Computer.
                listOf("movie" to R.string.filme, "series" to R.string.serien).forEach { (art, name) ->
                    v.bibliotheken.filter { it.art == art }.takeIf { it.isNotEmpty() }?.let { l ->
                        Wert(tx(name), txn(R.plurals.n_titel, l.sumOf { it.anzahl }))
                    }
                }
                if (v.bibliotheken.isNotEmpty()) {
                    Wert(tx(R.string.letzte_pruefung), KleineVerwaltung.letztePruefung(v.bibliotheken)?.let { datumZeit(it) } ?: tx(R.string.noch_nie))
                }
                if (arbeitet) {
                    Spacer(Modifier.height(6.dp))
                    val laufend = v.bibliotheken.filter { it.laeuft && it.gesamt > 0 }
                    val gesamt = laufend.sumOf { it.gesamt }
                    if (gesamt > 0) LinearProgressIndicator(progress = { (laufend.sumOf { it.fertig }.toFloat() / gesamt).coerceIn(0f, 1f) },
                                                            modifier = Modifier.fillMaxWidth(), color = Bobcine.accent, trackColor = Bobcine.fill,
                                                            gapSize = 0.dp, drawStopIndicator = {})
                    else LinearProgressIndicator(modifier = Modifier.fillMaxWidth(), color = Bobcine.accent, trackColor = Bobcine.fill)
                }
                v.bibliotheken.forEach { b ->
                    b.problem?.let { Text(b.name + ": " + it, color = Bobcine.bad, fontSize = 13.sp, modifier = Modifier.padding(top = 4.dp)) }
                }
                Spacer(Modifier.height(8.dp))
                QuietButton(if (arbeitet) tx(R.string.wird_geprueft) else tx(R.string.mediathek_pruefen),
                            enabled = !arbeitet && v.bibliotheken.isNotEmpty(),
                            modifier = Modifier.fillMaxWidth().heightIn(min = 48.dp)) { scope.launch { v.pruefen() } }
            }
        }
        item(key = "mehr") {
            val offen = WunschGruppen.buendeln(v.wuensche.orEmpty()).count { it.offen }
            Weiter(tx(R.string.wuensche_der_familie), if (offen > 0) txn(R.plurals.n_offen, offen) else "", onWuensche)
            Weiter(tx(R.string.protokoll), "", onProtokoll)
            Text(tx(R.string.alles_weitere_am_computer), color = Bobcine.label3, fontSize = 13.sp,
                 modifier = Modifier.padding(top = 14.dp, bottom = 20.dp))
        }
    }
    UpdateFragen(v)
}

@Composable
private fun UpdateKarte(v: VerwaltungsZentrale) {
    val scope = rememberCoroutineScope()
    val u = v.update
    Karte(tx(R.string.update)) {
        if (u == null) { Text(tx(R.string.wird_geladen), color = Bobcine.label2); return@Karte }
        Wert(tx(R.string.installiert), u.installiert)
        Wert(tx(R.string.update_zuletzt_gesucht), u.geprueft?.let { datumZeit(it) } ?: tx(R.string.noch_nie))
        if (u.neuer && u.neueste != null) Wert(tx(R.string.neu_verfuegbar), u.neueste!!, farbe = Bobcine.good)
        when (val l = v.lauf) {
            is UpdateLauf.Unterwegs -> {
                Spacer(Modifier.height(8.dp))
                LinearProgressIndicator(modifier = Modifier.fillMaxWidth(), color = Bobcine.accent, trackColor = Bobcine.fill)
                Text(tx(R.string.update_laeuft), color = Bobcine.label2, fontSize = 14.sp, modifier = Modifier.padding(top = 8.dp))
                return@Karte
            }
            is UpdateLauf.Fertig -> Text(tx(R.string.update_fertig, l.version), color = Bobcine.good, fontSize = 14.sp,
                                         modifier = Modifier.padding(vertical = 6.dp))
            is UpdateLauf.Gescheitert -> Column(Modifier.padding(vertical = 6.dp)) {
                Text(l.grund ?: tx(R.string.update_gescheitert), color = Bobcine.bad, fontSize = 14.sp)
                if (l.grund == null) Text(tx(R.string.einzelheiten_im_protokoll), color = Bobcine.label2, fontSize = 13.sp,
                                          modifier = Modifier.padding(top = 2.dp))
            }
            else -> Unit
        }
        if (u.neuer) {
            Spacer(Modifier.height(8.dp))
            if (u.weg == UpdateStand.Weg.KEINER) u.anleitung?.let { Text(it, color = Bobcine.label2, fontSize = 14.sp) }
            else PrimaryButton(tx(R.string.jetzt_aktualisieren), modifier = Modifier.fillMaxWidth().heightIn(min = 48.dp)) {
                v.lauf = UpdateLauf.Frage
            }
        } else {
            // Der Grund des Servers ist ein technischer Satz: hier in Worten, die jeder versteht.
            if (u.fehler != null) Text(tx(R.string.update_suche_gescheitert), color = Bobcine.bad, fontSize = 14.sp)
            Spacer(Modifier.height(8.dp))
            QuietButton(if (v.updateSucht) tx(R.string.sucht) else tx(R.string.nach_updates_suchen), enabled = !v.updateSucht,
                        modifier = Modifier.fillMaxWidth().heightIn(min = 48.dp)) { scope.launch { v.nachUpdatesSehen() } }
        }
    }
}

/** Die Rückfragen vor einem Update. */
@Composable
private fun UpdateFragen(v: VerwaltungsZentrale) {
    val scope = rememberCoroutineScope()
    val l = v.lauf
    when (l) {
        UpdateLauf.Frage, UpdateLauf.LaufendeWiedergaben -> {
            val trotzdem = l == UpdateLauf.LaufendeWiedergaben
            AlertDialog(
                onDismissRequest = { v.lauf = null },
                title = { Text(tx(R.string.jetzt_aktualisieren_frage)) },
                text = { Text(tx(if (trotzdem) R.string.es_laufen_wiedergaben_trotzdem else R.string.update_unterbricht)) },
                confirmButton = {
                    TextButton(onClick = { scope.launch { v.aktualisieren(trotzdem) } }) {
                        Text(tx(if (trotzdem) R.string.trotzdem else R.string.jetzt_aktualisieren), color = Bobcine.accent)
                    }
                },
                dismissButton = { TextButton(onClick = { v.lauf = null }) { Text(tx(R.string.abbrechen)) } },
                containerColor = Color(0xFF16161A))
        }
        is UpdateLauf.Code -> {
            var code by remember(l) { mutableStateOf("") }
            AlertDialog(
                onDismissRequest = { v.lauf = null },
                title = { Text(tx(R.string.jetzt_aktualisieren_frage)) },
                text = {
                    Column {
                        Field(tx(R.string.zur_bestaetigung_code), code, { code = it }, secret = true,
                              onFertig = { if (code.isNotEmpty()) scope.launch { v.aktualisieren(l.trotzdem, code) } })
                        l.fehler?.let { Text(it, color = Bobcine.bad, fontSize = 14.sp, modifier = Modifier.padding(top = 8.dp)) }
                    }
                },
                confirmButton = {
                    TextButton(onClick = { scope.launch { v.aktualisieren(l.trotzdem, code) } }, enabled = code.isNotEmpty()) {
                        Text(tx(R.string.jetzt_aktualisieren))
                    }
                },
                dismissButton = { TextButton(onClick = { v.lauf = null }) { Text(tx(R.string.abbrechen)) } },
                containerColor = Color(0xFF16161A))
        }
        else -> Unit
    }
}

// ---------------------------------------------------------------- Protokoll

@Composable
private fun ProtokollSeite(v: VerwaltungsZentrale, onBack: () -> Unit) {
    // Leer: alle; sonst warn oder error — so filtert der Server.
    var stufe by rememberSaveable { mutableStateOf("") }
    var zeilen by remember(stufe) { mutableStateOf<List<Protokollzeile>?>(null) }
    var versuch by remember { mutableStateOf(0) }
    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    LaunchedEffect(stufe, versuch) { v.fehler = null; v.protokoll(stufe)?.let { zeilen = it } }

    val sichern = rememberLauncherForActivityResult(ActivityResultContracts.CreateDocument("text/plain")) { ziel ->
        val text = KleineVerwaltung.alsText(zeilen.orEmpty())
        if (ziel != null) scope.launch(Dispatchers.IO) {
            try {
                context.contentResolver.openOutputStream(ziel)?.use { it.write(text.toByteArray()) }
            } catch (e: java.io.IOException) {
                withContext(Dispatchers.Main) { v.fehler = tx(R.string.das_hat_nicht_geklappt) }
            }
        }
    }
    val da = !zeilen.isNullOrEmpty()

    LazyColumn(contentPadding = SeitenRand) {
        item(key = "kopf") {
            SeitenKopf(tx(R.string.protokoll), onBack, tx(R.string.protokoll_zeile)) {
                IconButton(enabled = da, onClick = {
                    // Das Teilen-Blatt des Systems. Ohne Ziel (gibt es kaum) geschieht nichts.
                    runCatching {
                        context.startActivity(Intent.createChooser(Intent(Intent.ACTION_SEND).setType("text/plain")
                            .putExtra(Intent.EXTRA_TEXT, KleineVerwaltung.alsText(zeilen.orEmpty())), null))
                    }
                }) { Icon(Icons.Filled.Share, tx(R.string.teilen)) }
                IconButton(enabled = da, onClick = { runCatching { sichern.launch("bobcine-protokoll.txt") } }) { // sprache: fest
                    Icon(Icons.Filled.SaveAlt, tx(R.string.als_text_sichern))
                }
            }
            Row(horizontalArrangement = Arrangement.spacedBy(8.dp), modifier = Modifier.horizontalScrollable().padding(bottom = 8.dp)) {
                listOf("" to R.string.alle, "warn" to R.string.warnungen, "error" to R.string.nur_fehler).forEach { (wert, text) ->
                    FilterChip(selected = stufe == wert, onClick = { stufe = wert }, label = { Text(tx(text)) },
                               colors = FilterChipDefaults.filterChipColors(labelColor = Bobcine.label2,
                                   selectedContainerColor = Bobcine.fill, selectedLabelColor = Bobcine.label))
                }
            }
            v.fehler?.let {
                Text(it, color = Bobcine.bad, fontSize = 14.sp)
                if (zeilen == null) QuietButton(tx(R.string.nochmal_versuchen)) { versuch++ }
            }
        }
        val l = zeilen
        if (l == null && v.fehler == null) item(key = "laedt") {
            Box(Modifier.fillMaxWidth().height(120.dp), Alignment.Center) { CircularProgressIndicator(color = Bobcine.label2) }
        }
        if (l != null && l.isEmpty()) item(key = "leer") {
            Text(tx(R.string.protokoll_leer), color = Bobcine.label2, modifier = Modifier.padding(vertical = 24.dp))
        }
        items(l.orEmpty()) { z ->
            Row(Modifier.fillMaxWidth().padding(vertical = 8.dp)) {
                val farbe = when (z.stufe) { "error" -> Bobcine.bad; "warn" -> Bobcine.warn; else -> Bobcine.label3 }
                Box(Modifier.padding(top = 6.dp).size(8.dp).clip(CircleShape).background(farbe))
                Spacer(Modifier.width(12.dp))
                Column(Modifier.weight(1f)) {
                    Text(z.text, fontSize = 14.sp)
                    // Die Stufe auch als Wort — die Farbe allein sagt nicht jedem etwas.
                    Text(listOfNotNull(when (z.stufe) { "error" -> tx(R.string.stufe_fehler); "warn" -> tx(R.string.stufe_warnung); else -> null },
                                       z.at?.let { datumZeit(it) }, z.bereich.takeIf { it.isNotEmpty() }).joinToString(" · "),
                         fontSize = 12.sp, color = if (z.stufe == "error" || z.stufe == "warn") farbe else Bobcine.label3)
                }
            }
        }
    }
}

// ---------------------------------------------------------------- Wünsche der Familie

/** „Offen · In Arbeit · Erledigt" — eine Gruppe steht unter dem, was als Nächstes zu tun ist. */
private enum class WunschFilter(val titel: Int) {
    OFFEN(R.string.wunsch_filter_offen), IN_ARBEIT(R.string.in_arbeit), ERLEDIGT(R.string.erledigt);

    fun zeigt(g: WunschGruppe): Boolean = this == when {
        g.wuensche.any { it.state == "open" } -> OFFEN
        g.offen -> IN_ARBEIT
        else -> ERLEDIGT
    }
}

@Composable
private fun FamilienWuensche(model: BobcineViewModel, v: VerwaltungsZentrale, onBack: () -> Unit) {
    var offen by rememberSaveable { mutableStateOf<String?>(null) }
    var filter by rememberSaveable { mutableStateOf(WunschFilter.OFFEN) }
    var arbeitet by remember { mutableStateOf(false) }
    LaunchedEffect(Unit) { v.fehler = null; if (v.wuensche == null) v.wuenscheLaden() }
    val gruppen = remember(v.wuensche) { WunschGruppen.buendeln(v.wuensche.orEmpty()) }
    val gezeigt = gruppen.filter { filter.zeigt(it) }

    LazyColumn(contentPadding = SeitenRand) {
        item(key = "kopf") {
            SeitenKopf(tx(R.string.wuensche_der_familie), onBack)
            Row(horizontalArrangement = Arrangement.spacedBy(8.dp), modifier = Modifier.horizontalScrollable()) {
                WunschFilter.entries.forEach { f ->
                    FilterChip(selected = filter == f, onClick = { filter = f }, label = { Text(tx(f.titel)) },
                               colors = FilterChipDefaults.filterChipColors(labelColor = Bobcine.label2,
                                   selectedContainerColor = Bobcine.fill, selectedLabelColor = Bobcine.label))
                }
            }
            Spacer(Modifier.height(8.dp))
            v.fehler?.let { Text(it, color = Bobcine.bad, fontSize = 14.sp) }
        }
        when {
            v.wuensche == null && v.fehler == null -> item(key = "laedt") {
                Box(Modifier.fillMaxWidth().height(120.dp), Alignment.Center) { CircularProgressIndicator(color = Bobcine.label2) }
            }
            gezeigt.isEmpty() && v.wuensche != null -> item(key = "leer") {
                Text(tx(if (filter == WunschFilter.OFFEN) R.string.keine_offenen_wuensche else R.string.keine_wuensche_hier), color = Bobcine.label2,
                     modifier = Modifier.padding(vertical = 24.dp))
            }
        }
        items(gezeigt, key = { it.schluessel }) { g ->
            WunschGruppenZeile(model, g, mitNamen = true) { v.fehler = null; offen = g.schluessel }
        }
    }

    gruppen.firstOrNull { it.schluessel == offen }?.let { g ->
        WunschBlatt(model, g, laeuft = arbeitet, fehler = v.fehler, onZu = { offen = null }) {
            Row(Modifier.horizontalScrollable().padding(bottom = 6.dp), horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                // Dieselben drei Schritte wie im Browser, am Mac und auf dem iPhone.
                listOf("working" to R.string.in_arbeit, "done" to R.string.erfuellt,
                       "declined" to R.string.ablehnen).forEach { (stand, text) ->
                    QuietButton(tx(text), enabled = !arbeitet && g.stand != stand, modifier = Modifier.heightIn(min = 44.dp)) {
                        // Läuft zu Ende, auch wenn man die Seite verlässt — sonst
                        // stünde eine Staffel halb auf „in Arbeit".
                        if (g.stand != stand) model.nebenbei {
                            arbeitet = true
                            try { v.standSetzen(g, stand) } finally { arbeitet = false }
                        }
                    }
                }
            }
        }
    }
}

// ---------------------------------------------------------------- Bausteine

@Composable
private fun Karte(titel: String, inhalt: @Composable ColumnScope.() -> Unit) {
    Column(Modifier.fillMaxWidth().padding(bottom = 14.dp).clip(RoundedCornerShape(16.dp))
               .background(Color(0xFF131317)).padding(16.dp)) {
        Text(titel, fontSize = 18.sp, fontWeight = FontWeight.SemiBold,
             modifier = Modifier.padding(bottom = 8.dp).semantics { heading() })
        inhalt()
    }
}

@Composable
private fun Wert(name: String, wert: String, farbe: Color = Bobcine.label) {
    Row(Modifier.fillMaxWidth().padding(vertical = 4.dp).semantics(mergeDescendants = true) {}) {
        Text(name, color = Bobcine.label2, fontSize = 15.sp)
        Spacer(Modifier.width(16.dp))
        Text(wert, color = farbe, fontSize = 15.sp, textAlign = TextAlign.End, modifier = Modifier.weight(1f))
    }
}

@Composable
private fun Weiter(titel: String, wert: String, onClick: () -> Unit) {
    Row(Modifier.fillMaxWidth().clip(RoundedCornerShape(12.dp)).clickableRow(onClick).heightIn(min = 56.dp),
        verticalAlignment = Alignment.CenterVertically) {
        Text(titel, fontSize = 17.sp, modifier = Modifier.weight(1f))
        Text(wert, color = Bobcine.label2, fontSize = 14.sp)
        Text("  ›", color = Bobcine.label3, fontSize = 20.sp)
    }
}

/** „14 Min.", „5 Std. 12 Min.", „3 Tg. 5 Std." — die zwei grössten Einheiten genügen. Unter einer Minute nichts. */
private fun laufzeit(ms: Long): String? {
    val std = ms / 3_600_000
    return when {
        ms < 60_000 -> null
        std >= 24 -> tx(R.string.x_tage_x_std, (std / 24).toInt(), (std % 24).toInt())
        else -> Item.duration(ms)
    }
}
