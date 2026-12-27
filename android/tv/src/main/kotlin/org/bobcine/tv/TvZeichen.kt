// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package org.bobcine.tv

import androidx.compose.animation.core.animateFloatAsState
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.material3.Text
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.scale
import androidx.compose.ui.focus.onFocusChanged
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.StrokeCap
import androidx.compose.ui.graphics.StrokeJoin
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.graphics.drawscope.scale
import androidx.compose.ui.graphics.drawscope.translate
import androidx.compose.ui.graphics.vector.PathParser
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.clearAndSetSemantics
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.selected
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp

/**
 * Die Zeichen auf den Knöpfen, selbst gezogen in einem 24 × 24-Feld. Als
 * Schriftzeichen („♥", „▶") sahen sie auf jedem Fernseher anders aus.
 */
internal enum class TvZeichen(internal val pfad: String, internal val immerVoll: Boolean = false) {
    SPIELEN("M8 5.2 L18.6 12 L8 18.8 Z", immerVoll = true),
    MERKEN("M7 3.6 H17 A1.2 1.2 0 0 1 18.2 4.8 V20.4 L12 16 L5.8 20.4 V4.8 A1.2 1.2 0 0 1 7 3.6 Z"),
    HERZ("M12 20.2 C6.8 16.1 3 12.9 3 8.9 C3 6.2 5.1 4.3 7.5 4.3 C9.3 4.3 11 5.3 12 7 " +
        "C13 5.3 14.7 4.3 16.5 4.3 C18.9 4.3 21 6.2 21 8.9 C21 12.9 17.2 16.1 12 20.2 Z"),
    GESEHEN("M12 3 A9 9 0 1 1 12 21 A9 9 0 1 1 12 3 Z"),
    LISTE("M3.5 6 H16 M3.5 11 H16 M3.5 16 H10 M17.5 13.5 V20.5 M14 17 H21"),
    STERN("M12 3.2 L14.7 8.8 L20.8 9.6 L16.4 13.9 L17.4 20 L12 17.1 L6.6 20 L7.6 13.9 L3.2 9.6 L9.3 8.8 Z"),
}

private const val HAKEN = "M7.8 12.3 L10.7 15.2 L16.2 9.4"

/** Ein Zeichen; [voll]: ausgemalt (gemerkt, Favorit, gesehen, bewertet). [grund] zieht dann den Haken nach. */
@Composable
internal fun TvZeichenBild(zeichen: TvZeichen, farbe: Color, groesse: Dp, modifier: Modifier = Modifier,
                           voll: Boolean = false, grund: Color = Color.Black) {
    val pfad = remember(zeichen) { PathParser().parsePathString(zeichen.pfad).toPath() }
    val haken = remember { PathParser().parsePathString(HAKEN).toPath() }
    Canvas(modifier.size(groesse)) {
        val f = size.minDimension / 24f
        val strich = Stroke(1.9f, cap = StrokeCap.Round, join = StrokeJoin.Round)
        translate((size.width - 24f * f) / 2, (size.height - 24f * f) / 2) {
            scale(f, f, pivot = Offset.Zero) {
                if (voll || zeichen.immerVoll) drawPath(pfad, farbe)
                drawPath(pfad, farbe, style = strich)
                if (zeichen == TvZeichen.GESEHEN) drawPath(haken, if (voll) grund else farbe, style = strich)
            }
        }
    }
}

/**
 * Ein runder Knopf der Titelseite mit seinem Wort darunter — wie im Browser
 * und am Telefon. Als breite Pillen passten die fünf nicht nebeneinander:
 * Die letzte stand halb über dem Bildrand.
 *
 * [an]: das Zeichen ausgemalt, in [anFarbe]. [tut] sagt Bildschirmlesern in
 * einem ganzen Satz, was OK bewirkt.
 */
@Composable
internal fun TvRundKnopf(
    zeichen: TvZeichen,
    wort: String,
    modifier: Modifier = Modifier,
    an: Boolean = false,
    anFarbe: Color? = null,
    tut: String? = null,
    onClick: () -> Unit,
) {
    var fokussiert by remember { mutableStateOf(false) }
    val skalierung by animateFloatAsState(if (fokussiert) 1.1f else 1f, label = "fokus")
    Column(Modifier.width(78.dp), horizontalAlignment = Alignment.CenterHorizontally) {
        val grund = if (fokussiert) Color.White else Color(0xFF2B2B31)
        // Den Fokus hat nur der Kreis, nicht das Wort: Reichte er tiefer als
        // der grosse Knopf daneben, führte „runter" von dort hierher statt
        // zu den Staffeln.
        Box(
            modifier
                .scale(skalierung)
                .size(Tv.AKTION)
                .onFocusChanged { fokussiert = it.isFocused }
                .semantics { contentDescription = wort; selected = an }
                .clickable(role = Role.Button, onClickLabel = tut, onClick = onClick)
                .clip(CircleShape)
                .background(if (fokussiert) Color.White else Color(0x22FFFFFF)),
            contentAlignment = Alignment.Center,
        ) {
            TvZeichenBild(zeichen, voll = an, grund = grund, groesse = 27.dp,
                farbe = if (an && anFarbe != null) anFarbe else if (fokussiert) Color.Black else Color.White)
        }
        Spacer(Modifier.height(9.dp))
        Text(wort, fontSize = 15.sp, lineHeight = 18.sp, textAlign = TextAlign.Center, maxLines = 2,
             overflow = TextOverflow.Ellipsis,
             fontWeight = if (fokussiert) FontWeight.SemiBold else FontWeight.Medium,
             color = if (fokussiert) Color.White else Tv.label2,
             modifier = Modifier.clearAndSetSemantics { })
    }
}
