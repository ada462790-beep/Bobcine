// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package org.bobcine.tv

import org.bobcine.texte.Sprachwahl
import android.app.Application
import android.content.Context
import android.content.SharedPreferences
import android.os.Bundle
import androidx.activity.ComponentActivity
import androidx.activity.compose.setContent
import androidx.compose.foundation.background
import androidx.compose.foundation.focusable
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.LazyRow
import androidx.compose.foundation.lazy.items
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.darkColorScheme
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.hintText
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.scale
import androidx.compose.ui.focus.FocusRequester
import androidx.compose.ui.focus.focusRequester
import androidx.compose.ui.focus.onFocusChanged
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.layout.layout
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.em
import androidx.compose.ui.unit.sp
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.animation.core.animateFloatAsState
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.combinedClickable
import androidx.compose.ui.draw.alpha
import androidx.compose.ui.input.key.Key
import androidx.compose.ui.input.key.KeyEventType
import androidx.compose.ui.input.key.key
import androidx.compose.ui.input.key.onKeyEvent
import androidx.compose.ui.input.key.type
import androidx.security.crypto.EncryptedSharedPreferences
import androidx.security.crypto.MasterKey
import coil.compose.AsyncImage
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import org.bobcine.core.*

/**
 * Bobcine auf Android TV und Fire TV.
 *
 * Derselbe bobcine-core, eine eigene Oberfläche — und das ist kein Luxus:
 * auf dem Fernseher gibt es keinen Zeiger, sondern einen Fokus, der von
 * Element zu Element springt. Alles ist grösser, weil man drei Meter
 * entfernt sitzt, und alles Wichtige muss ohne Zielen erreichbar sein.
 *
 * Was der Browser kann, kann der Fernseher auch — bis auf die Verwaltung:
 * die gibt es nur im Browser auf dem Rechner.
 */
class BobcineTvApplication : Application(), coil.ImageLoaderFactory {
    /** Die gespeicherten Server — und zugleich Adresse und Token des gewählten. */
    lateinit var store: Serverliste
        private set

    /**
     * Der Client der laufenden Sitzung — gesetzt von [TvRoot]. Der
     * Bildlader fragt ihn nach einem neuen Medienschlüssel, wenn ein Bild
     * mit 401 zurückkommt.
     */
    @Volatile var client: ApiClient? = null

    override fun newImageLoader(): coil.ImageLoader = bobcineBildlader(this) { client }

    override fun onConfigurationChanged(newConfig: android.content.res.Configuration) {
        super.onConfigurationChanged(newConfig)
        Sprachwahl.konfigurationGeaendert(this)
    }

    /** Ein Hinweis, falls die Anmeldungen nicht verschlüsselt gespeichert
     *  werden konnten — die Oberfläche zeigt ihn einmal an. */
    @Volatile var speicherHinweis: String? = null

    override fun onCreate() {
        super.onCreate()
        // „Kein Netz" statt eines Rätsels über die Adresse (Seite ohne Server).
        org.bobcine.core.Versuch.netzDa = {
            try { getSystemService(android.net.ConnectivityManager::class.java)?.activeNetwork != null } catch (e: RuntimeException) { true }
        }
        org.bobcine.texte.Strenge.einschalten(this)
        // Zuerst die Sprache: alles danach, das Text braucht, soll ihn
        // schon in der richtigen bekommen.
        Sprachwahl.einrichten(this)
        // Bilder in der Grösse, in der dieses Gerät sie zeigt (?w=): Kachel
        // und längste Bildschirmseite — wie die Web-App mit srcset.
        resources.displayMetrics.let { m ->
            org.bobcine.core.Bildgroesse.einrichten(Tv.KARTE.value * 1.08f, maxOf(m.widthPixels, m.heightPixels) / m.density, m.density)
        }
        val sicher = sichereEinstellungen(this)
        speicherHinweis = sicher.hinweis
        val prefs = sicher.prefs
        store = if (prefs != null) {
            // Früher lag der eine Server samt Token unverschlüsselt in
            // „bobcine". Die Liste übernimmt ihn beim ersten Start in die
            // verschlüsselte Ablage und löscht ihn dort — niemand muss sich
            // neu anmelden.
            val alt = TvAblage(getSharedPreferences("bobcine", Context.MODE_PRIVATE))
            Serverliste(TvAblage(prefs), alt = alt)
        } else {
            // Nie ein Token im Klartext: lieber nach jedem Neustart neu anmelden.
            Serverliste(MemorySchluesselablage())
        }
        DeviceProfile.install(DeviceProfile(
            name = android.os.Build.MODEL.ifBlank { tx(R.string.fernseher) },
            kind = "tv",
            codecs = listOf("h264", "hevc"),
            containers = listOf("mp4", "mkv", "hls"),
            audio = listOf("aac", "ac3", "eac3", "mp3"),
            maxHeight = 2160,
            hdr = true))
    }
}

/** Die verschlüsselte Ablage — oder keine, und was die Person wissen muss. */
internal class TvSichereAblage(val prefs: SharedPreferences?, val hinweis: String?)

/**
 * Wo Serverliste und Tokens liegen: verschlüsselt, mit einem Schlüssel aus
 * dem Keystore — jedes Token ist der Schlüssel zu einem Server.
 *
 * Kein stiller Rückfall auf Klartext mehr. Ist die Datei nicht mehr zu
 * entschlüsseln (etwa nach einer Wiederherstellung ohne den Schlüssel),
 * wird sie samt Schlüssel verworfen und neu angelegt; geht selbst das nicht,
 * bleibt die Anmeldung nur im Arbeitsspeicher. Beides sagt der Fernseher.
 */
private fun sichereEinstellungen(context: Context): TvSichereAblage {
    fun oeffnen(): SharedPreferences {
        val key = MasterKey.Builder(context)
            .setKeyScheme(MasterKey.KeyScheme.AES256_GCM)
            .build()
        return EncryptedSharedPreferences.create(
            context, "bobcine-secure", key,
            EncryptedSharedPreferences.PrefKeyEncryptionScheme.AES256_SIV,
            EncryptedSharedPreferences.PrefValueEncryptionScheme.AES256_GCM)
    }
    // Breit gefangen, mit Absicht: Tink und der Keystore werfen je nach
    // Gerät sehr verschiedene Ausnahmen. Koroutinen gibt es hier keine.
    try {
        return TvSichereAblage(oeffnen(), null)
    } catch (e: Exception) {
        // Unten: verwerfen und neu anlegen.
    }
    return try {
        context.deleteSharedPreferences("bobcine-secure")
        java.security.KeyStore.getInstance("AndroidKeyStore").apply { load(null) }
            .deleteEntry(MasterKey.DEFAULT_MASTER_KEY_ALIAS)
        TvSichereAblage(oeffnen(),
            tx(R.string.die_gespeicherten_anmeldungen_liessen_si))
    } catch (e: Exception) {
        TvSichereAblage(null,
            tx(R.string.dieser_fernseher_kann_die_anmeldung))
    }
}

/** Die Schlüssel-Wert-Ablage des Kerns über Android-Einstellungen. */
private class TvAblage(private val prefs: SharedPreferences) : Schluesselablage {
    override fun lesen(schluessel: String): String? = prefs.getString(schluessel, null)

    override fun schreiben(schluessel: String, wert: String?) {
        prefs.edit().apply {
            if (wert == null) remove(schluessel) else putString(schluessel, wert)
        }.commit()
    }
}

class TvActivity : ComponentActivity() {
    // Die Activity spricht die Sprache, die Sprachwahl festhält.
    override fun attachBaseContext(newBase: Context) {
        super.attachBaseContext(Sprachwahl.kontext(newBase))
    }

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        val store = (application as BobcineTvApplication).store

        setContent {
            // Mit Weiss als Hauptfarbe: Ohne das nahm Material sein Flieder —
            // Rahmen und Cursor der Eingabefelder standen in einer Farbe da,
            // die es bei Bobcine sonst nirgends gibt.
            MaterialTheme(colorScheme = darkColorScheme(
                primary = Color.White, onPrimary = Color.Black,
                secondary = Tv.label2, tertiary = Tv.accent,
                background = Tv.background, surface = Tv.background,
                onBackground = Color.White, onSurface = Color.White,
                onSurfaceVariant = Tv.label2, outline = Color(0x66FFFFFF)),
                typography = TvSchrift) {
                // Ohne das graue Rechteck, das Material bei Fokus über jedes
                // Anklickbare legt: Es sass eckig hinter runden Knöpfen und
                // Profilen und ragte über vergrösserte Karten hinaus. Jedes
                // Element zeigt seinen Fokus selbst (weiss, Rahmen, grösser).
                CompositionLocalProvider(androidx.compose.foundation.LocalIndication provides OhneFokusFlaeche,
                                         androidx.compose.foundation.gestures.LocalBringIntoViewSpec provides NurWennVerdeckt) {
                    Surface(Modifier.fillMaxSize(), color = Tv.background) {
                        TvRoot(store)
                    }
                }
            }
        }
    }
}

/**
 * Die Schrift von Material, mit einer Zeilenhöhe im Verhältnis zur
 * Schriftgrösse. Material legt sie in sp fest (Fliesstext: 24 sp) — wer nur
 * die Schriftgrösse ändert, behält diese 24 sp, und ein grosser Titel, der
 * umbricht („Mit Code anmelden" in 46 sp, ein langer Filmtitel),
 * stand mit seinen Zeilen ineinander. 1,35 der Schriftgrösse passt für
 * Fliesstext und Überschriften.
 */
internal val TvSchrift: androidx.compose.material3.Typography =
    androidx.compose.material3.Typography().let { t ->
        val zeilen = 1.35.em
        t.copy(bodyLarge = t.bodyLarge.copy(lineHeight = zeilen),
               bodyMedium = t.bodyMedium.copy(lineHeight = zeilen),
               bodySmall = t.bodySmall.copy(lineHeight = zeilen))
    }

/**
 * Wohin eine Liste scrollt, wenn der Fokus auf etwas springt.
 *
 * Compose nimmt auf Fernsehern von sich aus eine „Pivot"-Regel: Das
 * fokussierte Element rückt immer auf 30 % der Höhe, auch wenn es längst
 * ganz zu sehen ist. Beim Öffnen einer Titelseite rückte so „Ansehen" nach
 * oben und nahm Titel und Wertungen mit aus dem Bild; auf der Startseite
 * verschwand der Schriftzug des Vorschlags halb unter der Leiste. Hier:
 * Was ganz zu sehen ist, bleibt stehen; nur was verdeckt ist, rückt wie
 * bisher auf 30 %.
 */
private object NurWennVerdeckt : androidx.compose.foundation.gestures.BringIntoViewSpec {
    override fun calculateScrollDistance(offset: Float, size: Float, containerSize: Float): Float {
        if (offset >= 0f && offset + size <= containerSize) return 0f
        val groesse = kotlin.math.abs(size)
        var ziel = 0.3f * containerSize
        // Passt es unter die 30 % nicht, ans Ende — aber mit Platz darüber
        // für die Überschrift einer Reihe (sie gehört nicht zur Karte und
        // verschwand sonst unter der Leiste oben).
        if (groesse <= containerSize && containerSize - ziel < groesse) {
            ziel = maxOf(containerSize - groesse, 0.12f * containerSize)
        }
        return offset - ziel
    }
}

/** Wie [NurWennVerdeckt], aber für Reihen, die bis an den Bildrand laufen — siehe [TvQuerReihe]. */
private class ImSeitenrand(private val rand: Float) : androidx.compose.foundation.gestures.BringIntoViewSpec {
    override fun calculateScrollDistance(offset: Float, size: Float, containerSize: Float): Float =
        if (offset >= rand - 1f && offset + size <= containerSize - rand + 1f) 0f
        else offset - maxOf(rand, minOf(0.3f * containerSize, containerSize - rand - size))
}

/** Eine Anzeige, die nichts zeichnet — siehe LocalIndication oben. */
private object OhneFokusFlaeche : androidx.compose.foundation.IndicationNodeFactory {
    override fun create(interactionSource: androidx.compose.foundation.interaction.InteractionSource):
        androidx.compose.ui.node.DelegatableNode = object : Modifier.Node() {}
    override fun equals(other: Any?): Boolean = other === this
    override fun hashCode(): Int = 0
}

/**
 * Wie ein Eingabefeld für Bildschirmleser heisst — auch, wenn schon etwas
 * drinsteht und der Platzhalter weg ist. Als Hinweis, nicht als
 * Beschreibung: Die träte an die Stelle des Eingetippten.
 */
internal fun Modifier.feldName(name: String): Modifier = this.semantics { hintText = name }

/**
 * Tastaturen für Eingabefelder. Geheimes als Passwortfeld, sonst merkt sich
 * die Bildschirmtastatur PIN und Passwort und schlägt sie später vor;
 * Adressen ohne Autokorrektur.
 */
internal object TvTastatur {
    val GEHEIM = androidx.compose.foundation.text.KeyboardOptions(
        keyboardType = androidx.compose.ui.text.input.KeyboardType.Password, autoCorrectEnabled = false)
    // Eine PIN: die Zifferntastatur, verdeckt.
    val PIN = androidx.compose.foundation.text.KeyboardOptions(
        keyboardType = androidx.compose.ui.text.input.KeyboardType.NumberPassword, autoCorrectEnabled = false)
    val ADRESSE = androidx.compose.foundation.text.KeyboardOptions(
        keyboardType = androidx.compose.ui.text.input.KeyboardType.Uri, autoCorrectEnabled = false)
}

internal object Tv {
    /**
     * Die Breite einer Karte in einer Reihe (Poster 2:3). 136 dp sind bei
     * 1080p 272 Pixel — wie auf dem Apple TV (260). Vorher 200 bis 220 dp:
     * Eine einzige Reihe füllte den Bildschirm, und der Titel der Karte im
     * Fokus stand unter dem unteren Rand.
     */
    val KARTE: Dp = 136.dp
    /** Die Breite einer Folgenkarte (Standbild 16:9) — 480 Pixel bei 1080p, vorher 560. */
    val FOLGE: Dp = 240.dp
    /** Der Abstand zwischen zwei Karten einer Reihe. */
    val KARTEN_ABSTAND: Dp = 20.dp
    /** Der Seitenrand: 56 dp sind 5,8 % der Breite — ausserhalb des Bereichs, den alte Fernseher abschneiden. */
    val RAND: Dp = 56.dp
    /** Die Höhe der Knöpfe auf der Titelseite: der grosse und die runden daneben. */
    val AKTION: Dp = 58.dp
    /** Knöpfe und Pillen werden im Fokus um so viel grösser (zusätzlich zur hellen Fläche). */
    const val FOKUS_KNOPF = 1.05f
    val background = Color(0xFF050507)
    // Wie --label-2/--label-3 im Browser (ds-shared.css, v3): mindestens
    // 4,5:1 auf dem Hintergrund. Vorher 38 % Weiss für label3 — auf drei
    // Meter Abstand kaum zu lesen.
    val label2 = Color(0xADEBEBF5)
    val label3 = Color(0x8FEBEBF5)
    val accent = Color(0xFF0A84FF)
    val bad = Color(0xFFFF6961)
    val good = Color(0xFF30D158)
    val star = Color(0xFFFFD60A)
}

/** Was „Über Bobcine" anzeigt — vom Server beim Verbinden genannt. */
internal data class TvServerInfo(
    val version: String,
    val license: String,
    val ffmpeg: Boolean,
    /** Wie der gewählte Server in der Serverliste heisst. */
    val serverName: String? = null,
    /** Die Sprache, die der Server vorgibt, und welche er anbietet. */
    val sprache: String? = null,
    val sprachen: List<Sprache> = emptyList(),
)

@Composable
private fun TvRoot(store: Serverliste) {
    val controller = remember { SessionController(store) }
    val anwendung = androidx.compose.ui.platform.LocalContext.current.applicationContext
    SideEffect { (anwendung as? BobcineTvApplication)?.client = controller.client }
    var stage by remember { mutableStateOf<Stage>(Stage.StartingUp) }
    // Eine Einladung einlösen — aus der Profilwahl heraus.
    var einladung by remember { mutableStateOf(false) }
    var einladungFehler by remember { mutableStateOf<String?>(null) }
    // Am Fernseher ist der Code der Hauptweg; die Profilauswahl gibt es
    // daneben, für wen das Passwort griffbereit hat.
    var profilHier by remember { mutableStateOf(false) }
    val scope = rememberCoroutineScope()

    suspend fun <T> hintergrund(block: () -> T): T = withContext(Dispatchers.IO) { block() }

    /** Etwas im Hintergrund tun und danach den Stand übernehmen. */
    fun schritt(block: () -> Unit) {
        scope.launch {
            stage = Stage.StartingUp
            hintergrund(block)
            stage = controller.stage
        }
    }

    LaunchedEffect(stage) { if (stage is Stage.SignedIn || stage is Stage.ChoosingServer) profilHier = false }

    // Die Sprache folgt dem Profil — vor der Anmeldung dem Server.
    val activity = androidx.compose.ui.platform.LocalContext.current as? android.app.Activity
    val sprache = remember(stage) { controller.sprache }
    val angemeldet = stage is Stage.SignedIn
    LaunchedEffect(sprache, angemeldet) {
        val a = activity ?: return@LaunchedEffect
        Sprachwahl.abgleichen(a, sprache, angemeldet) { wunsch ->
            scope.launch {
                hintergrund {
                    try { controller.client.updatePrefs(mapOf(Sprachen.PREF to wunsch)) } catch (e: BobcineException) {}
                    controller.refreshMe()
                }
                stage = controller.stage
            }
        }
    }

    // Konnte die Anmeldung nicht verschlüsselt gespeichert werden, soll man
    // das wissen — einmal, mit einem Druck auf „Verstanden" weg.
    var speicherHinweis by remember { mutableStateOf((anwendung as? BobcineTvApplication)?.speicherHinweis) }
    speicherHinweis?.let { text ->
        TvDialogRahmen(onDismiss = {
            speicherHinweis = null
            (anwendung as? BobcineTvApplication)?.speicherHinweis = null
        }) {
            val ok = remember { FocusRequester() }
            LaunchedEffect(Unit) { kotlinx.coroutines.delay(100); runCatching { ok.requestFocus() } }
            Text(tx(R.string.anmeldung_nicht_dauerhaft_gespeichert), fontSize = 28.sp, fontWeight = FontWeight.Bold)
            Spacer(Modifier.height(10.dp))
            Text(text, color = Tv.label2, fontSize = 17.sp)
            Spacer(Modifier.height(24.dp))
            TvButton(tx(R.string.verstanden), modifier = Modifier.focusRequester(ok)) {
                speicherHinweis = null
                (anwendung as? BobcineTvApplication)?.speicherHinweis = null
            }
        }
    }

    LaunchedEffect(Unit) {
        hintergrund { controller.start() }
        stage = controller.stage
    }

    // Ohne Server: nach ein paar Sekunden steht da, was los ist, und die App
    // versucht es von selbst weiter — angemeldet wie beim Start.
    var serverWeg by remember { mutableStateOf(false) }
    var wiederDa by remember { mutableStateOf(0) }
    val suche = remember { kotlinx.coroutines.sync.Mutex() }
    fun antwortete(ja: Boolean) {
        controller.client.verbindungsfrist = if (ja) ApiClient.VERBINDUNGSFRIST else 2_500
        if (ja && serverWeg) wiederDa++
        serverWeg = !ja
    }
    DisposableEffect(controller) {
        controller.client.beiVerbindung = { ja -> if (ja == serverWeg) scope.launch { if (stage is Stage.SignedIn) antwortete(ja) } }
        onDispose { controller.client.beiVerbindung = null }
    }
    suspend fun wiederVerbinden(warten: Boolean = false) {
        if (warten) suche.lock() else if (!suche.tryLock()) return
        try { if (hintergrund { controller.wiederDa() }) antwortete(true) } finally { suche.unlock() }
    }
    suspend fun stillVerbinden(warten: Boolean = false) {
        if (warten) suche.lock() else if (!suche.tryLock()) return
        try {
            val vorher = stage as? Stage.ChoosingServer ?: return
            val id = vorher.unerreichbar?.id ?: return
            hintergrund { controller.verbinden(id, geduldig = true) }
            if (stage === vorher) { stage = controller.stage; serverWeg = false }
        } finally { suche.unlock() }
    }
    if (serverWeg && stage is Stage.SignedIn) TvVonSelbstVersuchen { wiederVerbinden() }
    var lange by remember { mutableStateOf(false) }
    LaunchedEffect(stage is Stage.StartingUp) {
        lange = false
        if (stage is Stage.StartingUp) { kotlinx.coroutines.delay(GEDULD_MS); lange = true }
    }
    // „Anderer Server": die Liste statt der Seite des einen, der fehlt.
    var liste by remember { mutableStateOf(false) }
    LaunchedEffect(stage is Stage.ChoosingServer) { if (stage !is Stage.ChoosingServer) liste = false }

    // Wechselt das Netz (ein Fernseher selten: WLAN ↔ Kabel), zuerst wieder
    // das Heimnetz, sonst die Adresse von aussen — wie in der Handy-App.
    DisposableEffect(controller) {
        val cm = anwendung.getSystemService(android.net.ConnectivityManager::class.java)
        var letztes: android.net.Network? = null
        var arbeit: kotlinx.coroutines.Job? = null
        val rueckruf = object : android.net.ConnectivityManager.NetworkCallback() {
            override fun onAvailable(network: android.net.Network) {
                val vorher = letztes
                letztes = network
                if (vorher == null || vorher == network) {
                    // Wieder ein Netz, ohne dass es gewechselt hätte.
                    scope.launch { kotlinx.coroutines.delay(1_000); if (serverWeg) wiederVerbinden(warten = true) else stillVerbinden(warten = true) }
                    return
                }
                // Sofort: bis zum Beweis kein Token an die Adresse zu Hause
                // (SessionController.netzWechselBeginnt).
                controller.netzWechselBeginnt()
                arbeit?.cancel()
                arbeit = scope.launch {
                    kotlinx.coroutines.delay(1_500)
                    hintergrund { controller.netzGewechselt() }
                    val s = controller.stage
                    if (s !is Stage.SignedIn && stage is Stage.SignedIn) stage = s
                    else if (serverWeg && controller.weg != null) antwortete(true)
                    else stillVerbinden(warten = true)
                }
            }
        }
        val an = try {
            // Auf dem Hauptfaden: [letztes] und [arbeit] fasst nur er an.
            cm?.registerDefaultNetworkCallback(rueckruf, android.os.Handler(android.os.Looper.getMainLooper())); cm != null
        } catch (e: RuntimeException) {
            false
        }
        onDispose {
            if (an) try { cm?.unregisterNetworkCallback(rueckruf) } catch (e: RuntimeException) { /* schon weg */ }
        }
    }

    // Weist der Server das Token zurück (401), irgendwo — Startseite,
    // Player, Bildlader —, abmelden und zurück zur Profilwahl. Der Aufruf
    // kommt aus dem Faden der Anfrage; der Zustand wird auf dem Hauptfaden
    // gesetzt, das Abmelden selbst läuft im Hintergrund. Mehrere 401 auf
    // einmal melden nur einmal ab: danach ist [stage] nicht mehr SignedIn.
    DisposableEffect(controller) {
        controller.client.beiAbmeldung = {
            scope.launch {
                if (stage is Stage.SignedIn) {
                    stage = Stage.StartingUp
                    hintergrund { controller.signOut() }
                    profilHier = (controller.stage as? Stage.ChoosingProfile)?.unterwegs != true
                    stage = controller.stage
                }
            }
        }
        onDispose { controller.client.beiAbmeldung = null }
    }

    if (einladung && stage is Stage.ChoosingProfile) {
        androidx.activity.compose.BackHandler { einladung = false; einladungFehler = null }
        TvEinladung(einladungFehler, onAbbrechen = { einladung = false; einladungFehler = null }) { code, name, art, geheim ->
            hintergrund { controller.redeemInvite(code, name, art, geheim) }
            einladungFehler = controller.lastError
            if (controller.stage is Stage.SignedIn) einladung = false
            stage = controller.stage
        }
        return
    }

    when (val s = stage) {
        is Stage.StartingUp -> if (lange && controller.aktiverServer != null) TvUnerreichbar(emptyList(), onErneut = {})
                               else Mitte { CircularProgressIndicator(color = Tv.label2) }

        is Stage.NeedsServer -> TvServerScreen(s.message,
            onZurueck = if (controller.server.isNotEmpty()) ({ schritt { controller.serverWahl() } }) else null,
        ) { adresse, fingerabdruck ->
            // Im Ablauf von TvRoot, nicht in einem Effekt der Eingabeseite:
            // die verschwindet, sobald „lädt" gesetzt ist, und ihr Effekt
            // würde mitten im Verbinden abgebrochen — der Ladekreis bliebe
            // für immer stehen.
            scope.launch {
                stage = Stage.StartingUp
                hintergrund { controller.useServer(adresse, fingerabdruck) }
                profilHier = false
                stage = controller.stage
            }
        }

        is Stage.ChoosingServer -> if (s.unerreichbar != null && !liste) {
            TvVonSelbstVersuchen { stillVerbinden() }
            TvUnerreichbar(s.versucht, s.message?.takeIf { it != Texte.t(Tx.SERVER_NICHT_ERREICHBAR) },
                           onErneut = { scope.launch { stillVerbinden() } }, onServer = { liste = true })
        } else TvServerListe(
            s, angemeldet = { store.angemeldet(it) }, ueberAussen = controller.weg,
            onVerbinden = { id -> schritt { controller.verbinden(id) } },
            onHinzufuegen = { schritt { controller.serverHinzufuegen() } },
            onUmbenennen = { id, name -> schritt { controller.serverUmbenennen(id, name) } },
            onEntfernen = { id -> schritt { controller.serverEntfernen(id) } })

        is Stage.NeedsSetup -> Mitte {
            Column(horizontalAlignment = Alignment.CenterHorizontally) {
                Text(tx(R.string.dieser_server_ist_noch_nicht),
                     fontSize = 36.sp, fontWeight = FontWeight.Bold)
                Spacer(Modifier.height(14.dp))
                Text(tx(R.string.richte_ihn_im_browser_ein),
                     color = Tv.label2, fontSize = 18.sp, textAlign = TextAlign.Center,
                     modifier = Modifier.widthIn(max = 720.dp))
                Spacer(Modifier.height(28.dp))
                TvButton(tx(R.string.anderer_server)) { schritt { controller.serverWahl() } }
            }
        }

        is Stage.ChoosingProfile -> if (!profilHier) {
            TvCodeAnmelden(controller,
                serverName = controller.aktiverServer?.name,
                onProfilHier = { profilHier = true },
                onServerWechseln = { schritt { controller.serverWahl() } },
                onAngemeldet = { stage = controller.stage },
                profilHierText = if (s.unterwegs) tx(R.string.mit_name_und_pin) else tx(R.string.profil_hier_waehlen))
        } else if (s.unterwegs) {
            // Von unterwegs zeigt der Server keine Profile. Am Fernseher
            // bleibt der Code der bequemere Weg — das hier ist für wen den
            // Namen und die PIN griffbereit hat.
            // Ohne Zwischenstand „lädt": sonst wären nach einem falschen PIN
            // auch Name und PIN weg, und mit der Fernbedienung tippt man
            // ungern zweimal.
            TvUnterwegs(
                onMitCode = { profilHier = false },
                onServerWechseln = { schritt { controller.serverWahl() } }) { name, geheim ->
                hintergrund { controller.unlockByName(name, geheim) }
                stage = controller.stage
                controller.lastError to controller.neuerSchutz
            }
        } else TvProfiles(controller.client, s.profiles,
            onEinladung = { einladung = true },
            onMitCode = { profilHier = false },
            onServerWechseln = { schritt { controller.serverWahl() } },
            onAbbrechen = { controller.neuenSchutzAbbrechen() }) { card, code ->
            // Ohne Zwischenstand „lädt": Die Eingabe bleibt offen, damit
            // die Meldung des Servers dort steht — und nach einem
            // Zurücksetzen der eigene Schutz zweimal eingegeben werden kann.
            hintergrund { controller.unlock(card, code) }
            stage = controller.stage
            controller.lastError to controller.neuerSchutz
        }

        is Stage.Unlocking -> TvUnlock(controller.client, s.profile, controller.lastError) { code ->
            hintergrund { controller.unlock(s.profile, code) }
            stage = controller.stage
            controller.lastError to controller.neuerSchutz
        }

        // Die Einstellungen des Profils gehen mit: „Folgen automatisch
        // weiter", „Vorspann überspringen", die gemerkten Sprachen für Ton
        // und Untertitel. Was der Player davon ändert, kommt hierher zurück.
        // Dazu Name und Profilbild für die Navigation und der Zähler der
        // eigenen Neuigkeiten.
        is Stage.SignedIn -> key(s.me.account.id) { androidx.compose.runtime.CompositionLocalProvider(
            LocalTvVerbindung provides TvVerbindung(serverWeg, wiederDa, erneut = { scope.launch { wiederVerbinden() } }, nachsehen = {
                if (!serverWeg && !hintergrund { controller.client.nimmtAb() } && stage is Stage.SignedIn) antwortete(false)
            })) {
            TvHome(
                controller.client, s.me,
                TvServerInfo(controller.serverVersion, controller.license,
                             controller.hasFfmpeg,
                             controller.aktiverServer?.name,
                             controller.serverSprache, controller.serverSprachen),
                onAbmelden = {
                    scope.launch {
                        stage = Stage.StartingUp
                        hintergrund { controller.signOut() }
                        // Abgemeldet: zur Profilauswahl, nicht gleich zum
                        // Code. Von unterwegs gibt es keine Auswahl — dann
                        // doch der Code, der Hauptweg am Fernseher.
                        profilHier = (controller.stage as? Stage.ChoosingProfile)?.unterwegs != true
                        stage = controller.stage
                    }
                },
                onServerWechseln = { schritt { controller.serverWahl() } })
        } }
    }
}

@Composable
internal fun Mitte(content: @Composable () -> Unit) {
    Box(Modifier.fillMaxSize(), Alignment.Center) { content() }
}

@Composable
private fun TvServerScreen(message: String?, onZurueck: (() -> Unit)?,
                           onConnect: (String, String?) -> Unit) {
    var adresse by remember { mutableStateOf("") }
    var fingerabdruck by remember { mutableStateOf("") }
    var vonAussen by remember { mutableStateOf(false) }

    if (onZurueck != null) androidx.activity.compose.BackHandler { onZurueck() }

    Mitte {
        Column(horizontalAlignment = Alignment.CenterHorizontally) {
            Text("Bobcine", fontSize = 56.sp, fontWeight = FontWeight.Bold)
            Spacer(Modifier.height(12.dp))
            Text(tx(R.string.gib_die_adresse_deines_servers),
                 color = Tv.label2, fontSize = 20.sp)
            Spacer(Modifier.height(28.dp))
            androidx.compose.material3.OutlinedTextField(
                value = adresse,
                onValueChange = { adresse = it },
                singleLine = true,
                keyboardOptions = TvTastatur.ADRESSE,
                placeholder = { Text("192.168.1.20:8097") },
                modifier = Modifier.width(560.dp).feldName(tx(R.string.gib_die_adresse_deines_servers)))
            // http nach draussen: nur ein Hinweis, verbinden geht trotzdem.
            if (Adresswarnung.unverschluesseltAusserhalb(adresse)) {
                Spacer(Modifier.height(10.dp))
                Text(tx(R.string.http_ausserhalb_heimnetz), color = Tv.bad, fontSize = 16.sp,
                     textAlign = TextAlign.Center, modifier = Modifier.widthIn(max = 760.dp))
            }
            // Von unterwegs läuft die Verbindung verschlüsselt, und ein
            // Heimserver stellt sein Zertifikat meist selbst aus. Dann
            // braucht der Fernseher einmal dessen Fingerabdruck.
            if (vonAussen) {
                Spacer(Modifier.height(14.dp))
                androidx.compose.material3.OutlinedTextField(
                    value = fingerabdruck,
                    onValueChange = { fingerabdruck = it },
                    singleLine = true,
                    keyboardOptions = TvTastatur.ADRESSE,
                    placeholder = { Text(tx(R.string.fingerabdruck_64_zeichen_aus_09)) },
                    modifier = Modifier.width(560.dp).feldName(tx(R.string.fingerabdruck_64_zeichen_aus_09)))
                if (fingerabdruck.isNotBlank() && Pinnen.saubern(fingerabdruck) == null) {
                    Spacer(Modifier.height(8.dp))
                    Text(tx(R.string.das_sind_nicht_64_zeichen), color = Tv.bad, fontSize = 16.sp)
                }
            }
            if (message != null) {
                Spacer(Modifier.height(12.dp))
                Text(message, color = Tv.bad, fontSize = 16.sp,
                     textAlign = TextAlign.Center, modifier = Modifier.widthIn(max = 760.dp))
            }
            Spacer(Modifier.height(24.dp))
            Row(horizontalArrangement = Arrangement.spacedBy(18.dp)) {
                TvButton(tx(R.string.verbinden)) {
                    if (adresse.isNotBlank()) onConnect(adresse.trim(), Pinnen.saubern(fingerabdruck))
                }
                if (!vonAussen) TvButton(tx(R.string.von_unterwegs_verbinden)) { vonAussen = true }
                if (onZurueck != null) TvButton(tx(R.string.zurueck_zu_den_servern)) { onZurueck() }
            }
        }
    }
}

@Composable
private fun TvProfiles(client: ApiClient, profiles: List<ProfileCard>,
                       onEinladung: () -> Unit,
                       onMitCode: () -> Unit,
                       onServerWechseln: () -> Unit,
                       onAbbrechen: () -> Unit,
                       onUnlock: suspend (ProfileCard, String) -> Pair<String?, SessionController.NeuerSchutz?>) {
    var gewaehlt by remember { mutableStateOf<ProfileCard?>(null) }
    var ohneCode by remember { mutableStateOf<ProfileCard?>(null) }
    val anfang = remember { FocusRequester() }

    // Ein Profil ohne Code braucht keine Nachfrage.
    LaunchedEffect(ohneCode) {
        ohneCode?.let { onUnlock(it, ""); ohneCode = null }
    }

    val karte = gewaehlt
    if (karte != null) {
        androidx.activity.compose.BackHandler { gewaehlt = null; onAbbrechen() }
        TvUnlock(client, karte, null) { code -> onUnlock(karte, code) }
        return
    }

    LaunchedEffect(Unit) {
        kotlinx.coroutines.delay(100)
        runCatching { anfang.requestFocus() }
    }
    // Zurück führt zum Code — dem Hauptweg am Fernseher.
    androidx.activity.compose.BackHandler { onMitCode() }

    Mitte {
        Column(horizontalAlignment = Alignment.CenterHorizontally) {
            Text(tx(R.string.wer_schaut), fontSize = 46.sp, fontWeight = FontWeight.Bold)
            Spacer(Modifier.height(48.dp))
            LazyRow(horizontalArrangement = Arrangement.spacedBy(48.dp),
                    contentPadding = PaddingValues(horizontal = 48.dp, vertical = 12.dp)) {
                items(profiles.size, key = { profiles[it].id }) { i ->
                    val profil = profiles[i]
                    TvFocusable(
                        modifier = if (i == 0) Modifier.focusRequester(anfang) else Modifier,
                        onClick = { if (profil.needsCode) gewaehlt = profil else ohneCode = profil },
                    ) {
                        Column(horizontalAlignment = Alignment.CenterHorizontally) {
                            TvAvatar(profil.initial, profil.avatar, 140.dp,
                                     client.profilbildUrl(profil.id, profil.avatar))
                            Spacer(Modifier.height(14.dp))
                            Text(profil.name, fontSize = 20.sp)
                        }
                    }
                }
            }
            Spacer(Modifier.height(40.dp))
            // Wer einen Code bekommen hat, legt sich hier sein Profil an —
            // am Fernseher ist der Code einfacher als ein Link.
            Row(horizontalArrangement = Arrangement.spacedBy(18.dp)) {
                TvButton(tx(R.string.mit_code_anmelden)) { onMitCode() }
                TvButton(tx(R.string.ich_habe_eine_einladung)) { onEinladung() }
                TvButton(tx(R.string.server_wechseln)) { onServerWechseln() }
            }
        }
    }
}

@Composable
private fun TvUnlock(client: ApiClient, profile: ProfileCard, fehlerVorher: String?,
                     onSubmit: suspend (String) -> Pair<String?, SessionController.NeuerSchutz?>) {
    var code by remember { mutableStateOf("") }
    var senden by remember { mutableStateOf(false) }
    var fehler by remember { mutableStateOf(fehlerVorher) }
    // Nach einem Zurücksetzen: „Neue PIN festlegen", dann „Noch einmal" —
    // jeder Schritt mit leerem Feld.
    var schutz by remember { mutableStateOf<SessionController.NeuerSchutz?>(null) }
    LaunchedEffect(senden) {
        if (senden) {
            val (f, s) = onSubmit(code)
            fehler = f
            schutz = s
            if (s != null) code = ""
            senden = false
        }
    }
    val art = schutz?.art ?: profile.lockKind

    Mitte {
        Column(horizontalAlignment = Alignment.CenterHorizontally) {
            TvAvatar(profile.initial, profile.avatar, 120.dp,
                     client.profilbildUrl(profile.id, profile.avatar))
            Spacer(Modifier.height(16.dp))
            Text(profile.name, fontSize = 32.sp, fontWeight = FontWeight.SemiBold)
            Spacer(Modifier.height(24.dp))
            schutz?.let {
                Text(it.titel, fontSize = 22.sp, fontWeight = FontWeight.SemiBold)
                Spacer(Modifier.height(12.dp))
            }
            androidx.compose.material3.OutlinedTextField(
                value = code,
                onValueChange = { code = it },
                singleLine = true,
                visualTransformation =
                    androidx.compose.ui.text.input.PasswordVisualTransformation(),
                keyboardOptions = if (art == "pin") TvTastatur.PIN else TvTastatur.GEHEIM,
                placeholder = { Text(if (art == "pin") tx(R.string.pin) else tx(R.string.passwort)) },
                modifier = Modifier.width(420.dp).feldName(if (art == "pin") tx(R.string.pin) else tx(R.string.passwort)))
            fehler?.let { f ->
                Spacer(Modifier.height(12.dp))
                Text(f, color = Tv.bad, fontSize = 16.sp, textAlign = TextAlign.Center,
                     modifier = Modifier.widthIn(max = 760.dp))
            }
            Spacer(Modifier.height(22.dp))
            TvButton(if (senden) tx(R.string.einen_moment) else tx(R.string.weiter)) {
                if (!senden && code.isNotEmpty()) senden = true
            }
        }
    }
}

/**
 * Von unterwegs anmelden: Profilname und PIN oder Passwort. Der Server
 * zeigt von aussen keine Profilauswahl — sie verriete die Namen im
 * Haushalt. Die Meldung des Servers steht unverändert darunter, auch die
 * nach zu vielen Versuchen mit der Wartezeit.
 */
@Composable
private fun TvUnterwegs(onMitCode: () -> Unit, onServerWechseln: () -> Unit,
                        onSubmit: suspend (String, String) -> Pair<String?, SessionController.NeuerSchutz?>) {
    var name by remember { mutableStateOf("") }
    var geheim by remember { mutableStateOf("") }
    var fehler by remember { mutableStateOf<String?>(null) }
    var senden by remember { mutableStateOf(false) }
    // Nach einem Zurücksetzen: der eigene Schutz, zweimal (TvUnlock).
    var schutz by remember { mutableStateOf<SessionController.NeuerSchutz?>(null) }
    LaunchedEffect(senden) {
        if (senden) {
            val (f, s) = onSubmit(name, geheim)
            fehler = f
            schutz = s
            if (s != null) geheim = ""
            senden = false
        }
    }
    androidx.activity.compose.BackHandler { onMitCode() }

    Mitte {
        Column(horizontalAlignment = Alignment.CenterHorizontally) {
            Text(tx(R.string.von_unterwegs_anmelden), fontSize = 40.sp, fontWeight = FontWeight.Bold)
            Spacer(Modifier.height(12.dp))
            Text(tx(R.string.von_ausserhalb_des_heimnetzes_zeigt),
                 color = Tv.label2, fontSize = 20.sp, textAlign = TextAlign.Center,
                 modifier = Modifier.widthIn(max = 760.dp))
            Spacer(Modifier.height(28.dp))
            androidx.compose.material3.OutlinedTextField(
                value = name,
                onValueChange = { name = it },
                singleLine = true,
                placeholder = { Text(tx(R.string.profilname)) },
                modifier = Modifier.width(420.dp).feldName(tx(R.string.profilname)))
            Spacer(Modifier.height(14.dp))
            schutz?.let {
                Text(it.titel, fontSize = 22.sp, fontWeight = FontWeight.SemiBold)
                Spacer(Modifier.height(12.dp))
            }
            androidx.compose.material3.OutlinedTextField(
                value = geheim,
                onValueChange = { geheim = it },
                singleLine = true,
                visualTransformation =
                    androidx.compose.ui.text.input.PasswordVisualTransformation(),
                keyboardOptions = TvTastatur.GEHEIM,
                placeholder = { Text(when (schutz?.art) {
                    null -> tx(R.string.pin_oder_passwort)
                    "password" -> tx(R.string.passwort)
                    else -> tx(R.string.pin)
                }) },
                modifier = Modifier.width(420.dp).feldName(tx(R.string.pin_oder_passwort)))
            fehler?.let { f ->
                Spacer(Modifier.height(12.dp))
                Text(f, color = Tv.bad, fontSize = 16.sp, textAlign = TextAlign.Center,
                     modifier = Modifier.widthIn(max = 760.dp))
            }
            Spacer(Modifier.height(22.dp))
            Row(horizontalArrangement = Arrangement.spacedBy(18.dp)) {
                TvButton(if (senden) tx(R.string.einen_moment) else tx(R.string.anmelden)) {
                    if (!senden && name.isNotBlank() && geheim.isNotEmpty()) senden = true
                }
                TvButton(tx(R.string.mit_code)) { onMitCode() }
                TvButton(tx(R.string.server_wechseln)) { onServerWechseln() }
            }
        }
    }
}

// ---------------------------------------------------------------- Das Gerüst

/**
 * Was läuft: ein Titel, und falls er aus einer Liste kommt, die ganze
 * Liste samt Platz darin — damit es danach weitergeht. [ab] ist die Stelle
 * in Sekunden („Von vorn" ist 0), null heisst: beim gespeicherten Stand.
 */
internal data class TvAbspielen(
    val titel: Item,
    val liste: List<Item> = emptyList(),
    val index: Int = -1,
    val ab: Double? = null,
    val listenName: String? = null,
    // Die gewählte Fassung des ersten Titels; null: die erste.
    val dateiId: String? = null,
)

/**
 * Das Gerüst nach der Anmeldung: oben die Navigation wie im Browser —
 * Home · Filme · Serien · Suche · Merkliste · Favoriten · Filmreihen · Listen ·
 * Neuigkeiten · Wünsche · Profil —, darunter der gewählte Bereich. Darüber
 * liegt ein Stapel von Seiten (Titel, Reihe, Liste, Person, Genre); „Zurück"
 * geht ihn Schritt für Schritt ab, dann zurück zu Home.
 */
@Composable
private fun TvHome(client: ApiClient, me: Me, info: TvServerInfo, onAbmelden: () -> Unit,
                   onServerWechseln: () -> Unit) {
    // Das Konto, wie es gerade ist — ein neues Profilbild soll gleich oben stehen.
    var ich by remember { mutableStateOf(me) }
    // Die Einstellungen, wie der Player sie braucht — und wie er sie
    // ändert, wenn jemand eine Sprache wählt: hier gleich, beim Server
    // im Hintergrund. Beim nächsten Start kommen sie von dort zurück.
    var prefs by remember { mutableStateOf(me.prefs) }
    fun prefSetzen(key: String, wert: String) {
        prefs = prefs + (key to wert)
        Thread { try { client.updatePrefs(mapOf(key to wert)) } catch (e: BobcineException) {} }.start()
    }
    // Die Sprache wartet auf den Server: was er danach für das Profil
    // nennt, gilt — dann baut sich die Activity in der neuen Sprache auf.
    val activity = androidx.compose.ui.platform.LocalContext.current as? android.app.Activity
    val sprachScope = rememberCoroutineScope()
    fun spracheSetzen(wert: String) {
        prefs = prefs + (Sprachen.PREF to wert)
        sprachScope.launch {
            val neu = oderNull { withContext(Dispatchers.IO) { client.updatePrefs(mapOf(Sprachen.PREF to wert)) } }
            if (neu != null) ich = neu
            val gilt = neu?.sprache ?: wert.ifEmpty { null } ?: info.sprache
            activity?.let { Sprachwahl.anwenden(it, gilt) }
        }
    }
    var bereich by remember { mutableStateOf(TvBereich.HOME) }
    var stapel by remember { mutableStateOf<List<TvSeite>>(emptyList()) }
    var laeuft by remember { mutableStateOf<TvAbspielen?>(null) }
    // Zählt hoch, sobald sich an den Listen etwas geändert hat — angelegt,
    // umbenannt, gelöscht, ein Titel hinein oder heraus. Was Listen zeigt,
    // lädt dann neu.
    var listenStand by remember { mutableStateOf(0) }
    // Zählt hoch, wenn der Player zugeht: eine offene Titelseite lädt dann
    // neu — der Stand hat sich geändert, vielleicht auch der Haken.
    var titelStand by remember { mutableStateOf(0) }
    // Der Zähler der eigenen Neuigkeiten — für den Punkt in der Navigation.
    var ungelesen by remember { mutableStateOf(me.neuigkeiten) }
    // Genre, Sortierung und Buchstabe der Raster bleiben, wenn man von
    // einem Titel zurückkommt — ebenso, ob die Favoriten Serien zeigen.
    // Die Sortierung kommt aus dem Profil und wird dort gemerkt
    // (sort.movie, sort.series) — wie im Browser und auf dem Telefon.
    var filmWahl by remember { mutableStateOf(TvRasterWahl.aus(me.prefs, "movie")) }
    var serienWahl by remember { mutableStateOf(TvRasterWahl.aus(me.prefs, "series")) }
    fun sortierungMerken(kind: String, alt: TvRasterWahl, neu: TvRasterWahl) {
        if (alt.sortierung != neu.sortierung || alt.absteigend != neu.absteigend) {
            prefSetzen(Sortierung.prefSchluessel(kind), neu.sortierung.wert(neu.absteigend))
        }
    }
    var favoritenSerien by remember { mutableStateOf(false) }
    var merklisteGesehen by remember { mutableStateOf(false) }
    // Was die Startseite und die Raster zuletzt zeigten — damit sie nach
    // einem Titel nicht leer neu laden und oben stehen. Dazu der Halter, der
    // die Scrollstellen der Bereiche über das Öffnen einer Seite rettet.
    var startDaten by remember { mutableStateOf<TvStartDaten?>(null) }
    val rasterSpeicher = remember { HashMap<String, Seite>() }
    val halter = androidx.compose.runtime.saveable.rememberSaveableStateHolder()
    val rueckkehr = remember { TvRueckkehr() }
    // Die Sucheingabe bleibt ebenso — wer von einem Treffer zurückkommt,
    // findet seine Suche wieder.
    var suche by remember { mutableStateOf("") }
    // Ein einziger Abspieler für die bewegte Vorschau, solange das Gerüst
    // lebt — er wird für jede Karte wiederverwendet.
    val context = androidx.compose.ui.platform.LocalContext.current
    val vorschau = remember { TvVorschauSpieler(context) }
    DisposableEffect(Unit) { onDispose { vorschau.freigeben() } }
    // Geht die App in den Hintergrund (Home-Taste, anderer Eingang), lief
    // die stumme Vorschau bisher weiter — und zog Strom und Leitung.
    val besitzer = androidx.lifecycle.compose.LocalLifecycleOwner.current
    DisposableEffect(besitzer) {
        val beobachter = androidx.lifecycle.LifecycleEventObserver { _, e ->
            if (e == androidx.lifecycle.Lifecycle.Event.ON_STOP) vorschau.anhalten()
        }
        besitzer.lifecycle.addObserver(beobachter)
        onDispose { besitzer.lifecycle.removeObserver(beobachter) }
    }

    // Wechselt der Bereich aus dem Inhalt heraus (eine Zeile unter „Ich",
    // „Filme ansehen" in der leeren Merkliste), verschwindet das Element, das
    // den Fokus hatte — und der Fokus sprang auf „Startseite" ganz links in
    // der Leiste. Dann holt ihn der neue Inhalt: so lange nachfassen, bis
    // dort etwas steht, das ihn nimmt (die Seite lädt erst).
    val inhaltFokus = remember { FocusRequester() }
    var inhaltHatFokus by remember { mutableStateOf(false) }
    var hinein by remember { mutableStateOf(0) }
    LaunchedEffect(hinein) {
        if (hinein == 0) return@LaunchedEffect
        repeat(24) {
            kotlinx.coroutines.delay(if (it == 0) 60 else 150)
            if (inhaltHatFokus) return@LaunchedEffect
            runCatching { inhaltFokus.requestFocus() }
        }
    }
    fun bereichAusInhalt(b: TvBereich) { bereich = b; hinein++ }

    fun oeffnen(seite: TvSeite) { stapel = stapel + seite }
    val titelOeffnen: (Item) -> Unit = {
        // Beim Zurückkommen soll genau diese Karte den Fokus bekommen.
        rueckkehr.id = it.id
        oeffnen(TvSeite.Titel(TvTitelZiel(it)))
    }

    // Zurück auf Home: den Zähler frisch vom Server.
    LaunchedEffect(stapel.isEmpty(), bereich) {
        if (stapel.isEmpty() && bereich == TvBereich.HOME) {
            try {
                ungelesen = withContext(Dispatchers.IO) { client.me() }.neuigkeiten
            } catch (e: BobcineException) { /* dann bleibt der alte */ }
        }
    }

    // Läuft etwas oder ist eine andere Seite offen, schweigt die Vorschau.
    val startseiteSichtbar = laeuft == null && stapel.isEmpty() && bereich == TvBereich.HOME
    LaunchedEffect(startseiteSichtbar) { if (!startseiteSichtbar) vorschau.anhalten() }

    val spielt = laeuft
    if (spielt != null) {
        key(spielt) {
            TvPlayer(client, spielt, prefs, onPref = { k, w -> prefSetzen(k, w) }) {
                laeuft = null
                // Zurück auf eine Titelseite, die neu lädt — der Stand hat sich geändert.
                titelStand++
            }
        }
        return
    }

    androidx.activity.compose.BackHandler(enabled = stapel.isNotEmpty() || bereich != TvBereich.HOME) {
        when {
            stapel.isNotEmpty() -> stapel = stapel.dropLast(1)
            // Was unter „Ich" liegt, geht zurück zu „Ich" — auf die Zeile,
            // von der man kam.
            !bereich.oben -> {
                rueckkehr.id = TvRueckkehr.bereich(bereich)
                bereich = TvBereich.PROFIL
            }
            else -> bereich = TvBereich.HOME
        }
    }

    // Die oberste Seite des Stapels liegt über allem anderen.
    when (val oben = stapel.lastOrNull()) {
        is TvSeite.Titel -> {
            key(oben, titelStand) {
                TvTitel(client, oben.ziel, prefs,
                    onPlay = { laeuft = it },
                    onOpen = titelOeffnen,
                    onOpenZiel = { rueckkehr.id = it.item.id; oeffnen(TvSeite.Titel(it)) },
                    onPerson = { oeffnen(TvSeite.Person(it)) },
                    onReihe = { oeffnen(TvSeite.ReiheOffen(it)) },
                    onListeGeaendert = { listenStand++ },
                    onClose = { stapel = stapel.dropLast(1) })
            }
            return
        }
        is TvSeite.ReiheOffen -> {
            TvReihe(client, oben.id, onOpen = titelOeffnen, onPlay = { laeuft = TvAbspielen(it) })
            return
        }
        is TvSeite.SammlungOffen -> {
            TvSammlung(client, oben.id, onOpen = titelOeffnen)
            return
        }
        is TvSeite.ListeOffen -> {
            TvListe(client, oben.id, listenStand,
                onPlay = { name, eintraege, n ->
                    laeuft = TvAbspielen(n.titel, eintraege, n.index, listenName = name)
                },
                onOpen = { item, liste, i -> oeffnen(TvSeite.Titel(TvTitelZiel(item, liste, i))) },
                onGeaendert = { listenStand++ },
                onGeloescht = { listenStand++; stapel = stapel.dropLast(1) })
            return
        }
        is TvSeite.Person -> {
            TvPersonSeite(client, oben.name, onOpen = titelOeffnen)
            return
        }
        is TvSeite.Genre -> {
            // Ein Genre aus der Suche: das Raster der Filme, schon gefiltert.
            TvRaster(client, "movie", TvRasterWahl(genre = oben.name), onWahl = {},
                     onOpen = titelOeffnen, fest = true)
            return
        }
        null -> Unit
    }

    CompositionLocalProvider(LocalTvRueckkehr provides rueckkehr) {
    Box(Modifier.fillMaxSize()) {
        Column(Modifier.fillMaxSize()) {
            TvNavLeiste(bereich, ungelesen, ich, client) { bereich = it }
            Box(Modifier.fillMaxSize().focusRequester(inhaltFokus)
                    .onFocusChanged { inhaltHatFokus = it.hasFocus }) {
                halter.SaveableStateProvider(bereich.name) {
                when (bereich) {
                    TvBereich.HOME -> TvStartseite(client, vorschau, listenStand,
                        startDaten, { startDaten = it },
                        onOpen = titelOeffnen,
                        onPlay = { laeuft = it },
                        onReihe = { oeffnen(TvSeite.ReiheOffen(it.id)) },
                        onListe = { oeffnen(TvSeite.ListeOffen(it.id)) },
                        onListeAngelegt = { listenStand++; oeffnen(TvSeite.ListeOffen(it)) })
                    TvBereich.FILME -> TvRaster(client, "movie", filmWahl, { sortierungMerken("movie", filmWahl, it); filmWahl = it }, titelOeffnen,
                                                zwischenspeicher = rasterSpeicher)
                    TvBereich.SERIEN -> TvRaster(client, "series", serienWahl, { sortierungMerken("series", serienWahl, it); serienWahl = it }, titelOeffnen,
                                                 zwischenspeicher = rasterSpeicher)
                    TvBereich.SUCHE -> TvSuche(client, suche, { suche = it },
                        onOpen = titelOeffnen,
                        onPerson = { oeffnen(TvSeite.Person(it)) },
                        onGenre = { oeffnen(TvSeite.Genre(it)) },
                        onReihe = { oeffnen(TvSeite.ReiheOffen(it.id)) },
                        onSammlung = { oeffnen(TvSeite.SammlungOffen(it.id)) },
                        onZusammen = { titel, ab -> laeuft = TvAbspielen(titel, ab = ab) })
                    TvBereich.MERKLISTE -> TvMerkliste(client, merklisteGesehen, { merklisteGesehen = it },
                        onOpen = titelOeffnen) {
                        bereichAusInhalt(TvBereich.FILME)
                    }
                    TvBereich.FAVORITEN -> TvFavoriten(client, favoritenSerien,
                        onSerien = { favoritenSerien = it }, onOpen = titelOeffnen)
                    TvBereich.REIHEN -> TvFilmreihen(client, onSammlung = { oeffnen(TvSeite.SammlungOffen(it.id)) }) {
                        oeffnen(TvSeite.ReiheOffen(it.id))
                    }
                    TvBereich.LISTEN -> TvListen(client, listenStand,
                        onOpen = { oeffnen(TvSeite.ListeOffen(it)) },
                        onGeaendert = { listenStand++ })
                    TvBereich.NEUIGKEITEN -> TvNeuigkeiten(client,
                        onGelesen = { ungelesen = 0 },
                        onOpen = titelOeffnen,
                        onHome = { bereichAusInhalt(TvBereich.HOME) })
                    TvBereich.WUENSCHE -> TvWuensche(client, verwalter = ich.account.isAdmin, onOpen = titelOeffnen)
                    TvBereich.PROFIL -> TvProfil(client, ich, prefs, info,
                        onPref = { k, w -> if (k == Sprachen.PREF) spracheSetzen(w) else prefSetzen(k, w) },
                        onIch = { ich = it },
                        onAbmelden = onAbmelden,
                        onServerWechseln = onServerWechseln,
                        ungelesen = ungelesen,
                        // Die Wünsche holen sich den Fokus selbst (auf den
                        // ersten Wunsch statt aufs Eingabefeld).
                        onBereich = { if (it == TvBereich.WUENSCHE) bereich = it else bereichAusInhalt(it) })
                }
                }
            }
        }
    }
    }
}

/** Was die Startseite zuletzt zeigte — im Gerüst gehalten. */
internal data class TvStartDaten(val reihen: List<HomeRow>, val filmreihen: List<Reihe>)

// ---------------------------------------------------------------- Startseite

/**
 * Home: das Bild des fokussierten Titels gross im Hintergrund, nach einer
 * Sekunde Fokus läuft stumm ein Schnipsel daraus. Darunter alle Reihen, die
 * der Server schickt; nach der ersten die Filmreihen, am Ende die Listen.
 *
 * Oben steht — wie im Browser — ein Vorschlag ([Startvorschlag]): ein Film
 * oder eine Serie, noch nicht angefangen, mit „Ansehen" und „Mehr Infos".
 * Dort steht beim Öffnen der Fokus. Gibt es keinen, bleibt es wie bisher:
 * oben der erste Titel, der Fokus auf der ersten Karte.
 *
 * Karten in „Weiterschauen": lange OK drücken oder die Menütaste öffnet
 * „Aus „Weiterschauen" entfernen" — das × des Browsers.
 */
@Composable
private fun TvStartseite(
    client: ApiClient,
    vorschau: TvVorschauSpieler,
    listenStand: Int,
    vorher: TvStartDaten?,
    onGeladen: (TvStartDaten) -> Unit,
    onOpen: (Item) -> Unit,
    onPlay: (TvAbspielen) -> Unit,
    onReihe: (Reihe) -> Unit,
    onListe: (Liste) -> Unit,
    onListeAngelegt: (String) -> Unit,
) {
    var rows by remember { mutableStateOf(vorher?.reihen ?: emptyList()) }
    var reihen by remember { mutableStateOf(vorher?.filmreihen ?: emptyList()) }
    var listen by remember { mutableStateOf<List<Liste>>(emptyList()) }
    var fokus by remember { mutableStateOf<Item?>(null) }
    var fehler by remember { mutableStateOf<String?>(null) }
    var geladen by remember { mutableStateOf(vorher != null) }
    var versuch by remember { mutableStateOf(0) }
    var neueListe by remember { mutableStateOf(false) }
    var listenHinweis by remember { mutableStateOf<String?>(null) }
    // „Weiterschauen": für welche Karte das Menü offen ist, welche gerade
    // ausgeblendet wurde (die Meldung mit „Rückgängig") und eine Fehlermeldung.
    var menueFuer by remember { mutableStateOf<Item?>(null) }
    var ausgeblendet by remember { mutableStateOf<Item?>(null) }
    var weiterHinweis by remember { mutableStateOf<String?>(null) }
    var rueckgaengigHatFokus by remember { mutableStateOf(false) }
    val rueckgaengigFokus = remember { FocusRequester() }
    val scope = rememberCoroutineScope()
    // Die Scrollstelle: über das Öffnen eines Titels hinweg gerettet (der
    // Halter im Gerüst), beim ersten Öffnen ganz oben.
    val liste = androidx.compose.foundation.lazy.rememberLazyListState()
    val ersteKarte = remember { FocusRequester() }
    val rueckkehr = LocalTvRueckkehr.current
    // In welcher Reihe der Fokus steht: 0 die erste, -1 ausserhalb (Navigation).
    var fokusReihe by remember { mutableStateOf(-1) }
    var beendenHinweis by remember { mutableStateOf(false) }
    // Ob der Fokus wirklich in der Liste angekommen ist — ein Wunsch nach
    // Fokus kann still verpuffen (etwa während die Activity nach dem
    // Sprachwechsel neu aufgebaut wird).
    var listeHatFokus by remember { mutableStateOf(false) }
    val activity = androidx.compose.ui.platform.LocalContext.current as? android.app.Activity

    // Schon Geladenes steht sofort da; aufgefrischt wird still im
    // Hintergrund (etwa „Weiterschauen" nach einem Film). Ein Fehler zählt
    // nur, solange noch nichts da ist.
    LaunchedEffect(versuch) {
        var neu = false
        try {
            rows = withContext(Dispatchers.IO) { client.home() }
            fehler = null
            neu = true
        } catch (e: BobcineException) {
            if (rows.isEmpty()) fehler = e.message
        }
        geladen = true
        // Reihen sind eine Zugabe. Klappt das nicht — etwa bei einem
        // älteren Server —, bleibt die Startseite trotzdem stehen.
        withContext(Dispatchers.IO) { oderNull { client.collectionsStartseite() } }?.let { reihen = it }
        if (neu) onGeladen(TvStartDaten(rows, reihen))
    }

    LaunchedEffect(listenStand) {
        try {
            // Die eigenen zuerst, dann die geteilten. sortedBy ist stabil,
            // die Reihenfolge des Servers bleibt innerhalb beider Gruppen.
            listen = withContext(Dispatchers.IO) { client.playlists() }.sortedBy { !it.meine }
        } catch (e: BobcineException) {
            listen = emptyList()
        }
    }

    if (neueListe) {
        TvNameDialog(tx(R.string.neue_liste), "", tx(R.string.anlegen), onDismiss = { neueListe = false }) { name ->
            neueListe = false
            scope.launch {
                try {
                    val angelegt = withContext(Dispatchers.IO) { client.createPlaylist(name) }
                    // Gleich hinein in die neue Liste — dort geht es weiter.
                    onListeAngelegt(angelegt.id)
                } catch (e: BobcineException) {
                    listenHinweis = e.message
                }
            }
        }
    }

    val gefuellt = rows.filter { it.items.isNotEmpty() }
    // Der Vorschlag bleibt, solange die App läuft und er noch passt — auch
    // wenn die Seite still neu lädt (etwa nach einem Film).
    val vorschlag = remember(rows) { Startvorschlag.waehlen(rows) }
    val held = vorschlag?.item
    val gezeigt = fokus ?: held ?: gefuellt.firstOrNull()?.items?.firstOrNull()
    // Mit Vorschlag zählt er als oberste Zeile (0), die Reihen darunter ab 1.
    val versatz = if (held != null) 1 else 0

    /** „Ansehen" im Vorschlag: ein Film läuft, eine Serie ab ihrer ersten offenen Folge. */
    fun heldAnsehen(item: Item) {
        scope.launch {
            val start = try {
                withContext(Dispatchers.IO) {
                    if (item.kind == "series")
                        Abspielfolge(client).naechstesInListe(listOf(item), 0)?.let { TvAbspielen(it.titel) }
                    else TvAbspielen(item)
                }
            } catch (e: BobcineException) {
                null
            }
            // Klappt das nicht, geht es zur Titelseite — dort steht, warum.
            if (start != null) onPlay(start) else onOpen(item)
        }
    }

    /**
     * Eine Karte aus „Weiterschauen" nehmen, wie das × im Browser: sofort
     * weg, die Seite lädt neu, und unten steht „Rückgängig" mit dem Fokus —
     * die Karte, auf der er stand, gibt es ja nicht mehr.
     */
    fun ausWeiterschauen(item: Item) {
        scope.launch {
            try {
                withContext(Dispatchers.IO) { client.weiterAusblenden(item.id) }
            } catch (e: BobcineException) {
                weiterHinweis = e.message
                return@launch
            }
            weiterHinweis = null
            // Die Karte unter dem Fokus gibt es nicht mehr — der Kopf soll
            // nicht weiter ihren Titel zeigen.
            fokus = null
            rows = HomeRow.ohneWeiter(rows, item.id)
            ausgeblendet = item
            versuch++
        }
    }

    fun wiederEinblenden(item: Item) {
        ausgeblendet = null
        scope.launch {
            try {
                withContext(Dispatchers.IO) { client.weiterEinblenden(item.id) }
            } catch (e: BobcineException) {
                weiterHinweis = e.message
            }
            versuch++
        }
    }

    /** Ganz nach oben und auf die erste Karte der ersten Reihe. */
    val eingabeArt = androidx.compose.ui.platform.LocalInputModeManager.current
    @OptIn(androidx.compose.ui.ExperimentalComposeUiApi::class)
    suspend fun nachOben() {
        // Kam zuletzt ein Tippen (Touch-Modus — etwa über adb oder eine
        // Fernbedienungs-App), nähme keine Karte den Fokus an: zurück in
        // den Tastenmodus, wie nach einem Druck aufs Steuerkreuz.
        eingabeArt.requestInputMode(androidx.compose.ui.input.InputMode.Keyboard)
        liste.scrollToItem(0)
        // Bis zu drei Sekunden: so lange fragen, bis die erste Karte den
        // Fokus wirklich hat — die Reihe muss erst wieder aufgebaut sein.
        repeat(30) {
            kotlinx.coroutines.delay(100)
            if (listeHatFokus && fokusReihe == 0) return
            runCatching { ersteKarte.requestFocus() }
        }
    }

    // Beim ersten Öffnen: oben stehen, der Fokus auf der ersten Karte —
    // nicht auf der Navigation und nicht unten bei „Listen". (Kamen die
    // Listen vor den Reihen an, hielt die Liste sie als erste sichtbare
    // fest, und Weiterschauen lag unerreichbar darüber.)
    val ersteDa = gefuellt.isNotEmpty()
    LaunchedEffect(ersteDa) {
        if (ersteDa && vorher == null && rueckkehr.id == null) {
            // Nach der Navigation, die sich beim Öffnen den Fokus holt.
            kotlinx.coroutines.delay(250)
            nachOben()
        }
    }

    // Zurück wie bei TV-Apps üblich: steht man weiter unten, erst nach
    // oben auf die erste Reihe; von oben beim ersten Druck ein Hinweis,
    // erst der zweite beendet die App.
    androidx.activity.compose.BackHandler {
        val unten = fokusReihe > 0 || (fokusReihe < 0 && liste.firstVisibleItemIndex > 0)
        if (unten && gefuellt.isNotEmpty()) {
            beendenHinweis = false
            scope.launch { nachOben() }
        } else if (beendenHinweis) {
            activity?.finish()
        } else {
            beendenHinweis = true
            scope.launch {
                kotlinx.coroutines.delay(3000)
                beendenHinweis = false
            }
        }
    }

    // Die Meldung „… entfernt · Rückgängig": hat den Fokus, bis sie nach
    // acht Sekunden verschwindet oder „Zurück" sie schliesst; dann geht es
    // wieder nach oben.
    LaunchedEffect(ausgeblendet) {
        if (ausgeblendet == null) return@LaunchedEffect
        kotlinx.coroutines.delay(100)
        runCatching { rueckgaengigFokus.requestFocus() }
        kotlinx.coroutines.delay(8000)
        val hatteFokus = rueckgaengigHatFokus
        ausgeblendet = null
        if (hatteFokus) nachOben()
    }
    androidx.activity.compose.BackHandler(enabled = ausgeblendet != null) {
        ausgeblendet = null
        scope.launch { nachOben() }
    }

    menueFuer?.let { karte ->
        TvWeiterMenue(karte, onDismiss = { menueFuer = null }, onOpen = { menueFuer = null; onOpen(karte) }) {
            menueFuer = null
            ausWeiterschauen(karte)
        }
    }

    Box(Modifier.fillMaxSize()) {
        // Das Bild des fokussierten Titels im Hintergrund — so sieht man
        // schon beim Durchblättern, worum es geht.
        if (gezeigt != null) {
            AsyncImage(
                model = client.wideUrl(gezeigt),
                contentDescription = null,
                contentScale = ContentScale.Crop,
                modifier = Modifier.fillMaxSize())
            // Nach einer Sekunde Fokus läuft stumm ein Schnipsel aus dem Film
            // über dem Bild — nur hier am Fernseher, nicht am Telefon.
            TvVorschauBild(vorschau, client, fokus ?: held)
            Box(Modifier.fillMaxSize().background(Brush.horizontalGradient(
                listOf(Color(0xF2050507), Color(0x8C050507), Color(0xE6050507)))))
            // Oben weich in den Grund der Leiste: Das Bild begann sonst mit
            // einer harten Kante quer über den Bildschirm.
            Box(Modifier.fillMaxWidth().height(72.dp).background(Brush.verticalGradient(
                listOf(Tv.background, Color(0x00050507)))))
        }

        LazyColumn(
            state = liste,
            contentPadding = PaddingValues(start = 56.dp, top = 12.dp, bottom = 48.dp),
            modifier = Modifier.fillMaxSize().onFocusChanged {
                listeHatFokus = it.hasFocus
                if (!it.hasFocus) fokusReihe = -1
            },
        ) {
            // Erst wenn die Reihen da sind (oder feststeht, dass keine
            // kommen): sonst stünden die Listen allein da und behielten
            // ihren Platz oben, wenn die Reihen darüber eingefügt werden.
            if (geladen || gefuellt.isNotEmpty()) {
            if (gezeigt != null) {
                item(key = "bobcine:kopf") {
                    Column(Modifier.padding(bottom = 28.dp, end = 56.dp)) {
                        // Der Vorschlag: klein die Reihe, aus der er kommt,
                        // und der Schriftzug statt des Namens, wenn es einen gibt.
                        val vorschlagZeigen = held != null && gezeigt.id == held.id
                        val quelle = vorschlag?.quelle.takeIf { vorschlagZeigen }.orEmpty()
                        var logoKaputt by remember(gezeigt.id) { mutableStateOf(false) }
                        val logo = if (vorschlagZeigen && !logoKaputt) client.logoUrl(gezeigt) else null
                        // Der Kopf bleibt gleich hoch, ob er den Vorschlag
                        // (Reihe darüber, Schriftzug) oder die fokussierte Karte
                        // (Name) zeigt: Sonst schrumpfte er beim Hinuntergehen,
                        // alles rückte nach oben, und die Überschrift der ersten
                        // Reihe verschwand unter der Leiste. Die Zeilen stehen
                        // als ein Block unten, direkt über den Knöpfen — der
                        // freie Platz liegt darüber im Bild. Vorher hatte jede
                        // Zeile ihren festen Platz, mit Löchern von 200 Pixeln
                        // über dem Titel und 130 unter der Beschreibung.
                        Column(Modifier.height(224.dp), verticalArrangement = Arrangement.Bottom) {
                            if (quelle.isNotEmpty()) {
                                Text(quelle, color = Tv.label2, fontSize = 20.sp,
                                     fontWeight = FontWeight.SemiBold, maxLines = 1)
                                Spacer(Modifier.height(6.dp))
                            }
                            if (logo != null) {
                                AsyncImage(model = logo, contentDescription = gezeigt.title,
                                           contentScale = ContentScale.Fit, alignment = Alignment.BottomStart,
                                           onError = { logoKaputt = true },
                                           // Eine feste Fläche: Mit heightIn/widthIn rechnete der
                                           // Bildlader mit einer anderen Grösse, als die Fläche
                                           // hatte — der Schriftzug wurde oben abgeschnitten.
                                           modifier = Modifier.size(width = 480.dp, height = 104.dp))
                            } else {
                                Text(gezeigt.title, fontSize = 44.sp, lineHeight = 52.sp, fontWeight = FontWeight.Bold,
                                     maxLines = 2, overflow = TextOverflow.Ellipsis,
                                     modifier = Modifier.widthIn(max = 840.dp))
                            }
                            Spacer(Modifier.height(8.dp))
                            Text(gezeigt.subtitleLine, color = Tv.label2, fontSize = 18.sp, maxLines = 1,
                                 overflow = TextOverflow.Ellipsis)
                            gezeigt.overview?.takeIf { it.isNotBlank() }?.let {
                                Spacer(Modifier.height(10.dp))
                                Text(it, color = Tv.label2, fontSize = 16.sp, maxLines = 2,
                                     overflow = TextOverflow.Ellipsis,
                                     modifier = Modifier.widthIn(max = 840.dp))
                            }
                        }
                        // „Ansehen" und „Mehr Infos" gehören zum Vorschlag.
                        // Steht der Fokus auf einer Karte, zeigt der Kopf
                        // deren Titel — die Knöpfe bleiben dann unsichtbar
                        // an ihrem Platz, damit „hoch" sie wieder findet
                        // und nichts springt.
                        if (held != null) {
                            val knopfFokus = Modifier.onFocusChanged {
                                if (it.isFocused) { fokus = null; fokusReihe = 0 }
                            }
                            Spacer(Modifier.height(22.dp))
                            Row(Modifier.alpha(if (fokus == null) 1f else 0f),
                                horizontalArrangement = Arrangement.spacedBy(18.dp)) {
                                TvButton(
                                    if (held.kind == "series") Titelseite.serienText(held) else Titelseite.abspielText(held),
                                    spielen = true,
                                    modifier = Modifier.focusRequester(ersteKarte).then(knopfFokus),
                                ) { heldAnsehen(held) }
                                TvButton(tx(R.string.mehr_infos), modifier = knopfFokus) { onOpen(held) }
                            }
                        }
                    }
                }
            }
            // Alle Reihen, die der Server schickt — kein Schlüssel ist hier
            // fest verdrahtet. Die Vorsilbe hält sie von den eigenen fern.
            gefuellt.forEachIndexed { i, row ->
                item(key = "reihe:" + row.key) {
                    TvKartenReihe(client, row.title, row.items,
                        onFocus = { fokus = it; fokusReihe = i + versatz }, onOpen = onOpen,
                        ersterFokus = if (i == 0 && held == null) ersteKarte else null,
                        onMenue = { karte: Item -> menueFuer = karte }.takeIf { row.key == HomeRow.WEITERSCHAUEN },
                        ohneNeu = row.key == HomeRow.WEITERSCHAUEN || row.key == "watchlist")
                }
                if (i == HomeRow.vorDenFilmreihen(gefuellt) - 1 && reihen.isNotEmpty()) {
                    item(key = "bobcine:filmreihen") {
                        Column(Modifier.padding(bottom = 28.dp)) {
                            Text(tx(R.string.filmreihen), fontSize = 24.sp, fontWeight = FontWeight.SemiBold)
                            Spacer(Modifier.height(4.dp))
                            TvQuerReihe {
                                items(reihen, key = { it.id }) { reihe ->
                                    TvKachel(
                                        bild = client.reiheBildUrl(reihe),
                                        titel = reihe.name,
                                        zeile = reihe.anzahlText,
                                        onFocus = { fokusReihe = 1 + versatz },
                                        onClick = { onReihe(reihe) })
                                }
                            }
                        }
                    }
                }
            }

            // Die Listen stehen immer da — auch leer: dann nur mit „Neue
            // Liste", denn anlegen soll man sie auch hier können.
            item(key = "bobcine:listen") {
                Column(Modifier.padding(bottom = 28.dp)) {
                    Text(tx(R.string.listen), fontSize = 24.sp, fontWeight = FontWeight.SemiBold)
                    listenHinweis?.let {
                        Spacer(Modifier.height(6.dp))
                        Text(it, color = Tv.bad, fontSize = 16.sp)
                    }
                    Spacer(Modifier.height(4.dp))
                    TvQuerReihe {
                        items(listen, key = { it.id }) { liste ->
                            TvKachel(
                                bild = liste.vorschau.firstOrNull()?.let { client.posterUrl(it) },
                                titel = liste.name,
                                // Wer eine geteilte Liste angelegt hat — mehr nicht.
                                zeile = if (liste.meine) liste.anzahlText
                                        else tx(R.string.x_von_x, liste.anzahlText, liste.von.name),
                                onFocus = { fokusReihe = Int.MAX_VALUE },
                                onClick = { onListe(liste) })
                        }
                        item(key = "bobcine:neue-liste") {
                            TvKachel(bild = null, titel = tx(R.string.neue_liste), zeile = tx(R.string.anlegen),
                                     symbol = "+", onFocus = { fokusReihe = Int.MAX_VALUE },
                                     onClick = { neueListe = true })
                        }
                    }
                }
            }
            }
        }

        // Nach dem Ausblenden: was weg ist, und „Rückgängig" — mit dem Fokus.
        ausgeblendet?.let { weg ->
            Row(Modifier.align(Alignment.BottomCenter).padding(bottom = 40.dp)
                    .clip(RoundedCornerShape(16.dp)).background(Color(0xF012121A))
                    .padding(start = 24.dp, end = 12.dp, top = 10.dp, bottom = 10.dp),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(20.dp)) {
                Text(tx(R.string.aus_weiterschauen_entfernt, weg.kartenTitel), fontSize = 20.sp,
                     maxLines = 1, overflow = TextOverflow.Ellipsis, modifier = Modifier.widthIn(max = 700.dp))
                TvButton(tx(R.string.rueckgaengig),
                         modifier = Modifier.focusRequester(rueckgaengigFokus)
                             .onFocusChanged { rueckgaengigHatFokus = it.isFocused }) { wiederEinblenden(weg) }
            }
        }
        weiterHinweis?.let {
            if (ausgeblendet == null) {
                Text(it, color = Tv.bad, fontSize = 20.sp,
                     modifier = Modifier.align(Alignment.BottomCenter).padding(bottom = 40.dp)
                         .clip(RoundedCornerShape(16.dp)).background(Color(0xE612121A))
                         .padding(horizontal = 24.dp, vertical = 14.dp))
                LaunchedEffect(it) {
                    kotlinx.coroutines.delay(5000)
                    weiterHinweis = null
                }
            }
        }

        if (beendenHinweis) {
            Text(tx(R.string.zum_beenden_nochmals_zurueck), fontSize = 20.sp,
                 modifier = Modifier.align(Alignment.BottomCenter).padding(bottom = 40.dp)
                     .clip(RoundedCornerShape(16.dp)).background(Color(0xE612121A))
                     .padding(horizontal = 24.dp, vertical = 14.dp))
        }

        fehler?.let {
            Mitte { TvFehler(it) { fehler = null; geladen = false; versuch++ } }
        }
        if (!geladen && fehler == null && gefuellt.isEmpty()) {
            TvNeuWennWiederDa(true) { versuch++ }
            Mitte { TvKreis() }
        }
        if (geladen && fehler == null && gefuellt.isEmpty()) {
            Mitte {
                Text(tx(R.string.noch_nichts_da_sobald_filme),
                     color = Tv.label2, fontSize = 20.sp)
            }
        }
    }
}

/**
 * Das Menü einer Karte in „Weiterschauen" — lange OK oder die Menütaste.
 * Der Fokus steht auf „Aus „Weiterschauen" entfernen"; „Zurück" schliesst.
 */
@Composable
private fun TvWeiterMenue(karte: Item, onDismiss: () -> Unit, onOpen: () -> Unit, onEntfernen: () -> Unit) {
    val anfang = remember { FocusRequester() }
    LaunchedEffect(Unit) {
        kotlinx.coroutines.delay(100)
        runCatching { anfang.requestFocus() }
    }
    TvDialogRahmen(onDismiss = onDismiss) {
        Text(karte.kartenTitel, fontSize = 28.sp, fontWeight = FontWeight.Bold,
             maxLines = 2, overflow = TextOverflow.Ellipsis)
        karte.folgenUnterzeile?.let {
            Spacer(Modifier.height(4.dp))
            Text(it, color = Tv.label2, fontSize = 17.sp, maxLines = 1, overflow = TextOverflow.Ellipsis)
        }
        Spacer(Modifier.height(16.dp))
        TvZeile(tx(R.string.aus_weiterschauen_entfernen), modifier = Modifier.focusRequester(anfang)) { onEntfernen() }
        TvZeile(tx(R.string.mehr_infos)) { onOpen() }
        TvZeile(tx(R.string.abbrechen)) { onDismiss() }
    }
}

/** Eine Reihe von Karten mit Überschrift — auf Home und auf der Titelseite. */
@Composable
internal fun TvKartenReihe(
    client: ApiClient,
    titel: String,
    eintraege: List<Item>,
    onFocus: (Item) -> Unit = {},
    onOpen: (Item) -> Unit,
    hier: String? = null,
    breite: Dp = Tv.KARTE,
    ersterFokus: FocusRequester? = null,
    // Lange OK oder die Menütaste auf einer Karte (etwa in „Weiterschauen").
    onMenue: ((Item) -> Unit)? = null,
    // „Weiterschauen": Was man angefangen hat, ist nicht mehr „Neu".
    ohneNeu: Boolean = false,
    // Was der Behälter rechts frei lässt — die Reihe läuft darüber bis an den Bildrand.
    randRechts: Dp = 0.dp,
) {
    Column(Modifier.padding(bottom = 28.dp)) {
        Text(titel, fontSize = 24.sp, fontWeight = FontWeight.SemiBold)
        Spacer(Modifier.height(4.dp))
        TvQuerReihe(randRechts = randRechts) {
            val gezeigt = eintraege.distinctBy { it.id }
            items(gezeigt, key = { it.id }) { item ->
                // Ein Druck öffnet die Titelseite; dort steht „Abspielen"
                // schon unter dem Fokus.
                TvCard(client, item,
                    modifier = if (ersterFokus != null && item.id == gezeigt.first().id)
                        Modifier.focusRequester(ersterFokus) else Modifier,
                    onFocus = { onFocus(item) },
                    onClick = { onOpen(item) },
                    breite = breite,
                    hervorgehoben = item.id == hier,
                    onMenue = onMenue?.let { m -> { m(item) } },
                    ohneNeu = ohneNeu)
            }
        }
    }
}

// ---------------------------------------------------------------- Filmreihen

/**
 * Eine Filmreihe: ihre Filme in der Reihenfolge der Reihe, dazu „Ansehen"
 * oder „Weiter mit …" — der erste Film, der noch nicht gesehen ist.
 */
@Composable
private fun TvReihe(client: ApiClient, reiheId: String, onOpen: (Item) -> Unit, onPlay: (Item) -> Unit) {
    var reihe by remember(reiheId) { mutableStateOf<Reihe?>(null) }
    var fehler by remember(reiheId) { mutableStateOf<String?>(null) }
    var fokus by remember(reiheId) { mutableStateOf<Item?>(null) }
    // Ein fehlender Film unter dem Fokus: seine Zeile statt der Beschreibung der Reihe.
    var fokusFehlt by remember(reiheId) { mutableStateOf<FehlenderFilm?>(null) }
    var versuch by remember(reiheId) { mutableStateOf(0) }
    val anfang = remember { FocusRequester() }
    val scope = rememberCoroutineScope()

    // Fehlende Filme wünschen (Issue #3) — je TMDb-Kennung: was gerade
    // geschickt wird, was gewünscht ist (sofort „Gewünscht"), was schon da
    // ist (409) und was nicht klappte.
    var laeuft by remember(reiheId) { mutableStateOf(setOf<Long>()) }
    var gewuenscht by remember(reiheId) { mutableStateOf(mapOf<Long, WunschStand>()) }
    var schonDa by remember(reiheId) { mutableStateOf(mapOf<Long, SchonDa>()) }
    var meldung by remember(reiheId) { mutableStateOf(mapOf<Long, String>()) }

    LaunchedEffect(reiheId, versuch) {
        try {
            reihe = withContext(Dispatchers.IO) { client.collection(reiheId) }
        } catch (e: BobcineException) {
            fehler = e.message
        }
    }

    fun wuenschen(f: FehlenderFilm) {
        if (f.tmdbId in laeuft) return
        laeuft = laeuft + f.tmdbId
        meldung = meldung - f.tmdbId
        scope.launch {
            try {
                val a = withContext(Dispatchers.IO) {
                    client.wuenschen(f.titel, f.jahr, art = "movie", tmdbId = f.tmdbId, originaltitel = f.originaltitel)
                }
                a.wunsch?.let { w ->
                    gewuenscht = gewuenscht + (f.tmdbId to WunschStand.aus(w))
                    meldung = meldung + (f.tmdbId to w.rueckmeldung)
                }
                a.schonDa?.let { schonDa = schonDa + (f.tmdbId to it) }
            } catch (e: BobcineException) {
                meldung = meldung + (f.tmdbId to (e.message ?: Texte.t(Tx.FEHLER_ALLGEMEIN)))
            } finally {
                laeuft = laeuft - f.tmdbId
            }
        }
    }

    fun ansehen(itemId: String) {
        scope.launch {
            try {
                onOpen(withContext(Dispatchers.IO) { client.item(itemId) }.item)
            } catch (e: BobcineException) {
                fehler = e.message
            }
        }
    }

    val r = reihe
    if (r == null) {
        TvLaden(fehler) { fehler = null; versuch++ }
        return
    }
    val eintraege = remember(r) { r.eintraege }

    // Gleich auf „Ansehen" stehen, damit niemand erst suchen muss, wo der
    // Fokus ist — gibt es keinen Film zum Ansehen, auf dem ersten der
    // Reihe. Klappt das nicht, holt ihn der erste Tastendruck.
    LaunchedEffect(r.id) {
        kotlinx.coroutines.delay(100)
        runCatching { anfang.requestFocus() }
    }

    Box(Modifier.fillMaxSize()) {
        // Der Hintergrund der Reihe selbst, sonst der des fokussierten Films.
        val bild = if (fokus == null && r.backdrop != null) client.reiheBildUrl(r, breit = true) else null
        if (bild != null) {
            AsyncImage(model = bild, contentDescription = null, contentScale = ContentScale.Crop,
                       modifier = Modifier.fillMaxSize())
            Box(Modifier.fillMaxSize().background(Brush.horizontalGradient(
                listOf(Color(0xF2050507), Color(0xB3050507), Color(0xE6050507)))))
        } else {
            TvHintergrund(client, fokus ?: r.items.firstOrNull())
        }
        Column(Modifier.fillMaxSize().padding(start = 56.dp, top = 48.dp, end = 56.dp)) {
            Text(r.name, fontSize = 46.sp, fontWeight = FontWeight.Bold,
                 maxLines = 2, overflow = TextOverflow.Ellipsis)
            Spacer(Modifier.height(8.dp))
            Text(r.unterzeile, color = Tv.label2, fontSize = 18.sp)
            val ff = fokusFehlt
            if (ff != null) {
                Spacer(Modifier.height(10.dp))
                Text(ff.titelZeile + " · " + ff.hinweis, color = Color.White, fontSize = 18.sp,
                     fontWeight = FontWeight.SemiBold, maxLines = 1, overflow = TextOverflow.Ellipsis,
                     modifier = Modifier.widthIn(max = 860.dp))
                ff.beschreibung.takeIf { it.isNotBlank() }?.let {
                    Text(it, color = Tv.label2, fontSize = 16.sp, maxLines = 2,
                         overflow = TextOverflow.Ellipsis, modifier = Modifier.widthIn(max = 860.dp))
                }
            } else r.overview?.takeIf { it.isNotBlank() }?.let {
                Spacer(Modifier.height(10.dp))
                Text(it, color = Tv.label2, fontSize = 16.sp, maxLines = 3,
                     overflow = TextOverflow.Ellipsis,
                     modifier = Modifier.widthIn(max = 860.dp))
            }
            val n = r.naechster
            if (n != null) {
                Spacer(Modifier.height(24.dp))
                TvButton(r.abspielText, gross = true, spielen = true, modifier = Modifier.focusRequester(anfang)) { onPlay(n) }
            }
            Spacer(Modifier.height(24.dp))
            TvQuerReihe(vertikal = 16.dp, randRechts = Tv.RAND) {
                items(eintraege.size, key = { eintraege[it].schluessel }) { i ->
                    val start = if (n == null && i == 0) Modifier.focusRequester(anfang) else Modifier
                    when (val e = eintraege[i]) {
                        is ReihenEintrag.Vorhanden -> TvCard(client, e.item,
                            modifier = start,
                            onFocus = { fokus = e.item; fokusFehlt = null },
                            onClick = { onOpen(e.item) })
                        is ReihenEintrag.Fehlt -> {
                            val f = e.film
                            val da = schonDa[f.tmdbId]
                            val wunsch = gewuenscht[f.tmdbId] ?: f.wunsch
                            TvFehlendKarte(client, f,
                                wunsch = wunsch,
                                schonDa = da,
                                laeuft = f.tmdbId in laeuft,
                                meldung = meldung[f.tmdbId],
                                modifier = start,
                                onFocus = { fokusFehlt = f },
                                onClick = {
                                    when {
                                        da != null -> ansehen(da.itemId)
                                        wunsch == null -> wuenschen(f)
                                    }
                                })
                        }
                    }
                }
            }
        }
    }
}

// ---------------------------------------------------------------- Listen

/**
 * Eine Liste: oben ein grosses „Abspielen", das die ganze Liste am Stück
 * spielt, darunter die Titel. Ein Druck auf einen Titel öffnet seine
 * Titelseite — mit „Ab hier abspielen", „Aus der Liste nehmen" und dem
 * Verschieben nach vorn oder hinten.
 *
 * Wer die Liste angelegt hat, kann sie hier umbenennen, teilen und löschen.
 */
@Composable
private fun TvListe(
    client: ApiClient,
    listeId: String,
    stand: Int,
    onPlay: (String, List<Item>, AmStueck.Naechstes) -> Unit,
    onOpen: (Item, Liste, Int) -> Unit,
    onGeaendert: () -> Unit,
    onGeloescht: () -> Unit,
) {
    var liste by remember(listeId) { mutableStateOf<Liste?>(null) }
    var fehler by remember(listeId) { mutableStateOf<String?>(null) }
    var hinweis by remember(listeId) { mutableStateOf<String?>(null) }
    var fokus by remember(listeId) { mutableStateOf<Item?>(null) }
    var sucht by remember { mutableStateOf(false) }
    var umbenennen by remember { mutableStateOf(false) }
    var loeschen by remember { mutableStateOf(false) }
    val scope = rememberCoroutineScope()
    val abspielenFokus = remember { FocusRequester() }

    var versuch by remember(listeId) { mutableStateOf(0) }
    // Neu laden, wenn sich an den Listen etwas getan hat — etwa ein Titel
    // über seine Titelseite herausgenommen wurde.
    LaunchedEffect(listeId, stand, versuch) {
        try {
            liste = withContext(Dispatchers.IO) { client.playlist(listeId) }
        } catch (e: BobcineException) {
            fehler = e.message
        }
    }

    val l = liste
    if (l == null) {
        TvLaden(fehler) { fehler = null; versuch++ }
        return
    }

    /** Die Liste ab [ab] abspielen. Was dort zuerst läuft, weiss der Server. */
    fun abspielenAb(ab: Int) {
        if (sucht) return
        sucht = true
        hinweis = null
        val eintraege = l.items
        scope.launch {
            try {
                val erstes = withContext(Dispatchers.IO) {
                    Abspielfolge(client).naechstesInListe(eintraege, ab)
                }
                if (erstes != null) onPlay(l.name, eintraege, erstes)
                else hinweis = tx(R.string.ab_hier_ist_nichts_was)
            } catch (e: BobcineException) {
                hinweis = e.message
            }
            sucht = false
        }
    }

    /** Teilen oder Mitschreiben umschalten — sofort sichtbar, dann zum Server. */
    fun freigabe(geteilt: Boolean? = null, gemeinsam: Boolean? = null) {
        liste = l.copy(
            geteilt = geteilt ?: (l.geteilt || gemeinsam == true),
            gemeinsam = gemeinsam ?: (l.gemeinsam && geteilt != false))
        scope.launch {
            try {
                withContext(Dispatchers.IO) {
                    // Wer die Freigabe zurücknimmt, nimmt auch das
                    // Mitschreiben zurück — sonst käme es beim nächsten
                    // Teilen unbemerkt wieder.
                    if (geteilt == false) client.updatePlaylist(l.id, geteilt = false, gemeinsam = false)
                    else client.updatePlaylist(l.id, geteilt = geteilt, gemeinsam = gemeinsam)
                }
                onGeaendert()
            } catch (e: BobcineException) {
                hinweis = e.message
            }
        }
    }

    // Der Fokus steht gleich auf „Abspielen" — das will man hier meistens.
    LaunchedEffect(l.id) {
        kotlinx.coroutines.delay(100)
        runCatching { abspielenFokus.requestFocus() }
    }

    val rollen = rememberScrollState()
    // 5 % der Höhe: So viel schneiden alte Fernseher unten ab.
    val randUnten = 27.dp
    val randPx = with(androidx.compose.ui.platform.LocalDensity.current) { randUnten.toPx() }
    val regel = remember(randPx) { ImSeitenrand(randPx) }
    Box(Modifier.fillMaxSize()) {
        TvHintergrund(client, fokus ?: l.items.firstOrNull())
        // Kopf und Karten passen zusammen auf den Bildschirm (540 dp hoch),
        // mit Abstand zum unteren Rand. Braucht der Kopf mehr — ein langer
        // Name, ein Hinweis —, rückt die Seite nach, sobald eine Karte den
        // Fokus hat, und auf den Knöpfen wieder ganz nach oben.
        CompositionLocalProvider(androidx.compose.foundation.gestures.LocalBringIntoViewSpec provides regel) {
        Column(Modifier.fillMaxSize().verticalScroll(rollen)
                   .padding(start = Tv.RAND, top = 48.dp, end = Tv.RAND, bottom = randUnten)) {
            Text(l.name, fontSize = 36.sp, fontWeight = FontWeight.Bold,
                 maxLines = 2, overflow = TextOverflow.Ellipsis)
            Spacer(Modifier.height(4.dp))
            Text(
                buildList {
                    add(l.anzahlText)
                    if (!l.meine) add(tx(R.string.von_x, l.von.name) + if (l.gemeinsam) tx(R.string.du_darfst_mitschreiben) else "")
                    else if (l.gemeinsam) add(tx(R.string.geteilt_alle_duerfen_mitschreiben))
                    else if (l.geteilt) add(tx(R.string.im_haushalt_geteilt))
                    else add(tx(R.string.nur_fuer_dich))
                }.joinToString(" · "),
                color = Tv.label2, fontSize = 18.sp)
            Spacer(Modifier.height(14.dp))
            // Kurze Wörter und schmale Pillen, damit alle fünf nebeneinander
            // ins Bild passen; die Bedienungshilfen lesen den ganzen Satz.
            TvQuerReihe(Modifier.onFocusChanged { if (it.hasFocus) scope.launch { rollen.animateScrollTo(0) } },
                        abstand = 10.dp, vertikal = 6.dp, randRechts = Tv.RAND, ausrichtung = Alignment.CenterVertically) {
                if (l.items.isNotEmpty()) {
                    item {
                        TvButton(tx(R.string.abspielen), spielen = true,
                                 modifier = Modifier.focusRequester(abspielenFokus)) { abspielenAb(0) }
                    }
                }
                // Umbenennen, Teilen und Löschen nur für die Person, die die
                // Liste angelegt hat — der Server lässt sonst nichts zu.
                if (l.meine) {
                    item {
                        TvButton(tx(R.string.umbenennen), knapp = true,
                                 modifier = if (l.items.isEmpty()) Modifier.focusRequester(abspielenFokus)
                                            else Modifier) { umbenennen = true }
                    }
                    item {
                        val satz = if (l.geteilt) tx(R.string.im_haushalt_zeigen_an) else tx(R.string.im_haushalt_zeigen_aus)
                        TvButton(if (l.geteilt) tx(R.string.im_haushalt_an) else tx(R.string.im_haushalt_aus), knapp = true,
                                 modifier = Modifier.semantics { contentDescription = satz }) {
                            freigabe(geteilt = !l.geteilt)
                        }
                    }
                    item {
                        val satz = if (l.gemeinsam) tx(R.string.alle_duerfen_mitschreiben_an) else tx(R.string.alle_duerfen_mitschreiben_aus)
                        TvButton(if (l.gemeinsam) tx(R.string.mitschreiben_an) else tx(R.string.mitschreiben_aus), knapp = true,
                                 modifier = Modifier.semantics { contentDescription = satz }) {
                            freigabe(gemeinsam = !l.gemeinsam)
                        }
                    }
                    item { TvButton(tx(R.string.loeschen), knapp = true) { loeschen = true } }
                }
            }
            if (l.meine) {
                Spacer(Modifier.height(4.dp))
                Text(if (l.geteilt) tx(R.string.wer_sie_sieht_sieht_nur)
                     else tx(R.string.nur_du_siehst_diese_liste),
                     color = Tv.label3, fontSize = 15.sp)
            }
            if (l.items.isEmpty()) {
                Spacer(Modifier.height(16.dp))
                Text(
                    if (l.darfAendern) tx(R.string.noch_leer_auf_der_seite)
                    else tx(R.string.diese_liste_ist_noch_leer),
                    color = Tv.label2, fontSize = 20.sp)
            }
            hinweis?.let {
                Spacer(Modifier.height(12.dp))
                Text(it, color = Tv.label2, fontSize = 17.sp)
            }
            Spacer(Modifier.height(4.dp))
            TvQuerReihe(vertikal = 16.dp, randRechts = Tv.RAND) {
                items(l.items.size, key = { l.items[it].id }) { i ->
                    val titel = l.items[i]
                    TvCard(client, titel,
                        onFocus = { fokus = titel },
                        onClick = { onOpen(titel, l, i) },
                        ohneNeu = true,
                        // Wer etwas hineingelegt hat, zählt nur, wo mehrere mitschreiben.
                        unterzeile = if (l.gemeinsam || !l.meine) titel.hinzugefuegtVon?.let { tx(R.string.von_x, it) } else null)
                }
            }
        }
        }
    }

    if (umbenennen) {
        TvNameDialog(tx(R.string.liste_umbenennen), l.name, tx(R.string.sichern), onDismiss = { umbenennen = false }) { name ->
            umbenennen = false
            liste = l.copy(name = name)
            scope.launch {
                try {
                    withContext(Dispatchers.IO) { client.updatePlaylist(l.id, name = name) }
                    onGeaendert()
                } catch (e: BobcineException) {
                    hinweis = e.message
                }
            }
        }
    }

    if (loeschen) {
        TvFrage(
            titel = tx(R.string.x_loeschen, l.name),
            text = if (l.geteilt) tx(R.string.die_liste_verschwindet_auch_bei)
                   else tx(R.string.die_filme_selbst_bleiben),
            ja = tx(R.string.loeschen),
            onNein = { loeschen = false },
        ) {
            loeschen = false
            scope.launch {
                try {
                    withContext(Dispatchers.IO) { client.deletePlaylist(l.id) }
                    onGeloescht()
                } catch (e: BobcineException) {
                    hinweis = e.message
                }
            }
        }
    }
}

// ---------------------------------------------------------------- Bausteine

@Composable
internal fun TvLaden(fehler: String?, onNochmal: (() -> Unit)? = null) {
    Mitte {
        if (fehler != null) {
            TvFehler(fehler, onNochmal)
        } else {
            // Kommt der Server wieder, während noch etwas lädt: neu laden.
            TvNeuWennWiederDa(true, onNochmal)
            TvKreis()
        }
    }
}

/** Das Bild eines Titels gross im Hintergrund, abgedunkelt für die Schrift. */
@Composable
internal fun TvHintergrund(client: ApiClient, item: Item?) {
    if (item == null) return
    AsyncImage(
        model = client.wideUrl(item),
        contentDescription = null,
        contentScale = ContentScale.Crop,
        modifier = Modifier.fillMaxSize())
    Box(Modifier.fillMaxSize().background(Brush.horizontalGradient(
        listOf(Color(0xF2050507), Color(0xB3050507), Color(0xE6050507)))))
}

/**
 * Ein Titel als Karte: Poster (sonst ein Standbild), Abzeichen, Balken
 * oder Haken, Name darunter. Fokussiert wird sie grösser und weiss umrandet.
 */
@OptIn(androidx.compose.foundation.ExperimentalFoundationApi::class)
@Composable
internal fun TvCard(
    client: ApiClient,
    item: Item,
    onFocus: () -> Unit,
    onClick: () -> Unit,
    modifier: Modifier = Modifier,
    // null: so breit wie der Platz (eine Zelle im Raster).
    breite: Dp? = Tv.KARTE,
    hervorgehoben: Boolean = false,
    unterzeile: String? = null,
    // Gesetzt: lange OK drücken oder die Menütaste öffnet ein Menü
    // (Fire-TV-Fernbedienungen haben eine, viele andere nicht).
    onMenue: (() -> Unit)? = null,
    // Ohne das rote „Neu" links oben: in allem Persönlichen (Weiterschauen,
    // Merkliste, Favoriten, Gesehen, Listen).
    ohneNeu: Boolean = false,
) {
    var fokussiert by remember { mutableStateOf(false) }
    val skalierung by animateFloatAsState(if (fokussiert) 1.08f else 1f, label = "fokus")
    val klick = if (onMenue == null) Modifier.clickable(role = Role.Button, onClick = onClick)
        else Modifier
            .onKeyEvent { e ->
                if (e.key == Key.Menu && e.type == KeyEventType.KeyUp) { onMenue(); true } else false
            }
            .combinedClickable(role = Role.Button, onLongClick = onMenue,
                               onLongClickLabel = tx(R.string.aus_weiterschauen_entfernen), onClick = onClick)

    Column(
        modifier
            .then(if (breite != null) Modifier.width(breite) else Modifier.fillMaxWidth())
            .scale(skalierung)
            .rueckkehrFokus(item.id)
            .onFocusChanged { if (it.isFocused) { fokussiert = true; onFocus() } else fokussiert = false }
            // Der Name für Bedienungshilfen (und den Simulator-Rundgang) —
            // auch wenn die Karte nur halb im Bild ist und ihre Schrift
            // darunter noch fehlt.
            .semantics { contentDescription = item.kartenTitel }
            .then(klick)
    ) {
        // Beschnitten wie das Bild, der Rahmen zuletzt darüber: Vorher
        // ragte der Balken mit eckigen Enden über die runden Ecken und
        // deckte den Fokusrahmen unten zu.
        Box(Modifier.clip(RoundedCornerShape(10.dp))) {
            Box(
                Modifier
                    .then(if (breite != null) Modifier.width(breite).height(breite * 1.5f)
                          else Modifier.fillMaxWidth().aspectRatio(2f / 3f))
                    .background(Color(0xFF16161B)),
                contentAlignment = Alignment.Center,
            ) {
                // Poster, sonst ein Standbild aus dem Film — der Server
                // sagt, was es gibt.
                val url = client.posterUrl(item)
                if (url == null) {
                    Text(item.title, color = Tv.label3, fontSize = 16.sp,
                         textAlign = TextAlign.Center, modifier = Modifier.padding(12.dp))
                } else {
                    AsyncImage(model = url, contentDescription = null,
                               contentScale = ContentScale.Crop,
                               modifier = Modifier.fillMaxSize())
                }
            }
            // „Neu", „3 neue Folgen", 4K, HDR — wie im Browser.
            TvKartenAbzeichen(item, Modifier.align(Alignment.TopCenter), ohneNeu = ohneNeu)
            // Der Balken: beim Film der Stand, bei der Serie der Anteil der
            // eigenen gesehenen Folgen — der Server rechnet beides in progress.
            if (item.progress > 1 && !item.finished) {
                Box(Modifier.align(Alignment.BottomCenter).fillMaxWidth()
                        .height(4.dp).background(Color(0x73000000))) {
                    Box(Modifier
                        .fillMaxWidth((item.progress / 100).coerceIn(0.0, 1.0).toFloat())
                        .fillMaxHeight().background(Color.White))
                }
            }
            if (item.finished) {
                Box(Modifier.align(Alignment.BottomEnd).padding(8.dp).size(26.dp)
                        .clip(androidx.compose.foundation.shape.CircleShape).background(Color.White),
                    contentAlignment = Alignment.Center) {
                    Text("✓", color = Color.Black, fontSize = 14.sp, fontWeight = FontWeight.Bold)
                }
            }
            when {
                fokussiert -> Box(Modifier.matchParentSize().border(3.dp, Color.White, RoundedCornerShape(10.dp)))
                hervorgehoben -> Box(Modifier.matchParentSize().border(2.dp, Tv.label2, RoundedCornerShape(10.dp)))
            }
        }
        Spacer(Modifier.height(10.dp))
        // Eine Folge steht unter dem Namen ihrer Serie, darunter „S1 F3 · Titel" — wie im Browser.
        Text(item.kartenTitel, fontSize = 16.sp, maxLines = 1, overflow = TextOverflow.Ellipsis,
             fontWeight = if (hervorgehoben) FontWeight.SemiBold else FontWeight.Normal)
        // „4 von 10 Folgen" unter einer angefangenen Serie, sonst Jahr und Wertung.
        val zweite = unterzeile ?: item.folgenUnterzeile ?: item.serienStand ?: listOfNotNull(
            item.jahresText,
            Titelseite.kachelNote(item),
        ).joinToString(" · ")
        if (zweite.isNotEmpty()) {
            Text(zweite, color = Tv.label2, fontSize = 14.sp, maxLines = 1, overflow = TextOverflow.Ellipsis)
        }
    }
}

/**
 * Eine Reihe, die links [links] und rechts [rechts] über ihren Platz
 * hinausreicht — dazu gehört links ein ebenso grösserer Innenabstand. So
 * bleibt die erste Karte dort, wo sie ohne das stünde, aber vergrössert
 * (Fokus) wird sie nicht mehr am Rand der Reihe abgeschnitten; und rechts
 * läuft die Reihe bis an den Bildrand, statt am Seitenrand mitten in einer
 * Karte zu enden.
 */
internal fun Modifier.ueberRand(links: Dp, rechts: Dp = links): Modifier = layout { messbar, grenzen ->
    val l = links.roundToPx()
    val r = rechts.roundToPx()
    if (!grenzen.hasBoundedWidth) {
        val p = messbar.measure(grenzen)
        return@layout layout(p.width, p.height) { p.place(0, 0) }
    }
    val p = messbar.measure(grenzen.copy(minWidth = grenzen.minWidth + l + r, maxWidth = grenzen.maxWidth + l + r))
    layout((p.width - l - r).coerceAtLeast(0), p.height) { p.place(-l, 0) }
}

/**
 * Der Platz einer Reihe von Karten: links und rechts bis an den Bildrand
 * (die erste Karte steht bündig unter der Überschrift, und beim Blättern
 * wird links keine mitten im Bild abgeschnitten) — [randRechts] ist, was
 * der Behälter rechts frei lässt. Dazu gehört [kartenPolster].
 */
internal fun Modifier.kartenReihe(randRechts: Dp = 0.dp): Modifier = ueberRand(Tv.RAND, randRechts)

/** Der Innenabstand zu [kartenReihe]: Erste und letzte Karte halten am Seitenrand, nicht am Bildrand. */
internal fun kartenPolster(vertikal: Dp = 12.dp): PaddingValues =
    PaddingValues(start = Tv.RAND, end = Tv.RAND, top = vertikal, bottom = vertikal)

/**
 * Eine Reihe (Karten, Pillen, Knöpfe), die bis an beide Bildränder läuft. Was im
 * Fokus steht, bleibt dabei immer innerhalb des Seitenrands: Die Regel für die
 * ganze App ([NurWennVerdeckt]) liesse sie am Bildrand stehen, solange sie
 * gerade noch ganz zu sehen ist — dort schneiden alte Fernseher ab.
 */
@OptIn(androidx.compose.foundation.ExperimentalFoundationApi::class)
@Composable
internal fun TvQuerReihe(
    modifier: Modifier = Modifier,
    state: androidx.compose.foundation.lazy.LazyListState = androidx.compose.foundation.lazy.rememberLazyListState(),
    abstand: Dp = Tv.KARTEN_ABSTAND,
    vertikal: Dp = 12.dp,
    // Was der Behälter rechts frei lässt.
    randRechts: Dp = 0.dp,
    ausrichtung: Alignment.Vertical = Alignment.Top,
    inhalt: androidx.compose.foundation.lazy.LazyListScope.() -> Unit,
) {
    val rand = with(androidx.compose.ui.platform.LocalDensity.current) { Tv.RAND.toPx() }
    val regel = remember(rand) { ImSeitenrand(rand) }
    CompositionLocalProvider(androidx.compose.foundation.gestures.LocalBringIntoViewSpec provides regel) {
        LazyRow(state = state, horizontalArrangement = Arrangement.spacedBy(abstand), verticalAlignment = ausrichtung,
                contentPadding = kartenPolster(vertikal), modifier = Modifier.kartenReihe(randRechts).then(modifier),
                content = inhalt)
    }
}

/** Eine Kachel für etwas, das kein einzelner Titel ist: eine Reihe, eine Liste. */
@Composable
internal fun TvKachel(bild: String?, titel: String, zeile: String,
                      // breite null: so breit wie der Platz (eine Zelle im Raster).
                      symbol: String? = null, breite: Dp? = Tv.KARTE, onFocus: () -> Unit = {},
                      onClick: () -> Unit) {
    var fokussiert by remember { mutableStateOf(false) }
    val skalierung by animateFloatAsState(if (fokussiert) 1.08f else 1f, label = "fokus")

    Column(
        Modifier
            .then(if (breite != null) Modifier.width(breite) else Modifier.fillMaxWidth())
            .scale(skalierung)
            .onFocusChanged { fokussiert = it.isFocused; if (it.isFocused) onFocus() }
            .semantics { contentDescription = titel }
            .clickable(role = Role.Button, onClick = onClick)
    ) {
        Box(
            Modifier
                .then(if (breite != null) Modifier.width(breite).height(breite * 1.5f)
                      else Modifier.fillMaxWidth().aspectRatio(2f / 3f))
                .clip(RoundedCornerShape(10.dp))
                .background(Color(0xFF16161B))
                .then(if (fokussiert)
                    Modifier.border(3.dp, Color.White, RoundedCornerShape(10.dp))
                else Modifier),
            contentAlignment = Alignment.Center,
        ) {
            if (symbol != null) {
                // Eine Kachel, die etwas tut statt etwas zu zeigen: „+".
                Text(symbol, color = Color.White, fontSize = 56.sp, fontWeight = FontWeight.Light)
            } else if (bild == null) {
                Text(titel, color = Tv.label3, fontSize = 16.sp,
                     textAlign = TextAlign.Center, modifier = Modifier.padding(12.dp))
            } else {
                AsyncImage(model = bild, contentDescription = null,
                           contentScale = ContentScale.Crop,
                           modifier = Modifier.fillMaxSize())
            }
        }
        Spacer(Modifier.height(10.dp))
        Text(titel, fontSize = 16.sp, maxLines = 1, overflow = TextOverflow.Ellipsis)
        Text(zeile, color = Tv.label2, fontSize = 14.sp, maxLines = 1,
             overflow = TextOverflow.Ellipsis)
    }
}

/**
 * Das Profilbild: Farbe mit Anfangsbuchstabe, eine eingebaute Figur oder
 * das eigene Bild ([bildUrl]).
 */
@Composable
internal fun TvAvatar(initial: String, key: String, size: Dp,
                      bildUrl: String? = null) {
    val figur = Profilbild.figur(key)
    val farben = when (key) {
        "av-b" -> listOf(Color(0xFFE67D54), Color(0xFFC75A4A))
        "av-c" -> listOf(Color(0xFFA885E8), Color(0xFF8261D1))
        "av-d" -> listOf(Color(0xFF9FD4D8), Color(0xFF3F8F99))
        "av-k" -> listOf(Color(0xFF7DC788), Color(0xFF54A66B))
        else -> listOf(Color(0xFF6B9EED), Color(0xFF4278DB))
    }
    Box(
        Modifier.size(size).clip(androidx.compose.foundation.shape.CircleShape)
            .then(if (figur != null) Modifier.background(Color(figur.farbe))
                  else Modifier.background(Brush.linearGradient(farben))),
        contentAlignment = Alignment.Center,
    ) {
        if (figur != null) {
            TvFigur(figur, Modifier.fillMaxSize(0.62f))
        } else {
            Text(initial, fontSize = (size.value * 0.4f).sp,
                 fontWeight = FontWeight.Medium, color = Color.White)
        }
        if (bildUrl != null) {
            AsyncImage(model = bildUrl, contentDescription = null,
                       contentScale = ContentScale.Crop, modifier = Modifier.fillMaxSize())
        }
    }
}

@Composable
internal fun TvFocusable(
    modifier: Modifier = Modifier,
    onClick: () -> Unit,
    content: @Composable () -> Unit,
) {
    var fokussiert by remember { mutableStateOf(false) }
    val skalierung by animateFloatAsState(if (fokussiert) 1.1f else 1f, label = "fokus")
    // Grösser und hell hinterlegt: Die Vergrösserung allein ist bei einem
    // einzelnen Profil kaum zu sehen — es fehlt der Vergleich.
    Box(
        modifier
            .scale(skalierung)
            .onFocusChanged { fokussiert = it.isFocused }
            .clickable(role = Role.Button, onClick = onClick)
            .clip(RoundedCornerShape(22.dp))
            .background(if (fokussiert) Color(0x29FFFFFF) else Color.Transparent)
            .border(3.dp, if (fokussiert) Color.White else Color.Transparent, RoundedCornerShape(22.dp))
            .padding(horizontal = 18.dp, vertical = 14.dp)
    ) { content() }
}

@Composable
internal fun TvButton(
    text: String,
    modifier: Modifier = Modifier,
    gross: Boolean = false,
    // Etwas, das sich nicht rückgängig machen lässt (Konto löschen): rot.
    gefahr: Boolean = false,
    // Startet die Wiedergabe: das Dreieck davor, wie in allen Apps.
    spielen: Boolean = false,
    // Weniger Luft links und rechts: für eine Reihe mit vielen Knöpfen.
    knapp: Boolean = false,
    onClick: () -> Unit,
) {
    var fokussiert by remember { mutableStateOf(false) }
    // Im Fokus hell und eine Spur grösser: Die Farbe allein soll nie sagen
    // müssen, wo man steht.
    val skalierung by animateFloatAsState(if (fokussiert) Tv.FOKUS_KNOPF else 1f, label = "fokus")
    Box(
        modifier
            .scale(skalierung)
            .onFocusChanged { fokussiert = it.isFocused }
            .clickable(role = Role.Button, onClick = onClick)
            .clip(RoundedCornerShape(if (gross) 34.dp else 28.dp))
            .background(when {
                fokussiert && gefahr -> Tv.bad
                fokussiert -> Color.White
                else -> Color(0x22FFFFFF)
            })
            // Mit dem Dreieck davor etwas knapper: Es bringt selbst Luft mit.
            .padding(start = if (gross) (if (spielen) 26.dp else 40.dp) else (if (spielen) 20.dp else if (knapp) 20.dp else 28.dp),
                     end = if (gross) (if (spielen) 32.dp else 40.dp) else (if (spielen) 26.dp else if (knapp) 20.dp else 28.dp),
                     top = if (gross) 16.dp else 12.dp, bottom = if (gross) 16.dp else 12.dp),
        // Mit fester Breite (Ziffernfeld) steht die Schrift in der Mitte.
        contentAlignment = Alignment.Center,
    ) {
        val farbe = when {
            fokussiert && gefahr -> Color.White
            fokussiert -> Color.Black
            gefahr -> Tv.bad
            else -> Color.White
        }
        Row(verticalAlignment = Alignment.CenterVertically) {
            if (spielen) {
                TvZeichenBild(TvZeichen.SPIELEN, farbe, if (gross) 24.dp else 20.dp)
                Spacer(Modifier.width(4.dp))
            }
            Text(text, fontSize = if (gross) 22.sp else 18.sp, fontWeight = FontWeight.SemiBold,
                 color = farbe, maxLines = 1)
        }
    }
}
