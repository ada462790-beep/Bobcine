// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package org.bobcine.app

import org.bobcine.texte.Sprachwahl
import android.content.Intent
import android.net.Uri
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.PickVisualMediaRequest
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.LazyRow
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.foundation.lazy.items
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.ArrowBack
import androidx.compose.material.icons.filled.Check
import androidx.compose.material.icons.filled.Favorite
import androidx.compose.material.icons.filled.Bookmark
import androidx.compose.material.icons.outlined.BookmarkBorder
import androidx.compose.material.icons.filled.PlaylistAdd
import androidx.compose.material.icons.outlined.FavoriteBorder
import androidx.compose.material.icons.filled.CheckCircle
import androidx.compose.material.icons.filled.DownloadForOffline
import androidx.compose.material.icons.filled.FileDownloadOff
import androidx.compose.material.icons.filled.PlayArrow
import androidx.compose.material.icons.filled.Star
import androidx.compose.material.icons.filled.Tv
import androidx.compose.material.icons.outlined.FileDownload
import androidx.compose.material.icons.outlined.StarBorder
import androidx.compose.material.icons.outlined.CheckCircle as CheckCircleOutlined
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.layout.ContentScale
import androidx.compose.foundation.selection.toggleable
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import coil.compose.AsyncImage
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import org.bobcine.core.*

// ---------------------------------------------------------------- Titelseite

/**
 * Die Titelseite — alles, was der Browser dort hat: Kopfbild, Titel und
 * Originaltitel, die Zeile mit Jahr, Freigabe, Länge, Genres und IMDb, die
 * Technik-Zeile, Abspielen (bei einer Serie die erste offene Folge),
 * „Von vorn", Merken, Zur Liste, Gesehen, die eigene Bewertung, Staffeln
 * mit ihren Folgen, Besetzung, die Filmreihe, ähnliche Titel, die
 * geteilten Bewertungen im Haushalt und die Dateien.
 */
@OptIn(ExperimentalMaterial3Api::class, ExperimentalLayoutApi::class)
@Composable
fun DetailScreen(
    model: BobcineViewModel,
    itemId: String,
    onBack: () -> Unit,
    onPlay: (Abspielen) -> Unit,
    onOpen: (Item) -> Unit = {},
    // Ein Tipp auf jemanden aus der Besetzung: alles mit dieser Person.
    onPerson: (String) -> Unit = {},
    // Ein Tipp auf den Namen der Filmreihe: die ganze Reihe.
    onReihe: (String) -> Unit = {},
    // „Heruntergeladen" führt zur Liste der Downloads.
    onDownloads: () -> Unit = {},
    // Bei einer Folge: der Name der Serie darüber führt zur Serie (mit
    // der Staffel dieser Folge).
    onSerie: (Item) -> Unit = {},
    // Eine Serie, von einer Folge aus geöffnet: diese Staffel offen, die Folge im Bild.
    startStaffel: String? = null,
    startFolge: String? = null,
) {
    var zurListe by remember(itemId) { mutableStateOf(false) }
    var detail by remember(itemId) { mutableStateOf<ItemDetail?>(null) }
    // Die Staffeln in der Reihenfolge zum Schauen (Specials ans Ende) und
    // die Folgen der gewählten — die erste Staffel gleich mit, damit die
    // Seite nicht mit einer leeren Liste aufgeht.
    var staffel by remember(itemId) { mutableStateOf<String?>(null) }
    var episodes by remember(itemId) { mutableStateOf<List<Item>?>(null) }
    // Bei einer Serie die Folge, an der man ist — der Hauptknopf nennt sie.
    var weiter by remember(itemId) { mutableStateOf<Item?>(null) }
    var loading by remember(itemId) { mutableStateOf(true) }
    var sucht by remember(itemId) { mutableStateOf(false) }
    var hinweis by remember(itemId) { mutableStateOf<String?>(null) }
    val error by model.error.collectAsStateWithLifecycle()
    var reload by remember { mutableStateOf(0) }
    val scope = rememberCoroutineScope()

    LaunchedEffect(itemId, reload) {
        detail = model.fetch { it.item(itemId) }
        loading = false
        val d = detail ?: return@LaunchedEffect
        if (d.item.kind == "series") weiter = withContext(Dispatchers.IO) { oderNull { model.client.weiterInSerie(itemId) } }
        if (staffel == null && d.seasons.isNotEmpty()) {
            // Welche Staffel offen ist — wie im Browser: die zuletzt gewählte
            // (von einer Folge aus geöffnet, eine Staffel gedrückt, zurück aus
            // dem Player), sonst die der nächsten Folge, sonst die erste.
            // Nicht immer Staffel 1, wenn man längst in Staffel 4 ist.
            val gemerkt = model.client.gemerkteStaffel(itemId) ?: startStaffel
            // Eine fehlende Staffel (zuletzt gewählt) bleibt gewählt — wie im Browser.
            if (staffel == null && StaffelLuecken.istFehlend(gemerkt) && StaffelLuecken.fehltZu(d, gemerkt) != null)
                staffel = gemerkt
            if (staffel == null) staffel = AmStueck.startStaffel(d.seasons, weiter?.parentId, gemerkt)?.id
        }
    }
    LaunchedEffect(staffel, reload) {
        val st = staffel ?: return@LaunchedEffect
        // Eine fehlende Staffel hat beim Server keine Folgen: nur ihre Info.
        if (StaffelLuecken.istFehlend(st)) { episodes = emptyList(); return@LaunchedEffect }
        episodes = AmStueck.folgenOrdnen(model.fetch { it.children(st) } ?: emptyList())
    }

    // Fehlende Staffeln wünschen (StaffelLuecken.kt): was gerade geschickt
    // wird, was gewünscht ist (sofort „Gewünscht"), und die Rückmeldung.
    var staffelLaeuft by remember(itemId) { mutableStateOf(setOf<Int>()) }
    var staffelGewuenscht by remember(itemId) { mutableStateOf(mapOf<Int, WunschStand>()) }
    var staffelMeldung by remember(itemId) { mutableStateOf(mapOf<Int, String>()) }
    // Dasselbe für fehlende Folgen (Staffel → Folge) und „Fehlende Folgen wünschen".
    var folgeLaeuft by remember(itemId) { mutableStateOf(setOf<Pair<Int, Int>>()) }
    var folgeGewuenscht by remember(itemId) { mutableStateOf(mapOf<Pair<Int, Int>, WunschStand>()) }
    var folgeMeldung by remember(itemId) { mutableStateOf(mapOf<Pair<Int, Int>, String>()) }
    var fehlendeLaeuft by remember(itemId) { mutableStateOf(false) }
    var fehlendeMeldung by remember(itemId) { mutableStateOf<String?>(null) }

    // Herunterladen: der Knopf, das Symbol je Folge und die ganze Staffel.
    val dl = rememberDownloads(model)

    val d = detail
    if (d == null) {
        Column(Modifier.fillMaxSize().windowInsetsPadding(WindowInsets.safeDrawing.fest())
                   .padding(horizontal = 2.dp, vertical = SEITE_OBEN)) {
            IconButton(onClick = onBack) { Icon(Icons.Filled.ArrowBack, tx(R.string.zurueck), tint = Color.White) }
            StateOverlay(loading, error, onRetry = { reload++ })
        }
        return
    }
    val item = d.item
    val staffeln = AmStueck.staffelnOrdnen(d.seasons)
    // Darf dieses Profil? Beim Film gefragt für ihn selbst, bei der Serie
    // für die erste gezeigte Folge — die Antwort gilt für alle.
    val ladbar = if (item.kind == "series") episodes?.firstOrNull()?.id else item.id.takeIf { d.playable != null }
    LaunchedEffect(ladbar) { ladbar?.let { dl.pruefen(it) } }
    dl.Dialoge()
    // Die Leiste mit den fehlenden Staffeln dazwischen (ausgegraut).
    val eintraege = StaffelLuecken.eintraege(d.seasons, d.fehlendeStaffeln)

    fun staffelWuenschen(f: FehlendeStaffel) {
        if (f.staffel in staffelLaeuft) return
        staffelLaeuft = staffelLaeuft + f.staffel
        staffelMeldung = staffelMeldung - f.staffel
        scope.launch {
            try {
                val a = withContext(Dispatchers.IO) { model.client.staffelWuenschen(d, f.staffel) }
                a.wunsch?.let { w ->
                    staffelGewuenscht = staffelGewuenscht + (f.staffel to WunschStand.aus(w))
                    staffelMeldung = staffelMeldung + (f.staffel to w.rueckmeldung)
                }
                a.schonDa?.let { staffelMeldung = staffelMeldung + (f.staffel to it.satz); reload++ }
            } catch (e: BobcineException.SignedOut) {
                model.fetch<Unit> { throw e }
            } catch (e: BobcineException) {
                staffelMeldung = staffelMeldung + (f.staffel to (e.message ?: Texte.t(Tx.FEHLER_ALLGEMEIN)))
            } finally {
                staffelLaeuft = staffelLaeuft - f.staffel
            }
        }
    }
    fun folgeWuenschen(staffelNr: Int, f: FehlendeFolge) {
        val k = staffelNr to f.nr
        if (k in folgeLaeuft) return
        folgeLaeuft = folgeLaeuft + k
        folgeMeldung = folgeMeldung - k
        scope.launch {
            try {
                val a = withContext(Dispatchers.IO) { model.client.folgeWuenschen(d, staffelNr, f.nr) }
                a.wunsch?.let { w ->
                    folgeGewuenscht = folgeGewuenscht + (k to WunschStand.aus(w))
                    folgeMeldung = folgeMeldung + (k to w.rueckmeldung)
                }
                a.schonDa?.let { folgeMeldung = folgeMeldung + (k to it.satz); reload++ }
            } catch (e: BobcineException.SignedOut) {
                model.fetch<Unit> { throw e }
            } catch (e: BobcineException) {
                folgeMeldung = folgeMeldung + (k to (e.message ?: Texte.t(Tx.FEHLER_ALLGEMEIN)))
            } finally {
                folgeLaeuft = folgeLaeuft - k
            }
        }
    }

    /** Alle fehlenden, gesendeten Staffeln und Folgen auf einmal wünschen — danach neu laden. */
    fun fehlendeWuenschen() {
        if (fehlendeLaeuft) return
        fehlendeLaeuft = true
        fehlendeMeldung = null
        scope.launch {
            try {
                val n = withContext(Dispatchers.IO) { model.client.fehlendeWuenschen(item.id) }
                fehlendeMeldung = n.satz
                folgeGewuenscht = emptyMap()
                staffelGewuenscht = emptyMap()
                reload++
            } catch (e: BobcineException.SignedOut) {
                model.fetch<Unit> { throw e }
            } catch (e: BobcineException) {
                fehlendeMeldung = e.message ?: Texte.t(Tx.FEHLER_ALLGEMEIN)
            } finally {
                fehlendeLaeuft = false
            }
        }
    }

    // Mehrere Fassungen desselben Films (MKV in 1080p, AVI in 400p):
    // „Ansehen" fragt dann zuerst nach der Qualität. Teile
    // eines Films (a/b/c) sind keine Fassungen; die laufen nacheinander.
    val fassungen = Fassungen.liste(d.files)

    /** Bei einer Serie: die erste Folge, die noch offen ist — wie im Browser. */
    fun serieAbspielen() {
        if (sucht) return
        sucht = true
        hinweis = null
        scope.launch {
            var beantwortet = false
            val n = model.fetch { c ->
                Abspielfolge(c).naechstesInListe(listOf(item), 0).also { beantwortet = true }
            }
            sucht = false
            if (n != null) onPlay(Abspielen(n.titel))
            else if (beantwortet) hinweis = tx(R.string.in_dieser_serie_liegt_noch)
        }
    }

    fun bewerten(wert: Int) {
        model.send(onDone = { reload++ }) {
            it.rate(item.id, wert, shared = Einstellungen.bewertungenTeilen(model.me?.prefs ?: emptyMap()))
        }
    }

    // Von einer Folge aus geöffnet: einmal zu ihr scrollen, sobald die
    // Folgen ihrer Staffel da sind. Vor den Folgen stehen Kopfbild, Text,
    // die Staffeln und (wenn es die Folgen gibt) „Staffel als gesehen".
    val liste = rememberLazyListState()
    var zurFolge by remember(itemId) { mutableStateOf(startFolge) }
    LaunchedEffect(episodes) {
        val ziel = zurFolge ?: return@LaunchedEffect
        val folgen = episodes ?: return@LaunchedEffect
        if (staffel != startStaffel) { zurFolge = null; return@LaunchedEffect }
        val i = folgen.indexOfFirst { it.id == ziel }
        zurFolge = null
        if (i < 0) return@LaunchedEffect
        // Eine Zeile davor, damit die Staffeln noch zu sehen sind.
        liste.scrollToItem(3 + i)
    }

    // Das Kopfbild reicht bis unter die Statusleiste; seitlich (quer: Navigation
    // und Kamera-Aussparung) und unten hält die Liste Abstand, damit die
    // letzte Folge nicht hinter der Gestenleiste liegt.
    val seitlich = WindowInsets.systemBars.union(WindowInsets.displayCutout).fest().let {
        if (LocalNebenLeiste.current) it.only(WindowInsetsSides.Vertical + WindowInsetsSides.End) else it
    }
    val raender = seitlich.only(WindowInsetsSides.Horizontal + WindowInsetsSides.Bottom).asPaddingValues()
    LazyColumn(state = liste, contentPadding = raender) {
        item {
            // Die Höhe des Kopfbilds: am Telefon hochkant wie bisher 230 dp,
            // auf dem Tablet 16:9 zur Breite — aber quer nie mehr als knapp
            // die Hälfte des Bildschirms, sonst sah man am Telefon quer
            // ausser dem Bild nichts.
            val bildschirm = fensterHoehe()
            // Das Bild auch hinter der Aussparung: von Rand zu Rand. Der
            // Zurück-Knopf hält den Abstand.
            BoxWithConstraints(Modifier.randlos(raender)) {
                val hoehe = maxOf(230.dp, maxWidth * 9f / 16f).coerceAtMost(bildschirm * 0.45f).coerceAtLeast(150.dp)
                Artwork(
                    model.client.wideUrl(item),
                    item.title,
                    Modifier.fillMaxWidth().height(hoehe),
                    corner = 0.dp)
                Box(Modifier.matchParentSize().background(Brush.verticalGradient(
                    listOf(Color(0x66050507), Color.Transparent, Bobcine.background))))
                // Der Pfeil an derselben Stelle wie auf jeder Unterseite
                // ([SeitenKopf]): 4 dp unter der Statusleiste, die Spitze
                // über dem Anfang von Titel und Text.
                val seite = Modifier.windowInsetsPadding(seitlich.only(WindowInsetsSides.Top + WindowInsetsSides.Horizontal))
                    .padding(horizontal = 2.dp, vertical = SEITE_OBEN)
                // Beim Scrollen verblasst er, bevor er unter die Uhr rutscht.
                val weg = with(androidx.compose.ui.platform.LocalDensity.current) { 36.dp.toPx() }
                IconButton(onClick = onBack, modifier = seite.graphicsLayer {
                    alpha = if (liste.firstVisibleItemIndex > 0) 0f
                            else (1f - liste.firstVisibleItemScrollOffset / weg).coerceIn(0f, 1f)
                }) {
                    Icon(Icons.Filled.ArrowBack, tx(R.string.zurueck), tint = Color.White)
                }
                // Auf einen Chromecast schicken — oben rechts, wie in den
                // anderen Streaming-Apps; nur, wenn einer da ist.
                if (d.playable != null) {
                    CastKnopf(model, Modifier.align(Alignment.TopEnd).then(seite))
                }
            }
        }

        item {
            // Auf dem Tablet nicht über die ganze Breite: Zeilen von 1200 dp liest niemand gern.
            Column(Modifier.widthIn(max = 1100.dp).padding(16.dp)) {
                // Eine Folge sagt, zu welcher Serie sie gehört — ein Tipp darauf
                // führt zur Serie mit allen Staffeln.
                if (item.kind == "episode") {
                    val serie = d.seriesId ?: item.seriesId
                    item.seriesTitle?.let { name ->
                        Text(name + if (serie != null) "  ›" else "", color = Bobcine.label2, fontSize = 15.sp,
                             fontWeight = FontWeight.SemiBold,
                             modifier = if (serie != null) Modifier.clickableRow {
                                 onSerie(item.copy(seriesId = serie))
                             } else Modifier)
                    }
                    Titelseite.folgenKennung(item).takeIf { it.isNotBlank() }?.let {
                        Text(it, color = Bobcine.label2, fontSize = 13.sp)
                    }
                }
                val gross = if (istTablet()) 38.sp else 26.sp
                Text(item.title, fontSize = gross, lineHeight = gross * 1.2f, fontWeight = FontWeight.Bold,
                     modifier = Modifier.semantics { heading() })
                item.originalTitle?.takeIf { it != item.title && it.isNotBlank() }?.let {
                    Text(it, color = Bobcine.label2, fontSize = 14.sp)
                }
                // Die Wertungen gut sichtbar in einer eigenen Reihe, darunter
                // die ruhige Eckdatenzeile — wie im Browser.
                val wertungen = d.wertungen
                if (wertungen.isNotEmpty()) {
                    Spacer(Modifier.height(10.dp))
                    WertungenZeile(wertungen)
                }
                Spacer(Modifier.height(8.dp))
                Text(Titelseite.eckdaten(item, mitAlter = false), color = Bobcine.label2, fontSize = 14.sp)
                // „Teil 2 von 5 · Reihe" bei einem Film aus einer Filmreihe —
                // der Name führt zur Reihe.
                d.reiheTeil?.let { teil ->
                    val reihe = d.collection
                    Text(listOfNotNull(teil.text, reihe?.name).joinToString(" · "),
                         color = Bobcine.label2, fontSize = 14.sp,
                         modifier = Modifier.padding(top = 2.dp)
                             .then(if (reihe != null) Modifier.clickableRow { onReihe(reihe.id) } else Modifier))
                }
                // Freigabe, Auflösung, HDR, Ton, Sprachen, Untertitel — ausgeschrieben
                // wie im Browser und auf dem iPhone.
                val technik = Technik.abzeichen(item, d.playable, null, d.files, ausgeschrieben = true)
                if (technik.isNotEmpty()) {
                    Spacer(Modifier.height(12.dp))
                    TechnikZeile(technik)
                }

                Spacer(Modifier.height(16.dp))
                // Oben die Hauptaktion, breit (daneben „Von vorn", wenn es
                // einen Stand gibt), darunter eine Reihe Symbole mit kurzem
                // Wort — wie in den grossen Streaming-Apps. Früher standen
                // hier bis zu sechs runde Knöpfe, die über drei Zeilen
                // umbrachen und die Hauptaktion verwässerten.
                val breit = Modifier.widthIn(max = 460.dp)
                if (d.playable != null) {
                    // Mehrere Fassungen: „Ansehen" startet die Standard-
                    // Fassung; eine andere wählt man im Player unter
                    // „Qualität" — wie im Browser.
                    // „· 2 Sprachen" (deutsche und englische Datei), „· 2 Qualitäten"
                    // oder „· 2 Fassungen" — je nachdem, worin sie sich unterscheiden.
                    val mehr = Fassungen.hinweis(fassungen)?.let { " · $it" } ?: ""
                    Row(breit.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(10.dp),
                        verticalAlignment = Alignment.CenterVertically) {
                        PrimaryButton(Titelseite.abspielText(item) + mehr, modifier = Modifier.weight(1f), spielt = true) {
                            onPlay(Abspielen(item))
                        }
                        if (Titelseite.hatStand(item)) {
                            QuietButton(tx(R.string.von_vorn)) { onPlay(Abspielen(item, ab = 0.0)) }
                        }
                    }
                }
                if (item.kind == "series" && staffeln.isNotEmpty()) {
                    PrimaryButton(serienKnopf(item, weiter, episodes ?: emptyList()),
                                  enabled = !sucht, modifier = breit.fillMaxWidth(), spielt = true) { serieAbspielen() }
                }
                Spacer(Modifier.height(10.dp))
                // Gleich breite Ziele über die ganze Breite (auf dem Tablet
                // wie die Hauptaktion begrenzt) — kein seitliches Scrollen,
                // das den letzten Eintrag am Rand abschnitt.
                Row(breit.fillMaxWidth()) {
                    val zelle = Modifier.weight(1f)
                    // Das Wort sagt, was ein Tipp tut — und danach, dass es getan ist
                    // („Merken" → „Gemerkt"), wie im Browser und auf dem iPhone.
                    AktionsKnopf(if (item.onList) Icons.Filled.Bookmark else Icons.Outlined.BookmarkBorder,
                                 tx(if (item.onList) R.string.gemerkt_kurz else R.string.merken_kurz),
                                 beschreibung = if (item.onList) tx(R.string.aus_der_merkliste) else tx(R.string.merken),
                                 aktiv = item.onList, modifier = zelle) {
                        model.send(onDone = { reload++ }) {
                            if (item.onList) it.removeFromWatchlist(item.id)
                            else it.addToWatchlist(item.id)
                        }
                    }
                    // Das Herz gibt es für Filme und Serien — so führt der
                    // Browser die Favoriten, getrennt nach beiden. Die
                    // Merkliste ist „will ich noch sehen", das Herz „mag ich".
                    if (item.kind == "movie" || item.kind == "series") {
                        AktionsKnopf(if (item.favorite) Icons.Filled.Favorite else Icons.Outlined.FavoriteBorder,
                                     tx(R.string.favorit),
                                     beschreibung = if (item.favorite) tx(R.string.favorit) else tx(R.string.zu_favoriten),
                                     aktiv = item.favorite,
                                     farbe = Color(0xFFFF453A).takeIf { item.favorite },
                                     modifier = zelle) {
                            model.send(onDone = { reload++ }) {
                                if (item.favorite) it.removeFavorite(item.id)
                                else it.addFavorite(item.id)
                            }
                        }
                    }
                    // Bei einer Serie heisst das: alle Folgen (der Server
                    // markiert sie); die Staffel geht weiter unten einzeln.
                    AktionsKnopf(Icons.Filled.Check,
                                 tx(R.string.gesehen),
                                 beschreibung = when {
                                     item.finished && item.kind == "series" -> tx(R.string.serie_nicht_mehr_als_gesehen)
                                     item.kind == "series" -> tx(R.string.ganze_serie_als_gesehen)
                                     item.finished -> tx(R.string.nicht_mehr_als_gesehen)
                                     else -> tx(R.string.als_gesehen_markieren)
                                 },
                                 aktiv = item.finished, modifier = zelle) {
                        model.send(onDone = { reload++ }) {
                            if (item.finished) it.clearFinished(item.id) else it.markFinished(item.id)
                        }
                    }
                    // In eine Liste kommen nur Filme und Serien — so will es
                    // der Server, und so ist es auch gemeint.
                    if (item.kind == "movie" || item.kind == "series") {
                        AktionsKnopf(Icons.Filled.PlaylistAdd, tx(R.string.zur_liste_kurz),
                                     beschreibung = tx(R.string.zur_liste), modifier = zelle) { zurListe = true }
                    }
                    // Herunterladen für unterwegs — nur Filme und Folgen.
                    if (d.playable != null && (item.kind == "movie" || item.kind == "episode")) {
                        DownloadKnopf(model, dl, item, zelle, onDownloads)
                    }
                }
                if (item.kind == "movie" || item.kind == "episode") DownloadHinweis(dl, item)
                (hinweis ?: Titelseite.nichtAbspielbar(d))?.let {
                    Spacer(Modifier.height(8.dp))
                    Text(it, color = Bobcine.label2, fontSize = 13.sp)
                }

                item.overview?.takeIf { it.isNotBlank() }?.let {
                    Spacer(Modifier.height(18.dp))
                    Text(it, color = Bobcine.label, fontSize = 15.sp, lineHeight = 22.sp)
                    // Von DeepL oder LibreTranslate übersetzt: leise darunter.
                    if (d.beschreibungMaschinell) {
                        Text(tx(R.string.ut_maschinell), color = Bobcine.label3, fontSize = 12.sp,
                             modifier = Modifier.padding(top = 4.dp))
                    }
                }
            }
        }

        // Staffeln als Reiter, darunter die Folgen der gewählten: Bild,
        // Nummer und Name, Länge, Datum, kurze Beschreibung — was gesehen
        // ist, trägt den Haken.
        if (eintraege.isNotEmpty()) {
            item {
                // Viele Staffeln (ab sieben): nur die Zahlen unter der
                // Überschrift „Staffeln", „Specials" bleibt ausgeschrieben —
                // wie im Browser. Die gewählte rückt ins Sichtfeld. Fehlende
                // Staffeln stehen ausgegraut dazwischen.
                val kompakt = StaffelLuecken.kompakt(eintraege)
                val leiste = rememberLazyListState()
                LaunchedEffect(staffel, eintraege.size) {
                    val i = eintraege.indexOfFirst { it.id == staffel }
                    if (i >= 0) leiste.animateScrollToItem(maxOf(0, i - 1))
                }
                if (kompakt) {
                    Text(Texte.t(Tx.STAFFELN), fontSize = 18.sp, fontWeight = FontWeight.SemiBold,
                         modifier = Modifier.padding(start = 16.dp, top = 10.dp).semantics { heading() })
                }
                LazyRow(state = leiste, contentPadding = PaddingValues(horizontal = 16.dp),
                        horizontalArrangement = Arrangement.spacedBy(8.dp),
                        modifier = Modifier.padding(top = 6.dp, bottom = 8.dp)) {
                    items(eintraege, key = { it.id }) { st ->
                        val fehlt = st.fehlt != null
                        FilterChip(
                            selected = staffel == st.id,
                            onClick = {
                                model.client.staffelMerken(item.id, st.id)
                                if (staffel != st.id) { staffel = st.id; episodes = null }
                            },
                            label = { Text(st.knopf(kompakt), maxLines = 1) },
                            modifier = Modifier.semantics { contentDescription = st.beschreibung },
                            // Mit Rand wie jede andere Knopfreihe der App (Genres,
                            // Sortierung): Ohne ihn stand „Staffel 1" scheinbar
                            // eingerückt in der Luft. Fehlende Staffeln blasser.
                            border = if (fehlt) FilterChipDefaults.filterChipBorder(
                                enabled = true, selected = staffel == st.id,
                                borderColor = Bobcine.label3.copy(alpha = 0.35f),
                                selectedBorderColor = Bobcine.label3.copy(alpha = 0.5f))
                            else FilterChipDefaults.filterChipBorder(enabled = true, selected = staffel == st.id),
                            colors = FilterChipDefaults.filterChipColors(
                                labelColor = if (fehlt) Bobcine.label3 else Bobcine.label2,
                                selectedContainerColor = Bobcine.fill,
                                selectedLabelColor = if (fehlt) Bobcine.label2 else Bobcine.label))
                    }
                }
            }
            val folgen = episodes
            // Die gewählte Staffel auf einmal als gesehen markieren — oder,
            // wenn schon alles gesehen ist, wieder zurücknehmen.
            val gewaehlteStaffel = staffeln.firstOrNull { it.id == staffel }
            // Die Specials sind Staffel 0 (der Server lässt die 0 weg) — auch sie
            // lassen sich auf einmal als gesehen markieren.
            val staffelNr = gewaehlteStaffel?.let { if (AmStueck.istSpecials(it)) 0 else it.seasonNo }
                ?: folgen?.firstOrNull()?.seasonNo
            if (!folgen.isNullOrEmpty() && staffelNr != null) {
                val alleGesehen = folgen.all { it.finished }
                item {
                    Column(Modifier.padding(horizontal = 16.dp).padding(bottom = 4.dp)) {
                        FlowRow(horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                            StaffelKnopf(if (alleGesehen) Icons.Filled.CheckCircle else Icons.Outlined.CheckCircleOutlined,
                                if (alleGesehen) tx(R.string.staffel_nicht_mehr_als_gesehen) else tx(R.string.staffel_als_gesehen_markieren)) {
                                model.send(onDone = { reload++ }) {
                                    if (alleGesehen) it.clearFinished(item.id, staffel = staffelNr)
                                    else it.markFinished(item.id, staffel = staffelNr)
                                }
                            }
                            val fehlt = folgen.count { f -> dl.stand(f.id).let { it == null || it.zustand == Heruntergeladen.FEHLER } }
                            val erlaubnis = benachrichtigungErlauben()
                            StaffelKnopf(if (dl.hindernis != null) Icons.Filled.FileDownloadOff
                                         else if (fehlt == 0) Icons.Filled.DownloadForOffline else Icons.Outlined.FileDownload,
                                if (fehlt == 0) tx(R.string.staffel_geladen) else tx(R.string.staffel_herunterladen),
                                enabled = dl.hindernis == null || fehlt == 0,
                                laeuft = dl.fragt.isNotEmpty()) {
                                if (fehlt == 0) onDownloads() else { erlaubnis(); dl.starten(folgen) }
                            }
                        }
                        (dl.meldung ?: dl.hindernis)?.let {
                            Text(it, color = if (dl.meldung != null) Bobcine.bad else Bobcine.label2, fontSize = 13.sp)
                        }
                    }
                }
            }
            // Alles, was fehlt und schon gesendet ist, auf einmal wünschen
            // (wie im Browser neben „Staffel als gesehen markieren").
            val nochOffen = StaffelLuecken.offenZuWuenschen(d) > 0 &&
                (d.fehlendeStaffeln.any { it.wuenschbar && it.staffel !in staffelGewuenscht } ||
                    d.fehlendeFolgen.any { s -> s.folgen.any { it.wuenschbar && (s.staffel to it.nr) !in folgeGewuenscht } })
            if (nochOffen || fehlendeMeldung != null) {
                item {
                    Column(Modifier.padding(horizontal = 8.dp)) {
                        if (nochOffen) {
                            TextButton(onClick = { fehlendeWuenschen() }, enabled = !fehlendeLaeuft) {
                                // Unterwegs: „…" und blasser — die eigene Farbe
                                // übergeht sonst das Ausgrauen des Knopfs.
                                Text(Texte.t(Tx.FEHLENDE_FOLGEN_WUENSCHEN) + if (fehlendeLaeuft) " …" else "",
                                     color = if (fehlendeLaeuft) Bobcine.label3 else Bobcine.label2)
                            }
                        }
                        fehlendeMeldung?.let {
                            Text(it, fontSize = 12.sp, color = Bobcine.label2, modifier = Modifier.padding(horizontal = 8.dp))
                        }
                    }
                }
            }
            if (folgen == null) {
                item {
                    Box(Modifier.fillMaxWidth().height(80.dp), Alignment.Center) {
                        CircularProgressIndicator(color = Bobcine.label2, strokeWidth = 2.dp,
                                                  modifier = Modifier.size(22.dp))
                    }
                }
            } else if (folgen.isEmpty()) {
                val fehlt = StaffelLuecken.fehltZu(d, staffel)
                item {
                    if (fehlt != null) {
                        StaffelFehltInfo(model, fehlt,
                            wunsch = staffelGewuenscht[fehlt.staffel] ?: fehlt.wunsch,
                            laeuft = fehlt.staffel in staffelLaeuft,
                            meldung = staffelMeldung[fehlt.staffel],
                            onWuenschen = { staffelWuenschen(fehlt) })
                    } else {
                        Text(tx(R.string.in_dieser_staffel_liegt_noch), color = Bobcine.label2,
                             modifier = Modifier.padding(16.dp))
                    }
                }
            } else {
                // Fehlende Folgen (nach TMDb) stehen blass an ihrem Platz.
                val zeilen = StaffelLuecken.folgenMitLuecken(folgen, gewaehlteStaffel?.seasonNo, d.fehlendeFolgen)
                items(zeilen, key = { it.schluessel }) { zeile ->
                    when (zeile) {
                        is FolgenZeile.Fehlt -> {
                            val nr = gewaehlteStaffel?.seasonNo ?: 0
                            val k = nr to zeile.folge.nr
                            FehlendeFolgeZeile(zeile.folge,
                                wunsch = folgeGewuenscht[k] ?: zeile.folge.wunsch,
                                laeuft = k in folgeLaeuft,
                                meldung = folgeMeldung[k],
                                onWuenschen = if (nr > 0) ({ folgeWuenschen(nr, zeile.folge) }) else null)
                        }
                        is FolgenZeile.Da -> {
                            val episode = zeile.folge
                            EpisodeRow(model, episode, dl, onDownloads,
                                onGesehen = {
                                    model.send(onDone = { reload++ }) {
                                        if (episode.finished) it.clearFinished(episode.id) else it.markFinished(episode.id)
                                    }
                                }) { onPlay(Abspielen(episode)) }
                        }
                    }
                }
            }
            item { Spacer(Modifier.height(18.dp)) }
        }

        // Die Besetzung: ein Tipp führt zu allem mit dieser Person.
        if (d.cast.isNotEmpty()) {
            item {
                Column(Modifier.padding(bottom = 22.dp)) {
                    Text(tx(R.string.besetzung), fontSize = 18.sp, fontWeight = FontWeight.SemiBold,
                         modifier = Modifier.padding(start = 16.dp, bottom = 10.dp).semantics { heading() })
                    // 10 dp statt 16: Das Bild ist 6 dp schmaler als seine Karte —
                    // so steht das erste an der Kante der Überschrift.
                    LazyRow(
                        contentPadding = PaddingValues(start = 10.dp, end = 16.dp),
                        horizontalArrangement = Arrangement.spacedBy(14.dp),
                    ) {
                        items(d.cast.distinctBy { it.name }, key = { it.name }) { p ->
                            BesetzungKarte(model, p) { onPerson(p.name) }
                        }
                    }
                }
            }
        }

        // Die Reihenfolge ist auf jedem Gerät dieselbe: Beschreibung (bei einer
        // Serie die Folgen), Besetzung, Bewertung, technische Angaben, Links,
        // Ähnliche.
        item {
            Column(Modifier.padding(start = 16.dp, end = 16.dp, bottom = 22.dp)) {
                // Wie jede Überschrift auf dieser Seite: 18 sp, halbfett.
                Text(tx(R.string.deine_bewertung), fontSize = 18.sp, fontWeight = FontWeight.SemiBold,
                     modifier = Modifier.padding(bottom = 2.dp).semantics { heading() })
                // Von 1 bis 10 wie bei IMDb: zehn schmale Sterne, darunter „8/10".
                // 4 dp nach links: Der erste Stern steht dann an der Kante des
                // Texts darüber, nicht um den Rand seines Knopfs eingerückt.
                Row(Modifier.offset(x = (-4).dp), verticalAlignment = Alignment.CenterVertically) {
                    (1..10).forEach { n ->
                        IconButton(onClick = { bewerten(n) }, modifier = Modifier.size(32.dp)) {
                            Icon(
                                if (item.myRating >= n) Icons.Filled.Star
                                else Icons.Outlined.StarBorder,
                                tx(R.string.x_von_10, n),
                                tint = if (item.myRating >= n) Bobcine.star else Bobcine.label3,
                                modifier = Modifier.size(24.dp))
                        }
                    }
                }
                Row(verticalAlignment = Alignment.CenterVertically) {
                    if (item.myRating > 0) {
                        Text("★ " + tx(R.string.x_zehntel, item.myRating), color = Bobcine.label2, fontSize = 15.sp)
                        Spacer(Modifier.width(6.dp))
                        TextButton(onClick = { bewerten(0) }) { Text(tx(R.string.loeschen), color = Bobcine.label2) }
                    }
                }
                Text(tx(R.string.nur_fuer_dich_sichtbar), color = Bobcine.label3, fontSize = 12.sp)
            }
        }

        if (d.sharedRatings.isNotEmpty()) {
            item {
                Column(Modifier.padding(start = 16.dp, end = 16.dp, bottom = 22.dp)) {
                    Text(tx(R.string.im_haushalt), fontSize = 18.sp, fontWeight = FontWeight.SemiBold,
                         modifier = Modifier.semantics { heading() })
                    Spacer(Modifier.height(6.dp))
                    d.sharedRatings.forEach { r ->
                        Row(verticalAlignment = Alignment.CenterVertically,
                            modifier = Modifier.padding(vertical = 4.dp)) {
                            Avatar(r.name.take(1), r.avatar, 24.dp)
                            Spacer(Modifier.width(8.dp))
                            Text(r.name, Modifier.weight(1f))
                            Text("★ " + tx(R.string.x_zehntel, r.rating), color = Bobcine.star)
                        }
                    }
                }
            }
        }

        // Die Dateien: Name, Auflösung, Codec, HDR, Grösse — wie im Browser.
        if (d.files.isNotEmpty()) {
            item {
                Column(Modifier.padding(start = 16.dp, end = 16.dp, bottom = 22.dp)) {
                    Text(tx(R.string.technische_angaben), fontSize = 18.sp, fontWeight = FontWeight.SemiBold,
                         modifier = Modifier.semantics { heading() })
                    Spacer(Modifier.height(6.dp))
                    d.files.forEach { f ->
                        Column(Modifier.padding(vertical = 4.dp)) {
                            Text(f.fileName, fontSize = 13.sp, color = Bobcine.label2, maxLines = 1,
                                 overflow = TextOverflow.Ellipsis,
                                 fontFamily = androidx.compose.ui.text.font.FontFamily.Monospace)
                            Text(Titelseite.dateiZeile(f), fontSize = 12.sp,
                                 color = if (f.missing) Bobcine.bad else Bobcine.label3)
                        }
                    }
                }
            }
        }

        // Der Titel anderswo — dieselben Links wie im Browser.
        if (d.links.isNotEmpty()) {
            item {
                val ctx = LocalContext.current
                Column(Modifier.padding(start = 16.dp, end = 16.dp, bottom = 14.dp)) {
                    Text(tx(R.string.links), fontSize = 18.sp, fontWeight = FontWeight.SemiBold,
                         modifier = Modifier.semantics { heading() })
                    FlowRow(horizontalArrangement = Arrangement.spacedBy(20.dp)) {
                        d.links.forEach { l ->
                            Box(Modifier.heightIn(min = 48.dp).clickableRow {
                                runCatching { ctx.startActivity(Intent(Intent.ACTION_VIEW, Uri.parse(l.sichereUrl))) }
                            }, Alignment.CenterStart) {
                                Text(if (l.name == "TheMovieDb") "TMDB" else l.name, color = Bobcine.accent, fontSize = 15.sp) // sprache: fest
                            }
                        }
                    }
                }
            }
        }

        // Die Filmreihe: der Name führt zur ganzen Reihe; der Film, auf
        // dessen Seite man ist, steht hervorgehoben darin.
        d.collection?.let { reihe ->
            item {
                Column(Modifier.padding(bottom = 22.dp)) {
                    Row(Modifier.padding(start = 16.dp, bottom = 10.dp).clickableRow { onReihe(reihe.id) },
                        verticalAlignment = Alignment.CenterVertically) {
                        Text(reihe.name, fontSize = 18.sp, fontWeight = FontWeight.SemiBold,
                             modifier = Modifier.semantics { heading() })
                        Text("  ›  ${reihe.anzahlText}", fontSize = 14.sp, color = Bobcine.label2)
                    }
                    LazyRow(
                        contentPadding = PaddingValues(horizontal = 16.dp),
                        horizontalArrangement = Arrangement.spacedBy(14.dp),
                    ) {
                        items(reihe.items, key = { it.id }) { film ->
                            // Der Film, auf dessen Seite man schon ist, öffnet
                            // sich nicht noch einmal über sich selbst.
                            PosterCard(model, film, { if (it.id != item.id) onOpen(it) },
                                       hervorgehoben = film.id == item.id)
                        }
                    }
                }
            }
        }

        // Ähnliche Titel: gleiche Reihe, geteilte Besetzung, gleiche Genres.
        if (d.similar.isNotEmpty()) {
            item {
                Reihenzeile(model, tx(R.string.aehnliche_titel), d.similar, { if (it.id != item.id) onOpen(it) })
            }
        }

        item { Spacer(Modifier.height(32.dp)) }
    }
    // Ist das Kopfbild hinausgescrollt, liefen Titel und Knöpfe unter Uhr
    // und Akku durch. Dann ein dunkler Streifen hinter der Statusleiste.
    // Erst wenn das Bild fast weg ist — am Tablet ist es höher als am Telefon,
    // und der Streifen lag sonst schwarz quer darüber.
    val dichte = androidx.compose.ui.platform.LocalDensity.current
    val abHier = WindowInsets.statusBars.getTop(dichte) + with(dichte) { 16.dp.roundToPx() }
    val dicht by remember(abHier) { derivedStateOf {
        val bild = liste.layoutInfo.visibleItemsInfo.firstOrNull()
        liste.firstVisibleItemIndex > 0 || (bild != null && bild.offset + bild.size < abHier)
    } }
    StatusleistenSchleier(dicht)

    if (zurListe) {
        ZurListeDialog(model, item.id) { zurListe = false }
    }
}

/**
 * Der Hauptknopf einer Serie, wie im Browser und auf dem iPhone: „Weiter bei
 * 0:12 · S1 F2", „Weiter mit S1 F3", „Nochmal ansehen" oder „Ansehen".
 */
private fun serienKnopf(serie: Item, weiter: Item?, folgen: List<Item>): String = when {
    weiter == null -> Titelseite.serienText(serie, folgen)
    weiter.resumeSeconds > 0 -> weiterBei(weiter)
    serie.finished -> tx(R.string.nochmal_ansehen)
    serie.gesehen > 0 -> Texte.t(Tx.WEITER_MIT, Titelseite.folgenKennungKurz(weiter))
    else -> Texte.t(Tx.ANSEHEN)
}

/** „Weiter bei 0:12 · S1 F2" — bei einem Film nur „Weiter bei 0:12". */
internal fun weiterBei(t: Item): String = listOf(Texte.t(Tx.WEITER_BEI, clock(t.resumeSeconds)),
    if (t.kind == "episode") Titelseite.folgenKennungKurz(t) else "").filter { it.isNotEmpty() }.joinToString(" · ")

/** Jemand aus der Besetzung: rund, Bild oder Anfangsbuchstabe, Name, Rolle. */
@Composable
private fun BesetzungKarte(model: BobcineViewModel, p: Besetzung, onClick: () -> Unit) {
    Column(
        Modifier.width(mitSchrift(84.dp)).clickableRow(onClick),
        horizontalAlignment = Alignment.CenterHorizontally,
    ) {
        Box(
            Modifier.size(72.dp).clip(CircleShape)
                .background(Brush.linearGradient(listOf(Color(0xFF2A2A31), Color(0xFF16161B)))),
            contentAlignment = Alignment.Center,
        ) {
            Text(p.initial, color = Bobcine.label2, fontSize = 26.sp, fontWeight = FontWeight.Medium)
            model.client.bildUrl(p.bild)?.let { bild ->
                AsyncImage(model = bild, contentDescription = null,
                           contentScale = ContentScale.Crop, modifier = Modifier.fillMaxSize())
            }
        }
        Spacer(Modifier.height(6.dp))
        // Zwei Zeilen: Vor- und Nachname passen selten in eine („Leonardo Di…").
        Text(p.name, fontSize = 13.sp, lineHeight = 16.sp, maxLines = 2, overflow = TextOverflow.Ellipsis,
             textAlign = TextAlign.Center)
        p.rolle?.takeIf { it.isNotBlank() }?.let {
            Text(it, fontSize = 12.sp, color = Bobcine.label2, maxLines = 1,
                 overflow = TextOverflow.Ellipsis, textAlign = TextAlign.Center)
        }
    }
}

/** Eine Folge: Bild mit Balken, Nummer und Name, Haken, Länge und Datum, Beschreibung. */
@Composable
private fun EpisodeRow(model: BobcineViewModel, episode: Item, dl: DownloadSteuerung, onDownloads: () -> Unit,
                       onGesehen: () -> Unit, onPlay: () -> Unit) {
    Row(
        Modifier.fillMaxWidth().clickableRow(onPlay).padding(start = 16.dp, end = 4.dp, top = 8.dp, bottom = 8.dp),
        verticalAlignment = Alignment.Top,
    ) {
        // Feste Grösse: der Fortschrittsstreifen füllt die Breite — ohne sie
        // nahm die Box bei einer angefangenen Folge die ganze Zeile ein, und
        // Nummer, Name und Text verschwanden.
        Box(Modifier.width(128.dp).height(72.dp).clip(androidx.compose.foundation.shape.RoundedCornerShape(8.dp))) {
            Artwork(
                model.client.wideUrl(episode),
                episode.title, Modifier.width(128.dp).height(72.dp), corner = 8.dp)
            if (episode.progress > 1 && !episode.finished) {
                ProgressStripe(episode.progress, Modifier.align(Alignment.BottomCenter))
            }
            Icon(Icons.Filled.PlayArrow, null, tint = Color.White,
                 modifier = Modifier.align(Alignment.Center).size(26.dp))
        }
        Spacer(Modifier.width(12.dp))
        Column(Modifier.weight(1f)) {
            Row(verticalAlignment = Alignment.CenterVertically) {
                Text(episode.folgenNummer, fontSize = 14.sp, color = Bobcine.label3,
                     modifier = Modifier.padding(end = 8.dp))
                Text(episode.title, fontSize = 14.sp, maxLines = 1, overflow = TextOverflow.Ellipsis,
                     modifier = Modifier.weight(1f, fill = false))
            }
            val zeile = Titelseite.folgenZeile(episode)
            if (zeile.isNotEmpty()) Text(zeile, fontSize = 12.sp, color = Bobcine.label3)
            episode.overview?.takeIf { it.isNotBlank() }?.let {
                Text(it, fontSize = 13.sp, color = Bobcine.label2, maxLines = 2,
                     overflow = TextOverflow.Ellipsis, modifier = Modifier.padding(top = 2.dp))
            }
        }
        // Übereinander, damit der Name neben dem Bild Platz behält: laden,
        // und die Folge einzeln als gesehen markieren oder zurücknehmen.
        Column {
            FolgeDownload(dl, episode, onDownloads)
            IconButton(onClick = onGesehen) {
                Icon(if (episode.finished) Icons.Filled.CheckCircle else Icons.Outlined.CheckCircleOutlined,
                     if (episode.finished) tx(R.string.nicht_mehr_als_gesehen) else tx(R.string.als_gesehen_markieren),
                     tint = if (episode.finished) Bobcine.label else Bobcine.label3)
            }
        }
    }
}

/** Was für die ganze gewählte Staffel gilt: eine Pille mit Symbol, wie auf dem iPhone. */
@Composable
private fun StaffelKnopf(symbol: androidx.compose.ui.graphics.vector.ImageVector, text: String, enabled: Boolean = true,
                         laeuft: Boolean = false, onClick: () -> Unit) {
    TextButton(onClick = onClick, enabled = enabled && !laeuft, contentPadding = PaddingValues(horizontal = 14.dp),
               modifier = Modifier.heightIn(min = 40.dp),
               colors = ButtonDefaults.textButtonColors(containerColor = Bobcine.knopf, contentColor = Bobcine.label,
                                                        disabledContainerColor = Bobcine.knopf,
                                                        disabledContentColor = Bobcine.label3.copy(alpha = 0.6f))) {
        if (laeuft) DownloadRing(null, 20.dp) else Icon(symbol, null, modifier = Modifier.size(20.dp))
        Spacer(Modifier.width(8.dp))
        Text(text)
    }
}

// ---------------------------------------------------------------- Profil

/**
 * Die Einstellungen des eigenen Profils — hinter „Ich". Alles hier gilt nur
 * für die eigene Person; Merkliste, Downloads und Wünsche stehen auf „Ich"
 * selbst ([IchScreen]).
 */
@Composable
internal fun EinstellungenScreen(
    model: BobcineViewModel,
    onBack: () -> Unit,
    onFernseher: () -> Unit,
    onSperre: () -> Unit,
    onDrittsoftware: () -> Unit,
) {
    // Über den Zustand gelesen, nicht über model.me: nach einer Änderung
    // (Profilbild, Untertitel, Schalter) soll die Seite sie gleich zeigen.
    val stage by model.stage.collectAsStateWithLifecycle()
    val me = (stage as? Stage.SignedIn)?.me ?: return
    var confirmClear by remember { mutableStateOf(false) }
    var ueberallAbmelden by remember { mutableStateOf(false) }
    var kontoLoeschen by remember { mutableStateOf(false) }
    var sprachwahl by remember { mutableStateOf<String?>(null) }
    // Die eigenen Geräte — nur die eigenen; was andere angemeldet haben,
    // gibt der Server nicht heraus.
    var geraete by remember { mutableStateOf<List<Device>?>(null) }
    LaunchedEffect(Unit) { geraete = model.fetch { it.devices() } ?: emptyList() }
    // Was gerade im eigenen Profil läuft. Der Zähler lädt nach dem Beenden neu.
    var wiedergaben by remember { mutableStateOf<List<EigeneWiedergabe>>(emptyList()) }
    var wiedergabenStand by remember { mutableStateOf(0) }
    LaunchedEffect(wiedergabenStand) {
        wiedergaben = model.fetch { it.meineWiedergaben() } ?: emptyList()
    }

    fun pref(key: String, wert: String) {
        // Die Tonsprache schreibt mit: Profilsprache oder Originalton (tonWahl).
        val werte = if (key == Spuren.PREF_TON) Einstellungen.tonPrefs(wert) else mapOf(key to wert)
        model.send(onDone = { model.refreshMe() }) { it.updatePrefs(werte) }
    }

    SchmaleSeite {
    // Ohne seitlichen Rand: Die Zeilen bringen ihre 16 dp selbst mit, alles
    // Übrige (Kopf, Überschriften, Hinweise) bekommt sie hier — so steht die
    // ganze Seite an einer Kante statt an dreien.
    LazyColumn(contentPadding = PaddingValues(top = SEITE_OBEN, bottom = 16.dp)) {
        item { Box(Modifier.padding(horizontal = 16.dp)) { SeitenKopf(tx(R.string.einstellungen), onBack) } }

        // Dieselben sechs Gruppen in derselben Folge wie im Browser, auf dem
        // iPad und am Mac: Wiedergabe, Darstellung, Profil, Privatsphäre,
        // Geräte, Über Bobcine.
        item {
            SettingGroup(tx(R.string.wiedergabe))
            SettingSwitch(tx(R.string.folgen_automatisch_weiter), Einstellungen.autoplay(me.prefs)) { on ->
                pref(Einstellungen.AUTOPLAY, Einstellungen.schalter(on))
            }
            SettingSwitch(tx(R.string.vorspann_ueberspringen), Einstellungen.vorspann(me.prefs)) { on ->
                pref(Einstellungen.VORSPANN, Einstellungen.schalter(on))
            }
            // Die Sprachen, die der Player vorbelegt. Bobcine merkt sie sich
            // auch, wenn man im Player eine Spur wählt.
            LinkZeile(tx(R.string.tonsprache), Einstellungen.tonText(me.prefs)) { sprachwahl = Spuren.PREF_TON }
            LinkZeile(tx(R.string.untertitel), Einstellungen.untertitelText(me.prefs)) { sprachwahl = Spuren.PREF_UNTERTITEL }
            SettingRow(tx(R.string.qualitaet_unterwegs), me.limits.remoteQuality.replaceFirstChar { it.uppercase() })
            Spacer(Modifier.height(10.dp))
        }

        item {
            SettingUntergruppe(tx(R.string.untertitel))
            val stil = UntertitelStil.aus(me.prefs)
            ListItem(
                headlineContent = { Text(tx(R.string.groesse)) },
                trailingContent = {
                    Row(Modifier.clip(CircleShape).background(Bobcine.fill).padding(3.dp),
                        horizontalArrangement = Arrangement.spacedBy(2.dp)) {
                        UntertitelStil.GROESSEN.forEach { (wert, name) ->
                            val an = stil.groesse == wert
                            Text(name, fontSize = 14.sp,
                                 color = if (an) Color.Black else Bobcine.label,
                                 fontWeight = if (an) FontWeight.SemiBold else FontWeight.Normal,
                                 modifier = Modifier.clip(CircleShape)
                                     .background(if (an) Color.White else Color.Transparent)
                                     .clickableRow {
                                         model.send(onDone = { model.refreshMe() }) {
                                             it.updatePrefs(mapOf(UntertitelStil.PREF_GROESSE to wert))
                                         }
                                     }
                                     .padding(horizontal = 12.dp, vertical = 6.dp))
                        }
                    }
                },
                colors = ListItemDefaults.colors(containerColor = Bobcine.background))
            SettingSwitch(tx(R.string.dunkler_hintergrund_hinter_dem_text), stil.hintergrund) { on ->
                model.send(onDone = { model.refreshMe() }) {
                    it.updatePrefs(mapOf(UntertitelStil.PREF_HINTERGRUND to if (on) "1" else "0"))
                }
            }
            Text(tx(R.string.gilt_im_browser_und_in), color = Bobcine.label3, fontSize = 12.sp,
                 modifier = Modifier.padding(start = 16.dp, top = 6.dp, end = 16.dp, bottom = 22.dp))
        }

        item {
            // Die Sprache gehört zum Profil: gilt im Browser und in allen
            // Apps. Leer heisst: wie der Server.
            val ctx = LocalContext.current
            SettingGroup(tx(R.string.darstellung))
            LinkZeile(Sprachwahl.titel(ctx),
                      Sprachwahl.wahlText(ctx, me.prefs, model.serverSprachen, model.serverSprache)) {
                sprachwahl = Sprachen.PREF
            }
            Text(Sprachwahl.hinweis(ctx), color = Bobcine.label3, fontSize = 12.sp,
                 modifier = Modifier.padding(start = 16.dp, top = 6.dp, end = 16.dp, bottom = 22.dp))
        }

        item {
            SettingGroup(tx(R.string.profil))
            SettingUntergruppe(tx(R.string.profilbild))
            Box(Modifier.padding(horizontal = 16.dp)) { ProfilbildWahl(model, me) }
            Text(tx(R.string.eine_farbe_eine_figur_oder),
                 color = Bobcine.label3, fontSize = 12.sp,
                 modifier = Modifier.padding(start = 16.dp, top = 6.dp, end = 16.dp, bottom = 8.dp))
        }

        // PIN oder Passwort — nur, solange der Server das kann.
        if (!model.sperreUnbekannt) {
            item {
                LinkZeile(
                    when (me.account.lockKind) {
                        "pin" -> tx(R.string.pin_aendern)
                        "password" -> tx(R.string.passwort_aendern)
                        else -> tx(R.string.pin_oder_passwort_festlegen)
                    },
                    Profilschutz.name(me.account.lockKind), onSperre)
            }
        }

        // Das eigene Konto löschen (KontoLoeschen.kt). Der Besitzer und
        // Kinderprofile sehen die Zeile ausgegraut, mit dem Grund darunter.
        item {
            val gesperrt = kontoLoeschenGesperrt(me.account)
            ListItem(
                headlineContent = {
                    Text(tx(R.string.konto_loeschen), color = if (gesperrt) Bobcine.label3 else Bobcine.bad)
                },
                colors = ListItemDefaults.colors(containerColor = Bobcine.background),
                modifier = if (gesperrt) Modifier else Modifier.clickableRow { kontoLoeschen = true })
            Text(kontoLoeschenHinweis(me.account), color = Bobcine.label3, fontSize = 12.sp,
                 modifier = Modifier.padding(start = 16.dp, top = 6.dp, end = 16.dp, bottom = 22.dp))
        }

        item {
            SettingGroup(tx(R.string.privatsphaere))
            SettingSwitch(tx(R.string.bewertungen_im_haushalt_zeigen), Einstellungen.bewertungenTeilen(me.prefs)) { on ->
                pref(Einstellungen.BEWERTUNGEN_TEILEN, Einstellungen.schalter(on))
            }
            Text(
                tx(R.string.dein_verlauf_und_deine_bewertungen),
                color = Bobcine.label3, fontSize = 12.sp,
                modifier = Modifier.padding(start = 16.dp, top = 6.dp, end = 16.dp, bottom = 8.dp))
        }

        item {
            ListItem(
                headlineContent = { Text(tx(R.string.verlauf_loeschen_2), color = Bobcine.bad) },
                colors = ListItemDefaults.colors(containerColor = Bobcine.background),
                modifier = Modifier.clickableRow { confirmClear = true })
            Text(tx(R.string.entfernt_alle_fortschritte_und_haken),
                 color = Bobcine.label3, fontSize = 12.sp,
                 modifier = Modifier.padding(start = 16.dp, top = 6.dp, end = 16.dp, bottom = 22.dp))
        }

        item {
            SettingGroup(tx(R.string.geraete))
            // Am Fernseher steht ein Code — hier eingeben, und er ist mit
            // diesem Profil angemeldet. Kein Tippen mit der Fernbedienung.
            ListItem(
                headlineContent = { Text(tx(R.string.fernseher_anmelden)) },
                supportingContent = { Text(tx(R.string.mit_dem_code_der_dort), color = Bobcine.label3) },
                leadingContent = { Icon(Icons.Filled.Tv, null, tint = Bobcine.label2) },
                trailingContent = { Text("›", color = Bobcine.label3, fontSize = 20.sp) },
                colors = ListItemDefaults.colors(containerColor = Bobcine.background),
                modifier = Modifier.clickableRow(onFernseher))
            val liste = geraete
            if (liste == null) {
                SettingRow(tx(R.string.wird_geladen), "")
            } else {
                liste.forEach { g -> SettingRow(g.name.ifBlank { tx(R.string.ohne_namen) }, g.artText) }
            }
            // Ein vergessener Fernseher bei den Eltern, ein Tablet im Hotel:
            // hier lässt es sich selbst beenden, ohne den Besitzer zu fragen.
            // Nur, wenn gerade etwas läuft.
            if (wiedergaben.isNotEmpty()) {
                Text(tx(R.string.laeuft_gerade_in_deinem_profil), color = Bobcine.label2, fontSize = 13.sp,
                     modifier = Modifier.padding(start = 16.dp, top = 12.dp, end = 16.dp, bottom = 2.dp))
                wiedergaben.forEach { w ->
                    ListItem(
                        headlineContent = { Text(w.geraet) },
                        supportingContent = { Text(w.zeile, color = Bobcine.label3) },
                        trailingContent = {
                            TextButton(onClick = {
                                model.send(onDone = { wiedergabenStand++ }) { it.wiedergabeBeenden(w.id) }
                            }) { Text(tx(R.string.beenden), color = Bobcine.bad) }
                        },
                        colors = ListItemDefaults.colors(containerColor = Bobcine.background))
                }
            }
            ListItem(
                headlineContent = { Text(tx(R.string.ueberall_abmelden_2), color = Bobcine.bad) },
                colors = ListItemDefaults.colors(containerColor = Bobcine.background),
                modifier = Modifier.clickableRow { ueberallAbmelden = true })
            ListItem(
                headlineContent = { Text(tx(R.string.profil_wechseln)) },
                colors = ListItemDefaults.colors(containerColor = Bobcine.background),
                modifier = Modifier.clickableRow { model.signOut() })
            Spacer(Modifier.height(26.dp))
        }

        item { SettingGroup(tx(R.string.ueber_bobcine)) }

        item {
            val ctx = LocalContext.current
            SettingRow(tx(R.string.fassung), model.serverVersion)
            // Wie in den Apple-Apps: auch die Fassung dieser App — bei einer
            // Rückfrage ist das oft die erste Frage.
            SettingRow(tx(R.string.app_fassung), appFassung(ctx))
            // Die Lizenz (EULA) hängt an jeder Veröffentlichung im
            // öffentlichen Release-Repository — ein Link. Die Lizenzen der
            // Drittsoftware samt NOTICE stecken in der App selbst
            // (Drittsoftware.kt, beim Bauen gesammelt).
            ListItem(
                headlineContent = { Text(tx(R.string.lizenz)) },
                trailingContent = { Text("›", color = Bobcine.label3, fontSize = 20.sp) },
                colors = ListItemDefaults.colors(containerColor = Bobcine.background),
                modifier = Modifier.clickableRow {
                    // Schlägt fehl, wenn gar kein Browser da ist — dann
                    // lieber nichts tun als die App abstürzen lassen.
                    runCatching {
                        ctx.startActivity(Intent(Intent.ACTION_VIEW, Uri.parse(Verweise.LIZENZ)))
                    }
                })
            ListItem(
                headlineContent = { Text(tx(R.string.lizenzen_drittsoftware)) },
                trailingContent = { Text("›", color = Bobcine.label3, fontSize = 20.sp) },
                colors = ListItemDefaults.colors(containerColor = Bobcine.background),
                modifier = Modifier.clickableRow(onDrittsoftware))
            // Die Webseite des Projekts: nur ein Link, die App fragt dort nie
            // von selbst an.
            ListItem(
                headlineContent = { Text(tx(R.string.webseite)) },
                trailingContent = { Text(Verweise.anzeige(Verweise.WEBSEITE), color = Bobcine.accent, fontSize = 15.sp) },
                colors = ListItemDefaults.colors(containerColor = Bobcine.background),
                modifier = Modifier.clickableRow {
                    runCatching {
                        ctx.startActivity(Intent(Intent.ACTION_VIEW, Uri.parse(Verweise.WEBSEITE)))
                    }
                })
            Text(
                tx(R.string.bobcine_ist_proprietaer) +
                    if (model.hasFfmpeg) ""
                    else tx(R.string.ffmpeg_fehlt_auf_dem_server),
                color = Bobcine.label3, fontSize = 12.sp,
                modifier = Modifier.padding(start = 16.dp, top = 8.dp, end = 16.dp))
            // Quellenangabe für TMDb, wie TMDb sie von Apps mit seiner
            // Schnittstelle verlangt: Logo und Hinweis, klein.
            Row(verticalAlignment = Alignment.CenterVertically,
                modifier = Modifier.padding(start = 16.dp, top = 14.dp, end = 16.dp, bottom = 28.dp)) {
                androidx.compose.foundation.Image(
                    painter = androidx.compose.ui.res.painterResource(R.drawable.tmdb_logo),
                    contentDescription = "TMDb", // sprache: fest
                    modifier = Modifier.height(10.dp))
                Spacer(Modifier.width(10.dp))
                Text(tx(R.string.tmdb_hinweis), color = Bobcine.label3, fontSize = 12.sp)
            }
        }
    }
    }

    if (ueberallAbmelden) {
        AlertDialog(
            onDismissRequest = { ueberallAbmelden = false },
            title = { Text(tx(R.string.ueberall_abmelden)) },
            text = { Text(tx(R.string.dein_profil_wird_auf_allen)) },
            confirmButton = {
                TextButton(onClick = {
                    ueberallAbmelden = false
                    model.send(onDone = { model.signOut() }) { it.signOutEverywhere() }
                }) { Text(tx(R.string.abmelden), color = Bobcine.bad) }
            },
            dismissButton = {
                TextButton(onClick = { ueberallAbmelden = false }) { Text(tx(R.string.abbrechen)) }
            },
            containerColor = Color(0xFF16161A))
    }

    if (kontoLoeschen) {
        KontoLoeschenDialog(model, me.account, onDismiss = { kontoLoeschen = false })
    }

    sprachwahl?.let { key ->
        val ctx = LocalContext.current
        val wahl = when (key) {
            Sprachen.PREF -> Sprachwahl.wahl(ctx, model.serverSprachen, model.serverSprache)
            Spuren.PREF_TON -> Einstellungen.TON_WAHL
            else -> Einstellungen.UNTERTITEL_WAHL
        }
        val aktuell = if (key == Spuren.PREF_TON) Einstellungen.tonAktuell(me.prefs)
            else me.prefs[key]?.trim().orEmpty().ifEmpty { if (key == Spuren.PREF_UNTERTITEL) Spuren.AUS else "" }
        AlertDialog(
            onDismissRequest = { sprachwahl = null },
            title = {
                Text(when (key) {
                    Sprachen.PREF -> Sprachwahl.titel(ctx)
                    Spuren.PREF_TON -> tx(R.string.tonsprache)
                    else -> tx(R.string.untertitel)
                })
            },
            text = {
                Column(Modifier.heightIn(max = 380.dp).verticalScrollable()) {
                    wahl.forEach { (wert, name) ->
                        ListItem(
                            headlineContent = { Text(name) },
                            trailingContent = { if (wert == aktuell) Text("✓", color = Bobcine.good) },
                            colors = ListItemDefaults.colors(containerColor = Color.Transparent),
                            modifier = Modifier.clickableRow { sprachwahl = null; pref(key, wert) })
                    }
                }
            },
            confirmButton = { TextButton(onClick = { sprachwahl = null }) { Text(tx(R.string.fertig)) } },
            containerColor = Color(0xFF16161A))
    }

    if (confirmClear) {
        AlertDialog(
            onDismissRequest = { confirmClear = false },
            title = { Text(tx(R.string.verlauf_loeschen)) },
            text = { Text(tx(R.string.alle_fortschritte_und_haken_werden)) },
            confirmButton = {
                TextButton(onClick = {
                    confirmClear = false
                    model.send { it.clearHistory() }
                }) { Text(tx(R.string.loeschen), color = Bobcine.bad) }
            },
            dismissButton = {
                TextButton(onClick = { confirmClear = false }) { Text(tx(R.string.abbrechen)) }
            },
            containerColor = Color(0xFF16161A))
    }
}

/**
 * Die Auswahl fürs Profilbild: fünf Farben, die eingebauten Figuren und
 * ein eigenes Bild über den Foto-Auswähler des Systems — der braucht keine
 * Berechtigung für die ganze Galerie, nur für das eine gewählte Bild.
 */
@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun ProfilbildWahl(model: BobcineViewModel, me: Me) {
    val ctx = LocalContext.current
    val scope = rememberCoroutineScope()
    val stand by model.avatarStand.collectAsStateWithLifecycle()
    var laedt by remember { mutableStateOf(false) }
    var hinweis by remember { mutableStateOf<String?>(null) }
    val a = me.account

    fun setzen(avatar: String) {
        if (a.avatar == avatar) return
        model.send(onDone = { model.refreshMe() }) { it.setAvatar(avatar) }
    }

    val waehler = rememberLauncherForActivityResult(ActivityResultContracts.PickVisualMedia()) { uri ->
        if (uri == null) return@rememberLauncherForActivityResult
        laedt = true
        hinweis = tx(R.string.bild_wird_hochgeladen)
        scope.launch {
            val typ = ctx.contentResolver.getType(uri) ?: "application/octet-stream"
            val bytes = withContext(Dispatchers.IO) {
                runCatching { ctx.contentResolver.openInputStream(uri)?.use { it.readBytes() } }.getOrNull()
            }
            if (bytes == null) {
                hinweis = tx(R.string.das_bild_liess_sich_nicht)
            } else if (bytes.size > 16 * 1024 * 1024) {
                hinweis = tx(R.string.das_bild_ist_zu_gross)
            } else {
                val neu = model.fetch { it.uploadAvatar(bytes, typ) }
                if (neu != null) {
                    model.avatarGeaendert()
                    model.refreshMe()
                    hinweis = tx(R.string.profilbild_gesetzt)
                } else {
                    hinweis = model.error.value ?: tx(R.string.das_hat_nicht_geklappt)
                }
            }
            laedt = false
        }
    }

    FlowRow(
        Modifier.fillMaxWidth().padding(horizontal = 4.dp, vertical = 8.dp),
        horizontalArrangement = Arrangement.spacedBy(10.dp),
        verticalArrangement = Arrangement.spacedBy(10.dp),
    ) {
        Profilbild.FARBEN.forEach { farbe ->
            ProfilbildKnopf(a.avatar == farbe, tx(R.string.farbe_x, farbe.removePrefix("av-")), { setzen(farbe) }) {
                Avatar(a.initial, farbe, 40.dp)
            }
        }
        Figuren.angeboten(me.figuren).forEach { f ->
            ProfilbildKnopf(a.avatar == "fig-${f.name}", f.name, { setzen("fig-${f.name}") }) {
                Avatar(a.initial, "fig-${f.name}", 40.dp)
            }
        }
        ProfilbildKnopf(Profilbild.istBild(a.avatar), tx(R.string.eigenes_bild_hochladen), {
            if (!laedt) waehler.launch(PickVisualMediaRequest(ActivityResultContracts.PickVisualMedia.ImageOnly))
        }) {
            Box(Modifier.size(40.dp).clip(CircleShape).background(Bobcine.fill), Alignment.Center) {
                if (laedt) {
                    CircularProgressIndicator(color = Bobcine.label2, strokeWidth = 2.dp,
                                              modifier = Modifier.size(18.dp))
                } else if (Profilbild.istBild(a.avatar)) {
                    AsyncImage(model = model.client.profilbildUrl(a.id, a.avatar, stand),
                               contentDescription = null, contentScale = ContentScale.Crop,
                               modifier = Modifier.fillMaxSize())
                } else {
                    Text("+", color = Bobcine.label2, fontSize = 22.sp)
                }
            }
        }
    }
    hinweis?.let { Text(it, color = Bobcine.label2, fontSize = 13.sp, modifier = Modifier.padding(start = 4.dp)) }
}

/** Ein Knopf in der Auswahl: rund, der gewählte mit blauem Ring. */
@Composable
private fun ProfilbildKnopf(
    gewaehlt: Boolean,
    beschreibung: String,
    onClick: () -> Unit,
    inhalt: @Composable () -> Unit,
) {
    Box(
        Modifier
            .size(48.dp)
            .clip(CircleShape)
            .border(if (gewaehlt) 2.5.dp else 0.dp,
                    if (gewaehlt) Bobcine.accent else Color.Transparent, CircleShape)
            .padding(if (gewaehlt) 4.dp else 2.dp)
            .clickableRow(onClick)
            .semantics { contentDescription = beschreibung },
        contentAlignment = Alignment.Center,
    ) { inhalt() }
}

@Composable
fun SettingSwitch(label: String, checked: Boolean, onChange: (Boolean) -> Unit) {
    // Die ganze Zeile schaltet, und ein Bildschirmleser liest Name und Stand
    // zusammen vor — der Schalter allein hatte keinen Namen.
    ListItem(
        modifier = Modifier.toggleable(value = checked, role = androidx.compose.ui.semantics.Role.Switch, onValueChange = onChange),
        headlineContent = { Text(label) },
        trailingContent = {
            // Der Knopf weiss: Material nähme onPrimary, im dunklen Schema ein Violett.
            Switch(checked = checked, onCheckedChange = null,
                   colors = SwitchDefaults.colors(
                       checkedThumbColor = Color.White, checkedTrackColor = Bobcine.good,
                       checkedBorderColor = Color.Transparent,
                       uncheckedThumbColor = Bobcine.label2, uncheckedTrackColor = Bobcine.fill,
                       uncheckedBorderColor = Bobcine.label3))
        },
        colors = ListItemDefaults.colors(containerColor = Bobcine.background))
}

/** Eine Zeile, die woandershin führt: Beschriftung, Wert, Pfeil. */
@Composable
private fun LinkZeile(label: String, wert: String, onClick: () -> Unit) {
    // Eine Zeile statt Überschrift und Anhang: ListItem gäbe einem langen
    // Wert („Wie der Server (Deutsch (Schweiz))") den ganzen Platz, und die
    // Beschriftung bräche mitten im Wort um („Sprach/e"). So behält sie
    // ihre Breite, und der Wert bricht bei Bedarf um.
    ListItem(
        headlineContent = {
            Row(verticalAlignment = Alignment.CenterVertically) {
                Text(label, maxLines = 1, softWrap = false)
                Spacer(Modifier.width(16.dp))
                Text(wert, color = Bobcine.label2, fontSize = 15.sp, textAlign = TextAlign.End,
                     modifier = Modifier.weight(1f))
                Text("  ›", color = Bobcine.label3, fontSize = 20.sp)
            }
        },
        colors = ListItemDefaults.colors(containerColor = Bobcine.background),
        modifier = Modifier.clickableRow(onClick))
}

/** Überschrift über einer Gruppe von Einstellungen — wie jede Überschrift in der App. */
@Composable
private fun SettingGroup(title: String) {
    Text(title, fontSize = 18.sp, fontWeight = FontWeight.SemiBold,
         modifier = Modifier.padding(start = 16.dp, end = 16.dp, bottom = 4.dp).semantics { heading() })
}

/** Darin, was zusammengehört („Untertitel" unter „Wiedergabe"): klein und leise. */
@Composable
private fun SettingUntergruppe(title: String) {
    Text(title, color = Bobcine.label2, fontSize = 13.sp, fontWeight = FontWeight.SemiBold,
         modifier = Modifier.padding(start = 16.dp, top = 6.dp, end = 16.dp, bottom = 2.dp))
}

/** Eine Zeile, die nur etwas anzeigt — Beschriftung links, Wert rechts. */
@Composable
private fun SettingRow(label: String, value: String) {
    ListItem(
        headlineContent = {
            Row(verticalAlignment = Alignment.CenterVertically) {
                Text(label, maxLines = 1, softWrap = false)
                Spacer(Modifier.width(16.dp))
                Text(value, color = Bobcine.label2, fontSize = 15.sp, textAlign = TextAlign.End,
                     modifier = Modifier.weight(1f))
            }
        },
        colors = ListItemDefaults.colors(containerColor = Bobcine.background))
}

/** Die Fassung dieser App, etwa „0.1.68" (aus dem Versions-Tag beim Bauen). */
internal fun appFassung(ctx: android.content.Context): String =
    runCatching { ctx.packageManager.getPackageInfo(ctx.packageName, 0).versionName }.getOrNull() ?: "?"
