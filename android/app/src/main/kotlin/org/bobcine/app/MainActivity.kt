// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package org.bobcine.app

import org.bobcine.texte.Sprachwahl
import android.content.Intent
import android.os.Bundle
import androidx.activity.ComponentActivity
import androidx.activity.compose.BackHandler
import androidx.activity.compose.setContent
import androidx.annotation.StringRes
import androidx.activity.enableEdgeToEdge
import androidx.activity.viewModels
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.combinedClickable
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.selection.selectable
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.LazyRow
import androidx.compose.foundation.lazy.grid.GridCells
import androidx.compose.foundation.lazy.grid.LazyVerticalGrid
import androidx.compose.foundation.lazy.grid.items
import androidx.compose.foundation.lazy.grid.rememberLazyGridState
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.foundation.lazy.items
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.*
import androidx.compose.material.icons.outlined.AddCircleOutline
import androidx.compose.material.icons.outlined.BookmarkBorder
import androidx.compose.material.icons.outlined.Collections
import androidx.compose.material.icons.outlined.FavoriteBorder
import androidx.compose.material.icons.outlined.FileDownload
import androidx.compose.material.icons.outlined.Info
import androidx.compose.material.icons.outlined.Notifications
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.runtime.saveable.listSaver
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import org.bobcine.core.*

class MainActivity : ComponentActivity() {

    /** Dasselbe ViewModel, das die Oberfläche benutzt — auch für onNewIntent. */
    private val model: BobcineViewModel by viewModels {
        BobcineViewModel.Factory((application as BobcineApplication).store)
    }

    // Jede Activity spricht die Sprache, die Sprachwahl festhält.
    override fun attachBaseContext(newBase: android.content.Context) {
        super.attachBaseContext(Sprachwahl.kontext(newBase))
    }

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        // Bobcine ist immer dunkel: helle Symbole in Status- und
        // Navigationsleiste, auch wenn das Telefon hell eingestellt ist —
        // sonst stünden dunkle Symbole auf dunklem Grund.
        enableEdgeToEdge(
            statusBarStyle = androidx.activity.SystemBarStyle.dark(android.graphics.Color.TRANSPARENT),
            navigationBarStyle = androidx.activity.SystemBarStyle.dark(android.graphics.Color.TRANSPARENT))
        // Ohne die Activity: Das ViewModel lebt länger als sie.
        val netze = applicationContext.getSystemService(android.net.ConnectivityManager::class.java)
        model.amMobilnetz = {
            val k = try { netze?.getNetworkCapabilities(netze.activeNetwork) } catch (e: RuntimeException) { null }
            k != null && k.hasTransport(android.net.NetworkCapabilities.TRANSPORT_CELLULAR) &&
                !k.hasTransport(android.net.NetworkCapabilities.TRANSPORT_WIFI) &&
                !k.hasTransport(android.net.NetworkCapabilities.TRANSPORT_VPN)
        }
        // Nur beim ersten Start: nach einer Wiederherstellung ist der Link
        // schon verarbeitet worden.
        if (savedInstanceState == null) {
            inviteCode(intent)?.let { model.pendingInvite = it }
            verbindungslink(intent)?.let { model.verbindungslink = it }
        }

        setContent {
            BobcineTheme {
                val model = model
                // Der Bildlader fragt diesen Client nach einem neuen
                // Medienschlüssel, wenn ein Bild mit 401 zurückkommt.
                SideEffect { (application as BobcineApplication).client = model.client }
                // Die Sprache folgt dem Profil — vor der Anmeldung dem Server.
                val stand by model.stage.collectAsStateWithLifecycle()
                val sprache = remember(stand) { model.sprache }
                val angemeldet = stand is Stage.SignedIn
                LaunchedEffect(sprache, angemeldet) {
                    Sprachwahl.abgleichen(this@MainActivity, sprache, angemeldet) { wunsch ->
                        model.send(onDone = { model.refreshMe() }) {
                            it.updatePrefs(mapOf(Sprachen.PREF to wunsch))
                        }
                    }
                }
                Surface(Modifier.fillMaxSize(), color = Bobcine.background) {
                    Root(model)
                }
                // Konnte die Anmeldung nicht verschlüsselt gespeichert
                // werden, soll man das wissen — statt dass Bobcine still auf
                // Klartext ausweicht.
                val anwendung = application as BobcineApplication
                var speicherHinweis by remember { mutableStateOf(anwendung.speicherHinweis) }
                speicherHinweis?.let { text ->
                    AlertDialog(
                        onDismissRequest = { speicherHinweis = null; anwendung.speicherHinweis = null },
                        title = { Text(tx(R.string.anmeldung_nicht_dauerhaft_gespeichert)) },
                        text = { Text(text) },
                        confirmButton = {
                            TextButton(onClick = { speicherHinweis = null; anwendung.speicherHinweis = null }) {
                                Text(tx(R.string.verstanden))
                            }
                        },
                    )
                }
            }
        }
    }

    // ---------------------------------------------------------- Netzwechsel

    private var netzRueckruf: android.net.ConnectivityManager.NetworkCallback? = null

    /** Das Netz, das zuletzt trug — ein anderes heisst: gewechselt. */
    @Volatile private var letztesNetz: android.net.Network? = null

    // Solange die App sichtbar ist: WLAN ↔ mobil melden. Die erste Meldung
    // nach dem Einschalten nennt nur das Netz, das gerade trägt — ein
    // Wechsel ist es erst, wenn es ein anderes ist als zuletzt (auch eines,
    // das kam, während die App im Hintergrund war).
    override fun onStart() {
        // Lange weg gewesen: Die Verwaltung ist wieder zu. Vor super: Bis
        // Android 9 erfährt die Seite schon darin, dass sie wieder vorn ist.
        if (weggelegt > 0 && android.os.SystemClock.elapsedRealtime() - weggelegt > VERWALTUNG_WEG_MS)
            model.client.verwaltungVergessen()
        weggelegt = 0
        super.onStart()
        val cm = getSystemService(android.net.ConnectivityManager::class.java) ?: return
        val r = object : android.net.ConnectivityManager.NetworkCallback() {
            override fun onAvailable(network: android.net.Network) {
                val vorher = letztesNetz
                letztesNetz = network
                if (vorher != null && vorher != network) model.netzGewechselt() else model.netzDa()
            }
        }
        try {
            // Auf dem Hauptfaden melden: model.netzGewechselt hält seinen
            // laufenden Auftrag in einem Feld, das nur dort angefasst wird.
            cm.registerDefaultNetworkCallback(r, android.os.Handler(android.os.Looper.getMainLooper()))
            netzRueckruf = r
        } catch (e: RuntimeException) {
            // Zu viele Rückrufe oder keine Berechtigung: dann eben ohne.
        }
    }

    /** Seit wann die App im Hintergrund ist; 0 heisst: vorne. */
    private var weggelegt = 0L

    override fun onStop() {
        weggelegt = android.os.SystemClock.elapsedRealtime()
        netzRueckruf?.let { r ->
            try {
                getSystemService(android.net.ConnectivityManager::class.java)?.unregisterNetworkCallback(r)
            } catch (e: RuntimeException) {
                // schon abgemeldet
            }
        }
        netzRueckruf = null
        super.onStop()
    }

    /** Ob gerade ein Film läuft, der beim Verlassen ins Bild-im-Bild darf. */
    var bildImBild: Boolean = false

    /**
     * Tasten für den Player (Tastatur, Gamepad). Hier statt in Compose:
     * solange nichts in Compose den Fokus hat, kämen die Tasten dort nie an.
     */
    var tastenGriff: ((android.view.KeyEvent) -> Boolean)? = null

    // onKeyDown statt dispatchKeyEvent (das ist bei ComponentActivity eine
    // eingeschränkte Schnittstelle): Was keine Ansicht nimmt, landet hier.
    override fun onKeyDown(keyCode: Int, event: android.view.KeyEvent): Boolean =
        tastenGriff?.invoke(event) == true || super.onKeyDown(keyCode, event)

    override fun onUserLeaveHint() {
        super.onUserLeaveHint()
        // Zum Startbildschirm gewechselt, während ein Film läuft: im
        // kleinen Fenster weiter, statt anzuhalten.
        // Ab Android 12 öffnet das System das Fenster selbst (setAutoEnterEnabled).
        if (bildImBild && android.os.Build.VERSION.SDK_INT < android.os.Build.VERSION_CODES.S &&
            packageManager.hasSystemFeature(
                android.content.pm.PackageManager.FEATURE_PICTURE_IN_PICTURE)) {
            try {
                enterPictureInPictureMode(bildImBildParameter())
            } catch (e: IllegalStateException) {
                // Manche Geräte lehnen es trotz Merkmal ab — dann hält der
                // Film eben an, wie beim gewöhnlichen Verlassen.
            }
        }
    }

    override fun onNewIntent(intent: Intent) {
        super.onNewIntent(intent)
        setIntent(intent)
        // Ein Einladungslink, während Bobcine schon läuft: früher kam der nie an.
        inviteCode(intent)?.let { model.pendingInvite = it }
        verbindungslink(intent)?.let { model.verbindungslink = it }
    }

    /** `bobcine://verbinden?adresse=…&zertifikat=…&kennung=…&einladung=…` — nur, was streng passt. */
    private fun verbindungslink(intent: Intent?): Verbindungslink? = Verbindungslink.ausLink(intent?.dataString)

    /**
     * `bobcine://einladung/ABC` oder ein Link mit `?einladung=ABC`. Die alten
     * Schemata `bobine://` und `lumen://` (vor den Umbenennungen) gelten weiter.
     */
    private fun inviteCode(intent: Intent?): String? {
        val data = intent?.data ?: return null
        // Mit der Adresse des Servers dabei: erst verbinden (verbindungslink).
        if (data.host == "verbinden") return null
        // Nur, was wie ein Code aussieht (Einladung.codeAusLink) — ein Link
        // kann von jeder App kommen.
        val roh = if ((data.scheme == "bobcine" || data.scheme in ALTE_SCHEMATA) && data.host == "einladung")
            data.lastPathSegment
        else runCatching { data.getQueryParameter("einladung") }.getOrNull()
        return Einladung.codeAusLink(roh)
    }
}

/** So lange darf die App weg sein, ohne dass die Verwaltung wieder zugeht. */
private const val VERWALTUNG_WEG_MS = 2 * 60_000L

/** Einladungslinks aus der Zeit vor der Umbenennung in Bobcine (Bobine, davor Lumen). */
private val ALTE_SCHEMATA = setOf("bo" + "bine", "lu" + "men")

@Composable
private fun Root(model: BobcineViewModel) {
    val stage by model.stage.collectAsStateWithLifecycle()
    // Eine Einladung: aus einem Link (bobcine://einladung/…) oder von Hand
    // eingetippt. Null heisst: keine offen. Ein leerer Code heisst: das
    // Formular ist offen, der Code fehlt noch.
    // Übersteht, dass die App sich neu aufbaut: Nach dem ersten Verbinden
    // wechselt sie in die Sprache des Servers, und das Formular war sonst weg.
    var einladung by rememberSaveable { mutableStateOf<String?>(null) }
    // Mit einem Code von einem anderen Gerät anmelden — aus der Profilwahl.
    var mitCode by remember { mutableStateOf(false) }
    val wartendeEinladung = model.pendingInvite
    LaunchedEffect(stage, wartendeEinladung) {
        // Eingelöst: das Formular ist erledigt — auch nach einem späteren
        // Abmelden soll es nicht wieder aufgehen.
        if (stage is Stage.SignedIn) { einladung = null; mitCode = false }
        // Angemeldet bleibt der Code liegen, bis die Frage unten beantwortet ist.
        if (wartendeEinladung != null && stage !is Stage.StartingUp && stage !is Stage.SignedIn) {
            einladung = wartendeEinladung
            model.pendingInvite = null
        }
    }
    // Ein Einladungslink, während jemand angemeldet ist: Eine Einladung legt
    // ein neues Profil an — das geht nur von der Profilwahl aus.
    if (wartendeEinladung != null && stage is Stage.SignedIn) {
        AlertDialog(
            onDismissRequest = { model.pendingInvite = null },
            title = { Text(tx(R.string.einladung_erhalten)) },
            text = { Text(tx(R.string.mit_einer_einladung_legst_du)) },
            confirmButton = {
                TextButton(onClick = { model.signOut() }) { Text(tx(R.string.abmelden_und_einloesen)) }
            },
            dismissButton = {
                TextButton(onClick = { model.pendingInvite = null }) { Text(tx(R.string.abbrechen)) }
            },
        )
    }
    // „Neues Gerät": Ein Link kann von überall kommen — gefragt wird immer.
    model.verbindungslink?.takeIf { stage !is Stage.StartingUp }?.let { link ->
        val bekannt = link.kennung.isNotEmpty() && model.server.any { it.kennung == link.kennung }
        val bisher = model.aktiverServer?.name?.takeIf { stage is Stage.SignedIn && !bekannt }
        AlertDialog(
            onDismissRequest = { model.verbindungslink = null },
            title = { Text(tx(R.string.mit_server_verbinden)) },
            text = {
                Text(tx(when {
                    link.einladung != null -> R.string.link_einladung_von_besitzer
                    bekannt -> R.string.server_schon_bekannt
                    else -> R.string.link_nur_von_besitzer
                }, link.name) + (bisher?.let { "\n\n" + tx(R.string.bisheriger_server_bleibt, it) } ?: ""),
                     Modifier.verticalScroll(rememberScrollState()))
            },
            confirmButton = {
                TextButton(onClick = { model.verbindungslink = null; model.linkOeffnen(link) }) { Text(tx(R.string.verbinden)) }
            },
            dismissButton = {
                TextButton(onClick = { model.verbindungslink = null }) { Text(tx(R.string.abbrechen)) }
            },
        )
    }
    model.linkVerbindet?.let { name ->
        AlertDialog(
            onDismissRequest = {},
            icon = { CircularProgressIndicator(color = Bobcine.label2) },
            title = { Text(tx(R.string.link_verbindet, name)) },
            text = { Text(tx(R.string.link_dauert)) },
            confirmButton = {},
        )
    }
    if (model.schonAngemeldet) AlertDialog(
        onDismissRequest = { model.schonAngemeldet = false },
        title = { Text(tx(R.string.link_schon_angemeldet_titel)) },
        text = { Text(tx(R.string.link_schon_angemeldet)) },
        confirmButton = { TextButton(onClick = { model.schonAngemeldet = false }) { Text(tx(R.string.verstanden)) } },
    )
    // Vor der Anmeldung: weg von Statusleiste, Navigation und Tastatur —
    // sonst verdeckte die Tastatur beim ersten Start „Verbinden". Nach der
    // Anmeldung kümmern sich Gerüst und Seiten selbst darum.
    val rand = if (stage is Stage.SignedIn) Modifier
               else Modifier.fillMaxSize().windowInsetsPadding(WindowInsets.safeDrawing.fest())
    // Ohne Server: die Downloads des zuletzt angemeldeten Profils — dafür
    // hat man sie. Die Liste der Server bietet sie an, sobald keiner antwortet.
    var ohneNetz by rememberSaveable { mutableStateOf(false) }
    LaunchedEffect(stage) { if (stage is Stage.SignedIn) ohneNetz = false }
    val offlineTitel = model.offline
    if (stage !is Stage.SignedIn && offlineTitel != null) {
        key(offlineTitel.itemId) { OfflineSpieler(model, offlineTitel) { model.offline = null } }
        return
    }
    // Dauert der Start zu lang, steht statt des Ladekreises die Seite ohne
    // Server da — gesucht wird dahinter weiter.
    var lange by remember { mutableStateOf(false) }
    LaunchedEffect(stage is Stage.StartingUp) {
        lange = false
        if (stage is Stage.StartingUp) { delay(GEDULD_MS); lange = true }
    }
    // „Anderer Server": die Liste statt der Seite des einen, der fehlt.
    var liste by remember { mutableStateOf(false) }
    LaunchedEffect(stage is Stage.ChoosingServer) { if (stage !is Stage.ChoosingServer) liste = false }
    val offlineKonto = if (ohneNetz && (stage !is Stage.StartingUp || lange)) model.offlineKonto else null
    if (offlineKonto != null) {
        BackHandler { ohneNetz = false }
        Rand {
            DownloadsScreen(model, onBack = { ohneNetz = false }, onPlay = { model.offline = it }, konto = offlineKonto)
        }
        return
    }
    Box(rand) {
    val offeneEinladung = einladung
    if (offeneEinladung != null && (stage is Stage.ChoosingProfile || stage is Stage.Unlocking)) {
        BackHandler { einladung = null; model.fehlerWeg() }
        EinladungScreen(model, offeneEinladung) { einladung = null; model.fehlerWeg() }
        return
    }
    if (mitCode && stage is Stage.ChoosingProfile) {
        CodeAnmeldenScreen(model) { mitCode = false }
        return
    }
    when (val s = stage) {
        is Stage.StartingUp -> if (lange && model.aktiverServer != null) {
            UnerreichbarSeite(model, emptyList(), null, onDownloads = { ohneNetz = true }, onServer = null)
        } else Box(Modifier.fillMaxSize(), Alignment.Center) {
            CircularProgressIndicator(color = Bobcine.label2)
        }
        is Stage.NeedsServer -> ServerScreen(model, s.message)
        is Stage.ChoosingServer -> if (s.unerreichbar != null && !liste) {
            // Der Satz des Servers oder des Beweises nur, wenn er mehr sagt als der Titel.
            UnerreichbarSeite(model, s.versucht, s.message?.takeIf { it != Texte.t(Tx.SERVER_NICHT_ERREICHBAR) },
                              onDownloads = { ohneNetz = true }, onServer = { liste = true })
        } else ServerListeScreen(model, s) { ohneNetz = true }
        is Stage.NeedsSetup -> FirstRunScreen(model)
        // Von unterwegs gibt der Server keine Profilauswahl heraus — dann
        // Name und PIN, mit dem Code als zweitem Weg.
        is Stage.ChoosingProfile -> if (s.unterwegs) {
            UnterwegsScreen(model, onMitCode = { mitCode = true }) { einladung = "" }
        } else {
            ProfilesScreen(model, s.profiles, onMitCode = { mitCode = true }) { einladung = "" }
        }
        is Stage.Unlocking -> UnlockScreen(model, s.profile)
        // Je Profil für sich: Was nach dem Beenden im Hintergrund wiederkommt
        // (offene Seite, Suche), gehört dem Profil, das es offen hatte.
        is Stage.SignedIn -> key(s.me.account.id) {
            VerbindungHalten(model)
            LibraryScaffold(model)
        }
    }
    }
}

// ---------------------------------------------------------------- Einrichten

@Composable
private fun ServerScreen(model: BobcineViewModel, message: String?) {
    var address by remember { mutableStateOf("") }
    var fingerabdruck by remember { mutableStateOf("") }
    var vonAussen by remember { mutableStateOf(false) }
    val busy by model.busy.collectAsStateWithLifecycle()
    fun verbinden() {
        val link = Verbindungslink.ausText(address)
        if (link != null) model.verbindungslink = link
        else model.useServer(address, Pinnen.saubern(fingerabdruck))
    }

    MittigeSeite {
        Text("Bobcine", fontSize = 34.sp, fontWeight = FontWeight.Bold)
        Spacer(Modifier.height(10.dp))
        // Wer eingeladen wurde, hat nur eine Nachricht — und die zuerst.
        Text(
            tx(R.string.einladung_einfuegen_hinweis),
            color = Bobcine.label2,
            textAlign = androidx.compose.ui.text.style.TextAlign.Center,
        )
        Spacer(Modifier.height(16.dp))
        EinladungEinfuegen(model, !busy)
        Spacer(Modifier.height(28.dp))
        Text(
            tx(R.string.oder_adresse_eingeben),
            color = Bobcine.label2,
            textAlign = androidx.compose.ui.text.style.TextAlign.Center,
        )
        Spacer(Modifier.height(14.dp))
        // Landet die Nachricht hier, ist sie auch recht. Erst bei einem ganzen
        // Stück Text: Wer tippt, soll nicht mitten im Wort gefragt werden.
        Field(tx(R.string.adresse), address, {
                  val link = if (it.length - address.length > 10) Verbindungslink.ausText(it) else null
                  if (link != null) { address = ""; model.verbindungslink = link } else address = it
              }, hint = "bobcine.local:8097", adresse = true,
              onFertig = { if (address.isNotBlank() && !busy) verbinden() })
        // http nach draussen: nur ein Hinweis, verbinden geht trotzdem.
        if (Adresswarnung.unverschluesseltAusserhalb(address)) {
            Text(tx(R.string.http_ausserhalb_heimnetz),
                 color = Bobcine.warn, fontSize = 13.sp,
                 textAlign = androidx.compose.ui.text.style.TextAlign.Center,
                 modifier = Modifier.padding(top = 8.dp))
        }

        // Von unterwegs läuft die Verbindung verschlüsselt, und ein
        // Heimserver stellt sein Zertifikat meist selbst aus. Dann braucht
        // die App einmal dessen Fingerabdruck — der steht in der Verwaltung
        // unter „Von aussen erreichbar". Im Heimnetz braucht ihn niemand,
        // darum ist das hier zugeklappt.
        Spacer(Modifier.height(12.dp))
        TextButton(onClick = { vonAussen = !vonAussen }) {
            Text(if (vonAussen) tx(R.string.von_unterwegs_verbinden_2) else tx(R.string.von_unterwegs_verbinden),
                 color = Bobcine.label2, fontSize = 14.sp)
        }
        if (vonAussen) {
            Text(
                tx(R.string.trag_die_adresse_deines_vermittlers),
                color = Bobcine.label3, fontSize = 13.sp,
                textAlign = androidx.compose.ui.text.style.TextAlign.Center,
                modifier = Modifier.padding(bottom = 10.dp))
            Field(tx(R.string.fingerabdruck), fingerabdruck, { fingerabdruck = it }, adresse = true,
                  hint = tx(R.string.t_64_zeichen_aus_09_und))
            if (fingerabdruck.isNotBlank() && Pinnen.saubern(fingerabdruck) == null) {
                Text(tx(R.string.das_sind_nicht_64_zeichen),
                     color = Bobcine.bad, fontSize = 13.sp,
                     modifier = Modifier.padding(top = 6.dp))
            }
        }

        if (message != null) {
            Spacer(Modifier.height(10.dp))
            Text(message, color = Bobcine.bad, fontSize = 14.sp)
        }
        Spacer(Modifier.height(22.dp))
        if (busy) CircularProgressIndicator(color = Bobcine.label2)
        else PrimaryButton(tx(R.string.verbinden), address.isNotBlank()) { verbinden() }
        // Wer schon Server gespeichert hat, kommt hier zurück zur Liste.
        if (model.server.isNotEmpty()) {
            BackHandler(enabled = !busy) { model.serverWahl() }
            Spacer(Modifier.height(12.dp))
            TextButton(onClick = { model.serverWahl() }, enabled = !busy) {
                Text(tx(R.string.zurueck_zu_den_servern), color = Bobcine.label2)
            }
        }
    }
}

/**
 * „Einladung einfügen": nimmt, was in der Zwischenablage liegt — die ganze
 * Nachricht oder nur den Link. Liegt dort nichts Brauchbares, geht ein Feld
 * zum Einsetzen auf und sagt, was fehlt. Verbunden wird erst nach der Rückfrage.
 */
@Composable
private fun EinladungEinfuegen(model: BobcineViewModel, aktiv: Boolean) {
    val context = androidx.compose.ui.platform.LocalContext.current
    var text by remember { mutableStateOf<String?>(null) }
    var gescheitert by remember { mutableStateOf(false) }
    PrimaryButton(tx(R.string.einladung_einfuegen), aktiv) {
        val ablage = try {
            context.getSystemService(android.content.ClipboardManager::class.java)?.primaryClip
                ?.takeIf { it.itemCount > 0 }?.getItemAt(0)?.coerceToText(context)?.toString().orEmpty()
        } catch (e: RuntimeException) {
            "" // ein fremder Anbieter verweigert den Inhalt
        }
        val link = Verbindungslink.ausText(ablage)
        if (link != null) model.verbindungslink = link
        // Nur zeigen, was nach einer Einladung aussieht — in der Ablage liegt
        // sonst womöglich ein Passwort.
        else { text = if (Verbindungslink.angefangen(ablage)) ablage else ""; gescheitert = text != "" }
    }
    text?.let { t ->
        val zu = { text = null; gescheitert = false }
        AlertDialog(
            onDismissRequest = zu,
            title = { Text(tx(R.string.einladung_einfuegen)) },
            text = {
                Column(Modifier.verticalScroll(rememberScrollState())) {
                    OutlinedTextField(
                        value = t, onValueChange = { text = it; gescheitert = false },
                        label = { Text(tx(R.string.nachricht_hier_einsetzen)) },
                        minLines = 4, maxLines = 8, modifier = Modifier.fillMaxWidth(),
                        keyboardOptions = androidx.compose.foundation.text.KeyboardOptions(autoCorrectEnabled = false))
                    if (gescheitert) Text(
                        tx(if (Verbindungslink.angefangen(t)) R.string.link_nicht_ganz else R.string.darin_keine_einladung),
                        color = Bobcine.bad, fontSize = 14.sp, modifier = Modifier.padding(top = 10.dp))
                }
            },
            confirmButton = {
                TextButton(enabled = t.isNotBlank(), onClick = {
                    val link = Verbindungslink.ausText(t)
                    if (link != null) { zu(); model.verbindungslink = link } else gescheitert = true
                }) { Text(tx(R.string.weiter_zur_verbindung)) }
            },
            dismissButton = { TextButton(onClick = zu) { Text(tx(R.string.abbrechen)) } },
        )
    }
}

@Composable
private fun FirstRunScreen(model: BobcineViewModel) {
    var name by remember { mutableStateOf("") }
    var password by remember { mutableStateOf("") }
    val error by model.error.collectAsStateWithLifecycle()
    val busy by model.busy.collectAsStateWithLifecycle()

    MittigeSeite {
        Text(tx(R.string.willkommen_bei_bobcine), fontSize = 28.sp, fontWeight = FontWeight.Bold)
        Spacer(Modifier.height(10.dp))
        Text(
            tx(R.string.du_richtest_diesen_server_ein),
            color = Bobcine.label2,
            textAlign = androidx.compose.ui.text.style.TextAlign.Center,
        )
        Spacer(Modifier.height(24.dp))
        Field(tx(R.string.dein_name), name, { name = it })
        Spacer(Modifier.height(14.dp))
        Field(tx(R.string.passwort), password, { password = it }, secret = true,
              hint = tx(R.string.mindestens_acht_zeichen_damit_meldest),
              onFertig = { if (name.isNotBlank() && password.length >= 8 && !busy) model.setUpOwner(name, password) })
        if (error != null) {
            Spacer(Modifier.height(10.dp))
            Text(error!!, color = Bobcine.bad, fontSize = 14.sp)
        }
        Spacer(Modifier.height(22.dp))
        if (busy) CircularProgressIndicator(color = Bobcine.label2)
        else PrimaryButton(tx(R.string.server_einrichten),
            name.isNotBlank() && password.length >= 8) { model.setUpOwner(name, password) }
        Spacer(Modifier.height(12.dp))
        TextButton(onClick = { model.serverWahl() }, enabled = !busy) {
            Text(tx(R.string.anderer_server), color = Bobcine.label2)
        }
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun ProfilesScreen(model: BobcineViewModel, profiles: List<ProfileCard>,
                           onMitCode: () -> Unit,
                           onEinladung: () -> Unit) {
    MittigeSeite {
        Text(tx(R.string.wer_schaut), fontSize = 28.sp, fontWeight = FontWeight.Bold)
        Spacer(Modifier.height(32.dp))
        // Mittig umbrechend: Im Raster (Adaptive, auch FixedSize) stand ein
        // einzelnes Profil links unter der mittigen Überschrift. Ein
        // Haushalt hat eine Handvoll Profile — dafür braucht es kein Lazy.
        FlowRow(
            horizontalArrangement = Arrangement.spacedBy(20.dp, Alignment.CenterHorizontally),
            verticalArrangement = Arrangement.spacedBy(24.dp),
            modifier = Modifier.fillMaxWidth(),
        ) {
            profiles.forEach { profile ->
                Column(
                    Modifier.width(120.dp).clickableRow { model.chooseProfile(profile) },
                    horizontalAlignment = Alignment.CenterHorizontally,
                ) {
                    Avatar(profile.initial, profile.avatar, 88.dp,
                           model.profilbildUrl(profile.id, profile.avatar))
                    Spacer(Modifier.height(10.dp))
                    Row(verticalAlignment = Alignment.CenterVertically) {
                        Text(profile.name, maxLines = 1, overflow = TextOverflow.Ellipsis,
                             modifier = Modifier.weight(1f, fill = false))
                        if (profile.needsCode) {
                            Spacer(Modifier.width(4.dp))
                            Icon(Icons.Filled.Lock, null,
                                 tint = Bobcine.label3, modifier = Modifier.size(12.dp))
                        }
                    }
                }
            }
        }
        Spacer(Modifier.height(24.dp))
        // Wer einen Code bekommen hat, legt sich hier sein Profil an —
        // einfacher als einen Link aufs Telefon zu bringen.
        TextButton(onClick = onEinladung) {
            Text(tx(R.string.ich_habe_eine_einladung), color = Bobcine.label2)
        }
        // Ohne Passwort: ein anderes, schon angemeldetes Gerät gibt frei.
        TextButton(onClick = onMitCode) {
            Text(tx(R.string.mit_code_von_einem_anderen), color = Bobcine.label2)
        }
        TextButton(onClick = { model.serverWahl() }) {
            Text(model.aktiverServer?.let { tx(R.string.server_wechseln_x, it.name) } ?: tx(R.string.server_wechseln),
                 color = Bobcine.label3, fontSize = 14.sp)
        }
    }
}

/**
 * Von unterwegs anmelden. Der Server zeigt von aussen keine Profilauswahl —
 * sie verriete, wer im Haushalt wohnt, oft auch die Namen der Kinder. Also
 * tippt man den Namen seines Profils ein, dazu PIN oder Passwort. Ein
 * Profil ohne beides lässt sich von unterwegs nicht öffnen; dafür gibt es
 * den Code von einem Gerät, das schon angemeldet ist.
 */
@Composable
private fun UnterwegsScreen(model: BobcineViewModel,
                            onMitCode: () -> Unit,
                            onEinladung: () -> Unit) {
    var name by remember { mutableStateOf("") }
    var geheim by remember { mutableStateOf("") }
    val error by model.error.collectAsStateWithLifecycle()
    val busy by model.busy.collectAsStateWithLifecycle()
    // Nach einem Zurücksetzen: der eigene Schutz, zweimal. Jeder Schritt
    // beginnt mit einem leeren Feld.
    val schutz by model.neuerSchutz.collectAsStateWithLifecycle()
    LaunchedEffect(schutz) { if (schutz != null) geheim = "" }

    MittigeSeite {
        Text(tx(R.string.von_unterwegs_anmelden), fontSize = 28.sp, fontWeight = FontWeight.Bold,
             textAlign = androidx.compose.ui.text.style.TextAlign.Center)
        Spacer(Modifier.height(10.dp))
        Text(
            tx(R.string.von_ausserhalb_deines_heimnetzes_zeigt),
            color = Bobcine.label2,
            textAlign = androidx.compose.ui.text.style.TextAlign.Center,
        )
        Spacer(Modifier.height(24.dp))
        Column(Modifier.widthIn(max = 420.dp), verticalArrangement = Arrangement.spacedBy(14.dp)) {
            Field(tx(R.string.profilname), name, { name = it })
            schutz?.let { Text(it.titel, fontSize = 17.sp, fontWeight = FontWeight.SemiBold) }
            Field(when (schutz?.art) {
                      null -> tx(R.string.pin_oder_passwort)
                      "password" -> tx(R.string.passwort)
                      else -> tx(R.string.pin)
                  }, geheim, { geheim = it }, secret = true,
                  onFertig = { if (name.isNotBlank() && geheim.isNotEmpty() && !busy) model.unlockByName(name, geheim) })
        }
        // Die Meldung des Servers, wie sie kommt — auch die nach zu vielen
        // Versuchen, mit der Wartezeit darin.
        if (error != null) {
            Spacer(Modifier.height(10.dp))
            Text(error!!, color = Bobcine.bad, fontSize = 14.sp,
                 textAlign = androidx.compose.ui.text.style.TextAlign.Center)
        }
        Spacer(Modifier.height(22.dp))
        if (busy) CircularProgressIndicator(color = Bobcine.label2)
        else PrimaryButton(tx(R.string.anmelden), name.isNotBlank() && geheim.isNotEmpty()) {
            model.unlockByName(name, geheim)
        }
        Spacer(Modifier.height(16.dp))
        // Ohne Passwort, oder für ein Profil ohne PIN: ein anderes,
        // schon angemeldetes Gerät gibt frei.
        TextButton(onClick = { model.fehlerWeg(); onMitCode() }) {
            Text(tx(R.string.mit_code_von_einem_anderen), color = Bobcine.label2)
        }
        TextButton(onClick = { model.fehlerWeg(); onEinladung() }) {
            Text(tx(R.string.ich_habe_eine_einladung), color = Bobcine.label2)
        }
        TextButton(onClick = { model.serverWahl() }) {
            Text(model.aktiverServer?.let { tx(R.string.server_wechseln_x, it.name) } ?: tx(R.string.server_wechseln),
                 color = Bobcine.label3, fontSize = 14.sp)
        }
    }
}

/**
 * Eine Einladung einlösen: Code, Name und wie man sich anmeldet — mit
 * Passwort, PIN oder ohne. Dieselben Regeln wie im Browser; was offensichtlich
 * nicht passt, meldet die App, bevor der Code beim Server verbraucht wird.
 */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
private fun EinladungScreen(model: BobcineViewModel, vorgabe: String, onBack: () -> Unit) {
    var code by rememberSaveable { mutableStateOf(vorgabe) }
    var name by rememberSaveable { mutableStateOf("") }
    // Von unterwegs öffnet der Server kein Profil ohne PIN oder Passwort —
    // das sagt schon das Formular, nicht erst die Absage danach.
    val stand by model.stage.collectAsStateWithLifecycle()
    val unterwegs = (stand as? Stage.ChoosingProfile)?.unterwegs == true
    var art by remember { mutableStateOf(if (unterwegs) "pin" else "password") }
    var geheim by remember { mutableStateOf("") }
    val error by model.error.collectAsStateWithLifecycle()
    val busy by model.busy.collectAsStateWithLifecycle()

    // Geht es nicht, steht der Grund unter den Feldern — dort lag sonst die
    // Tastatur darüber, und es sah aus, als geschähe nichts.
    val fokus = androidx.compose.ui.platform.LocalFocusManager.current
    LaunchedEffect(error) { if (error != null) fokus.clearFocus() }

    MittigeSeite {
        Text(tx(R.string.du_bist_eingeladen), fontSize = 28.sp, fontWeight = FontWeight.Bold)
        Spacer(Modifier.height(10.dp))
        Text(
            tx(R.string.leg_dir_ein_profil_an),
            color = Bobcine.label2,
            textAlign = androidx.compose.ui.text.style.TextAlign.Center,
        )
        Spacer(Modifier.height(24.dp))
        Column(Modifier.widthIn(max = 420.dp), verticalArrangement = Arrangement.spacedBy(14.dp)) {
            // Setzt jemand hier die ganze Nachricht ein, bleibt der Code daraus.
            Field(tx(R.string.einladungscode), code, { code = Verbindungslink.ausText(it)?.einladung ?: it }, adresse = true)
            Field(tx(R.string.dein_name), name, { name = it })
            Text(tx(R.string.anmelden_mit), color = Bobcine.label2, fontSize = 13.sp)
            Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                Einladung.ARTEN.filter { !unterwegs || it.first != "none" }.forEach { (wert, text) ->
                    FilterChip(
                        selected = art == wert,
                        onClick = { art = wert; geheim = "" },
                        label = { Text(text) },
                        colors = FilterChipDefaults.filterChipColors(
                            labelColor = Bobcine.label2,
                            selectedContainerColor = Bobcine.fill,
                            selectedLabelColor = Bobcine.label,
                        ),
                    )
                }
            }
            if (art == "none") {
                Text(Einladung.hinweis(art), color = Bobcine.label3, fontSize = 13.sp)
            } else {
                Field(if (art == "pin") tx(R.string.pin) else tx(R.string.passwort), geheim, { geheim = it },
                      secret = true, pin = art == "pin", hint = Einladung.hinweis(art),
                      onFertig = { if (code.isNotBlank() && name.isNotBlank() && !busy) model.redeemInvite(code, name, art, geheim) })
                if (unterwegs) Text(tx(R.string.unterwegs_pin_pflicht), color = Bobcine.label3, fontSize = 13.sp)
            }
        }
        if (error != null) {
            Spacer(Modifier.height(10.dp))
            Text(error!!, color = Bobcine.bad, fontSize = 14.sp)
        }
        Spacer(Modifier.height(22.dp))
        if (busy) CircularProgressIndicator(color = Bobcine.label2)
        else PrimaryButton(tx(R.string.profil_anlegen), code.isNotBlank() && name.isNotBlank()) {
            model.redeemInvite(code, name, art, geheim)
        }
        Spacer(Modifier.height(12.dp))
        TextButton(onClick = onBack) { Text(tx(R.string.zur_uebersicht), color = Bobcine.label2) }
    }
}

@Composable
private fun UnlockScreen(model: BobcineViewModel, profile: ProfileCard) {
    var secret by remember { mutableStateOf("") }
    val error by model.error.collectAsStateWithLifecycle()
    val busy by model.busy.collectAsStateWithLifecycle()
    // Nach einem Zurücksetzen: „Neue PIN festlegen", dann „Noch einmal" —
    // jeder Schritt mit leerem Feld.
    val schutz by model.neuerSchutz.collectAsStateWithLifecycle()
    LaunchedEffect(schutz) { if (schutz != null) secret = "" }
    val art = schutz?.art ?: profile.lockKind

    MittigeSeite {
        Avatar(profile.initial, profile.avatar, 84.dp, model.profilbildUrl(profile.id, profile.avatar))
        Spacer(Modifier.height(14.dp))
        Text(profile.name, fontSize = 20.sp, fontWeight = FontWeight.SemiBold)
        Spacer(Modifier.height(20.dp))
        schutz?.let {
            Text(it.titel, fontSize = 17.sp, fontWeight = FontWeight.SemiBold)
            Spacer(Modifier.height(10.dp))
        }
        Field(if (art == "pin") tx(R.string.pin) else tx(R.string.passwort),
              secret, { secret = it }, secret = true,
              modifier = Modifier.widthIn(max = 280.dp),
              onFertig = { if (secret.isNotEmpty() && !busy) model.unlock(profile, secret) })
        if (error != null) {
            Spacer(Modifier.height(10.dp))
            Text(error!!, color = Bobcine.bad, fontSize = 14.sp)
        }
        Spacer(Modifier.height(20.dp))
        if (busy) CircularProgressIndicator(color = Bobcine.label2)
        else PrimaryButton(tx(R.string.weiter), secret.isNotEmpty()) { model.unlock(profile, secret) }
        Spacer(Modifier.height(12.dp))
        TextButton(onClick = { model.signOut() }) {
            Text(tx(R.string.anderes_profil), color = Bobcine.label2)
        }
    }
}

// ---------------------------------------------------------------- Mediathek

private enum class Tab(@StringRes private val titelId: Int, val icon: androidx.compose.ui.graphics.vector.ImageVector) {
    Home(R.string.startseite, Icons.Filled.Home),
    Movies(R.string.filme, Icons.Filled.Movie),
    Series(R.string.serien, Icons.Filled.Tv),
    Search(R.string.suche, Icons.Filled.Search),
    // Merkliste, Favoriten, Downloads, Wünsche und Einstellungen — dieselben
    // fünf Reiter wie auf dem iPhone.
    Profile(R.string.ich, Icons.Filled.Person);

    /** Der Name in der Sprache, die gerade gilt — ein Enum entsteht nur einmal. */
    val title: String get() = tx(titelId)
}

/**
 * Was über den Reitern offen ist. Ein Stapel statt einer einzelnen
 * Titelseite: aus einer Reihe geht es zu einem Film, von dort zum nächsten
 * Film der Reihe — und „Zurück" soll jeden Schritt einzeln zurückgehen.
 */
private sealed interface Ziel {
    /** [staffel]/[folge]: eine Serie, geöffnet von einer ihrer Folgen aus —
     *  dann steht deren Staffel offen und die Folge im Bild. */
    data class Titel(val id: String, val staffel: String? = null, val folge: String? = null) : Ziel
    data class ReiheOffen(val id: String) : Ziel
    /** Eine eigene Sammlung, von der Verwaltung zusammengestellt. */
    data class SammlungOffen(val id: String) : Ziel
    data class ListeOffen(val id: String) : Ziel
    /** Was hinter der Suche liegt: alles mit einer Person, ein Genre. */
    data class Person(val name: String) : Ziel
    data class Genre(val name: String) : Ziel
    /** Die eigenen Neuigkeiten: neue Folgen, neue Filme in Reihen. */
    data object Neuigkeiten : Ziel
    /** Die Wünsche: was ich mir gewünscht habe, und wie es steht. */
    data object Wuensche : Ziel
    /** Einen Fernseher mit dem Code anmelden, der dort steht. */
    data object FernseherAnmelden : Ziel
    /** PIN oder Passwort des eigenen Profils ändern. */
    data object Sperre : Ziel
    /** Was auf diesem Gerät heruntergeladen ist. */
    data object Downloads : Ziel
    /** Einstellungen › Über › Lizenzen der Drittsoftware. */
    data object Drittsoftware : Ziel
    /** Unter „Ich": die ganzen Listen hinter den Reihen dort. */
    data class MeineTitel(val art: MeineListe) : Ziel
    data object Filmreihen : Ziel
    data object Listen : Ziel
    data object Einstellungen : Ziel
    /** Die kleine Verwaltung — nur am Telefon, nur für Verwalter. */
    data object Verwaltung : Ziel
}

/**
 * Der Stapel als Text — damit er auch übersteht, dass Android die App im
 * Hintergrund beendet und später wiederherstellt. Ein Ziel ist eine Zeile
 * „art:wert"; was sich nicht lesen lässt, fällt weg.
 */
private val ZielStapelSaver = listSaver<List<Ziel>, String>(
    save = { stapel ->
        stapel.map {
            when (it) {
                is Ziel.Titel -> "titel:" + listOf(it.id, it.staffel ?: "", it.folge ?: "").joinToString("\t")
                is Ziel.ReiheOffen -> "reihe:" + it.id
                is Ziel.SammlungOffen -> "sammlung:" + it.id
                is Ziel.ListeOffen -> "liste:" + it.id
                is Ziel.Person -> "person:" + it.name
                is Ziel.Genre -> "genre:" + it.name
                Ziel.Neuigkeiten -> "neuigkeiten:"
                Ziel.Wuensche -> "wuensche:"
                Ziel.FernseherAnmelden -> "fernseher:"
                Ziel.Sperre -> "sperre:"
                Ziel.Downloads -> "downloads:"
                Ziel.Drittsoftware -> "drittsoftware:"
                is Ziel.MeineTitel -> "meine:" + it.art.name
                Ziel.Filmreihen -> "filmreihen:"
                Ziel.Listen -> "listen:"
                Ziel.Einstellungen -> "einstellungen:"
                Ziel.Verwaltung -> "verwaltung:"
            }
        }
    },
    restore = { texte ->
        texte.mapNotNull { t ->
            val wert = t.substringAfter(':')
            when (t.substringBefore(':')) {
                "titel" -> wert.split('\t').let { t ->
                    Ziel.Titel(t[0], t.getOrNull(1)?.ifEmpty { null }, t.getOrNull(2)?.ifEmpty { null })
                }
                "reihe" -> Ziel.ReiheOffen(wert)
                "sammlung" -> Ziel.SammlungOffen(wert)
                "liste" -> Ziel.ListeOffen(wert)
                "person" -> Ziel.Person(wert)
                "genre" -> Ziel.Genre(wert)
                "neuigkeiten" -> Ziel.Neuigkeiten
                "wuensche" -> Ziel.Wuensche
                "fernseher" -> Ziel.FernseherAnmelden
                "sperre" -> Ziel.Sperre
                "downloads" -> Ziel.Downloads
                "drittsoftware" -> Ziel.Drittsoftware
                "meine" -> MeineListe.entries.firstOrNull { it.name == wert }?.let { Ziel.MeineTitel(it) }
                "filmreihen" -> Ziel.Filmreihen
                "listen" -> Ziel.Listen
                "einstellungen" -> Ziel.Einstellungen
                "verwaltung" -> Ziel.Verwaltung
                else -> null
            }
        }
    },
)

/** Die Wahl über einem Raster, ebenso übers Beenden im Hintergrund hinweg. */
private val RasterWahlSaver = listSaver<RasterWahl, String?>(
    save = { listOf(it.genre, it.sortierung.name, it.buchstabe, if (it.absteigend) "1" else "0", it.mischung.toString()) },
    restore = { l ->
        RasterWahl(l[0], Sortierung.entries.firstOrNull { it.name == l[1] } ?: Sortierung.TITEL, l[2],
                   absteigend = l.getOrNull(3) == "1", mischung = l.getOrNull(4)?.toIntOrNull() ?: 0)
    },
)

/** Die Sortierung ins Profil schreiben (sort.movie, sort.series) — wie im
 *  Browser gilt sie dann beim nächsten Start und auf anderen Geräten. */
private fun sortierungMerken(model: BobcineViewModel, kind: String, alt: RasterWahl, neu: RasterWahl) {
    if (alt.sortierung == neu.sortierung && alt.absteigend == neu.absteigend) return
    val wert = neu.sortierung.wert(neu.absteigend)
    model.send { it.updatePrefs(mapOf(Sortierung.prefSchluessel(kind) to wert)) }
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
private fun LibraryScaffold(model: BobcineViewModel) {
    // rememberSaveable: Reiter, Stapel und Wahl überstehen auch, dass
    // Android die App im Hintergrund beendet. Was läuft, hält das ViewModel.
    var tab by rememberSaveable { mutableStateOf(Tab.Home) }
    var stapel by rememberSaveable(stateSaver = ZielStapelSaver) { mutableStateOf(emptyList<Ziel>()) }
    // Welche Ansicht innerhalb eines Reiters gilt. Steht hier oben, damit
    // sie nicht verloren geht, wenn eine Titelseite darüber aufgeht.
    var reihenZeigen by rememberSaveable { mutableStateOf(false) }
    // Genre, Sortierung und Buchstabe der Raster — sie bleiben, wenn man
    // von einem Titel zurückkommt.
    // Die Sortierung kommt beim ersten Mal aus dem Profil.
    var filmWahl by rememberSaveable(stateSaver = RasterWahlSaver) {
        mutableStateOf(RasterWahl.aus(model.me?.prefs, "movie"))
    }
    var serienWahl by rememberSaveable(stateSaver = RasterWahlSaver) {
        mutableStateOf(RasterWahl.aus(model.me?.prefs, "series"))
    }
    // Noch einmal auf „Suche" getippt: das Feld bekommt die Tastatur.
    var suchFeld by remember { mutableStateOf(0) }

    // Die Scrollstellen der Reiter leben hier, nicht in den Ansichten: die
    // verschwinden, sobald eine Titelseite darüber aufgeht, und kämen sonst
    // oben wieder an. Vor jedem frühen return, damit sie auch den Player
    // überstehen.
    val heimListe = rememberLazyListState()
    val filmRaster = rememberLazyGridState()
    val serienRaster = rememberLazyGridState()
    val ichListe = rememberLazyListState()
    // Und alles, was die Reiter sonst über rememberSaveable merken (etwa die
    // waagrechten Reihen der Startseite), hebt dieser Halter je Reiter auf.
    val halter = androidx.compose.runtime.saveable.rememberSaveableStateHolder()

    // Der Zähler der Neuigkeiten hängt an /me — gelesen über den Zustand,
    // damit der Punkt verschwindet, sobald die Liste offen war.
    val stage by model.stage.collectAsStateWithLifecycle()
    val ungelesen = (stage as? Stage.SignedIn)?.me?.neuigkeiten ?: 0

    // Was dieses Profil noch am Herunterladen hat, geht jetzt weiter.
    val anwendung = androidx.compose.ui.platform.LocalContext.current.applicationContext
    LaunchedEffect(model.downloadKonto) {
        model.downloadKonto?.let { k -> withContext(Dispatchers.IO) { DownloadAblage.anstossen(anwendung, k) } }
    }

    val scope = rememberCoroutineScope()
    fun oeffnen(ziel: Ziel) { stapel = stapel + ziel }
    fun zurueck() { stapel = stapel.dropLast(1) }
    val titelOeffnen: (Item) -> Unit = { oeffnen(Ziel.Titel(it.id)) }
    // Eine Folge öffnet ihre Serie — mit der Staffel dieser Folge, nicht mit Staffel 1.
    // Diese Staffel gilt dann auch als gewählt (wie im Browser), damit sie
    // nach dem Player noch offen ist.
    fun serieVon(t: Item): Ziel.Titel =
        if (t.seiteId != t.id) {
            t.parentId?.let { model.client.staffelMerken(t.seiteId, it) }
            Ziel.Titel(t.seiteId, staffel = t.parentId, folge = t.id)
        } else Ziel.Titel(t.id)

    model.offline?.let { d ->
        key(d.itemId) { OfflineSpieler(model, d) { model.offline = null } }
        return
    }
    // Ist ein Chromecast verbunden, läuft „Abspielen" dort — das Telefon
    // wird zur Fernbedienung.
    CastBeobachten(model)
    val target = model.abspielen
    if (target != null) {
        if (model.castVerbunden && model.castAbgelehnt != target) {
            key(target) {
                CastWiedergabe(model, target,
                    onHier = { model.castAbgelehnt = target },
                    onClose = { model.abspielen = null })
            }
        } else {
            key(target) { PlayerScreen(model, target) { model.abspielen = null; model.castAbgelehnt = null } }
        }
        return
    }

    // Die Zurück-Geste geht erst den Stapel zurück, dann von einem anderen
    // Reiter zur Startseite — erst von dort schliesst sie die App, wie man
    // es von Android-Apps mit unterer Leiste kennt.
    BackHandler(enabled = stapel.isNotEmpty() || tab != Tab.Home) {
        if (stapel.isNotEmpty()) zurueck() else tab = Tab.Home
    }

    val ueberSeite: @Composable (Ziel) -> Unit = { oben -> when (oben) {
        is Ziel.Titel -> {
            // Das Bild oben reicht bis unter die Statusleiste; damit Uhr und
            // Symbole beim Scrollen nicht auf Text stehen, liegt dort ein
            // dunkler Streifen (StatusleistenSchleier in DetailScreen).
            Box(Modifier.fillMaxSize()) {
                DetailScreen(model, oben.id, startStaffel = oben.staffel, startFolge = oben.folge,
                             onBack = { zurueck() },
                             onPlay = { model.abspielen = it },
                             onOpen = titelOeffnen,
                             onPerson = { oeffnen(Ziel.Person(it)) },
                             onReihe = { oeffnen(Ziel.ReiheOffen(it)) },
                             onDownloads = { oeffnen(Ziel.Downloads) },
                             onSerie = { folge -> oeffnen(serieVon(folge)) })
            }
        }
        is Ziel.ReiheOffen -> {
            Rand {
                ReiheScreen(model, oben.id, onBack = { zurueck() }, onOpen = titelOeffnen,
                            onPlay = { model.abspielen = Abspielen(it) })
            }
        }
        is Ziel.SammlungOffen -> {
            Rand {
                SammlungScreen(model, oben.id, onBack = { zurueck() }, onOpen = titelOeffnen)
            }
        }
        is Ziel.ListeOffen -> {
            Rand {
                ListeScreen(model, oben.id, onBack = { zurueck() }, onOpen = titelOeffnen,
                            onPlay = { name, eintraege, n ->
                                model.abspielen = Abspielen(n.titel, eintraege, n.index, listenName = name)
                            })
            }
        }
        is Ziel.Person -> {
            Rand {
                PersonScreen(model, oben.name, onBack = { zurueck() }, onOpen = titelOeffnen)
            }
        }
        is Ziel.Genre -> {
            Rand {
                GenreScreen(model, oben.name, onBack = { zurueck() }, onOpen = titelOeffnen)
            }
        }
        Ziel.Neuigkeiten -> {
            Rand {
                NeuigkeitenScreen(model, onBack = { zurueck() },
                                  onOpen = { oeffnen(Ziel.Titel(it)) })
            }
        }
        Ziel.Wuensche -> {
            Rand {
                WuenscheScreen(model, onBack = { zurueck() }, onOpen = { oeffnen(Ziel.Titel(it)) })
            }
        }
        Ziel.FernseherAnmelden -> {
            Rand {
                FernseherAnmeldenScreen(model, onBack = { zurueck() })
            }
        }
        Ziel.Sperre -> {
            Rand {
                SperreScreen(model, onBack = { zurueck() })
            }
        }
        Ziel.Downloads -> {
            Rand {
                DownloadsScreen(model, onBack = { zurueck() },
                                onPlay = { model.offline = it })
            }
        }
        Ziel.Drittsoftware -> {
            Rand {
                DrittsoftwareScreen(onBack = { zurueck() })
            }
        }
        is Ziel.MeineTitel -> {
            Rand {
                MeineTitelScreen(model, oben.art, onBack = { zurueck() },
                                 onOpen = { oeffnen(serieVon(it)) },
                                 onPlay = { model.abspielen = it },
                                 onFilme = { stapel = emptyList(); tab = Tab.Movies; reihenZeigen = false })
            }
        }
        Ziel.Filmreihen -> {
            Rand {
                Column {
                    Box(Modifier.padding(start = 16.dp, end = 16.dp, top = SEITE_OBEN)) {
                        SeitenKopf(tx(R.string.filmreihen), onBack = { zurueck() }, unten = 2.dp)
                    }
                    Box(Modifier.fillMaxSize()) {
                        ReihenScreen(model, onSammlung = { oeffnen(Ziel.SammlungOffen(it.id)) }, oben = 0.dp) {
                            oeffnen(Ziel.ReiheOffen(it.id))
                        }
                    }
                }
            }
        }
        Ziel.Listen -> {
            Rand {
                SchmaleSeite {
                    Column {
                        Box(Modifier.padding(start = 16.dp, end = 16.dp, top = SEITE_OBEN)) {
                            SeitenKopf(tx(R.string.listen), onBack = { zurueck() },
                                       zeile = tx(R.string.eigene_zusammenstellungen_fuer_dich_oder))
                        }
                        Box(Modifier.fillMaxSize()) { ListenScreen(model) { oeffnen(Ziel.ListeOffen(it)) } }
                    }
                }
            }
        }
        Ziel.Einstellungen -> {
            Rand {
                EinstellungenScreen(model, onBack = { zurueck() },
                    onFernseher = { oeffnen(Ziel.FernseherAnmelden) },
                    onSperre = { oeffnen(Ziel.Sperre) },
                    onDrittsoftware = { oeffnen(Ziel.Drittsoftware) })
            }
        }
        Ziel.Verwaltung -> {
            Rand { VerwaltungScreen(model, onBack = { zurueck() }, onSperre = { oeffnen(Ziel.Sperre) }) }
        }
    } }

    // Was die Reiter an Rändern beachten. Die Startseite zeichnet ihr Bild
    // von Rand zu Rand und hält nur Text und Knöpfe davon ab; alle anderen
    // Reiter bleiben als Ganzes darin.
    val inhalt: @Composable (WindowInsets) -> Unit = { rand ->
        val neuigkeiten = { oeffnen(Ziel.Neuigkeiten) }
        val downloads = { oeffnen(Ziel.Downloads) }
        // Beim Wechsel des Reiters kurz überblenden statt hart zu schneiden
        // (Material: „fade through" für die untere Leiste). Jeder Reiter
        // behält dabei seinen eigenen gemerkten Zustand.
        androidx.compose.animation.Crossfade(targetState = tab,
            animationSpec = androidx.compose.animation.core.tween(180), label = "reiter") { reiter ->
        halter.SaveableStateProvider(reiter.name) {
        Box(if (reiter == Tab.Home) Modifier.fillMaxSize() else Modifier.fillMaxSize().windowInsetsPadding(rand)) {
        when (reiter) {
            Tab.Home -> HomeScreen(model, heimListe, rand, { oeffnen(serieVon(it)) }, ungelesen,
                onNeuigkeiten = neuigkeiten, onDownloads = downloads,
                onReihe = { oeffnen(Ziel.ReiheOffen(it.id)) },
                onReihen = { tab = Tab.Movies; reihenZeigen = true },
                onPlay = { model.abspielen = it })
            // Filmreihen gehören zu den Filmen. Oben im Reiter wählt man die Ansicht.
            Tab.Movies -> Column {
                // Unter dem Titel, wie auf jeder Seite mit zwei Ansichten; am
                // Telefon quer daneben, dort ist die Höhe knapp.
                val daneben: @Composable () -> Unit = {
                    AnsichtWahl(tx(R.string.alle_filme), tx(R.string.filmreihen), reihenZeigen) { reihenZeigen = it }
                }
                Box(Modifier.fillMaxSize()) {
                    if (reihenZeigen) {
                        ReihenScreen(model, onSammlung = { oeffnen(Ziel.SammlungOffen(it.id)) },
                                     titel = tx(R.string.filmreihen), ansicht = daneben) {
                            oeffnen(Ziel.ReiheOffen(it.id))
                        }
                    } else {
                        BrowseScreen(model, "movie", filmRaster, filmWahl,
                                     { sortierungMerken(model, "movie", filmWahl, it); filmWahl = it }, titelOeffnen, daneben)
                    }
                }
            }
            Tab.Series -> BrowseScreen(model, "series", serienRaster, serienWahl,
                                       { sortierungMerken(model, "series", serienWahl, it); serienWahl = it },
                                       titelOeffnen)
            Tab.Search -> SuchScreen(model, suchFeld, onOpen = { oeffnen(serieVon(it)) },
                onPlay = { model.abspielen = it },
                onPerson = { oeffnen(Ziel.Person(it)) },
                onGenre = { oeffnen(Ziel.Genre(it)) },
                onReihe = { oeffnen(Ziel.ReiheOffen(it.id)) },
                onSammlung = { oeffnen(Ziel.SammlungOffen(it.id)) })
            Tab.Profile -> IchScreen(
                model, ichListe,
                onOpen = { oeffnen(serieVon(it)) },
                onPlay = { model.abspielen = it },
                onNeuigkeiten = neuigkeiten,
                onDownloads = downloads,
                onAlle = { oeffnen(Ziel.MeineTitel(it)) },
                onWuensche = { oeffnen(Ziel.Wuensche) },
                onReihen = { oeffnen(Ziel.Filmreihen) },
                onListen = { oeffnen(Ziel.Listen) },
                onVerwaltung = { oeffnen(Ziel.Verwaltung) },
                onEinstellungen = { oeffnen(Ziel.Einstellungen) },
            )
        }
        }
        }
        }
    }
    val waehlen: (Tab) -> Unit = { neu ->
        // Noch einmal auf denselben Reiter: nach oben, in der Suche ins Feld.
        if (neu == tab) when (neu) {
            Tab.Home -> scope.launch { heimListe.animateScrollToItem(0) }
            Tab.Movies -> scope.launch { filmRaster.animateScrollToItem(0) }
            Tab.Series -> scope.launch { serienRaster.animateScrollToItem(0) }
            Tab.Search -> suchFeld++
            Tab.Profile -> scope.launch { ichListe.animateScrollToItem(0) }
        }
        tab = neu
    }

    // Auf dem Tablet quer gehört die Navigation an den Rand, wie bei jeder
    // Android-App mit viel Platz; auf dem Telefon nach unten, zum Daumen —
    // quer dort flach, mit dem Namen neben dem Symbol.
    //
    // Ränder: Systemleisten und Kamera-Aussparung. Seit Android 15 zeichnet
    // jede App von Rand zu Rand, und Android 16 lässt sich auf grossen
    // Bildschirmen die Ausrichtung nicht mehr vorschreiben — quer liegt die
    // Aussparung dann seitlich und gehört mit zum Rand. Die Tastatur nicht:
    // sie schöbe sonst die Leiste mit hoch.
    val sicher = WindowInsets.systemBars.union(WindowInsets.displayCutout).fest()
    val offen = stapel.lastOrNull()
    // Am Tablet steht die Seite quer neben der Leiste, hochkant darüber. Beim
    // Drehen wandert sie mit allem, was sie sich merkt (Stelle, Getipptes),
    // statt neu zu entstehen.
    val seiteJetzt by rememberUpdatedState(ueberSeite)
    val seite = remember { movableContentOf<Ziel> { z -> key(z) { seiteJetzt(z) } } }
    val inhaltJetzt by rememberUpdatedState(inhalt)
    val reiterInhalt = remember { movableContentOf<WindowInsets> { r -> inhaltJetzt(r) } }
    val serverWeg by model.serverWeg.collectAsStateWithLifecycle()
    val wiederDa by model.wiederDa.collectAsStateWithLifecycle()
    val verbindung = Verbindung(serverWeg, wiederDa, erneut = { model.nebenbei { model.wiederVerbinden() } },
                                onDownloads = { stapel = listOf(Ziel.Downloads) }, nachsehen = { model.nachsehen() })
    CompositionLocalProvider(LocalVerbindung provides verbindung) {
    BoxWithConstraints(Modifier.fillMaxSize().background(Bobcine.background)) {
        val flach = maxHeight < FLACH_UNTER
        if (maxWidth >= 840.dp && !flach) {
            Row(Modifier.fillMaxSize()) {
                // Die Leiste nimmt den Rand links; der Inhalt nur, was
                // rechts, oben und unten übrig bleibt — sonst zählte der
                // linke Rand doppelt.
                Seitenleiste(model, tab, stapel.firstOrNull(), ungelesen,
                             sicher.only(WindowInsetsSides.Vertical + WindowInsetsSides.Start),
                             onTab = { stapel = emptyList(); waehlen(it) },
                             onZiel = { stapel = listOf(it) })
                Box(Modifier.weight(1f).fillMaxHeight().consumeWindowInsets(sicher.only(WindowInsetsSides.Start))) {
                    if (offen != null) {
                        CompositionLocalProvider(
                            LocalNebenLeiste provides true,
                            LocalAusSeitenleiste provides (stapel.size == 1 && offen in SEITENLEISTE.map { it.ziel })) {
                            seite(offen)
                        }
                    } else Box(Modifier.fillMaxSize().windowInsetsPadding(sicher.only(WindowInsetsSides.Bottom))) {
                        reiterInhalt(sicher.only(WindowInsetsSides.Top + WindowInsetsSides.End))
                    }
                }
            }
        } else if (offen != null) {
            seite(offen)
        } else {
            Column(Modifier.fillMaxSize()) {
                Box(Modifier.weight(1f).fillMaxWidth()) {
                    reiterInhalt(sicher.only(WindowInsetsSides.Top + WindowInsetsSides.Horizontal))
                }
                val leistenRand = sicher.only(WindowInsetsSides.Horizontal + WindowInsetsSides.Bottom)
                if (flach) {
                    FlacheLeiste(tab, ungelesen, leistenRand, waehlen)
                } else {
                    NavigationBar(containerColor = LEISTE, windowInsets = leistenRand) {
                        Tab.entries.forEach { entry ->
                            NavigationBarItem(
                                selected = tab == entry,
                                onClick = { waehlen(entry) },
                                icon = { TabSymbol(entry, ungelesen) },
                                label = {
                                    SchriftBis(1.25f) {
                                        Text(entry.title, fontSize = 11.sp, maxLines = 1, overflow = TextOverflow.Ellipsis)
                                    }
                                },
                                colors = NavigationBarItemDefaults.colors(
                                    // Blau wie im Browser und auf dem iPhone, ohne Pille dahinter.
                                    selectedIconColor = Bobcine.accent,
                                    selectedTextColor = Bobcine.accent,
                                    unselectedIconColor = Bobcine.label3,
                                    unselectedTextColor = Bobcine.label3,
                                    indicatorColor = Color.Transparent,
                                ),
                            )
                        }
                    }
                }
            }
        }
    }
    }
}

/** Was in der Seitenleiste nach den Reitern steht — Reihenfolge und Wörter wie im Browser, am Mac und auf dem iPad. */
private class LeistenZiel(val ziel: Ziel, @StringRes val titel: Int, val icon: androidx.compose.ui.graphics.vector.ImageVector)

private val SEITENLEISTE = listOf(
    LeistenZiel(Ziel.MeineTitel(MeineListe.MERKLISTE), R.string.merkliste, Icons.Outlined.BookmarkBorder),
    LeistenZiel(Ziel.MeineTitel(MeineListe.FAVORITEN), R.string.favoriten, Icons.Outlined.FavoriteBorder),
    LeistenZiel(Ziel.Filmreihen, R.string.filmreihen, Icons.Outlined.Collections),
    LeistenZiel(Ziel.Listen, R.string.listen, Icons.Filled.PlaylistPlay),
    LeistenZiel(Ziel.Neuigkeiten, R.string.neuigkeiten, Icons.Outlined.Notifications),
    LeistenZiel(Ziel.Wuensche, R.string.wuensche, Icons.Outlined.AddCircleOutline),
    LeistenZiel(Ziel.Downloads, R.string.downloads, Icons.Outlined.FileDownload),
)

/**
 * Die Leiste links am Tablet quer: die Reiter, darunter die eigenen Listen,
 * Neuigkeiten, Wünsche und Downloads, zuunterst das eigene Profil. Sie
 * bleibt stehen, auch wenn eine Titelseite offen ist.
 */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
private fun Seitenleiste(model: BobcineViewModel, tab: Tab, unten: Ziel?, ungelesen: Int, rand: WindowInsets,
                         onTab: (Tab) -> Unit, onZiel: (Ziel) -> Unit) {
    val stage by model.stage.collectAsStateWithLifecycle()
    val konto = (stage as? Stage.SignedIn)?.me?.account
    val stand by model.avatarStand.collectAsStateWithLifecycle()
    // Eine Titelseite gehört zu dem, wovon aus sie geöffnet wurde.
    val gewaehlt = SEITENLEISTE.firstOrNull { it.ziel == unten }
    Column(Modifier.fillMaxHeight().background(LEISTE).windowInsetsPadding(rand).width(216.dp)
               .verticalScrollable().padding(horizontal = 10.dp, vertical = 12.dp),
           verticalArrangement = Arrangement.spacedBy(2.dp)) {
        listOf(Tab.Home, Tab.Movies, Tab.Series, Tab.Search).forEach { t ->
            LeistenZeile(t.title, gewaehlt == null && tab == t, { onTab(t) }) { Icon(t.icon, null, tint = it, modifier = Modifier.size(22.dp)) }
        }
        Spacer(Modifier.height(10.dp))
        SEITENLEISTE.forEach { z ->
            LeistenZeile(tx(z.titel), gewaehlt == z, { onZiel(z.ziel) },
                         marke = if (z.ziel == Ziel.Neuigkeiten) ungelesen else 0) {
                Icon(z.icon, null, tint = it, modifier = Modifier.size(22.dp))
            }
        }
        Spacer(Modifier.height(10.dp))
        konto?.let { k ->
            LeistenZeile(k.name, gewaehlt == null && tab == Tab.Profile, { onTab(Tab.Profile) }) {
                Avatar(k.initial, k.avatar, 24.dp, model.client.profilbildUrl(k.id, k.avatar, stand))
            }
        }
    }
}

@Composable
private fun LeistenZeile(titel: String, an: Boolean, onClick: () -> Unit, marke: Int = 0, symbol: @Composable (Color) -> Unit) {
    Row(Modifier.fillMaxWidth().clip(androidx.compose.foundation.shape.RoundedCornerShape(10.dp))
            .background(if (an) Bobcine.fill else Color.Transparent)
            .selectable(selected = an, role = androidx.compose.ui.semantics.Role.Tab, onClick = onClick)
            .heightIn(min = 48.dp).padding(horizontal = 12.dp),
        verticalAlignment = Alignment.CenterVertically) {
        Box(Modifier.width(24.dp), Alignment.Center) { symbol(if (an) Bobcine.accent else Bobcine.label2) }
        Spacer(Modifier.width(14.dp))
        Text(titel, color = if (an) Bobcine.accent else Bobcine.label, fontSize = 15.sp, maxLines = 1,
             overflow = TextOverflow.Ellipsis, fontWeight = if (an) FontWeight.SemiBold else FontWeight.Normal,
             modifier = Modifier.weight(1f))
        if (marke > 0) Badge(containerColor = Bobcine.marke, contentColor = Color.White) { Text(if (marke > 9) "9+" else marke.toString()) }
    }
}

/** Der Grund der Navigationsleiste. */
private val LEISTE = Color(0xFF101014)

/**
 * Die Leiste am Telefon im Querformat: flach, Symbol und Name nebeneinander.
 * Die gewöhnliche nähme ein Fünftel der Höhe weg.
 *
 * So flach, wie es geht: Liegt darunter der Streifen für die Wischgeste des
 * Systems, genügen 36 dp für Symbol und Wort — das Ziel reicht bis an den
 * unteren Rand und bleibt damit mindestens 48 dp hoch. Ohne den Streifen
 * (Tasten an der Seite) sind es die vollen 48 dp.
 */
@Composable
private fun FlacheLeiste(tab: Tab, ungelesen: Int, rand: WindowInsets, onWahl: (Tab) -> Unit) {
    val unten = with(androidx.compose.ui.platform.LocalDensity.current) { rand.getBottom(this).toDp() }
    val hoehe = if (unten >= 12.dp) 36.dp else 48.dp
    Row(Modifier.fillMaxWidth().background(LEISTE).windowInsetsPadding(rand.only(WindowInsetsSides.Horizontal)),
        verticalAlignment = Alignment.CenterVertically) {
        Tab.entries.forEach { entry ->
            val an = entry == tab
            Row(Modifier.weight(1f)
                    .selectable(selected = an, role = androidx.compose.ui.semantics.Role.Tab) { onWahl(entry) }
                    .padding(bottom = unten).height(hoehe),
                horizontalArrangement = Arrangement.Center, verticalAlignment = Alignment.CenterVertically) {
                val farbe = if (an) Bobcine.accent else Bobcine.label3
                CompositionLocalProvider(LocalContentColor provides farbe) { TabSymbol(entry, ungelesen, beschriftet = true) }
                Spacer(Modifier.width(8.dp))
                SchriftBis(1.25f) { Text(entry.title, color = farbe, fontSize = 13.sp, maxLines = 1, overflow = TextOverflow.Ellipsis,
                     fontWeight = if (an) FontWeight.SemiBold else FontWeight.Normal) }
            }
        }
    }
}

/**
 * Eine Seite über den Reitern: sie hält sich von Statusleiste,
 * Navigationsleiste, Kamera-Aussparung und Tastatur fern — die App zeichnet
 * von Rand zu Rand (enableEdgeToEdge), und ohne das läge etwa das Suchfeld
 * unter der Uhr.
 */
@Composable
private fun Rand(inhalt: @Composable () -> Unit) {
    Box(Modifier.fillMaxSize().windowInsetsPadding(WindowInsets.safeDrawing.fest())) { inhalt() }
}

/** Das Symbol eines Reiters — am Profil mit Punkt, wenn Neuigkeiten ungelesen sind. */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
private fun TabSymbol(entry: Tab, ungelesen: Int, beschriftet: Boolean = false) {
    // Steht der Name daneben im selben Ziel, sagt ihn das Symbol nicht noch einmal.
    val name = entry.title.takeIf { !beschriftet }
    if (entry == Tab.Profile && ungelesen > 0) {
        BadgedBox(badge = { Badge(containerColor = Bobcine.marke) }) {
            Icon(entry.icon, name)
        }
    } else {
        Icon(entry.icon, name)
    }
}

/**
 * Zwei Ansichten innerhalb eines Reiters. [zweite] ist true, wenn die
 * rechte gewählt ist.
 */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
internal fun Umschalter(links: String, rechts: String, zweite: Boolean,
                        abstand: androidx.compose.ui.unit.Dp = 16.dp,
                        onChange: (Boolean) -> Unit) {
    Box(Modifier.fillMaxWidth().padding(start = abstand, end = abstand, top = 8.dp)) {
        AnsichtWahl(links, rechts, zweite, onChange)
    }
}

/** Die beiden Knöpfe von [Umschalter], ohne eigene Zeile. */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
private fun AnsichtWahl(links: String, rechts: String, zweite: Boolean, onChange: (Boolean) -> Unit) {
    Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
        listOf(false to links, true to rechts).forEach { (wert, text) ->
            FilterChip(
                selected = zweite == wert,
                onClick = { onChange(wert) },
                label = { Text(text) },
                colors = FilterChipDefaults.filterChipColors(
                    labelColor = Bobcine.label2,
                    selectedContainerColor = Bobcine.fill,
                    selectedLabelColor = Bobcine.label,
                ),
            )
        }
    }
}

/**
 * Was über einem Raster gewählt ist: Genre, Sortierung und — nur bei A–Z —
 * der Anfangsbuchstabe. Eine Grösse, damit sie im Gerüst
 * stehen bleibt, wenn eine Titelseite darüber aufgeht.
 */
data class RasterWahl(
    val genre: String? = null,
    val sortierung: Sortierung = Sortierung.TITEL,
    val buchstabe: String? = null,
    /** Die Richtung: absteigend heisst Z bis A, das Neueste zuerst. */
    val absteigend: Boolean = false,
    /** Zählt bei „Neu mischen" hoch — eine neue Wahl, also neu laden. */
    val mischung: Int = 0,
) {
    companion object {
        /** Die gemerkte Sortierung aus den Prefs des Profils, sonst Titel aufsteigend. */
        fun aus(prefs: Map<String, String>?, kind: String): RasterWahl {
            val (art, ab) = Sortierung.aus(prefs?.get(Sortierung.prefSchluessel(kind)), kind)
                ?: (Sortierung.TITEL to false)
            return RasterWahl(sortierung = art, absteigend = ab)
        }
    }
}

/**
 * Filme oder Serien als Raster — mit Genre-Knöpfen oben, der Sortierung,
 * bei A–Z der Buchstabenleiste und der Zahl der Titel. Beim
 * Herunterscrollen kommt die nächste Seite dazu, wie im Browser; vorher
 * waren nach zweihundert Titeln Schluss.
 */
@Composable
private fun BrowseScreen(model: BobcineViewModel, kind: String,
                         raster: androidx.compose.foundation.lazy.grid.LazyGridState,
                         wahl: RasterWahl, onWahl: (RasterWahl) -> Unit,
                         onOpen: (Item) -> Unit,
                         // Unter dem Titel, am Telefon quer rechts daneben: „Alle Filme | Filmreihen".
                         ansicht: (@Composable () -> Unit)? = null) {
    val genre = wahl.genre
    // Unter diesem Schlüssel hält das ViewModel, was zuletzt geladen war —
    // samt nachgeladener Seiten. So steht das Raster nach der Rückkehr von
    // einem Titel gleich wieder da, an derselben Stelle.
    val cacheSchluessel = "$kind|${wahl.genre}|${wahl.sortierung.name}|${wahl.absteigend}|${wahl.mischung}|${wahl.buchstabe}"
    var seite by remember(kind, wahl) { mutableStateOf(model.raster[cacheSchluessel]) }
    // Die Genres vom ersten Laden: gefiltert schickt der Server dieselben,
    // aber bis er antwortet, sollen die Knöpfe nicht verschwinden.
    var genres by remember(kind) { mutableStateOf<List<String>>(emptyList()) }
    // Wie viele Titel unter jedem Buchstaben stehen — für die Leiste.
    var buchstaben by remember(kind, genre) { mutableStateOf(Buchstaben(emptyMap())) }
    var laedt by remember(kind, wahl) { mutableStateOf(seite == null) }
    var mehrLaedt by remember(kind, wahl) { mutableStateOf(false) }
    // Warum die nächste Seite nicht kam: Das steht dann unten statt eines
    // Ladekreises, der nie fertig wird.
    var mehrFehler by remember(kind, wahl) { mutableStateOf<String?>(null) }
    var fehler by remember(kind, wahl) { mutableStateOf<String?>(null) }
    var versuch by remember(kind, wahl) { mutableStateOf(0) }
    val scope = rememberCoroutineScope()

    // Eine andere Wahl ist ein anderes Raster: dann wieder von oben.
    val waehlen: (RasterWahl) -> Unit = { neu ->
        onWahl(neu)
        scope.launch { raster.scrollToItem(0) }
    }

    // Beim Nachladen mit dem Samen der ersten Seite — sonst käme bei
    // „Zufällig" eine neue Mischung, und Titel stünden doppelt da.
    fun holen(c: ApiClient, offset: Int = 0, seed: Long? = null): Seite =
        c.seite(kind, genre, sort = wahl.sortierung.schluessel, offset = offset,
                buchstabe = wahl.buchstabe.takeIf { wahl.sortierung.mitLeiste },
                dir = if (wahl.absteigend) "desc" else "asc", seed = seed)

    LaunchedEffect(kind, wahl, versuch) {
        // Schon da: nicht neu laden — sonst schrumpfte das Raster auf die
        // erste Seite, und die Stelle wäre weg.
        val schon = seite
        if (schon != null) {
            schon.genres.takeIf { it.isNotEmpty() }?.let { genres = it }
            laedt = false
            return@LaunchedEffect
        }
        laedt = true
        val antwort = model.abfragen { holen(it) }
        antwort.wert?.let { model.client.eigenenStandVergessen(it.items) }
        seite = antwort.wert
        fehler = antwort.fehler
        antwort.wert?.let { model.raster[cacheSchluessel] = it }
        seite?.genres?.takeIf { it.isNotEmpty() }?.let { genres = it }
        laedt = false
    }
    // Die Leiste ist Beiwerk: fehlt sie, bleibt das Raster trotzdem.
    LaunchedEffect(kind, genre) {
        buchstaben = withContext(Dispatchers.IO) {
            oderNull { model.client.buchstaben(kind, genre) }
        } ?: Buchstaben(emptyMap())
    }

    fun mehr() {
        val s = seite ?: return
        if (!s.weiter || mehrLaedt) return
        mehrLaedt = true
        mehrFehler = null
        scope.launch {
            val antwort = model.abfragen { holen(it, offset = s.naechsterOffset, seed = s.seed) }
            val n = antwort.wert
            mehrFehler = antwort.fehler
            if (n != null && seite === s) {
                val zusammen = s.mit(n)
                seite = zusammen
                model.raster[cacheSchluessel] = zusammen
            }
            mehrLaedt = false
        }
    }

    // Nah am Ende? Dann die nächste Seite holen.
    val amEnde by remember {
        derivedStateOf {
            val info = raster.layoutInfo
            val letzter = info.visibleItemsInfo.lastOrNull()?.index ?: 0
            info.totalItemsCount > 0 && letzter >= info.totalItemsCount - 12
        }
    }
    LaunchedEffect(amEnde, seite) { if (amEnde) mehr() }
    // Der Server ist wieder da: gleich weiterladen.
    val wiederDa = LocalVerbindung.current?.wiederDa
    LaunchedEffect(wiederDa) { if (mehrFehler != null) mehr() }

    val items = seite?.items ?: emptyList()
    // Am Telefon quer eng gesetzt und mit kleineren Postern: Kopf und
    // Knöpfe nahmen dort alles über der Leiste, von den Titeln blieb ein Streifen.
    val flach = fensterHoehe() < FLACH_UNTER
    Column {
        KartenRaster {
        LazyVerticalGrid(
            columns = GridCells.Adaptive(if (flach) 112.dp else Bobcine.posterWidth),
            state = raster,
            contentPadding = PaddingValues(start = 16.dp, top = if (flach) 4.dp else 16.dp, end = 16.dp, bottom = 16.dp),
            horizontalArrangement = Arrangement.spacedBy(14.dp),
            verticalArrangement = Arrangement.spacedBy(18.dp),
        ) {
            item(span = { androidx.compose.foundation.lazy.grid.GridItemSpan(maxLineSpan) },
                 key = "bobcine:kopf") {
                Column {
                    Row(Modifier.heightIn(min = if (flach) 48.dp else 0.dp), verticalAlignment = Alignment.CenterVertically) {
                        val name: @Composable () -> Unit = {
                            Text(if (kind == "movie") tx(R.string.filme) else tx(R.string.serien),
                                 fontSize = 28.sp, fontWeight = FontWeight.Bold, modifier = Modifier.semantics { heading() })
                        }
                        val anzahl: @Composable () -> Unit = {
                            seite?.let { Text(it.zeile(genre), color = Bobcine.label2, fontSize = 14.sp) }
                        }
                        if (flach) {
                            name(); Spacer(Modifier.width(12.dp)); anzahl(); Spacer(Modifier.weight(1f))
                        } else Column(Modifier.weight(1f)) { name(); anzahl() }
                        if (flach) { ansicht?.invoke(); Spacer(Modifier.width(8.dp)) }
                        SortierMenue(kind, wahl,
                            onWahl = { waehlen(wahl.copy(sortierung = it, absteigend = it.vorgabeAbsteigend, buchstabe = null)) },
                            onRichtung = {
                                waehlen(if (wahl.sortierung == Sortierung.ZUFALL) wahl.copy(mischung = wahl.mischung + 1)
                                        else wahl.copy(absteigend = !wahl.absteigend, buchstabe = null))
                            })
                    }
                    if (!flach && ansicht != null) {
                        Spacer(Modifier.height(8.dp))
                        ansicht()
                    }
                    if (genres.isNotEmpty()) {
                        if (!flach && ansicht == null) Spacer(Modifier.height(8.dp))
                        // Ein anderes Genre: der Buchstabe gilt dort womöglich nicht.
                        GenreKnoepfe(genres, genre) { waehlen(wahl.copy(genre = it, buchstabe = null)) }
                    }
                    if (wahl.sortierung.mitLeiste) {
                        BuchstabenLeiste(buchstaben, wahl.buchstabe, wahl.absteigend) { waehlen(wahl.copy(buchstabe = it)) }
                    }
                }
            }
            // Mit dem eigenen Stand der zuletzt geöffneten Titel: Haken und
            // Merkliste stimmen gleich, auch wenn das Raster aus dem Speicher kommt.
            items(items, key = { it.id }) { item -> PosterCard(model, model.client.mitEigenemStand(item), onOpen) }
            if (seite?.weiter == true) {
                item(span = { androidx.compose.foundation.lazy.grid.GridItemSpan(maxLineSpan) },
                     key = "bobcine:mehr") {
                    Column(Modifier.fillMaxWidth().padding(20.dp), horizontalAlignment = Alignment.CenterHorizontally) {
                        val warum = mehrFehler
                        if (warum == null) CircularProgressIndicator(color = Bobcine.label2, strokeWidth = 2.dp,
                                                                     modifier = Modifier.size(22.dp))
                        else {
                            Text(warum, color = Bobcine.label2, fontSize = 14.sp,
                                 textAlign = androidx.compose.ui.text.style.TextAlign.Center)
                            Spacer(Modifier.height(10.dp))
                            QuietButton(tx(R.string.nochmal_versuchen)) { mehr() }
                        }
                    }
                }
            }
        }
        }
    }
    StateOverlay(laedt && items.isEmpty(), fehler, items.isEmpty() && !laedt && fehler == null,
        if (wahl.buchstabe != null) tx(R.string.unter_diesem_buchstaben_steht_nichts) else tx(R.string.hier_ist_noch_nichts),
        onRetry = { fehler = null; versuch++ })
}

/**
 * Der seitliche Rand des Rasters. Die Knopfreihen darin wischen darüber
 * hinaus bis an den Bildschirmrand — sonst endete ein Wort mitten im Leeren
 * („Komödi").
 */
private val RASTER_RAND = PaddingValues(horizontal = 16.dp)

/**
 * Die Sortierung als ein Knopf rechts neben dem Titel: Er nennt, was gilt
 * („Titel ↑"), und öffnet die Wahl mit der Richtung zuunterst. Als Reihe
 * von acht Knöpfen schob sie die Poster unter die Mitte des Bildschirms.
 */
@Composable
private fun SortierMenue(kind: String, wahl: RasterWahl, onWahl: (Sortierung) -> Unit, onRichtung: () -> Unit) {
    var auf by remember { mutableStateOf(false) }
    val zufall = wahl.sortierung == Sortierung.ZUFALL
    val richtung = if (zufall) Sortierung.neuMischen else Sortierung.richtung(wahl.absteigend)
    val beschreibung = tx(R.string.sortieren) + ": " + wahl.sortierung.titel(kind) + ", " + richtung
    Box {
        AssistChip(onClick = { auf = true },
                   label = { Text(wahl.sortierung.titel(kind), maxLines = 1) },
                   trailingIcon = {
                       Icon(if (zufall) Icons.Filled.Shuffle else if (wahl.absteigend) Icons.Filled.ArrowDownward else Icons.Filled.ArrowUpward,
                            null, modifier = Modifier.size(16.dp))
                   },
                   colors = AssistChipDefaults.assistChipColors(labelColor = Bobcine.label, trailingIconContentColor = Bobcine.label2),
                   modifier = Modifier.semantics { contentDescription = beschreibung })
        DropdownMenu(expanded = auf, onDismissRequest = { auf = false }) {
            Sortierung.faelle(kind).forEach { s ->
                val an = wahl.sortierung == s
                DropdownMenuItem(text = { Text(s.titel(kind)) }, onClick = { auf = false; if (!an) onWahl(s) },
                                 trailingIcon = if (an) { { Icon(Icons.Filled.Check, null, tint = Bobcine.accent) } } else null)
            }
            HorizontalDivider(color = Bobcine.hairline)
            DropdownMenuItem(text = { Text(richtung) }, onClick = { auf = false; onRichtung() },
                             leadingIcon = { Icon(if (zufall) Icons.Filled.Shuffle else Icons.Filled.SwapVert, null) })
        }
    }
}

/**
 * „Alle“, „#“ und A bis Z. Ein Buchstabe ohne Titel steht grau da und
 * lässt sich nicht wählen — so sieht man, wo nichts ist, ohne ins Leere
 * zu tippen.
 */
@Composable
private fun BuchstabenLeiste(buchstaben: Buchstaben, gewaehlt: String?, absteigend: Boolean, onWahl: (String?) -> Unit) {
    LazyRow(Modifier.randlos(RASTER_RAND), contentPadding = RASTER_RAND, horizontalArrangement = Arrangement.spacedBy(2.dp)) {
        item(key = "bobcine:alle") {
            BuchstabenPunkt(tx(R.string.alle), gewaehlt == null, true, tx(R.string.alle_buchstaben)) { onWahl(null) }
        }
        items(Buchstaben.reihe(absteigend), key = { it }) { b ->
            val n = buchstaben.anzahl(b)
            BuchstabenPunkt(b, gewaehlt == b, n > 0,
                (if (b == Buchstaben.RAUTE) tx(R.string.zahlen_und_zeichen) else tx(R.string.buchstabe_x, b)) + if (n > 0) ", " + Texte.n(TxN.TITEL_ANZAHL, n) else "") {
                onWahl(b)
            }
        }
    }
}

@Composable
private fun BuchstabenPunkt(text: String, gewaehlt: Boolean, waehlbar: Boolean, beschreibung: String,
                            onClick: () -> Unit) {
    Box(
        Modifier
            .heightIn(min = 36.dp).widthIn(min = 32.dp)
            .clip(androidx.compose.foundation.shape.RoundedCornerShape(10.dp))
            .background(if (gewaehlt) Bobcine.fill else Color.Transparent)
            .then(if (waehlbar) Modifier.clickableRow(onClick) else Modifier)
            .semantics { contentDescription = beschreibung }
            .padding(horizontal = 8.dp),
        contentAlignment = Alignment.Center,
    ) {
        Text(text, fontSize = 14.sp,
             fontWeight = if (gewaehlt) FontWeight.SemiBold else FontWeight.Normal,
             color = when {
                 gewaehlt -> Bobcine.label
                 waehlbar -> Bobcine.label2
                 else -> Color(0x2EFFFFFF)
             })
    }
}

/** „Alle" und die Genres — wie die Reiter über dem Raster im Browser. */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
private fun GenreKnoepfe(genres: List<String>, gewaehlt: String?, onGenre: (String?) -> Unit) {
    LazyRow(Modifier.randlos(RASTER_RAND), contentPadding = RASTER_RAND, horizontalArrangement = Arrangement.spacedBy(8.dp)) {
        item(key = "bobcine:alle") {
            FilterChip(selected = gewaehlt == null, onClick = { onGenre(null) },
                       label = { Text(tx(R.string.alle)) },
                       colors = FilterChipDefaults.filterChipColors(
                           labelColor = Bobcine.label2, selectedContainerColor = Bobcine.fill,
                           selectedLabelColor = Bobcine.label))
        }
        items(genres, key = { it }) { g ->
            FilterChip(selected = gewaehlt == g, onClick = { onGenre(g) },
                       label = { Text(g) },
                       colors = FilterChipDefaults.filterChipColors(
                           labelColor = Bobcine.label2, selectedContainerColor = Bobcine.fill,
                           selectedLabelColor = Bobcine.label))
        }
    }
}

/** Unter einer Karte in „Weiterschauen": „S1 F2 · Weiter bei 0:12", bei einem Film „Weiter bei 48:20". */
private fun weiterZeile(t: Item): String = listOfNotNull(
    Titelseite.folgenKennungKurz(t).takeIf { t.kind == "episode" && it.isNotEmpty() },
    when {
        t.naechsteFolge -> tx(R.string.naechste_folge)
        t.resumeSeconds > 0 -> Texte.t(Tx.WEITER_BEI, clock(t.resumeSeconds))
        t.kind != "episode" -> t.jahresText
        else -> null
    }).joinToString(" · ")

/** Ein Titel als Poster mit Namen darunter — überall gleich. */
@OptIn(androidx.compose.foundation.ExperimentalFoundationApi::class)
@Composable
fun PosterCard(model: BobcineViewModel, item: Item, onOpen: (Item) -> Unit,
               hervorgehoben: Boolean = false,
               // In „Weiterschauen": lange drücken öffnet ein Menü mit
               // „Aus „Weiterschauen" entfernen".
               onEntfernen: (() -> Unit)? = null,
               // Das Bild 16:9 statt hochkant.
               breitbild: Boolean = false,
               // In „Weiterschauen": Ein Tipp spielt weiter (▶), zur Titelseite
               // geht es über ⓘ — wie im Browser und auf dem iPhone.
               onPlay: ((Abspielen) -> Unit)? = null) {
    var menue by remember { mutableStateOf(false) }
    val antippen = { if (onPlay != null) onPlay(Abspielen(item)) else onOpen(item) }
    val klick = if (onEntfernen == null) Modifier.clickableRow(antippen)
        else Modifier.combinedClickable(
            role = androidx.compose.ui.semantics.Role.Button,
            onLongClickLabel = tx(R.string.aus_weiterschauen_entfernen),
            onLongClick = { menue = true },
            onClick = antippen)
    Column(Modifier.kartenBreite().then(klick)) {
        // Beschnitten wie das Bild: sonst ragte der Fortschrittsbalken mit
        // eckigen Enden über die runden Ecken unten hinaus.
        Box(Modifier.clip(androidx.compose.foundation.shape.RoundedCornerShape(Bobcine.corner))) {
            if (onEntfernen != null) {
                DropdownMenu(expanded = menue, onDismissRequest = { menue = false }) {
                    DropdownMenuItem(
                        text = { Text(tx(R.string.aus_weiterschauen_entfernen)) },
                        leadingIcon = { Icon(Icons.Filled.Close, contentDescription = null) },
                        onClick = { menue = false; onEntfernen() })
                }
            }
            Artwork(
                if (breitbild) model.client.wideUrl(item) else model.client.posterUrl(item), item.kartenTitel,
                nameUnten = onPlay != null,
                modifier = (if (breitbild) Modifier.kartenBreite().aspectRatio(16f / 9f) else Modifier.kartenBild())
                    .then(if (hervorgehoben) Modifier.border(2.dp, Color.White,
                        androidx.compose.foundation.shape.RoundedCornerShape(Bobcine.corner)) else Modifier))
            if (onPlay != null) {
                Box(Modifier.align(Alignment.Center).size(42.dp).clip(androidx.compose.foundation.shape.CircleShape)
                        .background(Color(0x99141418)), Alignment.Center) {
                    Icon(Icons.Filled.PlayArrow, null, tint = Color.White, modifier = Modifier.size(26.dp))
                }
                // Der Kreis ist 28 dp, das Ziel 48.
                Box(Modifier.align(Alignment.TopEnd).size(48.dp).clickableRow { onOpen(item) }.padding(6.dp),
                    Alignment.TopEnd) {
                    Box(Modifier.size(28.dp).clip(androidx.compose.foundation.shape.CircleShape).background(Color(0x99141418)),
                        Alignment.Center) {
                        Icon(Icons.Outlined.Info, tx(R.string.infos_zu_x, item.kartenTitel), tint = Color.White,
                             modifier = Modifier.size(18.dp))
                    }
                }
            } else {
                // „Neu", „3 neue Folgen", 4K, HDR — oben über dem Bild.
                KartenAbzeichen(item, Modifier.align(Alignment.TopCenter))
            }
            // Bei Serien zählt der Server die eigenen Folgen: der Balken
            // zeigt den Anteil, alle gesehen heisst fertig. Der Haken steht
            // unten, damit oben Platz für die Abzeichen bleibt.
            if (item.finished) {
                SeenBadge(Modifier.align(Alignment.BottomEnd))
            } else if (item.progress > 1) {
                ProgressStripe(item.progress, Modifier.align(Alignment.BottomCenter))
            }
        }
        Spacer(Modifier.height(7.dp))
        // Eine Folge steht unter dem Namen ihrer Serie, darunter „S1 F3 · Titel" — wie im Browser.
        // Im Raster zwei Zeilen: Dort ist Platz, und lange Titel stehen ganz da.
        Text(item.kartenTitel, fontSize = 14.sp, lineHeight = 18.sp,
             maxLines = if (LocalImRaster.current) 2 else 1, overflow = TextOverflow.Ellipsis,
             fontWeight = if (hervorgehoben) FontWeight.SemiBold else FontWeight.Normal)
        if (onPlay != null) {
            // Eine Zeile, die immer ganz dasteht: Reicht die Breite knapp nicht,
            // wird sie etwas kleiner.
            Text(weiterZeile(item), fontSize = 12.sp, color = Bobcine.label2, maxLines = 1, overflow = TextOverflow.Ellipsis,
                 autoSize = androidx.compose.foundation.text.TextAutoSize.StepBased(
                     minFontSize = 8.sp, maxFontSize = 12.sp, stepSize = 0.5.sp))
        } else Text(
            // „4 von 10 Folgen" bei einer angefangenen Serie — sonst Jahr und Wertung.
            item.folgenUnterzeile ?: item.serienStand ?: listOfNotNull(
                // Bei Serien der Zeitraum: „seit 2014", „2014–2020".
                item.jahresText,
                Titelseite.kachelNote(item),
            ).joinToString(" · "),
            fontSize = 12.sp, color = Bobcine.label2, maxLines = 1, overflow = TextOverflow.Ellipsis,
        )
    }
}
