// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package org.bobcine.app

import androidx.compose.foundation.Canvas
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.ArrowBack
import androidx.compose.material.icons.filled.PlayArrow
import androidx.compose.material3.*
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.StrokeCap
import androidx.compose.ui.graphics.StrokeJoin
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.graphics.drawscope.scale
import androidx.compose.ui.graphics.drawscope.translate
import androidx.compose.ui.graphics.vector.PathParser
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.layout.layout
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.hintText
import androidx.compose.ui.semantics.selected
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.em
import androidx.compose.ui.unit.sp
import coil.compose.AsyncImage
import org.bobcine.core.Figur
import org.bobcine.core.Item
import org.bobcine.core.Profilbild
import org.bobcine.core.TechAbzeichen

/**
 * Das Aussehen — dieselben Werte wie in der Web-App und auf Apple-Geräten,
 * damit sich Bobcine überall gleich anfühlt.
 *
 * Die Schrift kommt vom System. Nichts wird nachgeladen; die App braucht
 * dafür kein Internet.
 */
object Bobcine {
    val background = Color(0xFF050507)
    val surface = Color(0x0FFFFFFF)
    val fill = Color(0x17FFFFFF)
    val hairline = Color(0x14FFFFFF)
    /** Der Kreis hinter den Aktionen der Titelseite. */
    val knopf = Color(0xFF232328)

    val label = Color.White
    // Wie --label-2/--label-3 im Browser (ds-shared.css, v3): beide halten
    // auf dem Hintergrund und auf [fill] mindestens 4,5:1. Vorher 62 % und
    // 38 % Weiss — Letzteres kam nur auf gut 3:1, zu wenig für die kleinen
    // Hinweise, die in dieser Farbe stehen.
    val label2 = Color(0xADEBEBF5)
    val label3 = Color(0x8FEBEBF5)

    /** Der Akzent färbt genau eine Hauptaktion je Ansicht. */
    val accent = Color(0xFF0A84FF)
    val good = Color(0xFF30D158)
    val warn = Color(0xFFFF9F0A)
    val bad = Color(0xFFFF6961)
    val star = Color(0xFFFFD60A)
    /** Der Punkt für Ungelesenes. */
    val marke = Color(0xFFFF453A)

    val posterWidth = 150.dp
    /** In den Reihen am Telefon: ein Ticken kleiner als im Raster. */
    val posterReihe = 132.dp
    /**
     * In den Reihen am Telefon quer: Dort ist das Fenster nur gut 400 dp hoch.
     * Mit 84 dp (Bild 126 dp) passt unter dem Bild der Startseite die erste
     * Reihe samt Titelzeile über die Leiste, statt halb darunter zu liegen.
     */
    val posterQuer = 84.dp
    /** Dasselbe auf einem kleinen Telefon quer (360 dp hoch): Bild 102 dp, Titelzeile gerade über der Leiste. */
    val posterQuerKlein = 68.dp
    /** Die breiten Karten der ersten Reihe am Telefon quer; ihr Bild ist 99 bzw. 81 dp hoch. */
    val breitQuer = 176.dp
    val breitQuerKlein = 144.dp
    val corner = 12.dp

    fun avatarColors(key: String): List<Color> = when (key) {
        "av-b" -> listOf(Color(0xFFE67D54), Color(0xFFC75A4A))
        "av-c" -> listOf(Color(0xFFA885E8), Color(0xFF8261D1))
        "av-d" -> listOf(Color(0xFF9FD4D8), Color(0xFF3F8F99))
        "av-k" -> listOf(Color(0xFF7DC788), Color(0xFF54A66B))
        else -> listOf(Color(0xFF6B9EED), Color(0xFF4278DB))
    }
}

/**
 * Die Schrift von Material, mit einer Zeilenhöhe im Verhältnis zur
 * Schriftgrösse. Material legt sie in sp fest (Fliesstext: 24 sp) — wer nur
 * die Schriftgrösse ändert, behält diese 24 sp, und ein grosser Titel, der
 * umbricht („Mit Code anmelden" in 46 sp, „Avatar – Aufbruch nach Pandora"),
 * stand mit seinen Zeilen ineinander. 1,35 der Schriftgrösse passt für
 * Fliesstext und Überschriften.
 */
internal val BobcineSchrift: Typography = Typography().let { t ->
    val zeilen = 1.35.em
    t.copy(bodyLarge = t.bodyLarge.copy(lineHeight = zeilen),
           bodyMedium = t.bodyMedium.copy(lineHeight = zeilen),
           bodySmall = t.bodySmall.copy(lineHeight = zeilen))
}

@Composable
fun BobcineTheme(content: @Composable () -> Unit) {
    MaterialTheme(
        typography = BobcineSchrift,
        // Alles, was Material sonst aus seinem violetten Grundschema nimmt
        // (Schalterknopf, Dialoge, Menüs, Auswahlfelder), neutral grau und
        // im Blau von Bobcine.
        colorScheme = darkColorScheme(
            primary = Bobcine.accent,
            onPrimary = Color.White,
            primaryContainer = Bobcine.accent,
            onPrimaryContainer = Color.White,
            secondary = Bobcine.accent,
            onSecondary = Color.White,
            secondaryContainer = Color(0xFF2C2C30),
            onSecondaryContainer = Bobcine.label,
            tertiary = Bobcine.accent,
            onTertiary = Color.White,
            background = Bobcine.background,
            surface = Bobcine.background,
            onBackground = Bobcine.label,
            onSurface = Bobcine.label,
            surfaceVariant = Color(0xFF1C1C21),
            onSurfaceVariant = Bobcine.label2,
            surfaceContainerLowest = Bobcine.background,
            surfaceContainerLow = Color(0xFF111114),
            surfaceContainer = Color(0xFF17171B),
            // Dialoge (AlertDialog) nehmen diese Farbe: dieselbe, die die
            // Dialoge mit eigener Angabe tragen — vorher gab es zwei Grautöne.
            surfaceContainerHigh = Color(0xFF16161A),
            surfaceContainerHighest = Color(0xFF242429),
            outline = Bobcine.label3,
            outlineVariant = Color(0x29FFFFFF),
            error = Bobcine.bad,
        ),
        content = content,
    )
}

// ---------------------------------------------------------------- Bausteine

/**
 * Das Profilbild: eine Farbe mit dem Anfangsbuchstaben, eine der
 * eingebauten Figuren oder — mit [bildUrl] — das eigene Bild. Lädt das
 * Bild nicht, bleibt der Buchstabe darunter stehen.
 */
@Composable
fun Avatar(
    initial: String,
    colorKey: String,
    size: androidx.compose.ui.unit.Dp = 40.dp,
    bildUrl: String? = null,
) {
    val figur = Profilbild.figur(colorKey)
    Box(
        modifier = Modifier
            .size(size)
            .clip(CircleShape)
            .then(
                if (figur != null) Modifier.background(Color(figur.farbe))
                else Modifier.background(Brush.linearGradient(Bobcine.avatarColors(colorKey)))),
        contentAlignment = Alignment.Center,
    ) {
        if (figur != null) {
            FigurZeichnung(figur, Modifier.fillMaxSize(0.62f))
        } else {
            Text(initial, fontSize = (size.value * 0.42f).sp,
                 fontWeight = FontWeight.Medium, color = Color.White)
        }
        if (bildUrl != null) {
            AsyncImage(model = bildUrl, contentDescription = null,
                       contentScale = ContentScale.Crop, modifier = Modifier.fillMaxSize())
        }
    }
}

/** Eine eingebaute Figur, weiss gezogen — die Pfade kommen aus bobcine-core. */
@Composable
fun FigurZeichnung(figur: Figur, modifier: Modifier = Modifier) {
    val pfade = remember(figur.name) {
        figur.formen.map { it to PathParser().parsePathString(it.pfad).toPath() }
    }
    Canvas(modifier) {
        val f = size.minDimension / 24f
        translate((size.width - 24f * f) / 2, (size.height - 24f * f) / 2) {
            scale(f, f, pivot = Offset.Zero) {
                pfade.forEach { (form, pfad) ->
                    if (form.gefuellt) drawPath(pfad, Color.White)
                    drawPath(pfad, Color.White,
                             style = Stroke(1.6f, cap = StrokeCap.Round, join = StrokeJoin.Round))
                }
            }
        }
    }
}

/**
 * Die Abzeichen auf einer Karte: links „Neu" oder „3 neue Folgen" in Rot,
 * rechts untereinander 4K und HDR — wie im Browser. Nur, was die Daten
 * hergeben.
 */
@Composable
fun KartenAbzeichen(item: Item, modifier: Modifier = Modifier, gross: Boolean = false) {
    // „Neu" nur, solange man den Titel noch nicht angefangen hat — wie im
    // Browser. Sonst stünde es eine Woche lang auf allem, was man längst
    // kennt, und in „Weiterschauen" neben dem eigenen Fortschritt.
    val links = (if (item.neu && (item.finished || item.progress > 1)) item.copy(neu = false) else item).abzeichenLinks
    val rechts = item.abzeichenRechts
    if (links == null && rechts.isEmpty()) return
    Row(
        modifier.fillMaxWidth().padding(if (gross) 10.dp else 7.dp),
        horizontalArrangement = Arrangement.SpaceBetween,
        verticalAlignment = Alignment.Top,
    ) {
        if (links != null) AbzeichenPille(links, Color(0xFFFF453A), gross) else Spacer(Modifier.width(1.dp))
        Column(horizontalAlignment = Alignment.End, verticalArrangement = Arrangement.spacedBy(4.dp)) {
            rechts.forEach { AbzeichenPille(it, Color(0x99000000), gross) }
        }
    }
}

@Composable
private fun AbzeichenPille(text: String, farbe: Color, gross: Boolean) {
    Text(
        text,
        color = Color.White,
        fontSize = if (gross) 14.sp else 10.sp,
        fontWeight = FontWeight.Bold,
        letterSpacing = 0.3.sp,
        maxLines = 1,
        modifier = Modifier
            .clip(RoundedCornerShape(if (gross) 7.dp else 5.dp))
            .background(farbe)
            .padding(horizontal = if (gross) 8.dp else 6.dp, vertical = if (gross) 3.dp else 2.dp),
    )
}

/**
 * Die Technik-Zeile der Titelseite: kleine umrandete Abzeichen —
 * Auflösung, HDR, Ton, Sprachen, Untertitel; „Direkt abspielbar" grün,
 * „Wird umgewandelt" blau.
 */
@OptIn(ExperimentalLayoutApi::class)
@Composable
fun TechnikZeile(abzeichen: List<TechAbzeichen>, modifier: Modifier = Modifier) {
    if (abzeichen.isEmpty()) return
    FlowRow(
        modifier,
        horizontalArrangement = Arrangement.spacedBy(8.dp),
        verticalArrangement = Arrangement.spacedBy(8.dp),
    ) {
        abzeichen.forEach { a ->
            val (rand, grund, schrift) = when (a.art) {
                "gut" -> Triple(Color.Transparent, Color(0x2930D158), Bobcine.good)
                // Die Freigabe („ab 12") vorn, gefüllt statt umrandet.
                "alter" -> Triple(Color.Transparent, Color(0x38FFFFFF), Bobcine.label)
                "blau" -> Triple(Color.Transparent, Color(0x2E0A84FF), Color(0xFF4AA3FF))
                else -> Triple(Color(0x33FFFFFF), Color.Transparent, Bobcine.label)
            }
            Row(
                Modifier
                    .height(24.dp)
                    .clip(RoundedCornerShape(6.dp))
                    .background(grund)
                    .border(1.dp, rand, RoundedCornerShape(6.dp))
                    .padding(horizontal = 8.dp),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                if (a.untertitel) {
                    SprechblaseSymbol(schrift, Modifier.size(13.dp))
                    Spacer(Modifier.width(5.dp))
                }
                Text(a.text, color = schrift, fontSize = 12.sp, fontWeight = FontWeight.SemiBold,
                     letterSpacing = 0.3.sp, maxLines = 1, overflow = TextOverflow.Ellipsis)
            }
        }
    }
}

/**
 * Das Bild eines Titels. Gibt es keins, steht der Titel selbst da — das
 * ist ehrlicher als ein graues Rechteck und hilft beim Wiederfinden.
 */
@Composable
fun Artwork(
    url: String?,
    title: String,
    modifier: Modifier = Modifier,
    corner: androidx.compose.ui.unit.Dp = Bobcine.corner,
    // Der Name unten statt in der Mitte: Dort liegt das ▶ einer Karte.
    nameUnten: Boolean = false,
) {
    Box(
        modifier = modifier
            .clip(RoundedCornerShape(corner))
            .background(Brush.linearGradient(
                listOf(Color(0xFF1C1C21), Color(0xFF0D0D10)))),
        contentAlignment = if (nameUnten) Alignment.BottomCenter else Alignment.Center,
    ) {
        if (url == null) {
            Text(
                title,
                color = Bobcine.label3,
                fontSize = 13.sp,
                fontWeight = FontWeight.SemiBold,
                textAlign = TextAlign.Center,
                maxLines = if (nameUnten) 1 else 4,
                overflow = TextOverflow.Ellipsis,
                modifier = Modifier.padding(8.dp),
            )
        } else {
            AsyncImage(
                model = url,
                contentDescription = null,
                contentScale = ContentScale.Crop,
                modifier = Modifier.fillMaxSize(),
            )
        }
    }
}

/**
 * Ob eine Karte in einem Raster steht. Dort füllt sie ihre Zelle (Poster
 * 2:3) — mit fester Breite blieb rechts in jeder Zelle ein Streifen frei,
 * und die Spalten standen ungleich weit auseinander. In einer Reihe zum
 * Wischen behält sie ihre feste Breite.
 */
val LocalImRaster = androidx.compose.runtime.staticCompositionLocalOf { false }

/**
 * Für Wörter unter Symbolen, die sich die Breite teilen: Die Schrift wächst
 * mit der Einstellung des Geräts, aber höchstens auf das [faktor]-Fache —
 * sonst bräche „Merkliste" mitten im Wort. Bildschirmleser lesen die ganze
 * Beschreibung.
 */
@Composable
fun SchriftBis(faktor: Float, inhalt: @Composable () -> Unit) {
    val d = androidx.compose.ui.platform.LocalDensity.current
    androidx.compose.runtime.CompositionLocalProvider(
        androidx.compose.ui.platform.LocalDensity provides
            androidx.compose.ui.unit.Density(d.density, d.fontScale.coerceAtMost(faktor)), content = inhalt)
}

/** Ein Raster von Karten: alles darin füllt seine Zelle, siehe [LocalImRaster]. */
@Composable
fun KartenRaster(inhalt: @Composable () -> Unit) =
    androidx.compose.runtime.CompositionLocalProvider(LocalImRaster provides true, content = inhalt)

/** Die Breite einer Karte in einer Reihe zum Wischen — [KartenReihe] setzt sie. */
val LocalKartenBreite = androidx.compose.runtime.compositionLocalOf { Bobcine.posterWidth }

/** Karten in einer Reihe: am Telefon ein wenig kleiner als im Raster, mit [breite] nach Wunsch. */
@Composable
fun KartenReihe(breite: androidx.compose.ui.unit.Dp = reihenBreite(), inhalt: @Composable () -> Unit) =
    androidx.compose.runtime.CompositionLocalProvider(
        LocalImRaster provides false, LocalKartenBreite provides breite, content = inhalt)

/**
 * Wie breit Poster in den Reihen stehen: am Telefon knapp drei nebeneinander
 * (quer kleiner, siehe [Bobcine.posterQuer]), am Tablet wie im Raster.
 */
@Composable
fun reihenBreite(): androidx.compose.ui.unit.Dp = when {
    androidx.compose.ui.platform.LocalConfiguration.current.smallestScreenWidthDp >= 600 -> mitSchrift(Bobcine.posterWidth)
    fensterHoehe() < SEHR_FLACH_UNTER -> Bobcine.posterQuerKlein
    fensterHoehe() < FLACH_UNTER -> Bobcine.posterQuer
    else -> mitSchrift(Bobcine.posterReihe)
}

/**
 * Eine Kartenbreite, die mit grosser Schrift ein Stück mitwächst (höchstens
 * auf das 1,3-Fache) — sonst blieb unter einer kleinen Karte von „1985 · ★ 8.5"
 * nur „1985 · ★ …" übrig.
 */
@Composable
fun mitSchrift(breite: androidx.compose.ui.unit.Dp): androidx.compose.ui.unit.Dp =
    breite * androidx.compose.ui.platform.LocalDensity.current.fontScale.coerceIn(1f, 1.3f)

/** Unter dieser Fensterhöhe gilt die Ansicht als flach — ein Telefon im Querformat. */
val FLACH_UNTER = 480.dp

/** Ein kleines Telefon im Querformat (360 dp hoch, etwa viele Samsung-Geräte). */
val SEHR_FLACH_UNTER = 390.dp

/** Die Breite einer Karte: die der Reihe, im Raster die ganze Zelle. */
@Composable
fun Modifier.kartenBreite(): Modifier =
    if (LocalImRaster.current) fillMaxWidth() else width(LocalKartenBreite.current)

/** Das Bild einer Karte: Poster 2:3, so breit wie die Karte. */
@Composable
fun Modifier.kartenBild(): Modifier = kartenBreite().aspectRatio(2f / 3f)

/**
 * Eine Seite mit Zeilen: auf dem Tablet höchstens 840 dp breit und mittig —
 * sonst stünde links ein Wort und der Pfeil dazu einen halben Meter weiter
 * rechts. Am Telefon quer immer über die ganze Breite: Dort ist der Platz
 * nur wenig breiter, und die Seite stünde ein paar dp neben den anderen.
 */
@Composable
fun SchmaleSeite(inhalt: @Composable () -> Unit) {
    val hoechstens = if (fensterHoehe() < FLACH_UNTER) androidx.compose.ui.unit.Dp.Infinity else 840.dp
    Box(Modifier.fillMaxSize(), Alignment.TopCenter) {
        Box(Modifier.widthIn(max = hoechstens).fillMaxSize()) { inhalt() }
    }
}

/**
 * Der Rand einer Seite über den Reitern, die mit [SeitenKopf] beginnt: seitlich
 * und unten 16 dp, oben nur 4 — der Zurück-Knopf bringt seinen eigenen
 * Abstand mit. Mit 16 dp oben stand zwischen Statusleiste, Pfeil und Titel
 * ein leeres Band.
 */
val SeitenRand = PaddingValues(start = 16.dp, top = 4.dp, end = 16.dp, bottom = 16.dp)

/** Der Abstand über [SeitenKopf], für Seiten mit eigenen Rändern. */
val SEITE_OBEN = 4.dp

/**
 * Der Kopf einer Seite über den Reitern: Zurück, gleich darunter gross der
 * Titel, darunter ein Satz — auf jeder Unterseite derselbe. Der Pfeil steht
 * bündig mit dem Titel ([ZurueckKnopf]), Aktionen rechts ebenso bündig mit
 * dem rechten Rand.
 */
@Composable
fun SeitenKopf(titel: String, onBack: () -> Unit, zeile: String? = null,
               // Weniger, wenn die Seite gleich mit einer Zeile Text weitergeht.
               unten: androidx.compose.ui.unit.Dp = 14.dp,
               aktionen: @Composable RowScope.() -> Unit = {}) {
    Column(Modifier.padding(bottom = unten)) {
        Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically) {
            ZurueckKnopf(onBack)
            Spacer(Modifier.weight(1f))
            Row(Modifier.offset(x = 12.dp), verticalAlignment = Alignment.CenterVertically, content = aktionen)
        }
        Text(titel, fontSize = 28.sp, fontWeight = FontWeight.Bold, lineHeight = 34.sp,
             maxLines = 3, overflow = TextOverflow.Ellipsis,
             modifier = Modifier.semantics { heading() })
        zeile?.let { Text(it, color = Bobcine.label2, fontSize = 14.sp, modifier = Modifier.padding(top = 2.dp)) }
    }
}

/** Ob die Seite direkt aus der Seitenleiste am Tablet geöffnet ist — dann braucht sie keinen Weg zurück. */
val LocalAusSeitenleiste = androidx.compose.runtime.compositionLocalOf { false }

/** Ob links schon die Seitenleiste steht: Dann hält sie den Abstand zum linken Rand. */
val LocalNebenLeiste = androidx.compose.runtime.compositionLocalOf { false }

/** Ein Tablet: Dort darf ein Titel grösser stehen und die Seite breiter. */
@Composable
fun istTablet(): Boolean = androidx.compose.ui.platform.LocalConfiguration.current.smallestScreenWidthDp >= 600

/**
 * Der Zurück-Pfeil einer Unterseite, für einen Rand von 16 dp: Der Knopf ragt
 * 14 dp in den Rand, damit die Pfeilspitze genau über dem Anfang von Titel
 * und Text steht (das Symbol hat selbst 4 dp Luft). Überall derselbe.
 */
@Composable
fun ZurueckKnopf(onBack: () -> Unit, modifier: Modifier = Modifier) {
    // Aus der Seitenleiste geöffnet (Tablet quer): Die Leiste daneben sagt, wo man ist.
    if (LocalAusSeitenleiste.current) { Spacer(Modifier.height(12.dp)); return }
    IconButton(onClick = onBack, modifier = modifier.offset(x = (-14).dp)) {
        Icon(Icons.Filled.ArrowBack, tx(R.string.zurueck), tint = Color.White)
    }
}

/**
 * In einer Liste mit seitlichem Abstand trotzdem von Rand zu Rand: so breit
 * wie der Platz samt [raender], um den linken nach aussen geschoben.
 */
@Composable
fun Modifier.randlos(raender: PaddingValues): Modifier {
    val richtung = androidx.compose.ui.platform.LocalLayoutDirection.current
    val links = raender.calculateLeftPadding(richtung)
    val rechts = raender.calculateRightPadding(richtung)
    return layout { messbar, grenzen ->
        val l = links.roundToPx()
        val r = rechts.roundToPx()
        val p = messbar.measure(grenzen.copy(minWidth = 0, maxWidth = grenzen.maxWidth + l + r))
        layout(grenzen.maxWidth, p.height) { p.place(-l, 0) }
    }
}

/**
 * Der dunkle Grund hinter der Statusleiste, für Seiten, die von Rand zu
 * Rand zeichnen (die Titelseite mit ihrem Kopfbild). Über dem Bild ein
 * Schatten, der nach unten ausläuft — ein Streifen mit Kante sah aus wie ein
 * Balken quer über dem Bild; läuft Text darunter durch ([dicht]), ganz
 * deckend — schon mit 94 % schien er durch.
 */
@Composable
fun StatusleistenSchleier(dicht: Boolean) {
    val deckend by androidx.compose.animation.core.animateFloatAsState(
        if (dicht) 1f else 0f, label = "schleier")
    val leiste = WindowInsets.statusBars.asPaddingValues().calculateTopPadding()
    // Ist das Bild weg, geht auch der Schatten: Er lag sonst auf Text und Knöpfen.
    Box(Modifier.fillMaxWidth().height(leiste + 40.dp).background(Brush.verticalGradient(
        listOf(Bobcine.background.copy(alpha = 0.65f * (1f - deckend)), Color.Transparent))))
    Box(Modifier.fillMaxWidth().height(leiste).background(Bobcine.background.copy(alpha = deckend)))
}

/** Der Fortschrittsbalken unten auf einem Poster. */
@Composable
fun ProgressStripe(percent: Double, modifier: Modifier = Modifier) {
    Box(modifier.fillMaxWidth().height(3.dp).background(Color(0x73000000))) {
        Box(
            Modifier
                .fillMaxWidth((percent / 100).coerceIn(0.0, 1.0).toFloat())
                .fillMaxHeight()
                .background(Color.White)
        )
    }
}

/** Der Haken auf einem gesehenen Titel. */
@Composable
fun SeenBadge(modifier: Modifier = Modifier) {
    Box(
        modifier
            .padding(6.dp)
            .size(20.dp)
            .clip(CircleShape)
            .background(Color.White),
        contentAlignment = Alignment.Center,
    ) {
        Text("✓", color = Color.Black, fontSize = 11.sp, fontWeight = FontWeight.Bold)
    }
}

/** Die eine Hauptaktion einer Ansicht. */
@Composable
fun PrimaryButton(text: String, enabled: Boolean = true, modifier: Modifier = Modifier,
                  // Das Zeichen ▶ davor: Der Knopf spielt etwas ab.
                  spielt: Boolean = false,
                  onClick: () -> Unit) {
    Button(
        onClick = onClick,
        enabled = enabled,
        modifier = modifier,
        shape = CircleShape,
        colors = ButtonDefaults.buttonColors(
            containerColor = Color.White, contentColor = Color.Black,
            disabledContainerColor = Bobcine.fill, disabledContentColor = Bobcine.label3),
        // Etwas schmaler am Rand mit dem Zeichen: „Weiter bei 1:12:04" neben „Von vorn".
        contentPadding = PaddingValues(horizontal = if (spielt) 16.dp else 22.dp, vertical = 12.dp),
    ) {
        if (spielt) {
            Icon(Icons.Filled.PlayArrow, null, modifier = Modifier.size(22.dp))
            Spacer(Modifier.width(6.dp))
        }
        Text(text, fontWeight = FontWeight.SemiBold, maxLines = 1, overflow = TextOverflow.Ellipsis)
    }
}

/**
 * Eine Aktion in der Symbolreihe unter der Hauptaktion (Titelseite): Symbol
 * im Kreis über einem kurzen Wort, wie im Browser und auf dem iPhone. Was
 * [aktiv] ist, füllt den Kreis weiss — ausser es hat eine eigene [farbe]
 * (das rote Herz). Statt bis zu
 * sechs runder Knöpfe, die auf dem Telefon über drei Zeilen umbrachen,
 * steht so eine ruhige Reihe gleich breiter Ziele. [beschreibung] sagt
 * Bildschirmlesern ausführlich, was ein Tipp tut („Aus der Merkliste").
 */
@Composable
fun AktionsKnopf(
    icon: androidx.compose.ui.graphics.vector.ImageVector,
    label: String,
    beschreibung: String = label,
    aktiv: Boolean = false,
    farbe: Color? = null,
    enabled: Boolean = true,
    // In der Reihe meist weight(1f): gleich breite Ziele, die zusammen
    // genau die Breite füllen.
    modifier: Modifier = Modifier.width(76.dp),
    // Statt des Symbols — etwa der Ring mit dem Fortschritt.
    symbol: (@Composable () -> Unit)? = null,
    onClick: () -> Unit,
) {
    Column(
        modifier
            .clip(RoundedCornerShape(12.dp))
            .clickable(enabled = enabled, onClickLabel = beschreibung,
                       role = androidx.compose.ui.semantics.Role.Button, onClick = onClick)
            .aktionsSemantik(beschreibung, aktiv)
            .padding(vertical = 6.dp),
        horizontalAlignment = Alignment.CenterHorizontally,
    ) {
        val hell = aktiv && farbe == null && enabled
        Box(Modifier.size(46.dp).clip(CircleShape).background(if (hell) Color.White else Bobcine.knopf),
            contentAlignment = Alignment.Center) {
            if (symbol != null) symbol()
            else Icon(icon, contentDescription = null, modifier = Modifier.size(22.dp),
                      tint = when {
                          !enabled -> Bobcine.label3.copy(alpha = 0.45f)
                          farbe != null -> farbe
                          else -> if (hell) Color.Black else Bobcine.label
                      })
        }
        Spacer(Modifier.height(6.dp))
        SchriftBis(1.25f) {
            // Ein einzelnes Wort bricht nie mitten durch („Downloade-d"): Es
            // bleibt auf einer Zeile und wird, wenn es eng ist, etwas
            // kleiner. Zwei Wörter („Zur Liste") dürfen am Leerzeichen umbrechen.
            val einWort = ' ' !in label.trim()
            Text(label, fontSize = 12.sp, lineHeight = 14.sp, textAlign = TextAlign.Center,
                 color = if (enabled) Bobcine.label2 else Bobcine.label3,
                 maxLines = if (einWort) 1 else 2, softWrap = !einWort, overflow = TextOverflow.Ellipsis,
                 autoSize = if (einWort) androidx.compose.foundation.text.TextAutoSize.StepBased(
                     minFontSize = 9.sp, maxFontSize = 12.sp, stepSize = 0.5.sp) else null,
                 modifier = Modifier.padding(horizontal = 2.dp))
        }
    }
}

/**
 * Wie hoch das Fenster gerade ist, in dp — aus der tatsächlichen Fläche
 * des Fensters (dreht mit, Splitscreen inklusive), nicht aus
 * Configuration.screenHeightDp: das kam nach dem Drehen im Simulator noch
 * mit dem Wert vom Hochformat an, und das Kopfbild füllte quer den ganzen
 * Bildschirm.
 */
@Composable
fun fensterHoehe(): androidx.compose.ui.unit.Dp {
    val px = androidx.compose.ui.platform.LocalWindowInfo.current.containerSize.height
    // Vor dem ersten Messen ist die Fläche noch 0 — dann die Angabe des Systems.
    if (px <= 0) return androidx.compose.ui.platform.LocalConfiguration.current.screenHeightDp.dp
    return with(androidx.compose.ui.platform.LocalDensity.current) { px.toDp() }
}

/** Bildschirmleser: ausführliche Beschreibung, und ob die Aktion „an" ist. */
private fun Modifier.aktionsSemantik(beschreibung: String, aktiv: Boolean): Modifier =
    this.then(Modifier.semantics(mergeDescendants = true) {
        contentDescription = beschreibung
        selected = aktiv
    })

/** Alles Übrige — zurückhaltend, damit die Hauptaktion steht. */
@Composable
fun QuietButton(text: String, enabled: Boolean = true, modifier: Modifier = Modifier, onClick: () -> Unit) {
    Button(
        onClick = onClick,
        enabled = enabled,
        modifier = modifier,
        shape = CircleShape,
        colors = ButtonDefaults.buttonColors(
            containerColor = Bobcine.fill, contentColor = Bobcine.label),
        contentPadding = PaddingValues(horizontal = 18.dp, vertical = 10.dp),
    ) { Text(text, fontSize = 15.sp) }
}

/**
 * Wie ein Eingabefeld für Bildschirmleser heisst. Als Hinweis, nicht als
 * Beschreibung: Eine Beschreibung träte an die Stelle des Eingetippten.
 */
internal fun Modifier.feldName(name: String): Modifier = semantics { hintText = name }

@Composable
fun Field(
    label: String,
    value: String,
    onValueChange: (String) -> Unit,
    // modifier steht vor den übrigen wahlfreien Parametern — so ist es in
    // Compose üblich, und wer sich daran hält, kann jede Funktion gleich
    // aufrufen, ohne nachzusehen.
    modifier: Modifier = Modifier,
    hint: String? = null,
    secret: Boolean = false,
    // Eine Adresse: Tastatur für Adressen, ohne Autokorrektur — die machte
    // aus „nas.local" gern „Nas. Local".
    adresse: Boolean = false,
    // Die Eingabetaste der Tastatur löst das aus (meist der Hauptknopf).
    onFertig: (() -> Unit)? = null,
    // Eine PIN: die Zifferntastatur (verdeckt, wenn [secret]).
    pin: Boolean = false,
) {
    Column(modifier.fillMaxWidth(), verticalArrangement = Arrangement.spacedBy(6.dp)) {
        Text(label, color = Bobcine.label2, fontSize = 13.sp)
        OutlinedTextField(
            value = value,
            onValueChange = onValueChange,
            singleLine = true,
            visualTransformation = if (secret)
                androidx.compose.ui.text.input.PasswordVisualTransformation()
            else androidx.compose.ui.text.input.VisualTransformation.None,
            // Geheimes als Passwortfeld: sonst merkt sich die Tastatur PIN
            // und Passwort und schlägt sie später anderswo vor.
            keyboardOptions = androidx.compose.foundation.text.KeyboardOptions(
                keyboardType = when {
                    pin -> androidx.compose.ui.text.input.KeyboardType.NumberPassword
                    secret -> androidx.compose.ui.text.input.KeyboardType.Password
                    adresse -> androidx.compose.ui.text.input.KeyboardType.Uri
                    else -> androidx.compose.ui.text.input.KeyboardType.Text
                },
                autoCorrectEnabled = !(secret || adresse),
                imeAction = if (onFertig != null) androidx.compose.ui.text.input.ImeAction.Done
                            else androidx.compose.ui.text.input.ImeAction.Default),
            keyboardActions = androidx.compose.foundation.text.KeyboardActions(onDone = { onFertig?.invoke() }),
            shape = RoundedCornerShape(12.dp),
            colors = OutlinedTextFieldDefaults.colors(
                focusedContainerColor = Bobcine.fill,
                unfocusedContainerColor = Bobcine.fill,
                focusedBorderColor = Bobcine.accent,
                unfocusedBorderColor = Color.Transparent,
            ),
            modifier = Modifier.fillMaxWidth().feldName(label),
        )
        if (hint != null) {
            Text(hint, color = Bobcine.label3, fontSize = 12.sp)
        }
    }
}

/** Lädt, Fehler oder nichts gefunden — an einer Stelle statt überall. */
@Composable
fun StateOverlay(
    loading: Boolean,
    error: String? = null,
    empty: Boolean = false,
    emptyText: String = tx(R.string.hier_ist_noch_nichts),
    onRetry: (() -> Unit)? = null,
) {
    val v = LocalVerbindung.current
    // Der Server ist wieder da: Was vorher scheiterte, lädt von selbst.
    val gesehen = remember { v?.wiederDa ?: 0 }
    var zuletzt by remember { mutableStateOf(gesehen) }
    LaunchedEffect(v?.wiederDa) {
        val n = v?.wiederDa ?: return@LaunchedEffect
        // Auch was noch lädt: Es wartet womöglich auf einer toten Leitung.
        if (n != zuletzt) { zuletzt = n; if (error != null || loading) onRetry?.invoke() }
    }
    when {
        error != null && v?.weg == true -> MittigeSeite {
            Unerreichbar(emptyList(), onErneut = { v.erneut(); onRetry?.invoke() }, onDownloads = v.onDownloads)
        }
        error != null -> Column(
            Modifier.fillMaxSize().padding(32.dp),
            verticalArrangement = Arrangement.Center,
            horizontalAlignment = Alignment.CenterHorizontally,
        ) {
            Text(tx(R.string.das_hat_nicht_geklappt_2), fontSize = 19.sp, fontWeight = FontWeight.SemiBold)
            Spacer(Modifier.height(8.dp))
            Text(error, color = Bobcine.label2, textAlign = TextAlign.Center)
            if (onRetry != null) {
                Spacer(Modifier.height(18.dp))
                QuietButton(tx(R.string.nochmal_versuchen), onClick = onRetry)
            }
        }
        loading && v?.weg == true -> MittigeSeite {
            Unerreichbar(emptyList(), onErneut = { v.erneut(); onRetry?.invoke() }, onDownloads = v.onDownloads)
        }
        loading -> Laden(Modifier.fillMaxSize(), onRetry)
        // Mit Rand und mittig gesetzt: Ein langer Satz lief sonst von
        // Kante zu Kante und stand linksbündig in der Luft.
        empty -> Box(Modifier.fillMaxSize().padding(32.dp), Alignment.Center) {
            Text(emptyText, color = Bobcine.label2, textAlign = TextAlign.Center)
        }
    }
}


// ---------------------------------------------------------------- Kürzel

/**
 * Dieselben Ränder, beim Zusammensetzen gelesen statt erst beim Ausmessen.
 * Compose misst nach dem Drehen manchmal noch mit den Rändern der vorigen
 * Lage und danach nicht noch einmal: Der Inhalt lag unter der Statusleiste,
 * die Leiste unten schief (gemessen: die Werte stimmten, die Lage nicht).
 * Hier gelesen, setzt sich die Seite mit den neuen Werten neu zusammen.
 */
@Composable
fun WindowInsets.fest(): WindowInsets {
    val d = androidx.compose.ui.platform.LocalDensity.current
    val richtung = androidx.compose.ui.platform.LocalLayoutDirection.current
    return WindowInsets(getLeft(d, richtung), getTop(d), getRight(d, richtung), getBottom(d))
}

/** Scrollbar machen, ohne an jeder Stelle einen Zustand zu merken. */
@Composable
fun Modifier.verticalScrollable(): Modifier = verticalScroll(rememberScrollState())

/**
 * Eine Seite, deren Inhalt mittig steht und trotzdem scrollt, wenn der Platz
 * nicht reicht — etwa wenn die Tastatur offen ist. Mit fillMaxSize und
 * verticalScroll allein stünde alles oben oder wäre abgeschnitten.
 */
@Composable
fun MittigeSeite(inhalt: @Composable ColumnScope.() -> Unit) {
    BoxWithConstraints(Modifier.fillMaxSize()) {
        Column(
            Modifier.fillMaxWidth().verticalScroll(rememberScrollState())
                .heightIn(min = maxHeight).padding(28.dp),
            verticalArrangement = Arrangement.Center,
            horizontalAlignment = Alignment.CenterHorizontally,
        ) {
            // Höchstens 520 dp breit: Auf dem Tablet liefen Adressfeld und
            // Knöpfe sonst über die ganze Breite.
            Column(Modifier.widthIn(max = 520.dp), horizontalAlignment = Alignment.CenterHorizontally,
                   content = inhalt)
        }
    }
}

@Composable
fun Modifier.horizontalScrollable(): Modifier = horizontalScroll(rememberScrollState())

/**
 * Anklickbar, ohne das Wellen-Aufleuchten von Material: in einer dunklen,
 * bildlastigen Oberfläche wirkt es wie ein Fehler.
 */
fun Modifier.clickableRow(onClick: () -> Unit): Modifier =
    // Als Knopf ansagen: TalkBack liest sonst nur den Text vor, ohne zu
    // sagen, dass man ihn antippen kann.
    clickable(role = androidx.compose.ui.semantics.Role.Button, onClick = onClick)
