// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package org.bobcine.app

import android.content.Context
import android.content.Intent
import android.net.Uri
import androidx.activity.compose.BackHandler
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.ArrowBack
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import org.bobcine.core.Drittsoftware

/** Das Asset aus dem Bau (drittsoftware.gradle.kts) — fehlt es, eine leere Liste. */
suspend fun drittsoftwareLaden(ctx: Context): Drittsoftware = withContext(Dispatchers.IO) {
    Drittsoftware.lesen(runCatching {
        ctx.assets.open("drittsoftware.json").use { it.readBytes().toString(Charsets.UTF_8) }
    }.getOrNull())
}

/**
 * Einstellungen › Über › Lizenzen der Drittsoftware: jede Bibliothek, die
 * in der App steckt, mit Lizenz, Lizenztext und den Hinweisen (NOTICE) aus
 * dem Paket. Apache-2.0 und die übrigen Lizenzen verlangen, dass das mit
 * jeder Kopie mitgeht — darum in der App selbst, ohne Netz.
 */
@Composable
fun DrittsoftwareScreen(onBack: () -> Unit) {
    val ctx = LocalContext.current
    var daten by remember { mutableStateOf<Drittsoftware?>(null) }
    var offen by remember { mutableStateOf<Drittsoftware.Bibliothek?>(null) }
    LaunchedEffect(Unit) { daten = drittsoftwareLaden(ctx) }

    offen?.let { b ->
        BackHandler { offen = null }
        BibliothekSeite(b, daten?.lizenztexte ?: emptyMap(), onBack = { offen = null })
        return
    }

    LazyColumn(Modifier.fillMaxSize(), contentPadding = PaddingValues(16.dp)) {
        item {
            IconButton(onClick = onBack) { Icon(Icons.Filled.ArrowBack, tx(R.string.zurueck), tint = Color.White) }
            Spacer(Modifier.height(8.dp))
            Text(tx(R.string.lizenzen_drittsoftware), fontSize = 28.sp, fontWeight = FontWeight.Bold)
            Spacer(Modifier.height(6.dp))
            Text(tx(R.string.drittsoftware_einleitung), color = Bobcine.label2, fontSize = 14.sp)
            Spacer(Modifier.height(14.dp))
        }
        val d = daten
        when {
            d == null -> item { CircularProgressIndicator(color = Bobcine.label2) }
            d.bibliotheken.isEmpty() -> item { Text(tx(R.string.drittsoftware_leer), color = Bobcine.label2) }
            else -> items(d.bibliotheken, key = { it.kennung }) { b ->
                ListItem(
                    headlineContent = { Text(b.name, maxLines = 1, overflow = TextOverflow.Ellipsis) },
                    supportingContent = {
                        Text(listOf(b.kennung, b.lizenzNamen).filter { it.isNotBlank() }.joinToString("\n"),
                             color = Bobcine.label3, fontSize = 12.sp)
                    },
                    trailingContent = { Text("›", color = Bobcine.label3, fontSize = 20.sp) },
                    colors = ListItemDefaults.colors(containerColor = Bobcine.background),
                    modifier = Modifier.clickableRow { offen = b })
            }
        }
    }
}

@Composable
private fun BibliothekSeite(b: Drittsoftware.Bibliothek, lizenztexte: Map<String, String>, onBack: () -> Unit) {
    val ctx = LocalContext.current
    fun oeffnen(url: String) {
        runCatching { ctx.startActivity(Intent(Intent.ACTION_VIEW, Uri.parse(url))) }
    }
    // Lange Texte (die Hinweise von Google Play services sind einige
    // hundert Kilobyte) in Absätzen — eine einzige Textfläche wäre zäh.
    val absaetze = remember(b) {
        buildList {
            b.hinweise.forEach { h -> add(h.datei to h.text.split(Regex("\n\\s*\n"))) }
            b.texte(lizenztexte).forEach { (k, t) -> add(k to t.split(Regex("\n\\s*\n"))) }
        }
    }
    LazyColumn(Modifier.fillMaxSize(), contentPadding = PaddingValues(16.dp)) {
        item {
            IconButton(onClick = onBack) { Icon(Icons.Filled.ArrowBack, tx(R.string.zurueck), tint = Color.White) }
            Spacer(Modifier.height(8.dp))
            Text(b.name, fontSize = 24.sp, fontWeight = FontWeight.Bold)
            Text(b.kennung, color = Bobcine.label2, fontSize = 13.sp)
            org.bobcine.core.Quelle(b.name, b.url).sichereUrl?.let { url ->
                Text(tx(R.string.projektseite) + ": " + url.removePrefix("https://").removePrefix("http://"),
                     color = Bobcine.accent, fontSize = 14.sp,
                     modifier = Modifier.padding(top = 6.dp).clickableRow { oeffnen(url) })
            }
            Spacer(Modifier.height(14.dp))
            b.lizenzen.forEach { l ->
                Text(l.name.ifBlank { l.url }, fontWeight = FontWeight.SemiBold, fontSize = 15.sp)
                l.sichereUrl?.let { url ->
                    Text(url, color = Bobcine.accent, fontSize = 13.sp,
                         modifier = Modifier.padding(bottom = 6.dp).clickableRow { oeffnen(url) })
                }
            }
        }
        absaetze.forEach { (titel, teile) ->
            item {
                Spacer(Modifier.height(18.dp))
                Text(titel, fontWeight = FontWeight.SemiBold, color = Bobcine.label2, fontSize = 13.sp)
                Spacer(Modifier.height(6.dp))
            }
            items(teile.size) { i ->
                Text(teile[i].trim(), color = Bobcine.label2, fontSize = 12.sp, lineHeight = 16.sp,
                     fontFamily = FontFamily.Monospace, modifier = Modifier.padding(bottom = 8.dp))
            }
        }
        item { Spacer(Modifier.height(28.dp)) }
    }
}
