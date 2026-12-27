// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

@file:OptIn(androidx.compose.ui.ExperimentalComposeUiApi::class)

package org.bobcine.tv

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.combinedClickable
import androidx.compose.foundation.focusable
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.LazyRow
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Text
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.layout.layout
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.draw.alpha
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.scale
import androidx.compose.ui.focus.FocusRequester
import androidx.compose.ui.focus.focusRequester
import androidx.compose.ui.focus.onFocusChanged
import androidx.compose.ui.focus.focusRestorer
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.compose.ui.window.Dialog
import androidx.compose.ui.window.DialogProperties
import androidx.compose.animation.core.animateFloatAsState
import coil.compose.AsyncImage
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import org.bobcine.core.*

/**
 * Die Titelseite und die Listen auf dem Fernseher.
 *
 * Ein Druck auf einen Titel öffnet seine Seite: dort steht „Abspielen"
 * vorn unter dem Fokus — ein zweiter Druck, und es läuft. Darunter, wie im
 * Browser: die Technik-Zeile, „Von vorn", Merken, Zur Liste, Gesehen,
 * Bewerten; bei einer Serie die Staffeln mit ihren Folgen; die Besetzung
 * (ein Druck führt zu allem mit der Person), die Filmreihe, ähnliche
 * Titel, die geteilten Bewertungen im Haushalt und die Dateien.
 *
 * Wer aus einer Liste kommt, kann den Titel dort herausnehmen oder nach
 * vorn und hinten schieben.
 *
 * Und wie überall: Listen zeigen, was jemand bewusst hineingelegt hat.
 * Nicht, was jemand schaut.
 */

/** Ein Titel, der offen ist — und falls aus einer Liste, welche und wo. */
internal data class TvTitelZiel(
    val item: Item,
    val liste: Liste? = null,
    val index: Int = -1,
    // Eine Serie, von einer Folge aus geöffnet: deren Staffel offen und
    // der Fokus auf der Folge — nicht Staffel 1 und „Abspielen".
    val staffel: String? = null,
    val folge: String? = null,
)

@Composable
internal fun TvTitel(
    client: ApiClient,
    ziel: TvTitelZiel,
    prefs: Map<String, String>,
    onPlay: (TvAbspielen) -> Unit,
    onOpen: (Item) -> Unit,
    onOpenZiel: (TvTitelZiel) -> Unit = { onOpen(it.item) },
    onPerson: (String) -> Unit,
    onReihe: (String) -> Unit,
    onListeGeaendert: () -> Unit,
    onClose: () -> Unit,
) {
    var detail by remember { mutableStateOf<ItemDetail?>(null) }
    var stand by remember { mutableStateOf(0) }
    // Ob dieses Gerät die Datei direkt abspielt — für die Technik-Zeile.
    var direkt by remember { mutableStateOf<Boolean?>(null) }
    var staffel by remember { mutableStateOf<String?>(null) }
    var folgen by remember { mutableStateOf<List<Item>?>(null) }
    // Bei einer Serie die Folge, die „Weiterschauen" startet (der Server
    // weiss sie): ihre Staffel ist offen, und beim Hineingehen in die
    // Folgen steht der Fokus auf ihr.
    var weiter by remember { mutableStateOf<Item?>(null) }
    // Die Liste, aus der man kommt, und der Platz darin — beides ändert
    // sich, wenn der Titel verschoben wird.
    var liste by remember { mutableStateOf(ziel.liste) }
    var platz by remember { mutableStateOf(ziel.index) }
    var hinweis by remember { mutableStateOf<String?>(null) }
    var sucht by remember { mutableStateOf(false) }
    var zurListe by remember { mutableStateOf(false) }
    var entfernen by remember { mutableStateOf(false) }
    var bewerten by remember { mutableStateOf(false) }
    val scope = rememberCoroutineScope()
    val anfang = remember { FocusRequester() }

    LaunchedEffect(stand) {
        try {
            val d = withContext(Dispatchers.IO) { client.item(ziel.item.id) }
            detail = d
            if (d.item.kind == "series" && d.seasons.isNotEmpty()) {
                weiter = withContext(Dispatchers.IO) { oderNull { client.weiterInSerie(ziel.item.id) } }
            }
            if (staffel == null) {
                // Welche Staffel offen ist — wie im Browser: die zuletzt
                // gewählte (von einer Folge aus geöffnet, eine Staffel
                // gedrückt, zurück aus dem Player), sonst die der nächsten
                // Folge, sonst die erste. Nicht immer Staffel 1.
                val gemerkt = client.gemerkteStaffel(ziel.item.id) ?: ziel.staffel
                // Eine fehlende Staffel (zuletzt gewählt) bleibt gewählt — wie im Browser.
                staffel = if (StaffelLuecken.istFehlend(gemerkt) && StaffelLuecken.fehltZu(d, gemerkt) != null) gemerkt
                          else AmStueck.startStaffel(d.seasons, weiter?.parentId, gemerkt)?.id
            }
            val datei = d.playable
            if (datei != null && direkt == null) {
                direkt = withContext(Dispatchers.IO) {
                    oderNull { client.istDirekt(datei, client.plan(datei.id)) }
                }
            }
        } catch (e: BobcineException) {
            hinweis = e.message
        }
    }
    LaunchedEffect(staffel, stand) {
        val st = staffel ?: return@LaunchedEffect
        // Eine fehlende Staffel hat beim Server keine Folgen: nur ihre Info.
        if (StaffelLuecken.istFehlend(st)) { folgen = emptyList(); return@LaunchedEffect }
        folgen = try {
            AmStueck.folgenOrdnen(withContext(Dispatchers.IO) { client.children(st) })
        } catch (e: BobcineException) {
            emptyList()
        }
    }

    // Der Fokus steht gleich auf „Abspielen" — das will man hier meistens,
    // und so kostet die Titelseite genau einen Druck mehr als vorher.
    LaunchedEffect(Unit) {
        kotlinx.coroutines.delay(100)
        runCatching { anfang.requestFocus() }
    }

    // Von einer Folge aus geöffnet: sobald ihre Staffel da ist, die Folge
    // ins Bild holen und den Fokus daraufsetzen — ein Druck spielt sie.
    val seite = androidx.compose.foundation.lazy.rememberLazyListState()
    val folgenLeiste = androidx.compose.foundation.lazy.rememberLazyListState()
    val folgenFokus = remember { FocusRequester() }
    var zurFolge by remember { mutableStateOf(ziel.folge) }
    var folgeFokussiert by remember { mutableStateOf(false) }
    // Welche Folgenkarte den Fokus bekommt: die, von der man kommt, sonst
    // die nächste Folge — beides nur in ihrer eigenen Staffel.
    val fokusFolge = when {
        ziel.folge != null && staffel == ziel.staffel -> ziel.folge
        else -> weiter?.takeIf { it.parentId == staffel }?.id
    }
    // Ob die Karte gerade zusammengesetzt ist (eine LazyRow setzt nur die
    // sichtbaren zusammen) — sonst greift der FocusRequester ins Leere.
    var fokusKarteDa by remember { mutableStateOf(false) }
    // Direkt geöffnet: die nächste Folge in der Leiste ins Bild holen, ohne
    // den Fokus von „Abspielen" wegzunehmen — erst wer hinuntergeht, landet
    // auf ihr (focusRestorer unten).
    LaunchedEffect(folgen, fokusFolge) {
        if (zurFolge != null) return@LaunchedEffect
        val gesucht = fokusFolge ?: return@LaunchedEffect
        val f = folgen ?: return@LaunchedEffect
        val i = f.indexOfFirst { it.id == gesucht }
        if (i > 0) folgenLeiste.scrollToItem(maxOf(0, i - 1))
    }
    LaunchedEffect(folgen) {
        val gesucht = zurFolge ?: return@LaunchedEffect
        val f = folgen ?: return@LaunchedEffect
        zurFolge = null
        if (staffel != ziel.staffel) return@LaunchedEffect
        val i = f.indexOfFirst { it.id == gesucht }
        if (i < 0) return@LaunchedEffect
        seite.scrollToItem(1)
        folgenLeiste.scrollToItem(maxOf(0, i - 1))
        // Die Karte steht erst nach ein, zwei Bildern bereit, und der
        // Startfokus auf „Abspielen" kommt womöglich noch dazwischen: so
        // lange nachfassen, bis die Folge den Fokus wirklich hat.
        repeat(30) {
            kotlinx.coroutines.delay(100)
            if (folgeFokussiert) return@LaunchedEffect
            runCatching { folgenFokus.requestFocus() }
        }
    }

    val d = detail
    val item = d?.item ?: ziel.item
    val l = liste
    val staffeln = AmStueck.staffelnOrdnen(d?.seasons ?: emptyList())
    // Die Leiste mit den fehlenden Staffeln dazwischen (StaffelLuecken.kt).
    val eintraege = d?.let { StaffelLuecken.eintraege(it.seasons, it.fehlendeStaffeln) } ?: emptyList()
    // Fehlende Staffeln wünschen: was gerade geschickt wird, was gewünscht ist.
    var staffelLaeuft by remember { mutableStateOf(setOf<Int>()) }
    var staffelGewuenscht by remember { mutableStateOf(mapOf<Int, WunschStand>()) }
    var staffelMeldung by remember { mutableStateOf(mapOf<Int, String>()) }
    // Dasselbe für fehlende Folgen (Staffel → Folge) und „Fehlende Folgen wünschen".
    var folgeLaeuft by remember { mutableStateOf(setOf<Pair<Int, Int>>()) }
    var folgeGewuenscht by remember { mutableStateOf(mapOf<Pair<Int, Int>, WunschStand>()) }
    var folgeMeldung by remember { mutableStateOf(mapOf<Pair<Int, Int>, String>()) }
    var fehlendeLaeuft by remember { mutableStateOf(false) }
    var fehlendeMeldung by remember { mutableStateOf<String?>(null) }
    fun folgeWuenschen(serie: ItemDetail, staffelNr: Int, f: FehlendeFolge) {
        val k = staffelNr to f.nr
        if (k in folgeLaeuft) return
        folgeLaeuft = folgeLaeuft + k
        folgeMeldung = folgeMeldung - k
        scope.launch {
            try {
                val a = withContext(Dispatchers.IO) { client.folgeWuenschen(serie, staffelNr, f.nr) }
                a.wunsch?.let { w ->
                    folgeGewuenscht = folgeGewuenscht + (k to WunschStand.aus(w))
                    folgeMeldung = folgeMeldung + (k to w.rueckmeldung)
                }
                a.schonDa?.let { folgeMeldung = folgeMeldung + (k to it.satz); stand++ }
            } catch (e: BobcineException) {
                folgeMeldung = folgeMeldung + (k to (e.message ?: Texte.t(Tx.FEHLER_ALLGEMEIN)))
            } finally {
                folgeLaeuft = folgeLaeuft - k
            }
        }
    }
    fun fehlendeWuenschen(serie: ItemDetail) {
        if (fehlendeLaeuft) return
        fehlendeLaeuft = true
        fehlendeMeldung = null
        scope.launch {
            try {
                val n = withContext(Dispatchers.IO) { client.fehlendeWuenschen(serie.item.id) }
                fehlendeMeldung = n.satz
                folgeGewuenscht = emptyMap()
                staffelGewuenscht = emptyMap()
                stand++
            } catch (e: BobcineException) {
                fehlendeMeldung = e.message ?: Texte.t(Tx.FEHLER_ALLGEMEIN)
            } finally {
                fehlendeLaeuft = false
            }
        }
    }
    fun staffelWuenschen(serie: ItemDetail, f: FehlendeStaffel) {
        if (f.staffel in staffelLaeuft) return
        staffelLaeuft = staffelLaeuft + f.staffel
        staffelMeldung = staffelMeldung - f.staffel
        scope.launch {
            try {
                val a = withContext(Dispatchers.IO) { client.staffelWuenschen(serie, f.staffel) }
                a.wunsch?.let { w ->
                    staffelGewuenscht = staffelGewuenscht + (f.staffel to WunschStand.aus(w))
                    staffelMeldung = staffelMeldung + (f.staffel to w.rueckmeldung)
                }
                a.schonDa?.let { staffelMeldung = staffelMeldung + (f.staffel to it.satz); stand++ }
            } catch (e: BobcineException) {
                staffelMeldung = staffelMeldung + (f.staffel to (e.message ?: Texte.t(Tx.FEHLER_ALLGEMEIN)))
            } finally {
                staffelLaeuft = staffelLaeuft - f.staffel
            }
        }
    }
    // Mehrere Fassungen desselben Films: „Abspielen" startet die Standard-
    // Fassung; eine andere wählt man im Player unter „Qualität".

    // Was „Abspielen" heisst, hängt davon ab, woher man kommt: aus einer
    // Liste läuft die Liste ab hier weiter; eine Serie beginnt bei ihrer
    // ersten offenen Folge; ein Film ist ein Film.
    fun abspielen(ab: Double? = null, dateiId: String? = null) {
        if (sucht) return
        sucht = true
        hinweis = null
        scope.launch {
            try {
                val start = withContext(Dispatchers.IO) {
                    val folge = Abspielfolge(client)
                    when {
                        l != null && platz >= 0 ->
                            folge.naechstesInListe(l.items, platz)
                                ?.let { TvAbspielen(it.titel, l.items, it.index, listenName = l.name) }
                        item.kind == "series" ->
                            folge.naechstesInListe(listOf(item), 0)?.let { TvAbspielen(it.titel) }
                        else -> TvAbspielen(item, ab = ab, dateiId = dateiId)
                    }
                }
                if (start != null) onPlay(start)
                else hinweis = if (item.kind == "series") tx(R.string.alle_folgen_sind_gesehen_oder)
                               else tx(R.string.ab_hier_ist_nichts_was)
            } catch (e: BobcineException) {
                hinweis = e.message
            }
            sucht = false
        }
    }

    /** Etwas am eigenen Stand ändern — danach neu laden. */
    fun aendern(block: (ApiClient) -> Unit) {
        scope.launch {
            try {
                withContext(Dispatchers.IO) { block(client) }
                stand++
            } catch (e: BobcineException) {
                hinweis = e.message
            }
        }
    }

    /** Den Titel in der Liste verschieben, aus der man kommt. */
    fun verschieben(schritt: Int) {
        val li = l ?: return
        val von = platz
        val nach = von + schritt
        if (von < 0 || nach < 0 || nach >= li.items.size) return
        val neu = li.items.toMutableList()
        val t = neu.removeAt(von)
        neu.add(nach, t)
        liste = li.copy(items = neu)
        platz = nach
        scope.launch {
            try {
                withContext(Dispatchers.IO) { client.orderPlaylist(li.id, neu.map { it.id }) }
                onListeGeaendert()
            } catch (e: BobcineException) {
                hinweis = e.message
            }
        }
    }

    Box(Modifier.fillMaxSize()) {
        TvHintergrund(client, item)
        LazyColumn(state = seite, contentPadding = PaddingValues(start = 56.dp, end = 56.dp, bottom = 56.dp)) {
            item(key = "bobcine:kopf") {
                Column(Modifier.fillParentMaxHeight(0.94f).padding(top = 48.dp),
                       verticalArrangement = Arrangement.Bottom) {
                    // Eine Folge sagt, zu welcher Serie sie gehört.
                    if (item.kind == "episode") {
                        val kennung = Titelseite.folgenKennung(item)
                        listOfNotNull(item.seriesTitle, kennung.takeIf { it.isNotBlank() })
                            .takeIf { it.isNotEmpty() }?.let {
                                Text(it.joinToString(" · "), color = Tv.label2, fontSize = 22.sp,
                                     fontWeight = FontWeight.SemiBold)
                            }
                    }
                    Text(item.title, fontSize = 52.sp, fontWeight = FontWeight.Bold,
                         maxLines = 2, overflow = TextOverflow.Ellipsis,
                         modifier = Modifier.widthIn(max = 1000.dp))
                    item.originalTitle?.takeIf { it.isNotBlank() && it != item.title }?.let {
                        Text(it, color = Tv.label2, fontSize = 18.sp)
                    }
                    // Die Wertungen gut sichtbar in einer eigenen Reihe, darunter
                    // die ruhige Eckdatenzeile — wie im Browser.
                    val wertungen = d?.wertungen ?: Titelseite.wertungen(item)
                    if (wertungen.isNotEmpty()) {
                        Spacer(Modifier.height(12.dp))
                        WertungenZeile(wertungen, gross = true)
                    }
                    Spacer(Modifier.height(8.dp))
                    Text(
                        buildList {
                            val zeile = Titelseite.eckdaten(item)
                            if (zeile.isNotEmpty()) add(zeile)
                            if (item.kind == "series") add(tx(R.string.serie))
                            if (item.kind != "series" && item.finished) add(tx(R.string.gesehen))
                            // „Teil 2 von 5" bei einem Film aus einer Filmreihe.
                            d?.reiheTeil?.let { add(it.text) }
                            if (l != null) add(tx(R.string.aus_x_x_von_x, l.name, platz + 1, l.items.size))
                        }.joinToString(" · "),
                        color = Tv.label2, fontSize = 18.sp)
                    // Auflösung, HDR, Ton, Sprachen, Untertitel, direkt oder umgewandelt.
                    val technik = Technik.abzeichen(item, d?.playable, direkt, d?.files ?: emptyList())
                    if (technik.isNotEmpty()) {
                        Spacer(Modifier.height(12.dp))
                        TvTechnikZeile(technik)
                    }
                    item.overview?.takeIf { it.isNotBlank() }?.let {
                        Spacer(Modifier.height(14.dp))
                        Text(it, color = Tv.label2, fontSize = 17.sp, lineHeight = 25.sp,
                             maxLines = 4, overflow = TextOverflow.Ellipsis,
                             modifier = Modifier.widthIn(max = 900.dp))
                        // Von DeepL oder LibreTranslate übersetzt: leise darunter.
                        if (d?.beschreibungMaschinell == true) {
                            Text(tx(R.string.ut_maschinell), color = Tv.label3, fontSize = 14.sp,
                                 modifier = Modifier.padding(top = 4.dp))
                        }
                    }
                    Spacer(Modifier.height(26.dp))
                    // Die Reihe läuft bis an den rechten Bildrand (wie auf
                    // Apple TV): Vorher endete sie am Seitenrand, 56 dp
                    // davor, und schnitt den letzten Knopf mitten im Wort ab
                    // („Als gesehen m") — es sah kaputt aus statt nach „da
                    // geht es weiter".
                    LazyRow(Modifier.fillMaxWidth().ueberRand(8.dp, Tv.RAND), horizontalArrangement = Arrangement.spacedBy(14.dp),
                            contentPadding = PaddingValues(start = 8.dp, end = Tv.RAND, top = 6.dp, bottom = 6.dp),
                            verticalAlignment = Alignment.CenterVertically) {
                        item(key = "abspielen") {
                            TvButton(
                                when {
                                    l != null -> tx(R.string.ab_hier_abspielen)
                                    item.kind == "series" -> Titelseite.serienText(item, folgen ?: emptyList())
                                    // „· 2 Sprachen", „· 2 Qualitäten" oder „· 2 Fassungen";
                                    // gewählt wird im Player.
                                    else -> Titelseite.abspielText(item) +
                                        (Fassungen.hinweis(Fassungen.liste(d?.files ?: emptyList()))?.let { " · $it" } ?: "")
                                },
                                gross = true,
                                modifier = Modifier.focusRequester(anfang),
                            ) { abspielen() }
                        }
                        if (l == null && item.kind != "series" && Titelseite.hatStand(item)) {
                            item(key = "vonvorn") {
                                TvButton(tx(R.string.von_vorn)) {
                                    abspielen(ab = 0.0)
                                }
                            }
                        }
                        // Bei einer Folge: zur Serie mit allen Staffeln.
                        val serie = d?.seriesId ?: item.seriesId
                        if (item.kind == "episode" && serie != null) {
                            item(key = "serie") {
                                TvButton(tx(R.string.serie)) {
                                    scope.launch {
                                        try {
                                            // Mit der Staffel dieser Folge, nicht mit Staffel 1 —
                                            // sie gilt dann als gewählt (wie im Browser).
                                            item.parentId?.let { client.staffelMerken(serie, it) }
                                            onOpenZiel(TvTitelZiel(withContext(Dispatchers.IO) { client.item(serie) }.item,
                                                                   staffel = item.parentId, folge = item.id))
                                        } catch (e: BobcineException) {
                                            hinweis = e.message
                                        }
                                    }
                                }
                            }
                        }
                        item(key = "merken") {
                            TvButton(if (item.onList) tx(R.string.aus_der_merkliste) else tx(R.string.merken)) {
                                aendern { c -> if (item.onList) c.removeFromWatchlist(item.id) else c.addToWatchlist(item.id) }
                            }
                        }
                        // Das Herz gleich neben „Merken" — für Filme und Serien.
                        if (item.kind == "movie" || item.kind == "series") {
                            item(key = "herz") {
                                TvHerz(item.favorite) {
                                    aendern { c -> if (item.favorite) c.removeFavorite(item.id) else c.addFavorite(item.id) }
                                }
                            }
                        }
                        // In eine Liste kommen Filme und Serien — so will es der Server.
                        if (item.kind == "movie" || item.kind == "series") {
                            item(key = "zurliste") { TvButton(tx(R.string.zur_liste)) { zurListe = true } }
                        }
                        item(key = "gesehen") {
                            // Bei einer Serie: alle Folgen (der Server markiert sie).
                            TvButton(when {
                                item.finished && item.kind == "series" -> tx(R.string.serie_nicht_mehr_als_gesehen)
                                item.kind == "series" -> tx(R.string.ganze_serie_als_gesehen)
                                item.finished -> tx(R.string.nicht_mehr_als_gesehen)
                                else -> tx(R.string.als_gesehen_markieren)
                            }) {
                                aendern { c -> if (item.finished) c.clearFinished(item.id) else c.markFinished(item.id) }
                            }
                        }
                        item(key = "bewerten") {
                            TvButton(if (item.myRating > 0) "★ " + tx(R.string.x_zehntel, item.myRating)
                                     else tx(R.string.bewerten)) { bewerten = true }
                        }
                        if (l != null && l.darfAendern) {
                            item(key = "vor") { TvButton(tx(R.string.nach_vorn)) { verschieben(-1) } }
                            item(key = "zurueck") { TvButton(tx(R.string.nach_hinten)) { verschieben(1) } }
                            item(key = "raus") { TvButton(tx(R.string.aus_der_liste_nehmen)) { entfernen = true } }
                        }
                        item(key = "schliessen") { TvButton(tx(R.string.zurueck)) { onClose() } }
                    }
                    (hinweis ?: d?.let { Titelseite.nichtAbspielbar(it) })?.let {
                        Spacer(Modifier.height(12.dp))
                        Text(it, color = Tv.label2, fontSize = 17.sp)
                    }
                    Spacer(Modifier.height(24.dp))
                }
            }

            // Staffeln als Pillen, darunter die Folgen der gewählten — ein
            // Druck spielt die Folge ab.
            if (eintraege.isNotEmpty()) {
                item(key = "bobcine:staffeln") {
                    Column(Modifier.padding(bottom = 30.dp)) {
                        // Viele Staffeln (ab sieben): nur die Zahlen, „Specials"
                        // ausgeschrieben — wie im Browser. Mit der Fernbedienung
                        // landet der Fokus beim Hineingehen auf der gewählten.
                        val kompakt = StaffelLuecken.kompakt(eintraege)
                        Text(if (kompakt) Texte.t(Tx.STAFFELN) else tx(R.string.folgen_2),
                             fontSize = 24.sp, fontWeight = FontWeight.SemiBold)
                        Spacer(Modifier.height(12.dp))
                        if (eintraege.size > 1) {
                            val gewaehlt = remember { FocusRequester() }
                            val leiste = androidx.compose.foundation.lazy.rememberLazyListState()
                            LaunchedEffect(staffel, eintraege.size) {
                                val i = eintraege.indexOfFirst { it.id == staffel }
                                if (i >= 0) leiste.scrollToItem(maxOf(0, i - 2))
                            }
                            LazyRow(state = leiste,
                                    horizontalArrangement = Arrangement.spacedBy(10.dp),
                                    contentPadding = PaddingValues(start = 4.dp, end = Tv.RAND, top = 6.dp, bottom = 6.dp),
                                    modifier = Modifier.ueberRand(4.dp, Tv.RAND).focusRestorer { gewaehlt }) {
                                items(eintraege, key = { it.id }) { st ->
                                    TvWahlPille(st.knopf(kompakt), st.id == staffel,
                                                modifier = (if (st.id == staffel) Modifier.focusRequester(gewaehlt) else Modifier)
                                                    .semantics { contentDescription = st.beschreibung },
                                                blass = st.fehlt != null) {
                                        client.staffelMerken(item.id, st.id)
                                        if (staffel != st.id) { staffel = st.id; folgen = null }
                                    }
                                }
                            }
                            Spacer(Modifier.height(8.dp))
                        }
                        val f = folgen
                        // Die gewählte Staffel auf einmal — oder zurück, wenn alles gesehen ist.
                        // Die Specials sind Staffel 0 (der Server lässt die 0 weg).
                        val staffelNr = staffeln.firstOrNull { it.id == staffel }
                            ?.let { if (AmStueck.istSpecials(it)) 0 else it.seasonNo } ?: f?.firstOrNull()?.seasonNo
                        if (!f.isNullOrEmpty() && staffelNr != null) {
                            val alle = f.all { it.finished }
                            Row(verticalAlignment = Alignment.CenterVertically,
                                modifier = Modifier.padding(vertical = 6.dp)) {
                                TvButton(if (alle) tx(R.string.staffel_nicht_mehr_als_gesehen) else tx(R.string.staffel_als_gesehen)) {
                                    aendern { c ->
                                        if (alle) c.clearFinished(item.id, staffel = staffelNr)
                                        else c.markFinished(item.id, staffel = staffelNr)
                                    }
                                }
                                Spacer(Modifier.width(18.dp))
                                Text(tx(R.string.eine_folge_lange_druecken_als),
                                     color = Tv.label3, fontSize = 15.sp)
                            }
                        }
                        // Alles, was fehlt und schon gesendet ist, auf einmal wünschen.
                        val nochOffen = d != null && StaffelLuecken.offenZuWuenschen(d) > 0 &&
                            (d.fehlendeStaffeln.any { it.wuenschbar && it.staffel !in staffelGewuenscht } ||
                                d.fehlendeFolgen.any { s -> s.folgen.any { it.wuenschbar && (s.staffel to it.nr) !in folgeGewuenscht } })
                        if (d != null && (nochOffen || fehlendeMeldung != null)) {
                            Row(verticalAlignment = Alignment.CenterVertically,
                                modifier = Modifier.padding(vertical = 6.dp)) {
                                if (nochOffen) {
                                    TvButton(Texte.t(Tx.FEHLENDE_FOLGEN_WUENSCHEN) + if (fehlendeLaeuft) " …" else "") {
                                        if (!fehlendeLaeuft) fehlendeWuenschen(d)
                                    }
                                    Spacer(Modifier.width(18.dp))
                                } else {
                                    // Erledigt: der Knopf wird zum Stand und hält den Fokus.
                                    TvStand("✓ " + Texte.t(Tx.SCHON_ALLES_GEWUENSCHT))
                                    Spacer(Modifier.width(18.dp))
                                }
                                fehlendeMeldung?.let { Text(it, color = Tv.label2, fontSize = 16.sp) }
                            }
                        }
                        when {
                            f == null -> Box(Modifier.height(120.dp), Alignment.CenterStart) {
                                CircularProgressIndicator(color = Tv.label2)
                            }
                            f.isEmpty() -> {
                                val fehlt = d?.let { StaffelLuecken.fehltZu(it, staffel) }
                                if (d != null && fehlt != null) {
                                    TvStaffelFehltInfo(client, fehlt,
                                        wunsch = staffelGewuenscht[fehlt.staffel] ?: fehlt.wunsch,
                                        laeuft = fehlt.staffel in staffelLaeuft,
                                        meldung = staffelMeldung[fehlt.staffel]) { staffelWuenschen(d, fehlt) }
                                } else {
                                    Text(tx(R.string.in_dieser_staffel_liegt_noch), color = Tv.label2, fontSize = 18.sp)
                                }
                            }
                            else -> LazyRow(state = folgenLeiste,
                                            horizontalArrangement = Arrangement.spacedBy(Tv.KARTEN_ABSTAND),
                                            // 12 dp über den Rand hinaus, als Innenabstand
                                            // zurück: Die vergrösserte erste Karte wurde
                                            // links abgeschnitten („I Sieben Dreissig …").
                                            // Rechts bis an den Bildrand.
                                            contentPadding = kartenPolster(),
                                            modifier = Modifier.kartenReihe(Tv.RAND).focusRestorer {
                                                if (fokusKarteDa) folgenFokus else FocusRequester.Default
                                            }) {
                                // Fehlende Folgen (nach TMDb) stehen blass an ihrem Platz.
                                val zeilen = StaffelLuecken.folgenMitLuecken(f,
                                    staffeln.firstOrNull { it.id == staffel }?.seasonNo, d?.fehlendeFolgen ?: emptyList())
                                items(zeilen, key = { it.schluessel }) { zeile ->
                                    if (zeile is FolgenZeile.Fehlt) {
                                        val nr = staffeln.firstOrNull { it.id == staffel }?.seasonNo ?: 0
                                        val k = nr to zeile.folge.nr
                                        TvFehlendeFolgeKarte(zeile.folge,
                                            wunsch = folgeGewuenscht[k] ?: zeile.folge.wunsch,
                                            laeuft = k in folgeLaeuft,
                                            meldung = folgeMeldung[k],
                                            onWuenschen = if (d != null && nr > 0) ({ folgeWuenschen(d, nr, zeile.folge) }) else null)
                                        return@items
                                    }
                                    val folge = (zeile as FolgenZeile.Da).folge
                                    if (folge.id == fokusFolge) {
                                        DisposableEffect(Unit) {
                                            fokusKarteDa = true
                                            onDispose { fokusKarteDa = false }
                                        }
                                    }
                                    TvFolgenKarte(client, folge,
                                        modifier = if (folge.id == fokusFolge)
                                            Modifier.focusRequester(folgenFokus)
                                                .onFocusChanged { if (it.isFocused) folgeFokussiert = true }
                                        else Modifier,
                                        onGesehen = {
                                            aendern { c ->
                                                if (folge.finished) c.clearFinished(folge.id) else c.markFinished(folge.id)
                                            }
                                        }) { onPlay(TvAbspielen(folge)) }
                                }
                            }
                        }
                    }
                }
            }

            // Die Besetzung: ein Druck führt zu allem mit dieser Person.
            if (d != null && d.cast.isNotEmpty()) {
                item(key = "bobcine:besetzung") {
                    Column(Modifier.padding(bottom = 30.dp)) {
                        Text(tx(R.string.besetzung), fontSize = 24.sp, fontWeight = FontWeight.SemiBold)
                        Spacer(Modifier.height(12.dp))
                        LazyRow(horizontalArrangement = Arrangement.spacedBy(20.dp),
                                contentPadding = PaddingValues(start = 8.dp, end = Tv.RAND, top = 8.dp, bottom = 6.dp),
                                modifier = Modifier.ueberRand(8.dp, Tv.RAND)) {
                            items(d.cast.distinctBy { it.name }, key = { it.name }) { p ->
                                TvPersonKachel(client, p.name, p.bild, p.rolle) { onPerson(p.name) }
                            }
                        }
                    }
                }
            }

            // Die Filmreihe: vorn „Ganze Reihe", dann ihre Filme; dieser hervorgehoben.
            d?.collection?.let { reihe ->
                item(key = "bobcine:reihe") {
                    Column(Modifier.padding(bottom = 30.dp)) {
                        Text("${reihe.name} · ${reihe.anzahlText}", fontSize = 24.sp, fontWeight = FontWeight.SemiBold)
                        Spacer(Modifier.height(4.dp))
                        LazyRow(horizontalArrangement = Arrangement.spacedBy(Tv.KARTEN_ABSTAND),
                                contentPadding = kartenPolster(), modifier = Modifier.kartenReihe(Tv.RAND)) {
                            item(key = "bobcine:ganze-reihe") {
                                TvKachel(bild = null, titel = tx(R.string.ganze_reihe), zeile = reihe.anzahlText,
                                         symbol = "›") { onReihe(reihe.id) }
                            }
                            items(reihe.items, key = { it.id }) { film ->
                                TvCard(client, film, onFocus = {},
                                       onClick = { if (film.id != item.id) onOpen(film) },
                                       hervorgehoben = film.id == item.id)
                            }
                        }
                    }
                }
            }

            // Ähnliche Titel: gleiche Reihe, geteilte Besetzung, gleiche Genres.
            if (d != null && d.similar.isNotEmpty()) {
                item(key = "bobcine:aehnlich") {
                    TvKartenReihe(client, tx(R.string.aehnliche_titel), d.similar,
                                  onOpen = { if (it.id != item.id) onOpen(it) }, randRechts = Tv.RAND)
                }
            }

            if (d != null && d.sharedRatings.isNotEmpty()) {
                item(key = "bobcine:haushalt") {
                    Column(Modifier.padding(bottom = 30.dp)) {
                        Text(tx(R.string.im_haushalt), fontSize = 24.sp, fontWeight = FontWeight.SemiBold)
                        Spacer(Modifier.height(8.dp))
                        d.sharedRatings.forEach { r -> TvEinstellung(r.name, wert = "★ " + tx(R.string.x_zehntel, r.rating)) }
                    }
                }
            }

            // Die Dateien: Name, Auflösung, Codec, HDR, Grösse — wie im Browser.
            if (d != null && d.files.isNotEmpty()) {
                item(key = "bobcine:dateien") {
                    Column(Modifier.padding(bottom = 30.dp)) {
                        Text(tx(R.string.dateien), fontSize = 24.sp, fontWeight = FontWeight.SemiBold)
                        Spacer(Modifier.height(8.dp))
                        d.files.forEach { f -> TvEinstellung(f.fileName, wert = Titelseite.dateiZeile(f)) }
                    }
                }
            }
        }
    }

    if (zurListe) {
        TvZurListe(client, item.id, onGeaendert = onListeGeaendert) { zurListe = false }
    }

    if (bewerten) {
        TvBewerten(item.myRating, onClose = { bewerten = false }) { wert ->
            bewerten = false
            aendern { c -> c.rate(item.id, wert, shared = Einstellungen.bewertungenTeilen(prefs)) }
        }
    }

    if (entfernen && l != null) {
        TvFrage(
            titel = tx(R.string.x_aus_x_nehmen, item.title, l.name),
            text = tx(R.string.der_titel_bleibt_in_der),
            ja = tx(R.string.herausnehmen),
            onNein = { entfernen = false },
        ) {
            entfernen = false
            scope.launch {
                try {
                    withContext(Dispatchers.IO) { client.removeFromPlaylist(l.id, item.id) }
                    onListeGeaendert()
                    onClose()
                } catch (e: BobcineException) {
                    hinweis = e.message
                }
            }
        }
    }
}

/** Die Technik-Zeile: kleine umrandete Abzeichen; „Direkt abspielbar" grün, „Wird umgewandelt" blau. */
/**
 * Der Herz-Knopf: wie die übrigen Knöpfe, das Herz rot, wenn der Titel zu
 * den Favoriten gehört. Mit Wort daneben — ein Symbol allein ist vom Sofa
 * aus schwer zu deuten.
 */
@Composable
private fun TvHerz(an: Boolean, onClick: () -> Unit) {
    var fokussiert by remember { mutableStateOf(false) }
    val skalierung by animateFloatAsState(if (fokussiert) Tv.FOKUS_KNOPF else 1f, label = "fokus")
    Row(
        Modifier
            .scale(skalierung)
            .onFocusChanged { fokussiert = it.isFocused }
            .clickable(role = Role.Button, onClick = onClick)
            .clip(RoundedCornerShape(28.dp))
            .background(if (fokussiert) Color.White else Color(0x22FFFFFF))
            .padding(horizontal = 24.dp, vertical = 12.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Text(if (an) "♥" else "♡", fontSize = 20.sp,
             color = if (an) Color(0xFFFF453A) else if (fokussiert) Color.Black else Color.White)
        Spacer(Modifier.width(8.dp))
        Text(if (an) tx(R.string.favorit) else tx(R.string.zu_den_favoriten), fontSize = 18.sp, fontWeight = FontWeight.SemiBold,
             color = if (fokussiert) Color.Black else Color.White, maxLines = 1)
    }
}

@Composable
private fun TvTechnikZeile(abzeichen: List<TechAbzeichen>) {
    Row(horizontalArrangement = Arrangement.spacedBy(10.dp)) {
        abzeichen.forEach { a ->
            val (rand, grund, schrift) = when (a.art) {
                "gut" -> Triple(Color.Transparent, Color(0x2930D158), Tv.good)
                "blau" -> Triple(Color.Transparent, Color(0x2E0A84FF), Color(0xFF4AA3FF))
                else -> Triple(Color(0x33FFFFFF), Color.Transparent, Color.White)
            }
            Text((if (a.untertitel) "▭ " else "") + a.text, color = schrift, fontSize = 15.sp,
                 fontWeight = FontWeight.SemiBold, maxLines = 1,
                 modifier = Modifier.clip(RoundedCornerShape(7.dp)).background(grund)
                     .border(1.dp, rand, RoundedCornerShape(7.dp))
                     .padding(horizontal = 10.dp, vertical = 4.dp))
        }
    }
}

/** Eine Folge als breite Karte: Bild mit Balken, Nummer und Name, Haken, Länge und Datum. */
@OptIn(androidx.compose.foundation.ExperimentalFoundationApi::class)
@Composable
private fun TvFolgenKarte(client: ApiClient, folge: Item, modifier: Modifier = Modifier,
                          onGesehen: () -> Unit, onClick: () -> Unit) {
    var fokussiert by remember { mutableStateOf(false) }
    val skalierung by animateFloatAsState(if (fokussiert) 1.06f else 1f, label = "fokus")
    Column(
        modifier
            .width(Tv.FOLGE)
            .scale(skalierung)
            .onFocusChanged { fokussiert = it.isFocused }
            // Lange drücken schaltet „gesehen" um — ein Druck spielt ab.
            .combinedClickable(role = Role.Button, onLongClick = onGesehen,
                               onLongClickLabel = tx(R.string.gesehen_umschalten), onClick = onClick)
    ) {
        Box(
            Modifier.width(Tv.FOLGE).height(Tv.FOLGE * 9f / 16f).clip(RoundedCornerShape(10.dp))
                .background(Color(0xFF16161B)),
        ) {
            client.wideUrl(folge)?.let {
                AsyncImage(model = it, contentDescription = null, contentScale = ContentScale.Crop,
                           modifier = Modifier.fillMaxSize())
            }
            if (folge.progress > 1 && !folge.finished) {
                Box(Modifier.align(Alignment.BottomCenter).fillMaxWidth().height(4.dp)
                        .background(Color(0x73000000))) {
                    Box(Modifier.fillMaxWidth((folge.progress / 100).coerceIn(0.0, 1.0).toFloat())
                            .fillMaxHeight().background(Color.White))
                }
            }
            // Der Fokusrahmen zuletzt, über dem Balken — sonst fehlte er unten.
            if (fokussiert) Box(Modifier.matchParentSize().border(3.dp, Color.White, RoundedCornerShape(10.dp)))
        }
        Spacer(Modifier.height(10.dp))
        Text(listOf(folge.folgenNummer, folge.title).filter { it.isNotEmpty() }.joinToString("  ") + if (folge.finished) "  ✓" else "",
             fontSize = 17.sp, maxLines = 1, overflow = TextOverflow.Ellipsis,
             fontWeight = if (fokussiert) FontWeight.SemiBold else FontWeight.Normal)
        val zeile = Titelseite.folgenZeile(folge)
        if (zeile.isNotEmpty()) Text(zeile, color = Tv.label2, fontSize = 14.sp, maxLines = 1, overflow = TextOverflow.Ellipsis)
        // Der Inhalt erscheint nur mit dem Fokus — sein Platz ist immer
        // da. Sonst wuchs die Leiste beim Hineingehen um drei Zeilen, und
        // alles darunter sprang hinunter und beim Verlassen wieder hoch.
        folge.overview?.takeIf { it.isNotBlank() }?.let {
            Text(it, color = Tv.label2, fontSize = 14.sp, maxLines = 3, minLines = 3,
                 overflow = TextOverflow.Ellipsis, modifier = Modifier.alpha(if (fokussiert) 1f else 0f))
        }
    }
}

/** Bewerten: fünf bis ein Stern, dazu „Löschen", wenn schon bewertet. Nur für mich sichtbar. */
@Composable
private fun TvBewerten(jetzt: Int, onClose: () -> Unit, onWahl: (Int) -> Unit) {
    val anfang = remember { FocusRequester() }
    LaunchedEffect(Unit) {
        kotlinx.coroutines.delay(100)
        runCatching { anfang.requestFocus() }
    }
    TvDialogRahmen(onDismiss = onClose) {
        Text(tx(R.string.deine_bewertung), fontSize = 30.sp, fontWeight = FontWeight.Bold)
        Spacer(Modifier.height(6.dp))
        Text(tx(R.string.nur_fuer_dich_sichtbar_im),
             color = Tv.label2, fontSize = 16.sp)
        Spacer(Modifier.height(16.dp))
        // Von 1 bis 10 wie bei IMDb; der Fokus beginnt bei der eigenen
        // Bewertung (sonst bei 8).
        val start = if (jetzt in 1..10) jetzt else 8
        // Zehn Zeilen sind höher als der Bildschirm: Die Liste rollt mit dem Fokus.
        Column(Modifier.heightIn(max = 400.dp).verticalScroll(rememberScrollState())) {
            (10 downTo 1).forEach { n ->
                TvZeile(text = "★".repeat(n) + "☆".repeat(10 - n) + tx(R.string.x_von_10, n),
                        rechts = if (n == jetzt) "✓" else "",
                        modifier = if (n == start) Modifier.focusRequester(anfang) else Modifier) { onWahl(n) }
            }
            if (jetzt > 0) TvZeile(text = tx(R.string.bewertung_loeschen), farbe = Tv.bad) { onWahl(0) }
        }
    }
}

// ---------------------------------------------------------------- Zur Liste

/**
 * In welchen Listen der Titel liegt, mit Haken; ein Druck legt ihn hinein
 * oder nimmt ihn heraus. Angeboten wird nur, worin diese Person schreiben
 * darf — die eigenen Listen und die gemeinsamen.
 */
@Composable
internal fun TvZurListe(
    client: ApiClient,
    itemId: String,
    onGeaendert: () -> Unit,
    onClose: () -> Unit,
) {
    var listen by remember(itemId) { mutableStateOf<List<Liste>?>(null) }
    var fehler by remember { mutableStateOf<String?>(null) }
    var reload by remember { mutableStateOf(0) }
    var neu by remember { mutableStateOf(false) }
    val scope = rememberCoroutineScope()
    val anfang = remember { FocusRequester() }

    LaunchedEffect(itemId, reload) {
        try {
            listen = withContext(Dispatchers.IO) { client.playlists(itemId) }.filter { it.darfAendern }
            fehler = null
        } catch (e: BobcineException) {
            fehler = e.message
            listen = emptyList()
        }
    }

    fun umschalten(l: Liste) {
        // Gleich umschalten, damit der Haken nicht auf den Server wartet.
        listen = listen?.map { if (it.id == l.id) it.copy(enthaelt = !l.enthaelt) else it }
        scope.launch {
            try {
                withContext(Dispatchers.IO) {
                    if (l.enthaelt) client.removeFromPlaylist(l.id, itemId)
                    else client.addToPlaylist(l.id, itemId)
                }
                onGeaendert()
            } catch (e: BobcineException) {
                fehler = e.message
            }
            reload++
        }
    }

    if (neu) {
        TvNameDialog(tx(R.string.neue_liste), "", tx(R.string.anlegen), onDismiss = { neu = false }) { name ->
            neu = false
            scope.launch {
                try {
                    withContext(Dispatchers.IO) {
                        val angelegt = client.createPlaylist(name)
                        client.addToPlaylist(angelegt.id, itemId)
                    }
                    onGeaendert()
                } catch (e: BobcineException) {
                    fehler = e.message
                }
                reload++
            }
        }
        return
    }

    val alle = listen
    LaunchedEffect(alle != null) {
        if (alle != null) {
            kotlinx.coroutines.delay(100)
            runCatching { anfang.requestFocus() }
        }
    }

    TvDialogRahmen(onDismiss = onClose) {
        Text(tx(R.string.zur_liste), fontSize = 30.sp, fontWeight = FontWeight.Bold)
        Spacer(Modifier.height(6.dp))
        Text(tx(R.string.ein_druck_legt_den_titel),
             color = Tv.label2, fontSize = 16.sp)
        Spacer(Modifier.height(20.dp))
        if (alle == null) {
            Box(Modifier.fillMaxWidth().height(80.dp), Alignment.Center) {
                CircularProgressIndicator(color = Tv.label2)
            }
        } else {
            Column(Modifier.heightIn(max = 420.dp).verticalScroll(rememberScrollState())) {
                alle.forEachIndexed { i, l ->
                    TvZeile(
                        text = l.name,
                        nebenzeile = if (l.meine) null else tx(R.string.von_x, l.von.name),
                        rechts = if (l.enthaelt) "✓" else "",
                        modifier = if (i == 0) Modifier.focusRequester(anfang) else Modifier,
                    ) { umschalten(l) }
                }
                TvZeile(text = tx(R.string.neue_liste_2), farbe = Tv.accent,
                        modifier = if (alle.isEmpty()) Modifier.focusRequester(anfang) else Modifier) {
                    neu = true
                }
            }
        }
        fehler?.let {
            Spacer(Modifier.height(10.dp))
            Text(it, color = Tv.bad, fontSize = 16.sp)
        }
        Spacer(Modifier.height(22.dp))
        Row(horizontalArrangement = Arrangement.End, modifier = Modifier.fillMaxWidth()) {
            TvButton(tx(R.string.fertig)) { onClose() }
        }
    }
}

// ---------------------------------------------------------------- Bausteine

/**
 * Ein Dialog, der die Fernbedienung für sich hat. Ein eigenes Fenster
 * statt einer Schicht über der Seite: sonst wandert der Fokus mit den
 * Pfeiltasten hinter den Dialog, und „Zurück" schliesst die falsche Seite.
 */
@Composable
internal fun TvDialogRahmen(onDismiss: () -> Unit, content: @Composable ColumnScope.() -> Unit) {
    Dialog(onDismissRequest = onDismiss,
           properties = DialogProperties(usePlatformDefaultWidth = false)) {
        Column(
            Modifier
                .width(680.dp)
                .clip(RoundedCornerShape(22.dp))
                .background(Color(0xFF16161B))
                .padding(32.dp),
            content = content)
    }
}

/** Nach einem Namen fragen — für eine neue Liste und fürs Umbenennen. */
@Composable
internal fun TvNameDialog(
    titel: String,
    vorher: String,
    knopf: String,
    onDismiss: () -> Unit,
    onConfirm: (String) -> Unit,
) {
    var name by remember { mutableStateOf(vorher) }
    val feld = remember { FocusRequester() }
    LaunchedEffect(Unit) {
        kotlinx.coroutines.delay(100)
        runCatching { feld.requestFocus() }
    }

    TvDialogRahmen(onDismiss = onDismiss) {
        Text(titel, fontSize = 30.sp, fontWeight = FontWeight.Bold)
        Spacer(Modifier.height(20.dp))
        OutlinedTextField(
            value = name,
            onValueChange = { name = it },
            singleLine = true,
            placeholder = { Text(tx(R.string.name)) },
            textStyle = androidx.compose.ui.text.TextStyle(fontSize = 22.sp),
            modifier = Modifier.fillMaxWidth().focusRequester(feld))
        Spacer(Modifier.height(24.dp))
        Row(horizontalArrangement = Arrangement.spacedBy(18.dp)) {
            if (name.isNotBlank()) TvButton(knopf) { onConfirm(name.trim()) }
            TvButton(tx(R.string.abbrechen)) { onDismiss() }
        }
    }
}

/** Eine Frage mit zwei Antworten; der Fokus steht auf „Nein". */
@Composable
internal fun TvFrage(
    titel: String,
    text: String,
    ja: String,
    onNein: () -> Unit,
    onJa: () -> Unit,
) {
    val nein = remember { FocusRequester() }
    LaunchedEffect(Unit) {
        kotlinx.coroutines.delay(100)
        runCatching { nein.requestFocus() }
    }
    TvDialogRahmen(onDismiss = onNein) {
        Text(titel, fontSize = 28.sp, fontWeight = FontWeight.Bold,
             maxLines = 3, overflow = TextOverflow.Ellipsis)
        Spacer(Modifier.height(10.dp))
        Text(text, color = Tv.label2, fontSize = 17.sp)
        Spacer(Modifier.height(24.dp))
        Row(horizontalArrangement = Arrangement.spacedBy(18.dp)) {
            TvButton(tx(R.string.abbrechen), modifier = Modifier.focusRequester(nein)) { onNein() }
            TvButton(ja) { onJa() }
        }
    }
}

/**
 * Der Fokus einer Zeile, deren Schrift ihre Farbe behält (Dialoge, Wünsche,
 * Vorschläge): helle Fläche und ein weisser Rahmen. Die Fläche allein — ein
 * Fünftel Weiss auf fast Schwarz — war vom Sofa aus kaum zu sehen.
 */
internal fun Modifier.zeilenFokus(fokussiert: Boolean, ecke: Dp = 14.dp): Modifier =
    clip(RoundedCornerShape(ecke))
        .background(if (fokussiert) Color(0x33FFFFFF) else Color.Transparent)
        .border(2.dp, if (fokussiert) Color.White else Color.Transparent, RoundedCornerShape(ecke))

/** Eine Zeile in einem Dialog: Text links, ein Haken rechts, fokussierbar. */
@Composable
internal fun TvZeile(
    text: String,
    modifier: Modifier = Modifier,
    nebenzeile: String? = null,
    rechts: String = "",
    farbe: Color = Color.White,
    onClick: () -> Unit,
) {
    var fokussiert by remember { mutableStateOf(false) }
    Row(
        modifier
            .fillMaxWidth()
            .onFocusChanged { fokussiert = it.isFocused }
            .clickable(role = Role.Button, onClick = onClick)
            .zeilenFokus(fokussiert, 12.dp)
            .padding(horizontal = 16.dp, vertical = 14.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Column(Modifier.weight(1f)) {
            Text(text, fontSize = 20.sp, color = farbe, maxLines = 1, overflow = TextOverflow.Ellipsis)
            nebenzeile?.let { Text(it, fontSize = 14.sp, color = Tv.label3) }
        }
        if (rechts.isNotEmpty()) Text(rechts, fontSize = 22.sp, color = Color(0xFF30D158))
    }
}
