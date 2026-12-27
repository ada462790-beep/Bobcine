// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package org.bobcine.tv

import androidx.activity.compose.BackHandler
import androidx.compose.foundation.background
import androidx.compose.foundation.focusable
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.Text
import androidx.compose.runtime.*
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.focus.FocusRequester
import androidx.compose.ui.focus.focusRequester
import androidx.compose.ui.focus.onFocusChanged
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import org.bobcine.core.Drittsoftware

/**
 * Profil › Über Bobcine › Lizenzen der Drittsoftware: jede Bibliothek der
 * App mit Lizenz, Lizenztext und den Hinweisen (NOTICE) aus dem Paket —
 * aus dem Asset, das beim Bauen entsteht (drittsoftware.gradle.kts). Der
 * Fernseher hat oft keinen Browser; darum alles in der App, ohne Links
 * zum Antippen.
 */
@Composable
internal fun TvDrittsoftware(onZurueck: () -> Unit) {
    val ctx = LocalContext.current
    var daten by remember { mutableStateOf<Drittsoftware?>(null) }
    var offen by remember { mutableStateOf<Drittsoftware.Bibliothek?>(null) }
    LaunchedEffect(Unit) {
        daten = withContext(Dispatchers.IO) {
            Drittsoftware.lesen(runCatching {
                ctx.assets.open("drittsoftware.json").use { it.readBytes().toString(Charsets.UTF_8) }
            }.getOrNull())
        }
    }
    BackHandler { if (offen != null) offen = null else onZurueck() }
    // Der Fokus gehört in die Liste: Ohne das stand er auf „Startseite" in
    // der Leiste, und ein OK führte von der Seite weg.
    val anfang = remember { FocusRequester() }
    LaunchedEffect(daten, offen == null) {
        if (daten == null || offen != null) return@LaunchedEffect
        kotlinx.coroutines.delay(120)
        runCatching { anfang.requestFocus() }
    }

    offen?.let { b ->
        TvBibliothek(b, daten?.lizenztexte ?: emptyMap())
        return
    }
    LazyColumn(contentPadding = PaddingValues(start = 56.dp, end = 56.dp, top = 32.dp, bottom = 64.dp)) {
        item {
            Text(tx(R.string.lizenzen_drittsoftware), fontSize = 36.sp, fontWeight = FontWeight.Bold)
            Text(tx(R.string.drittsoftware_einleitung), color = Tv.label2, fontSize = 18.sp,
                 modifier = Modifier.padding(top = 6.dp, bottom = 18.dp).widthIn(max = 980.dp))
        }
        val d = daten
        when {
            d == null -> item { TvLadeZeile() }
            d.bibliotheken.isEmpty() -> item { Text(tx(R.string.drittsoftware_leer), color = Tv.label2, fontSize = 18.sp) }
            else -> items(d.bibliotheken, key = { it.kennung }) { b ->
                TvEinstellung(b.name, wert = b.lizenzNamen,
                              modifier = if (b === d.bibliotheken.first()) Modifier.focusRequester(anfang) else Modifier) { offen = b }
            }
        }
    }
}

@Composable
private fun TvBibliothek(b: Drittsoftware.Bibliothek, lizenztexte: Map<String, String>) {
    // Lange Texte in Absätzen; jeder lässt sich fokussieren, damit die
    // Fernbedienung durch den Text blättern kann.
    val absaetze = remember(b) {
        buildList {
            b.hinweise.forEach { h -> add(h.datei to h.text.split(Regex("\n\\s*\n"))) }
            b.texte(lizenztexte).forEach { (k, t) -> add(k to t.split(Regex("\n\\s*\n"))) }
        }
    }
    LazyColumn(contentPadding = PaddingValues(start = 56.dp, end = 56.dp, top = 32.dp, bottom = 64.dp)) {
        item {
            Column(Modifier.widthIn(max = 1100.dp).focusable()) {
                Text(b.name, fontSize = 32.sp, fontWeight = FontWeight.Bold)
                Text(b.kennung, color = Tv.label2, fontSize = 18.sp)
                org.bobcine.core.Quelle(b.name, b.url).sichereUrl?.let {
                    Text(tx(R.string.projektseite) + ": " + it, color = Tv.label2, fontSize = 16.sp,
                         modifier = Modifier.padding(top = 4.dp))
                }
                Spacer(Modifier.height(12.dp))
                b.lizenzen.forEach { l ->
                    Text(l.name.ifBlank { l.url }, fontSize = 20.sp, fontWeight = FontWeight.SemiBold)
                    l.sichereUrl?.let { Text(it, color = Tv.label2, fontSize = 16.sp) }
                }
            }
        }
        absaetze.forEach { (titel, teile) ->
            item {
                Text(titel, color = Tv.label2, fontSize = 18.sp, fontWeight = FontWeight.SemiBold,
                     modifier = Modifier.padding(top = 22.dp, bottom = 8.dp))
            }
            items(teile.size) { i -> TvAbsatz(teile[i].trim()) }
        }
    }
}

@Composable
private fun TvAbsatz(text: String) {
    var fokussiert by remember { mutableStateOf(false) }
    Text(text, color = if (fokussiert) Color.White else Tv.label2, fontSize = 15.sp, lineHeight = 21.sp,
         fontFamily = FontFamily.Monospace,
         modifier = Modifier.widthIn(max = 1100.dp)
             .onFocusChanged { fokussiert = it.isFocused }
             .focusable()
             .clip(RoundedCornerShape(10.dp))
             .background(if (fokussiert) Color(0x22FFFFFF) else Color.Transparent)
             .padding(horizontal = 10.dp, vertical = 6.dp))
}
