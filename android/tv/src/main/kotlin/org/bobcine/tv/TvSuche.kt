// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package org.bobcine.tv

import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.focusable
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.LazyRow
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Text
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.focus.FocusRequester
import androidx.compose.ui.focus.focusRequester
import androidx.compose.ui.focus.onFocusChanged
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.TextRange
import androidx.compose.ui.text.input.TextFieldValue
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import coil.compose.AsyncImage
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import org.bobcine.core.*

/**
 * Die Suche am Fernseher — dieselbe wie im Browser: der Server deutet die
 * Eingabe („Komödie 90er", „Filme mit Tom Hanks"), darüber stehen die
 * passenden Personen und Genres, dann die Treffer. Findet sich nichts,
 * lässt sich der Titel wünschen.
 *
 * Getippt wird mit der Bildschirmtastatur des Fernsehers; gesucht wird,
 * sobald das Tippen kurz ruht.
 */
@Composable
internal fun TvSuche(
    client: ApiClient,
    eingabe: String,
    onEingabe: (String) -> Unit,
    onOpen: (Item) -> Unit,
    onPerson: (String) -> Unit,
    onGenre: (String) -> Unit,
    onReihe: (Reihe) -> Unit = {},
    onSammlung: (Sammlung) -> Unit = {},
    // Gemeinsam schauen: nach dem Beitreten den Titel abspielen (TvZusammen.kt).
    onZusammen: (Item, Double) -> Unit = { _, _ -> },
) {
    var ergebnis by remember { mutableStateOf<Suchergebnis?>(null) }
    var sucht by remember { mutableStateOf(false) }
    var fehler by remember { mutableStateOf<String?>(null) }
    var gewuenscht by remember { mutableStateOf<String?>(null) }
    var rueckmeldung by remember { mutableStateOf<String?>(null) }
    // Oder: der Titel steht schon da — dann „Ansehen" dazu, wie im Browser.
    var schonDa by remember { mutableStateOf<SchonDa?>(null) }
    val feld = remember { FocusRequester() }
    val scope = rememberCoroutineScope()

    LaunchedEffect(Unit) {
        delay(150)
        runCatching { feld.requestFocus() }
    }

    // Das Feld hält seinen Text selbst (samt Cursor). Vorher lief jede
    // Taste über das ganze Gerüst der App (der Text lag dort, damit er beim
    // Zurückkommen bleibt) — das baute bei jedem Zeichen alles neu auf, und
    // mit der Bildschirmtastatur gingen schnell getippte Zeichen verloren.
    // Wie im Browser: Das Feld wird beim Tippen nicht neu gezeichnet, nur
    // die Treffer wechseln. Nach oben gemeldet wird erst, wenn das Tippen ruht.
    var feldWert by remember { mutableStateOf(TextFieldValue(eingabe, TextRange(eingabe.length))) }
    val text = feldWert.text

    // Erst suchen, wenn das Tippen kurz ruht — sonst eine Anfrage je Taste.
    // Eine neue Eingabe bricht die laufende Suche ab; eine ältere Antwort
    // überschreibt nie die Treffer einer neueren.
    LaunchedEffect(text) {
        val q = text.trim()
        if (q.isEmpty()) { ergebnis = null; sucht = false; onEingabe(text); return@LaunchedEffect }
        delay(300)
        onEingabe(text)
        sucht = true
        try {
            ergebnis = withContext(Dispatchers.IO) { client.search(q) }
            fehler = null
        } catch (e: BobcineException) {
            fehler = e.message
        }
        sucht = false
    }

    val q = text.trim()
    LazyColumn(contentPadding = PaddingValues(start = 56.dp, end = 56.dp, top = 16.dp, bottom = 48.dp)) {
        item(key = "bobcine:feld") {
            Column(Modifier.padding(bottom = 24.dp)) {
                OutlinedTextField(
                    value = feldWert,
                    onValueChange = { feldWert = it; gewuenscht = null },
                    singleLine = true,
                    placeholder = { Text(tx(R.string.titel_schauspieler_genre_jahr)) },
                    textStyle = TextStyle(fontSize = 22.sp),
                    modifier = Modifier.width(720.dp).focusRequester(feld).feldName(tx(R.string.titel_schauspieler_genre_jahr)))
                Spacer(Modifier.height(10.dp))
                when {
                    q.isEmpty() -> Column {
                        Text(tx(R.string.tippe_los_auch_komoedie_2019), color = Tv.label2, fontSize = 18.sp)
                        TvZusammenBeitretenKnopf(client, Modifier.padding(top = 18.dp), onAbspielen = onZusammen)
                    }
                    sucht && ergebnis == null -> Text(tx(R.string.sucht), color = Tv.label2, fontSize = 18.sp)
                    fehler != null -> Text(fehler!!, color = Tv.bad, fontSize = 18.sp)
                }
            }
        }
        val e = ergebnis
        if (q.isNotEmpty() && e != null) {
            // Filmreihen und Sammlungen, deren Name passt — „Harry Potter"
            // findet die Reihe, nicht nur die einzelnen Filme.
            if (e.hatReihenOderSammlungen) {
                item(key = "bobcine:reihen") {
                    Column(Modifier.padding(bottom = 28.dp)) {
                        Text(tx(R.string.filmreihen_und_sammlungen), fontSize = 24.sp, fontWeight = FontWeight.SemiBold)
                        Spacer(Modifier.height(4.dp))
                        TvQuerReihe(randRechts = Tv.RAND) {
                            items(e.reihen, key = { "reihe:" + it.id }) { r ->
                                TvKachel(client.reiheBildUrl(r), r.name, r.anzahlText) { onReihe(r) }
                            }
                            items(e.sammlungen, key = { "sammlung:" + it.id }) { x ->
                                TvKachel(client.sammlungBildUrl(x), x.name, x.anzahlText) { onSammlung(x) }
                            }
                        }
                    }
                }
            }
            if (e.personen.isNotEmpty()) {
                item(key = "bobcine:personen") {
                    Column(Modifier.padding(bottom = 28.dp)) {
                        Text(tx(R.string.personen), fontSize = 24.sp, fontWeight = FontWeight.SemiBold)
                        Spacer(Modifier.height(12.dp))
                        TvQuerReihe(abstand = 20.dp, vertikal = 8.dp, randRechts = Tv.RAND) {
                            items(e.personen, key = { it.name }) { p ->
                                TvPersonKachel(client, p.name, p.bild, p.anzahlText) { onPerson(p.name) }
                            }
                        }
                    }
                }
            }
            if (e.genres.isNotEmpty()) {
                item(key = "bobcine:genres") {
                    Box(Modifier.padding(bottom = 24.dp)) {
                        TvQuerReihe(abstand = 10.dp, vertikal = 6.dp, randRechts = Tv.RAND) {
                            items(e.genres, key = { it }) { g -> TvWahlPille(g, false) { onGenre(g) } }
                        }
                    }
                }
            }
            if (e.items.isNotEmpty()) {
                item(key = "bobcine:treffer") {
                    Text(e.trefferZeile, color = Tv.label2, fontSize = 18.sp,
                         modifier = Modifier.padding(bottom = 12.dp))
                }
                // Je sechs nebeneinander, wie in den Rastern — ein Raster in
                // einer Liste geht in Compose nicht, Zeilen aus Karten schon.
                val zeilen = e.items.chunked(RASTER_SPALTEN)
                items(zeilen.size, key = { "zeile:" + zeilen[it].first().id }) { i ->
                    Row(horizontalArrangement = Arrangement.spacedBy(RASTER_ABSTAND),
                        modifier = Modifier.fillMaxWidth().padding(vertical = 13.dp)) {
                        zeilen[i].forEach { t ->
                            Box(Modifier.weight(1f)) {
                                TvCard(client, t, onFocus = {}, onClick = { onOpen(t) }, breite = null)
                            }
                        }
                        // Eine angefangene Zeile: leere Plätze, damit die
                        // Karten ihre Breite behalten.
                        repeat(RASTER_SPALTEN - zeilen[i].size) { Spacer(Modifier.weight(1f)) }
                    }
                }
            } else if (!e.leer) {
                item(key = "bobcine:gedeutet") {
                    val d = e.deutung
                    Text(if (d != null && d.gedeutet) tx(R.string.kein_titel_passt_genau_gesucht, d.beschreibung)
                         else tx(R.string.kein_titel_passt_genau_aber),
                         color = Tv.label2, fontSize = 20.sp)
                }
            } else {
                // Nichts gefunden: dann lässt sich der Titel wünschen.
                item(key = "bobcine:wunsch") {
                    Column {
                        Text(tx(R.string.nichts_gefunden_fuer_x, q), fontSize = 24.sp)
                        Spacer(Modifier.height(8.dp))
                        Text(tx(R.string.du_kannst_dir_den_titel),
                             color = Tv.label2, fontSize = 18.sp)
                        Spacer(Modifier.height(20.dp))
                        val meldung = rueckmeldung
                        val da = schonDa
                        if (gewuenscht == q && meldung != null) {
                            // Neu, schon eigen oder angeschlossen — wie im Browser.
                            Text(meldung, color = Tv.good, fontSize = 18.sp)
                        } else if (gewuenscht == q && da != null) {
                            TvSchonDa(client, da, onOpen) { fehler = it }
                        } else {
                            TvButton(tx(R.string.x_wuenschen, q)) {
                                scope.launch {
                                    try {
                                        val a = withContext(Dispatchers.IO) { client.wuenschen(q) }
                                        rueckmeldung = a.wunsch?.rueckmeldung
                                        schonDa = a.schonDa
                                        gewuenscht = q
                                    } catch (ex: BobcineException) {
                                        fehler = ex.message
                                    }
                                }
                            }
                        }
                    }
                }
            }
        }
    }
}

// ---------------------------------------------------------------- Wünsche

/**
 * Die Wünsche: was ich mir gewünscht habe, und wie es steht — dazu ein
 * Feld, um mir etwas zu wünschen. Annehmen, Ablehnen und fremde Wünsche
 * löschen gehören zur Verwaltung, und die gibt es nur am Computer.
 *
 * Beim Tippen schlägt Bobcine Titel vor (TMDb, über den Server) — mit der
 * Fernbedienung nach unten und OK wählt man einen; „Wünschen" nimmt den
 * getippten Namen allein. Steht ein Titel schon da, führt OK zu ihm.
 */
@Composable
internal fun TvWuensche(client: ApiClient, verwalter: Boolean, onOpen: (Item) -> Unit = {}) {
    var wuensche by remember { mutableStateOf<List<Wish>?>(null) }
    var eingabe by remember { mutableStateOf("") }
    var hinweis by remember { mutableStateOf<String?>(null) }
    var schonDa by remember { mutableStateOf<SchonDa?>(null) }
    var fehler by remember { mutableStateOf<String?>(null) }
    var stand by remember { mutableStateOf(0) }
    // Löschen oder austreten: erst nach einer Rückfrage (Fokus auf „Abbrechen").
    var weg by remember { mutableStateOf<WunschGruppe?>(null) }
    // Nach Titeln gebündelt, die eigenen zuerst — wie im Browser und am
    // Telefon. Als lose Zeilen (je Folge eine) fand in gut dreihundert
    // Wünschen niemand etwas, schon gar nicht mit der Fernbedienung.
    val gruppen = remember(wuensche) { wuensche?.let { WunschGruppen.teilen(it) } }
    // Beim Öffnen steht der Fokus auf dem ersten Wunsch — nicht auf dem
    // Eingabefeld, sonst schöbe sich gleich die Tastatur über die Liste.
    // Gibt es noch keinen Wunsch, dann doch dort: Tippen ist das Einzige.
    val ersteZeile = remember { FocusRequester() }
    val feldFokus = remember { FocusRequester() }
    val knopfFokus = remember { FocusRequester() }
    var fokusGeholt by remember { mutableStateOf(false) }
    LaunchedEffect(gruppen) {
        val g = gruppen ?: return@LaunchedEffect
        if (fokusGeholt) return@LaunchedEffect
        fokusGeholt = true
        delay(150)
        runCatching { if (g.first.isEmpty() && g.second.isEmpty()) feldFokus.requestFocus() else ersteZeile.requestFocus() }
    }
    var vorschlaege by remember { mutableStateOf<List<WunschVorschlag>>(emptyList()) }
    var ohneTmdb by remember { mutableStateOf(false) }
    val scope = rememberCoroutineScope()

    // Wie im Browser: nach einer kurzen Pause fragen; gebremst oder nicht
    // erreichbar bleiben die alten Vorschläge stehen.
    LaunchedEffect(eingabe, ohneTmdb) {
        val t = eingabe.trim()
        if (ohneTmdb || !WunschVorschlaege.fragen(t)) {
            vorschlaege = emptyList()
            return@LaunchedEffect
        }
        delay(WunschVorschlaege.WARTEN_MS)
        val antwort = withContext(Dispatchers.IO) {
            try { client.wunschVorschlaege(t) } catch (e: BobcineException) { null }
        } ?: return@LaunchedEffect
        if (antwort.ohneSchluessel) ohneTmdb = true
        vorschlaege = antwort.liste
    }

    LaunchedEffect(stand) {
        try {
            wuensche = withContext(Dispatchers.IO) { client.wishes() }
        } catch (e: BobcineException) {
            fehler = e.message
        }
    }

    fun wuenschen(v: WunschVorschlag? = null) {
        val t = eingabe.trim()
        if (v == null && t.isEmpty()) return
        scope.launch {
            try {
                // Steht schon da: zur Titelseite statt eines Wunschs.
                val da = v?.itemId?.takeIf { v.schonDa }
                if (da != null) {
                    onOpen(withContext(Dispatchers.IO) { client.item(da) }.item)
                    return@launch
                }
                val a = withContext(Dispatchers.IO) {
                    if (v == null) client.wuenschen(t)
                    else client.wuenschen(v.titel, v.jahr, art = v.art, tmdbId = v.tmdbId.toLongOrNull(),
                                          originaltitel = v.originaltitel, imdbId = v.imdbId)
                }
                schonDa = a.schonDa
                fehler = null
                a.wunsch?.let { w ->
                    // Die gewählte Zeile verschwindet gleich: Der Fokus geht auf
                    // „Wünschen", sonst spränge er hinauf in die Leiste.
                    runCatching { knopfFokus.requestFocus() }
                    eingabe = ""
                    vorschlaege = emptyList()
                    hinweis = w.rueckmeldung
                    stand++
                }
            } catch (e: BobcineException) {
                fehler = e.message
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
            try {
                for (nr in nummern) {
                    val a = withContext(Dispatchers.IO) {
                        client.wuenschen(v.titel, v.jahr, art = "series", tmdbId = v.tmdbId.toLongOrNull(), staffel = nr)
                    }
                    schonDa = a.schonDa
                    a.wunsch?.let { letzter = it; n++ }
                }
                fehler = null
            } catch (e: BobcineException) {
                fehler = e.message
            }
            if (n > 0) {
                runCatching { knopfFokus.requestFocus() }
                eingabe = ""
                vorschlaege = emptyList()
                hinweis = if (n > 1) Texte.n(TxN.STAFFELN_GEWUENSCHT, n) else letzter?.rueckmeldung
                stand++
            }
        }
    }

    LazyColumn(contentPadding = PaddingValues(start = 56.dp, end = 56.dp, top = 16.dp, bottom = 48.dp)) {
        item {
            Column(Modifier.padding(bottom = 24.dp)) {
                TvKopf(tx(R.string.wuensche), tx(if (verwalter) R.string.was_sich_der_haushalt_wuenscht else R.string.was_du_dir_gewuenscht_hast))
                Spacer(Modifier.height(20.dp))
                Row(verticalAlignment = Alignment.CenterVertically) {
                    OutlinedTextField(
                        value = eingabe,
                        onValueChange = { eingabe = it; hinweis = null; schonDa = null },
                        singleLine = true,
                        placeholder = { Text(tx(R.string.titel_wuenschen)) },
                        textStyle = TextStyle(fontSize = 20.sp),
                        modifier = Modifier.width(560.dp).focusRequester(feldFokus).feldName(tx(R.string.titel_wuenschen)))
                    Spacer(Modifier.width(18.dp))
                    TvButton(tx(R.string.wuenschen), modifier = Modifier.focusRequester(knopfFokus)) { wuenschen() }
                }
                Spacer(Modifier.height(8.dp))
                Text(tx(R.string.der_besitzer_sieht_den_titel),
                     color = Tv.label3, fontSize = 15.sp)
                if (vorschlaege.isNotEmpty()) Spacer(Modifier.height(8.dp))
                vorschlaege.forEach { v ->
                    TvVorschlagZeile(client, v) { wuenschen(v) }
                    // Bei einer Serie, die schon da ist: je fehlender Staffel
                    // „Staffel 2 wünschen", bei mehreren auch alle auf einmal.
                    val st = v.staffeln
                    if (v.schonDa && st != null) {
                        st.fehlend.forEach { f ->
                            val zusatz = listOfNotNull(f.name.takeIf { it.isNotBlank() && it != Texte.t(Tx.STAFFEL_N, f.nr) },
                                f.folgen.takeIf { it > 0 }?.let { Texte.n(TxN.FOLGEN_ANZAHL, it) }).joinToString(" · ")
                            val marke = f.wunsch?.text ?: if (f.schonGewuenscht) tx(R.string.wv_schon_gewuenscht) else null
                            TvStaffelVorschlagZeile(Texte.t(Tx.STAFFEL_WUENSCHEN, f.nr), zusatz.takeIf { it.isNotEmpty() }, marke) {
                                staffelnWuenschen(v, listOf(f.nr))
                            }
                        }
                        if (st.fehlend.size > 1 && st.offen.size > 1) {
                            TvStaffelVorschlagZeile(Texte.t(Tx.ALLE_STAFFELN_WUENSCHEN),
                                Texte.t(Tx.STAFFELN_LISTE, StaffelLuecken.liste(st.offen.map { it.nr })), null) {
                                staffelnWuenschen(v, st.offen.map { it.nr })
                            }
                        }
                    }
                }
                hinweis?.let { Text(it, color = Tv.good, fontSize = 17.sp) }
                schonDa?.let { da -> TvSchonDa(client, da, onOpen) { fehler = it } }
                fehler?.let { Text(it, color = Tv.bad, fontSize = 17.sp) }
            }
        }
        val g = gruppen
        when {
            g == null -> item { TvLadeZeile() }
            g.first.isEmpty() && g.second.isEmpty() ->
                item { Text(tx(R.string.noch_keine_wuensche), color = Tv.label2, fontSize = 20.sp) }
            else -> {
                val (meine, andere) = g
                if (meine.isNotEmpty()) {
                    item(key = "bobcine:meine") { TvWunschTitel(tx(R.string.meine_wuensche), meine.size) }
                    items(meine, key = { "m:" + it.schluessel }) { x ->
                        TvWunschGruppenZeile(client, x, mitNamen = false, onOpen = onOpen, onFehler = { fehler = it },
                            modifier = if (x === meine.first()) Modifier.focusRequester(ersteZeile) else Modifier) { weg = x }
                    }
                }
                if (andere.isNotEmpty()) {
                    item(key = "bobcine:alle") {
                        if (meine.isNotEmpty()) Spacer(Modifier.height(18.dp))
                        TvWunschTitel(tx(R.string.von_allen), andere.size)
                    }
                    items(andere, key = { "a:" + it.schluessel }) { x ->
                        TvWunschGruppenZeile(client, x, mitNamen = true, onOpen = onOpen, onFehler = { fehler = it },
                            modifier = if (meine.isEmpty() && x === andere.first()) Modifier.focusRequester(ersteZeile)
                                       else Modifier) { weg = x }
                    }
                }
            }
        }
    }

    weg?.let { x ->
        val liste = x.loeschbar
        val erster = liste.firstOrNull()
        if (erster == null) { weg = null; return@let }
        val mehrere = liste.size > 1
        val austreten = !mehrere && erster.wegArt == WunschWeg.AUSTRETEN
        TvFrage(
            titel = if (mehrere) txn(R.plurals.n_wuensche_loeschen_frage, liste.size)
                    else tx(if (austreten) R.string.nicht_mehr_wuenschen_frage else R.string.wunsch_loeschen_frage),
            text = when {
                mehrere -> listOf(x.titel, WunschGruppen.umfang(liste)).filter { it.isNotEmpty() }.joinToString(" · ")
                austreten -> tx(R.string.wunsch_austreten_text, erster.name)
                else -> tx(R.string.wunsch_loeschen_text, erster.name)
            },
            ja = tx(if (austreten) R.string.nicht_mehr_wuenschen else R.string.loeschen),
            onNein = { weg = null },
        ) {
            weg = null
            hinweis = null
            scope.launch {
                try {
                    withContext(Dispatchers.IO) { liste.forEach { client.wunschLoeschen(it.id) } }
                    fehler = null
                } catch (e: BobcineException) {
                    // 409 nicht_offen: Der Satz des Servers sagt, warum.
                    fehler = e.message
                }
                stand++
            }
        }
    }
}

/** „Meine Wünsche · 3 Titel" — die Überschrift eines Teils der Wünsche. */
@Composable
private fun TvWunschTitel(titel: String, anzahl: Int) {
    Row(Modifier.padding(bottom = 8.dp)) {
        Text(titel, fontSize = 24.sp, fontWeight = FontWeight.SemiBold, modifier = Modifier.alignByBaseline())
        Text(" · " + Texte.n(TxN.TITEL_ANZAHL, anzahl), color = Tv.label2, fontSize = 18.sp,
             modifier = Modifier.alignByBaseline())
    }
}

/**
 * Ein gewünschter Titel: Poster, Name, darunter „2022 · Serie", was davon
 * gewünscht ist („S1: 4–24 · 21 Folgen") und von wem, rechts der Stand. Mit OK: ist der Titel da, zu
 * ihm; sonst die eigenen offenen Wünsche dazu löschen oder verlassen. Ohne
 * beides nur fokussierbar, damit sich die Liste blättern lässt.
 */
@Composable
private fun TvWunschGruppenZeile(client: ApiClient, g: WunschGruppe, mitNamen: Boolean,
                                 onOpen: (Item) -> Unit, onFehler: (String?) -> Unit,
                                 modifier: Modifier = Modifier, onWeg: () -> Unit) {
    var fokussiert by remember { mutableStateOf(false) }
    val scope = rememberCoroutineScope()
    val da = g.itemId?.takeIf { it.isNotBlank() }
    val loeschbar = g.loeschbar
    val ok: (() -> Unit)? = when {
        da != null -> ({
            scope.launch {
                try {
                    onOpen(withContext(Dispatchers.IO) { client.item(da) }.item)
                } catch (e: BobcineException) {
                    onFehler(e.message)
                }
            }
        })
        loeschbar.isNotEmpty() -> onWeg
        else -> null
    }
    Row(
        modifier
            .widthIn(max = 980.dp)
            .fillMaxWidth()
            .onFocusChanged { fokussiert = it.isFocused }
            .then(if (ok != null) Modifier.clickable(role = Role.Button, onClick = ok) else Modifier.focusable())
            .zeilenFokus(fokussiert)
            .padding(horizontal = 16.dp, vertical = 8.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Box(Modifier.width(44.dp).height(66.dp).clip(RoundedCornerShape(6.dp)).background(Color(0x1FFFFFFF)),
            contentAlignment = Alignment.Center) {
            // Ohne Poster (von Hand gewünscht): der Anfangsbuchstabe statt
            // einer leeren grauen Fläche.
            Text(g.titel.take(1), color = Tv.label2, fontSize = 22.sp, fontWeight = FontWeight.SemiBold)
            client.bildUrl(g.poster)?.let { url ->
                AsyncImage(model = url, contentDescription = null, contentScale = ContentScale.Crop,
                           modifier = Modifier.fillMaxSize())
            }
        }
        Spacer(Modifier.width(16.dp))
        Column(Modifier.weight(1f)) {
            Text(g.titel, fontSize = 20.sp, maxLines = 1, overflow = TextOverflow.Ellipsis)
            // Je eine Zeile, wie in allen Apps: „2022 · Serie", dann „S1: 4–24 ·
            // 21 Folgen", unter „Von allen" noch, wer es wünscht.
            val art = when {
                g.istSerie -> tx(R.string.wv_serie)
                g.art != null -> tx(R.string.wv_film)
                else -> ""
            }
            listOf(
                listOf(g.jahr?.takeIf { it > 0 }?.toString().orEmpty(), art).filter { it.isNotEmpty() }.joinToString(" · "),
                listOf(g.umfang, if (g.folgen > 1) Texte.n(TxN.FOLGEN_ANZAHL, g.folgen) else "")
                    .filter { it.isNotEmpty() }.joinToString(" · "),
                if (mitNamen && g.namen.isNotEmpty()) Texte.t(Tx.VON_X, g.namen.joinToString(", ")) else "",
            ).filter { it.isNotEmpty() }.forEach {
                Text(it, color = Tv.label2, fontSize = 15.sp, lineHeight = 20.sp, maxLines = 1,
                     overflow = TextOverflow.Ellipsis)
            }
        }
        // Was OK tut — nur an der Zeile im Fokus.
        if (fokussiert && ok != null) {
            val tut = when {
                da != null -> Texte.t(Tx.ANSEHEN)
                loeschbar.size == 1 && loeschbar.first().wegArt == WunschWeg.AUSTRETEN -> tx(R.string.nicht_mehr_wuenschen)
                else -> tx(R.string.loeschen)
            }
            Text(tut, color = Tv.label2, fontSize = 15.sp, modifier = Modifier.padding(horizontal = 14.dp))
        }
        val (grund, schrift) = when (g.stand) {
            "working" -> Color(0x290A84FF) to Color(0xFF4AA3FF)
            "done" -> Color(0x2930D158) to Color(0xFF30D158)
            "declined" -> Color(0x24FF453A) to Color(0xFFFF6961)
            else -> Color(0x3D787880) to Tv.label2
        }
        Text(if (g.stand != null) g.standText else tx(R.string.gemischt), color = schrift, fontSize = 15.sp,
             fontWeight = FontWeight.SemiBold, maxLines = 1,
             modifier = Modifier.clip(CircleShape).background(grund)
                 .padding(horizontal = 14.dp, vertical = 5.dp))
    }
}

/** Ein Vorschlag beim Wünschen: Poster, Titel, Jahr · Art · Originaltitel, rechts der Stand. */
@Composable
private fun TvVorschlagZeile(client: ApiClient, v: WunschVorschlag, onWahl: () -> Unit) {
    var fokussiert by remember { mutableStateOf(false) }
    Row(
        Modifier
            .widthIn(max = 980.dp)
            .fillMaxWidth()
            .onFocusChanged { fokussiert = it.isFocused }
            .clickable(role = Role.Button, onClick = onWahl)
            .zeilenFokus(fokussiert)
            .padding(horizontal = 16.dp, vertical = 8.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Box(Modifier.width(44.dp).height(66.dp).clip(RoundedCornerShape(6.dp)).background(Color(0x1FFFFFFF)),
            contentAlignment = Alignment.Center) {
            Text(v.titel.take(1), color = Tv.label2, fontSize = 22.sp, fontWeight = FontWeight.SemiBold)
            client.bildUrl(v.poster)?.let { url ->
                AsyncImage(model = url, contentDescription = null, contentScale = ContentScale.Crop,
                           modifier = Modifier.fillMaxSize())
            }
        }
        Spacer(Modifier.width(16.dp))
        Column(Modifier.weight(1f)) {
            Text(v.titel, fontSize = 20.sp, maxLines = 1, overflow = TextOverflow.Ellipsis)
            val zusatz = listOfNotNull(v.jahr.takeIf { it > 0 }?.toString(),
                tx(if (v.istSerie) R.string.wv_serie else R.string.wv_film), v.originaltitel)
            Text(zusatz.joinToString(" · "), color = Tv.label2, fontSize = 15.sp,
                 maxLines = 1, overflow = TextOverflow.Ellipsis)
            // „Staffel 1 da · Staffel 2 fehlt" bei einer Serie, die schon da ist.
            v.staffeln?.stand?.takeIf { v.schonDa && it.isNotEmpty() }?.let {
                Text(it, color = Color.White, fontSize = 15.sp)
            }
        }
        val marke = when {
            v.schonDa -> tx(R.string.wv_schon_da)
            v.schonGewuenscht -> tx(R.string.wv_schon_gewuenscht)
            else -> null
        }
        marke?.let {
            Text(it, color = if (v.schonDa) Tv.good else Tv.label2, fontSize = 15.sp, fontWeight = FontWeight.SemiBold,
                 modifier = Modifier.clip(CircleShape).background(Color(0x3D787880))
                     .padding(horizontal = 14.dp, vertical = 5.dp))
        }
    }
}

/** „„Matrix (2019)" steht schon in der Bibliothek." — und „Ansehen" dazu, wie im Browser. */
@Composable
private fun TvSchonDa(client: ApiClient, schonDa: SchonDa, onOpen: (Item) -> Unit, onFehler: (String?) -> Unit) {
    val scope = rememberCoroutineScope()
    Row(verticalAlignment = Alignment.CenterVertically, modifier = Modifier.padding(top = 6.dp)) {
        Text(schonDa.satz, color = Color.White, fontSize = 18.sp)
        Spacer(Modifier.width(18.dp))
        TvButton(Texte.t(Tx.ANSEHEN)) {
            scope.launch {
                try {
                    onOpen(withContext(Dispatchers.IO) { client.item(schonDa.itemId) }.item)
                } catch (e: BobcineException) {
                    onFehler(e.message)
                }
            }
        }
    }
}
