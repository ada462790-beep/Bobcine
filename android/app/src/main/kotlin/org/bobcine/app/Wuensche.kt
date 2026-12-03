// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package org.bobcine.app

import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.KeyboardActions
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.ArrowBack
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import coil.compose.AsyncImage
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import org.bobcine.core.BobcineException
import org.bobcine.core.SchonDa
import org.bobcine.core.StaffelLuecken
import org.bobcine.core.Texte
import org.bobcine.core.Tx
import org.bobcine.core.TxN
import org.bobcine.core.Wish
import org.bobcine.core.WunschStaffel
import org.bobcine.core.WunschVorschlaege
import org.bobcine.core.WunschVorschlag
import org.bobcine.core.WunschWeg

/**
 * Die Wünsche: was ich mir gewünscht habe, und wie es steht — dazu ein
 * Feld, um mir etwas zu wünschen. Der Besitzer sieht den Titel und wer ihn
 * gewünscht hat, sonst nichts.
 *
 * Beim Tippen schlägt das Feld Titel vor, wie im Browser: was TMDb kennt,
 * über den Server gefragt, mit Poster und Jahr — und dazu, ob der Titel
 * schon da ist („Ansehen") oder schon gewünscht. „Wünschen" daneben nimmt
 * den getippten Namen allein.
 *
 * Annehmen, Ablehnen und fremde Wünsche löschen gehören zur Verwaltung,
 * und die gibt es nur am Computer. Hier steht deshalb nur der Stand; den
 * eigenen offenen Wunsch löschen oder einen angeschlossenen verlassen
 * geht auch hier.
 */
@Composable
fun WuenscheScreen(model: BobcineViewModel, onBack: () -> Unit, onOpen: (String) -> Unit = {}) {
    var wuensche by remember { mutableStateOf<List<Wish>?>(null) }
    var eingabe by remember { mutableStateOf("") }
    var hinweis by remember { mutableStateOf<String?>(null) }
    // Der Titel steht schon da: der Satz des Servers und „Ansehen" dazu.
    var schonDa by remember { mutableStateOf<SchonDa?>(null) }
    var reload by remember { mutableStateOf(0) }
    // Löschen oder austreten: erst nach einer Rückfrage.
    var weg by remember { mutableStateOf<Wish?>(null) }
    // Die Vorschläge zum Getippten; ohne TMDb-Schlüssel beim Server gar keine.
    var vorschlaege by remember { mutableStateOf<List<WunschVorschlag>>(emptyList()) }
    var ohneTmdb by remember { mutableStateOf(false) }
    val error by model.error.collectAsStateWithLifecycle()
    val scope = rememberCoroutineScope()

    LaunchedEffect(reload) { wuensche = model.fetch { it.wishes() } ?: wuensche ?: emptyList() }

    // Erst fragen, wenn eine kurze Pause entsteht (wie im Browser). Tippt
    // jemand weiter, bricht Compose die alte Frage ab. Gebremst oder TMDb
    // nicht erreichbar: die alten Vorschläge bleiben, wünschen geht trotzdem.
    LaunchedEffect(eingabe, ohneTmdb) {
        val t = eingabe.trim()
        if (ohneTmdb || !WunschVorschlaege.fragen(t)) {
            vorschlaege = emptyList()
            return@LaunchedEffect
        }
        delay(WunschVorschlaege.WARTEN_MS)
        val antwort = withContext(Dispatchers.IO) {
            try { model.client.wunschVorschlaege(t) } catch (e: BobcineException) { null }
        } ?: return@LaunchedEffect
        if (antwort.ohneSchluessel) ohneTmdb = true
        vorschlaege = antwort.liste
    }

    fun wuenschen(v: WunschVorschlag? = null) {
        val t = eingabe.trim()
        if (v == null && t.isEmpty()) return
        // Steht schon da: zur Titelseite statt eines Wunschs.
        if (v != null && v.schonDa && v.itemId != null) {
            onOpen(v.itemId!!)
            return
        }
        scope.launch {
            val a = model.fetch {
                if (v == null) it.wuenschen(t)
                else it.wuenschen(v.titel, v.jahr, art = v.art, tmdbId = v.tmdbId.toLongOrNull(),
                                  originaltitel = v.originaltitel, imdbId = v.imdbId)
            } ?: return@launch
            schonDa = a.schonDa
            a.wunsch?.let { w ->
                eingabe = ""
                vorschlaege = emptyList()
                // Neu, schon eigen oder angeschlossen — wie im Browser.
                hinweis = w.rueckmeldung
                reload++
            }
        }
    }

    // Fehlende Staffeln einer Serie, die schon da ist (StaffelLuecken.kt):
    // eine nach der anderen, jede ist ein eigener Wunsch.
    fun staffelnWuenschen(v: WunschVorschlag, nummern: List<Int>) {
        if (nummern.isEmpty()) return
        scope.launch {
            var n = 0
            var letzter: Wish? = null
            for (nr in nummern) {
                val a = model.fetch {
                    it.wuenschen(v.titel, v.jahr, art = "series", tmdbId = v.tmdbId.toLongOrNull(), staffel = nr)
                } ?: break
                schonDa = a.schonDa
                a.wunsch?.let { letzter = it; n++ }
            }
            if (n > 0) {
                eingabe = ""
                vorschlaege = emptyList()
                hinweis = if (n > 1) Texte.n(TxN.STAFFELN_GEWUENSCHT, n) else letzter?.rueckmeldung
                reload++
            }
        }
    }

    LazyColumn(contentPadding = PaddingValues(16.dp)) {
        item {
            IconButton(onClick = onBack) { Icon(Icons.Filled.ArrowBack, tx(R.string.zurueck), tint = Color.White) }
            Text(tx(R.string.wuensche), fontSize = 28.sp, fontWeight = FontWeight.Bold)
            Text(if (model.isAdmin) tx(R.string.was_sich_der_haushalt_wuenscht)
                 else tx(R.string.was_du_dir_gewuenscht_hast),
                 color = Bobcine.label2, fontSize = 14.sp)
            Spacer(Modifier.height(18.dp))
            Row(verticalAlignment = Alignment.CenterVertically) {
                OutlinedTextField(
                    value = eingabe,
                    onValueChange = { eingabe = it; hinweis = null; schonDa = null },
                    singleLine = true,
                    placeholder = { Text(tx(R.string.titel_wuenschen), color = Bobcine.label3) },
                    keyboardOptions = KeyboardOptions(imeAction = ImeAction.Send),
                    keyboardActions = KeyboardActions(onSend = { wuenschen() }),
                    shape = RoundedCornerShape(12.dp),
                    colors = OutlinedTextFieldDefaults.colors(
                        focusedContainerColor = Bobcine.fill,
                        unfocusedContainerColor = Bobcine.fill,
                        focusedBorderColor = Bobcine.accent,
                        unfocusedBorderColor = Color.Transparent,
                    ),
                    modifier = Modifier.weight(1f),
                )
                Spacer(Modifier.width(10.dp))
                PrimaryButton(tx(R.string.wuenschen), eingabe.isNotBlank()) { wuenschen() }
            }
            vorschlaege.forEach { v ->
                VorschlagZeile(model, v) { wuenschen(v) }
                // Bei einer Serie, die schon da ist: je fehlender Staffel
                // „Staffel 2 wünschen", bei mehreren auch alle auf einmal.
                if (v.schonDa) {
                    val st = v.staffeln
                    st?.fehlend?.forEach { f -> StaffelVorschlagZeile(f) { staffelnWuenschen(v, listOf(f.nr)) } }
                    if (st != null && st.fehlend.size > 1 && st.offen.size > 1) {
                        StaffelVorschlagZeile(null, Texte.t(Tx.ALLE_STAFFELN_WUENSCHEN),
                            Texte.t(Tx.STAFFELN_LISTE, StaffelLuecken.liste(st.offen.map { it.nr }))) {
                            staffelnWuenschen(v, st.offen.map { it.nr })
                        }
                    }
                }
            }
            Text(tx(R.string.der_besitzer_sieht_den_titel),
                 color = Bobcine.label3, fontSize = 12.sp, modifier = Modifier.padding(top = 8.dp))
            hinweis?.let { Text(it, color = Bobcine.good, fontSize = 14.sp, modifier = Modifier.padding(top = 6.dp)) }
            schonDa?.let { SchonDaZeile(it) { onOpen(it.itemId) } }
            error?.let { Text(it, color = Bobcine.bad, fontSize = 14.sp, modifier = Modifier.padding(top = 6.dp)) }
            Spacer(Modifier.height(18.dp))
        }
        val liste = wuensche
        when {
            liste == null -> item {
                Box(Modifier.fillMaxWidth().height(80.dp), Alignment.Center) {
                    CircularProgressIndicator(color = Bobcine.label2)
                }
            }
            liste.isEmpty() -> item { Text(tx(R.string.noch_keine_wuensche), color = Bobcine.label2) }
            else -> items(liste, key = { it.id }) { w -> WunschZeile(w) { weg = w } }
        }
    }

    weg?.let { w ->
        val art = w.wegArt ?: WunschWeg.LOESCHEN
        val austreten = art == WunschWeg.AUSTRETEN
        AlertDialog(
            onDismissRequest = { weg = null },
            title = { Text(tx(if (austreten) R.string.nicht_mehr_wuenschen_frage else R.string.wunsch_loeschen_frage)) },
            text = {
                Text(if (austreten) tx(R.string.wunsch_austreten_text, w.name)
                     else tx(R.string.wunsch_loeschen_text, w.name))
            },
            confirmButton = {
                TextButton(onClick = {
                    weg = null
                    hinweis = null
                    // 409 nicht_offen: Der Satz des Servers steht dann als Fehler da.
                    model.send(onDone = { reload++ }) { it.wunschLoeschen(w.id) }
                }) {
                    Text(tx(if (austreten) R.string.nicht_mehr_wuenschen else R.string.loeschen),
                         color = if (austreten) Bobcine.accent else Bobcine.bad)
                }
            },
            dismissButton = { TextButton(onClick = { weg = null }) { Text(tx(R.string.abbrechen)) } },
            containerColor = Color(0xFF16161A))
    }
}

/** Ein Vorschlag: kleines Poster, Titel, darunter Jahr · Art · Originaltitel, rechts der Stand. */
@Composable
private fun VorschlagZeile(model: BobcineViewModel, v: WunschVorschlag, onWahl: () -> Unit) {
    Row(
        Modifier.fillMaxWidth().clip(RoundedCornerShape(12.dp)).clickable(onClick = onWahl)
            .padding(vertical = 8.dp, horizontal = 4.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Box(Modifier.width(36.dp).height(54.dp).clip(RoundedCornerShape(6.dp)).background(Bobcine.fill)) {
            model.client.bildUrl(v.poster)?.let { url ->
                AsyncImage(model = url, contentDescription = null, contentScale = ContentScale.Crop,
                           modifier = Modifier.fillMaxSize())
            }
        }
        Spacer(Modifier.width(12.dp))
        Column(Modifier.weight(1f)) {
            Text(v.titel, fontSize = 16.sp, maxLines = 2, overflow = TextOverflow.Ellipsis)
            val zusatz = listOfNotNull(v.jahr.takeIf { it > 0 }?.toString(),
                tx(if (v.istSerie) R.string.wv_serie else R.string.wv_film), v.originaltitel)
            Text(zusatz.joinToString(" · "), color = Bobcine.label2, fontSize = 13.sp,
                 maxLines = 1, overflow = TextOverflow.Ellipsis)
            // „Staffel 1 da · Staffel 2 fehlt" bei einer Serie, die schon da ist.
            v.staffeln?.stand?.takeIf { v.schonDa && it.isNotEmpty() }?.let {
                Text(it, color = Bobcine.label, fontSize = 13.sp)
            }
        }
        val marke = when {
            v.schonDa -> tx(R.string.wv_schon_da)
            v.schonGewuenscht -> tx(R.string.wv_schon_gewuenscht)
            else -> null
        }
        marke?.let {
            Spacer(Modifier.width(8.dp))
            Text(it, color = if (v.schonDa) Bobcine.good else Bobcine.label2, fontSize = 12.sp,
                 fontWeight = FontWeight.SemiBold,
                 modifier = Modifier.clip(CircleShape).background(Bobcine.fill)
                     .padding(horizontal = 10.dp, vertical = 4.dp))
        }
    }
}

/** „+ Staffel 2 wünschen" unter einer Serie, die schon da ist — rechts der Stand, wenn sie gewünscht ist. */
@Composable
private fun StaffelVorschlagZeile(
    f: WunschStaffel?,
    titel: String = Texte.t(Tx.STAFFEL_WUENSCHEN, f?.nr ?: 0),
    zusatz: String? = f?.let { s ->
        listOfNotNull(s.name.takeIf { it.isNotBlank() && it != Texte.t(Tx.STAFFEL_N, s.nr) },
            s.folgen.takeIf { it > 0 }?.let { Texte.n(TxN.FOLGEN_ANZAHL, it) }).joinToString(" · ").takeIf { it.isNotEmpty() }
    },
    onWahl: () -> Unit,
) {
    Row(
        Modifier.fillMaxWidth().clip(RoundedCornerShape(12.dp)).clickable(onClick = onWahl)
            .padding(start = 24.dp, end = 4.dp, top = 6.dp, bottom = 6.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Text("+", color = Bobcine.accent, fontSize = 16.sp, fontWeight = FontWeight.Bold,
             modifier = Modifier.clip(CircleShape).background(Bobcine.fill).padding(horizontal = 9.dp, vertical = 1.dp))
        Spacer(Modifier.width(12.dp))
        Column(Modifier.weight(1f)) {
            Text(titel, color = Bobcine.accent, fontSize = 15.sp, fontWeight = FontWeight.SemiBold)
            zusatz?.let { Text(it, color = Bobcine.label2, fontSize = 13.sp, maxLines = 1, overflow = TextOverflow.Ellipsis) }
        }
        val marke = when {
            f?.wunsch != null -> f.wunsch!!.text
            f?.schonGewuenscht == true -> tx(R.string.wv_schon_gewuenscht)
            else -> null
        }
        marke?.let {
            Spacer(Modifier.width(8.dp))
            Text(it, color = Bobcine.label2, fontSize = 12.sp, fontWeight = FontWeight.SemiBold,
                 modifier = Modifier.clip(CircleShape).background(Bobcine.fill).padding(horizontal = 10.dp, vertical = 4.dp))
        }
    }
}

@Composable
private fun WunschZeile(w: Wish, onWeg: () -> Unit) {
    Row(Modifier.fillMaxWidth().padding(vertical = 10.dp), verticalAlignment = Alignment.CenterVertically) {
        Column(Modifier.weight(1f)) {
            Text(w.titelZeile, fontSize = 16.sp)
            Text(w.vonText, color = Bobcine.label2, fontSize = 13.sp)
        }
        val (grund, schrift) = wunschFarben(w.state)
        Text(w.stateLabel, color = schrift, fontSize = 12.sp, fontWeight = FontWeight.SemiBold,
             modifier = Modifier.clip(CircleShape).background(grund)
                 .padding(horizontal = 10.dp, vertical = 4.dp))
        // Den eigenen offenen Wunsch löschen, einen angeschlossenen verlassen.
        w.wegArt?.let { art ->
            TextButton(onClick = onWeg) {
                Text(tx(if (art == WunschWeg.AUSTRETEN) R.string.nicht_mehr_wuenschen else R.string.loeschen),
                     color = Bobcine.label2, fontSize = 13.sp)
            }
        }
    }
}

/** Die Farben des Stands — dieselben wie im Browser. */
fun wunschFarben(state: String): Pair<Color, Color> = when (state) {
    "working" -> Color(0x290A84FF) to Color(0xFF4AA3FF)
    "done" -> Color(0x2930D158) to Color(0xFF30D158)
    "declined" -> Color(0x24FF453A) to Color(0xFFFF6961)
    else -> Color(0x3D787880) to Bobcine.label2
}

/** „„Matrix (2019)" steht schon in der Bibliothek." — und „Ansehen" dazu, wie im Browser. */
@Composable
internal fun SchonDaZeile(schonDa: SchonDa, onAnsehen: () -> Unit) {
    Row(verticalAlignment = Alignment.CenterVertically, modifier = Modifier.padding(top = 6.dp)) {
        Text(schonDa.satz, color = Bobcine.label, fontSize = 14.sp, modifier = Modifier.weight(1f, fill = false))
        Spacer(Modifier.width(10.dp))
        QuietButton(Texte.t(Tx.ANSEHEN)) { onAnsehen() }
    }
}
