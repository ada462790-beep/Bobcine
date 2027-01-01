// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package org.bobcine.app

import android.os.Handler
import android.os.Looper
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Groups
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.AnnotatedString
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.input.OffsetMapping
import androidx.compose.ui.text.input.TransformedText
import androidx.compose.ui.text.input.VisualTransformation
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.media3.common.Player
import androidx.media3.exoplayer.ExoPlayer
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import org.bobcine.core.ApiClient
import org.bobcine.core.Item
import org.bobcine.core.Texte
import org.bobcine.core.Tx
import org.bobcine.core.ZusammenAntwort
import org.bobcine.core.ZusammenSitzung
import org.bobcine.texte.R as TR

/*
 * Gemeinsam schauen auf dem Telefon (bobcine-core/Zusammen.kt, Server
 * api/zusammen.go). Im Player ein Knopf: Code erzeugen, Code und
 * Teilnehmer sehen, beenden. In der Suche „Sitzung beitreten". Der
 * Player meldet Abspielen, Pause und Sprünge und übernimmt, was von den
 * anderen kommt ([ZusammenAbgleich]). Startet hier die nächste Folge,
 * geht die Sitzung mit; startet sie ein anderes Gerät, öffnet
 * [ZusammenWechsel] sie auch hier.
 */

/** Die Sitzung dieses Telefons — höchstens eine. */
object ZusammenHier {
    var sitzung: ZusammenSitzung? by mutableStateOf(null)
        private set
    /** Zählt bei jeder Nachricht hoch, damit Compose neu zeichnet. */
    var stand by mutableStateOf(0)
        private set
    /** Ob der Server die Funktion anbietet; null: noch keine Antwort. */
    var an: Boolean? by mutableStateOf(null)
        private set
    /** Für welche Anmeldung [an] gilt — ein anderer Server kann es anders halten. */
    private var gefragtMit: String? = null

    /** Einmal je Anmeldung. Ohne Antwort (gerade kein Netz) fragt der nächste Player wieder. */
    suspend fun anFragen(model: BobcineViewModel) {
        val t = model.client.token
        if (an != null && gefragtMit == t) return
        an = model.abfragen { it.zusammenAn() }.wert
        gefragtMit = t
    }
    /** Eine Meldung, wenn die Sitzung von aussen endet. */
    var meldung: String? by mutableStateOf(null)

    private val haupt = Handler(Looper.getMainLooper())
    private val offen = HashMap<String, Int>()

    fun starten(client: ApiClient, antwort: ZusammenAntwort, gastgeber: Boolean) {
        sitzung?.verlassen()
        sitzung = ZusammenSitzung(client, antwort, gastgeber) { s ->
            haupt.post {
                if (sitzung !== s) return@post
                if (s.beendet) {
                    meldung = when (s.endeGrund) {
                        "aus" -> tx(TR.string.zusammen_ende_aus)
                        "gastgeber" -> if (s.gastgeber) null else tx(TR.string.zusammen_ende_gastgeber)
                        "kein_zugriff" -> tx(TR.string.zusammen_ende_kein_zugriff)
                        "titel_abgelehnt" -> tx(TR.string.zusammen_ende_titel_abgelehnt)
                        else -> tx(TR.string.zusammen_ende)
                    }
                    sitzung = null
                }
                stand++
            }
        }
    }

    fun verlassen() {
        sitzung?.verlassen()
        sitzung = null
        stand++
    }

    /** Ein Player für [itemId] ist offen. */
    fun playerOffen(itemId: String) { offen[itemId] = (offen[itemId] ?: 0) + 1 }

    /**
     * Ein Player für [itemId] schliesst. Kommt nicht gleich ein neuer für
     * denselben Titel (eine andere Fassung, der nächste Teil), endet die
     * Teilnahme — als Gastgeber für alle.
     */
    fun playerZu(itemId: String) {
        offen[itemId] = (offen[itemId] ?: 1) - 1
        haupt.postDelayed({
            if ((offen[itemId] ?: 0) <= 0 && sitzung?.itemId == itemId) verlassen()
        }, 2000)
    }
}

/**
 * Hält den Player bei der Sitzung: meldet, was hier geschieht, und
 * übernimmt den Stand des Servers. [startMs]: wo dieser Titel beginnt
 * (Gesamtstelle); [vorherMs]: bei einem Film in Teilen, was vor dem
 * laufenden Teil liegt.
 */
@Composable
fun ZusammenAbgleich(player: ExoPlayer?, item: Item, startMs: Long, vorherMs: () -> Long) {
    val s = ZusammenHier.sitzung
    val stand = ZusammenHier.stand
    val vorher by rememberUpdatedState(vorherMs)

    DisposableEffect(item.id) {
        ZusammenHier.playerOffen(item.id)
        onDispose { ZusammenHier.playerZu(item.id) }
    }
    // Ein anderer Titel startet hier (die nächste Folge): Die Sitzung geht
    // mit. Ein Titel, zu dem ein anderes Gerät sie bringt, öffnet
    // ZusammenWechsel; ein Trailer oder Extra nimmt sie nicht mit.
    LaunchedEffect(item.id, s) {
        if (s == null || s.itemId == item.id || s.wechselZiel != null) return@LaunchedEffect
        if (item.kind == "movie" || item.kind == "episode") s.titelWechseln(item.id, startMs, pausiert = false)
        else ZusammenHier.verlassen()
    }

    // Den Stand des Servers übernehmen. Pause und Abspielen immer, die
    // Stelle, sobald der Player lädt oder spielt.
    fun anwenden(p: ExoPlayer, z: ZusammenSitzung) {
        // Hier ist der Film zu Ende, und jemand anders springt zurück: mit.
        val bereit = p.playbackState == Player.STATE_READY || p.playbackState == Player.STATE_BUFFERING ||
            p.playbackState == Player.STATE_ENDED && z.zurueckVomEnde(vorher() + p.currentPosition)
        val a = z.abgleich(vorher() + p.currentPosition, p.playWhenReady, bereit)
        a.springenMs?.let { p.seekTo(maxOf(0L, it - vorher())) }
        a.spielen?.let { p.playWhenReady = it }
    }

    DisposableEffect(player, s) {
        val p = player
        if (p == null || s == null || s.itemId != item.id) return@DisposableEffect onDispose {}
        val hoerer = object : Player.Listener {
            // Was der Abgleich selbst setzt, stimmt mit dem Stand überein und
            // geht nicht hinaus (lokalGespielt, lokalGesprungen).
            override fun onPlayWhenReadyChanged(playWhenReady: Boolean, reason: Int) {
                if (reason == Player.PLAY_WHEN_READY_CHANGE_REASON_USER_REQUEST)
                    s.lokalGespielt(playWhenReady, vorher() + p.currentPosition)
            }
            override fun onPositionDiscontinuity(alt: Player.PositionInfo, neu: Player.PositionInfo, reason: Int) {
                if (reason == Player.DISCONTINUITY_REASON_SEEK) s.lokalGesprungen(vorher() + neu.positionMs)
            }
            // Fertig geladen: den letzten Stand anwenden, auch einen, der
            // während des Ladens kam.
            override fun onPlaybackStateChanged(zustand: Int) {
                if (zustand == Player.STATE_READY) anwenden(p, s)
            }
        }
        p.addListener(hoerer)
        onDispose { p.removeListener(hoerer) }
    }

    // Neuer Stand vom Server: gleich übernehmen.
    LaunchedEffect(player, s, stand) {
        val p = player ?: return@LaunchedEffect
        if (s != null && s.itemId == item.id) anwenden(p, s)
    }
    // Und jede Sekunde nachsehen, ob der Film noch mitläuft.
    LaunchedEffect(player, s) {
        val p = player ?: return@LaunchedEffect
        if (s == null || s.itemId != item.id) return@LaunchedEffect
        while (true) {
            delay(1000)
            anwenden(p, s)
        }
    }
}

/**
 * Ein anderes Gerät hat die Sitzung zum nächsten Titel gebracht: ihn holen
 * und [onWechsel] mit ihm und der Stelle der Sitzung (Sekunden) rufen.
 */
@Composable
fun ZusammenWechsel(model: BobcineViewModel, aktuellId: String, onWechsel: (Item, Double) -> Unit) {
    val s = ZusammenHier.sitzung
    val stand = ZusammenHier.stand
    val wechsel by rememberUpdatedState(onWechsel)
    LaunchedEffect(s, stand, aktuellId) {
        val ziel = s?.wechselZiel ?: return@LaunchedEffect
        if (ziel == aktuellId) { s.titelGeoeffnet(ziel); return@LaunchedEffect }
        val neu = model.fetch { it.item(ziel).item } ?: return@LaunchedEffect
        if (ZusammenHier.sitzung !== s || s.wechselZiel != ziel) return@LaunchedEffect
        s.titelGeoeffnet(ziel)
        wechsel(neu, (s.sollMs() ?: 0L) / 1000.0)
    }
}

/**
 * Der Knopf im Player. Die Tafel dazu ([ZusammenTafel]) zeigt der Player
 * selbst: Hier drin ginge sie mit der Steuerung nach drei Sekunden wieder
 * zu, samt dem Code, den jemand gerade vorliest.
 */
@Composable
fun ZusammenKnopf(model: BobcineViewModel, item: Item, modifier: Modifier = Modifier, onTafel: () -> Unit) {
    LaunchedEffect(Unit) {
        ZusammenHier.anFragen(model)
    }
    val s = ZusammenHier.sitzung
    @Suppress("UNUSED_VARIABLE") val stand = ZusammenHier.stand
    if (ZusammenHier.an != true && s == null) return
    if (item.kind != "movie" && item.kind != "episode") return
    val aktiv = s != null && s.itemId == item.id
    IconButton(onClick = onTafel, modifier = modifier) {
        Icon(Icons.Filled.Groups,
            if (aktiv) tx(TR.string.zusammen_n_dabei, s!!.teilnehmer.size) else tx(TR.string.zusammen_titel),
            tint = if (aktiv) Bobcine.accent else Bobcine.label)
    }
}

@Composable
fun ZusammenTafel(model: BobcineViewModel, item: Item, player: ExoPlayer?, vorherMs: () -> Long,
                          onClose: () -> Unit) {
    val s = ZusammenHier.sitzung?.takeIf { it.itemId == item.id }
    @Suppress("UNUSED_VARIABLE") val stand = ZusammenHier.stand
    var fehler by remember { mutableStateOf<String?>(null) }
    var laeuft by remember { mutableStateOf(false) }
    val scope = rememberCoroutineScope()
    // Als Gastgeber: einen frischen Code holen, falls der alte abgelaufen ist.
    LaunchedEffect(s) { if (s?.gastgeber == true) s.codeAnfordern() }

    AlertDialog(
        onDismissRequest = onClose,
        title = { Text(tx(TR.string.zusammen_titel)) },
        text = {
            Column(verticalArrangement = Arrangement.spacedBy(10.dp)) {
                if (s == null) {
                    Text(tx(TR.string.zusammen_erklaerung))
                } else {
                    if (s.gastgeber) {
                        if (s.codeGueltig) {
                            Text(tx(TR.string.zusammen_code_dort_eingeben), color = Bobcine.label2, fontSize = 14.sp)
                            Text(ZusammenSitzung.codeAnzeige(s.code), fontSize = 40.sp, fontWeight = FontWeight.Bold,
                                 letterSpacing = 4.sp)
                            Text(tx(TR.string.zusammen_code_gilt), color = Bobcine.label2, fontSize = 12.sp)
                        } else {
                            Text(tx(TR.string.zusammen_code_abgelaufen), color = Bobcine.label2)
                            TextButton(onClick = { s.codeAnfordern() }) { Text(tx(TR.string.zusammen_neuer_code)) }
                        }
                    }
                    Text(tx(TR.string.zusammen_dabei), fontWeight = FontWeight.SemiBold)
                    if (s.teilnehmer.isEmpty()) Text(tx(TR.string.zusammen_verbindet), color = Bobcine.label2)
                    s.teilnehmer.forEach { t ->
                        val zusatz = listOfNotNull(
                            tx(TR.string.zusammen_hat_gestartet).takeIf { t.gastgeber },
                            tx(TR.string.zusammen_du).takeIf { t.ich })
                        Text(t.name + zusatz.joinToString("") { " · $it" })
                    }
                }
                fehler?.let { Text(it, color = Bobcine.bad) }
            }
        },
        confirmButton = {
            if (s == null) {
                TextButton(enabled = !laeuft, onClick = {
                    laeuft = true
                    scope.launch {
                        val pos = vorherMs() + (player?.currentPosition ?: 0L)
                        val pausiert = player?.playWhenReady == false
                        val r = model.abfragen { it.zusammenAnlegen(item.id, pos, pausiert) }
                        laeuft = false
                        r.wert?.let { ZusammenHier.starten(model.client, it, gastgeber = true) }
                        fehler = r.fehler
                    }
                }) { Text(tx(TR.string.zusammen_code_erzeugen)) }
            } else {
                TextButton(onClick = { ZusammenHier.verlassen(); onClose() }) {
                    Text(if (s.gastgeber) tx(TR.string.zusammen_beenden) else tx(TR.string.zusammen_verlassen))
                }
            }
        },
        dismissButton = { TextButton(onClick = onClose) { Text(tx(R.string.zurueck)) } },
    )
}

/** „Sitzung beitreten" — in der Suche. */
@Composable
fun ZusammenBeitretenKnopf(model: BobcineViewModel, modifier: Modifier = Modifier) {
    var offen by remember { mutableStateOf(false) }
    LaunchedEffect(Unit) {
        ZusammenHier.anFragen(model)
    }
    if (ZusammenHier.an != true) return
    Box(modifier) { QuietButton(tx(TR.string.zusammen_beitreten)) { offen = true } }
    if (offen) ZusammenBeitreten(model) { offen = false }
}

/**
 * „123 456" — der Abstand ist nur gezeichnet. Stünde er im Text selbst,
 * bliebe die Schreibmarke nach der vierten Ziffer davor stehen, und die
 * fünfte landete an der falschen Stelle.
 */
private object CodeMitLuecke : VisualTransformation {
    override fun filter(text: AnnotatedString): TransformedText {
        if (text.length <= 3) return TransformedText(text, OffsetMapping.Identity)
        return TransformedText(
            AnnotatedString(text.text.substring(0, 3) + " " + text.text.substring(3)),
            object : OffsetMapping {
                override fun originalToTransformed(offset: Int) = if (offset <= 3) offset else offset + 1
                override fun transformedToOriginal(offset: Int) = if (offset <= 3) offset else offset - 1
            })
    }
}

@Composable
private fun ZusammenBeitreten(model: BobcineViewModel, onClose: () -> Unit) {
    var code by remember { mutableStateOf("") }
    var fehler by remember { mutableStateOf<String?>(null) }
    var laeuft by remember { mutableStateOf(false) }
    val scope = rememberCoroutineScope()

    fun beitreten() {
        val ziffern = code.filter { it.isDigit() }
        if (ziffern.length != 6) { fehler = Texte.t(Tx.CODE_SECHS_ZIFFERN); return }
        laeuft = true
        scope.launch {
            val r = model.abfragen { c ->
                val a = c.zusammenBeitreten(ziffern)
                a to c.item(a.itemId).item
            }
            laeuft = false
            val (antwort, titel) = r.wert ?: run { fehler = r.fehler; return@launch }
            ZusammenHier.starten(model.client, antwort, gastgeber = false)
            val ab = antwort.stand?.let { ZusammenSitzung.sollMs(it, antwort.jetztMs - System.currentTimeMillis(), System.currentTimeMillis()) } ?: 0L
            onClose()
            model.abspielen = Abspielen(titel, ab = ab / 1000.0)
        }
    }

    AlertDialog(
        onDismissRequest = onClose,
        title = { Text(tx(TR.string.zusammen_beitreten)) },
        text = {
            Column(verticalArrangement = Arrangement.spacedBy(10.dp)) {
                OutlinedTextField(
                    value = code,
                    onValueChange = { neu -> code = neu.filter { it.isDigit() }.take(6) },
                    visualTransformation = CodeMitLuecke,
                    label = { Text(tx(TR.string.zusammen_code)) },
                    singleLine = true,
                    textStyle = LocalTextStyle.current.copy(fontSize = 26.sp, letterSpacing = 3.sp),
                    keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.NumberPassword),
                )
                Text(tx(TR.string.zusammen_code_hinweis), color = Bobcine.label2, fontSize = 13.sp)
                fehler?.let { Text(it, color = Bobcine.bad) }
            }
        },
        confirmButton = {
            TextButton(enabled = !laeuft, onClick = { beitreten() }) { Text(tx(TR.string.zusammen_beitreten_knopf)) }
        },
        dismissButton = { TextButton(onClick = onClose) { Text(tx(TR.string.zusammen_abbrechen)) } },
    )
}

/** Endet die Sitzung von aussen, sagt es eine kurze Meldung. */
@Composable
fun ZusammenMeldung() {
    val m = ZusammenHier.meldung ?: return
    AlertDialog(
        onDismissRequest = { ZusammenHier.meldung = null },
        text = { Text(m) },
        confirmButton = { TextButton(onClick = { ZusammenHier.meldung = null }) { Text(tx(R.string.verstanden)) } },
    )
}

