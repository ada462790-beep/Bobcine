// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren
//
// Veröffentlicht unter der GNU Affero General Public License v3.0.
// Der vollständige Text steht in der Datei LICENSE.
// SPDX-License-Identifier: AGPL-3.0-only

package org.bobcine.tv

import androidx.compose.animation.core.animateFloatAsState
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.Text
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.scale
import androidx.compose.ui.focus.onFocusChanged
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.ColorFilter
import androidx.compose.ui.graphics.ColorMatrix
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import coil.compose.AsyncImage
import org.bobcine.core.*

/**
 * Ein Film der Reihe, der in der Mediathek fehlt (Issue #3): fokussierbar
 * wie jede Karte, aber blasser und ohne Farbe. Darunter „Nicht vorhanden"
 * oder „Erscheint am …" und der Knopf „Wünschen" — OK auf der Karte
 * wünscht. Ist er schon gewünscht, steht der Stand da und OK tut nichts;
 * meldet der Server, er sei inzwischen da (409), öffnet OK den Titel.
 * Abspielen lässt sich ein fehlender Film nie.
 */
@Composable
internal fun TvFehlendKarte(
    client: ApiClient,
    film: FehlenderFilm,
    wunsch: WunschStand?,
    schonDa: SchonDa?,
    laeuft: Boolean,
    meldung: String?,
    onFocus: () -> Unit,
    onClick: () -> Unit,
    modifier: Modifier = Modifier,
    breite: Dp = 220.dp,
) {
    var fokussiert by remember { mutableStateOf(false) }
    val skalierung by animateFloatAsState(if (fokussiert) 1.08f else 1f, label = "fokus")
    val beschreibung = film.titelZeile + ", " + film.hinweis

    Column(
        modifier
            .width(breite)
            .scale(skalierung)
            .onFocusChanged { if (it.isFocused) { fokussiert = true; onFocus() } else fokussiert = false }
            .semantics { contentDescription = beschreibung }
            .clickable(role = Role.Button, onClick = onClick)
    ) {
        Box(
            Modifier
                .width(breite).height(breite * 1.5f)
                .clip(RoundedCornerShape(10.dp))
                .background(Color(0xFF101014))
                .then(if (fokussiert) Modifier.border(3.dp, Color.White, RoundedCornerShape(10.dp))
                      else Modifier.border(1.dp, Color(0x29FFFFFF), RoundedCornerShape(10.dp))),
            contentAlignment = Alignment.Center,
        ) {
            val url = client.fehlendPosterUrl(film)
            if (url == null) {
                Text(film.titel, color = Tv.label3, fontSize = 16.sp,
                     textAlign = TextAlign.Center, modifier = Modifier.padding(12.dp))
            } else {
                AsyncImage(model = url, contentDescription = null,
                           contentScale = ContentScale.Crop,
                           // Ohne Farbe und blasser — unter dem Fokus etwas deutlicher.
                           colorFilter = ColorFilter.colorMatrix(ColorMatrix().apply { setToSaturation(0f) }),
                           alpha = if (fokussiert) 0.7f else 0.4f,
                           modifier = Modifier.fillMaxSize())
            }
        }
        Spacer(Modifier.height(10.dp))
        Text(film.titel, fontSize = 16.sp, color = Tv.label2, maxLines = 1, overflow = TextOverflow.Ellipsis)
        Text(film.hinweis, color = Tv.label3, fontSize = 14.sp, maxLines = 1, overflow = TextOverflow.Ellipsis)
        Spacer(Modifier.height(8.dp))
        when {
            schonDa != null -> {
                Text(schonDa.satz, color = Tv.label2, fontSize = 14.sp, maxLines = 2, overflow = TextOverflow.Ellipsis)
                Spacer(Modifier.height(6.dp))
                TvPille(Texte.t(Tx.ANSEHEN), hell = fokussiert)
            }
            wunsch != null -> {
                Text("✓ " + wunsch.text, color = Tv.good, fontSize = 15.sp, fontWeight = FontWeight.SemiBold,
                     maxLines = 1, overflow = TextOverflow.Ellipsis)
                meldung?.let { Text(it, color = Tv.label2, fontSize = 13.sp, maxLines = 2, overflow = TextOverflow.Ellipsis) }
            }
            else -> {
                TvPille(tx(R.string.wuenschen), hell = fokussiert && !laeuft)
                meldung?.let { Text(it, color = Tv.bad, fontSize = 13.sp, maxLines = 2, overflow = TextOverflow.Ellipsis) }
            }
        }
    }
}

/** Ein kleiner Knopf unter einer Karte — er gehört zur Karte, die den Fokus trägt. */
@Composable
private fun TvPille(text: String, hell: Boolean) {
    Text(text, fontSize = 15.sp, fontWeight = FontWeight.SemiBold,
         color = if (hell) Color.Black else Color.White, maxLines = 1,
         modifier = Modifier.clip(CircleShape)
             .background(if (hell) Color.White else Color(0x22FFFFFF))
             .padding(horizontal = 16.dp, vertical = 6.dp))
}
