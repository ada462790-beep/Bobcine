// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package org.bobcine.tv

import android.os.Handler
import android.os.Looper
import android.view.KeyEvent
import androidx.compose.animation.core.animateFloatAsState
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.Text
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.scale
import androidx.compose.ui.focus.FocusRequester
import androidx.compose.ui.focus.focusRequester
import androidx.compose.ui.focus.onFocusChanged
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.input.key.KeyEventType
import androidx.compose.ui.input.key.onPreviewKeyEvent
import androidx.compose.ui.input.key.type
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.compose.ui.window.Dialog
import androidx.compose.ui.window.DialogProperties
import androidx.media3.common.Player
import androidx.media3.exoplayer.ExoPlayer
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import org.bobcine.core.ApiClient
import org.bobcine.core.BobcineException
import org.bobcine.core.Item
import org.bobcine.core.Texte
import org.bobcine.core.Tx
import org.bobcine.core.ZusammenAntwort
import org.bobcine.core.ZusammenSitzung
import org.bobcine.texte.R as TR

/*
 * Gemeinsam schauen auf dem Fernseher (bobcine-core/Zusammen.kt, Server
 * api/zusammen.go). In der Leiste des Players ein Knopf: Code erzeugen und
 * gross zeigen, Teilnehmer, beenden. In der Suche „Sitzung beitreten" mit
 * einem Ziffernfeld — bedienbar mit dem Steuerkreuz oder den Zifferntasten
 * der Fernbedienung. Die nächste Folge nimmt die Sitzung mit — von hier
 * gestartet oder von einem anderen Gerät ([TvZusammenWechsel]).
 */

/** Die Sitzung dieses Fernsehers — höchstens eine. */
internal object TvZusammenHier {
    var sitzung: ZusammenSitzung? by mutableStateOf(null)
        private set
    var stand by mutableStateOf(0)
        private set
    var an: Boolean? by mutableStateOf(null)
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

    fun playerOffen(itemId: String) { offen[itemId] = (offen[itemId] ?: 0) + 1 }

    /** Kommt nicht gleich ein neuer Player für denselben Titel (Fassung, Teil), endet die Teilnahme. */
    fun playerZu(itemId: String) {
        offen[itemId] = (offen[itemId] ?: 1) - 1
        haupt.postDelayed({
            if ((offen[itemId] ?: 0) <= 0 && sitzung?.itemId == itemId) verlassen()
        }, 2000)
    }

    /** Für welche Anmeldung [an] gilt — ein anderer Server kann es anders halten. */
    private var gefragtMit: String? = null

    /** Einmal je Anmeldung. Ohne Antwort (gerade kein Netz) fragt der nächste Player wieder. */
    suspend fun anFragen(client: ApiClient) {
        val t = client.token
        if (an != null && gefragtMit == t) return
        an = try { withContext(Dispatchers.IO) { client.zusammenAn() } } catch (e: BobcineException) { null }
        gefragtMit = t
    }
}

/** Hält den Player bei der Sitzung — wie auf dem Telefon. [startMs]: wo dieser Titel beginnt. */
@Composable
internal fun TvZusammenAbgleich(player: ExoPlayer?, item: Item, startMs: Long, vorherMs: () -> Long) {
    val s = TvZusammenHier.sitzung
    val stand = TvZusammenHier.stand
    val vorher by rememberUpdatedState(vorherMs)

    DisposableEffect(item.id) {
        TvZusammenHier.playerOffen(item.id)
        onDispose { TvZusammenHier.playerZu(item.id) }
    }
    // Ein anderer Titel startet hier (die nächste Folge): Die Sitzung geht
    // mit — ausser zu einem Trailer oder Extra.
    LaunchedEffect(item.id, s) {
        if (s == null || s.itemId == item.id || s.wechselZiel != null) return@LaunchedEffect
        if (item.kind == "movie" || item.kind == "episode") s.titelWechseln(item.id, startMs, pausiert = false)
        else TvZusammenHier.verlassen()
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
internal fun TvZusammenWechsel(client: ApiClient, aktuellId: String, onWechsel: (Item, Double) -> Unit) {
    val s = TvZusammenHier.sitzung
    val stand = TvZusammenHier.stand
    val wechsel by rememberUpdatedState(onWechsel)
    LaunchedEffect(s, stand, aktuellId) {
        val ziel = s?.wechselZiel ?: return@LaunchedEffect
        if (ziel == aktuellId) { s.titelGeoeffnet(ziel); return@LaunchedEffect }
        val neu = try { withContext(Dispatchers.IO) { client.item(ziel).item } } catch (e: BobcineException) { return@LaunchedEffect }
        if (TvZusammenHier.sitzung !== s || s.wechselZiel != ziel) return@LaunchedEffect
        s.titelGeoeffnet(ziel)
        wechsel(neu, (s.sollMs() ?: 0L) / 1000.0)
    }
}

/** Das Symbol: zwei Köpfe. */
@Composable
private fun TvZusammenSymbol(farbe: Color, modifier: Modifier) {
    Canvas(modifier) {
        val w = size.width
        val strich = Stroke(width = w * 0.08f)
        drawCircle(farbe, radius = w * 0.14f, center = Offset(w * 0.36f, w * 0.32f), style = strich)
        drawCircle(farbe, radius = w * 0.11f, center = Offset(w * 0.68f, w * 0.38f), style = strich)
        drawArc(farbe, 180f, 180f, false, topLeft = Offset(w * 0.12f, w * 0.56f),
                size = Size(w * 0.48f, w * 0.48f), style = strich)
        drawArc(farbe, 200f, 160f, false, topLeft = Offset(w * 0.52f, w * 0.6f),
                size = Size(w * 0.36f, w * 0.36f), style = strich)
    }
}

/** Der Knopf in der Leiste des Players, samt Tafel. */
@Composable
internal fun TvZusammenKnopf(client: ApiClient, item: Item, player: ExoPlayer?, vorherMs: () -> Long,
                             modifier: Modifier = Modifier, onFocus: (Boolean) -> Unit) {
    LaunchedEffect(Unit) { TvZusammenHier.anFragen(client) }
    val s = TvZusammenHier.sitzung
    @Suppress("UNUSED_VARIABLE") val stand = TvZusammenHier.stand
    var tafel by remember { mutableStateOf(false) }
    if (TvZusammenHier.an != true && s == null) return
    if (item.kind != "movie" && item.kind != "episode") return
    val aktiv = s != null && s.itemId == item.id
    var fokussiert by remember { mutableStateOf(false) }
    val skalierung by animateFloatAsState(if (fokussiert) 1.12f else 1f, label = "fokus")
    val name = if (aktiv) tx(TR.string.zusammen_n_dabei, s!!.teilnehmer.size) else tx(TR.string.zusammen_titel)
    Box(
        modifier
            .size(60.dp)
            .scale(skalierung)
            .onFocusChanged { fokussiert = it.isFocused; onFocus(it.isFocused) }
            .semantics { contentDescription = name }
            .clickable(role = Role.Button) { tafel = true }
            .clip(CircleShape)
            .background(if (fokussiert) Color.White else if (aktiv) Tv.accent else Color(0x8C000000)),
        contentAlignment = Alignment.Center,
    ) {
        TvZusammenSymbol(if (fokussiert) Color.Black else Color.White, Modifier.size(30.dp))
    }
    if (tafel) TvZusammenTafel(client, item, player, vorherMs) { tafel = false }
}

@Composable
private fun TvZusammenTafel(client: ApiClient, item: Item, player: ExoPlayer?, vorherMs: () -> Long,
                            onClose: () -> Unit) {
    val s = TvZusammenHier.sitzung?.takeIf { it.itemId == item.id }
    @Suppress("UNUSED_VARIABLE") val stand = TvZusammenHier.stand
    var fehler by remember { mutableStateOf<String?>(null) }
    var laeuft by remember { mutableStateOf(false) }
    val scope = rememberCoroutineScope()
    val anfang = remember { FocusRequester() }
    LaunchedEffect(s) {
        if (s?.gastgeber == true) s.codeAnfordern()
        delay(100)
        runCatching { anfang.requestFocus() }
    }

    Dialog(onDismissRequest = onClose, properties = DialogProperties(usePlatformDefaultWidth = false)) {
        Box(Modifier.fillMaxSize()) {
            Column(
                Modifier.align(Alignment.Center).width(640.dp)
                    .clip(RoundedCornerShape(22.dp)).background(Color(0xFF16161B))
                    .padding(32.dp),
                verticalArrangement = Arrangement.spacedBy(14.dp),
            ) {
                Text(tx(TR.string.zusammen_titel), fontSize = 30.sp, fontWeight = FontWeight.SemiBold)
                if (s == null) {
                    Text(tx(TR.string.zusammen_erklaerung), fontSize = 19.sp, color = Tv.label2)
                    fehler?.let { Text(it, color = Tv.bad, fontSize = 18.sp) }
                    Row(horizontalArrangement = Arrangement.spacedBy(16.dp)) {
                        TvButton(tx(TR.string.zusammen_code_erzeugen), Modifier.focusRequester(anfang)) {
                            if (laeuft) return@TvButton
                            laeuft = true
                            scope.launch {
                                val pos = vorherMs() + (player?.currentPosition ?: 0L)
                                val pausiert = player?.playWhenReady == false
                                try {
                                    val a = withContext(Dispatchers.IO) { client.zusammenAnlegen(item.id, pos, pausiert) }
                                    TvZusammenHier.starten(client, a, gastgeber = true)
                                    fehler = null
                                } catch (e: BobcineException) {
                                    fehler = e.message
                                }
                                laeuft = false
                            }
                        }
                        TvButton(tx(TR.string.zusammen_abbrechen)) { onClose() }
                    }
                } else {
                    if (s.gastgeber) {
                        if (s.codeGueltig) {
                            Text(tx(TR.string.zusammen_code_dort_eingeben), fontSize = 19.sp, color = Tv.label2)
                            Text(ZusammenSitzung.codeAnzeige(s.code), fontSize = 64.sp, fontWeight = FontWeight.Bold,
                                 letterSpacing = 8.sp)
                            Text(tx(TR.string.zusammen_code_gilt), fontSize = 16.sp, color = Tv.label2)
                        } else {
                            Text(tx(TR.string.zusammen_code_abgelaufen), fontSize = 19.sp, color = Tv.label2)
                        }
                    }
                    Text(tx(TR.string.zusammen_dabei), fontSize = 21.sp, fontWeight = FontWeight.SemiBold)
                    if (s.teilnehmer.isEmpty()) Text(tx(TR.string.zusammen_verbindet), fontSize = 19.sp, color = Tv.label2)
                    s.teilnehmer.forEach { t ->
                        val zusatz = listOfNotNull(
                            tx(TR.string.zusammen_hat_gestartet).takeIf { t.gastgeber },
                            tx(TR.string.zusammen_du).takeIf { t.ich })
                        Text(t.name + zusatz.joinToString("") { " · $it" }, fontSize = 19.sp)
                    }
                    Row(horizontalArrangement = Arrangement.spacedBy(16.dp)) {
                        TvButton(tx(R.string.zurueck), Modifier.focusRequester(anfang)) { onClose() }
                        if (s.gastgeber && !s.codeGueltig) TvButton(tx(TR.string.zusammen_neuer_code)) { s.codeAnfordern() }
                        TvButton(if (s.gastgeber) tx(TR.string.zusammen_beenden) else tx(TR.string.zusammen_verlassen)) {
                            TvZusammenHier.verlassen()
                            onClose()
                        }
                    }
                }
            }
        }
    }
}

/** „Sitzung beitreten" — auf der Suchseite. [onAbspielen] startet den Titel. */
@Composable
internal fun TvZusammenBeitretenKnopf(client: ApiClient, modifier: Modifier = Modifier,
                                      onAbspielen: (Item, Double) -> Unit) {
    LaunchedEffect(Unit) { TvZusammenHier.anFragen(client) }
    var offen by remember { mutableStateOf(false) }
    if (TvZusammenHier.an != true) return
    TvButton(tx(TR.string.zusammen_beitreten), modifier) { offen = true }
    if (offen) TvZusammenBeitreten(client, onClose = { offen = false }, onAbspielen = onAbspielen)
}

/** Alle Tasten des Ziffernfelds gleich breit — so breit, dass „Abbrechen" hineinpasst. */
private val ZIFFER = 150.dp

@Composable
private fun TvZusammenBeitreten(client: ApiClient, onClose: () -> Unit, onAbspielen: (Item, Double) -> Unit) {
    var ziffern by remember { mutableStateOf("") }
    var fehler by remember { mutableStateOf<String?>(null) }
    var laeuft by remember { mutableStateOf(false) }
    val scope = rememberCoroutineScope()
    val anfang = remember { FocusRequester() }
    LaunchedEffect(Unit) {
        delay(100)
        runCatching { anfang.requestFocus() }
    }

    fun beitreten() {
        if (ziffern.length != 6) { fehler = Texte.t(Tx.CODE_SECHS_ZIFFERN); return }
        if (laeuft) return
        laeuft = true
        scope.launch {
            try {
                val (antwort, titel) = withContext(Dispatchers.IO) {
                    val a = client.zusammenBeitreten(ziffern)
                    a to client.item(a.itemId).item
                }
                TvZusammenHier.starten(client, antwort, gastgeber = false)
                val jetzt = System.currentTimeMillis()
                val ab = antwort.stand?.let { ZusammenSitzung.sollMs(it, antwort.jetztMs - jetzt, jetzt) } ?: 0L
                onClose()
                onAbspielen(titel, ab / 1000.0)
            } catch (e: BobcineException) {
                fehler = e.message
                ziffern = ""
            }
            laeuft = false
        }
    }

    fun taste(z: Char) {
        fehler = null
        if (ziffern.length < 6) ziffern += z
        if (ziffern.length == 6) beitreten()
    }

    Dialog(onDismissRequest = onClose, properties = DialogProperties(usePlatformDefaultWidth = false)) {
        Box(
            Modifier.fillMaxSize()
                // Die Zifferntasten der Fernbedienung gehen direkt ins Feld.
                .onPreviewKeyEvent { e ->
                    if (e.type != KeyEventType.KeyDown) return@onPreviewKeyEvent false
                    val k = e.nativeKeyEvent.keyCode
                    when (k) {
                        in KeyEvent.KEYCODE_0..KeyEvent.KEYCODE_9 -> { taste('0' + (k - KeyEvent.KEYCODE_0)); true }
                        in KeyEvent.KEYCODE_NUMPAD_0..KeyEvent.KEYCODE_NUMPAD_9 -> { taste('0' + (k - KeyEvent.KEYCODE_NUMPAD_0)); true }
                        KeyEvent.KEYCODE_DEL -> { ziffern = ziffern.dropLast(1); true }
                        else -> false
                    }
                },
        ) {
            Column(
                Modifier.align(Alignment.Center).width(560.dp)
                    .clip(RoundedCornerShape(22.dp)).background(Color(0xFF16161B))
                    .padding(horizontal = 32.dp, vertical = 24.dp),
                horizontalAlignment = Alignment.CenterHorizontally,
                // Knapp gehalten: Mit den grossen Knöpfen war das Feld höher
                // als der Bildschirm, und von „Löschen", „0" und „Abbrechen"
                // sah man nur den oberen Rand.
                verticalArrangement = Arrangement.spacedBy(10.dp),
            ) {
                Text(tx(TR.string.zusammen_beitreten), fontSize = 30.sp, fontWeight = FontWeight.SemiBold)
                val anzeige = ziffern.padEnd(6, '·')
                Text(anzeige.substring(0, 3) + " " + anzeige.substring(3), fontSize = 44.sp,
                     fontWeight = FontWeight.Bold, letterSpacing = 8.sp,
                     modifier = Modifier.semantics { contentDescription = ziffern })
                Text(tx(TR.string.zusammen_code_hinweis), fontSize = 17.sp, color = Tv.label2,
                     textAlign = TextAlign.Center)
                fehler?.let { Text(it, color = Tv.bad, fontSize = 18.sp) }
                val reihen = listOf("123", "456", "789")
                reihen.forEachIndexed { i, reihe ->
                    Row(horizontalArrangement = Arrangement.spacedBy(14.dp)) {
                        reihe.forEachIndexed { j, z ->
                            TvButton(z.toString(), if (i == 0 && j == 0) Modifier.focusRequester(anfang).width(ZIFFER)
                                     else Modifier.width(ZIFFER)) { taste(z) }
                        }
                    }
                }
                Row(horizontalArrangement = Arrangement.spacedBy(14.dp)) {
                    TvButton(tx(TR.string.zusammen_loeschen), Modifier.width(ZIFFER)) { ziffern = ziffern.dropLast(1); fehler = null }
                    TvButton("0", Modifier.width(ZIFFER)) { taste('0') }
                    TvButton(tx(TR.string.zusammen_abbrechen), Modifier.width(ZIFFER)) { onClose() }
                }
            }
        }
    }
}

/** Endet die Sitzung von aussen, sagt es das hier. */
@Composable
internal fun TvZusammenMeldung() {
    val m = TvZusammenHier.meldung ?: return
    val anfang = remember { FocusRequester() }
    LaunchedEffect(m) {
        delay(100)
        runCatching { anfang.requestFocus() }
    }
    Dialog(onDismissRequest = { TvZusammenHier.meldung = null }) {
        Column(
            Modifier.clip(RoundedCornerShape(22.dp)).background(Color(0xFF16161B)).padding(32.dp),
            verticalArrangement = Arrangement.spacedBy(18.dp),
        ) {
            Text(m, fontSize = 20.sp)
            TvButton(tx(R.string.zurueck), Modifier.focusRequester(anfang)) { TvZusammenHier.meldung = null }
        }
    }
}
