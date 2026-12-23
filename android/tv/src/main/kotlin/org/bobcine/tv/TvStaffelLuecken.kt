// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package org.bobcine.tv

import androidx.compose.animation.core.animateFloatAsState
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.focusable
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.Text
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.alpha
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
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import coil.compose.AsyncImage
import org.bobcine.core.*

/*
 * Fehlende Staffeln und Folgen auf dem Fernseher — wie im Browser und auf
 * dem Handy (StaffelLuecken.kt in bobcine-core): fehlende Staffeln
 * ausgegraut in der Leiste, gewählt steht ihre Info mit „Wünschen" da;
 * fehlende Folgen als blasse Karten zwischen den vorhandenen. Wünschen
 * ist keine Verwaltung — das geht auch hier.
 */

/**
 * Die Info zu einer fehlenden Staffel: Poster ohne Farbe, Name, Stand und
 * „Wünschen" (OK wünscht) — oder, ist sie schon gewünscht, der Stand.
 */
@Composable
internal fun TvStaffelFehltInfo(
    client: ApiClient,
    f: FehlendeStaffel,
    wunsch: WunschStand?,
    laeuft: Boolean,
    meldung: String?,
    onWuenschen: () -> Unit,
) {
    Row(verticalAlignment = Alignment.Top, modifier = Modifier.padding(vertical = 12.dp)) {
        Box(
            Modifier.width(150.dp).height(225.dp).clip(RoundedCornerShape(10.dp))
                .background(Color(0xFF101014)).border(1.dp, Color(0x29FFFFFF), RoundedCornerShape(10.dp)),
            contentAlignment = Alignment.Center,
        ) {
            val url = client.bildUrl(f.poster)
            if (url == null) {
                Text(f.titel, color = Tv.label3, fontSize = 16.sp, textAlign = TextAlign.Center,
                     modifier = Modifier.padding(12.dp))
            } else {
                AsyncImage(model = url, contentDescription = null, contentScale = ContentScale.Crop,
                           colorFilter = ColorFilter.colorMatrix(ColorMatrix().apply { setToSaturation(0f) }),
                           alpha = 0.4f, modifier = Modifier.fillMaxSize())
            }
        }
        Spacer(Modifier.width(28.dp))
        Column(Modifier.widthIn(max = 640.dp)) {
            Text(f.titel, fontSize = 26.sp, fontWeight = FontWeight.SemiBold)
            Spacer(Modifier.height(6.dp))
            Text(f.hinweis, color = Tv.label2, fontSize = 18.sp)
            Spacer(Modifier.height(10.dp))
            Text(f.satz, color = Tv.label3, fontSize = 17.sp)
            Spacer(Modifier.height(18.dp))
            when {
                // Fokussierbar: Stand der Fokus auf „Wünschen", verschwände
                // er sonst mit dem Knopf — und die Fernbedienung zeigte
                // nirgends mehr hin.
                wunsch != null -> TvStand("✓ " + wunsch.text)
                f.erschienen -> TvButton(Texte.t(Tx.WUENSCHEN) + if (laeuft) " …" else "") { if (!laeuft) onWuenschen() }
            }
            meldung?.let { Spacer(Modifier.height(8.dp)); Text(it, color = Tv.label2, fontSize = 16.sp) }
        }
    }
}

/**
 * Eine fehlende Folge: fokussierbar zum Blättern, blass, ohne Abspielen.
 * Ist sie gesendet und noch nicht gewünscht, wünscht ein Druck auf OK sie
 * (wie „Wünschen" im Browser); darunter steht dann der Stand.
 */
@Composable
internal fun TvFehlendeFolgeKarte(
    f: FehlendeFolge,
    wunsch: WunschStand? = f.wunsch,
    laeuft: Boolean = false,
    meldung: String? = null,
    onWuenschen: (() -> Unit)? = null,
) {
    var fokussiert by remember { mutableStateOf(false) }
    val skalierung by animateFloatAsState(if (fokussiert) 1.04f else 1f, label = "fokus")
    val wuenschbar = f.erschienen && wunsch == null && onWuenschen != null
    Column(
        Modifier.width(280.dp).scale(skalierung)
            .onFocusChanged { fokussiert = it.isFocused }
            .semantics(mergeDescendants = true) { contentDescription = "${f.nr} ${f.name}, ${f.hinweis}" }
            .then(if (wuenschbar) Modifier.clickable(role = Role.Button) { if (!laeuft) onWuenschen?.invoke() }
                  else Modifier.focusable())
    ) {
        Box(
            Modifier.width(280.dp).height(158.dp).clip(RoundedCornerShape(10.dp))
                .background(Color(0xFF101014))
                .border(if (fokussiert) 3.dp else 1.dp, if (fokussiert) Color.White else Color(0x29FFFFFF), RoundedCornerShape(10.dp)),
            contentAlignment = Alignment.BottomStart,
        ) {
            Text(if (f.erschienen) Texte.t(Tx.REIHE_NICHT_VORHANDEN) else Texte.t(Tx.NOCH_NICHT_AUSGESTRAHLT),
                 color = Color.White, fontSize = 14.sp, fontWeight = FontWeight.SemiBold, maxLines = 1,
                 modifier = Modifier.padding(10.dp).clip(CircleShape).background(Color(0x9E000000))
                     .padding(horizontal = 10.dp, vertical = 3.dp))
        }
        Spacer(Modifier.height(10.dp))
        Column(Modifier.alpha(0.62f)) {
            Text("${f.nr}  ${f.name}", fontSize = 17.sp, maxLines = 1, overflow = TextOverflow.Ellipsis)
            Text(f.hinweis, color = Tv.label3, fontSize = 14.sp, maxLines = 1, overflow = TextOverflow.Ellipsis)
        }
        when {
            wunsch != null -> Text("✓ " + wunsch.text, color = Tv.good, fontSize = 15.sp, fontWeight = FontWeight.SemiBold,
                                   maxLines = 1, overflow = TextOverflow.Ellipsis)
            // Während der Wunsch unterwegs ist: „Wünschen …" statt nichts.
            wuenschbar -> Text(if (laeuft) Texte.t(Tx.WUENSCHEN) + " …" else "+ " + Texte.t(Tx.WUENSCHEN),
                               color = if (fokussiert && !laeuft) Color.White else Tv.label2,
                               fontSize = 15.sp, fontWeight = FontWeight.SemiBold)
        }
        meldung?.let { Text(it, color = Tv.label2, fontSize = 13.sp, maxLines = 2, overflow = TextOverflow.Ellipsis) }
    }
}

/** „+ Staffel 2 wünschen" unter einer Serie, die schon da ist (Wunsch-Vorschläge). */
@Composable
internal fun TvStaffelVorschlagZeile(titel: String, zusatz: String?, marke: String?, onWahl: () -> Unit) {
    var fokussiert by remember { mutableStateOf(false) }
    Row(
        Modifier.widthIn(max = 980.dp).fillMaxWidth()
            .onFocusChanged { fokussiert = it.isFocused }
            .clickable(role = Role.Button, onClick = onWahl)
            .clip(RoundedCornerShape(14.dp))
            .background(if (fokussiert) Color(0x33FFFFFF) else Color.Transparent)
            .padding(start = 76.dp, end = 16.dp, top = 6.dp, bottom = 6.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Text("+", color = Tv.accent, fontSize = 20.sp, fontWeight = FontWeight.Bold,
             modifier = Modifier.clip(CircleShape).background(Color(0x22FFFFFF)).padding(horizontal = 11.dp, vertical = 1.dp))
        Spacer(Modifier.width(14.dp))
        Column(Modifier.weight(1f)) {
            Text(titel, color = Tv.accent, fontSize = 19.sp, fontWeight = FontWeight.SemiBold)
            zusatz?.let { Text(it, color = Tv.label2, fontSize = 15.sp, maxLines = 1, overflow = TextOverflow.Ellipsis) }
        }
        marke?.let {
            Text(it, color = Tv.label2, fontSize = 15.sp, fontWeight = FontWeight.SemiBold,
                 modifier = Modifier.clip(CircleShape).background(Color(0x3D787880)).padding(horizontal = 14.dp, vertical = 5.dp))
        }
    }
}

/**
 * Ein Stand, wo vorher ein Knopf war („✓ Gewünscht", „Schon alles
 * gewünscht"): fokussierbar und mit sichtbarem Fokus, aber ohne Aktion.
 * So bleibt der Fokus stehen, wenn der Knopf unter ihm zum Stand wird.
 */
@Composable
internal fun TvStand(text: String) {
    var fokussiert by remember { mutableStateOf(false) }
    Box(
        Modifier
            .onFocusChanged { fokussiert = it.isFocused }
            .focusable()
            .clip(RoundedCornerShape(28.dp))
            .background(if (fokussiert) Color(0x33FFFFFF) else Color.Transparent)
            .border(if (fokussiert) 2.dp else 0.dp, if (fokussiert) Color.White else Color.Transparent,
                    RoundedCornerShape(28.dp))
            .padding(horizontal = 28.dp, vertical = 12.dp),
    ) {
        Text(text, color = Tv.good, fontSize = 18.sp, fontWeight = FontWeight.SemiBold, maxLines = 1)
    }
}
