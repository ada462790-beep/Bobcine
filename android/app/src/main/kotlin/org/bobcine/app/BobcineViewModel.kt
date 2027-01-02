// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package org.bobcine.app

import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.lifecycle.ViewModel
import androidx.lifecycle.ViewModelProvider
import androidx.lifecycle.viewModelScope
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import org.bobcine.core.*

/**
 * Hält den Zustand für die Oberfläche.
 *
 * [SessionController] und [ApiClient] blockieren — das ist Absicht, so
 * bleiben sie ohne Android prüfbar. Hier werden sie in einen
 * Hintergrund-Zusammenhang gelegt; der Hauptfaden bleibt frei.
 */
class BobcineViewModel(private val store: Serverliste) : ViewModel() {

    private val controller = SessionController(store)
    val client: ApiClient get() = controller.client

    /** Ob das Gerät gerade am Mobilnetz hängt — die Activity weiss es. */
    var amMobilnetz: () -> Boolean by controller::amMobilnetz

    private val _stage = MutableStateFlow<Stage>(Stage.StartingUp)
    val stage: StateFlow<Stage> = _stage.asStateFlow()

    private val _error = MutableStateFlow<String?>(null)
    val error: StateFlow<String?> = _error.asStateFlow()

    /** Nach einem Zurücksetzen: der eigene Schutz wird festgelegt (zweimal
     *  eingeben). null: gewöhnliches Anmelden. */
    private val _neuerSchutz = MutableStateFlow<SessionController.NeuerSchutz?>(null)
    val neuerSchutz: StateFlow<SessionController.NeuerSchutz?> = _neuerSchutz.asStateFlow()

    private val _busy = MutableStateFlow(false)
    val busy: StateFlow<Boolean> = _busy.asStateFlow()

    /**
     * Ein Einladungscode aus einem Link, bis die Ansicht ihn abholt. Ein
     * Compose-Zustand, damit auch ein Link ankommt, während die App schon
     * läuft (onNewIntent) — vorher wurde der still übergangen.
     */
    var pendingInvite: String? by mutableStateOf(null)

    /** Ein Link „Neues Gerät" aus der Verwaltung, bis jemand zugestimmt hat. */
    var verbindungslink: org.bobcine.core.Verbindungslink? by mutableStateOf(null)

    /** Mit welchem Server sich die App nach einem Link gerade verbindet: Das darf unterwegs dauern, und man soll es sehen. */
    var linkVerbindet: String? by mutableStateOf(null)
        private set

    /** Ein Link zu einem Server, bei dem dieses Gerät schon angemeldet ist: Das sagt die App, statt still nichts zu tun. */
    var schonAngemeldet: Boolean by mutableStateOf(false)

    /**
     * Nach der Rückfrage: verbinden. Trägt der Link eine Einladung, geht danach
     * ihr Formular auf — aber nur beim Server aus dem Link. Scheitert das
     * Verbinden, ist der Code vergessen; er gehört keinem anderen Server.
     */
    fun linkOeffnen(l: org.bobcine.core.Verbindungslink) {
        pendingInvite = null
        linkVerbindet = l.name
        var ergebnis = SessionController.LinkErgebnis.GESCHEITERT
        run(danach = {
            linkVerbindet = null
            if (ergebnis != SessionController.LinkErgebnis.GESCHEITERT) {
                if (l.einladung != null) pendingInvite = l.einladung
                else schonAngemeldet = ergebnis == SessionController.LinkErgebnis.SCHON_ANGEMELDET
            }
        }) { ergebnis = controller.linkOeffnen(l) }
    }

    // ---------------------------------------------------------- Was offen ist

    /**
     * Was gerade abgespielt wird. Hier statt in der Ansicht, damit es eine
     * Neuzusammensetzung der Oberfläche übersteht.
     */
    var abspielen: Abspielen? by mutableStateOf(null)

    /** Was ohne Netz läuft — ein heruntergeladener Titel. */
    var offline: Heruntergeladen? by mutableStateOf(null)

    /**
     * Was die Startseite zuletzt gezeigt hat. Kommt man von einem Titel
     * zurück, steht sie sofort wieder da — samt Scrollstelle — und wird
     * nur still im Hintergrund aufgefrischt, statt leer neu zu laden.
     */
    var startseite: Startseite? = null

    /** Etwas im Hintergrund, das auch weiterläuft, wenn die Seite zugeht. */
    fun nebenbei(block: suspend () -> Unit) { viewModelScope.launch { block() } }

    // ---------------------------------------------------------- Chromecast

    /** Ob ein Chromecast verbunden ist — dann spielt „Abspielen" dort. */
    var castVerbunden: Boolean by mutableStateOf(false)

    /** Ob das, was in [abspielen] steht, gerade auf dem Chromecast läuft. */
    var aufCast: Boolean by mutableStateOf(false)

    /** „Hier abspielen" trotz Chromecast — gilt für den einen Titel. */
    var castAbgelehnt: Abspielen? by mutableStateOf(null)

    /** Wie der Chromecast den Server erreicht — oder warum nicht. Null: noch unbekannt. */
    var castAdresse: CastAdresse.Ergebnis? by mutableStateOf(null)
        private set
    private var castAdresseFuer: String? = null

    /** Einmal je Server ermitteln (löst dafür im Hintergrund einen Namen auf). */
    suspend fun castBasisErmitteln() {
        val url = client.baseUrl
        if (castAdresseFuer == url && castAdresse != null) return
        castAdresse = CastHilfe.basisErmitteln(url, client.festgenagelt)
        castAdresseFuer = url
    }

    suspend fun castBasis(): CastAdresse.Ergebnis? { castBasisErmitteln(); return castAdresse }

    /** Der Server kennt PUT /me/sperre nicht (404): der Punkt bleibt weg. */
    var sperreUnbekannt: Boolean by mutableStateOf(false)

    /** Die zuletzt geladenen Raster (Filme, Serien), je nach Wahl. */
    val raster = HashMap<String, Seite>()

    val me: Me? get() = (stage.value as? Stage.SignedIn)?.me
    /** Nur der Besitzer — für das, was der Server nur ihm erlaubt. */
    val isOwner: Boolean get() = me?.account?.isOwner == true
    /** Wer am Server verwalten darf — am Telefon die kleine Verwaltung
     *  (KleineVerwaltung.kt), alles Weitere am Computer. */
    val isAdmin: Boolean get() = me?.account?.isAdmin == true
    val serverVersion: String get() = controller.serverVersion
    /** Die Sprache für die Oberfläche: des Profils, sonst des Servers; null: keine Angabe. */
    val sprache: String? get() = controller.sprache
    val serverSprache: String? get() = controller.serverSprache
    val serverSprachen: List<Sprache> get() = controller.serverSprachen
    val hasFfmpeg: Boolean get() = controller.hasFfmpeg
    val license: String get() = controller.license

    override fun onCleared() {
        client.beiAbmeldung = null
        client.beiVerbindung = null
        super.onCleared()
    }

    /**
     * Weiter zur nächsten Stufe. Wer nicht mehr angemeldet ist, nimmt mit,
     * was die Seiten zuletzt zeigten — das nächste Profil soll nicht einen
     * Augenblick lang „Weiterschauen" des vorigen sehen.
     */
    private fun stufe(neu: Stage) {
        val vorher = me?.account?.id
        if (neu !is Stage.SignedIn || (vorher != null && vorher != neu.me.account.id)) {
            startseite = null
            ich = null
            raster.clear()
            _suchverlauf.value = emptyList()
            Startvorschlag.vergessen()
        }
        if (neu is Stage.SignedIn) antwortete(true)
        _stage.value = neu
    }

    private val abmeldeSperre = Any()

    /**
     * Der Server hat das Token zurückgewiesen. Blockiert (Abmelden spricht
     * noch mit dem Server) — nur im Hintergrund rufen. Mehrere 401 auf
     * einmal melden nur einmal ab: wer nicht mehr angemeldet ist, bleibt,
     * wo er ist.
     */
    private fun vomServerAbgemeldet() {
        synchronized(abmeldeSperre) {
            if (controller.stage !is Stage.SignedIn) return
            controller.signOut()
        }
        val danach = controller.stage
        viewModelScope.launch(Dispatchers.Main) { stufe(danach) }
    }

    /**
     * Zählt hoch, sobald ein eigenes Profilbild hochgeladen wurde — es
     * hängt als ?v= an der Bildadresse, damit nicht das alte aus dem
     * Zwischenspeicher kommt.
     */
    private val _avatarStand = MutableStateFlow(0L)
    val avatarStand: StateFlow<Long> = _avatarStand.asStateFlow()
    fun avatarGeaendert() { _avatarStand.value = System.currentTimeMillis() }

    /** Die Bildadresse zu einem Profil, falls es ein eigenes Bild hat. */
    fun profilbildUrl(accountId: String?, avatar: String?): String? =
        client.profilbildUrl(accountId, avatar, _avatarStand.value)

    fun useServer(address: String, fingerabdruck: String? = null) =
        run { controller.useServer(address, fingerabdruck) }
    fun chooseProfile(card: ProfileCard) = run { controller.chooseProfile(card) }
    fun unlock(card: ProfileCard, secret: String) = run { controller.unlock(card, secret) }
    /** Von unterwegs: Profilname und PIN oder Passwort statt der Auswahl. */
    fun unlockByName(name: String, secret: String) = run { controller.unlockByName(name, secret) }
    fun setUpOwner(name: String, password: String) = run { controller.setUpOwner(name, password) }
    fun redeemInvite(code: String, name: String, pin: String) =
        run { controller.redeemInvite(code, name, pin) }
    /** Eine Einladung einlösen — mit Passwort, PIN oder ohne, wie im Browser. */
    fun redeemInvite(code: String, name: String, lockKind: String, secret: String) =
        run { controller.redeemInvite(code, name, lockKind, secret) }
    /** Die Meldung von vorhin wegräumen — etwa beim Wechsel zwischen zwei Ansichten. */
    fun fehlerWeg() { _error.value = null }
    fun signOut() = run { controller.signOut() }
    fun refreshMe() = run { controller.refreshMe() }

    // ---------------------------------------------------------- Mehrere Server

    /** Die gespeicherten Server und der gewählte — fürs Profil und die Liste. */
    val server: List<GespeicherterServer> get() = controller.server
    val aktiverServer: GespeicherterServer? get() = controller.aktiverServer

    /** Über welchen Weg die App den Server gerade erreicht (Aussenweg):
     *  false zu Hause, true von aussen, null gerade gar nicht. */
    private val _ueberAussen = MutableStateFlow<Boolean?>(null)
    val ueberAussen: StateFlow<Boolean?> = _ueberAussen.asStateFlow()

    /** Die Adresse, über die gerade gesprochen wird — ohne http://. */
    val aktiveAdresseKurz: String? get() = controller.aktiveAdresseKurz

    private var netzArbeit: Job? = null

    /**
     * Das Netz hat gewechselt (WLAN ↔ mobil): zuerst wieder das Heimnetz,
     * sonst die Adresse von aussen. Mehrere Meldungen kurz hintereinander
     * zählen einmal; das neue Netz braucht einen Moment, bis es trägt.
     */
    fun netzGewechselt() {
        // Sofort: Muss der Server zu Hause den Beweis erbringen, geht bis
        // dahin kein Token mehr an die Adresse dort (SessionController).
        controller.netzWechselBeginnt()
        netzArbeit?.cancel()
        netzArbeit = viewModelScope.launch {
            delay(1_500)
            withContext(Dispatchers.IO) { controller.netzGewechselt() }
            _ueberAussen.value = controller.weg
            // Antwortete zu Hause etwas anderes: Liste mit Meldung oder
            // dessen Profilwahl.
            val s = controller.stage
            if (s !is Stage.SignedIn && _stage.value is Stage.SignedIn) stufe(s)
            else if (_serverWeg.value && controller.weg != null) antwortete(true)
            else if (_stage.value is Stage.ChoosingServer) stillVerbinden(warten = true)
        }
    }

    /** Der Server antwortet gerade nicht, obwohl jemand angemeldet ist. */
    private val _serverWeg = MutableStateFlow(false)
    val serverWeg: StateFlow<Boolean> = _serverWeg.asStateFlow()

    /** Wie oft er in dieser Sitzung wiederkam — daran laden Seiten neu. */
    private val _wiederDa = MutableStateFlow(0)
    val wiederDa: StateFlow<Int> = _wiederDa.asStateFlow()

    /** Was die letzte Anfrage über den Server sagt. Ist er weg, warten die
     *  nächsten kürzer: Dann steht jede Seite schnell da, statt zu laden. */
    private fun antwortete(ja: Boolean) {
        if (ja) {
            client.verbindungsfrist = org.bobcine.core.ApiClient.VERBINDUNGSFRIST
            if (_serverWeg.compareAndSet(expect = true, update = false)) _wiederDa.update { it + 1 }
        } else {
            client.verbindungsfrist = KURZE_FRIST
            _serverWeg.value = true
        }
    }

    /** Immer nur ein Versuch auf einmal; ein laufender ist auch einer. */
    private val suche = Mutex()

    /** Noch einmal einen Weg zum Server suchen, während die Seite stehen bleibt. */
    suspend fun wiederVerbinden(warten: Boolean = false) {
        if (warten) suche.lock() else if (!suche.tryLock()) return
        try {
            val da = withContext(Dispatchers.IO) { controller.wiederDa() }
            _ueberAussen.value = controller.weg
            if (da) antwortete(true)
        } finally {
            suche.unlock()
        }
    }

    /** Dasselbe, solange niemand drin ist: Klappt es, geht es gleich weiter. */
    suspend fun stillVerbinden(warten: Boolean = false) {
        if (_busy.value) return
        if (warten) suche.lock() else if (!suche.tryLock()) return
        try {
            val vorher = _stage.value as? Stage.ChoosingServer ?: return
            val id = vorher.unerreichbar?.id ?: return
            withContext(Dispatchers.IO) { controller.verbinden(id, geduldig = true) }
            // Wer inzwischen die Serverliste geöffnet oder etwas anderes
            // begonnen hat, wird nicht weggerissen.
            if (_stage.value !== vorher || _busy.value) return
            _ueberAussen.value = controller.weg
            stufe(controller.stage)
        } finally {
            suche.unlock()
        }
    }

    /** Eine Seite lädt schon auffällig lange: Ist der Server noch da? */
    suspend fun nachsehen() {
        if (_serverWeg.value || _stage.value !is Stage.SignedIn) return
        if (!withContext(Dispatchers.IO) { client.nimmtAb() } && _stage.value is Stage.SignedIn) antwortete(false)
    }

    /** Wieder ein Netz (WLAN an, Flugmodus aus) — ohne dass es gewechselt hätte. */
    fun netzDa() {
        viewModelScope.launch {
            delay(1_000)
            if (_serverWeg.value) wiederVerbinden(warten = true) else stillVerbinden(warten = true)
        }
    }

    fun angemeldetBei(id: String): Boolean = controller.serverliste?.angemeldet(id) == true

    /** „Server wechseln": zur Liste, ohne abzumelden. */
    fun serverWahl() = run { controller.serverWahl() }
    fun serverHinzufuegen() = run { controller.serverHinzufuegen() }
    fun verbinden(id: String) = run { controller.verbinden(id) }
    fun serverUmbenennen(id: String, name: String) = run { controller.serverUmbenennen(id, name) }
    /** [vorher]: was im Hintergrund noch dazugehört — die Downloads dieses Servers. */
    fun serverEntfernen(id: String, vorher: () -> Unit = {}) = run { vorher(); controller.serverEntfernen(id) }

    // ---------------------------------------------------------- Suchverlauf

    /** Was dieses Profil zuletzt gesucht hat — nur auf diesem Gerät ([Suchverlauf]). */
    private val _suchverlauf = MutableStateFlow<List<String>>(emptyList())
    val suchverlauf: StateFlow<List<String>> = _suchverlauf.asStateFlow()

    fun suchverlaufLaden() = verlaufAendern { it }
    fun sucheMerken(suche: String) = verlaufAendern { Suchverlauf.dazu(it, suche) }
    fun sucheVergessen(suche: String) = verlaufAendern { Suchverlauf.ohne(it, suche) }
    fun suchverlaufLeeren() = verlaufAendern { emptyList() }

    private fun verlaufAendern(wie: (List<String>) -> List<String>) {
        val server = aktiverServer?.id ?: return
        val konto = me?.account?.id ?: return
        viewModelScope.launch {
            _suchverlauf.value = withContext(Dispatchers.IO) {
                val alt = store.suchverlauf(server, konto)
                wie(alt).also { if (it != alt) store.suchverlaufSetzen(server, konto, it) }
            }
        }
    }

    // ---------------------------------------------------------- Ohne Server

    /**
     * Server und Profil, deren Downloads auch ohne Verbindung zu sehen sind:
     * das zuletzt angemeldete, solange das Gerät dort angemeldet ist.
     */
    val offlineKonto: DownloadKonto?
        get() {
            val s = store.aktiv?.id ?: return null
            return store.offlineKonto(s)?.let { DownloadKonto(it, s) }
        }

    /** Dasselbe für das angemeldete Profil. */
    val downloadKonto: DownloadKonto?
        get() {
            val s = aktiverServer?.id ?: return null
            return me?.account?.id?.let { DownloadKonto(it, s) }
        }

    /** Darf [konto] jetzt einen Download schauen (Bildschirmzeit)? Blockiert. */
    fun schauzeit(konto: String): Schauzeit = controller.schauzeit(konto)

    /** Was „Ich" zuletzt gezeigt hat — steht beim Zurückkommen gleich da. */
    var ich: IchDaten? = null

    // ---------------------------------------------------------- Mit Code

    /** Einen Code holen, den jemand an einem anderen Gerät freigibt. */
    suspend fun codeStarten(): Pair<AnmeldeCode?, String?> = withContext(Dispatchers.IO) {
        val c = controller.codeStarten()
        c to controller.lastError
    }

    /** Einmal nachfragen; ist er freigegeben, geht es in die Mediathek. */
    suspend fun codeNachfragen(geheim: String): CodeStand {
        val stand = withContext(Dispatchers.IO) { controller.codeNachfragen(geheim) }
        if (stand == CodeStand.ANGEMELDET) {
            stufe(controller.stage)
            _error.value = null
        }
        return stand
    }

    /**
     * Einen Fernseher anmelden: den Code freigeben, der dort steht. Zurück
     * kommt der Name des Geräts — oder null und die Meldung des Servers.
     */
    suspend fun fernseherAnmelden(code: String): Pair<String?, String?> = withContext(Dispatchers.IO) {
        val geraet = controller.codeFreigeben(code)
        geraet to controller.lastError
    }

    private fun run(danach: () -> Unit = {}, block: () -> Unit) {
        viewModelScope.launch {
            _busy.value = true
            withContext(Dispatchers.IO) { block() }
            _ueberAussen.value = controller.weg
            stufe(controller.stage)
            _error.value = controller.lastError
            _neuerSchutz.value = controller.neuerSchutz
            _busy.value = false
            danach()
        }
    }

    /**
     * Eine Abfrage im Hintergrund, mit Fehlerbehandlung an einer Stelle.
     * Gibt null zurück, wenn es schiefging — die Meldung steht dann in
     * [error].
     */
    suspend fun <T> fetch(block: (ApiClient) -> T): T? = withContext(Dispatchers.IO) {
        try {
            val result = block(client)
            withContext(Dispatchers.Main) { _error.value = null }
            result
        } catch (e: BobcineException.SignedOut) {
            // Abmelden spricht noch mit dem Server (Gerät austragen, dann
            // die Profilwahl holen) — das gehört in den Hintergrund, in dem
            // wir hier schon sind. Auf dem Hauptfaden wäre es bei einem
            // abgelaufenen Token ein NetworkOnMainThreadException-Absturz.
            // Meist hat [ApiClient.beiAbmeldung] das schon erledigt; dann
            // geschieht hier nichts mehr.
            vomServerAbgemeldet()
            null
        } catch (e: BobcineException) {
            withContext(Dispatchers.Main) { _error.value = e.message }
            null
        }
    }

    /** Etwas abschicken, bei dem nur ein Fehler interessiert. */
    fun send(onDone: (() -> Unit)? = null, block: (ApiClient) -> Unit) {
        viewModelScope.launch {
            fetch { block(it) }
            onDone?.invoke()
        }
    }

    /**
     * Wie [fetch], aber die Meldung kommt zurück statt in das gemeinsame
     * [error] — für Ansichten mit eigenem Fehlerzustand und „Nochmal
     * versuchen", die schon Geladenes nicht mit einer Meldung überdecken
     * wollen.
     */
    suspend fun <T> abfragen(block: (ApiClient) -> T): Antwort<T> = withContext(Dispatchers.IO) {
        try {
            Antwort(block(client), null)
        } catch (e: BobcineException.SignedOut) {
            vomServerAbgemeldet()
            Antwort(null, e.message)
        } catch (e: BobcineException) {
            Antwort(null, e.message ?: tx(R.string.das_hat_nicht_geklappt))
        }
    }

    class Factory(private val store: Serverliste) : ViewModelProvider.Factory {
        @Suppress("UNCHECKED_CAST")
        override fun <T : ViewModel> create(modelClass: Class<T>): T =
            BobcineViewModel(store) as T
    }

    // Ganz am Ende der Klasse: Kotlin legt die Felder in der Reihenfolge an,
    // in der sie stehen. Stand das hier weiter oben, lief start() schon,
    // bevor die Felder darunter da waren — und war start() schnell fertig
    // (erster Start, noch kein Server), kehrte withContext ohne Pause
    // zurück und setzte ein Feld, das es noch nicht gab: Absturz beim
    // ersten Start.
    init {
        // Eine 401 irgendwo — auch aus dem Player oder einem Bildlader, die
        // nicht über [fetch] gehen — meldet ab und führt zur Profilwahl.
        client.beiAbmeldung = { vomServerAbgemeldet() }
        client.beiVerbindung = { ja -> if (_stage.value is Stage.SignedIn) antwortete(ja) }
        run { controller.start() }
    }
}

/** So lange wartet eine Anfrage auf die Verbindung, wenn der Server eben noch fehlte. */
private const val KURZE_FRIST = 2_500

/** Ein Ergebnis oder die Meldung, warum keines kam. */
data class Antwort<T>(val wert: T?, val fehler: String?)

/** Was die Startseite zeigt: die Reihen des Servers und die Filmreihen. */
data class Startseite(val reihen: List<HomeRow>, val filmreihen: List<Reihe>)
