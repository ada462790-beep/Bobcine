// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package org.bobcine.app

import androidx.compose.foundation.Image
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.LazyListState
import androidx.compose.foundation.lazy.LazyRow
import androidx.compose.foundation.lazy.items
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Notifications
import androidx.compose.material.icons.outlined.FileDownload
import androidx.compose.material.icons.outlined.Notifications
import androidx.compose.material3.*
import androidx.compose.material3.pulltorefresh.PullToRefreshBox
import androidx.compose.material3.pulltorefresh.PullToRefreshDefaults
import androidx.compose.material3.pulltorefresh.rememberPullToRefreshState
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.drawBehind
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import org.bobcine.core.*

/** Wie hoch der schwebende Kopf ist — ohne die Statusleiste darüber. */
private val KOPF = 56.dp

/**
 * Die Startseite: oben ein Vorschlag gross ([Startvorschlag] — ein Film
 * oder eine Serie, noch nicht angefangen, wie im Browser; ohne passenden
 * der erste Titel), darunter alle Reihen, die der Server schickt, in seiner
 * Reihenfolge — „Weiterschauen", „Neu dazugekommen", Genres, „Zufällig" und
 * was noch kommt. Nach der ersten Reihe stehen die Filmreihen, wie im
 * Browser. Kein Schlüssel ist hier fest verdrahtet: eine neue Reihe auf dem
 * Server steht ohne neue App da.
 *
 * Das Bild läuft von Rand zu Rand, auch unter der Statusleiste und der
 * Kamera-Aussparung; nur Text und Knöpfe halten Abstand ([rand]). Wo man
 * ist, sagt die Leiste unten — ein Titel „Startseite" stünde nur im Weg.
 *
 * Was zuletzt da war, hält das ViewModel: Kommt man von einem Titel zurück,
 * steht die Seite gleich wieder an derselben Stelle und wird nur still
 * aufgefrischt — etwa „Weiterschauen" nach einem Film.
 *
 * Bewegte Vorschau gibt es hier nicht — auf dem Telefon wäre es Akku für
 * nichts. Die läuft nur am Fernseher.
 */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
internal fun HomeScreen(model: BobcineViewModel, liste: LazyListState,
                        // Was Systemleisten und Aussparung oben und an den Seiten verdecken.
                        rand: WindowInsets,
                        onOpen: (Item) -> Unit,
                        ungelesen: Int, onNeuigkeiten: () -> Unit, onDownloads: () -> Unit,
                        onReihe: (Reihe) -> Unit, onReihen: () -> Unit,
                        onPlay: (Abspielen) -> Unit) {
    val vorher = model.startseite
    var rows by remember { mutableStateOf(vorher?.reihen ?: emptyList()) }
    var reihen by remember { mutableStateOf(vorher?.filmreihen ?: emptyList()) }
    var loading by remember { mutableStateOf(vorher == null) }
    var fehler by remember { mutableStateOf<String?>(null) }
    var versuch by remember { mutableStateOf(0) }
    // Herunterziehen lädt neu — wie in jeder anderen Streaming-App.
    var zieht by remember { mutableStateOf(false) }
    val scope = rememberCoroutineScope()
    val meldungen = remember { SnackbarHostState() }

    LaunchedEffect(versuch) {
        val antwort = model.abfragen { it.home() }
        antwort.wert?.let { rows = it }
        // Ein Fehler zählt nur, wenn noch nichts da ist — sonst bleibt die
        // Seite, wie sie war, statt unter einer Meldung zu verschwinden.
        fehler = if (rows.isEmpty()) antwort.fehler else null
        loading = false
        // Reihen sind eine Zugabe: klappt das nicht, bleibt die Startseite stehen.
        withContext(Dispatchers.IO) { oderNull { model.client.collectionsStartseite() } }?.let { reihen = it }
        if (antwort.wert != null) model.startseite = Startseite(rows, reihen)
        // Den Zähler der Neuigkeiten nebenbei auffrischen, wie der Browser.
        model.refreshMe()
        zieht = false
    }

    val gefuellt = rows.filter { it.items.isNotEmpty() }
    // Der Vorschlag bleibt, solange die App läuft und er noch passt — auch
    // wenn die Seite still neu lädt. Ohne passenden Titel der erste.
    val vorschlag = remember(rows) { Startvorschlag.waehlen(rows) }
    val erster = vorschlag?.item ?: gefuellt.firstOrNull()?.items?.firstOrNull()

    /**
     * Eine Karte aus „Weiterschauen" nehmen — wie das × im Browser: sofort
     * weg, die Seite lädt neu (oben stand oft genau dieser Titel), und die
     * Meldung bietet „Rückgängig" an.
     */
    fun ausWeiterschauen(item: Item) {
        scope.launch {
            model.abfragen { it.weiterAusblenden(item.id) }.fehler?.let {
                meldungen.showSnackbar(it)
                return@launch
            }
            rows = HomeRow.ohneWeiter(rows, item.id)
            versuch++
            val antwort = meldungen.showSnackbar(
                tx(R.string.aus_weiterschauen_entfernt, item.kartenTitel),
                actionLabel = tx(R.string.rueckgaengig),
                withDismissAction = false,
                duration = SnackbarDuration.Short)
            if (antwort == SnackbarResult.ActionPerformed) {
                model.abfragen { it.weiterEinblenden(item.id) }.fehler?.let { meldungen.showSnackbar(it) }
                versuch++
            }
        }
    }

    val dichte = androidx.compose.ui.platform.LocalDensity.current
    val richtung = androidx.compose.ui.platform.LocalLayoutDirection.current
    val oben = with(dichte) { rand.getTop(this).toDp() }
    val links = with(dichte) { rand.getLeft(this, richtung).toDp() }
    val rechts = with(dichte) { rand.getRight(this, richtung).toDp() }

    val ziehen = rememberPullToRefreshState()
    BoxWithConstraints(Modifier.fillMaxSize()) {
    // Wie hoch das Bild ist: hochkant gut die Hälfte des Fensters, quer
    // höchstens drei Viertel dessen, was über der Leiste bleibt — die erste
    // Reihe schaut darunter hervor.
    val quer = maxWidth > maxHeight
    val hoehe = if (quer) maxHeight * 0.72f else fensterHoehe() * 0.57f
    PullToRefreshBox(isRefreshing = zieht, onRefresh = { zieht = true; versuch++ }, state = ziehen,
                     indicator = {
                         // Unter dem Kopf, nicht hinter der Uhr.
                         PullToRefreshDefaults.Indicator(ziehen, zieht,
                             Modifier.align(Alignment.TopCenter).padding(top = oben + KOPF))
                     },
                     modifier = Modifier.fillMaxSize()) {
    LazyColumn(state = liste, modifier = Modifier.fillMaxSize(), contentPadding = PaddingValues(bottom = 16.dp)) {
        if (erster != null) {
            item(key = "bobcine:hero") {
                // „Ansehen" spielt ab, wie im Browser — bei einer Serie die
                // Folge, an der man ist. Ein Tipp aufs Bild führt zur Titelseite
                // (bei einer Folge zur Serie), ebenso „Mehr Infos".
                // Kurz bevor Schriftzug und Knöpfe unter den Kopf rutschen, blenden sie aus.
                val weg = with(dichte) { 60.dp.toPx() }
                val ende = with(dichte) { (hoehe - oben - KOPF - 68.dp).toPx() }
                val sichtbar = { ((ende - liste.firstVisibleItemScrollOffset) / weg).coerceIn(0f, 1f) }
                Hero(model, erster, hoehe, quer, PaddingValues(start = links, end = rechts, top = oben + KOPF), sichtbar,
                     onClick = { onOpen(erster) }, onAnsehen = {
                    if (erster.kind == "series") {
                        scope.launch {
                            model.fetch { c -> Abspielfolge(c).naechstesInListe(listOf(erster), 0) }
                                ?.let { onPlay(Abspielen(it.titel)) } ?: onOpen(erster)
                        }
                    } else {
                        onPlay(Abspielen(erster))
                    }
                })
            }
        } else {
            item(key = "bobcine:kopfplatz") { Spacer(Modifier.height(oben + KOPF)) }
        }
        // Doppelte Titel in einer Reihe würden die Schlüssel der Liste
        // sprengen — „Zufällig" ist dafür nicht gefeit.
        gefuellt.forEachIndexed { i, row ->
            item(key = "reihe:" + row.key) {
                // In „Weiterschauen" lässt sich eine Karte lange drücken: „Aus
                // „Weiterschauen" entfernen" — das × des Browsers.
                Reihenzeile(model, row.title, row.items, onOpen, links = links, rechts = rechts,
                            onEntfernen = { t: Item -> ausWeiterschauen(t) }.takeIf { row.key == HomeRow.WEITERSCHAUEN })
            }
            if (i == HomeRow.vorDenFilmreihen(gefuellt) - 1 && reihen.isNotEmpty()) {
                item(key = "bobcine:filmreihen") {
                    Column(Modifier.padding(bottom = REIHEN_ABSTAND)) {
                        ReihenTitel(tx(R.string.filmreihen), links, onReihen)
                        KartenReihe {
                            LazyRow(
                                contentPadding = PaddingValues(start = 16.dp + links, end = 16.dp + rechts),
                                horizontalArrangement = Arrangement.spacedBy(KARTEN_ABSTAND),
                            ) {
                                items(reihen.take(12), key = { it.id }) { r -> ReiheKarte(model, r) { onReihe(r) } }
                            }
                        }
                    }
                }
            }
        }
    }
    StateOverlay(loading && rows.isEmpty(), fehler, gefuellt.isEmpty() && !loading && fehler == null,
        if (model.isAdmin) tx(R.string.noch_nichts_da_lege_im)
        else tx(R.string.noch_nichts_da_sobald_der),
        onRetry = { loading = true; fehler = null; versuch++ })
    SnackbarHost(meldungen, Modifier.align(Alignment.BottomCenter).padding(horizontal = 12.dp, vertical = 8.dp))
    }

    // Der Kopf schwebt über dem Bild und bekommt erst beim Scrollen einen
    // dunklen Grund. Der Wert wird nur beim Zeichnen gelesen — sonst baute
    // sich die Seite bei jedem Bild neu auf.
    val halb = with(dichte) { (hoehe * 0.45f).toPx() }
    val deckung = {
        if (erster == null || liste.firstVisibleItemIndex > 0) 1f
        else (liste.firstVisibleItemScrollOffset / halb).coerceIn(0f, 1f)
    }
    HeimKopf(model, deckung, PaddingValues(start = links, end = rechts, top = oben), ungelesen, onDownloads, onNeuigkeiten)
    }
}

/**
 * Schmal über dem Bild: links das Zeichen, rechts Übertragen (nur, wenn ein
 * Gerät da ist), Downloads und Neuigkeiten.
 */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
private fun HeimKopf(model: BobcineViewModel, deckung: () -> Float, rand: PaddingValues,
                     ungelesen: Int, onDownloads: () -> Unit, onNeuigkeiten: () -> Unit) {
    val name = tx(R.string.startseite)
    Row(Modifier.fillMaxWidth()
            .drawBehind {
                // Unten ein kurzer Auslauf statt einer harten Kante.
                val auslauf = 14.dp.toPx()
                val a = deckung()
                drawRect(Bobcine.background, alpha = a)
                drawRect(Brush.verticalGradient(listOf(Bobcine.background, Color.Transparent), size.height, size.height + auslauf),
                         topLeft = Offset(0f, size.height), size = Size(size.width, auslauf), alpha = a)
            }
            .padding(rand).height(KOPF).padding(start = 16.dp, end = 4.dp),
        verticalAlignment = Alignment.CenterVertically) {
        // Für Bildschirmleser bleibt eine Überschrift: Sie sagt, wo man ist.
        Image(painterResource(R.drawable.bobcine_zeichen), contentDescription = null,
              modifier = Modifier.size(28.dp).semantics { heading(); contentDescription = name })
        Spacer(Modifier.weight(1f))
        CastKnopf(model)
        IconButton(onClick = onDownloads) {
            Icon(Icons.Outlined.FileDownload, tx(R.string.downloads), tint = Color.White)
        }
        IconButton(onClick = onNeuigkeiten) {
            if (ungelesen > 0) {
                BadgedBox(badge = {
                    Badge(containerColor = Bobcine.marke, contentColor = Color.White) {
                        Text(if (ungelesen > 9) "9+" else ungelesen.toString())
                    }
                }) {
                    Icon(Icons.Filled.Notifications, tx(R.string.neuigkeiten_x_ungelesen, ungelesen), tint = Color.White)
                }
            } else {
                Icon(Icons.Outlined.Notifications, tx(R.string.neuigkeiten), tint = Color.White)
            }
        }
    }
}

/**
 * Der Titel gross oben: das Bild von Rand zu Rand, unten in die Seite
 * auslaufend; darauf der Schriftzug (oder der Name, höchstens zwei Zeilen),
 * eine Zeile Angaben, „Ansehen" und „Mehr Infos".
 *
 * [hoehe] ist ein Mindestmass: Mit grosser Schrift wächst das Bild mit,
 * statt dass Text über seinen Rand ragt.
 */
@Composable
private fun Hero(model: BobcineViewModel, item: Item, hoehe: Dp, quer: Boolean, rand: PaddingValues,
                 sichtbar: () -> Float,
                 onClick: () -> Unit, onAnsehen: () -> Unit) {
    Box(Modifier.fillMaxWidth().heightIn(min = hoehe).clickableRow(onClick), Alignment.BottomStart) {
        Artwork(model.client.wideUrl(item), "", Modifier.matchParentSize(), corner = 0.dp)
        // Oben ein Schatten, damit Uhr und Symbole auch auf hellem Bild
        // stehen; unten läuft das Bild in die Seite aus.
        Box(Modifier.fillMaxWidth().height(140.dp).align(Alignment.TopCenter)
                .background(Brush.verticalGradient(listOf(Color(0xA6050507), Color.Transparent))))
        Box(Modifier.matchParentSize().background(Brush.verticalGradient(
            0.30f to Color.Transparent, 0.72f to Color(0xB3050507), 1f to Bobcine.background)))
        if (quer) Box(Modifier.matchParentSize().background(Brush.horizontalGradient(
            0f to Color(0x99050507), 0.6f to Color.Transparent)))
        Column(Modifier.graphicsLayer { alpha = sichtbar() }.padding(rand).padding(start = 16.dp, end = 16.dp, bottom = if (quer) 12.dp else 20.dp)
                   .widthIn(max = 460.dp)) {
            // Der Schriftzug, wenn es einen gibt — lädt er nicht, steht der Name da.
            var logoKaputt by remember(item.id) { mutableStateOf(false) }
            val logo = if (!logoKaputt) model.client.logoUrl(item) else null
            if (logo != null) {
                coil.compose.AsyncImage(
                    model = logo, contentDescription = item.title,
                    contentScale = ContentScale.Fit,
                    alignment = Alignment.BottomStart,
                    onError = { logoKaputt = true },
                    // Feste Fläche (siehe TV): sonst zeichnete der Bildlader
                    // den Schriftzug grösser als seinen Platz und schnitt ihn ab.
                    modifier = Modifier.padding(bottom = 8.dp)
                        .size(width = 260.dp, height = if (quer) 60.dp else 84.dp))
            } else {
                Text(item.kartenTitel, fontSize = if (quer) 26.sp else 30.sp, fontWeight = FontWeight.Bold,
                     lineHeight = if (quer) 32.sp else 36.sp, maxLines = 2, overflow = TextOverflow.Ellipsis)
                Spacer(Modifier.height(4.dp))
            }
            val zeile = item.folgenUnterzeile ?: buildList {
                item.jahresText?.let { add(it) }
                item.runtimeMs?.takeIf { it > 0 }?.let { add(Item.duration(it)) }
                if (item.genres.isNotEmpty()) add(item.genres.take(2).joinToString(" · "))
                Titelseite.kachelNote(item)?.let { add(it) }
            }.joinToString(" · ")
            if (zeile.isNotEmpty()) {
                Text(zeile, color = Bobcine.label, fontSize = 14.sp, maxLines = 1, overflow = TextOverflow.Ellipsis)
            }
            Spacer(Modifier.height(if (quer) 10.dp else 16.dp))
            Row(horizontalArrangement = Arrangement.spacedBy(10.dp), verticalAlignment = Alignment.CenterVertically) {
                PrimaryButton(when {
                    item.kind == "series" -> Titelseite.serienText(item)
                    item.naechsteFolge -> tx(R.string.ansehen)
                    else -> Titelseite.abspielText(item)
                }, modifier = Modifier.weight(1f).heightIn(min = 48.dp), onClick = onAnsehen)
                HeroNebenknopf(tx(R.string.mehr_infos), Modifier.weight(1f).heightIn(min = 48.dp), onClick)
            }
        }
    }
}

/** Neben der Hauptaktion, auf dem Bild: dunkler unterlegt als [QuietButton], damit er auf jedem Bild steht. */
@Composable
private fun HeroNebenknopf(text: String, modifier: Modifier, onClick: () -> Unit) {
    Button(onClick = onClick, modifier = modifier, shape = androidx.compose.foundation.shape.CircleShape,
           colors = ButtonDefaults.buttonColors(containerColor = Color(0xB33A3A42), contentColor = Color.White),
           contentPadding = PaddingValues(horizontal = 16.dp, vertical = 12.dp)) {
        Text(text, fontWeight = FontWeight.SemiBold, maxLines = 1, overflow = TextOverflow.Ellipsis)
    }
}

/** Zwischen zwei Karten und unter einer Reihe. */
internal val KARTEN_ABSTAND = 10.dp
internal val REIHEN_ABSTAND = 20.dp

/** Die Überschrift einer Reihe — mit [onAlle] führt sie weiter. */
@Composable
internal fun ReihenTitel(titel: String, links: Dp = 0.dp, onAlle: (() -> Unit)? = null, alle: String? = null) {
    Row(Modifier.fillMaxWidth()
            .then(if (onAlle != null) Modifier.clickableRow(onAlle).heightIn(min = 48.dp) else Modifier.padding(bottom = 8.dp))
            .padding(start = 16.dp + links, end = 16.dp),
        verticalAlignment = Alignment.CenterVertically) {
        Text(titel, fontSize = 18.sp, fontWeight = FontWeight.SemiBold, maxLines = 1, overflow = TextOverflow.Ellipsis,
             modifier = Modifier.weight(1f, fill = alle != null).semantics { heading() })
        if (onAlle != null) {
            alle?.let { Text(it, fontSize = 14.sp, color = Bobcine.label2) }
            Text("  ›", fontSize = 18.sp, color = Bobcine.label2)
        }
    }
}

/** Eine Reihe von Postern mit Überschrift — auf der Startseite, unter „Ich" und auf der Titelseite. */
@Composable
fun Reihenzeile(model: BobcineViewModel, titel: String, eintraege: List<Item>,
                onOpen: (Item) -> Unit, hier: String? = null,
                links: Dp = 0.dp, rechts: Dp = 0.dp,
                breite: Dp = reihenBreite(),
                // „Alle ›" rechts neben der Überschrift.
                onAlle: (() -> Unit)? = null,
                onEntfernen: ((Item) -> Unit)? = null) {
    Column(Modifier.padding(bottom = REIHEN_ABSTAND)) {
        ReihenTitel(titel, links, onAlle, tx(R.string.alle).takeIf { onAlle != null })
        KartenReihe(breite) {
            LazyRow(
                contentPadding = PaddingValues(start = 16.dp + links, end = 16.dp + rechts),
                horizontalArrangement = Arrangement.spacedBy(KARTEN_ABSTAND),
            ) {
                items(eintraege.distinctBy { it.id }, key = { it.id }) { item ->
                    PosterCard(model, item, onOpen, hervorgehoben = item.id == hier,
                               onEntfernen = onEntfernen?.let { weg -> { weg(item) } })
                }
            }
        }
    }
}
