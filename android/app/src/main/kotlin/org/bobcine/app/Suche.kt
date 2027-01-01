// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package org.bobcine.app

import androidx.activity.compose.BackHandler
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.lazy.LazyRow
import androidx.compose.foundation.lazy.grid.GridCells
import androidx.compose.foundation.lazy.grid.GridItemSpan
import androidx.compose.foundation.lazy.grid.LazyVerticalGrid
import androidx.compose.foundation.lazy.grid.items
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.KeyboardActions
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Close
import androidx.compose.material.icons.filled.History
import androidx.compose.material.icons.filled.Search
import androidx.compose.material.icons.outlined.PlayCircle
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.runtime.saveable.rememberSaveable
import kotlinx.coroutines.launch
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.focus.FocusRequester
import androidx.compose.ui.focus.focusRequester
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.platform.LocalFocusManager
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import coil.compose.AsyncImage
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.delay
import kotlinx.coroutines.withContext
import org.bobcine.core.*

/**
 * Die Suche — und was dahinter liegt.
 *
 * Der Server deutet die Eingabe: „Komödie 90er" wird zu Genre und
 * Jahrzehnt, „Filme mit Tom Hanks" zu einer Person. Darum stehen über den
 * Titeln die Personen (rund, mit Bild oder Anfangsbuchstabe) und die
 * passenden Genres, und über dem Raster eine Zeile, die sagt, was gesucht
 * wurde: „12 Treffer · mit Tom Hanks · 1990–1999".
 *
 * Hinter einer Person liegt „alles mit …", hinter einem Genre das Raster
 * der Filme damit. Beides sind Abfragen an /items — kein Verlauf, nichts
 * über andere.
 */

val SUCH_PLATZHALTER: String get() = tx(R.string.titel_schauspieler_genre_jahr)

/**
 * Der Reiter „Suche": oben das Feld. Leer steht darunter, was man zuletzt
 * gesucht hat, und „Empfohlen"; getippt die Treffer.
 *
 * [feldRuf] zählt hoch, wenn jemand noch einmal auf den Reiter tippt —
 * dann geht die Tastatur auf. Von selbst nicht: Wer herkommt, will oft
 * nur eine alte Suche antippen, und die Tastatur läge darüber.
 */
@Composable
fun SuchScreen(
    model: BobcineViewModel,
    feldRuf: Int,
    onOpen: (Item) -> Unit,
    onPlay: (Abspielen) -> Unit,
    onPerson: (String) -> Unit,
    onGenre: (String) -> Unit,
    onReihe: (Reihe) -> Unit = {},
    onSammlung: (Sammlung) -> Unit = {},
) {
    var eingabe by rememberSaveable { mutableStateOf("") }
    var ergebnis by remember { mutableStateOf<Suchergebnis?>(null) }
    var sucht by remember { mutableStateOf(false) }
    var fehler by remember { mutableStateOf<String?>(null) }
    var versuch by remember { mutableStateOf(0) }
    val feld = remember { FocusRequester() }
    val fokus = LocalFocusManager.current
    val verlauf by model.suchverlauf.collectAsStateWithLifecycle()

    LaunchedEffect(Unit) { model.suchverlaufLaden() }
    var zuletztGerufen by rememberSaveable { mutableStateOf(feldRuf) }
    LaunchedEffect(feldRuf) {
        if (feldRuf != zuletztGerufen) {
            zuletztGerufen = feldRuf
            runCatching { feld.requestFocus() }
        }
    }

    // Erst suchen, wenn das Tippen kurz ruht — sonst eine Anfrage je Taste.
    LaunchedEffect(eingabe, versuch) {
        val q = eingabe.trim()
        if (q.isEmpty()) {
            ergebnis = null
            sucht = false
            fehler = null
            return@LaunchedEffect
        }
        sucht = true
        delay(250)
        val antwort = model.abfragen { it.search(q) }
        ergebnis = antwort.wert
        fehler = antwort.fehler
        sucht = false
    }

    // In den Verlauf kommt, was wirklich gesucht wurde: die Suchtaste
    // gedrückt oder einen Treffer geöffnet — nicht jeder Buchstabe.
    fun gemerkt(weiter: () -> Unit) {
        model.sucheMerken(eingabe)
        fokus.clearFocus()
        weiter()
    }
    BackHandler(enabled = eingabe.isNotEmpty()) { eingabe = "" }

    Column(Modifier.fillMaxSize()) {
        // Der Titel wie in den anderen Reitern — am Telefon quer nicht, dort zählt jede Zeile.
        if (fensterHoehe() >= FLACH_UNTER) {
            Text(tx(R.string.suche), fontSize = 28.sp, fontWeight = FontWeight.Bold,
                 modifier = Modifier.padding(start = 16.dp, top = 16.dp).semantics { heading() })
        }
        OutlinedTextField(
            value = eingabe,
            onValueChange = { eingabe = it },
            singleLine = true,
            placeholder = {
                Text(SUCH_PLATZHALTER, color = Bobcine.label3, maxLines = 1, overflow = TextOverflow.Ellipsis)
            },
            leadingIcon = { Icon(Icons.Filled.Search, null, tint = Bobcine.label3) },
            trailingIcon = {
                if (eingabe.isNotEmpty()) {
                    IconButton(onClick = { eingabe = "" }) {
                        Icon(Icons.Filled.Close, tx(R.string.leeren), tint = Bobcine.label2)
                    }
                }
            },
            keyboardOptions = KeyboardOptions(imeAction = ImeAction.Search),
            keyboardActions = KeyboardActions(onSearch = {
                if (eingabe.isNotBlank()) model.sucheMerken(eingabe)
                fokus.clearFocus()
            }),
            shape = RoundedCornerShape(12.dp),
            colors = OutlinedTextFieldDefaults.colors(
                focusedContainerColor = Bobcine.fill,
                unfocusedContainerColor = Bobcine.fill,
                focusedBorderColor = Bobcine.accent,
                unfocusedBorderColor = Color.Transparent,
            ),
            modifier = Modifier.fillMaxWidth().padding(horizontal = 16.dp, vertical = 8.dp).focusRequester(feld)
                .feldName(SUCH_PLATZHALTER),
        )

        val q = eingabe.trim()
        val e = ergebnis
        // Die Tastatur liegt über dem Reiter — ihr Platz fehlt sonst am Ende.
        Box(Modifier.fillMaxSize().imePadding()) {
            when {
                q.isEmpty() -> SuchStart(model, verlauf, onSuche = { eingabe = it; model.sucheMerken(it); fokus.clearFocus() },
                                         onOpen = onOpen, onPlay = onPlay)
                e == null -> StateOverlay(sucht, fehler, onRetry = { fehler = null; versuch++ })
                else -> Suchergebnisse(model, q, e,
                    onOpen = { gemerkt { onOpen(it) } }, onPerson = { gemerkt { onPerson(it) } },
                    onGenre = { gemerkt { onGenre(it) } }, onReihe = { gemerkt { onReihe(it) } },
                    onSammlung = { gemerkt { onSammlung(it) } })
            }
        }
    }
}

/** Die leere Suchseite: „Zuletzt gesucht" und „Empfohlen". */
@Composable
private fun SuchStart(
    model: BobcineViewModel,
    verlauf: List<String>,
    onSuche: (String) -> Unit,
    onOpen: (Item) -> Unit,
    onPlay: (Abspielen) -> Unit,
) {
    // Die Reihen der Startseite, die ohnehin schon da sind; sonst einmal holen.
    var empfohlen by remember { mutableStateOf(Suchempfehlung.aus(model.startseite?.reihen ?: emptyList())) }
    LaunchedEffect(Unit) {
        if (empfohlen.isEmpty()) model.abfragen { it.home() }.wert?.let { empfohlen = Suchempfehlung.aus(it) }
    }
    var beitreten by remember { mutableStateOf(false) }
    val scope = rememberCoroutineScope()
    fun abspielen(item: Item) {
        if (item.kind != "series") { onPlay(Abspielen(item)); return }
        scope.launch {
            model.fetch { c -> Abspielfolge(c).naechstesInListe(listOf(item), 0) }
                ?.let { onPlay(Abspielen(it.titel)) } ?: onOpen(item)
        }
    }

    LazyVerticalGrid(columns = GridCells.Adaptive(340.dp),
                     contentPadding = PaddingValues(bottom = 24.dp),
                     modifier = Modifier.fillMaxSize()) {
        item(key = "bobcine:hinweis", span = { GridItemSpan(maxLineSpan) }) {
            Text(tx(R.string.suchhinweis), color = Bobcine.label2, fontSize = 14.sp,
                 modifier = Modifier.padding(start = 16.dp, end = 16.dp, bottom = 10.dp))
        }
        if (verlauf.isNotEmpty()) {
            item(key = "bobcine:zuletzt", span = { GridItemSpan(maxLineSpan) }) {
                Row(Modifier.padding(start = 16.dp, end = 4.dp), verticalAlignment = Alignment.CenterVertically) {
                    Text(tx(R.string.zuletzt_gesucht), fontSize = 18.sp, fontWeight = FontWeight.SemiBold,
                         modifier = Modifier.weight(1f).semantics { heading() })
                    TextButton(onClick = { model.suchverlaufLeeren() }) {
                        Text(tx(R.string.suchverlauf_loeschen), color = Bobcine.label2)
                    }
                }
            }
            // Je eine ganze Zeile, auch am Tablet: Das × steht dann unter „Verlauf löschen".
            items(verlauf, key = { "suche:$it" }, span = { GridItemSpan(maxLineSpan) }) { alt ->
                Row(Modifier.fillMaxWidth().clickableRow { onSuche(alt) }.padding(start = 16.dp, end = 4.dp),
                    verticalAlignment = Alignment.CenterVertically) {
                    Icon(Icons.Filled.History, null, tint = Bobcine.label3, modifier = Modifier.size(20.dp))
                    Spacer(Modifier.width(14.dp))
                    Text(alt, fontSize = 16.sp, maxLines = 1, overflow = TextOverflow.Ellipsis,
                         modifier = Modifier.weight(1f))
                    IconButton(onClick = { model.sucheVergessen(alt) }) {
                        Icon(Icons.Filled.Close, tx(R.string.x_aus_dem_verlauf, alt), tint = Bobcine.label3,
                             modifier = Modifier.size(18.dp))
                    }
                }
            }
        }
        if (empfohlen.isNotEmpty()) {
            item(key = "bobcine:empfohlen", span = { GridItemSpan(maxLineSpan) }) {
                Text(tx(R.string.empfohlen), fontSize = 18.sp, fontWeight = FontWeight.SemiBold,
                     modifier = Modifier.padding(start = 16.dp, top = 18.dp, bottom = 6.dp).semantics { heading() })
            }
            items(empfohlen, key = { "empfohlen:" + it.id }) { t ->
                Row(Modifier.fillMaxWidth().clickableRow { onOpen(t) }.padding(start = 16.dp, end = 4.dp, top = 4.dp, bottom = 4.dp),
                    verticalAlignment = Alignment.CenterVertically) {
                    Artwork(model.client.wideUrl(t), t.kartenTitel, Modifier.width(128.dp).height(72.dp), corner = 8.dp)
                    Spacer(Modifier.width(14.dp))
                    Column(Modifier.weight(1f)) {
                        Text(t.kartenTitel, fontSize = 15.sp, maxLines = 2, overflow = TextOverflow.Ellipsis)
                        // „Film · 2013", „Serie · seit 2015" — auf jedem Gerät dieselbe Zeile.
                        Text(listOfNotNull(tx(if (t.kind == "movie") R.string.wv_film else R.string.wv_serie), t.jahresText).joinToString(" · "),
                             fontSize = 13.sp, color = Bobcine.label2, maxLines = 1)
                    }
                    IconButton(onClick = { abspielen(t) }) {
                        Icon(Icons.Outlined.PlayCircle, tx(R.string.x_abspielen, t.kartenTitel), tint = Bobcine.label,
                             modifier = Modifier.size(28.dp))
                    }
                }
            }
        }
        item(key = "bobcine:zusammen", span = { GridItemSpan(maxLineSpan) }) {
            Box(Modifier.fillMaxWidth(), Alignment.Center) {
                // Gemeinsam schauen: mit dem Code eines anderen Geräts (Zusammen.kt).
                ZusammenBeitretenKnopf(model, Modifier.padding(top = 20.dp)) { beitreten = true }
            }
        }
    }
    // Ausserhalb des Rasters: Die Tastatur nimmt ihm den Platz, und der Knopf fällt weg.
    if (beitreten) ZusammenBeitreten(model) { beitreten = false }
}

@Composable
private fun Suchergebnisse(
    model: BobcineViewModel,
    q: String,
    e: Suchergebnis,
    onOpen: (Item) -> Unit,
    onPerson: (String) -> Unit,
    onGenre: (String) -> Unit,
    onReihe: (Reihe) -> Unit,
    onSammlung: (Sammlung) -> Unit,
) {
    LazyVerticalGrid(
        columns = GridCells.Adaptive(Bobcine.posterWidth),
        contentPadding = PaddingValues(16.dp),
        horizontalArrangement = Arrangement.spacedBy(14.dp),
        verticalArrangement = Arrangement.spacedBy(18.dp),
    ) {
        // Filmreihen und Sammlungen, deren Name passt — „Harry Potter"
        // findet die Reihe, nicht nur die einzelnen Filme. Wie im Browser.
        if (e.hatReihenOderSammlungen) {
            item(span = { GridItemSpan(maxLineSpan) }) {
                Column {
                    Text(tx(R.string.filmreihen_und_sammlungen), fontSize = 18.sp, fontWeight = FontWeight.SemiBold,
                         modifier = Modifier.padding(bottom = 10.dp))
                    LazyRow(Modifier.randlos(PaddingValues(horizontal = 16.dp)), contentPadding = PaddingValues(horizontal = 16.dp),
                            horizontalArrangement = Arrangement.spacedBy(14.dp)) {
                        items(e.reihen, key = { "reihe:" + it.id }) { r -> ReiheKarte(model, r) { onReihe(r) } }
                        items(e.sammlungen, key = { "sammlung:" + it.id }) { x -> SammlungKarte(model, x) { onSammlung(x) } }
                    }
                }
            }
        }
        if (e.personen.isNotEmpty()) {
            item(span = { GridItemSpan(maxLineSpan) }) {
                Column {
                    Text(tx(R.string.personen), fontSize = 18.sp, fontWeight = FontWeight.SemiBold,
                         modifier = Modifier.padding(bottom = 10.dp))
                    LazyRow(Modifier.randlos(PaddingValues(horizontal = 16.dp)), contentPadding = PaddingValues(horizontal = 16.dp),
                            horizontalArrangement = Arrangement.spacedBy(16.dp)) {
                        items(e.personen, key = { it.name }) { p ->
                            PersonKarte(model, p) { onPerson(p.name) }
                        }
                    }
                }
            }
        }
        if (e.genres.isNotEmpty()) {
            item(span = { GridItemSpan(maxLineSpan) }) {
                Row(horizontalArrangement = Arrangement.spacedBy(8.dp),
                    modifier = Modifier.randlos(PaddingValues(horizontal = 16.dp)).horizontalScrollable()
                        .padding(horizontal = 16.dp)) {
                    e.genres.forEach { g ->
                        GenreChip(g) { onGenre(g) }
                    }
                }
            }
        }
        if (e.items.isNotEmpty()) {
            item(span = { GridItemSpan(maxLineSpan) }) {
                Column {
                    Text(tx(R.string.titel_und_groesse, tx(R.string.filme_und_serien), Texte.n(TxN.TREFFER, e.items.size)),
                         fontSize = 18.sp, fontWeight = FontWeight.SemiBold, modifier = Modifier.semantics { heading() })
                    // Was der Server aus der Eingabe gelesen hat: „mit Tom Hanks · 1990–1999".
                    e.deutung?.takeIf { it.gedeutet }?.let { Text(it.beschreibung, color = Bobcine.label2, fontSize = 14.sp) }
                }
            }
            // Nur die Treffer füllen ihre Zelle; die Reihen oben wischen.
            items(e.items, key = { it.id }) { item -> KartenRaster { PosterCard(model, item, onOpen) } }
        } else if (!e.leer) {
            item(span = { GridItemSpan(maxLineSpan) }) {
                val d = e.deutung
                Text(
                    if (d != null && d.gedeutet) tx(R.string.kein_titel_passt_genau_gesucht, d.beschreibung)
                    else tx(R.string.kein_titel_passt_genau_aber),
                    color = Bobcine.label2, fontSize = 15.sp,
                    modifier = Modifier.padding(top = 8.dp))
            }
        } else {
            // Nichts da: dann lässt sich der Titel wünschen — wie im Browser.
            item(span = { GridItemSpan(maxLineSpan) }) { Wuenschen(model, q, onOpen) }
        }
        item(span = { GridItemSpan(maxLineSpan) }) { Spacer(Modifier.height(24.dp)) }
    }
}

/** „Nichts gefunden" — mit dem Angebot, sich den Titel zu wünschen. */
@Composable
private fun Wuenschen(model: BobcineViewModel, q: String, onOpen: (Item) -> Unit) {
    // Die Rückmeldung des Servers: neu, schon eigen oder angeschlossen.
    var geschickt by remember(q) { mutableStateOf<String?>(null) }
    // Oder: der Titel steht schon da — dann „Ansehen" dazu.
    var schonDa by remember(q) { mutableStateOf<SchonDa?>(null) }
    val scope = rememberCoroutineScope()
    Column(Modifier.padding(top = 8.dp)) {
        Text(tx(R.string.nichts_gefunden_fuer_x, q), fontSize = 16.sp)
        Spacer(Modifier.height(6.dp))
        Text(tx(R.string.du_kannst_dir_den_titel),
             color = Bobcine.label2, fontSize = 14.sp)
        Spacer(Modifier.height(14.dp))
        val meldung = geschickt
        val da = schonDa
        if (meldung != null) {
            Text(meldung, color = Bobcine.good, fontSize = 14.sp)
        } else if (da != null) {
            SchonDaZeile(da) {
                scope.launch { model.fetch { it.item(da.itemId) }?.item?.let(onOpen) }
            }
        } else {
            PrimaryButton(tx(R.string.x_wuenschen, q)) {
                scope.launch {
                    val a = model.fetch { it.wuenschen(q) } ?: return@launch
                    schonDa = a.schonDa
                    geschickt = a.wunsch?.rueckmeldung
                }
            }
        }
    }
}

/** Eine Person: rund, Bild oder Anfangsbuchstabe, Name, „7 Titel". */
@Composable
private fun PersonKarte(model: BobcineViewModel, p: PersonTreffer, onClick: () -> Unit) {
    Column(
        Modifier.width(88.dp).clickableRow(onClick),
        horizontalAlignment = Alignment.CenterHorizontally,
    ) {
        Box(
            Modifier.size(72.dp).clip(CircleShape)
                .background(Brush.linearGradient(listOf(Color(0xFF2A2A31), Color(0xFF16161B)))),
            contentAlignment = Alignment.Center,
        ) {
            Text(p.initial, color = Bobcine.label2, fontSize = 26.sp, fontWeight = FontWeight.Medium)
            val bild = model.client.bildUrl(p.bild)
            if (bild != null) {
                AsyncImage(model = bild, contentDescription = null,
                           contentScale = ContentScale.Crop, modifier = Modifier.fillMaxSize())
            }
        }
        Spacer(Modifier.height(6.dp))
        Text(p.name, fontSize = 13.sp, maxLines = 1, overflow = TextOverflow.Ellipsis,
             textAlign = TextAlign.Center)
        Text(p.anzahlText, fontSize = 12.sp, color = Bobcine.label2)
    }
}

@Composable
private fun GenreChip(genre: String, onClick: () -> Unit) {
    Text(
        genre,
        fontSize = 14.sp,
        modifier = Modifier
            .clip(CircleShape)
            .background(Bobcine.fill)
            .clickableRow(onClick)
            .padding(horizontal = 14.dp, vertical = 8.dp),
    )
}

/**
 * Die Personenseite: Foto, Lebensdaten, Biografie und Quellen —
 * darunter, worin die Person in der eigenen Mediathek mitspielt, und
 * „Weitere Filme und Serien": was laut TMDb fehlt (Issue #9), blasser,
 * nicht abspielbar, mit „Wünschen". Kennt der Server die Person nicht
 * (oder antwortet er nicht), bleiben nur die Titel; ohne TMDb fällt der
 * zweite Bereich weg.
 */
@Composable
fun PersonScreen(model: BobcineViewModel, name: String, onBack: () -> Unit, onOpen: (Item) -> Unit) {
    var items by remember(name) { mutableStateOf<List<Item>>(emptyList()) }
    var info by remember(name) { mutableStateOf<PersonInfo?>(null) }
    var filmografie by remember(name) { mutableStateOf<Filmografie?>(null) }
    var alle by remember(name) { mutableStateOf(false) }
    var loading by remember(name) { mutableStateOf(true) }
    val error by model.error.collectAsStateWithLifecycle()

    LaunchedEffect(name) {
        items = model.fetch { it.items(person = name, limit = 200) } ?: emptyList()
        loading = false
    }
    // Die Angaben sind Beiwerk: ohne sie steht die Seite trotzdem.
    LaunchedEffect(name) {
        info = withContext(Dispatchers.IO) {
            oderNull { model.client.person(name) }
        }
    }
    // Ebenso die Filmografie — beim ersten Öffnen fragt der Server TMDb.
    LaunchedEffect(name) {
        filmografie = withContext(Dispatchers.IO) {
            oderNull { model.client.filmografie(name) }
        }
    }

    // Wünschen wie bei fehlenden Filmen einer Reihe — je „art:kennung".
    val scope = rememberCoroutineScope()
    var laeuft by remember(name) { mutableStateOf(setOf<String>()) }
    var gewuenscht by remember(name) { mutableStateOf(mapOf<String, WunschStand>()) }
    var schonDa by remember(name) { mutableStateOf(mapOf<String, SchonDa>()) }
    var meldung by remember(name) { mutableStateOf(mapOf<String, String>()) }

    fun wuenschen(f: FilmografieTitel) {
        val k = f.schluessel
        if (k in laeuft) return
        laeuft = laeuft + k
        meldung = meldung - k
        scope.launch {
            try {
                val a = withContext(Dispatchers.IO) {
                    model.client.wuenschen(f.titel, f.jahr, art = f.art, tmdbId = f.tmdbId,
                                           originaltitel = f.originaltitel)
                }
                a.wunsch?.let { w ->
                    gewuenscht = gewuenscht + (k to WunschStand.aus(w))
                    meldung = meldung + (k to w.rueckmeldung)
                }
                a.schonDa?.let { schonDa = schonDa + (k to it) }
            } catch (e: BobcineException.SignedOut) {
                model.fetch<Unit> { throw e }
            } catch (e: BobcineException) {
                meldung = meldung + (k to (e.message ?: Texte.t(Tx.FEHLER_ALLGEMEIN)))
            } finally {
                laeuft = laeuft - k
            }
        }
    }

    // Titel der Filmografie, die da sind, bei denen die Person aber in der
    // gespeicherten Besetzung fehlt, gehören nach oben.
    val oben = remember(items, filmografie) {
        val da = items.map { it.id }.toSet()
        items + (filmografie?.vorhanden ?: emptyList()).filter { it.id !in da }
    }
    val fehlend = filmografie?.fehlend ?: emptyList()
    val gezeigt = if (alle) fehlend else fehlend.take(PERSON_WEITERE)

    KartenRaster {
    LazyVerticalGrid(
        columns = GridCells.Adaptive(Bobcine.posterWidth),
        contentPadding = SeitenRand,
        horizontalArrangement = Arrangement.spacedBy(14.dp),
        verticalArrangement = Arrangement.spacedBy(18.dp),
    ) {
        item(span = { GridItemSpan(maxLineSpan) }) {
            Column {
                val anzahl = txn(R.plurals.titel_in_mediathek, oben.size)
                // Ohne Angaben zur Person steht die Zahl gleich unter dem Namen, wie auf jeder Unterseite.
                // (Der Server antwortet auch, wenn er nichts über sie weiss.)
                val leer = info?.let { it.lebensZeile == null && it.bio.isNullOrBlank() && model.client.personBildUrl(it) == null } ?: true
                val schlicht = leer && fehlend.isEmpty()
                SeitenKopf(name, onBack, anzahl.takeIf { schlicht })
                info?.takeIf { !leer }?.let { p -> PersonKopf(model, p) }
                if (fehlend.isNotEmpty()) {
                    Text(tx(R.string.in_der_mediathek), fontSize = 18.sp, fontWeight = FontWeight.SemiBold)
                }
                if (!schlicht) {
                    Text(anzahl, color = Bobcine.label2, fontSize = 14.sp)
                    Spacer(Modifier.height(6.dp))
                }
            }
        }
        items(oben, key = { it.id }) { item -> PosterCard(model, item, onOpen) }
        if (fehlend.isNotEmpty()) {
            item(span = { GridItemSpan(maxLineSpan) }) {
                Column(Modifier.padding(top = 18.dp)) {
                    Text(tx(R.string.weitere_filme_und_serien), fontSize = 18.sp, fontWeight = FontWeight.SemiBold)
                    Text(tx(R.string.laut_tmdb_nicht_in_mediathek), color = Bobcine.label2, fontSize = 14.sp)
                }
            }
            items(gezeigt, key = { "fehlt:" + it.schluessel }) { f ->
                val k = f.schluessel
                FehlendKarte(
                    model, f.alsFehlend(),
                    wunsch = gewuenscht[k] ?: f.wunsch,
                    schonDa = schonDa[k],
                    laeuft = k in laeuft,
                    meldung = meldung[k],
                    onWuenschen = { wuenschen(f) },
                    onAnsehen = { id ->
                        scope.launch { model.fetch { it.item(id) }?.item?.let(onOpen) }
                    },
                    zusatz = f.rollenZeile,
                )
            }
            if (gezeigt.size < fehlend.size) {
                item(span = { GridItemSpan(maxLineSpan) }) {
                    QuietButton(tx(R.string.alle_n_anzeigen, fehlend.size)) { alle = true }
                }
            }
        }
    }
    }
    StateOverlay(loading && oben.isEmpty(), error, oben.isEmpty() && fehlend.isEmpty() && !loading,
        tx(R.string.nichts_dabei_was_du_sehen))
}

/** Bei langen Filmografien zuerst so viele, darunter „Alle anzeigen". */
private const val PERSON_WEITERE = 20

/** Foto, Lebensdaten, Biografie (eingeklappt auf sechs Zeilen) und die Quellen als Links. */
@Composable
private fun PersonKopf(model: BobcineViewModel, p: PersonInfo) {
    var offen by remember(p.name) { mutableStateOf(false) }
    // Ob die Biografie länger ist als die sechs Zeilen — erst dann „Mehr lesen".
    var zuLang by remember(p.name) { mutableStateOf(false) }
    val links = androidx.compose.ui.platform.LocalUriHandler.current

    Column(Modifier.padding(bottom = 10.dp)) {
        Row(verticalAlignment = Alignment.Top) {
            val bild = model.client.personBildUrl(p)
            if (bild != null) {
                Artwork(bild, p.name, Modifier.width(96.dp).height(128.dp), corner = 12.dp)
                Spacer(Modifier.width(14.dp))
            }
            Column(Modifier.weight(1f)) {
                p.lebensZeile?.let { Text(it, color = Bobcine.label2, fontSize = 14.sp) }
            }
        }
        p.bio?.let { bio ->
            Spacer(Modifier.height(12.dp))
            Text(bio, color = Bobcine.label, fontSize = 15.sp, lineHeight = 22.sp,
                 maxLines = if (offen) Int.MAX_VALUE else 6, overflow = TextOverflow.Ellipsis,
                 onTextLayout = { if (!offen) zuLang = it.hasVisualOverflow })
            if (zuLang || offen) {
                Text(if (offen) tx(R.string.weniger) else tx(R.string.mehr_lesen), color = Bobcine.accent, fontSize = 15.sp,
                     modifier = Modifier.clickableRow { offen = !offen }.padding(vertical = 6.dp))
            }
        }
        val quellen = p.quellen.filter { it.name.isNotBlank() }
        if (quellen.isNotEmpty() || p.nurEnglisch) {
            Spacer(Modifier.height(8.dp))
            Row(verticalAlignment = Alignment.CenterVertically,
                modifier = Modifier.horizontalScrollable()) {
                if (quellen.isNotEmpty()) Text(tx(R.string.quelle), color = Bobcine.label3, fontSize = 12.sp)
                quellen.forEachIndexed { i, q ->
                    val url = q.sichereUrl
                    // Nur http(s) wird zum Link — alles andere bleibt Text.
                    Text(q.name, fontSize = 12.sp,
                         color = if (url != null) Bobcine.accent else Bobcine.label3,
                         modifier = if (url != null) Modifier.clickableRow {
                             runCatching { links.openUri(url) }
                         } else Modifier)
                    if (i < quellen.size - 1) Text(", ", color = Bobcine.label3, fontSize = 12.sp)
                }
                if (p.nurEnglisch) {
                    Text((if (quellen.isNotEmpty()) " · " else "") + PersonInfo.NUR_ENGLISCH,
                         color = Bobcine.label3, fontSize = 12.sp)
                }
            }
        }
    }
}

/** Die Filme eines Genres — die Seite hinter einem Genre-Chip. */
@Composable
fun GenreScreen(model: BobcineViewModel, genre: String, onBack: () -> Unit, onOpen: (Item) -> Unit) {
    var items by remember(genre) { mutableStateOf<List<Item>>(emptyList()) }
    var loading by remember(genre) { mutableStateOf(true) }
    val error by model.error.collectAsStateWithLifecycle()

    LaunchedEffect(genre) {
        items = model.fetch { it.items(kind = "movie", genre = genre, sort = "title", limit = 200) }
            ?: emptyList()
        loading = false
    }

    Raster(
        titel = genre,
        zeile = Texte.n(TxN.FILME_ANZAHL, items.size),
        items = items, model = model, onBack = onBack, onOpen = onOpen)
    StateOverlay(loading && items.isEmpty(), error, items.isEmpty() && !loading,
        tx(R.string.keine_filme_mit_diesem_genre))
}

@Composable
private fun Raster(
    titel: String,
    zeile: String,
    items: List<Item>,
    model: BobcineViewModel,
    onBack: () -> Unit,
    onOpen: (Item) -> Unit,
) {
    KartenRaster {
    LazyVerticalGrid(
        columns = GridCells.Adaptive(Bobcine.posterWidth),
        contentPadding = SeitenRand,
        horizontalArrangement = Arrangement.spacedBy(14.dp),
        verticalArrangement = Arrangement.spacedBy(18.dp),
    ) {
        item(span = { GridItemSpan(maxLineSpan) }) {
            SeitenKopf(titel, onBack, zeile)
        }
        items(items, key = { it.id }) { item -> PosterCard(model, item, onOpen) }
    }
    }
}
