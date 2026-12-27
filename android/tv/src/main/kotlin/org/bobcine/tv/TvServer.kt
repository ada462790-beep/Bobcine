// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package org.bobcine.tv

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.focusable
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.Text
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.draw.clip
import androidx.compose.ui.focus.FocusRequester
import androidx.compose.ui.focus.focusRequester
import androidx.compose.ui.focus.onFocusChanged
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.delay
import kotlinx.coroutines.withContext
import org.bobcine.core.*

// ---------------------------------------------------------------- Server

/**
 * Die gespeicherten Server am Fernseher: eine Zeile je Server, „OK"
 * verbindet. Rechts daneben „Bearbeiten" für Umbenennen und Entfernen —
 * ein langes Drücken findet auf der Fernbedienung niemand.
 */
@Composable
internal fun TvServerListe(
    stand: Stage.ChoosingServer,
    angemeldet: (String) -> Boolean,
    /** Ob die App zuletzt über die Adresse von aussen sprach. */
    ueberAussen: Boolean? = null,
    onVerbinden: (String) -> Unit,
    onHinzufuegen: () -> Unit,
    onUmbenennen: (String, String) -> Unit,
    onEntfernen: (String) -> Unit,
) {
    var bearbeiten by remember { mutableStateOf<GespeicherterServer?>(null) }
    var umbenennen by remember { mutableStateOf<GespeicherterServer?>(null) }
    var entfernen by remember { mutableStateOf<GespeicherterServer?>(null) }
    val anfang = remember { FocusRequester() }

    LaunchedEffect(Unit) {
        delay(120)
        runCatching { anfang.requestFocus() }
    }

    // Zurück: zum Server, von dem man kam — solange er antwortet.
    val zurueck = stand.aktivId?.takeIf { stand.message == null }
    if (zurueck != null) androidx.activity.compose.BackHandler { onVerbinden(zurueck) }

    // Der zuletzt benutzte bekommt den Fokus — meist will man genau dorthin.
    val vorn = stand.server.indexOfFirst { it.id == stand.aktivId }.coerceAtLeast(0)

    LazyColumn(
        Modifier.fillMaxSize(),
        contentPadding = PaddingValues(horizontal = 96.dp, vertical = 56.dp),
        horizontalAlignment = Alignment.CenterHorizontally,
    ) {
        item {
            Column(Modifier.widthIn(max = 980.dp).fillMaxWidth().padding(bottom = 28.dp)) {
                Text(tx(R.string.server), fontSize = 46.sp, fontWeight = FontWeight.Bold)
                Spacer(Modifier.height(6.dp))
                Text(tx(R.string.waehle_einen_server), color = Tv.label2, fontSize = 20.sp)
                stand.message?.let {
                    Spacer(Modifier.height(14.dp))
                    Text(it, color = Tv.bad, fontSize = 18.sp)
                }
            }
        }
        items(stand.server.size, key = { stand.server[it].id }) { i ->
            val s = stand.server[i]
            Row(
                Modifier.widthIn(max = 980.dp).fillMaxWidth().padding(bottom = 14.dp),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                TvServerZeile(
                    s, aktiv = s.id == stand.aktivId, ueberAussen = ueberAussen, angemeldet = angemeldet(s.id),
                    modifier = Modifier.weight(1f).then(
                        if (i == vorn) Modifier.focusRequester(anfang) else Modifier),
                ) { onVerbinden(s.id) }
                Spacer(Modifier.width(16.dp))
                TvButton(tx(R.string.bearbeiten)) { bearbeiten = s }
            }
        }
        item {
            Box(Modifier.widthIn(max = 980.dp).fillMaxWidth().padding(top = 18.dp)) {
                TvButton(tx(R.string.server_hinzufuegen)) { onHinzufuegen() }
            }
        }
    }

    bearbeiten?.let { s ->
        TvAuswahlDialog(
            titel = s.name,
            wahl = listOf("umbenennen" to tx(R.string.umbenennen), "entfernen" to tx(R.string.entfernen)),
            aktuell = "",
            onWahl = { w ->
                bearbeiten = null
                if (w == "umbenennen") umbenennen = s else entfernen = s
            },
            onClose = { bearbeiten = null })
    }
    umbenennen?.let { s ->
        TvNameDialog(tx(R.string.umbenennen), s.name, tx(R.string.sichern), onDismiss = { umbenennen = null }) { name ->
            umbenennen = null
            onUmbenennen(s.id, name)
        }
    }
    entfernen?.let { s ->
        TvFrage(tx(R.string.x_entfernen, s.name),
                tx(R.string.dieser_fernseher_vergisst_den_server),
                tx(R.string.entfernen), onNein = { entfernen = null }) {
            entfernen = null
            onEntfernen(s.id)
        }
    }
}

@Composable
private fun TvServerZeile(
    server: GespeicherterServer,
    aktiv: Boolean,
    // false zu Hause, true von aussen, null gerade nicht erreichbar.
    ueberAussen: Boolean?,
    angemeldet: Boolean,
    modifier: Modifier = Modifier,
    onClick: () -> Unit,
) {
    var fokussiert by remember { mutableStateOf(false) }
    // Mit einer eigenen Adresse von aussen: beide Wege, und beim gewählten
    // Server, über welchen der Fernseher zuletzt sprach.
    val aussen = server.adresseAussenKurz
    val zeile = buildList {
        add(if (aussen != null) tx(R.string.zu_hause_x, server.adresseKurz) else server.adresseKurz)
        if (aussen != null && aktiv && ueberAussen == false) add(tx(R.string.verbunden))
        if (server.vonUnterwegs) add(tx(R.string.von_unterwegs))
    }.joinToString(" · ")
    val zeileAussen = aussen?.let {
        tx(R.string.unterwegs_x, it) + if (aktiv && ueberAussen == true) " · " + tx(R.string.verbunden) else ""
    }
    Row(
        modifier
            .onFocusChanged { fokussiert = it.isFocused }
            .clickable(role = Role.Button, onClick = onClick)
            .clip(RoundedCornerShape(18.dp))
            .background(if (fokussiert) Color.White else Color(0x14FFFFFF))
            .padding(horizontal = 24.dp, vertical = 18.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        // Ein Kreis mit dem Anfangsbuchstaben — wie ein Profil, nur für den Server.
        Box(
            Modifier.size(52.dp).clip(CircleShape)
                .background(if (fokussiert) Color(0x1A000000) else Color(0x22FFFFFF)),
            Alignment.Center,
        ) {
            Text(server.name.take(1).uppercase(), fontSize = 22.sp, fontWeight = FontWeight.SemiBold,
                 color = if (fokussiert) Color.Black else Color.White)
        }
        Spacer(Modifier.width(20.dp))
        Column(Modifier.weight(1f)) {
            // „angemeldet" neben dem Namen: In der Zeile mit der Adresse
            // wurde es mit zwei Wegen abgeschnitten („angemel…").
            Row(verticalAlignment = Alignment.Bottom) {
                Text(server.name, fontSize = 24.sp, fontWeight = FontWeight.SemiBold,
                     color = if (fokussiert) Color.Black else Color.White,
                     maxLines = 1, overflow = TextOverflow.Ellipsis, modifier = Modifier.weight(1f, fill = false))
                if (angemeldet) {
                    Text("  " + tx(R.string.angemeldet), fontSize = 16.sp, maxLines = 1,
                         color = if (fokussiert) Color(0x99000000) else Tv.label3,
                         modifier = Modifier.padding(bottom = 3.dp))
                }
            }
            Text(zeile, fontSize = 16.sp, color = if (fokussiert) Color(0x99000000) else Tv.label3,
                 maxLines = 1, overflow = TextOverflow.Ellipsis)
            zeileAussen?.let {
                Text(it, fontSize = 16.sp, color = if (fokussiert) Color(0x99000000) else Tv.label3,
                     maxLines = 1, overflow = TextOverflow.Ellipsis)
            }
        }
        if (aktiv) {
            Text(tx(R.string.zuletzt_benutzt), fontSize = 15.sp,
                 color = if (fokussiert) Color(0x99000000) else Tv.accent)
        }
    }
}

// ---------------------------------------------------------------- Mit Code anmelden

/**
 * Der Hauptweg am Fernseher: ein grosser Code, den jemand am Handy oder im
 * Browser eingibt. Alle drei Sekunden fragt der Fernseher nach; läuft der
 * Code ab, holt er von selbst einen neuen. Daneben bleibt die gewohnte
 * Profilauswahl — für wen das Passwort griffbereit hat.
 */
@Composable
internal fun TvCodeAnmelden(
    controller: SessionController,
    serverName: String?,
    onProfilHier: () -> Unit,
    onServerWechseln: () -> Unit,
    onAngemeldet: () -> Unit,
    // Von unterwegs gibt es keine Profilauswahl, nur Name und PIN.
    profilHierText: String = tx(R.string.profil_hier_waehlen),
) {
    var code by remember { mutableStateOf<AnmeldeCode?>(null) }
    var bis by remember { mutableStateOf(0L) }
    var rest by remember { mutableStateOf(0L) }
    var fehler by remember { mutableStateOf<String?>(null) }
    val anfang = remember { FocusRequester() }

    // Kam zuletzt ein Tippen (Touch-Modus — etwa die Adresse über eine
    // Fernbedienungs-App eingegeben), nähme kein Knopf den Fokus an, und auf
    // der Seite stünde nichts hervorgehoben: zurück in den Tastenmodus.
    val eingabeArt = androidx.compose.ui.platform.LocalInputModeManager.current
    LaunchedEffect(Unit) {
        delay(120)
        @OptIn(androidx.compose.ui.ExperimentalComposeUiApi::class)
        eingabeArt.requestInputMode(androidx.compose.ui.input.InputMode.Keyboard)
        runCatching { anfang.requestFocus() }
    }

    // Code holen, nachfragen, erneuern — solange die Ansicht offen ist.
    LaunchedEffect(Unit) {
        while (true) {
            val neu = withContext(Dispatchers.IO) { controller.codeStarten() }
            if (neu == null) {
                fehler = controller.lastError
                delay(Anmeldecode.NACHFRAGEN_MS * 2)
                continue
            }
            fehler = null
            code = neu
            bis = System.currentTimeMillis() + neu.gueltigSek * 1000L
            while (System.currentTimeMillis() < bis) {
                delay(Anmeldecode.NACHFRAGEN_MS)
                when (withContext(Dispatchers.IO) { controller.codeNachfragen(neu.geheim) }) {
                    CodeStand.ANGEMELDET -> { onAngemeldet(); return@LaunchedEffect }
                    CodeStand.ABGELAUFEN -> break
                    CodeStand.FEHLER -> fehler = tx(R.string.der_server_antwortet_gerade_nicht)
                    CodeStand.WARTET -> fehler = null
                }
            }
            code = null
        }
    }
    // Die Uhr unter dem Code, im Sekundentakt.
    LaunchedEffect(bis) {
        while (bis > 0) {
            rest = ((bis - System.currentTimeMillis()) / 1000).coerceAtLeast(0)
            if (rest == 0L) break
            delay(1000)
        }
    }

    Mitte {
        Row(
            Modifier.widthIn(max = 1180.dp).fillMaxWidth().padding(horizontal = 64.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            // Links, was zu tun ist, und gleich darunter der Code — wie auf dem
            // Apple TV. Vorher stand der Code rechts in einer grossen Karte,
            // die Knöpfe für den anderen Weg unter der Erklärung, und für die
            // Überschrift blieb so wenig Platz, dass sie umbrach.
            Column(Modifier.weight(1f)) {
                Text(tx(R.string.mit_code_anmelden), fontSize = 42.sp, fontWeight = FontWeight.Bold, maxLines = 1)
                Spacer(Modifier.height(14.dp))
                Text(Anmeldecode.ERKLAERUNG, color = Tv.label2, fontSize = 20.sp,
                     lineHeight = 29.sp, modifier = Modifier.widthIn(max = 470.dp))
                Spacer(Modifier.height(22.dp))
                Box(
                    Modifier
                        .widthIn(max = 470.dp).fillMaxWidth().height(132.dp)
                        .clip(RoundedCornerShape(24.dp))
                        .background(Color(0x14FFFFFF))
                        .border(1.dp, Color(0x1FFFFFFF), RoundedCornerShape(24.dp)),
                    contentAlignment = Alignment.Center,
                ) {
                    val c = code
                    if (c == null) {
                        CircularProgressIndicator(color = Tv.label2)
                    } else {
                        Text(c.anzeige, fontSize = 76.sp, fontWeight = FontWeight.Bold,
                             fontFamily = FontFamily.Monospace, letterSpacing = 6.sp,
                             textAlign = TextAlign.Center, maxLines = 1)
                    }
                }
                Spacer(Modifier.height(14.dp))
                Text(if (code == null) tx(R.string.code_wird_geholt) else Anmeldecode.restText(rest),
                     color = Tv.label3, fontSize = 18.sp)
                fehler?.let {
                    Spacer(Modifier.height(10.dp))
                    Text(it, color = Tv.bad, fontSize = 16.sp, modifier = Modifier.widthIn(max = 470.dp))
                }
            }
            // Rechts der andere Weg — sichtbar zweitrangig.
            Column(Modifier.padding(start = 48.dp).width(308.dp)) {
                Text(tx(R.string.oder_hier_am_fernseher), color = Tv.label2, fontSize = 18.sp,
                     fontWeight = FontWeight.SemiBold)
                Spacer(Modifier.height(16.dp))
                TvButton(profilHierText, modifier = Modifier.focusRequester(anfang)) { onProfilHier() }
                Spacer(Modifier.height(14.dp))
                TvButton(tx(R.string.server_wechseln)) { onServerWechseln() }
                serverName?.let {
                    Spacer(Modifier.height(16.dp))
                    Text(tx(R.string.verbunden_mit_x, it), color = Tv.label3, fontSize = 16.sp,
                         maxLines = 1, overflow = androidx.compose.ui.text.style.TextOverflow.Ellipsis)
                }
            }
        }
    }
}
