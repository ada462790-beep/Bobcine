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
import androidx.compose.material.icons.filled.Add
import androidx.compose.material.icons.filled.Close
import androidx.compose.material.icons.filled.Movie
import androidx.compose.material.icons.filled.Tv
import androidx.compose.material.icons.outlined.Delete
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.platform.LocalFocusManager
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import coil.compose.AsyncImage
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.delay
import kotlinx.coroutines.withContext
import org.bobcine.core.BobcineException
import org.bobcine.core.SchonDa
import org.bobcine.core.StaffelLuecken
import org.bobcine.core.Texte
import org.bobcine.core.Tx
import org.bobcine.core.TxN
import org.bobcine.core.Wish
import org.bobcine.core.WunschGruppe
import org.bobcine.core.WunschGruppen
import org.bobcine.core.WunschStaffel
import org.bobcine.core.WunschVorschlaege
import org.bobcine.core.WunschVorschlag
import org.bobcine.core.WunschWeg

/**
 * Die Wünsche: ein Feld, um sich etwas zu wünschen, darunter „Meine
 * Wünsche" und — für Verwalter, denen der Server alle zeigt — „Von allen".
 *
 * Gebündelt nach Titeln ([WunschGruppen]): Eine Serie mit zwanzig
 * gewünschten Folgen ist eine Zeile, nicht zwanzig. Ein Tipp öffnet sie,
 * mit den einzelnen Wünschen und dem, was sich damit tun lässt.
 *
 * Beim Tippen schlägt das Feld Titel vor, wie im Browser: was TMDb kennt,
 * über den Server gefragt, mit Poster und Jahr — und dazu, ob der Titel
 * schon da ist („Ansehen") oder schon gewünscht. „Wünschen" auf der
 * Tastatur nimmt den getippten Namen allein.
 *
 * Den eigenen offenen Wunsch löschen oder einen angeschlossenen verlassen
 * geht hier; den Stand ändern Verwalter in der Verwaltung.
 */
@Composable
fun WuenscheScreen(model: BobcineViewModel, onBack: () -> Unit, onOpen: (String) -> Unit = {}) {
    var wuensche by remember { mutableStateOf<List<Wish>?>(null) }
    var ladefehler by remember { mutableStateOf<String?>(null) }
    var eingabe by rememberSaveable { mutableStateOf("") }
    var hinweis by remember { mutableStateOf<String?>(null) }
    var fehler by remember { mutableStateOf<String?>(null) }
    // Der Titel steht schon da: der Satz des Servers und „Ansehen" dazu.
    var schonDa by remember { mutableStateOf<SchonDa?>(null) }
    var reload by remember { mutableStateOf(0) }
    // Die geöffnete Gruppe, nach Schlüssel — nach dem Neuladen steht sie frisch da.
    var offen by rememberSaveable { mutableStateOf<String?>(null) }
    // Löschen oder austreten: erst nach einer Rückfrage.
    var weg by remember { mutableStateOf<List<Wish>?>(null) }
    // Die Vorschläge zum Getippten; ohne TMDb-Schlüssel beim Server gar keine.
    var vorschlaege by remember { mutableStateOf<List<WunschVorschlag>>(emptyList()) }
    var ohneTmdb by remember { mutableStateOf(false) }
    // Welche Zeile gerade geschickt wird, und welche eben gewünscht wurden.
    var laeuft by remember { mutableStateOf<String?>(null) }
    var fertig by remember { mutableStateOf(setOf<String>()) }
    val fokus = LocalFocusManager.current

    LaunchedEffect(reload) {
        val antwort = model.abfragen { it.wishes() }
        antwort.wert?.let { wuensche = it }
        ladefehler = antwort.fehler.takeIf { wuensche == null }
    }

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

    /** Schicken und melden; [schluessel] ist die Zeile, an der es sich zeigt. */
    fun schicken(schluessel: String, block: suspend () -> Unit) {
        if (laeuft != null) return
        laeuft = schluessel
        hinweis = null
        fehler = null
        schonDa = null
        fokus.clearFocus()
        // Läuft zu Ende, auch wenn man die Seite verlässt.
        model.nebenbei {
            try { block() } finally { laeuft = null }
        }
    }

    fun wuenschen(v: WunschVorschlag? = null) {
        val t = eingabe.trim()
        if (v == null && t.isEmpty()) return
        // Steht schon da: zur Titelseite statt eines Wunschs.
        val da = v?.itemId?.takeIf { v.schonDa }
        if (da != null) { onOpen(da); return }
        val k = v?.schluessel ?: FREI
        schicken(k) {
            val antwort = model.abfragen {
                if (v == null) it.wuenschen(t)
                else it.wuenschen(v.titel, v.jahr, art = v.art, tmdbId = v.tmdbId.toLongOrNull(),
                                  originaltitel = v.originaltitel, imdbId = v.imdbId)
            }
            fehler = antwort.fehler
            val a = antwort.wert ?: return@schicken
            schonDa = a.schonDa
            a.wunsch?.let { w ->
                // Neu, schon eigen oder angeschlossen — wie im Browser.
                hinweis = w.rueckmeldung
                fertig = fertig + k
                // Der gewünschte Vorschlag bleibt mit „Gewünscht" stehen, die
                // übrigen machen der Liste Platz.
                if (v == null) eingabe = "" else vorschlaege = listOf(v)
                reload++
            }
        }
    }

    // Fehlende Staffeln einer Serie, die schon da ist (StaffelLuecken.kt):
    // eine nach der anderen, jede ist ein eigener Wunsch.
    fun staffelnWuenschen(v: WunschVorschlag, nummern: List<Int>) {
        if (nummern.isEmpty()) return
        schicken(v.schluessel) {
            var n = 0
            var letzter: Wish? = null
            for (nr in nummern) {
                val antwort = model.abfragen {
                    it.wuenschen(v.titel, v.jahr, art = "series", tmdbId = v.tmdbId.toLongOrNull(), staffel = nr)
                }
                fehler = antwort.fehler
                val a = antwort.wert ?: break
                schonDa = a.schonDa
                a.wunsch?.let { letzter = it; n++ }
            }
            if (n > 0) {
                eingabe = ""
                hinweis = if (n > 1) Texte.n(TxN.STAFFELN_GEWUENSCHT, n) else letzter?.rueckmeldung
                reload++
            }
        }
    }

    fun loeschen(liste: List<Wish>) {
        schicken(WEG) {
            for (w in liste) {
                // 409 nicht_offen: Der Satz des Servers steht dann als Fehler da.
                fehler = model.abfragen { it.wunschLoeschen(w.id) }.fehler
                if (fehler != null) break
            }
            // Fehlt der Titel danach in der eigenen Liste, ist auch das Blatt zu.
            reload++
        }
    }

    val (meine, andere) = remember(wuensche) { WunschGruppen.teilen(wuensche.orEmpty()) }
    val gruppe = offen?.let { k ->
        (if (k.startsWith(MEINE)) meine else andere).firstOrNull { it.schluessel == k.substring(1) }
    }

    // Der Server ist wieder da: von selbst neu laden.
    val verbindung = LocalVerbindung.current
    val anfangs = remember { verbindung?.wiederDa }
    LaunchedEffect(verbindung?.wiederDa) {
        if (verbindung?.wiederDa != anfangs && ladefehler != null) { ladefehler = null; reload++ }
    }

    SchmaleSeite {
    LazyColumn(contentPadding = SeitenRand) {
        item(key = "kopf") {
            SeitenKopf(tx(R.string.wuensche), onBack)
            Row(verticalAlignment = Alignment.CenterVertically) {
            OutlinedTextField(
                value = eingabe,
                onValueChange = { eingabe = it; hinweis = null; fehler = null; schonDa = null; fertig = emptySet() },
                singleLine = true,
                placeholder = { Text(tx(R.string.titel_wuenschen), color = Bobcine.label3, maxLines = 1, overflow = TextOverflow.Ellipsis) },
                trailingIcon = {
                    if (eingabe.isNotEmpty()) IconButton(onClick = { eingabe = ""; vorschlaege = emptyList() }) {
                        Icon(Icons.Filled.Close, tx(R.string.leeren), tint = Bobcine.label2)
                    }
                },
                keyboardOptions = KeyboardOptions(imeAction = ImeAction.Send),
                keyboardActions = KeyboardActions(onSend = { wuenschen() }),
                shape = RoundedCornerShape(12.dp),
                colors = OutlinedTextFieldDefaults.colors(
                    focusedContainerColor = Bobcine.fill,
                    unfocusedContainerColor = Bobcine.fill,
                    focusedBorderColor = Bobcine.accent,
                    unfocusedBorderColor = Color.Transparent,
                ),
                modifier = Modifier.weight(1f).feldName(tx(R.string.titel_wuenschen)),
            )
            // Wie im Browser und auf dem iPhone: ein Knopf, der sagt, was das Feld tut.
            Spacer(Modifier.width(10.dp))
            QuietButton(tx(R.string.wuenschen), enabled = eingabe.isNotBlank() && laeuft == null,
                        modifier = Modifier.heightIn(min = 48.dp)) { wuenschen() }
            }
            vorschlaege.forEach { v ->
                val k = v.schluessel
                VorschlagZeile(model, v, laeuft = laeuft == k, gewuenscht = k in fertig, enabled = laeuft == null) { wuenschen(v) }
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
            // Kein Vorschlag passt: den Namen so wünschen, wie er dasteht.
            if (eingabe.isNotBlank() && FREI !in fertig && vorschlaege.none { it.schluessel in fertig }) {
                Row(Modifier.fillMaxWidth().clip(RoundedCornerShape(12.dp))
                        .clickable(enabled = laeuft == null, role = Role.Button) { wuenschen() }
                        .heightIn(min = 52.dp).padding(horizontal = 4.dp),
                    verticalAlignment = Alignment.CenterVertically) {
                    Box(Modifier.width(36.dp), Alignment.Center) {
                        if (laeuft == FREI) CircularProgressIndicator(color = Bobcine.label2, strokeWidth = 2.dp, modifier = Modifier.size(20.dp))
                        else Icon(Icons.Filled.Add, null, tint = Bobcine.accent)
                    }
                    Spacer(Modifier.width(12.dp))
                    Text(tx(R.string.x_wuenschen, eingabe.trim()), color = Bobcine.accent, fontSize = 15.sp,
                         fontWeight = FontWeight.SemiBold, maxLines = 2, overflow = TextOverflow.Ellipsis)
                }
            }
            hinweis?.let { Text(it, color = Bobcine.good, fontSize = 14.sp, modifier = Modifier.padding(top = 8.dp)) }
            schonDa?.let { SchonDaZeile(it) { onOpen(it.itemId) } }
            fehler?.let { Text(it, color = Bobcine.bad, fontSize = 14.sp, modifier = Modifier.padding(top = 8.dp)) }
            Text(tx(R.string.der_besitzer_sieht_den_titel),
                 color = Bobcine.label3, fontSize = 12.sp, modifier = Modifier.padding(top = 8.dp, bottom = 10.dp))
        }
        when {
            ladefehler != null && verbindung?.weg == true -> item(key = "weg") {
                Column(Modifier.fillMaxWidth().padding(vertical = 24.dp), horizontalAlignment = Alignment.CenterHorizontally) {
                    Unerreichbar(emptyList(), onErneut = { verbindung.erneut(); ladefehler = null; reload++ }, onDownloads = verbindung.onDownloads)
                }
            }
            ladefehler != null -> item(key = "fehler") {
                Column(Modifier.padding(vertical = 16.dp)) {
                    Text(ladefehler!!, color = Bobcine.bad)
                    Spacer(Modifier.height(10.dp))
                    QuietButton(tx(R.string.nochmal_versuchen)) { ladefehler = null; reload++ }
                }
            }
            wuensche == null -> item(key = "laedt") {
                Laden(Modifier.padding(vertical = 24.dp)) { reload++ }
            }
            else -> {
                item(key = "meine") { WunschTitel(tx(R.string.meine_wuensche), meine.size) }
                if (meine.isEmpty()) {
                    item(key = "meine:leer") {
                        Text(tx(R.string.noch_keine_eigenen_wuensche), color = Bobcine.label2, fontSize = 14.sp,
                             modifier = Modifier.padding(bottom = 14.dp))
                    }
                }
                items(meine, key = { MEINE + it.schluessel }) { g ->
                    WunschGruppenZeile(model, g, mitNamen = false) { offen = MEINE + g.schluessel }
                }
                if (andere.isNotEmpty()) {
                    item(key = "alle") {
                        Spacer(Modifier.height(18.dp))
                        WunschTitel(tx(R.string.von_allen), andere.size)
                    }
                    items(andere, key = { ANDERE + it.schluessel }) { g ->
                        WunschGruppenZeile(model, g, mitNamen = true) { offen = ANDERE + g.schluessel }
                    }
                }
            }
        }
    }
    }

    gruppe?.let { g ->
        WunschBlatt(model, g, laeuft = laeuft == WEG, fehler = fehler, onZu = { offen = null },
                    onOpen = { offen = null; onOpen(it) }, onWeg = { weg = it })
    }

    weg?.let { liste ->
        val erster = liste.first()
        val austreten = erster.wegArt == WunschWeg.AUSTRETEN
        val mehrere = liste.size > 1
        AlertDialog(
            onDismissRequest = { weg = null },
            title = {
                Text(if (mehrere) txn(R.plurals.n_wuensche_loeschen_frage, liste.size)
                     else tx(if (austreten) R.string.nicht_mehr_wuenschen_frage else R.string.wunsch_loeschen_frage))
            },
            text = {
                Text(when {
                    mehrere -> tx(R.string.wunsch_loeschen_text, WunschGruppen.titelVon(erster) + " · " + WunschGruppen.umfang(liste))
                    austreten -> tx(R.string.wunsch_austreten_text, erster.name)
                    else -> tx(R.string.wunsch_loeschen_text, listOf(WunschGruppen.titelVon(erster), wunschKennung(erster))
                        .filter { it.isNotEmpty() }.joinToString(" · "))
                })
            },
            confirmButton = {
                TextButton(onClick = { weg = null; loeschen(liste) }) {
                    Text(tx(if (austreten && !mehrere) R.string.nicht_mehr_wuenschen else R.string.loeschen),
                         color = if (austreten && !mehrere) Bobcine.accent else Bobcine.bad)
                }
            },
            dismissButton = { TextButton(onClick = { weg = null }) { Text(tx(R.string.abbrechen)) } },
            containerColor = Color(0xFF16161A))
    }
}

/** Zeilen, die keine Kennung haben: der frei getippte Name und das Löschen. */
private const val FREI = "frei"
private const val WEG = "weg"

/** Vor dem Schlüssel einer Gruppe, zu welchem Teil sie gehört — derselbe Titel kann in beiden stehen. */
private const val MEINE = "m"
private const val ANDERE = "a"

private val WunschVorschlag.schluessel: String get() = "$art:$tmdbId"

@Composable
private fun WunschTitel(titel: String, anzahl: Int) {
    // „Meine Wünsche · 3 Titel" — auf jedem Gerät so.
    Text(if (anzahl > 0) tx(R.string.titel_und_groesse, titel, txn(R.plurals.n_titel, anzahl)) else titel,
         fontSize = 18.sp, fontWeight = FontWeight.SemiBold,
         modifier = Modifier.padding(vertical = 6.dp).semantics { heading() })
}

/** Ein gewünschter Titel: Poster, Name, was davon gewünscht ist, der Stand. */
@Composable
internal fun WunschGruppenZeile(model: BobcineViewModel, g: WunschGruppe, mitNamen: Boolean, onClick: () -> Unit) {
    Row(Modifier.fillMaxWidth().clip(RoundedCornerShape(12.dp)).clickableRow(onClick).padding(vertical = 8.dp),
        verticalAlignment = Alignment.CenterVertically) {
        WunschPoster(model, g, 48.dp)
        Spacer(Modifier.width(14.dp))
        Column(Modifier.weight(1f)) {
            Text(g.titel, fontSize = 16.sp, maxLines = 2, overflow = TextOverflow.Ellipsis)
            wunschZeilen(g).forEach {
                Text(it, color = Bobcine.label2, fontSize = 13.sp, maxLines = 2, overflow = TextOverflow.Ellipsis)
            }
            if (mitNamen && g.namen.isNotEmpty()) {
                Text(Texte.t(Tx.VON_X, g.namen.joinToString(", ")), color = Bobcine.label3, fontSize = 13.sp,
                     maxLines = 1, overflow = TextOverflow.Ellipsis)
            }
        }
        Spacer(Modifier.width(10.dp))
        WunschStandPille(g.stand ?: "open", g.stand?.let { g.standText } ?: tx(R.string.gemischt))
        Text("›", color = Bobcine.label3, fontSize = 20.sp, modifier = Modifier.padding(horizontal = 8.dp))
    }
}

/** „2022 · Serie", darunter bei gewünschten Staffeln oder Folgen „S1: 1–3, 7 · 4 Folgen" — auf jedem Gerät so. */
internal fun wunschZeilen(g: WunschGruppe): List<String> = listOf(
    listOfNotNull(g.jahr?.toString(), if (g.istSerie) tx(R.string.wv_serie) else if (g.art != null) tx(R.string.wv_film) else null),
    listOfNotNull(g.umfang.takeIf { it.isNotEmpty() }, g.folgen.takeIf { it > 1 }?.let { Texte.n(TxN.FOLGEN_ANZAHL, it) }),
).map { it.joinToString(" · ") }.filter { it.isNotEmpty() }

@Composable
internal fun WunschPoster(model: BobcineViewModel, g: WunschGruppe, breite: androidx.compose.ui.unit.Dp) {
    Box(Modifier.width(breite).aspectRatio(2f / 3f).clip(RoundedCornerShape(6.dp)).background(Bobcine.fill), Alignment.Center) {
        // Ohne Poster das Symbol der Art, statt eines leeren Kastens.
        Icon(if (g.istSerie) Icons.Filled.Tv else Icons.Filled.Movie, null, tint = Bobcine.label3,
             modifier = Modifier.size(breite * 0.42f))
        model.client.bildUrl(g.poster)?.let { url ->
            AsyncImage(model = url, contentDescription = null, contentScale = ContentScale.Crop, modifier = Modifier.fillMaxSize())
        }
    }
}

@Composable
internal fun WunschStandPille(stand: String, text: String) {
    val (grund, schrift) = wunschFarben(stand)
    Text(text, color = schrift, fontSize = 12.sp, fontWeight = FontWeight.SemiBold, maxLines = 1,
         modifier = Modifier.clip(CircleShape).background(grund).padding(horizontal = 10.dp, vertical = 4.dp))
}

/**
 * Die Einzelheiten zu einem gewünschten Titel: jeder Wunsch mit seinem
 * Stand, die eigenen mit „Löschen" oder „Nicht mehr wünschen" — und
 * „Ansehen", wenn der Titel inzwischen da ist. [aktionen]: was die
 * Verwaltung zusätzlich anbietet.
 */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
internal fun WunschBlatt(model: BobcineViewModel, g: WunschGruppe, laeuft: Boolean, fehler: String?,
                         onZu: () -> Unit, onOpen: ((String) -> Unit)? = null, onWeg: ((List<Wish>) -> Unit)? = null,
                         aktionen: @Composable () -> Unit = {}) {
    ModalBottomSheet(onDismissRequest = onZu, containerColor = Color(0xFF16161A), contentColor = Bobcine.label,
                     sheetState = rememberModalBottomSheetState(skipPartiallyExpanded = true)) {
        LazyColumn(contentPadding = PaddingValues(start = 20.dp, end = 20.dp, bottom = 24.dp)) {
            item(key = "kopf") {
                Row(verticalAlignment = Alignment.CenterVertically) {
                    WunschPoster(model, g, 72.dp)
                    Spacer(Modifier.width(16.dp))
                    Column(Modifier.weight(1f)) {
                        Text(g.titel, fontSize = 20.sp, fontWeight = FontWeight.Bold, lineHeight = 26.sp,
                             modifier = Modifier.semantics { heading() })
                        g.originaltitel?.takeIf { it != g.titel }?.let { Text(it, color = Bobcine.label2, fontSize = 13.sp) }
                        wunschZeilen(g).forEach { Text(it, color = Bobcine.label2, fontSize = 14.sp) }
                        Text(g.standText, color = Bobcine.label2, fontSize = 14.sp)
                    }
                }
                Spacer(Modifier.height(14.dp))
                g.itemId?.let { id ->
                    if (onOpen != null) PrimaryButton(Texte.t(Tx.ANSEHEN), modifier = Modifier.fillMaxWidth()) { onOpen(id) }
                }
                aktionen()
                fehler?.let { Text(it, color = Bobcine.bad, fontSize = 14.sp, modifier = Modifier.padding(vertical = 8.dp)) }
                if (laeuft) LinearProgressIndicator(modifier = Modifier.fillMaxWidth().padding(vertical = 8.dp),
                                                    color = Bobcine.accent, trackColor = Bobcine.fill)
            }
            items(g.wuensche, key = { it.id }) { w ->
                Row(Modifier.fillMaxWidth().heightIn(min = 52.dp), verticalAlignment = Alignment.CenterVertically) {
                    Column(Modifier.weight(1f)) {
                        Text(einzelwunsch(w), fontSize = 15.sp)
                        val von = listOfNotNull(w.vonText.takeIf { w.by.isNotBlank() }, w.erstellt?.let { datum(it) }).joinToString(" · ")
                        if (von.isNotEmpty()) Text(von, color = Bobcine.label2, fontSize = 13.sp)
                    }
                    WunschStandPille(w.state, w.stateLabel)
                    val art = w.wegArt
                    if (art != null && onWeg != null) {
                        IconButton(onClick = { onWeg(listOf(w)) }, enabled = !laeuft) {
                            Icon(Icons.Outlined.Delete,
                                 tx(if (art == WunschWeg.AUSTRETEN) R.string.nicht_mehr_wuenschen else R.string.wunsch_x_loeschen, w.name),
                                 tint = Bobcine.label2)
                        }
                    }
                }
            }
            val meine = g.loeschbar
            if (onWeg != null && meine.size > 1) {
                item(key = "alle") {
                    // Bündig mit den Zeilen darüber: Der Knopf bringt 12 dp Rand mit.
                    TextButton(onClick = { onWeg(meine) }, enabled = !laeuft, modifier = Modifier.offset(x = (-12).dp)) {
                        Text(txn(R.plurals.alle_n_loeschen, meine.size), color = Bobcine.bad)
                    }
                }
            }
        }
    }
}

/** „S1 F4", „S2" — leer, wenn der ganze Titel gemeint ist. */
private fun wunschKennung(w: Wish): String = when {
    w.staffel > 0 && w.folge > 0 -> Texte.t(Tx.STAFFEL_FOLGE_KURZ, w.staffel, w.folge)
    w.staffel > 0 -> "S${w.staffel}" // sprache: fest
    else -> ""
}

private fun einzelwunsch(w: Wish): String = wunschKennung(w).ifEmpty { tx(R.string.ganzer_titel) }

/** Ein Vorschlag: kleines Poster, Titel, darunter Jahr · Art · Originaltitel, rechts der Stand. */
@Composable
private fun VorschlagZeile(model: BobcineViewModel, v: WunschVorschlag, laeuft: Boolean, gewuenscht: Boolean,
                           enabled: Boolean, onWahl: () -> Unit) {
    Row(
        Modifier.fillMaxWidth().clip(RoundedCornerShape(12.dp))
            .clickable(enabled = enabled && !gewuenscht, role = Role.Button, onClick = onWahl)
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
        // Gleich an der Zeile, was der Tipp bewirkt: Kreis, dann „Gewünscht".
        if (laeuft) {
            Spacer(Modifier.width(8.dp))
            CircularProgressIndicator(color = Bobcine.label2, strokeWidth = 2.dp, modifier = Modifier.size(22.dp))
            return@Row
        }
        val marke = when {
            gewuenscht -> "✓ " + Texte.t(Tx.WUNSCH_GEWUENSCHT)
            v.schonDa -> tx(R.string.wv_schon_da)
            v.schonGewuenscht -> tx(R.string.wv_schon_gewuenscht)
            else -> null
        }
        marke?.let {
            Spacer(Modifier.width(8.dp))
            Text(it, color = if (v.schonDa || gewuenscht) Bobcine.good else Bobcine.label2, fontSize = 12.sp,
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
