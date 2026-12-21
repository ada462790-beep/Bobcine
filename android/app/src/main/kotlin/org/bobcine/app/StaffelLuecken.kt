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
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.alpha
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.ColorFilter
import androidx.compose.ui.graphics.ColorMatrix
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import coil.compose.AsyncImage
import org.bobcine.core.FehlendeFolge
import org.bobcine.core.FehlendeStaffel
import org.bobcine.core.Texte
import org.bobcine.core.Tx
import org.bobcine.core.WunschStand

/*
 * Fehlende Staffeln und Folgen auf der Seite einer Serie — wie im Browser
 * (app.js, staffelFehltInfo/fehlendeFolgeZeile) und wie fehlende Filme
 * einer Reihe (FehlendKarte): ohne Farbe, blasser, nicht abspielbar.
 */

/**
 * Die Info zu einer fehlenden Staffel, die in der Leiste gewählt ist:
 * Poster, Name, „Nicht vorhanden · 8 Folgen" oder „Kommt am …", darunter
 * „Wünschen" — oder, ist sie schon gewünscht, der Stand.
 */
@Composable
internal fun StaffelFehltInfo(
    model: BobcineViewModel,
    f: FehlendeStaffel,
    wunsch: WunschStand?,
    laeuft: Boolean,
    meldung: String?,
    onWuenschen: () -> Unit,
) {
    Row(
        Modifier.fillMaxWidth().padding(horizontal = 16.dp, vertical = 8.dp)
            .clip(RoundedCornerShape(14.dp)).background(Bobcine.surface).padding(14.dp),
        verticalAlignment = Alignment.Top,
    ) {
        Box(
            Modifier.width(96.dp).height(144.dp).clip(RoundedCornerShape(10.dp))
                .background(Brush.linearGradient(listOf(Color(0xFF1C1C21), Color(0xFF0D0D10))))
                .border(1.dp, Bobcine.label3.copy(alpha = 0.25f), RoundedCornerShape(10.dp)),
            contentAlignment = Alignment.Center,
        ) {
            val url = model.client.bildUrl(f.poster)
            if (url == null) {
                Text(f.titel, color = Bobcine.label3, fontSize = 13.sp, fontWeight = FontWeight.SemiBold,
                     textAlign = TextAlign.Center, maxLines = 3, modifier = Modifier.padding(6.dp))
            } else {
                AsyncImage(model = url, contentDescription = null, contentScale = ContentScale.Crop,
                           colorFilter = ColorFilter.colorMatrix(ColorMatrix().apply { setToSaturation(0f) }),
                           alpha = 0.45f, modifier = Modifier.fillMaxSize())
            }
        }
        Spacer(Modifier.width(14.dp))
        Column(Modifier.weight(1f)) {
            Text(f.titel, fontSize = 17.sp, fontWeight = FontWeight.SemiBold)
            Text(f.hinweis, fontSize = 13.sp, color = Bobcine.label2, modifier = Modifier.padding(top = 2.dp))
            Text(f.satz, fontSize = 13.sp, color = Bobcine.label3, modifier = Modifier.padding(top = 8.dp))
            Spacer(Modifier.height(10.dp))
            when {
                wunsch != null -> Text("✓ " + wunsch.text, fontSize = 14.sp, color = Bobcine.good,
                                       fontWeight = FontWeight.SemiBold)
                f.erschienen -> QuietButton(Texte.t(Tx.WUENSCHEN), enabled = !laeuft) { onWuenschen() }
            }
            meldung?.let { Text(it, fontSize = 12.sp, color = Bobcine.label2, modifier = Modifier.padding(top = 4.dp)) }
        }
    }
}

/**
 * Eine fehlende Folge: blass, mit gestreiftem Platz statt Bild, ohne
 * Abspielen — rechts statt „Ansehen" „Wünschen" oder der Stand des
 * Wunschs (auch eines offenen für die ganze Staffel), wie im Browser.
 */
@Composable
internal fun FehlendeFolgeZeile(
    f: FehlendeFolge,
    wunsch: WunschStand? = f.wunsch,
    laeuft: Boolean = false,
    meldung: String? = null,
    onWuenschen: (() -> Unit)? = null,
) {
    Column(Modifier.fillMaxWidth()) {
        Row(
            Modifier.fillMaxWidth().padding(start = 16.dp, end = 16.dp, top = 8.dp, bottom = 8.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            Row(
                Modifier.weight(1f).semantics(mergeDescendants = true) { contentDescription = "${f.nr} ${f.name}, ${f.hinweis}" },
                verticalAlignment = Alignment.Top,
            ) {
                Box(
                    Modifier.width(128.dp).height(72.dp).clip(RoundedCornerShape(8.dp))
                        .background(Brush.linearGradient(listOf(Bobcine.fill, Color.Transparent, Bobcine.fill)))
                        .border(1.dp, Bobcine.label3.copy(alpha = 0.25f), RoundedCornerShape(8.dp)),
                    contentAlignment = Alignment.BottomStart,
                ) {
                    Text(if (f.erschienen) Texte.t(Tx.REIHE_NICHT_VORHANDEN) else Texte.t(Tx.NOCH_NICHT_AUSGESTRAHLT),
                         fontSize = 10.sp, color = Color.White, fontWeight = FontWeight.SemiBold, maxLines = 1,
                         overflow = TextOverflow.Ellipsis,
                         modifier = Modifier.padding(6.dp).clip(RoundedCornerShape(6.dp))
                             .background(Color(0x9E000000)).padding(horizontal = 6.dp, vertical = 2.dp))
                }
                Spacer(Modifier.width(12.dp))
                Column(Modifier.weight(1f).alpha(0.62f)) {
                    Row(verticalAlignment = Alignment.CenterVertically) {
                        Text(f.nr.toString(), fontSize = 14.sp, color = Bobcine.label3, modifier = Modifier.padding(end = 8.dp))
                        Text(f.name, fontSize = 14.sp, maxLines = 1, overflow = TextOverflow.Ellipsis)
                    }
                    Text(f.hinweis, fontSize = 12.sp, color = Bobcine.label3)
                }
            }
            when {
                wunsch != null -> Text("✓ " + wunsch.text, fontSize = 13.sp, color = Bobcine.good,
                                       fontWeight = FontWeight.SemiBold, modifier = Modifier.padding(start = 8.dp))
                f.erschienen && onWuenschen != null -> Box(Modifier.padding(start = 8.dp)) {
                    QuietButton(Texte.t(Tx.WUENSCHEN), enabled = !laeuft) { onWuenschen() }
                }
            }
        }
        meldung?.let {
            Text(it, fontSize = 12.sp, color = Bobcine.label2,
                 modifier = Modifier.padding(start = 16.dp, end = 16.dp, bottom = 6.dp))
        }
    }
}
