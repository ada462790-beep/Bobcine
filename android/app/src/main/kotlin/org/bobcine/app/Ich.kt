// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package org.bobcine.app

import androidx.annotation.StringRes
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.LazyListState
import androidx.compose.foundation.lazy.grid.GridCells
import androidx.compose.foundation.lazy.grid.GridItemSpan
import androidx.compose.foundation.lazy.grid.LazyVerticalGrid
import androidx.compose.foundation.lazy.grid.items
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.AdminPanelSettings
import androidx.compose.material.icons.filled.Collections
import androidx.compose.material.icons.filled.Dns
import androidx.compose.material.icons.filled.FileDownload
import androidx.compose.material.icons.filled.Notifications
import androidx.compose.material.icons.filled.PlaylistPlay
import androidx.compose.material.icons.filled.Settings
import androidx.compose.material.icons.filled.AddCircleOutline
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.async
import kotlinx.coroutines.coroutineScope
import kotlinx.coroutines.withContext
import org.bobcine.core.*

/** Die eigenen Listen unter „Ich" — jede mit einer Reihe dort und einer ganzen Seite. */
internal enum class MeineListe(@StringRes private val titelId: Int, val schluessel: String) {
    WEITER(R.string.weiterschauen, ""),
    MERKLISTE(R.string.merkliste, "merkliste"),
    FAVORITEN(R.string.favoriten, "favoriten"),
    GESEHEN(R.string.zuletzt_gesehen, "gesehen");

    val titel: String get() = tx(titelId)

    /** Was in dieser Liste steht. Blockiert. */
    fun holen(c: ApiClient, hoechstens: Int): List<Item> = when (this) {
        WEITER -> c.home().firstOrNull { it.key == HomeRow.WEITERSCHAUEN }?.items.orEmpty().take(hoechstens)
        else -> if (hoechstens <= REIHE) c.liste(schluessel, limit = hoechstens).items
                else c.listeGanz(schluessel, hoechstens = hoechstens).items
    }

    companion object {
        /** So viele Karten stehen in der Reihe unter „Ich". */
        const val REIHE = 20
    }
}

/** Was „Ich" zeigt — das ViewModel hält es, damit die Seite beim Zurückkommen gleich dasteht. */
data class IchDaten internal constructor(
    internal val listen: Map<MeineListe, List<Item>>,
    val offeneWuensche: Int,
)

/**
 * „Ich": das Profil, was es Neues gibt, was heruntergeladen ist, die
 * Wünsche, die eigenen Listen als Reihen — und erst darunter alles Übrige.
 * Merkliste und Downloads standen früher als Textzeilen zwischen anderen, und
 * niemand fand sie. Dieselbe Reihenfolge wie auf dem iPhone und im Browser am
 * Handy.
 *
 * Die Einstellungen haben ihre eigene Seite ([EinstellungenScreen]).
 */
@Composable
internal fun IchScreen(
    model: BobcineViewModel,
    liste: LazyListState,
    onOpen: (Item) -> Unit,
    onPlay: (Abspielen) -> Unit,
    onNeuigkeiten: () -> Unit,
    onDownloads: () -> Unit,
    onAlle: (MeineListe) -> Unit,
    onWuensche: () -> Unit,
    onReihen: () -> Unit,
    onListen: () -> Unit,
    onVerwaltung: () -> Unit,
    onEinstellungen: () -> Unit,
) {
    // Über den Zustand gelesen, nicht über model.me: nach einer Änderung
    // (Profilbild) soll die Seite sie gleich zeigen.
    val stage by model.stage.collectAsStateWithLifecycle()
    val me = (stage as? Stage.SignedIn)?.me ?: return
    val stand by model.avatarStand.collectAsStateWithLifecycle()
    val context = LocalContext.current
    var daten by remember(me.account.id) { mutableStateOf(model.ich) }
    var geladen by remember(me.account.id) { mutableStateOf<List<Heruntergeladen>>(emptyList()) }
    var bildschirmzeit by remember(me.account.id) { mutableStateOf<Bildschirmzeit?>(null) }

    LaunchedEffect(me.account.id) {
        model.downloadKonto?.let { k ->
            geladen = withContext(Dispatchers.IO) { DownloadAblage(context).alle(k) }
        }
        model.refreshMe()
        // Jede Liste für sich: Scheitert eine, bleibt sie, wie sie war.
        val alt = daten
        val neu = coroutineScope {
            val listen = MeineListe.entries.map { l ->
                l to async { model.abfragen { l.holen(it, MeineListe.REIHE) }.wert ?: alt?.listen?.get(l) ?: emptyList() }
            }
            val wuensche = async { model.abfragen { WunschGruppen.eigeneOffene(it.wishes()) }.wert ?: alt?.offeneWuensche ?: 0 }
            IchDaten(listen.associate { (l, d) -> l to d.await() }, wuensche.await())
        }
        if (model.me?.account?.id == me.account.id) {
            daten = neu
            model.ich = neu
        }
        // Wie viel Bildschirmzeit heute bleibt — nur Kinderprofile haben eine
        // Regel, die anderen fragen gar nicht erst. Beiwerk: ohne Antwort
        // bleibt der Abschnitt weg.
        if (me.account.isKid) bildschirmzeit = withContext(Dispatchers.IO) { oderNull { model.client.bildschirmzeit() } }
    }

    SchmaleSeite {
    LazyColumn(state = liste, contentPadding = PaddingValues(top = 12.dp, bottom = 24.dp)) {
        item(key = "kopf") {
            // Mit grosser Schrift steht „Profil wechseln" unter dem Namen statt
            // daneben — sonst blieb für „Besitzer dieses Servers" eine Spalte,
            // in der jedes Wort auf einer eigenen Zeile stand.
            val gross = androidx.compose.ui.platform.LocalDensity.current.fontScale >= 1.3f
            Column(Modifier.padding(horizontal = 16.dp).padding(bottom = 14.dp)) {
                Row(verticalAlignment = Alignment.CenterVertically) {
                    Avatar(me.account.initial, me.account.avatar, 60.dp,
                           model.client.profilbildUrl(me.account.id, me.account.avatar, stand))
                    Spacer(Modifier.width(14.dp))
                    Column(Modifier.weight(1f)) {
                        Text(me.account.name, fontSize = 22.sp, fontWeight = FontWeight.Bold, maxLines = 1,
                             overflow = TextOverflow.Ellipsis, modifier = Modifier.semantics { heading() })
                        Text(Einstellungen.rolle(me.account), color = Bobcine.label2, fontSize = 13.sp,
                             maxLines = 2, overflow = TextOverflow.Ellipsis)
                    }
                    if (!gross) {
                        Spacer(Modifier.width(10.dp))
                        QuietButton(tx(R.string.profil_wechseln), modifier = Modifier.heightIn(min = 48.dp)) { model.signOut() }
                    }
                }
                if (gross) {
                    Spacer(Modifier.height(12.dp))
                    QuietButton(tx(R.string.profil_wechseln), modifier = Modifier.heightIn(min = 48.dp)) { model.signOut() }
                }
            }
        }

        bildschirmzeit?.takeIf { it.aktiv }?.let { bz ->
            item(key = "bildschirmzeit") {
                val zeile = bz.nebenzeile
                ListItem(
                    overlineContent = { Text(tx(R.string.bildschirmzeit), color = Bobcine.label3) },
                    headlineContent = { Text(bz.hauptzeile) },
                    supportingContent = if (zeile != null) { { Text(zeile, color = Bobcine.label2) } } else null,
                    colors = ListItemDefaults.colors(containerColor = Bobcine.background))
            }
        }

        // Neues und Heruntergeladenes: zwei klare Zeilen, auch wenn nichts da ist.
        item(key = "neuigkeiten") {
            IchZeile(Icons.Filled.Notifications, tx(R.string.neuigkeiten),
                     if (me.neuigkeiten > 0) tx(R.string.x_ungelesen, me.neuigkeiten) else tx(R.string.alles_gelesen),
                     marke = me.neuigkeiten, onClick = onNeuigkeiten)
        }
        item(key = "downloads") {
            val fertig = geladen.filter { it.fertig }
            val laufend = geladen.count { it.zustand in DownloadStatus.LAUFEND }
            IchZeile(Icons.Filled.FileDownload, tx(R.string.downloads), when {
                laufend > 0 -> txn(R.plurals.ich_downloads_laeuft, laufend)
                fertig.isEmpty() -> tx(R.string.ich_downloads_leer)
                else -> tx(R.string.titel_und_groesse, txn(R.plurals.n_titel, fertig.size),
                           Herunterladen.groesse(fertig.sumOf { it.groesse }))
            }, onClick = onDownloads)
        }
        // Die Wünsche gehören zu dem, was man oft braucht: oben bei
        // Neuigkeiten und Downloads, nicht erst unter allen Reihen.
        item(key = "wuensche") {
            val offen = daten?.offeneWuensche ?: 0
            IchZeile(Icons.Filled.AddCircleOutline, tx(R.string.wuensche),
                     if (offen > 0) txn(R.plurals.n_offen, offen) else tx(R.string.ansehen_und_wuenschen), onClick = onWuensche)
            Spacer(Modifier.height(18.dp))
        }

        MeineListe.entries.forEach { l ->
            val titel = daten?.listen?.get(l).orEmpty()
            if (titel.isNotEmpty()) {
                item(key = "reihe:" + l.name) {
                    // Kleine Karten: am Telefon gut drei nebeneinander, am Tablet
                    // etwas grösser — dort wirkten 108 dp wie Briefmarken.
                    val tablet = androidx.compose.ui.platform.LocalConfiguration.current.smallestScreenWidthDp >= 600
                    // „Weiterschauen" etwas breiter: „S1 F2 · Weiter bei 0:12" soll ganz dastehen.
                    val weiter = l == MeineListe.WEITER
                    Reihenzeile(model, l.titel, ohneNeu(titel), onOpen,
                                breite = if (tablet) mitSchrift(132.dp) else if (weiter) reihenBreite() else minOf(mitSchrift(108.dp), reihenBreite()),
                                onPlay = onPlay.takeIf { weiter }, onAlle = { onAlle(l) })
                }
            } else if (l == MeineListe.MERKLISTE && daten != null) {
                // Leere Reihen fehlen — nur die Merkliste sagt, wie man sie füllt.
                item(key = "reihe:" + l.name) {
                    Column(Modifier.padding(bottom = REIHEN_ABSTAND)) {
                        ReihenTitel(l.titel)
                        Text(tx(R.string.merkliste_leer_hinweis), color = Bobcine.label2, fontSize = 14.sp,
                             modifier = Modifier.padding(horizontal = 16.dp))
                    }
                }
            }
        }

        item(key = "mehr") {
            HorizontalDivider(color = Bobcine.hairline, modifier = Modifier.padding(horizontal = 16.dp, vertical = 4.dp))
            IchZeile(Icons.Filled.Collections, tx(R.string.filmreihen), tx(R.string.von_bobcine_zusammengestellt), onClick = onReihen)
            IchZeile(Icons.Filled.PlaylistPlay, tx(R.string.listen), tx(R.string.eigene_und_geteilte), onClick = onListen)
        }

        item(key = "system") {
            HorizontalDivider(color = Bobcine.hairline, modifier = Modifier.padding(horizontal = 16.dp, vertical = 4.dp))
            // Nur am Telefon, nur für Verwalter — der Server hält es genauso.
            if (KleineVerwaltung.zeigen(DeviceProfile.current.kind, me.account)) {
                IchZeile(Icons.Filled.AdminPanelSettings, tx(R.string.verwaltung), tx(R.string.verwaltung_zeile), onClick = onVerwaltung)
            }
            IchZeile(Icons.Filled.Settings, tx(R.string.einstellungen), tx(R.string.einstellungen_zeile), onClick = onEinstellungen)
            val aktiv = model.aktiverServer
            // Über welche Adresse die App gerade spricht — von aussen mit
            // dem Zusatz „Unterwegs".
            val ueberAussen by model.ueberAussen.collectAsStateWithLifecycle()
            // Die Adresse nur, wenn sie etwas anderes sagt als der Name („10.0.0.5 · 10.0.0.5:8097").
            val adresse = model.aktiveAdresseKurz?.takeIf { it != aktiv?.name && it.substringBeforeLast(':') != aktiv?.name }
            val weg = if (ueberAussen == true) model.aktiveAdresseKurz?.let { tx(R.string.unterwegs_x, it) } else adresse
            IchZeile(Icons.Filled.Dns, tx(R.string.server),
                     aktiv?.let { listOfNotNull(it.name, weg).joinToString(" · ") } ?: "", onClick = { model.serverWahl() })
        }
    }
    }
}

/** Eine Zeile unter „Ich": Symbol, Name, darunter kurz der Stand, rechts eine Marke und der Pfeil. */
@Composable
private fun IchZeile(symbol: ImageVector, titel: String, zeile: String, marke: Int = 0, onClick: () -> Unit) {
    ListItem(
        headlineContent = { Text(titel, fontSize = 17.sp) },
        supportingContent = if (zeile.isEmpty()) null else {
            { Text(zeile, color = Bobcine.label2, fontSize = 14.sp, maxLines = 2, overflow = TextOverflow.Ellipsis) }
        },
        leadingContent = { Icon(symbol, null, tint = Bobcine.label2) },
        trailingContent = {
            Row(verticalAlignment = Alignment.CenterVertically) {
                if (marke > 0) {
                    Badge(containerColor = Bobcine.marke, contentColor = Color.White) {
                        Text(if (marke > 9) "9+" else marke.toString())
                    }
                    Spacer(Modifier.width(8.dp))
                }
                Text("›", color = Bobcine.label3, fontSize = 20.sp)
            }
        },
        colors = ListItemDefaults.colors(containerColor = Bobcine.background),
        modifier = Modifier.clickableRow(onClick))
}

/**
 * Eine der eigenen Listen ganz — hinter „Alle ›" unter „Ich". Der Server
 * filtert und ordnet: nur die eigene Liste, auch was weit hinten in der
 * Mediathek steht. Favoriten stehen wie im Browser getrennt nach Filmen
 * und Serien.
 */
@Composable
internal fun MeineTitelScreen(model: BobcineViewModel, art: MeineListe, onBack: () -> Unit,
                              onOpen: (Item) -> Unit, onPlay: (Abspielen) -> Unit, onFilme: () -> Unit) {
    // Auf der Merkliste lässt sich zum Gesehenen umschalten — wie im Browser und auf dem iPhone.
    val mitGesehen = art == MeineListe.MERKLISTE
    var gesehen by rememberSaveable(art) { mutableStateOf(false) }
    val seite = art
    @Suppress("NAME_SHADOWING")
    val art = if (mitGesehen && gesehen) MeineListe.GESEHEN else art
    var alle by remember(art) { mutableStateOf<List<Item>?>(null) }
    var fehler by remember(art) { mutableStateOf<String?>(null) }
    var versuch by remember(art) { mutableStateOf(0) }
    var serien by rememberSaveable(art) { mutableStateOf(false) }

    LaunchedEffect(art, versuch) {
        val antwort = model.abfragen { art.holen(it, 2000) }
        antwort.wert?.let { alle = it }
        fehler = antwort.fehler
    }

    val getrennt = art == MeineListe.FAVORITEN
    val gezeigt = alle?.filter { !getrennt || (it.kind == "series") == serien }.orEmpty()
    KartenRaster {
    LazyVerticalGrid(
        columns = GridCells.Adaptive(Bobcine.posterWidth),
        contentPadding = SeitenRand,
        horizontalArrangement = Arrangement.spacedBy(14.dp),
        verticalArrangement = Arrangement.spacedBy(18.dp),
    ) {
        item(key = "bobcine:kopf", span = { GridItemSpan(maxLineSpan) }) {
            Column {
                SeitenKopf(seite.titel, onBack, when (art) {
                    MeineListe.GESEHEN -> if (mitGesehen) tx(R.string.nur_du_siehst_diese_liste) else tx(R.string.fertig_geschaut_zuletzt_beendetes_zuerst)
                    MeineListe.FAVORITEN -> tx(R.string.nur_du_siehst_deine_favoriten)
                    else -> tx(R.string.nur_du_siehst_diese_liste)
                })
                if (mitGesehen) Umschalter(tx(R.string.merkliste), tx(R.string.gesehen), gesehen, abstand = 0.dp) { gesehen = it }
                if (getrennt) Umschalter(tx(R.string.filme), tx(R.string.serien), serien, abstand = 0.dp) { serien = it }
            }
        }
        if (alle != null && gezeigt.isEmpty()) {
            item(key = "bobcine:leer", span = { GridItemSpan(maxLineSpan) }) {
                Column(Modifier.padding(horizontal = 16.dp, vertical = 40.dp), horizontalAlignment = Alignment.CenterHorizontally) {
                    Text(when {
                        art == MeineListe.MERKLISTE -> tx(R.string.merkliste_leer_hinweis)
                        art == MeineListe.GESEHEN -> tx(R.string.noch_nichts_zu_ende_geschaut)
                        art == MeineListe.WEITER -> tx(R.string.hier_ist_noch_nichts)
                        serien -> tx(R.string.noch_keine_lieblingsserien_auf_einer)
                        else -> tx(R.string.noch_keine_lieblingsfilme_auf_einer)
                    }, color = Bobcine.label2, textAlign = TextAlign.Center)
                    if (art == MeineListe.MERKLISTE) {
                        Spacer(Modifier.height(18.dp))
                        PrimaryButton(tx(R.string.filme_ansehen), onClick = onFilme)
                    }
                }
            }
        }
        items(ohneNeu(gezeigt), key = { it.id }) { item ->
            PosterCard(model, item, onOpen, onPlay = onPlay.takeIf { art == MeineListe.WEITER })
        }
    }
    }
    // Ein Fehler ist keine leere Liste: „Noch nichts gemerkt" wäre hier gelogen.
    if (alle == null) StateOverlay(fehler == null, fehler, onRetry = { fehler = null; versuch++ })
}
