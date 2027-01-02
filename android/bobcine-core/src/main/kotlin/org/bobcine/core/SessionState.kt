// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package org.bobcine.core

/**
 * Der Zustand der App — ohne Android, damit er sich testen lässt.
 *
 * Die Oberfläche liest daraus und ruft die Methoden auf. Wo die Daten
 * herkommen und wo das Token liegt, weiss sie nicht.
 */
sealed interface Stage {
    data object StartingUp : Stage
    data class NeedsServer(val message: String? = null) : Stage
    /** Die gespeicherten Server — antippen verbindet, wie bei Emby. */
    data class ChoosingServer(
        val server: List<GespeicherterServer>,
        val aktivId: String? = null,
        val message: String? = null,
        /** Der gewählte Server antwortet nicht: welche Wege es gab und woran
         *  jeder scheiterte. Leer bei allem anderen, auch beim blossen Wählen. */
        val versucht: List<Versuch> = emptyList(),
    ) : Stage {
        /** Der Server, der gerade nicht antwortet — dann steht dessen Seite da
         *  („Dein Server ist nicht erreichbar") statt der Liste. */
        val unerreichbar: GespeicherterServer?
            get() = if (versucht.isEmpty()) null else server.firstOrNull { it.id == aktivId }
    }
    data object NeedsSetup : Stage
    /**
     * Die Profilwahl. Mit [unterwegs] gibt es keine Auswahl: Der Server
     * zeigt von aussen keine Profile (sie verrieten die Namen im Haushalt),
     * und die App bietet stattdessen „Von unterwegs anmelden" mit Profilname
     * und PIN oder Passwort an — und den Code von einem anderen Gerät.
     * [profiles] ist dann leer.
     */
    data class ChoosingProfile(
        val profiles: List<ProfileCard>,
        val unterwegs: Boolean = false,
    ) : Stage
    data class Unlocking(val profile: ProfileCard) : Stage
    data class SignedIn(val me: Me) : Stage
}

/** Wo Serveradresse und Token liegen. Auf Android verschlüsselt. */
interface TokenStore {
    var serverUrl: String?
    var token: String?

    /** Der Fingerabdruck des Server-Zertifikats, falls er selbst eines
     *  ausgestellt hat. Nur für https nötig — im Heimnetz über http gibt
     *  es nichts festzunageln. */
    var fingerabdruck: String?
}

/** Eine Ablage im Arbeitsspeicher — für Tests und die Kommandozeile. */
class MemoryTokenStore(
    override var serverUrl: String? = null,
    override var token: String? = null,
    override var fingerabdruck: String? = null,
) : TokenStore

/**
 * Führt durch die Schritte bis zur Mediathek.
 *
 * Alle Methoden blockieren; auf Android ruft sie das ViewModel in einem
 * Hintergrund-Zusammenhang auf. So bleibt diese Klasse frei von Kotlin-
 * Nebenläufigkeit und damit prüfbar ohne Gerät.
 */
class SessionController(
    private val store: TokenStore,
    val client: ApiClient = ApiClient(store.serverUrl ?: "", store.token),
) {
    var stage: Stage = Stage.StartingUp
        private set
    var serverVersion: String = ""
        private set
    var hasFfmpeg: Boolean = true
        private set

    // Die Lizenz, wie der Server sie nennt (SPDX-Kennung).
    var license: String = ""
        private set
    var lastError: String? = null
        private set

    // Die Sprache, die der Server vorgibt, und welche er anbietet — aus
    // /hello. Gilt vor der Anmeldung; danach die Sprache des Profils.
    var serverSprache: String? = null
        private set
    var serverSprachen: List<Sprache> = emptyList()
        private set

    private fun noteLicense(hello: Hello) {
        license = hello.license ?: ""
        serverSprache = hello.sprache
        serverSprachen = hello.sprachen
    }

    /**
     * Welche Sprache die Oberfläche sprechen soll: die des Profils, solange
     * jemand angemeldet ist, sonst die Vorgabe des Servers. Ein Server, der
     * „sprache" in /me noch nicht kennt, bewahrt die Wahl trotzdem in den
     * Prefs auf — die gilt dann. Null heisst: keine Angabe, es bleibt, was galt.
     */
    val sprache: String?
        get() {
            val m = me ?: return serverSprache
            return m.sprache ?: m.prefs[Sprachen.PREF]?.trim()?.takeIf { it.isNotEmpty() } ?: serverSprache
        }

    val me: Me? get() = (stage as? Stage.SignedIn)?.me

    /** Der Besitzer des Servers — für das, was nur er darf: Gruppen, Updates. */
    val isOwner: Boolean get() = me?.account?.isOwner == true

    /** Vollzugriff am Server (Besitzer oder über eine Gruppe). Auf Android
     *  ändert das nur Hinweistexte — eine Verwaltung gibt es hier nicht. */
    val isAdmin: Boolean get() = me?.account?.isAdmin == true

    /**
     * Die Liste der gespeicherten Server — wenn die Ablage eine ist. Mit
     * einem gewöhnlichen [TokenStore] kennt der Controller genau einen
     * Server, wie früher.
     */
    val serverliste: Serverliste? = store as? Serverliste

    /** Alle gespeicherten Server, in der Reihenfolge, in der sie dazukamen. */
    val server: List<GespeicherterServer> get() = serverliste?.server ?: emptyList()

    /** Der Server, mit dem die App gerade spricht. */
    val aktiverServer: GespeicherterServer? get() = serverliste?.aktiv

    /**
     * Ob die App gerade über die Adresse von aussen spricht ([Aussenweg]) —
     * sonst über die im Heimnetz. Gilt für [aktiverServer].
     */
    @Volatile var ueberAussen: Boolean = false
        private set

    /** Über welche Adresse es in dieser Sitzung zuletzt von aussen ging, je
     *  Server — sie muss beim nächsten Verbinden nicht auf die zu Hause
     *  warten, bis das Netz wechselt ([netzGewechselt]). */
    @Volatile private var zuletztAussen: Pair<String, String>? = null

    /** Die Wege der letzten Wegwahl, die nicht gingen. Unter [wegSperre]. */
    private val wege = mutableListOf<Versuch>()

    /** Immer nur eine Wegwahl auf einmal: Netzwechsel kommen gern
     *  mehrfach kurz hintereinander, und zwei Wahlen dürfen den Client
     *  nicht abwechselnd umstellen. */
    private val wegSperre = Any()

    /** Ob der letzte Versuch, den gewählten Server zu erreichen, geklappt hat. */
    @Volatile private var erreicht: Boolean = false

    /**
     * Über welchen Weg der gewählte Server gerade erreichbar ist: false zu
     * Hause, true von aussen, null wenn er beim letzten Versuch nicht
     * antwortete (dann ist in der Serverliste keiner „verbunden").
     */
    val weg: Boolean? get() = if (erreicht) ueberAussen else null

    /** Die Adresse, über die gerade gesprochen wird — ohne http://. */
    val aktiveAdresseKurz: String?
        get() {
            val s = aktiverServer ?: return null
            return if (ueberAussen) client.baseUrl.substringAfter("://") else s.adresseKurz
        }

    /** Beim Start: Server erreichbar? Eingerichtet? Token noch gültig? */
    fun start() {
        val url = store.serverUrl
        if (url.isNullOrEmpty()) {
            // Gibt es gespeicherte Server, aber keiner ist gewählt (etwa
            // nachdem der gewählte entfernt wurde), zeigt die App die Liste.
            stage = if (server.isNotEmpty()) Stage.ChoosingServer(server) else Stage.NeedsServer()
            return
        }
        anDenAktiven()
        connect()
        // Ein gespeicherter Server, der gerade nicht antwortet: die Liste
        // zeigen, mit der Meldung — von dort geht es zu jedem anderen.
        val s = stage
        if (s is Stage.NeedsServer && serverliste != null) {
            stage = Stage.ChoosingServer(server, aktiverServer?.id, s.message, versucht)
        }
    }

    /** Was beim letzten Verbinden nicht ging — leer, wenn der Server
     *  antwortete (auch mit einem Nein). */
    @Volatile private var versucht: List<Versuch> = emptyList()

    /** Den Client auf den gewählten Server einstellen — mit dessen Token. */
    private fun anDenAktiven() = synchronized(wegSperre) {
        // Erst das alte Token weg, dann Adresse und Prüfung in einem Zug,
        // dann das neue Token: Sonst konnte eine Anfrage, die gerade
        // losgeht (ein Bild, der Medienschlüssel), das Token des bisherigen
        // Servers an den neuen schicken. Unter der Sperre der Wegwahl: Eine
        // Wahl für den bisherigen Server, die noch läuft, stellt den Client
        // danach nicht mehr dorthin zurück.
        client.token = null
        client.wege = emptyList()
        client.weg(store.serverUrl ?: "", store.fingerabdruck)
        // Muss der Server zu Hause den Beweis erbringen, geht bis dahin
        // kein Token an die Adresse ([hallo] gibt sie frei).
        client.zurueckhaltenFuer = aktiverServer?.takeIf { Aussenweg.heimPflicht(it) }?.adresse
        kennungNachAnmeldung = null
        client.token = store.token
        ueberAussen = false
        erreicht = false
    }

    /**
     * /hello beim gewählten Server — zu Hause oder, wenn dort niemand
     * antwortet, über die Adresse von aussen ([Aussenweg.waehlen]). Was der
     * Server dabei über sich sagt (Adresse von aussen, Kennung), kommt in
     * die Liste.
     */
    private fun hallo(geduldig: Boolean = false): Hello {
        synchronized(wegSperre) {
            val liste = serverliste
            val eintrag = aktiverServer
            if (liste == null || eintrag == null) {
                ueberAussen = false
                erreicht = false
                return client.hello().also { erreicht = true }
            }
            val weg = try {
                Aussenweg.waehlen(client, eintrag, versucht = wege,
                                  zuletzt = zuletztAussen?.takeIf { it.first == eintrag.id }?.second,
                                  frist = if (geduldig) Aussenweg.LANGE_FRIST else Aussenweg.GESAMTFRIST)
            } catch (e: BobcineException) {
                ueberAussen = false
                erreicht = false
                throw e
            }
            ueberAussen = weg.aussen
            fuerUnterwegsGehalten = weg.hello.unterwegs
            erreicht = true
            zuletztAussen = weg.adresse?.let { eintrag.id to it }
            if (!weg.aussen) {
                if (Aussenweg.fremd(eintrag, weg.hello)) {
                    // Unter der Adresse zu Hause antwortet ein anderer
                    // Bobcine-Server — ein fremdes Netz mit derselben
                    // Adresse, oder der eigene, neu aufgesetzt (dann gilt
                    // das alte Token dort ohnehin nicht mehr). Das Token geht
                    // nicht hin, und Kennung und Adresse von aussen bleiben,
                    // bis sich hier jemand neu anmeldet. Wie Session.hallo
                    // auf Apple.
                    client.token = null
                    kennungNachAnmeldung = eintrag.id to weg.hello.kennung.orEmpty()
                } else {
                    kennungNachAnmeldung = null
                    if (weg.heimBewiesen) {
                        liste.heimBewiesen(eintrag.id)
                        client.zurueckhaltenFuer = null
                    }
                    vonZuHause(eintrag.id, weg.hello)
                }
            }
            return weg.hello
        }
    }

    /** Die Kennung eines Servers, der zu Hause anders hiess als gemerkt —
     *  sie gilt erst, wenn sich jemand dort angemeldet hat. */
    @Volatile private var kennungNachAnmeldung: Pair<String, String>? = null

    /** Eine Antwort auf /hello unter der Adresse zu Hause: Kennung und
     *  Adresse von aussen merken. Von unterwegs (über den Vermittler)
     *  nennt der Server keine Adresse — dann bleibt die gemerkte. */
    private fun vonZuHause(id: String, hello: Hello) {
        val liste = serverliste ?: return
        liste.kennungVomServer(id, hello.kennung)
        hello.verbindung?.let { if (!hello.unterwegs || it.aussen.isNotEmpty()) liste.verbindungVomServer(id, it); return }
        if (!hello.unterwegs || hello.adresseAussen != null) liste.aussenVomServer(id, hello.adresseAussen)
    }

    /** Nach dem Anmelden: die Adresse von aussen, die der Server dabei nannte. */
    private fun aussenNachAnmeldung() {
        val id = aktiverServer?.id ?: return
        kennungNachAnmeldung?.takeIf { it.first == id }?.let {
            // Angemeldet: Das ist jetzt der Server unter dieser Adresse —
            // mit neuer Kennung, und was der frühere bewiesen hat, gilt
            // nicht mehr (Serverliste.kennungVomServer).
            serverliste?.kennungVomServer(id, it.second)
            kennungNachAnmeldung = null
        }
        // Das neue Token stammt von dem, der hier eben geantwortet hat.
        if (!ueberAussen) client.zurueckhaltenFuer = null
        val v = client.verbindungGemeldet
        // Eine leere Liste zählt nur von zu Hause: Dort heisst sie „aus".
        if (v == null) serverliste?.aussenVomServer(id, client.adresseAussenGemeldet)
        else if (v.aussen.isNotEmpty() || !ueberAussen) serverliste?.verbindungVomServer(id, v)
        heimBeweisLernen()
    }

    /** Hängt das Gerät am Mobilnetz und nicht am WLAN? Das weiss nur die App. */
    @Volatile var amMobilnetz: () -> Boolean = { false }

    /** Hielt der Server die letzte Frage nach /hello für eine von unterwegs? */
    @Volatile private var fuerUnterwegsGehalten = false

    /** Von unterwegs verbunden: Hat der Server inzwischen andere Adressen
     *  von aussen, erfährt die App es so, bevor die bisherige ausfällt. In
     *  Docker sieht er oft nicht, dass das Gerät zu Hause ist, und nennt dann in
     *  /hello keine — angemeldet sagt er sie. */
    private fun verbindungAuffrischen() {
        if (!ueberAussen && !fuerUnterwegsGehalten) return
        val id = aktiverServer?.id ?: return
        try {
            client.verbindung(amMobilnetz())?.takeIf { it.aussen.isNotEmpty() }?.let { serverliste?.verbindungVomServer(id, it) }
        } catch (e: BobcineException) {
            // Beim nächsten Mal.
        }
    }

    /**
     * Gleich nach dem Anmelden zu Hause: Erbringt der Server den Beweis
     * ([Aussenweg.heimPruefbar]), ist er ab jetzt dort Pflicht. Ohne das
     * lernte die App es erst beim nächsten Start zu Hause — wer sich
     * anmeldete und dann in ein fremdes WLAN mit derselben Adresse kam,
     * schickte das Token dem, der dort antwortete.
     */
    private fun heimBeweisLernen() {
        val s = aktiverServer ?: return
        val t = client.token
        if (ueberAussen || t.isNullOrEmpty() || s.heimBeweis || !Aussenweg.heimPruefbar(s)) return
        try {
            Aussenweg.beweisen(client, s.adresse, t, s.kennung ?: return)
            serverliste?.heimBewiesen(s.id)
        } catch (e: BobcineException) {
            // Kann der Server nicht (Docker-Bridge, älter): bleibt wie bisher.
        }
    }

    /**
     * Das Netz hat gewechselt (WLAN ↔ mobil): zuerst wieder das Heimnetz.
     * Ist jemand angemeldet und gibt es eine Adresse von aussen, wird der
     * Weg gleich neu gewählt — still, die Ansicht bleibt. Blockiert; nur im
     * Hintergrund rufen. Antwortet keine Adresse, bleibt es bei der zu
     * Hause; die nächste Anfrage meldet sich dann wie bisher. Gibt
     * zurück, ob die Adresse dabei wechselte.
     */
    fun netzGewechselt(): Boolean {
        netzWechselBeginnt()
        val vorher: String
        val gehalten: Boolean
        synchronized(wegSperre) {
            zuletztAussen = null
            val eintrag = aktiverServer ?: return false
            if (stage !is Stage.SignedIn) return false
            if (Aussenweg.fuer(eintrag) == null && !Aussenweg.heimPruefbar(eintrag)) return false
            vorher = client.baseUrl
            gehalten = client.zurueckhaltenFuer != null
            // Muss der Beweis zu Hause her, ein paar Versuche: Das neue
            // Netz trägt nicht immer gleich, und bis zum Beweis geht kein
            // Token an die Adresse zu Hause.
            val versuche = if (Aussenweg.heimPflicht(eintrag)) 3 else 1
            for (i in 1..versuche) {
                try {
                    hallo()
                    break
                } catch (e: BobcineException.HeimNichtBewiesen) {
                    // Unter der Adresse zu Hause antwortet etwas, das sich
                    // nicht als dieser Server ausweist: Liste mit Meldung,
                    // das Token bleibt gespeichert und geht nicht hin.
                    stage = if (serverliste != null) Stage.ChoosingServer(server, eintrag.id, e.message, wege.toList())
                            else Stage.NeedsServer(e.message)
                    return false
                } catch (e: BobcineException) {
                    // bleibt zu Hause
                    if (i < versuche) Thread.sleep(1_500)
                }
            }
            // Zu Hause meldete sich ein anderer Server: dessen Profilwahl
            // statt einer Ansicht, deren Anfragen nun ohne Anmeldung laufen.
            if (client.token == null) {
                stage = try { profilwahl() } catch (e: BobcineException) { Stage.NeedsServer(e.message) }
                return false
            }
        }
        // Eine neue Adresse: der Medienschlüssel galt für die alte nicht
        // weiter (ApiClient vergisst ihn) — gleich einen holen. Ebenso,
        // wenn er beim Zurückhalten vergessen wurde.
        val gewechselt = client.baseUrl != vorher
        if (gewechselt || (gehalten && client.zurueckhaltenFuer == null)) client.medienSchluesselSichern()
        return gewechselt
    }

    /**
     * Sofort beim Netzwechsel, noch vor der kurzen Pause, bis das neue Netz
     * trägt: Muss der Server zu Hause den Beweis erbringen und spricht der
     * Client gerade mit der Adresse dort, geht bis zum neuen Beweis kein
     * Token mehr hin ([ApiClient.zurueckhaltenFuer]) — in einem fremden WLAN
     * mit derselben Adresse antwortet sonst jemand anderes auf Bilder und
     * Listen. Blockiert nicht.
     */
    fun netzWechselBeginnt() {
        ZusammenSitzung.laufende?.verbindungPruefen()
        val eintrag = aktiverServer ?: return
        if (stage !is Stage.SignedIn || !Aussenweg.heimPflicht(eintrag)) return
        client.zurueckhaltenFuer = eintrag.adresse
    }

    // ---------------------------------------------------------- Mehrere Server

    /**
     * Zur Liste der Server — aus den Einstellungen („Server wechseln") oder
     * aus der Profilwahl. Abgemeldet wird dabei nicht: wer zurückkommt,
     * ist auf jedem Server noch so angemeldet, wie er ihn verlassen hat.
     */
    fun serverWahl(message: String? = null) {
        lastError = null
        stage = if (server.isEmpty()) Stage.NeedsServer(message)
                else Stage.ChoosingServer(server, aktiverServer?.id, message)
    }

    /** „Server hinzufügen": die bekannte Eingabe der Adresse. */
    fun serverHinzufuegen() {
        lastError = null
        stage = Stage.NeedsServer()
    }

    /**
     * Mit einem gespeicherten Server verbinden. Ist das Gerät dort noch
     * angemeldet, geht es gleich in die Mediathek, sonst zur Profilwahl.
     * Antwortet er nicht, bleibt die Liste stehen — mit der Meldung.
     * [geduldig]: im Hintergrund, während die Seite schon dasteht — dann
     * kommt auch ein Server dran, der nur sehr langsam antwortet.
     */
    fun verbinden(id: String, geduldig: Boolean = false) {
        val liste = serverliste ?: return
        lastError = null
        // Wählen und umstellen in einem Zug unter der Sperre der Wegwahl:
        // Sonst wählte ein Netzwechsel dazwischen schon den Weg zum neuen
        // Server, während der Client noch das Token des alten trägt.
        synchronized(wegSperre) {
            if (liste.waehlen(id) == null) { serverWahl(); return }
            anDenAktiven()
        }
        connect(geduldig)
        val s = stage
        if (s is Stage.NeedsServer) stage = Stage.ChoosingServer(server, id, s.message, versucht)
    }

    /**
     * Der Server antwortete zuletzt nicht, und jemand ist angemeldet: noch
     * einmal einen Weg suchen — still, die Ansicht bleibt. Wahr, sobald er
     * wieder da ist. Blockiert; nur im Hintergrund rufen.
     */
    fun wiederDa(): Boolean {
        synchronized(wegSperre) {
            if (stage !is Stage.SignedIn) return false
            val vorher = client.baseUrl
            val gehalten = client.zurueckhaltenFuer != null
            try {
                hallo(geduldig = true)
            } catch (e: BobcineException) {
                return false
            }
            if (client.token == null) return false
            if (client.baseUrl != vorher || gehalten) client.medienSchluesselSichern()
            return true
        }
    }

    /** Einen Server umbenennen; leer heisst: wieder der Name vom Server. */
    fun serverUmbenennen(id: String, name: String) {
        serverliste?.umbenennen(id, name)
        val s = stage
        if (s is Stage.ChoosingServer) stage = s.copy(server = server)
    }

    /**
     * Einen Server vergessen, samt Token. War es der gewählte, ist das
     * Gerät danach bei keinem angemeldet — die App zeigt die übrigen oder,
     * ist keiner mehr da, die Eingabe der Adresse.
     */
    fun serverEntfernen(id: String) {
        val liste = serverliste ?: return
        val warAktiv = liste.aktiv?.id == id
        // Erst beim Server abmelden, dann vergessen — sonst bliebe ein
        // gültiges Token zurück, das niemand mehr kennt. Antwortet der
        // Server nicht, wird trotzdem vergessen.
        val eintrag = liste.finde(id)
        val tok = liste.tokenVon(id)
        // Muss der Server zu Hause den Beweis erbringen, erst dann: Wer
        // ihn in einem fremden Netz entfernt, schickte das Token sonst
        // dem, der dort unter derselben Adresse antwortet.
        if (eintrag != null && tok != null && ((warAktiv && ueberAussen) || Aussenweg.heimSicher(eintrag, tok))) {
            val dort = if (warAktiv) client else ApiClient(eintrag.adresse, tok).also {
                it.pinnen(eintrag.fingerabdruck)
            }
            if (warAktiv && !ueberAussen) client.zurueckhaltenFuer = null
            abmeldenBeimServer(dort)
        }
        liste.entfernen(id)
        if (warAktiv) client.signOut()
        val s = stage
        if (warAktiv || s is Stage.ChoosingServer) serverWahl()
    }

    /**
     * Eine Adresse eintragen und sofort prüfen.
     *
     * [fingerabdruck] gehört dazu, wenn der Server von unterwegs über
     * https erreicht wird und sein Zertifikat selbst ausgestellt hat. Im
     * Heimnetz bleibt er leer.
     */
    @JvmOverloads
    fun useServer(address: String, fingerabdruck: String? = null, link: Verbindungslink? = null) {
        if (ApiClient.normalizeAddress(address) == null) {
            stage = Stage.NeedsServer(Texte.t(Tx.ADRESSE_UNGUELTIG))
            return
        }
        val liste = serverliste
        // Das Token eines anderen Servers hat bei diesem nichts verloren —
        // auch nicht in einer Anfrage, die gerade noch losgeht.
        synchronized(wegSperre) { client.token = null; client.wege = emptyList() }
        val fund = try {
            fun suchen() = Serversuche.finden(address, fingerabdruck, genau = link != null) { url -> (liste?.findeAdresse(url)?.fingerabdruck ?: store.fingerabdruck.takeIf { liste == null }) }
            if (link == null) suchen() else Serversuche.beharrlich { suchen() }
        } catch (e: Serversuche.NurMitAnmeldung) {
            // Steht dort ein Server, bei dem dieses Gerät schon angemeldet
            // ist, beweist er sich wie jeder Weg von aussen.
            val schon = server.firstOrNull { it.kennung == e.kennung && liste?.angemeldet(it.id) == true }
            if (schon != null && liste != null) {
                liste.verbindungVomServer(schon.id, Verbindungsangaben(e.kennung, (Aussenweg.alle(schon) + e.adresse).distinct()))
                verbinden(schon.id)
            } else stage = Stage.NeedsServer(if (link != null) Texte.t(Tx.LINK_ZERTIFIKAT) else e.message)
            return
        } catch (e: BobcineException) {
            stage = Stage.NeedsServer(when {
                link != null && e is BobcineException.Unreachable -> Texte.t(Tx.LINK_NICHT_ERREICHBAR, link.name)
                link != null && e is BobcineException.Zertifikat -> Texte.t(Tx.LINK_ZERTIFIKAT)
                else -> e.message
            })
            return
        }
        // Mit einer Serverliste gehört der Fingerabdruck zu *diesem* Server:
        // der des bisher gewählten darf nicht auf einen neuen übergehen.
        val url = fund.adresse
        val pin = fund.fingerabdruck
        try {
            // Unter der Sperre der Wegwahl: ein Netzwechsel, der gerade noch
            // den Weg zum bisherigen Server wählt, stellt den Client nicht
            // mitten hierin wieder um.
            val hello = synchronized(wegSperre) {
                // Das Token eines anderen Servers hat bei diesem nichts
                // verloren — auch nicht in einer Anfrage, die gerade noch
                // losgeht. Darum zuerst.
                client.token = null
                client.wege = emptyList()
                client.zurueckhaltenFuer = null
                kennungNachAnmeldung = null
                client.weg(url, pin)
                val h = if (link == null) client.hello() else Serversuche.beharrlich { client.hello(Serversuche.LINK_FRIST) }
                if (link != null && link.kennung.isNotEmpty() && h.kennung != link.kennung)
                    throw BobcineException.Server(Texte.t(Tx.LINK_ANDERER_SERVER), 0)
                if (liste != null) {
                    val eintrag = liste.merken(url, pin, Serverliste.standardName(url, h))
                    ueberAussen = false
                    erreicht = true
                    zuletztAussen = null
                    val tok = store.token
                    if (Aussenweg.fremd(eintrag, h)) {
                        // Unter einer gespeicherten Adresse antwortet ein
                        // anderer Server als zuletzt: Er bekommt das Token
                        // des früheren nicht, und dessen Kennung bleibt, bis
                        // sich hier jemand anmeldet (wie in [hallo]).
                        kennungNachAnmeldung = eintrag.id to h.kennung.orEmpty()
                    } else {
                        vonZuHause(eintrag.id, h)
                        val jetzt = liste.finde(eintrag.id) ?: eintrag
                        // Kennt die App diesen Server schon, gilt sein Token
                        // weiter — unter http erst nach dem Beweis, wenn er
                        // ihn hier schon einmal erbracht hat (Aussenweg).
                        if (tok != null && Aussenweg.heimPruefbar(jetzt)) {
                            val grund = Aussenweg.heimBeweisen(client, jetzt, h, tok)
                            if (grund == null) liste.heimBewiesen(jetzt.id)
                            else if (jetzt.heimBeweis) throw grund
                        }
                        client.token = tok
                    }
                } else {
                    store.serverUrl = url
                    store.fingerabdruck = pin
                }
                h
            }
            serverVersion = hello.version
            hasFfmpeg = hello.ffmpeg
            noteLicense(hello)
            if (!hello.setUp) { stage = Stage.NeedsSetup; return }
            if (liste != null && client.isSignedIn) {
                if (mitGespeichertemToken()) return
            }
            // Von unterwegs gibt es keine Profilauswahl, das sagt schon /hello.
            stage = if (link != null && hello.unterwegs) Stage.ChoosingProfile(emptyList(), unterwegs = true) else profilwahl()
        } catch (e: BobcineException) {
            stage = Stage.NeedsServer(if (link != null && e is BobcineException.Unreachable) Texte.t(Tx.LINK_NICHT_ERREICHBAR, link.name) else e.message)
        }
    }

    /** Wie ein Link ausging ([linkOeffnen]). */
    enum class LinkErgebnis { VERBUNDEN, SCHON_ANGEMELDET, GESCHEITERT }

    /**
     * Der Link „Neues Gerät" oder eine Einladung — nachdem jemand zugestimmt
     * hat. Kennt die App den Server schon und ist dort angemeldet, kommt nur
     * die Adresse dazu, und der Server beweist sich wie jeder Weg von aussen.
     * Sonst wie eine getippte Adresse mit Fingerabdruck; ein alter Eintrag ohne
     * Anmeldung für denselben Server geht dabei weg.
     */
    fun linkOeffnen(l: Verbindungslink): LinkErgebnis {
        lastError = null
        val liste = serverliste
        val schon = if (l.kennung.isEmpty()) emptyList() else server.filter { it.kennung == l.kennung }
        val drin = schon.firstOrNull { liste?.angemeldet(it.id) == true }
        if (drin != null && liste != null) {
            liste.verbindungVomServer(drin.id, Verbindungsangaben(l.kennung, (listOf(l.adresse) + Aussenweg.alle(drin)).distinct()))
            verbinden(drin.id)
        } else {
            useServer(l.adresse, l.zertifikat, l)
            if (stage !is Stage.NeedsServer) schon.filter { it.id != aktiverServer?.id }.forEach { liste?.entfernen(it.id) }
        }
        return when (stage) {
            is Stage.SignedIn -> LinkErgebnis.SCHON_ANGEMELDET
            is Stage.NeedsServer, is Stage.ChoosingServer -> LinkErgebnis.GESCHEITERT
            else -> LinkErgebnis.VERBUNDEN
        }
    }

    /**
     * Mit dem gespeicherten Token hinein. Wahr heisst: fertig — angemeldet
     * oder, bei einem Fehler, der nichts über die Anmeldung sagt, zurück
     * zur Adresse mit der Meldung. Falsch heisst: weiter zur Profilwahl.
     *
     * Vergessen wird das Token nur, wenn der Server es zurückweist (401).
     * Eine Zeitüberschreitung, ein überlasteter Server (503, 429) oder eine
     * Antwort, die diese App nicht lesen kann, sagt nichts über die
     * Anmeldung — wer dann neu anmelden müsste, hätte sie grundlos verloren.
     * Wie Session.nachHallo auf Apple: „Nochmal versuchen" kommt mit dem
     * Token wieder hinein.
     */
    private fun mitGespeichertemToken(): Boolean =
        try {
            angemeldet(client.me())
            true
        } catch (e: BobcineException.SignedOut) {
            // Token abgelaufen oder zurückgezogen — auch das ist abgemeldet.
            aktiverServer?.let { s ->
                serverliste?.offlineKonto(s.id)?.let { serverliste.suchverlaufSetzen(s.id, it, emptyList()) }
                serverliste?.offlineKontoMerken(s.id, null)
            }
            store.token = null
            client.signOut()
            false
        } catch (e: BobcineException) {
            if (e is BobcineException.Unreachable) versucht = listOf(Versuch.aus(ueberAussen, client.baseUrl, e))
            stage = Stage.NeedsServer(e.message)
            true
        }

    private fun connect(geduldig: Boolean = false) {
        versucht = emptyList()
        try {
            val hello = try {
                hallo(geduldig)
            } catch (e: BobcineException) {
                // Keine Antwort, oder in einem fremden Netz die eines
                // anderen Geräts: Beides löst sich von selbst, sobald das
                // richtige Netz wieder da ist. Ein falsches Zertifikat nicht.
                // Ebenso ein Nein von aussen (Fernzugriff aus, Server zu alt):
                // Zu Hause geht es wieder.
                if (e is BobcineException.Unreachable || e is BobcineException.HeimNichtBewiesen ||
                    e is BobcineException.AussenAbgelehnt || e is BobcineException.Mismatch || e is JsonException ||
                    (e as? BobcineException.Server)?.code in setOf("fernzugriff_aus", "nur_verschluesselt"))
                    versucht = wege.toList().ifEmpty { listOf(Versuch.aus(false, client.baseUrl, e)) }
                throw e
            }
            serverVersion = hello.version
            hasFfmpeg = hello.ffmpeg
            noteLicense(hello)
            aktiverServer?.let { serverliste?.nameVomServer(it.id, Serverliste.standardName(it.adresse, hello)) }

            if (!hello.setUp) { stage = Stage.NeedsSetup; return }

            if (client.isSignedIn && mitGespeichertemToken()) return
            stage = profilwahl()
        } catch (e: BobcineException) {
            stage = Stage.NeedsServer(e.message)
        }
    }

    /**
     * Angemeldet: erst den Medienschlüssel holen, dann in die Mediathek. In
     * dieser Reihenfolge, damit schon der erste Bildschirm Adressen mit
     * Schlüssel baut — sonst liefe jedes Poster erst in eine 401.
     */
    private fun angemeldet(me: Me) {
        client.medienSchluesselSichern()
        verbindungAuffrischen()
        aktiverServer?.let { s ->
            val anderes = serverliste?.offlineKonto(s.id) != me.account.id
            serverliste?.offlineKontoMerken(s.id, me.account.id)
            if (!me.account.isKid) serverliste?.bildschirmzeitMerken(s.id, false)
            else try {
                serverliste?.bildschirmzeitMerken(s.id, client.bildschirmzeit()?.aktiv == true)
            } catch (e: BobcineException) {
                // Keine Auskunft: Bei einem anderen Kind gilt nicht, was
                // für das vorige galt — dann lieber gesperrt.
                if (anderes) serverliste?.bildschirmzeitMerken(s.id, true)
            }
        }
        stage = Stage.SignedIn(me)
    }

    /**
     * Darf dieses Profil ([konto]) jetzt einen Download schauen? Nur bei
     * Kinderprofilen fragt das den Server — was vom Gerät läuft, sieht er
     * sonst nicht. Blockiert.
     */
    fun schauzeit(konto: String): Schauzeit {
        val s = aktiverServer ?: return Schauzeit.Frei()
        val ich = me?.account?.takeIf { it.id == konto }
        if (ich != null && !ich.isKid) return Schauzeit.Frei()
        if (ich != null) try {
            val bz = client.bildschirmzeit()
            serverliste?.bildschirmzeitMerken(s.id, bz?.aktiv == true)
            return if (bz != null && bz.aktiv && !bz.erlaubt) Schauzeit.Schluss(bz.hauptzeile)
                   else Schauzeit.Frei(bz?.restMinuten, bz?.aktiv == true)
        } catch (e: BobcineException) {
            // Unten: ohne Server.
        }
        return if (serverliste?.bildschirmzeitGilt(s.id) == true) Schauzeit.OhneServer(Texte.t(Tx.BZ_OHNE_SERVER))
               else Schauzeit.Frei()
    }

    /**
     * Die Profilwahl — oder, von unterwegs, die Anmeldung mit Name und PIN.
     * Andere Fehler gehen weiter an den Aufrufer.
     */
    private fun profilwahl(): Stage.ChoosingProfile =
        try {
            Stage.ChoosingProfile(client.profiles())
        } catch (e: BobcineException.Unterwegs) {
            Stage.ChoosingProfile(emptyList(), unterwegs = true)
        }

    /**
     * Von unterwegs anmelden: Profilname und PIN oder Passwort. Die Meldung
     * des Servers — „das stimmt nicht", oder nach zu vielen Versuchen, wie
     * lange zu warten ist (429) — steht danach unverändert in [lastError].
     */
    fun unlockByName(name: String, secret: String, deviceName: String = DeviceProfile.current.name) {
        lastError = null
        if (name.isBlank()) { lastError = Texte.t(Tx.WIE_HEISST_PROFIL); return }
        if (secret.isEmpty()) { lastError = Texte.t(Tx.UNTERWEGS_NUR_MIT_GEHEIMNIS); return }
        val wer = "name:" + name.trim().lowercase()
        anmeldenMitSchutz(wer, secret) { geheim, neu, neuArt ->
            if (neu != null) client.unlockByName(name, geheim, deviceName, neu = neu, neuArt = neuArt)
            else client.unlockByName(name, geheim, deviceName)
        }
    }

    /**
     * Nach einem Zurücksetzen durch die Verwaltung: Mit dem Einmal-Code gibt
     * es erst eine Anmeldung, wenn die Person ihren eigenen Schutz festlegt.
     * Der Server sagt das mit 409 „neue_pin_noetig" und nennt die Art (PIN
     * oder Passwort). Dann fragt das Eingabefeld zweimal — „Neue PIN
     * festlegen", „Noch einmal" —, damit ein Tippfehler niemanden aussperrt.
     * Erst wenn beide Eingaben gleich sind, geht die Anmeldung mit dem
     * Einmal-Code und dem neuen Schutz noch einmal.
     *
     * [wer]: die Kennung des Profils oder „name:…" von unterwegs.
     * [erste]: die erste Eingabe; null, solange sie noch fehlt.
     */
    data class NeuerSchutz(val wer: String, val code: String, val art: String, val erste: String? = null) {
        /** Die Überschrift über dem Feld. */
        val titel: String get() = when {
            erste != null -> Texte.t(Tx.NOCH_EINMAL)
            art == "password" -> Texte.t(Tx.NEUES_PASSWORT_FESTLEGEN)
            else -> Texte.t(Tx.NEUE_PIN_FESTLEGEN)
        }
        override fun toString() = "NeuerSchutz($wer, $art, zweite=${erste != null})"
    }

    /** Läuft gerade das Festlegen des eigenen Schutzes? Die Oberfläche
     *  zeigt dann [NeuerSchutz.titel] und leert das Feld nach jeder Eingabe. */
    var neuerSchutz: NeuerSchutz? = null
        private set

    /** Das Festlegen abbrechen — etwa bei „Anderes Profil". */
    fun neuenSchutzAbbrechen() { neuerSchutz = null }

    private fun anmeldenMitSchutz(wer: String, secret: String,
                                  senden: (geheim: String, neu: String?, neuArt: String) -> Unit) {
        val laufend = neuerSchutz?.takeIf { it.wer == wer }
        if (laufend == null) neuerSchutz = null
        if (laufend != null && laufend.erste == null) {
            // Erste Eingabe des neuen Schutzes: noch nichts schicken.
            neuerSchutz = laufend.copy(erste = secret)
            return
        }
        if (laufend != null && laufend.erste != secret) {
            neuerSchutz = laufend.copy(erste = null)
            lastError = Texte.t(Tx.EINGABEN_UNGLEICH)
            return
        }
        try {
            if (laufend != null) senden(laufend.code, secret, laufend.art)
            else senden(secret, null, "pin")
            neuerSchutz = null
            store.token = client.token
            aussenNachAnmeldung()
            angemeldet(client.me())
        } catch (e: BobcineException) {
            val server = e as? BobcineException.Server
            neuerSchutz = when {
                // Der Server will einen eigenen Schutz — oder die Wahl
                // passte nicht (zu kurz …): von vorn, mit seiner Meldung.
                server?.code == "neue_pin_noetig" ->
                    NeuerSchutz(wer, laufend?.code ?: secret, server.art ?: laufend?.art ?: "pin")
                laufend != null && server?.status == 400 -> laufend.copy(erste = null)
                // Abgelaufen, zu viele Versuche, kein Netz: zurück zum
                // gewöhnlichen Feld; die Meldung des Servers bleibt stehen.
                else -> null
            }
            lastError = e.message
        }
    }

    fun chooseProfile(card: ProfileCard) {
        if (card.needsCode) stage = Stage.Unlocking(card) else unlock(card, "")
    }

    fun unlock(card: ProfileCard, secret: String, deviceName: String = DeviceProfile.current.name) {
        lastError = null
        anmeldenMitSchutz(card.id, secret) { geheim, neu, neuArt ->
            if (neu != null) client.unlock(card.id, geheim, deviceName, neu = neu, neuArt = neuArt)
            else client.unlock(card.id, geheim, deviceName)
        }
    }

    fun setUpOwner(name: String, password: String,
                   deviceName: String = DeviceProfile.current.name) {
        lastError = null
        try {
            client.setUpOwner(name, password, deviceName)
            store.token = client.token
            if (!ueberAussen) client.zurueckhaltenFuer = null
            heimBeweisLernen()
            angemeldet(client.me())
        } catch (e: BobcineException) {
            lastError = e.message
        }
    }

    fun redeemInvite(code: String, name: String, pin: String) =
        redeemInvite(code, name, if (pin.isEmpty()) "none" else "pin", pin)

    /**
     * Eine Einladung einlösen und gleich angemeldet sein. [lockKind] ist
     * password, pin oder none — wie im Browser. Was offensichtlich nicht
     * geht (zu kurzer PIN, leerer Name), meldet [Einladung.pruefen], bevor
     * der Code beim Server verbraucht wird.
     */
    fun redeemInvite(code: String, name: String, lockKind: String, secret: String) {
        lastError = Einladung.pruefen(code, name, lockKind, secret)
        if (lastError != null) return
        try {
            client.redeemInvite(Einladung.codeSaubern(code), name.trim(), lockKind,
                                if (lockKind == "none") "" else secret)
        } catch (e: BobcineException) {
            lastError = e.message
            return
        }
        // Ab hier ist die Einladung eingelöst und dieses Gerät angemeldet.
        // Reisst es jetzt ab, hilft noch ein Anlauf — ein Fehler im Formular
        // hiesse noch einmal tippen, und dann „schon benutzt".
        store.token = client.token
        aussenNachAnmeldung()
        try {
            angemeldet(Serversuche.beharrlich { client.me() })
        } catch (e: BobcineException) {
            if (!mitGespeichertemToken()) zurProfilwahl()
        }
    }

    /**
     * Zur Profilwahl, ohne sich abzumelden — etwa von der Eingabe eines
     * Einladungscodes zurück. Steht der Server nicht, bleibt alles, wie es ist.
     */
    fun zurProfilwahl() {
        if (stage is Stage.SignedIn) return
        try { stage = profilwahl() } catch (e: BobcineException) { lastError = e.message }
    }

    // ---------------------------------------------------------- Mit Code

    /**
     * Einen Code holen, den jemand an einem anderen Gerät freigibt. Null,
     * wenn es nicht ging — die Meldung steht dann in [lastError].
     */
    fun codeStarten(deviceName: String = DeviceProfile.current.name): AnmeldeCode? {
        lastError = null
        return try {
            client.codeStarten(deviceName)
        } catch (e: BobcineException) {
            lastError = e.message
            null
        }
    }

    /**
     * Einmal nachfragen. Ist der Code freigegeben, wird das Token gemerkt
     * und die App ist angemeldet — wie nach dem Entsperren eines Profils.
     */
    fun codeNachfragen(geheim: String): CodeStand {
        return try {
            client.codeAbfragen(geheim) ?: return CodeStand.WARTET
            store.token = client.token
            aussenNachAnmeldung()
            lastError = null
            angemeldet(client.me())
            CodeStand.ANGEMELDET
        } catch (e: BobcineException.Server) {
            if (e.status == 410) CodeStand.ABGELAUFEN else { lastError = e.message; CodeStand.FEHLER }
        } catch (e: BobcineException) {
            lastError = e.message
            CodeStand.FEHLER
        }
    }

    /**
     * Einen Code freigeben, der an einem anderen Gerät steht — angemeldet.
     * Zurück kommt der Name des Geräts, sonst null und die Meldung in
     * [lastError].
     */
    fun codeFreigeben(code: String): String? {
        lastError = null
        if (!Anmeldecode.vollstaendig(code)) {
            lastError = Texte.t(Tx.CODE_SECHS_ZIFFERN)
            return null
        }
        return try {
            client.codeFreigeben(code)
        } catch (e: BobcineException) {
            lastError = e.message
            null
        }
    }

    /** Dieses Gerät beim Server abmelden; Fehler zählen nicht. */
    private fun abmeldenBeimServer(c: ApiClient) {
        if (!c.isSignedIn) return
        try { c.geraetAbmelden() } catch (e: BobcineException) { /* nicht erreichbar oder schon abgemeldet */ }
    }

    fun signOut() {
        neuerSchutz = null
        // Der Suchverlauf geht mit dem Abmelden — das nächste Profil auf
        // diesem Gerät soll ihn nicht finden.
        val konto = me?.account?.id
        aktiverServer?.let { s ->
            if (konto != null) serverliste?.suchverlaufSetzen(s.id, konto, emptyList())
            serverliste?.offlineKontoMerken(s.id, null)
        }
        abmeldenBeimServer(client)
        store.token = null
        client.signOut()
        stage = try {
            profilwahl()
        } catch (e: BobcineException) {
            Stage.NeedsServer(e.message)
        }
    }

    /** Nach einer Änderung an den eigenen Einstellungen neu laden. */
    fun refreshMe() {
        if (stage !is Stage.SignedIn) return
        try { angemeldet(client.me()) } catch (e: BobcineException) { /* später */ }
    }

    /**
     * Ab wann ein Film als gesehen gilt. Wer den Abspann überspringt, hat
     * ihn trotzdem gesehen.
     */
    companion object { const val FINISHED_AT = 0.92 }
}

/** „1:24:07" oder „7:12" */
fun clock(seconds: Double): String {
    if (seconds.isNaN() || seconds.isInfinite() || seconds < 0) return "0:00"
    val total = seconds.toInt()
    val h = total / 3600
    val m = (total / 60) % 60
    val s = total % 60
    return if (h > 0) "%d:%02d:%02d".format(h, m, s) else "%d:%02d".format(m, s)
}
