// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package org.bobcine.app

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.grid.GridCells
import androidx.compose.foundation.lazy.grid.GridItemSpan
import androidx.compose.foundation.lazy.grid.LazyVerticalGrid
import androidx.compose.foundation.lazy.grid.items
import androidx.compose.foundation.lazy.items
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Close
import androidx.compose.material.icons.filled.KeyboardArrowDown
import androidx.compose.material.icons.filled.KeyboardArrowUp
import androidx.compose.material.icons.filled.Search
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.ColorFilter
import androidx.compose.ui.graphics.ColorMatrix
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.style.TextAlign
import coil.compose.AsyncImage
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import org.bobcine.core.*

/**
 * Filmreihen und Listen.
 *
 * Reihen stellt der Server zusammen; hier wird nur gezeigt. Listen stellt
 * jede Person selbst zusammen und teilt sie, wenn sie will. Was andere
 * schauen, kommt auf keiner dieser Seiten vor — nur, was jemand bewusst in
 * eine Liste gelegt hat.
 */

// ---------------------------------------------------------------- Filmreihen

@Composable
fun ReihenScreen(
    model: BobcineViewModel,
    // Eine eigene Sammlung — sie stehen über den Reihen, wenn es welche gibt.
    onSammlung: (Sammlung) -> Unit = {},
    // Der Abstand über dem Inhalt: unter einem [SeitenKopf] keiner — der bringt ihn mit.
    oben: androidx.compose.ui.unit.Dp = 16.dp,
    // Im Reiter „Filme": der Titel der Ansicht, gross wie „Filme" nebenan.
    titel: String? = null,
    // Unter dem Titel, am Telefon quer rechts daneben: „Alle Filme | Filmreihen".
    ansicht: (@Composable () -> Unit)? = null,
    onOpen: (Reihe) -> Unit,
) {
    var reihen by remember { mutableStateOf<List<Reihe>>(emptyList()) }
    var sammlungen by remember { mutableStateOf<List<Sammlung>>(emptyList()) }
    var loading by remember { mutableStateOf(true) }
    var suche by rememberSaveable { mutableStateOf("") }
    var sortierung by rememberSaveable { mutableStateOf(ReihenSortierung.NAME) }
    val zeile = tx(R.string.reihen_zeile, Texte.n(TxN.REIHEN_ANZAHL, reihen.size))
    val gezeigt = remember(reihen, suche, sortierung) { ReihenAuswahl.auswahl(reihen, suche, sortierung) }
    val error by model.error.collectAsStateWithLifecycle()

    LaunchedEffect(Unit) {
        reihen = model.fetch { it.collections() } ?: emptyList()
        loading = false
    }
    // Beiwerk: ohne Sammlungen (älterer Server) bleibt es bei den Reihen.
    LaunchedEffect(Unit) {
        sammlungen = withContext(Dispatchers.IO) { oderNull { model.client.sammlungen() } } ?: emptyList()
    }

    KartenRaster {
    LazyVerticalGrid(
        columns = GridCells.Adaptive(Bobcine.posterWidth),
        contentPadding = PaddingValues(start = 16.dp, top = oben, end = 16.dp, bottom = 16.dp),
        horizontalArrangement = Arrangement.spacedBy(14.dp),
        verticalArrangement = Arrangement.spacedBy(18.dp),
    ) {
        if (titel != null) {
            item(span = { GridItemSpan(maxLineSpan) }, key = "bobcine:titel") {
                val flach = fensterHoehe() < FLACH_UNTER
                Column {
                Row(verticalAlignment = Alignment.CenterVertically) {
                    Column(Modifier.weight(1f)) {
                        Text(titel, fontSize = 28.sp, fontWeight = FontWeight.Bold,
                             modifier = Modifier.semantics { heading() })
                        // Gleich unter dem Titel, wie „13 Titel" nebenan.
                        if (reihen.isNotEmpty()) Text(zeile, color = Bobcine.label2, fontSize = 14.sp)
                    }
                    if (flach) ansicht?.invoke()
                }
                if (!flach && ansicht != null) {
                    Spacer(Modifier.height(8.dp))
                    ansicht()
                }
                }
            }
        }
        if (sammlungen.isNotEmpty()) {
            item(span = { GridItemSpan(maxLineSpan) }, key = "bobcine:sammlungen") {
                Abschnitt(tx(R.string.sammlungen))
            }
            items(sammlungen, key = { "sammlung:" + it.id }) { x -> SammlungKarte(model, x) { onSammlung(x) } }
            item(span = { GridItemSpan(maxLineSpan) }, key = "bobcine:reihen") {
                if (reihen.isNotEmpty()) {
                    Abschnitt(tx(R.string.filmreihen))
                }
            }
        }
        item(span = { GridItemSpan(maxLineSpan) }) {
            if (reihen.isNotEmpty()) {
                Column {
                    if (titel == null) {
                        Text(zeile, color = Bobcine.label2, fontSize = 14.sp)
                        Spacer(Modifier.height(12.dp))
                    }
                    // Suchen und sortieren — wie im Browser (bei 240 Reihen nötig).
                    if (reihen.size >= 2) {
                        OutlinedTextField(
                            value = suche, onValueChange = { suche = it }, singleLine = true,
                            placeholder = { Text(Texte.t(Tx.REIHEN_DURCHSUCHEN), color = Bobcine.label3) },
                            leadingIcon = { Icon(Icons.Filled.Search, null, tint = Bobcine.label3) },
                            trailingIcon = {
                                if (suche.isNotEmpty()) IconButton(onClick = { suche = "" }) {
                                    Icon(Icons.Filled.Close, tx(R.string.leeren), tint = Bobcine.label2)
                                }
                            },
                            shape = androidx.compose.foundation.shape.RoundedCornerShape(12.dp),
                            colors = OutlinedTextFieldDefaults.colors(
                                focusedContainerColor = Bobcine.fill, unfocusedContainerColor = Bobcine.fill,
                                focusedBorderColor = Bobcine.accent, unfocusedBorderColor = Color.Transparent),
                            modifier = Modifier.fillMaxWidth().feldName(Texte.t(Tx.REIHEN_DURCHSUCHEN)))
                        Row(Modifier.padding(top = 6.dp), horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                            ReihenSortierung.entries.forEach { art ->
                                FilterChip(selected = sortierung == art, onClick = { sortierung = art },
                                    label = { Text(art.text, maxLines = 1) },
                                    colors = FilterChipDefaults.filterChipColors(
                                        labelColor = Bobcine.label2, selectedContainerColor = Bobcine.fill,
                                        selectedLabelColor = Bobcine.label))
                            }
                        }
                        if (suche.isNotBlank() && gezeigt.isEmpty()) {
                            Text(Texte.t(Tx.NICHTS_PASST, suche.trim()), color = Bobcine.label2, fontSize = 14.sp,
                                 modifier = Modifier.padding(top = 8.dp))
                        }
                    }
                }
            }
        }
        items(gezeigt, key = { it.id }) { reihe -> ReiheKarte(model, reihe) { onOpen(reihe) } }
    }
    }
    StateOverlay(loading && reihen.isEmpty(), error,
        reihen.isEmpty() && sammlungen.isEmpty() && !loading,
        tx(R.string.noch_keine_reihen_bobcine_erkennt))
}

/** Eine eigene Sammlung als Karte: ihr eigenes Bild, sonst das des ersten Titels. */
@Composable
fun SammlungKarte(model: BobcineViewModel, sammlung: Sammlung, onClick: () -> Unit) {
    Column(Modifier.kartenBreite().clickableRow(onClick)) {
        Artwork(
            model.client.sammlungBildUrl(sammlung), sammlung.name,
            Modifier.kartenBild())
        Spacer(Modifier.height(7.dp))
        Text(sammlung.name, fontSize = 14.sp, maxLines = 1, overflow = TextOverflow.Ellipsis)
        Text(sammlung.anzahlText, fontSize = 12.sp, color = Bobcine.label2, maxLines = 1)
    }
}

/**
 * Eine eigene Sammlung: Name, Anzahl, Beschreibung, darunter die Titel in
 * der Reihenfolge, die die Verwaltung gewählt hat. Zusammenstellen geht
 * nur im Browser.
 */
@Composable
fun SammlungScreen(
    model: BobcineViewModel,
    sammlungId: String,
    onBack: () -> Unit,
    onOpen: (Item) -> Unit,
) {
    var sammlung by remember(sammlungId) { mutableStateOf<Sammlung?>(null) }
    var loading by remember(sammlungId) { mutableStateOf(true) }
    var reload by remember { mutableStateOf(0) }
    val error by model.error.collectAsStateWithLifecycle()

    LaunchedEffect(sammlungId, reload) {
        sammlung = model.fetch { it.sammlung(sammlungId) }
        loading = false
    }

    val x = sammlung
    if (x == null) {
        Column(Modifier.fillMaxSize().padding(start = 16.dp, top = SEITE_OBEN, end = 16.dp)) {
            ZurueckKnopf(onBack)
            StateOverlay(loading, error, onRetry = { reload++ })
        }
        return
    }

    KartenRaster {
    LazyVerticalGrid(
        columns = GridCells.Adaptive(Bobcine.posterWidth),
        contentPadding = SeitenRand,
        horizontalArrangement = Arrangement.spacedBy(14.dp),
        verticalArrangement = Arrangement.spacedBy(18.dp),
    ) {
        item(span = { GridItemSpan(maxLineSpan) }) {
            Column {
                SeitenKopf(x.name, onBack, x.anzahlText)
                x.beschreibung?.let {
                    Text(it, color = Bobcine.label, fontSize = 15.sp, lineHeight = 22.sp)
                }
            }
        }
        items(x.items, key = { it.id }) { titel -> PosterCard(model, titel, onOpen) }
    }
    }
}

/** Eine Filmreihe als Karte: ihr eigenes Poster, sonst das des ersten Films. */
@Composable
fun ReiheKarte(model: BobcineViewModel, reihe: Reihe, onClick: () -> Unit) {
    Column(Modifier.kartenBreite().clickableRow(onClick)) {
        Artwork(
            model.client.reiheBildUrl(reihe), reihe.name,
            Modifier.kartenBild())
        Spacer(Modifier.height(7.dp))
        Text(reihe.name, fontSize = 14.sp, maxLines = 1, overflow = TextOverflow.Ellipsis)
        Text(reihe.anzahlText, fontSize = 12.sp, color = Bobcine.label2, maxLines = 1)
    }
}

@Composable
fun ReiheScreen(
    model: BobcineViewModel,
    reiheId: String,
    onBack: () -> Unit,
    onOpen: (Item) -> Unit,
    // „Ansehen" oder „Weiter mit …": der erste Film, der noch nicht gesehen ist.
    onPlay: (Item) -> Unit = {},
) {
    var reihe by remember(reiheId) { mutableStateOf<Reihe?>(null) }
    var loading by remember(reiheId) { mutableStateOf(true) }
    var reload by remember { mutableStateOf(0) }
    val error by model.error.collectAsStateWithLifecycle()

    LaunchedEffect(reiheId, reload) {
        reihe = model.fetch { it.collection(reiheId) }
        loading = false
    }

    // Fehlende Filme wünschen: was gerade geschickt wird, was gewünscht
    // ist (sofort „Gewünscht", ohne die Reihe neu zu laden), was schon da
    // ist (409) und was nicht klappte — je TMDb-Kennung.
    val scope = rememberCoroutineScope()
    var laeuft by remember(reiheId) { mutableStateOf(setOf<Long>()) }
    var gewuenscht by remember(reiheId) { mutableStateOf(mapOf<Long, WunschStand>()) }
    var schonDa by remember(reiheId) { mutableStateOf(mapOf<Long, SchonDa>()) }
    var meldung by remember(reiheId) { mutableStateOf(mapOf<Long, String>()) }

    fun wuenschen(f: FehlenderFilm) {
        if (f.tmdbId in laeuft) return
        laeuft = laeuft + f.tmdbId
        meldung = meldung - f.tmdbId
        scope.launch {
            try {
                val a = withContext(Dispatchers.IO) {
                    model.client.wuenschen(f.titel, f.jahr, art = "movie", tmdbId = f.tmdbId,
                                           originaltitel = f.originaltitel)
                }
                a.wunsch?.let { w ->
                    gewuenscht = gewuenscht + (f.tmdbId to WunschStand.aus(w))
                    meldung = meldung + (f.tmdbId to w.rueckmeldung)
                }
                a.schonDa?.let { schonDa = schonDa + (f.tmdbId to it) }
            } catch (e: BobcineException.SignedOut) {
                model.fetch<Unit> { throw e }
            } catch (e: BobcineException) {
                meldung = meldung + (f.tmdbId to (e.message ?: Texte.t(Tx.FEHLER_ALLGEMEIN)))
            } finally {
                laeuft = laeuft - f.tmdbId
            }
        }
    }

    val r = reihe
    if (r == null) {
        Column(Modifier.fillMaxSize().padding(start = 16.dp, top = SEITE_OBEN, end = 16.dp)) {
            ZurueckKnopf(onBack)
            StateOverlay(loading, error, onRetry = { reload++ })
        }
        return
    }

    Box(Modifier.fillMaxSize()) {
        KartenRaster {
        LazyVerticalGrid(
            columns = GridCells.Adaptive(Bobcine.posterWidth),
            contentPadding = SeitenRand,
            horizontalArrangement = Arrangement.spacedBy(14.dp),
            verticalArrangement = Arrangement.spacedBy(18.dp),
        ) {
            item(span = { GridItemSpan(maxLineSpan) }) {
                Column {
                    // Mit eigenem Hintergrund der Reihe wird daraus ein Kopf
                    // wie bei einem Film; ohne bleibt es der Kopf jeder Unterseite.
                    if (r.backdrop != null) {
                        // Der Pfeil über dem Bild, nicht darauf: an derselben
                        // Stelle wie auf jeder Unterseite, und auf einem
                        // hellen Bild bliebe er sonst unsichtbar.
                        ZurueckKnopf(onBack)
                        Artwork(model.client.reiheBildUrl(r, breit = true), r.name,
                                Modifier.fillMaxWidth().aspectRatio(16f / 9f))
                        Spacer(Modifier.height(12.dp))
                        Text(r.name, fontSize = 28.sp, fontWeight = FontWeight.Bold, lineHeight = 34.sp,
                             modifier = Modifier.semantics { heading() })
                        Text(r.unterzeile, color = Bobcine.label2, fontSize = 14.sp, modifier = Modifier.padding(top = 2.dp))
                    } else {
                        SeitenKopf(r.name, onBack, r.unterzeile)
                    }
                    r.naechster?.let { n ->
                        if (r.backdrop != null) Spacer(Modifier.height(14.dp))
                        PrimaryButton(r.abspielText, spielt = true) { onPlay(n) }
                    }
                    r.overview?.takeIf { it.isNotBlank() }?.let {
                        Spacer(Modifier.height(10.dp))
                        Text(it, color = Bobcine.label, fontSize = 15.sp, lineHeight = 22.sp)
                    }
                }
            }
            // In der Reihenfolge, die der Server vorgibt — die der Reihe.
            // Dazwischen, was der TMDb-Sammlung nach fehlt (Issue #3).
            items(r.eintraege, key = { it.schluessel }) { eintrag ->
                when (eintrag) {
                    is ReihenEintrag.Vorhanden -> PosterCard(model, eintrag.item, onOpen)
                    is ReihenEintrag.Fehlt -> {
                        val f = eintrag.film
                        FehlendKarte(
                            model, f,
                            wunsch = gewuenscht[f.tmdbId] ?: f.wunsch,
                            schonDa = schonDa[f.tmdbId],
                            laeuft = f.tmdbId in laeuft,
                            meldung = meldung[f.tmdbId],
                            onWuenschen = { wuenschen(f) },
                            onAnsehen = { id ->
                                scope.launch { model.fetch { it.item(id) }?.item?.let(onOpen) }
                            },
                        )
                    }
                }
            }
        }
        }
    }
}

/**
 * Ein Film der Reihe, der in der Mediathek fehlt: blasser und ohne Farbe,
 * darunter „Nicht vorhanden" oder „Erscheint am …" und „Wünschen" — oder,
 * ist er schon gewünscht, der Stand. Abspielen lässt er sich nicht.
 */
@Composable
internal fun FehlendKarte(
    model: BobcineViewModel,
    film: FehlenderFilm,
    wunsch: WunschStand?,
    schonDa: SchonDa?,
    laeuft: Boolean,
    meldung: String?,
    onWuenschen: () -> Unit,
    onAnsehen: (String) -> Unit,
    // Eine Zeile mehr unter dem Titel — auf der Personenseite die Rolle.
    zusatz: String? = null,
) {
    val beschreibung = listOfNotNull(film.titelZeile, zusatz, film.hinweis).joinToString(", ")
    Column(Modifier.kartenBreite()
        .semantics(mergeDescendants = true) { contentDescription = beschreibung }) {
        Box(
            Modifier.kartenBild()
                .clip(RoundedCornerShape(Bobcine.corner))
                .background(Brush.linearGradient(listOf(Color(0xFF1C1C21), Color(0xFF0D0D10))))
                .border(1.dp, Bobcine.label3.copy(alpha = 0.25f), RoundedCornerShape(Bobcine.corner)),
            contentAlignment = Alignment.Center,
        ) {
            val url = model.client.fehlendPosterUrl(film)
            if (url == null) {
                Text(film.titel, color = Bobcine.label3, fontSize = 13.sp, fontWeight = FontWeight.SemiBold,
                     textAlign = TextAlign.Center, maxLines = 4, overflow = TextOverflow.Ellipsis,
                     modifier = Modifier.padding(8.dp))
            } else {
                AsyncImage(
                    model = url, contentDescription = null, contentScale = ContentScale.Crop,
                    // Ohne Farbe und blasser: auf einen Blick „nicht da".
                    colorFilter = ColorFilter.colorMatrix(ColorMatrix().apply { setToSaturation(0f) }),
                    alpha = 0.45f,
                    modifier = Modifier.fillMaxSize())
            }
        }
        Spacer(Modifier.height(7.dp))
        Text(film.titel, fontSize = 14.sp, color = Bobcine.label2, maxLines = 1, overflow = TextOverflow.Ellipsis)
        zusatz?.let { Text(it, fontSize = 12.sp, color = Bobcine.label3, maxLines = 1, overflow = TextOverflow.Ellipsis) }
        Text(film.hinweis, fontSize = 12.sp, color = Bobcine.label3, maxLines = 1, overflow = TextOverflow.Ellipsis)
        Spacer(Modifier.height(6.dp))
        when {
            schonDa != null -> {
                Text(schonDa.satz, fontSize = 12.sp, color = Bobcine.label2, maxLines = 3, overflow = TextOverflow.Ellipsis)
                Spacer(Modifier.height(4.dp))
                QuietButton(Texte.t(Tx.ANSEHEN)) { onAnsehen(schonDa.itemId) }
            }
            wunsch != null -> {
                Text("✓ " + wunsch.text, fontSize = 13.sp, color = Bobcine.good, fontWeight = FontWeight.SemiBold,
                     maxLines = 2, overflow = TextOverflow.Ellipsis)
                meldung?.let { Text(it, fontSize = 12.sp, color = Bobcine.label2, maxLines = 2) }
            }
            else -> {
                QuietButton(tx(R.string.wuenschen), enabled = !laeuft) { onWuenschen() }
                meldung?.let { Text(it, fontSize = 12.sp, color = Bobcine.bad, maxLines = 3) }
            }
        }
    }
}

// ---------------------------------------------------------------- Listen

@Composable
fun ListenScreen(model: BobcineViewModel, onOpen: (String) -> Unit) {
    var listen by remember { mutableStateOf<List<Liste>>(emptyList()) }
    var loading by remember { mutableStateOf(true) }
    var neu by remember { mutableStateOf(false) }
    val error by model.error.collectAsStateWithLifecycle()
    val scope = rememberCoroutineScope()

    var reload by remember { mutableStateOf(0) }

    LaunchedEffect(reload) {
        listen = model.fetch { it.playlists() } ?: emptyList()
        loading = false
    }

    val meine = listen.filter { it.meine }
    val geteilte = listen.filter { !it.meine }

    // Unter dem Kopf der Seite (SeitenKopf): oben kein eigener Abstand.
    LazyColumn(contentPadding = PaddingValues(start = 16.dp, end = 16.dp, bottom = 16.dp)) {
        item {
            QuietButton(tx(R.string.neue_liste_2), modifier = Modifier.heightIn(min = 48.dp)) { neu = true }
            Spacer(Modifier.height(18.dp))
            // Noch keine: gleich hier sagen, statt mitten auf der leeren Seite.
            if (!loading && listen.isEmpty() && error == null) {
                Text(tx(R.string.noch_keine_listen_leg_eine), color = Bobcine.label2, fontSize = 15.sp)
            }
        }
        if (meine.isNotEmpty()) {
            item { Abschnitt(tx(R.string.meine_listen)) }
            items(meine, key = { it.id }) { l -> ListenZeile(model, l) { onOpen(l.id) } }
        }
        if (geteilte.isNotEmpty()) {
            item {
                Spacer(Modifier.height(18.dp))
                Abschnitt(tx(R.string.im_haushalt_geteilt))
            }
            items(geteilte, key = { it.id }) { l -> ListenZeile(model, l) { onOpen(l.id) } }
        }
        item {
            Text(tx(R.string.eine_liste_sieht_nur_wer),
                 color = Bobcine.label3, fontSize = 12.sp, modifier = Modifier.padding(top = 18.dp))
        }
    }
    StateOverlay(loading && listen.isEmpty(), error.takeIf { listen.isEmpty() }, false, onRetry = { loading = true; reload++ })

    if (neu) {
        NameDialog(tx(R.string.neue_liste_2), "", tx(R.string.anlegen), onDismiss = { neu = false }) { name ->
            neu = false
            scope.launch {
                // Gleich hinein in die neue Liste — dort geht es weiter.
                val angelegt = model.fetch { it.createPlaylist(name) }
                if (angelegt != null) onOpen(angelegt.id)
            }
        }
    }
}

@Composable
private fun ListenZeile(model: BobcineViewModel, liste: Liste, onClick: () -> Unit) {
    Row(
        Modifier.fillMaxWidth().padding(vertical = 6.dp).clickableRow(onClick),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        val erster = liste.vorschau.firstOrNull()
        Artwork(erster?.let { model.client.posterUrl(it) }, liste.name,
                Modifier.width(56.dp).height(84.dp), corner = 8.dp)
        Spacer(Modifier.width(12.dp))
        Column(Modifier.weight(1f)) {
            Text(liste.name, fontSize = 16.sp, maxLines = 1, overflow = TextOverflow.Ellipsis)
            Text(
                buildList {
                    add(liste.anzahlText)
                    if (!liste.meine) add(tx(R.string.von_x, liste.von.name))
                    else if (liste.gemeinsam) add(tx(R.string.liste_gemeinsam_zeile))
                    else if (liste.geteilt) add(tx(R.string.im_haushalt_sichtbar))
                }.joinToString(" · "),
                fontSize = 13.sp, color = Bobcine.label2, maxLines = 1)
        }
        if (!liste.meine) Avatar(liste.von.initial, liste.von.avatar, 26.dp,
                                 model.profilbildUrl(liste.von.id, liste.von.avatar))
    }
}

@Composable
fun ListeScreen(
    model: BobcineViewModel,
    listeId: String,
    onBack: () -> Unit,
    onOpen: (Item) -> Unit,
    // Name der Liste, alle Einträge und was davon zuerst läuft.
    onPlay: (String, List<Item>, AmStueck.Naechstes) -> Unit,
) {
    var liste by remember(listeId) { mutableStateOf<Liste?>(null) }
    var sucht by remember { mutableStateOf(false) }
    var nichtsSpielbar by remember(listeId) { mutableStateOf(false) }
    val scope = rememberCoroutineScope()
    var loading by remember(listeId) { mutableStateOf(true) }
    var reload by remember { mutableStateOf(0) }
    var umbenennen by remember { mutableStateOf(false) }
    var loeschen by remember { mutableStateOf(false) }
    val error by model.error.collectAsStateWithLifecycle()

    LaunchedEffect(listeId, reload) {
        liste = model.fetch { it.playlist(listeId) }
        loading = false
    }

    val l = liste
    if (l == null) {
        Column(Modifier.fillMaxSize().padding(start = 16.dp, top = SEITE_OBEN, end = 16.dp)) {
            ZurueckKnopf(onBack)
            StateOverlay(loading, error, onRetry = { reload++ })
        }
        return
    }

    /** Einen Titel um [schritt] verschieben — sofort sichtbar, dann zum Server. */
    fun verschieben(index: Int, schritt: Int) {
        val ziel = index + schritt
        if (ziel < 0 || ziel >= l.items.size) return
        val neu = l.items.toMutableList()
        val titel = neu.removeAt(index)
        neu.add(ziel, titel)
        liste = l.copy(items = neu)
        model.send(onDone = { reload++ }) { it.orderPlaylist(l.id, neu.map { t -> t.id }) }
    }

    // Abspielen spielt die ganze Liste am Stück, von oben nach unten. Eine
    // Serie steht dabei für ihre erste Folge, die noch offen ist. Was das
    // erste Abspielbare ist, weiss erst der Server — darum wird gefragt,
    // bevor der Player aufgeht.
    fun abspielen() {
        if (sucht) return
        sucht = true
        nichtsSpielbar = false
        scope.launch {
            val eintraege = l.items
            // Nur wenn der Server geantwortet hat, heisst null wirklich
            // „nichts abspielbar" — sonst steht der Fehler schon da.
            var beantwortet = false
            val erstes = model.fetch { c ->
                Abspielfolge(c).naechstesInListe(eintraege, 0).also { beantwortet = true }
            }
            sucht = false
            if (erstes != null) onPlay(l.name, eintraege, erstes)
            else if (beantwortet) nichtsSpielbar = true
        }
    }

    LazyColumn(contentPadding = PaddingValues(bottom = 32.dp)) {
        item {
            Column(Modifier.padding(start = 16.dp, top = SEITE_OBEN, end = 16.dp)) {
                SeitenKopf(l.name, onBack,
                           if (l.meine) l.anzahlText else tx(R.string.x_von_x_2, l.anzahlText, l.von.name))
                Spacer(Modifier.height(2.dp))
                Row(horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                    if (l.items.isNotEmpty()) {
                        PrimaryButton(tx(R.string.abspielen), enabled = !sucht, spielt = true) { abspielen() }
                    }
                    if (l.meine) QuietButton(tx(R.string.umbenennen)) { umbenennen = true }
                }
                if (nichtsSpielbar) {
                    Text(tx(R.string.in_dieser_liste_ist_nichts),
                         color = Bobcine.label2, fontSize = 13.sp,
                         modifier = Modifier.padding(top = 8.dp))
                }
            }
        }

        // Freigabe und Löschen nur für die Person, die die Liste angelegt hat.
        if (l.meine) {
            item {
                Spacer(Modifier.height(10.dp))
                SettingSwitch(tx(R.string.im_haushalt_zeigen), l.geteilt) { an ->
                    liste = l.copy(geteilt = an, gemeinsam = l.gemeinsam && an)
                    model.send(onDone = { reload++ }) {
                        // Wer die Freigabe zurücknimmt, nimmt auch das
                        // Mitschreiben zurück — sonst bliebe es stehen und
                        // käme beim nächsten Teilen unbemerkt wieder.
                        if (an) it.updatePlaylist(l.id, geteilt = true)
                        else it.updatePlaylist(l.id, geteilt = false, gemeinsam = false)
                    }
                }
                SettingSwitch(tx(R.string.alle_duerfen_mitschreiben), l.gemeinsam) { an ->
                    // Mitschreiben heisst auch: sichtbar. Das regelt der Server.
                    liste = l.copy(gemeinsam = an, geteilt = l.geteilt || an)
                    model.send(onDone = { reload++ }) { it.updatePlaylist(l.id, gemeinsam = an) }
                }
                Text(
                    tx(R.string.geteilt_sehen_die_anderen_im),
                    color = Bobcine.label3, fontSize = 12.sp,
                    modifier = Modifier.padding(horizontal = 16.dp, vertical = 6.dp))
            }
        }

        if (l.items.isEmpty()) {
            item {
                Text(
                    if (l.darfAendern) tx(R.string.noch_leer_auf_der_seite)
                    else tx(R.string.diese_liste_ist_noch_leer),
                    color = Bobcine.label2,
                    modifier = Modifier.padding(16.dp))
            }
        }

        items(l.items.size, key = { l.items[it].id }) { index ->
            val titel = l.items[index]
            Row(
                Modifier.fillMaxWidth().clickableRow { onOpen(titel) }
                    .padding(horizontal = 16.dp, vertical = 6.dp),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                Artwork(model.client.posterUrl(titel), titel.title,
                        Modifier.width(56.dp).height(84.dp), corner = 8.dp)
                Spacer(Modifier.width(12.dp))
                Column(Modifier.weight(1f)) {
                    Text(titel.title, fontSize = 15.sp, maxLines = 1,
                         overflow = TextOverflow.Ellipsis)
                    titel.jahresText?.let {
                        Text(it, fontSize = 13.sp, color = Bobcine.label2)
                    }
                    // Wer etwas hineingelegt hat, zählt nur, wo mehrere
                    // mitschreiben — in der eigenen Liste war es ohnehin man selbst.
                    if (l.gemeinsam || !l.meine) {
                        titel.hinzugefuegtVon?.let {
                            Text(tx(R.string.von_x, it), fontSize = 12.sp, color = Bobcine.label3)
                        }
                    }
                }
                if (l.darfAendern) {
                    IconButton(onClick = { verschieben(index, -1) }, enabled = index > 0) {
                        Icon(Icons.Filled.KeyboardArrowUp, tx(R.string.nach_oben),
                             tint = if (index > 0) Bobcine.label2 else Bobcine.label3)
                    }
                    IconButton(onClick = { verschieben(index, 1) },
                               enabled = index < l.items.size - 1) {
                        Icon(Icons.Filled.KeyboardArrowDown, tx(R.string.nach_unten),
                             tint = if (index < l.items.size - 1) Bobcine.label2 else Bobcine.label3)
                    }
                    IconButton(onClick = {
                        liste = l.copy(items = l.items.filter { it.id != titel.id },
                                       anzahl = (l.anzahl - 1).coerceAtLeast(0))
                        model.send(onDone = { reload++ }) {
                            it.removeFromPlaylist(l.id, titel.id)
                        }
                    }) {
                        Icon(Icons.Filled.Close, tx(R.string.aus_der_liste_nehmen), tint = Bobcine.label2)
                    }
                }
            }
        }

        if (l.meine) {
            item {
                Spacer(Modifier.height(22.dp))
                ListItem(
                    headlineContent = { Text(tx(R.string.liste_loeschen), color = Bobcine.bad) },
                    colors = ListItemDefaults.colors(containerColor = Bobcine.background),
                    modifier = Modifier.clickableRow { loeschen = true })
            }
        }
    }

    if (umbenennen) {
        NameDialog(tx(R.string.liste_umbenennen), l.name, tx(R.string.sichern),
                   onDismiss = { umbenennen = false }) { name ->
            umbenennen = false
            liste = l.copy(name = name)
            model.send(onDone = { reload++ }) { it.updatePlaylist(l.id, name = name) }
        }
    }

    if (loeschen) {
        AlertDialog(
            onDismissRequest = { loeschen = false },
            title = { Text(tx(R.string.x_loeschen, l.name)) },
            text = {
                Text(if (l.geteilt) tx(R.string.die_liste_verschwindet_auch_bei)
                     else tx(R.string.die_filme_selbst_bleiben))
            },
            confirmButton = {
                TextButton(onClick = {
                    loeschen = false
                    model.send(onDone = onBack) { it.deletePlaylist(l.id) }
                }) { Text(tx(R.string.loeschen), color = Bobcine.bad) }
            },
            dismissButton = {
                TextButton(onClick = { loeschen = false }) { Text(tx(R.string.abbrechen)) }
            },
            containerColor = Color(0xFF16161A))
    }
}

// ---------------------------------------------------------------- Zur Liste

/**
 * Von der Titelseite aus: in welchen Listen der Titel liegt, mit einem
 * Haken. Ein Tipp legt ihn hinein oder nimmt ihn heraus. Angeboten werden
 * nur Listen, in die diese Person schreiben darf.
 */
@Composable
fun ZurListeDialog(model: BobcineViewModel, itemId: String, onDismiss: () -> Unit) {
    var listen by remember(itemId) { mutableStateOf<List<Liste>?>(null) }
    var reload by remember { mutableStateOf(0) }
    var neu by remember { mutableStateOf(false) }

    LaunchedEffect(itemId, reload) {
        listen = (model.fetch { it.playlists(itemId) } ?: emptyList()).filter { it.darfAendern }
    }

    if (neu) {
        NameDialog(tx(R.string.neue_liste_2), "", tx(R.string.anlegen), onDismiss = { neu = false }) { name ->
            neu = false
            model.send(onDone = { reload++ }) {
                val angelegt = it.createPlaylist(name)
                it.addToPlaylist(angelegt.id, itemId)
            }
        }
        return
    }

    AlertDialog(
        onDismissRequest = onDismiss,
        title = { Text(tx(R.string.zur_liste)) },
        text = {
            val alle = listen
            if (alle == null) {
                Box(Modifier.fillMaxWidth().height(80.dp), Alignment.Center) {
                    CircularProgressIndicator(color = Bobcine.label2)
                }
            } else {
                // Eine einfache Spalte statt LazyColumn: im Dialog misst
                // Compose den Inhalt vorab aus, und das kann LazyColumn nicht.
                // Es sind ohnehin nur eine Handvoll Listen.
                Column(Modifier.heightIn(max = 360.dp).verticalScrollable()) {
                    alle.forEach { l ->
                        ListItem(
                            headlineContent = { Text(l.name) },
                            // Ohne Zeile statt mit leerer: sonst wird jede
                            // eigene Liste grundlos doppelt so hoch.
                            supportingContent = if (l.meine) null else {
                                { Text(tx(R.string.von_x, l.von.name), color = Bobcine.label3) }
                            },
                            trailingContent = {
                                if (l.enthaelt) Text("✓", color = Bobcine.good, fontSize = 18.sp)
                            },
                            colors = ListItemDefaults.colors(containerColor = Color.Transparent),
                            modifier = Modifier.clickableRow {
                                // Gleich umschalten, damit der Haken nicht auf
                                // den Server warten muss; danach neu laden.
                                listen = alle.map {
                                    if (it.id == l.id) it.copy(enthaelt = !l.enthaelt) else it
                                }
                                model.send(onDone = { reload++ }) {
                                    if (l.enthaelt) it.removeFromPlaylist(l.id, itemId)
                                    else it.addToPlaylist(l.id, itemId)
                                }
                            })
                    }
                    ListItem(
                        headlineContent = { Text(tx(R.string.neue_liste), color = Bobcine.accent) },
                        colors = ListItemDefaults.colors(containerColor = Color.Transparent),
                        modifier = Modifier.clickableRow { neu = true })
                }
            }
        },
        confirmButton = {
            TextButton(onClick = onDismiss) { Text(tx(R.string.fertig)) }
        },
        containerColor = Color(0xFF16161A))
}

// ---------------------------------------------------------------- Bausteine

/** Nach einem Namen fragen — für eine neue Liste und fürs Umbenennen. */
@Composable
private fun NameDialog(
    titel: String,
    vorher: String,
    knopf: String,
    onDismiss: () -> Unit,
    onConfirm: (String) -> Unit,
) {
    var name by remember { mutableStateOf(vorher) }
    AlertDialog(
        onDismissRequest = onDismiss,
        title = { Text(titel) },
        text = { Field(tx(R.string.name), name, { name = it }) },
        confirmButton = {
            TextButton(onClick = { onConfirm(name.trim()) }, enabled = name.isNotBlank()) {
                Text(knopf)
            }
        },
        dismissButton = {
            TextButton(onClick = onDismiss) { Text(tx(R.string.abbrechen)) }
        },
        containerColor = Color(0xFF16161A))
}

@Composable
private fun Abschnitt(titel: String) {
    Text(titel, fontSize = 18.sp, fontWeight = FontWeight.SemiBold,
         modifier = Modifier.padding(bottom = 6.dp))
}
