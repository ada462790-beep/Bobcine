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
import androidx.compose.foundation.layout.*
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
import androidx.compose.material.icons.outlined.Notifications
import androidx.compose.material3.*
import androidx.compose.material3.pulltorefresh.PullToRefreshBox
import androidx.compose.runtime.*
import androidx.compose.runtime.saveable.listSaver
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import kotlinx.coroutines.Dispatchers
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
        // Nur beim ersten Start: nach einer Wiederherstellung ist der Link
        // schon verarbeitet worden.
        if (savedInstanceState == null) inviteCode(intent)?.let { model.pendingInvite = it }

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
        super.onStart()
        val cm = getSystemService(android.net.ConnectivityManager::class.java) ?: return
        val r = object : android.net.ConnectivityManager.NetworkCallback() {
            override fun onAvailable(network: android.net.Network) {
                val vorher = letztesNetz
                letztesNetz = network
                if (vorher != null && vorher != network) model.netzGewechselt()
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

    override fun onStop() {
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
    }

    /**
     * `bobcine://einladung/ABC` oder ein Link mit `?einladung=ABC`. Die alten
     * Schemata `bobine://` und `lumen://` (vor den Umbenennungen) gelten weiter.
     */
    private fun inviteCode(intent: Intent?): String? {
        val data = intent?.data ?: return null
        // Nur, was wie ein Code aussieht (Einladung.codeAusLink) — ein Link
        // kann von jeder App kommen.
        val roh = if ((data.scheme == "bobcine" || data.scheme in ALTE_SCHEMATA) && data.host == "einladung")
            data.lastPathSegment
        else runCatching { data.getQueryParameter("einladung") }.getOrNull()
        return Einladung.codeAusLink(roh)
    }
}

/** Einladungslinks aus der Zeit vor der Umbenennung in Bobcine (Bobine, davor Lumen). */
private val ALTE_SCHEMATA = setOf("bo" + "bine", "lu" + "men")

@Composable
private fun Root(model: BobcineViewModel) {
    val stage by model.stage.collectAsStateWithLifecycle()
    // Eine Einladung: aus einem Link (bobcine://einladung/…) oder von Hand
    // eingetippt. Null heisst: keine offen. Ein leerer Code heisst: das
    // Formular ist offen, der Code fehlt noch.
    var einladung by remember { mutableStateOf<String?>(null) }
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
    // Vor der Anmeldung: weg von Statusleiste, Navigation und Tastatur —
    // sonst verdeckte die Tastatur beim ersten Start „Verbinden". Nach der
    // Anmeldung kümmern sich Gerüst und Seiten selbst darum.
    val rand = if (stage is Stage.SignedIn) Modifier
               else Modifier.fillMaxSize().windowInsetsPadding(WindowInsets.safeDrawing)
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
        is Stage.StartingUp -> Box(Modifier.fillMaxSize(), Alignment.Center) {
            CircularProgressIndicator(color = Bobcine.label2)
        }
        is Stage.NeedsServer -> ServerScreen(model, s.message)
        is Stage.ChoosingServer -> ServerListeScreen(model, s)
        is Stage.NeedsSetup -> FirstRunScreen(model)
        // Von unterwegs gibt der Server keine Profilauswahl heraus — dann
        // Name und PIN, mit dem Code als zweitem Weg.
        is Stage.ChoosingProfile -> if (s.unterwegs) {
            UnterwegsScreen(model, onMitCode = { mitCode = true }) { einladung = "" }
        } else {
            ProfilesScreen(model, s.profiles, onMitCode = { mitCode = true }) { einladung = "" }
        }
        is Stage.Unlocking -> UnlockScreen(model, s.profile)
        is Stage.SignedIn -> LibraryScaffold(model)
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

    MittigeSeite {
        Text("Bobcine", fontSize = 34.sp, fontWeight = FontWeight.Bold)
        Spacer(Modifier.height(10.dp))
        Text(
            tx(R.string.gib_die_adresse_deines_servers),
            color = Bobcine.label2,
            textAlign = androidx.compose.ui.text.style.TextAlign.Center,
        )
        Spacer(Modifier.height(24.dp))
        Field(tx(R.string.adresse), address, { address = it }, hint = "bobcine.local:8097", adresse = true,
              onFertig = { if (address.isNotBlank() && !busy) model.useServer(address, Pinnen.saubern(fingerabdruck)) })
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
        else PrimaryButton(tx(R.string.verbinden), address.isNotBlank()) {
            model.useServer(address, Pinnen.saubern(fingerabdruck))
        }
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
    var code by remember { mutableStateOf(vorgabe) }
    var name by remember { mutableStateOf("") }
    var art by remember { mutableStateOf("password") }
    var geheim by remember { mutableStateOf("") }
    val error by model.error.collectAsStateWithLifecycle()
    val busy by model.busy.collectAsStateWithLifecycle()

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
            Field(tx(R.string.einladungscode), code, { code = it }, adresse = true)
            Field(tx(R.string.dein_name), name, { name = it })
            Text(tx(R.string.anmelden_mit), color = Bobcine.label2, fontSize = 13.sp)
            Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                Einladung.ARTEN.forEach { (wert, text) ->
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
                      secret = true, hint = Einladung.hinweis(art))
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
    Watchlist(R.string.merkliste, Icons.Filled.Bookmark),
    // Ein eigener Reiter wie im Browser: „mag ich" ist etwas anderes als
    // „will ich noch sehen" — und soll nicht hinter der Merkliste stecken.
    Favorites(R.string.favoriten, Icons.Filled.Favorite),
    Profile(R.string.profil, Icons.Filled.Person);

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
    /** Die Suche, und was dahinter liegt: alles mit einer Person, ein Genre. */
    data object Suche : Ziel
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
                Ziel.Suche -> "suche:"
                is Ziel.Person -> "person:" + it.name
                is Ziel.Genre -> "genre:" + it.name
                Ziel.Neuigkeiten -> "neuigkeiten:"
                Ziel.Wuensche -> "wuensche:"
                Ziel.FernseherAnmelden -> "fernseher:"
                Ziel.Sperre -> "sperre:"
                Ziel.Downloads -> "downloads:"
                Ziel.Drittsoftware -> "drittsoftware:"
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
                "suche" -> Ziel.Suche
                "person" -> Ziel.Person(wert)
                "genre" -> Ziel.Genre(wert)
                "neuigkeiten" -> Ziel.Neuigkeiten
                "wuensche" -> Ziel.Wuensche
                "fernseher" -> Ziel.FernseherAnmelden
                "sperre" -> Ziel.Sperre
                "downloads" -> Ziel.Downloads
                "drittsoftware" -> Ziel.Drittsoftware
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

/** Die Ansichten im Reiter Merkliste. */
private object MerkAnsicht {
    const val MERKLISTE = 0
    const val GESEHEN = 1
    const val LISTEN = 2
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
    var merkAnsicht by rememberSaveable { mutableStateOf(MerkAnsicht.MERKLISTE) }
    // Genre, Sortierung und Buchstabe der Raster — sie bleiben, wenn man
    // von einem Titel zurückkommt.
    // Die Sortierung kommt beim ersten Mal aus dem Profil.
    var filmWahl by rememberSaveable(stateSaver = RasterWahlSaver) {
        mutableStateOf(RasterWahl.aus(model.me?.prefs, "movie"))
    }
    var serienWahl by rememberSaveable(stateSaver = RasterWahlSaver) {
        mutableStateOf(RasterWahl.aus(model.me?.prefs, "series"))
    }
    // Favoriten: Filme oder Serien, wie im Browser getrennt.
    var favoritenSerien by rememberSaveable { mutableStateOf(false) }

    // Die Scrollstellen der Reiter leben hier, nicht in den Ansichten: die
    // verschwinden, sobald eine Titelseite darüber aufgeht, und kämen sonst
    // oben wieder an. Vor jedem frühen return, damit sie auch den Player
    // überstehen.
    val heimListe = rememberLazyListState()
    val filmRaster = rememberLazyGridState()
    val serienRaster = rememberLazyGridState()
    val merkRaster = rememberLazyGridState()
    val favRaster = rememberLazyGridState()
    // Und alles, was die Reiter sonst über rememberSaveable merken (etwa die
    // waagrechten Reihen der Startseite), hebt dieser Halter je Reiter auf.
    val halter = androidx.compose.runtime.saveable.rememberSaveableStateHolder()

    // Der Zähler der Neuigkeiten hängt an /me — gelesen über den Zustand,
    // damit der Punkt verschwindet, sobald die Liste offen war.
    val stage by model.stage.collectAsStateWithLifecycle()
    val ungelesen = (stage as? Stage.SignedIn)?.me?.neuigkeiten ?: 0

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

    when (val oben = stapel.lastOrNull()) {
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
            return
        }
        is Ziel.ReiheOffen -> {
            Rand {
                ReiheScreen(model, oben.id, onBack = { zurueck() }, onOpen = titelOeffnen,
                            onPlay = { model.abspielen = Abspielen(it) })
            }
            return
        }
        is Ziel.SammlungOffen -> {
            Rand {
                SammlungScreen(model, oben.id, onBack = { zurueck() }, onOpen = titelOeffnen)
            }
            return
        }
        is Ziel.ListeOffen -> {
            Rand {
                ListeScreen(model, oben.id, onBack = { zurueck() }, onOpen = titelOeffnen,
                            onPlay = { name, eintraege, n ->
                                model.abspielen = Abspielen(n.titel, eintraege, n.index, listenName = name)
                            })
            }
            return
        }
        Ziel.Suche -> {
            Rand {
                SuchScreen(model, onBack = { zurueck() }, onOpen = titelOeffnen,
                           onPerson = { oeffnen(Ziel.Person(it)) },
                           onGenre = { oeffnen(Ziel.Genre(it)) },
                           onReihe = { oeffnen(Ziel.ReiheOffen(it.id)) },
                           onSammlung = { oeffnen(Ziel.SammlungOffen(it.id)) })
            }
            return
        }
        is Ziel.Person -> {
            Rand {
                PersonScreen(model, oben.name, onBack = { zurueck() }, onOpen = titelOeffnen)
            }
            return
        }
        is Ziel.Genre -> {
            Rand {
                GenreScreen(model, oben.name, onBack = { zurueck() }, onOpen = titelOeffnen)
            }
            return
        }
        Ziel.Neuigkeiten -> {
            Rand {
                NeuigkeitenScreen(model, onBack = { zurueck() },
                                  onOpen = { oeffnen(Ziel.Titel(it)) })
            }
            return
        }
        Ziel.Wuensche -> {
            Rand {
                WuenscheScreen(model, onBack = { zurueck() }, onOpen = { oeffnen(Ziel.Titel(it)) })
            }
            return
        }
        Ziel.FernseherAnmelden -> {
            Rand {
                FernseherAnmeldenScreen(model, onBack = { zurueck() })
            }
            return
        }
        Ziel.Sperre -> {
            Rand {
                SperreScreen(model, onBack = { zurueck() })
            }
            return
        }
        Ziel.Downloads -> {
            Rand {
                DownloadsScreen(model, onBack = { zurueck() },
                                onPlay = { model.offline = it })
            }
            return
        }
        Ziel.Drittsoftware -> {
            Rand {
                DrittsoftwareScreen(onBack = { zurueck() })
            }
            return
        }
        null -> Unit
    }

    val inhalt: @Composable () -> Unit = {
        val suchen = { oeffnen(Ziel.Suche) }
        val neuigkeiten = { oeffnen(Ziel.Neuigkeiten) }
        // Beim Wechsel des Reiters kurz überblenden statt hart zu schneiden
        // (Material: „fade through" für die untere Leiste). Jeder Reiter
        // behält dabei seinen eigenen gemerkten Zustand.
        androidx.compose.animation.Crossfade(targetState = tab,
            animationSpec = androidx.compose.animation.core.tween(180), label = "reiter") { reiter ->
        halter.SaveableStateProvider(reiter.name) {
        when (reiter) {
            Tab.Home -> HomeScreen(model, heimListe, { oeffnen(serieVon(it)) }, suchen, ungelesen, neuigkeiten,
                onReihe = { oeffnen(Ziel.ReiheOffen(it.id)) },
                onReihen = { tab = Tab.Movies; reihenZeigen = true },
                onPlay = { model.abspielen = it })
            // Filmreihen gehören zu den Filmen, Listen zur Merkliste —
            // die untere Leiste hat schon sechs Reiter, ein siebter
            // würde zu eng. Oben im Reiter wählt man die Ansicht.
            Tab.Movies -> Column {
                Umschalter(tx(R.string.alle_filme), tx(R.string.filmreihen), reihenZeigen) { reihenZeigen = it }
                Box(Modifier.fillMaxSize()) {
                    if (reihenZeigen) {
                        ReihenScreen(model, onSammlung = { oeffnen(Ziel.SammlungOffen(it.id)) }) {
                            oeffnen(Ziel.ReiheOffen(it.id))
                        }
                    } else {
                        BrowseScreen(model, "movie", filmRaster, filmWahl,
                                     { sortierungMerken(model, "movie", filmWahl, it); filmWahl = it }, titelOeffnen, suchen)
                    }
                }
            }
            Tab.Series -> BrowseScreen(model, "series", serienRaster, serienWahl,
                                       { sortierungMerken(model, "series", serienWahl, it); serienWahl = it },
                                       titelOeffnen, suchen)
            // Merkliste, Gesehen und Listen in einem Reiter — eine Wahl
            // oben, nicht zwei ineinander. Die Favoriten haben ihren
            // eigenen Reiter, wie im Browser.
            Tab.Watchlist -> Column {
                Dreiwahl(listOf(tx(R.string.merkliste), tx(R.string.gesehen), tx(R.string.listen)), merkAnsicht) { merkAnsicht = it }
                Box(Modifier.fillMaxSize()) {
                    when (merkAnsicht) {
                        MerkAnsicht.LISTEN -> ListenScreen(model) { oeffnen(Ziel.ListeOffen(it)) }
                        MerkAnsicht.GESEHEN -> WatchlistScreen(model, "gesehen", merkRaster, titelOeffnen) {
                            tab = Tab.Movies; reihenZeigen = false
                        }
                        else -> WatchlistScreen(model, "merkliste", merkRaster, titelOeffnen) {
                            tab = Tab.Movies; reihenZeigen = false
                        }
                    }
                }
            }
            Tab.Favorites -> FavoritenScreen(model, favRaster, favoritenSerien, { favoritenSerien = it }, titelOeffnen)
            Tab.Profile -> ProfileScreen(
                model,
                onNeuigkeiten = neuigkeiten,
                onReihen = { tab = Tab.Movies; reihenZeigen = true },
                onListen = { tab = Tab.Watchlist; merkAnsicht = MerkAnsicht.LISTEN },
                onFavoriten = { tab = Tab.Favorites },
                onWuensche = { oeffnen(Ziel.Wuensche) },
                onFernseher = { oeffnen(Ziel.FernseherAnmelden) },
                onSperre = { oeffnen(Ziel.Sperre) },
                onDownloads = { oeffnen(Ziel.Downloads) },
                onDrittsoftware = { oeffnen(Ziel.Drittsoftware) },
            )
        }
        }
        }
    }

    // Auf dem Tablet quer gehört die Navigation an den Rand, wie bei jeder
    // Android-App mit viel Platz; auf dem Telefon nach unten, zum Daumen.
    //
    // Ränder: Systemleisten und Kamera-Aussparung. Seit Android 15 zeichnet
    // jede App von Rand zu Rand, und Android 16 lässt sich auf grossen
    // Bildschirmen die Ausrichtung nicht mehr vorschreiben — quer liegt die
    // Aussparung dann seitlich und gehört mit zum Rand. Die Tastatur nicht:
    // sie schöbe sonst die Leiste mit hoch.
    val sicher = WindowInsets.systemBars.union(WindowInsets.displayCutout)
    BoxWithConstraints(Modifier.fillMaxSize()) {
        val breit = maxWidth >= 840.dp
        if (breit) {
            Row(Modifier.fillMaxSize().background(Bobcine.background)) {
                // Die Leiste nimmt den Rand links; der Inhalt nur, was
                // rechts, oben und unten übrig bleibt — sonst zählte der
                // linke Rand doppelt.
                NavigationRail(containerColor = Color(0xFF101014),
                               windowInsets = sicher.only(WindowInsetsSides.Vertical + WindowInsetsSides.Start),
                               modifier = Modifier.fillMaxHeight()) {
                    Spacer(Modifier.height(12.dp))
                    Tab.entries.forEach { entry ->
                        NavigationRailItem(
                            selected = tab == entry,
                            onClick = { tab = entry },
                            icon = { TabSymbol(entry, ungelesen) },
                            label = { Text(entry.title, fontSize = 12.sp) },
                            colors = NavigationRailItemDefaults.colors(
                                selectedIconColor = Bobcine.label,
                                selectedTextColor = Bobcine.label,
                                unselectedIconColor = Bobcine.label3,
                                unselectedTextColor = Bobcine.label3,
                                indicatorColor = Bobcine.fill,
                            ),
                        )
                    }
                }
                Box(Modifier.weight(1f).fillMaxHeight()
                        .windowInsetsPadding(sicher.only(WindowInsetsSides.Vertical + WindowInsetsSides.End))) { inhalt() }
            }
        } else {
            Scaffold(
                containerColor = Bobcine.background,
                contentWindowInsets = sicher,
                bottomBar = {
                    NavigationBar(containerColor = Color(0xFF101014),
                                  windowInsets = sicher.only(WindowInsetsSides.Horizontal + WindowInsetsSides.Bottom)) {
                        Tab.entries.forEach { entry ->
                            NavigationBarItem(
                                selected = tab == entry,
                                onClick = { tab = entry },
                                icon = { TabSymbol(entry, ungelesen) },
                                label = { Text(entry.title, fontSize = 11.sp, maxLines = 1) },
                                colors = NavigationBarItemDefaults.colors(
                                    selectedIconColor = Bobcine.label,
                                    selectedTextColor = Bobcine.label,
                                    unselectedIconColor = Bobcine.label3,
                                    unselectedTextColor = Bobcine.label3,
                                    indicatorColor = Bobcine.fill,
                                ),
                            )
                        }
                    }
                },
            ) { padding ->
                Box(Modifier.padding(padding)) { inhalt() }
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
    Box(Modifier.fillMaxSize().windowInsetsPadding(WindowInsets.safeDrawing)) { inhalt() }
}

/** Das Symbol eines Reiters — am Profil mit Punkt, wenn Neuigkeiten ungelesen sind. */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
private fun TabSymbol(entry: Tab, ungelesen: Int) {
    if (entry == Tab.Profile && ungelesen > 0) {
        BadgedBox(badge = { Badge(containerColor = Color(0xFFFF453A)) }) {
            Icon(entry.icon, entry.title)
        }
    } else {
        Icon(entry.icon, entry.title)
    }
}

/**
 * Zwei Ansichten innerhalb eines Reiters. [zweite] ist true, wenn die
 * rechte gewählt ist.
 */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
private fun Umschalter(links: String, rechts: String, zweite: Boolean,
                       onChange: (Boolean) -> Unit) {
    Row(
        Modifier.fillMaxWidth().padding(start = 16.dp, end = 16.dp, top = 8.dp),
        horizontalArrangement = Arrangement.spacedBy(8.dp),
    ) {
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

/** Wie [Umschalter], nur mit mehr als zwei Ansichten — [gewaehlt] ist die Stelle. */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
private fun Dreiwahl(namen: List<String>, gewaehlt: Int, onChange: (Int) -> Unit) {
    Row(
        Modifier.fillMaxWidth().padding(start = 16.dp, end = 16.dp, top = 8.dp),
        horizontalArrangement = Arrangement.spacedBy(8.dp),
    ) {
        namen.forEachIndexed { i, text ->
            FilterChip(
                selected = gewaehlt == i,
                onClick = { onChange(i) },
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
 * Die Startseite: oben ein Vorschlag gross ([Startvorschlag] — ein Film
 * oder eine Serie, noch nicht angefangen, wie im Browser; ohne passenden
 * der erste Titel), darunter alle Reihen, die
 * der Server schickt, in seiner Reihenfolge — „Weiterschauen", „Neu
 * dazugekommen", Genres, „Zufällig" und was noch kommt. Nach der ersten
 * Reihe stehen die Filmreihen, wie im Browser. Kein Schlüssel ist hier
 * fest verdrahtet: eine neue Reihe auf dem Server steht ohne neue App da.
 *
 * Was zuletzt da war, hält das ViewModel: Kommt man von einem Titel zurück,
 * steht die Seite gleich wieder an derselben Stelle und wird nur still
 * aufgefrischt — etwa „Weiterschauen" nach einem Film.
 *
 * Bewegte Vorschau gibt es hier nicht — auf dem Telefon wäre es Akku für
 * nichts. Die läuft nur am Fernseher.
 */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
private fun HomeScreen(model: BobcineViewModel, liste: androidx.compose.foundation.lazy.LazyListState,
                       onOpen: (Item) -> Unit, onSearch: () -> Unit,
                       ungelesen: Int, onNeuigkeiten: () -> Unit,
                       onReihe: (Reihe) -> Unit, onReihen: () -> Unit,
                       onPlay: (Abspielen) -> Unit) {
    val vorher = model.startseite
    var rows by remember { mutableStateOf(vorher?.reihen ?: emptyList()) }
    var reihen by remember { mutableStateOf(vorher?.filmreihen ?: emptyList()) }
    var loading by remember { mutableStateOf(vorher == null) }
    var fehler by remember { mutableStateOf<String?>(null) }
    var versuch by remember { mutableStateOf(0) }
    // Herunterziehen lädt neu — wie in jeder anderen Streaming-App.
    var zieht by remember { mutableStateOf(false) }
    val scope = rememberCoroutineScope()
    val meldungen = remember { SnackbarHostState() }

    LaunchedEffect(versuch) {
        val antwort = model.abfragen { it.home() }
        antwort.wert?.let { rows = it }
        // Ein Fehler zählt nur, wenn noch nichts da ist — sonst bleibt die
        // Seite, wie sie war, statt unter einer Meldung zu verschwinden.
        fehler = if (rows.isEmpty()) antwort.fehler else null
        loading = false
        // Reihen sind eine Zugabe: klappt das nicht, bleibt die Startseite stehen.
        withContext(Dispatchers.IO) { oderNull { model.client.collectionsStartseite() } }?.let { reihen = it }
        if (antwort.wert != null) model.startseite = Startseite(rows, reihen)
        // Den Zähler der Neuigkeiten nebenbei auffrischen, wie der Browser.
        model.refreshMe()
        zieht = false
    }

    val gefuellt = rows.filter { it.items.isNotEmpty() }
    // Der Vorschlag bleibt, solange die App läuft und er noch passt — auch
    // wenn die Seite still neu lädt. Ohne passenden Titel der erste.
    val vorschlag = remember(rows) { Startvorschlag.waehlen(rows) }
    val erster = vorschlag?.item ?: gefuellt.firstOrNull()?.items?.firstOrNull()

    /**
     * Eine Karte aus „Weiterschauen" nehmen — wie das × im Browser: sofort
     * weg, die Seite lädt neu (oben stand oft genau dieser Titel), und die
     * Meldung bietet „Rückgängig" an.
     */
    fun ausWeiterschauen(item: Item) {
        scope.launch {
            model.abfragen { it.weiterAusblenden(item.id) }.fehler?.let {
                meldungen.showSnackbar(it)
                return@launch
            }
            rows = HomeRow.ohneWeiter(rows, item.id)
            versuch++
            val antwort = meldungen.showSnackbar(
                tx(R.string.aus_weiterschauen_entfernt, item.kartenTitel),
                actionLabel = tx(R.string.rueckgaengig),
                withDismissAction = false,
                duration = SnackbarDuration.Short)
            if (antwort == SnackbarResult.ActionPerformed) {
                model.abfragen { it.weiterEinblenden(item.id) }.fehler?.let { meldungen.showSnackbar(it) }
                versuch++
            }
        }
    }

    PullToRefreshBox(isRefreshing = zieht, onRefresh = { zieht = true; versuch++ },
                     modifier = Modifier.fillMaxSize()) {
    LazyColumn(state = liste, contentPadding = PaddingValues(bottom = 16.dp)) {
        item(key = "bobcine:suche") {
            Row(Modifier.padding(start = 16.dp, end = 8.dp, top = 16.dp, bottom = 14.dp),
                verticalAlignment = Alignment.CenterVertically) {
                SuchLeiste(onSearch, Modifier.weight(1f))
                IconButton(onClick = onNeuigkeiten) {
                    if (ungelesen > 0) {
                        BadgedBox(badge = {
                            Badge(containerColor = Color(0xFFFF453A), contentColor = Color.White) {
                                Text(if (ungelesen > 9) "9+" else ungelesen.toString())
                            }
                        }) { Icon(Icons.Filled.Notifications, tx(R.string.neuigkeiten_x_ungelesen, ungelesen)) }
                    } else {
                        Icon(Icons.Outlined.Notifications, tx(R.string.neuigkeiten), tint = Bobcine.label2)
                    }
                }
            }
        }
        if (erster != null) {
            item(key = "bobcine:hero") {
                // „Ansehen" spielt ab, wie im Browser — bei einer Serie die
                // Folge, an der man ist. Ein Tipp aufs Bild führt zur Titelseite
                // (bei einer Folge zur Serie), beim Vorschlag auch „Mehr Infos".
                Hero(model, erster, quelle = vorschlag?.quelle, onClick = { onOpen(erster) }, onAnsehen = {
                    if (erster.kind == "series") {
                        scope.launch {
                            model.fetch { c -> Abspielfolge(c).naechstesInListe(listOf(erster), 0) }
                                ?.let { onPlay(Abspielen(it.titel)) } ?: onOpen(erster)
                        }
                    } else {
                        onPlay(Abspielen(erster))
                    }
                })
            }
        }
        // Doppelte Titel in einer Reihe würden die Schlüssel der Liste
        // sprengen — „Zufällig" ist dafür nicht gefeit.
        gefuellt.forEachIndexed { i, row ->
            item(key = "reihe:" + row.key) {
                // In „Weiterschauen" lässt sich eine Karte lange drücken: „Aus
                // „Weiterschauen" entfernen" — das × des Browsers.
                Reihenzeile(model, row.title, row.items, onOpen,
                            onEntfernen = { t: Item -> ausWeiterschauen(t) }.takeIf { row.key == HomeRow.WEITERSCHAUEN })
            }
            if (i == HomeRow.vorDenFilmreihen(gefuellt) - 1 && reihen.isNotEmpty()) {
                item(key = "bobcine:filmreihen") {
                    Column(Modifier.padding(bottom = 22.dp)) {
                        Row(Modifier.padding(start = 16.dp, bottom = 10.dp).clickableRow(onReihen),
                            verticalAlignment = Alignment.CenterVertically) {
                            Text(tx(R.string.filmreihen), fontSize = 18.sp, fontWeight = FontWeight.SemiBold)
                            Text("  ›", fontSize = 18.sp, color = Bobcine.label2)
                        }
                        LazyRow(
                            contentPadding = PaddingValues(horizontal = 16.dp),
                            horizontalArrangement = Arrangement.spacedBy(14.dp),
                        ) {
                            items(reihen.take(12), key = { it.id }) { r -> ReiheKarte(model, r) { onReihe(r) } }
                        }
                    }
                }
            }
        }
    }
    StateOverlay(loading && rows.isEmpty(), fehler, gefuellt.isEmpty() && !loading && fehler == null,
        if (model.isAdmin) tx(R.string.noch_nichts_da_lege_im)
        else tx(R.string.noch_nichts_da_sobald_der),
        onRetry = { loading = true; fehler = null; versuch++ })
    SnackbarHost(meldungen, Modifier.align(Alignment.BottomCenter).padding(horizontal = 12.dp, vertical = 8.dp))
    }
}

/**
 * Der Titel gross oben: Bild, Name, eine Zeile, der Anfang der Beschreibung.
 * Beim Vorschlag ([quelle] gesetzt) wie im Browser darüber klein die Reihe,
 * aus der er kommt („Für dich"), statt des Namens der Schriftzug, wenn es
 * einen gibt, und neben „Ansehen" noch „Mehr Infos".
 */
@Composable
private fun Hero(model: BobcineViewModel, item: Item, quelle: String? = null,
                 onClick: () -> Unit, onAnsehen: () -> Unit) {
    // Die Höhe: 16:9 zur Breite — aber quer (Telefon oder Tablet) nie mehr
    // als knapp zwei Drittel des Bildschirms, sonst füllte das Bild alles
    // und die Reihen begannen erst nach dem Scrollen; und nie so flach, dass
    // Name, Zeile und Knöpfe über den Bildrand hinausragen.
    val bildschirm = androidx.compose.ui.platform.LocalConfiguration.current.screenHeightDp.dp
    BoxWithConstraints(Modifier.fillMaxWidth().padding(horizontal = 16.dp).padding(bottom = 22.dp)
            .clickableRow(onClick)) {
        val hoehe = (maxWidth * 9f / 16f).coerceAtMost(bildschirm * 0.62f).coerceAtLeast(220.dp)
        Artwork(model.client.wideUrl(item), item.title,
                Modifier.fillMaxWidth().height(hoehe))
        Box(Modifier.matchParentSize().clip(androidx.compose.foundation.shape.RoundedCornerShape(Bobcine.corner))
                .background(androidx.compose.ui.graphics.Brush.verticalGradient(
                    listOf(Color.Transparent, Color(0xE6050507)))))
        Column(Modifier.align(Alignment.BottomStart).padding(16.dp)) {
            if (!quelle.isNullOrBlank()) {
                Text(quelle, color = Bobcine.label2, fontSize = 13.sp, fontWeight = FontWeight.SemiBold,
                     maxLines = 1, overflow = TextOverflow.Ellipsis)
                Spacer(Modifier.height(4.dp))
            }
            // Der Schriftzug, wenn es einen gibt — lädt er nicht, steht der Name da.
            var logoKaputt by remember(item.id) { mutableStateOf(false) }
            val logo = if (quelle != null && !logoKaputt) model.client.logoUrl(item) else null
            if (logo != null) {
                coil.compose.AsyncImage(
                    model = logo, contentDescription = item.title,
                    contentScale = androidx.compose.ui.layout.ContentScale.Fit,
                    alignment = Alignment.BottomStart,
                    onError = { logoKaputt = true },
                    // Feste Fläche (siehe TV): sonst zeichnete der Bildlader
                    // den Schriftzug grösser als seinen Platz und schnitt ihn ab.
                    modifier = Modifier.padding(bottom = 6.dp).size(width = 240.dp, height = 64.dp))
            } else {
                Text(item.kartenTitel, fontSize = 26.sp, fontWeight = FontWeight.Bold, maxLines = 2,
                     overflow = TextOverflow.Ellipsis)
            }
            val zeile = item.folgenUnterzeile ?: buildList {
                item.jahresText?.let { add(it) }
                item.runtimeMs?.takeIf { it > 0 }?.let { add(Item.duration(it)) }
                if (item.genres.isNotEmpty()) add(item.genres.take(2).joinToString(" · "))
                Titelseite.kachelNote(item)?.let { add(it) }
            }.joinToString(" · ")
            if (zeile.isNotEmpty()) Text(zeile, color = Bobcine.label2, fontSize = 13.sp)
            item.overview?.takeIf { it.isNotBlank() }?.let {
                Spacer(Modifier.height(6.dp))
                Text(it, color = Bobcine.label2, fontSize = 13.sp, maxLines = 2,
                     overflow = TextOverflow.Ellipsis)
            }
            Spacer(Modifier.height(12.dp))
            Row(horizontalArrangement = Arrangement.spacedBy(10.dp), verticalAlignment = Alignment.CenterVertically) {
                PrimaryButton(when {
                    item.kind == "series" -> Titelseite.serienText(item)
                    item.naechsteFolge -> tx(R.string.ansehen)
                    else -> Titelseite.abspielText(item)
                }, onClick = onAnsehen)
                if (quelle != null) QuietButton(tx(R.string.mehr_infos), onClick = onClick)
            }
        }
    }
}

/** Eine Reihe von Postern mit Überschrift — auf der Startseite und der Titelseite. */
@Composable
fun Reihenzeile(model: BobcineViewModel, titel: String, eintraege: List<Item>,
                onOpen: (Item) -> Unit, hier: String? = null,
                onEntfernen: ((Item) -> Unit)? = null) {
    Column(Modifier.padding(bottom = 22.dp)) {
        Text(titel, fontSize = 18.sp, fontWeight = FontWeight.SemiBold,
             modifier = Modifier.padding(start = 16.dp, bottom = 10.dp))
        LazyRow(
            contentPadding = PaddingValues(horizontal = 16.dp),
            horizontalArrangement = Arrangement.spacedBy(14.dp),
        ) {
            items(eintraege.distinctBy { it.id }, key = { it.id }) { item ->
                PosterCard(model, item, onOpen, hervorgehoben = item.id == hier,
                           onEntfernen = onEntfernen?.let { weg -> { weg(item) } })
            }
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
                         onOpen: (Item) -> Unit, onSearch: () -> Unit) {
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
        scope.launch {
            val n = model.fetch { holen(it, offset = s.naechsterOffset, seed = s.seed) }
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

    val items = seite?.items ?: emptyList()
    Column {
        // Die Suche hat ihre eigene Seite — mit Personen, Genres und der
        // Deutung der Eingabe. Hier steht nur der Einstieg dorthin.
        SuchLeiste(onSearch, Modifier.padding(horizontal = 16.dp, vertical = 8.dp))
        KartenRaster {
        LazyVerticalGrid(
            columns = GridCells.Adaptive(Bobcine.posterWidth),
            state = raster,
            contentPadding = PaddingValues(16.dp),
            horizontalArrangement = Arrangement.spacedBy(14.dp),
            verticalArrangement = Arrangement.spacedBy(18.dp),
        ) {
            item(span = { androidx.compose.foundation.lazy.grid.GridItemSpan(maxLineSpan) },
                 key = "bobcine:kopf") {
                Column {
                    Text(if (kind == "movie") tx(R.string.filme) else tx(R.string.serien),
                         fontSize = 28.sp, fontWeight = FontWeight.Bold)
                    seite?.let { Text(it.zeile(genre), color = Bobcine.label2, fontSize = 14.sp) }
                    if (genres.isNotEmpty()) {
                        Spacer(Modifier.height(12.dp))
                        // Ein anderes Genre: der Buchstabe gilt dort womöglich nicht.
                        GenreKnoepfe(genres, genre) { waehlen(wahl.copy(genre = it, buchstabe = null)) }
                    }
                    Spacer(Modifier.height(8.dp))
                    SortierKnoepfe(kind, wahl,
                        onWahl = { waehlen(wahl.copy(sortierung = it, absteigend = it.vorgabeAbsteigend, buchstabe = null)) },
                        onRichtung = {
                            waehlen(if (wahl.sortierung == Sortierung.ZUFALL) wahl.copy(mischung = wahl.mischung + 1)
                                    else wahl.copy(absteigend = !wahl.absteigend, buchstabe = null))
                        })
                    if (wahl.sortierung.mitLeiste) {
                        Spacer(Modifier.height(8.dp))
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
                    Box(Modifier.fillMaxWidth().padding(20.dp), Alignment.Center) {
                        CircularProgressIndicator(color = Bobcine.label2, strokeWidth = 2.dp,
                                                  modifier = Modifier.size(22.dp))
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
 * Die Richtung vorn — „Aufsteigend"/„Absteigend", bei „Zufällig" „Neu
 * mischen" —, dahinter die Sortierungen zum Wischen, wie im Browser.
 */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
private fun SortierKnoepfe(kind: String, wahl: RasterWahl, onWahl: (Sortierung) -> Unit, onRichtung: () -> Unit) {
    LazyRow(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
        item(key = "bobcine:richtung") {
            AssistChip(onClick = onRichtung,
                       label = { Text(if (wahl.sortierung == Sortierung.ZUFALL) Sortierung.neuMischen
                                      else Sortierung.richtung(wahl.absteigend)) },
                       colors = AssistChipDefaults.assistChipColors(labelColor = Bobcine.label))
        }
        items(Sortierung.faelle(kind), key = { it.schluessel }) { s ->
            FilterChip(selected = wahl.sortierung == s, onClick = { onWahl(s) },
                       label = { Text(s.titel(kind)) },
                       colors = FilterChipDefaults.filterChipColors(
                           labelColor = Bobcine.label2, selectedContainerColor = Bobcine.fill,
                           selectedLabelColor = Bobcine.label))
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
    LazyRow(horizontalArrangement = Arrangement.spacedBy(2.dp)) {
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
    LazyRow(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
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

/**
 * Merkliste oder Gesehen — welche, wählt der Reiter oben ([liste] ist
 * „merkliste" oder „gesehen"). Der Server filtert und ordnet: nur die
 * eigene Liste, auch was weit hinten in der Mediathek steht.
 */
@Composable
private fun WatchlistScreen(model: BobcineViewModel, liste: String,
                            raster: androidx.compose.foundation.lazy.grid.LazyGridState,
                            onOpen: (Item) -> Unit, onFilme: () -> Unit) {
    var items by remember(liste) { mutableStateOf<List<Item>>(emptyList()) }
    var loading by remember(liste) { mutableStateOf(true) }
    var fehler by remember(liste) { mutableStateOf<String?>(null) }
    var versuch by remember(liste) { mutableStateOf(0) }

    LaunchedEffect(liste, versuch) {
        loading = true
        val antwort = model.abfragen { it.listeGanz(liste) }
        antwort.wert?.let { items = it.items }
        fehler = antwort.fehler
        loading = false
    }

    KartenRaster {
    LazyVerticalGrid(
        columns = GridCells.Adaptive(Bobcine.posterWidth),
        state = raster,
        contentPadding = PaddingValues(16.dp),
        horizontalArrangement = Arrangement.spacedBy(14.dp),
        verticalArrangement = Arrangement.spacedBy(18.dp),
    ) {
        item(span = { androidx.compose.foundation.lazy.grid.GridItemSpan(maxLineSpan) }) {
            Text(if (liste == "gesehen") tx(R.string.fertig_geschaut_zuletzt_beendetes_zuerst)
                 else tx(R.string.nur_du_siehst_diese_liste), color = Bobcine.label2, fontSize = 14.sp)
        }
        items(items, key = { it.id }) { item -> PosterCard(model, item, onOpen) }
    }
    }
    when {
        // Ein Fehler ist kein leere Liste: „Noch nichts gemerkt" wäre hier gelogen.
        fehler != null && items.isEmpty() ->
            StateOverlay(false, fehler, onRetry = { fehler = null; versuch++ })
        !loading && items.isEmpty() -> Column(Modifier.fillMaxSize().padding(32.dp),
                verticalArrangement = Arrangement.Center,
                horizontalAlignment = Alignment.CenterHorizontally) {
            if (liste == "gesehen") {
                Text(tx(R.string.noch_nichts_zu_ende_geschaut),
                     color = Bobcine.label2, textAlign = androidx.compose.ui.text.style.TextAlign.Center)
            } else {
                Text(tx(R.string.noch_nichts_gemerkt_auf_einer),
                     color = Bobcine.label2, textAlign = androidx.compose.ui.text.style.TextAlign.Center)
                Spacer(Modifier.height(18.dp))
                PrimaryButton(tx(R.string.filme_ansehen), onClick = onFilme)
            }
        }
        else -> StateOverlay(loading && items.isEmpty(), null, false)
    }
}

/**
 * Die Favoriten: was mit dem Herz markiert ist, getrennt nach
 * Filmen und Serien wie im Browser. Nur das eigene Profil sieht sie.
 */
@Composable
private fun FavoritenScreen(model: BobcineViewModel,
                            raster: androidx.compose.foundation.lazy.grid.LazyGridState,
                            serien: Boolean, onSerien: (Boolean) -> Unit,
                            onOpen: (Item) -> Unit) {
    val kind = if (serien) "series" else "movie"
    var items by remember(kind) { mutableStateOf<List<Item>>(emptyList()) }
    var loading by remember(kind) { mutableStateOf(true) }
    var error by remember(kind) { mutableStateOf<String?>(null) }
    var versuch by remember(kind) { mutableStateOf(0) }

    LaunchedEffect(kind, versuch) {
        loading = true
        val antwort = model.abfragen { it.listeGanz("favoriten", kind) }
        antwort.wert?.let { items = it.items }
        error = antwort.fehler
        loading = false
    }

    Column {
        Umschalter(tx(R.string.filme), tx(R.string.serien), serien, onSerien)
        KartenRaster {
        LazyVerticalGrid(
            columns = GridCells.Adaptive(Bobcine.posterWidth),
            state = raster,
            contentPadding = PaddingValues(16.dp),
            horizontalArrangement = Arrangement.spacedBy(14.dp),
            verticalArrangement = Arrangement.spacedBy(18.dp),
        ) {
            item(span = { androidx.compose.foundation.lazy.grid.GridItemSpan(maxLineSpan) }) {
                Text(tx(R.string.nur_du_siehst_deine_favoriten), color = Bobcine.label2, fontSize = 14.sp)
            }
            items(items, key = { it.id }) { item -> PosterCard(model, item, onOpen) }
        }
        }
    }
    StateOverlay(loading && items.isEmpty(), error.takeIf { items.isEmpty() },
        items.isEmpty() && !loading && error == null,
        if (serien) tx(R.string.noch_keine_lieblingsserien_auf_einer)
        else tx(R.string.noch_keine_lieblingsfilme_auf_einer),
        onRetry = { error = null; versuch++ })
}

/** Ein Titel als Poster mit Namen darunter — überall gleich. */
@OptIn(androidx.compose.foundation.ExperimentalFoundationApi::class)
@Composable
fun PosterCard(model: BobcineViewModel, item: Item, onOpen: (Item) -> Unit,
               hervorgehoben: Boolean = false,
               // In „Weiterschauen": lange drücken öffnet ein Menü mit
               // „Aus „Weiterschauen" entfernen".
               onEntfernen: (() -> Unit)? = null) {
    var menue by remember { mutableStateOf(false) }
    val klick = if (onEntfernen == null) Modifier.clickableRow { onOpen(item) }
        else Modifier.combinedClickable(
            role = androidx.compose.ui.semantics.Role.Button,
            onLongClickLabel = tx(R.string.aus_weiterschauen_entfernen),
            onLongClick = { menue = true },
            onClick = { onOpen(item) })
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
                model.client.posterUrl(item), item.title,
                Modifier.kartenBild()
                    .then(if (hervorgehoben) Modifier.border(2.dp, Color.White,
                        androidx.compose.foundation.shape.RoundedCornerShape(Bobcine.corner)) else Modifier))
            // „Neu", „3 neue Folgen", 4K, HDR — oben über dem Bild.
            KartenAbzeichen(item, Modifier.align(Alignment.TopCenter))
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
        Text(item.kartenTitel, fontSize = 14.sp, maxLines = 1, overflow = TextOverflow.Ellipsis,
             fontWeight = if (hervorgehoben) FontWeight.SemiBold else FontWeight.Normal)
        Text(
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
