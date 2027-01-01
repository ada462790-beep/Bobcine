// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package org.bobcine.app

import android.Manifest
import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.PendingIntent
import android.content.Context
import android.content.Intent
import android.content.pm.ServiceInfo
import android.net.Uri
import android.os.Build
import androidx.activity.compose.BackHandler
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.selection.selectable
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Download
import androidx.compose.material.icons.filled.DownloadForOffline
import androidx.compose.material.icons.filled.ErrorOutline
import androidx.compose.material.icons.filled.FileDownloadOff
import androidx.compose.material.icons.filled.Movie
import androidx.compose.material.icons.filled.PlayArrow
import androidx.compose.material.icons.outlined.Delete
import androidx.compose.material.icons.outlined.FileDownload
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.compose.ui.viewinterop.AndroidView
import androidx.core.app.NotificationCompat
import androidx.core.graphics.drawable.toBitmap
import androidx.media3.common.MediaItem
import androidx.media3.exoplayer.ExoPlayer
import androidx.media3.ui.PlayerView
import androidx.work.BackoffPolicy
import androidx.work.Constraints
import androidx.work.CoroutineWorker
import androidx.work.ExistingWorkPolicy
import androidx.work.ForegroundInfo
import androidx.work.WorkInfo
import androidx.work.NetworkType
import androidx.work.OneTimeWorkRequestBuilder
import androidx.work.WorkManager
import androidx.work.WorkerParameters
import androidx.work.workDataOf
import coil.compose.AsyncImage
import coil.imageLoader
import coil.request.ImageRequest
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import kotlinx.coroutines.sync.withPermit
import kotlinx.coroutines.withContext
import org.bobcine.core.*
import java.io.File
import java.util.concurrent.TimeUnit

// ---------------------------------------------------------------- Ablage

/** Wem ein Download gehört: ein Profil auf einem Server. */
data class DownloadKonto(val konto: String, val server: String)

/**
 * Wo heruntergeladene Filme liegen: im eigenen Ordner der App auf dem
 * Gerät (keine Berechtigung nötig, beim Deinstallieren weg). Neben jeder
 * Datei eine kleine JSON-Datei mit dem, was die Liste und der Player ohne
 * Netz brauchen — und dem Stand beim Offline-Schauen, bis er beim Server
 * ist —, dazu das Bild für die Liste.
 *
 * Downloads gehören einem Profil auf einem Server: die Liste zeigt nur
 * die des angemeldeten Profils, und jedes Profil hat seine eigene Datei.
 * Früher teilten sich zwei Profile den Eintrag eines Titels; das zweite
 * sah dann gar keinen Knopf. Solche Einträge gelten weiter ([stamm]).
 */
internal class DownloadAblage(private val context: Context) {
    // Bis Android 10 liest im äusseren Ordner jede App mit, die den Speicher
    // lesen darf. Dort liegt Neues darum im inneren; wer aussen schon
    // Downloads hat, behält sie da, bis der letzte gelöscht ist.
    private val ordner: File
        get() {
            val aussen = context.getExternalFilesDir(null)?.let { File(it, "downloads") }
            val nimmAussen = aussen != null &&
                (Build.VERSION.SDK_INT >= Build.VERSION_CODES.R || !aussen.list().isNullOrEmpty())
            return (if (nimmAussen) aussen!! else File(context.filesDir, "downloads")).also { it.mkdirs() }
        }

    /** Der gemeinsame Anfang aller Dateien eines Downloads. */
    fun stamm(itemId: String, k: DownloadKonto): String {
        val alt = Herunterladen.sichererName(itemId)
        val daVorher = lesenStamm(alt)?.let { it.kontoId == k.konto && it.serverId == k.server } == true
        return if (daVorher) alt else alt + "-" + Integer.toHexString((k.konto + "|" + k.server).hashCode())
    }

    private fun stamm(d: Heruntergeladen) = stamm(d.itemId, DownloadKonto(d.kontoId, d.serverId))

    private fun metaDatei(stamm: String) = File(ordner, "$stamm.json")

    /** Die Datei des Films selbst. */
    fun datei(d: Heruntergeladen): File = File(ordner, stamm(d) + "-" + Herunterladen.sichererName(d.dateiname))

    /** Das Bild für die Liste — es steht auch ohne Netz da. */
    fun bild(d: Heruntergeladen): File = File(ordner, stamm(d) + ".bild")

    fun lesenStamm(stamm: String): Heruntergeladen? =
        metaDatei(stamm).takeIf { it.exists() }?.let { Heruntergeladen.aus(it.readText()) }

    fun lesen(itemId: String, k: DownloadKonto): Heruntergeladen? = lesenStamm(stamm(itemId, k))

    /** Alle Downloads dieses Profils, die neuesten zuerst. */
    fun alle(k: DownloadKonto): List<Heruntergeladen> =
        (ordner.listFiles { f -> f.name.endsWith(".json") } ?: emptyArray())
            .sortedByDescending { it.lastModified() }
            .mapNotNull { Heruntergeladen.aus(it.readText()) }
            .filter { it.kontoId == k.konto && it.serverId == k.server }

    /** Alle Downloads auf dem Gerät, gleich welches Profil und welcher Server. */
    fun alleAufDemGeraet(): List<Heruntergeladen> =
        (ordner.listFiles { f -> f.name.endsWith(".json") } ?: emptyArray())
            .mapNotNull { Heruntergeladen.aus(it.readText()) }

    /** Wie viel auf dem Gerät noch frei ist, in Bytes. */
    fun frei(): Long = ordner.usableSpace

    /** Schreiben — über eine Zwischendatei, damit nie eine halbe übrig bleibt. */
    fun schreiben(d: Heruntergeladen): Unit = synchronized(sperre) {
        val ziel = metaDatei(stamm(d))
        val tmp = File(ordner, ziel.name + ".tmp")
        tmp.writeText(d.alsJson())
        if (!tmp.renameTo(ziel)) { ziel.delete(); tmp.renameTo(ziel) }
    }

    /** Nur, wenn es den Eintrag noch gibt — ein gelöschter Download kommt so nicht zurück. */
    fun aktualisieren(d: Heruntergeladen): Unit = synchronized(sperre) {
        if (metaDatei(stamm(d)).exists()) schreiben(d)
    }

    /** Den Eintrag, wie er jetzt gerade ist, ändern — falls es ihn noch gibt. */
    fun aendern(d: Heruntergeladen, wie: (Heruntergeladen) -> Heruntergeladen): Unit = synchronized(sperre) {
        lesenStamm(stamm(d))?.let { schreiben(wie(it)) }
    }

    fun loeschen(d: Heruntergeladen): Unit = synchronized(sperre) {
        // Den Stamm vorher: Ohne den Eintrag wäre es bei einem alten ein anderer.
        val stamm = stamm(d)
        datei(d).delete()
        bild(d).delete()
        metaDatei(stamm).delete()
    }

    /**
     * Mit dem Server abgleichen, sobald es wieder Netz gibt: Der Stand vom
     * Offline-Schauen geht hin, ein weiterer von dort kommt her
     * ([Herunterladen.abgleichen]). Was nicht ankommt, bleibt markiert und
     * versucht es beim nächsten Mal wieder. [kind]: ein Kinderprofil. Blockiert.
     */
    fun abgleichen(client: ApiClient, k: DownloadKonto, kind: Boolean) {
        for (d in alle(k).filter { it.fertig }) {
            val neu = try {
                Herunterladen.abgleichen(client, d, kind)
            } catch (e: BobcineException.Server) {
                continue
            } catch (e: BobcineException) {
                return // kein Netz oder kein Server — später noch einmal
            }
            // Wurde inzwischen weitergeschaut, zählt das Neuere.
            if (neu != d) aendern(d) { if (it.stelle == d.stelle) neu else it.copy(gesperrt = neu.gesperrt) }
        }
    }

    companion object {
        /** Eine für alle: Liste, Player und Arbeiter haben je ihre eigene Ablage auf denselben Dateien. */
        private val sperre = Any()

        /** Einen Download anstossen — er läuft weiter, auch wenn die App zu ist. */
        fun starten(context: Context, d: Heruntergeladen) {
            val ablage = DownloadAblage(context)
            ablage.schreiben(d)
            einreihen(context, ablage.stamm(d), ExistingWorkPolicy.KEEP)
        }

        /**
         * Nach dem Anmelden: Was dieses Profil noch unterwegs hat, gleich
         * weiterladen, statt die Wartezeit nach dem letzten Versuch
         * abzusitzen — und auch, was gar niemand mehr lädt. Blockiert.
         */
        fun anstossen(context: Context, k: DownloadKonto) {
            val ablage = DownloadAblage(context)
            for (d in ablage.alle(k).filter { it.zustand in DownloadStatus.LAUFEND }) {
                val stamm = ablage.stamm(d)
                val laeuft = WorkManager.getInstance(context).getWorkInfosForUniqueWork(DownloadArbeiter.name(stamm)).get()
                    .any { it.state == WorkInfo.State.RUNNING }
                if (!laeuft) einreihen(context, stamm, ExistingWorkPolicy.REPLACE)
            }
        }

        private fun einreihen(context: Context, stamm: String, wenn: ExistingWorkPolicy) {
            val auftrag = OneTimeWorkRequestBuilder<DownloadArbeiter>()
                .setInputData(workDataOf(DownloadArbeiter.ITEM to stamm))
                .setConstraints(Constraints.Builder().setRequiredNetworkType(NetworkType.CONNECTED).build())
                // Ein vorbereiteter Download fragt mit wachsendem Abstand nach,
                // ob der Server fertig ist — kein Dauerfragen.
                .setBackoffCriteria(BackoffPolicy.LINEAR, 20, TimeUnit.SECONDS)
                .addTag(DownloadArbeiter.TAG)
                .build()
            WorkManager.getInstance(context)
                .enqueueUniqueWork(DownloadArbeiter.name(stamm), wenn, auftrag)
        }

        /** Wie [entfernen], und den Auftrag beim Server abbrechen (best effort). Blockiert. */
        fun entfernen(context: Context, d: Heruntergeladen, client: ApiClient?) {
            if (d.auftragId.isNotEmpty() && !d.fertig) {
                try { client?.downloadAuftragLoeschen(d.auftragId) } catch (e: BobcineException) { }
            }
            entfernen(context, d)
        }

        fun entfernen(context: Context, d: Heruntergeladen) {
            val ablage = DownloadAblage(context)
            WorkManager.getInstance(context).cancelUniqueWork(DownloadArbeiter.name(ablage.stamm(d)))
            ablage.loeschen(d)
        }

        /**
         * Alle Downloads eines Servers entfernen — mit [kontoId] nur die
         * dieses Profils. Nach dem Löschen des eigenen Kontos oder dem
         * Entfernen des Servers: Die Liste zeigt nur die Downloads des
         * angemeldeten Profils auf dem gewählten Server; die übrigen lagen
         * sonst unsichtbar und für immer auf dem Gerät, oft Gigabytes.
         */
        fun alleEntfernen(context: Context, serverId: String, kontoId: String? = null) {
            DownloadAblage(context).alleAufDemGeraet()
                .filter { it.serverId == serverId && (kontoId == null || it.kontoId == kontoId) }
                .forEach { entfernen(context, it) }
        }
    }
}

// ---------------------------------------------------------------- Im Hintergrund

/**
 * Lädt eine Datei herunter — als Arbeit von WorkManager, mit einer
 * Benachrichtigung, die den Fortschritt zeigt. Bricht die Verbindung ab,
 * versucht WorkManager es später wieder, und der Download setzt dort fort,
 * wo er war (Range).
 */
class DownloadArbeiter(context: Context, params: WorkerParameters) : CoroutineWorker(context, params) {

    companion object {
        const val ITEM = "itemId"
        const val TAG = "bobcine-download"
        const val KANAL = "downloads"
        fun name(stamm: String) = "download-$stamm"

        /**
         * Höchstens zwei Dateien auf einmal: Eine ganze Staffel wären sonst
         * zwanzig Übertragungen nebeneinander — der Server lehnt die meisten
         * ab, und von einer Folge hätte man erst etwas, wenn alle da sind.
         */
        private val plaetze = kotlinx.coroutines.sync.Semaphore(2)
    }

    override suspend fun doWork(): Result {
        val stamm = inputData.getString(ITEM) ?: return Result.failure()
        val ablage = DownloadAblage(applicationContext)
        val d = ablage.lesenStamm(stamm) ?: return Result.failure()
        if (d.fertig) return Result.success()
        // Wartet hier, bis einer der Plätze frei ist. Dauert das dem System
        // zu lange, hält es die Arbeit an und versucht sie später wieder.
        return plaetze.withPermit { laden(ablage, d) }
    }

    private suspend fun laden(ablage: DownloadAblage, d: Heruntergeladen): Result {
        // Geladen wird mit dem Token, das gerade gilt. Ist ein anderes Profil
        // angemeldet (oder keines), wartet der Download: Er liefe sonst mit
        // dessen Rechten, und der Titel stünde in dessen Mitteilungen.
        val store = (applicationContext as BobcineApplication).store
        if (store.aktiv?.id == d.serverId && store.offlineKonto(d.serverId) != d.kontoId) {
            ablage.aktualisieren(d.copy(zustand = Heruntergeladen.WARTET, fehler = null))
            return Result.retry()
        }
        val client = try {
            clientFuer(d.serverId)
        } catch (e: BobcineException) {
            // Zu Hause antwortet etwas, das sich nicht als dieser Server
            // ausweist (Aussenweg): später noch einmal, ohne Token dorthin.
            ablage.aktualisieren(d.copy(zustand = Heruntergeladen.LAEDT,
                                        fehler = tx(R.string.wartet_auf_den_server)))
            return Result.retry()
        }
        if (client == null) {
            ablage.aktualisieren(d.copy(zustand = Heruntergeladen.FEHLER,
                fehler = tx(R.string.wechsle_in_bobcine_zu_diesem)))
            return Result.failure()
        }
        try {
            setForeground(vordergrund(d))
        } catch (e: IllegalStateException) {
            // Android 12+ lässt aus dem Hintergrund keinen Vordergrunddienst
            // starten. Dann eben ohne — WorkManager setzt später fort.
        }
        val ziel = ablage.datei(d)
        var zuletzt = 0L
        if (d.auftragId.isEmpty()) ablage.aktualisieren(d.copy(zustand = Heruntergeladen.LAEDT, geladen = ziel.length(), fehler = null))
        // Vorbereiteter Download: erst, wenn der Server fertig ist.
        var pfad: String? = null
        if (d.auftragId.isNotEmpty()) {
            val auftrag = try {
                withContext(Dispatchers.IO) { client.downloadAuftrag(d.auftragId) }
            } catch (e: BobcineException.Unreachable) {
                ablage.aktualisieren(d.copy(fehler = tx(R.string.wartet_auf_den_server)))
                return Result.retry()
            } catch (e: BobcineException) {
                ablage.aktualisieren(d.copy(zustand = Heruntergeladen.FEHLER, fehler = Herunterladen.meldung(e)))
                return Result.failure()
            }
            when {
                auftrag == null -> {
                    ablage.aktualisieren(d.copy(zustand = Heruntergeladen.FEHLER, fehler = tx(R.string.dl_auftrag_weg)))
                    return Result.failure()
                }
                auftrag.gescheitert -> {
                    ablage.aktualisieren(d.copy(zustand = Heruntergeladen.FEHLER, fehler = tx(R.string.dl_vorbereiten_gescheitert)))
                    return Result.failure()
                }
                !auftrag.fertig -> {
                    ablage.aktualisieren(d.copy(
                        zustand = if (auftrag.zustand == "laeuft") Heruntergeladen.VORBEREITEN else Heruntergeladen.WARTET,
                        vorbereitet = auftrag.prozent, groesse = auftrag.groesse, fehler = null))
                    return Result.retry()
                }
            }
            pfad = client.vorbereitetPfad(auftrag!!)
            ablage.aktualisieren(d.copy(zustand = Heruntergeladen.LAEDT, groesse = auftrag.groesse, fehler = null))
        }
        return try {
            withContext(Dispatchers.IO) {
                client.herunterladen(d.fileId, ziel, pfad = pfad ?: "/stream/${d.fileId}/download",
                    erwartet = d.groesse,
                    fortschritt = { geladen, gesamt ->
                        val jetzt = System.currentTimeMillis()
                        if (zuletzt == 0L || jetzt - zuletzt > 1000) {
                            zuletzt = jetzt
                            val neu = d.copy(zustand = Heruntergeladen.LAEDT, geladen = geladen,
                                             groesse = if (gesamt > 0) gesamt else d.groesse, fehler = null)
                            ablage.aktualisieren(neu)
                            setForegroundAsync(vordergrund(neu))
                        }
                    },
                    weiter = { !isStopped })
            }
            if (isStopped) {
                Result.retry()
            } else {
                val groesse = ziel.length()
                ablage.aktualisieren(d.copy(zustand = Heruntergeladen.FERTIG, geladen = groesse,
                                            groesse = groesse, fehler = null))
                // Die vorbereitete Datei beim Server gleich wegräumen.
                if (d.auftragId.isNotEmpty()) {
                    withContext(Dispatchers.IO) {
                        try { client.downloadAuftragLoeschen(d.auftragId) } catch (e: BobcineException) { }
                    }
                }
                Result.success()
            }
        } catch (e: BobcineException.Unreachable) {
            ablage.aktualisieren(d.copy(zustand = Heruntergeladen.LAEDT, geladen = ziel.length(),
                                        fehler = tx(R.string.wartet_auf_den_server)))
            Result.retry()
        } catch (e: BobcineException) {
            // Die Zahl der Dateien pro Tag ist erreicht: warten statt aufgeben —
            // mit dem Satz des Servers, sonst wüsste niemand, worauf.
            if ((e as? BobcineException.Server)?.code == "zu_viele_downloads") {
                ablage.aktualisieren(d.copy(zustand = Heruntergeladen.WARTET, geladen = ziel.length(), fehler = e.message))
                return Result.retry()
            }
            ablage.aktualisieren(d.copy(zustand = Heruntergeladen.FEHLER, geladen = ziel.length(),
                                        fehler = Herunterladen.meldung(e)))
            Result.failure()
        }
    }

    /**
     * Ein Client für den Server des Downloads. Nur für den gewählten Server
     * — dessen Adresse und Token kennt die Ablage. Läuft die App noch, wird
     * ihr Client genommen (mit seinem Medienschlüssel).
     */
    private fun clientFuer(serverId: String): ApiClient? {
        val app = applicationContext as BobcineApplication
        val store = app.store
        if (store.aktiv?.id != serverId) return null
        val eintrag = store.aktiv ?: return null
        // Muss der Server zu Hause den Beweis erbringen (Aussenweg.heimPflicht),
        // immer ein eigener Client, der ihn verlangt: Im Hintergrund merkt
        // die App keinen Netzwechsel in ein fremdes WLAN mit derselben Adresse.
        val pflicht = Aussenweg.heimPflicht(eintrag)
        app.client?.takeIf { it.isSignedIn && !pflicht }?.let { c ->
            // Mit zwei Wegen: Liegt die App im Hintergrund, merkt sie keinen
            // Netzwechsel — ihr Client kann noch auf einer Adresse stehen,
            // die von hier aus niemand mehr erreicht. Dann einen eigenen
            // Client, der den Weg selbst wählt.
            if (Aussenweg.fuer(eintrag) == null) return c
            try {
                c.hello(Aussenweg.HALLO_FRIST)
                return c
            } catch (e: BobcineException) {
                // weiter unten: eigener Client
            }
        }
        val token = store.token ?: return null
        val c = ApiClient(eintrag.adresse).also { it.pinnen(eintrag.fingerabdruck) }
        // Mit einer Adresse von aussen: zu Hause zuerst, sonst von aussen —
        // das Token kommt erst danach dazu (Aussenweg prüft Kennung und
        // Beweis; das Token selbst geht dabei nicht über die Leitung).
        // Antwortet keine, bleibt die zu Hause; der Download meldet sich dann.
        // Unter http zu Hause verlangt Aussenweg auch dort den Beweis; ist er
        // Pflicht und scheitert, oder antwortet zu Hause ein anderer Server,
        // geht das Token nicht hin.
        if (Aussenweg.fuer(eintrag) != null || Aussenweg.heimPruefbar(eintrag)) {
            try {
                val weg = Aussenweg.waehlen(c, eintrag, token = token)
                if (!weg.aussen && Aussenweg.fremd(eintrag, weg.hello)) return null
                if (weg.heimBewiesen) store.heimBewiesen(eintrag.id)
            } catch (e: BobcineException) {
                if (pflicht) throw e
                // sonst zu Hause; der Download meldet sich dann
            }
        }
        c.token = token
        return c
    }

    private fun vordergrund(d: Heruntergeladen): ForegroundInfo {
        val nm = applicationContext.getSystemService(Context.NOTIFICATION_SERVICE) as NotificationManager
        // Jedes Mal anlegen: ein bestehender Kanal behält alles ausser dem
        // Namen — der folgt so der Sprache, die gerade gilt.
        nm.createNotificationChannel(NotificationChannel(KANAL, tx(R.string.downloads), NotificationManager.IMPORTANCE_LOW))
        val oeffnen = PendingIntent.getActivity(applicationContext, 0,
            Intent(applicationContext, MainActivity::class.java).addFlags(Intent.FLAG_ACTIVITY_SINGLE_TOP),
            PendingIntent.FLAG_IMMUTABLE)
        val n = NotificationCompat.Builder(applicationContext, KANAL)
            .setSmallIcon(R.drawable.ic_stat_bobcine)
            .setContentTitle(d.titel)
            .setContentText(when {
                d.zustand != Heruntergeladen.LAEDT -> DownloadStatus.text(d)
                d.groesse > 0 -> tx(R.string.x_von_x, d.prozent, Herunterladen.groesse(d.groesse))
                else -> tx(R.string.wird_heruntergeladen)
            })
            .setProgress(100, d.prozent, d.groesse <= 0)
            .setOngoing(true)
            .setOnlyAlertOnce(true)
            .setContentIntent(oeffnen)
            .build()
        val nr = d.itemId.hashCode()
        return if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) {
            ForegroundInfo(nr, n, ServiceInfo.FOREGROUND_SERVICE_TYPE_DATA_SYNC)
        } else {
            ForegroundInfo(nr, n)
        }
    }
}

// ---------------------------------------------------------------- Herunterladen von der Titelseite

/** Warum ein Titel sich nicht herunterladen lässt — [info] ist die Antwort des Servers. */
private fun downloadHindernis(info: DownloadInfo?): String? = when {
    // Ein älterer Server kennt Downloads nicht.
    info == null -> tx(R.string.dl_server_kennt_es_nicht)
    !info.erlaubt -> Texte.t(Tx.DOWNLOAD_NICHT_FREIGEGEBEN)
    info.dateien.isEmpty() -> tx(R.string.dl_keine_datei)
    else -> null
}

/**
 * Herunterladen auf der Titelseite: der Knopf eines Films, das Symbol
 * neben jeder Folge und „Staffel herunterladen" laufen über dieselbe
 * Stelle. Sie weiss, was schon auf dem Gerät liegt ([stand]), ob das
 * Profil darf ([hindernis]), und stellt die Fragen nach Fassung und
 * Qualität ([Dialoge]).
 */
@Stable
internal class DownloadSteuerung(private val model: BobcineViewModel, private val context: Context) {
    private val ablage = DownloadAblage(context)

    /** Was auf dem Gerät liegt oder unterwegs ist, nach Titel. */
    var staende by mutableStateOf<Map<String, Heruntergeladen>>(emptyMap())
        private set

    /** Warum es nicht geht — null: es geht, oder die Antwort steht noch aus. */
    var hindernis by mutableStateOf<String?>(null)
        private set

    /** Zu welchem Titel gerade gefragt wird — dann dreht sich dort ein Kreis. */
    var fragt by mutableStateOf<Set<String>>(emptySet())
        private set

    var meldung by mutableStateOf<String?>(null)

    private var wahl by mutableStateOf<Wahl?>(null)

    /** Was zu entscheiden ist: ein Titel mit seiner Datei, oder eine ganze Staffel. */
    private class Wahl(val titel: List<Pair<Item, DownloadDatei>>, val fassungen: List<DownloadDatei>, val vorbereiten: Boolean) {
        val mehrere get() = titel.size > 1
    }

    fun stand(itemId: String): Heruntergeladen? = staende[itemId]

    suspend fun auffrischen() {
        val k = model.downloadKonto ?: return
        staende = withContext(Dispatchers.IO) { ablage.alle(k) }.associateBy { it.itemId }
    }

    /** Vorab fragen, ob dieses Profil den Titel herunterladen darf. */
    suspend fun pruefen(itemId: String) {
        val antwort = model.abfragen { it.downloadInfo(itemId) }
        // Keine Antwort ist kein Nein: Dann bleibt der Knopf, und ein Tipp fragt noch einmal.
        hindernis = if (antwort.fehler != null) null else downloadHindernis(antwort.wert)
    }

    /** Einen Titel herunterladen, oder alle Folgen einer Staffel, die noch fehlen. */
    fun starten(titel: List<Item>) {
        val fehlt = titel.filter { t -> stand(t.id).let { it == null || it.zustand == Heruntergeladen.FEHLER } }
        if (fehlt.isEmpty() || fragt.isNotEmpty()) return
        fragt = fehlt.map { it.id }.toSet()
        meldung = null
        model.nebenbei {
            val gefunden = mutableListOf<Pair<Item, DownloadInfo>>()
            for (t in fehlt) {
                val antwort = model.abfragen { it.downloadInfo(t.id) }
                if (antwort.fehler != null) { meldung = antwort.fehler; break }
                val grund = downloadHindernis(antwort.wert)
                // Fehlt bei einer Staffel eine einzelne Datei, bleibt der Rest.
                if (grund != null && (antwort.wert?.erlaubt != true || fehlt.size == 1)) { meldung = grund; break }
                antwort.wert?.takeIf { it.dateien.isNotEmpty() }?.let { gefunden += t to it }
            }
            fragt = emptySet()
            if (meldung != null || gefunden.isEmpty()) return@nebenbei
            val erste = gefunden.first().second
            val w = Wahl(gefunden.map { (t, i) -> t to i.dateien.first() },
                         if (gefunden.size == 1) erste.dateien else erste.dateien.take(1), erste.vorbereiten)
            // Nichts zu entscheiden: gleich los.
            if (!w.mehrere && w.fassungen.size == 1 && !(w.vorbereiten && w.fassungen[0].stufen.size > 1))
                laden(w.titel, null, true)
            else wahl = w
        }
    }

    private suspend fun laden(titel: List<Pair<Item, DownloadDatei>>, stufe: DownloadStufe?, dringend: Boolean) {
        val k = model.downloadKonto ?: return
        // Bei einer kleineren Stufe ist die Grösse erst danach bekannt; das
        // Original muss jetzt schon Platz haben.
        if (stufe == null || stufe.original) {
            val braucht = titel.sumOf { it.second.groesse }
            val frei = withContext(Dispatchers.IO) { ablage.frei() }
            if (braucht + PLATZ_RESERVE > frei) {
                meldung = tx(R.string.dl_kein_platz, Herunterladen.groesse(braucht), Herunterladen.groesse(frei),
                             Herunterladen.groesse(PLATZ_RESERVE))
                return
            }
        }
        for ((item, datei) in titel) {
            val basis = Heruntergeladen(
                itemId = item.id, fileId = datei.fileId,
                titel = if (item.kind == "episode") item.kartenTitel else item.title,
                unterzeile = if (item.kind == "episode")
                    listOf(Titelseite.folgenKennungKurz(item), item.title).filter { it.isNotBlank() }.distinct().joinToString(" · ")
                else item.jahresText ?: "",
                dateiname = datei.dateiname, groesse = datei.groesse, zustand = Heruntergeladen.WARTET,
                dauer = item.runtimeSeconds, kontoId = k.konto, serverId = k.server,
                stufe = DownloadStufe.ORIGINAL, hoehe = datei.hoehe,
                staffel = item.seasonNo.takeIf { item.kind == "episode" }, folge = item.episodeNo.takeIf { item.kind == "episode" },
                folgenTitel = if (item.kind == "episode") item.title else "")
            val d = if (stufe == null || stufe.original) basis else {
                // Eine kleinere Stufe: erst beim Server bestellen, dann wartet
                // der Arbeiter, bis die Datei fertig ist.
                val codecs = DeviceProfile.current.codecs.filter { it == "h264" || it == "hevc" }
                val antwort = model.abfragen { it.downloadVorbereiten(datei.fileId, stufe.id, dringend, codecs) }
                val auftrag = antwort.wert
                if (auftrag == null) {
                    meldung = antwort.fehler
                    break
                }
                basis.copy(auftragId = auftrag.id, stufe = stufe.id, dringend = dringend,
                    dateiname = auftrag.dateiname.ifEmpty { datei.dateiname }, groesse = auftrag.groesse,
                    zustand = if (auftrag.zustand == "laeuft") Heruntergeladen.VORBEREITEN else Heruntergeladen.WARTET)
            }
            withContext(Dispatchers.IO) { DownloadAblage.starten(context, d) }
            bildSichern(item, d)
        }
        auffrischen()
    }

    /** Das Poster für die Liste der Downloads mitnehmen — klappt es nicht, steht dort eben keins. */
    private fun bildSichern(item: Item, d: Heruntergeladen) {
        val url = model.client.posterUrl(item) ?: return
        model.nebenbei {
            withContext(Dispatchers.IO) {
                val bild = context.imageLoader.execute(
                    ImageRequest.Builder(context).data(url).allowHardware(false).build()).drawable?.toBitmap() ?: return@withContext
                try {
                    ablage.bild(d).outputStream().use { bild.compress(android.graphics.Bitmap.CompressFormat.JPEG, 85, it) }
                } catch (e: java.io.IOException) {
                    // Kein Platz oder Ordner weg: Beiwerk.
                }
            }
        }
    }

    @Composable
    fun Dialoge() {
        val w = wahl ?: return
        // Mehrere Fassungen desselben Films: erst welche.
        if (!w.mehrere && w.fassungen.size > 1) {
            AlertDialog(
                onDismissRequest = { wahl = null },
                title = { Text(tx(R.string.welche_fassung)) },
                text = {
                    Column {
                        w.fassungen.forEach { f ->
                            TextButton(onClick = {
                                val neu = Wahl(listOf(w.titel[0].first to f), listOf(f), w.vorbereiten)
                                if (w.vorbereiten && f.stufen.size > 1) wahl = neu
                                else { wahl = null; model.nebenbei { laden(neu.titel, null, true) } }
                            }) { Text(f.beschriftung) }
                        }
                    }
                },
                confirmButton = { TextButton(onClick = { wahl = null }) { Text(tx(R.string.abbrechen)) } },
            )
            return
        }
        val frei by produceState(0L, w) { value = withContext(Dispatchers.IO) { ablage.frei() } }
        QualitaetDialog(w.titel.map { it.second }, w.vorbereiten, frei, onAbbrechen = { wahl = null }) { stufe, dringend ->
            wahl = null
            model.nebenbei { laden(w.titel, stufe, dringend) }
        }
    }

    private companion object {
        /** So viel bleibt auf dem Gerät mindestens frei. */
        const val PLATZ_RESERVE = 300_000_000L
    }
}

/** Die [DownloadSteuerung] einer Seite; solange etwas läuft, frischt sie alle zwei Sekunden auf. */
@Composable
internal fun rememberDownloads(model: BobcineViewModel): DownloadSteuerung {
    val context = LocalContext.current.applicationContext
    val dl = remember(model) { DownloadSteuerung(model, context) }
    LaunchedEffect(dl) { dl.auffrischen() }
    val laeuft = dl.staende.values.any { it.zustand in DownloadStatus.LAUFEND }
    LaunchedEffect(dl, laeuft) {
        while (laeuft) { delay(2000); dl.auffrischen() }
    }
    return dl
}

/**
 * Der Knopf in der Symbolreihe der Titelseite. Er steht immer da: Darf das
 * Profil nicht herunterladen, ist er grau, und der Grund steht darunter
 * ([DownloadHinweis]) — statt dass er wortlos fehlt.
 */
@Composable
internal fun DownloadKnopf(model: BobcineViewModel, dl: DownloadSteuerung, item: Item, modifier: Modifier,
                           onZuDenDownloads: () -> Unit) {
    // Android 13+: ohne Erlaubnis keine Benachrichtigung — der Download läuft
    // trotzdem, man sieht ihn dann nur in der App.
    val erlaubnis = benachrichtigungErlauben()
    val d = dl.stand(item.id)
    when {
        d != null && d.fertig -> AktionsKnopf(Icons.Filled.DownloadForOffline, tx(R.string.geladen_kurz),
            beschreibung = tx(R.string.heruntergeladen), aktiv = true, modifier = modifier, onClick = onZuDenDownloads)
        d != null && d.zustand in DownloadStatus.LAUFEND -> AktionsKnopf(Icons.Outlined.FileDownload, DownloadStatus.kurz(d),
            beschreibung = DownloadStatus.text(d), modifier = modifier,
            symbol = { DownloadRing(d, 26.dp) }, onClick = onZuDenDownloads)
        dl.hindernis != null -> AktionsKnopf(Icons.Filled.FileDownloadOff, tx(R.string.download_kurz),
            beschreibung = tx(R.string.x_herunterladen, item.title) + ". " + dl.hindernis, enabled = false, modifier = modifier) {}
        item.id in dl.fragt -> AktionsKnopf(Icons.Outlined.FileDownload, tx(R.string.laedt), modifier = modifier,
            symbol = { DownloadRing(null, 26.dp) }) {}
        else -> {
            val fehler = d?.zustand == Heruntergeladen.FEHLER
            AktionsKnopf(if (fehler) Icons.Filled.ErrorOutline else Icons.Outlined.FileDownload,
                if (fehler) tx(R.string.erneut) else tx(R.string.download_kurz),
                // Für Bildschirmleser mit dem Titel: „Inception herunterladen".
                beschreibung = if (fehler) tx(R.string.erneut_herunterladen) else tx(R.string.x_herunterladen, item.title),
                farbe = Bobcine.bad.takeIf { fehler },
                modifier = modifier) { erlaubnis(); dl.starten(listOf(item)) }
        }
    }
}

/** Unter der Symbolreihe: warum es nicht geht, oder was schiefging. */
@Composable
internal fun DownloadHinweis(dl: DownloadSteuerung, item: Item) {
    val fehler = dl.meldung ?: dl.stand(item.id)?.takeIf { it.zustand == Heruntergeladen.FEHLER }?.fehler
    val text = fehler ?: dl.hindernis?.takeIf { dl.stand(item.id) == null } ?: return
    Text(text, color = if (fehler != null) Bobcine.bad else Bobcine.label2, fontSize = 13.sp,
         modifier = Modifier.padding(top = 8.dp))
}

/** Das Symbol am Ende einer Folgenzeile: laden, Fortschritt, fertig oder noch einmal. */
@Composable
internal fun FolgeDownload(dl: DownloadSteuerung, folge: Item, onZuDenDownloads: () -> Unit) {
    val erlaubnis = benachrichtigungErlauben()
    val d = dl.stand(folge.id)
    val laeuft = (d != null && d.zustand in DownloadStatus.LAUFEND) || folge.id in dl.fragt
    val gesperrt = dl.hindernis != null && d == null
    val beschreibung = when {
        d?.fertig == true -> tx(R.string.heruntergeladen)
        d != null && laeuft -> DownloadStatus.text(d)
        gesperrt -> tx(R.string.x_herunterladen, folge.title) + ". " + dl.hindernis
        d?.zustand == Heruntergeladen.FEHLER -> tx(R.string.erneut_herunterladen)
        // Mit dem Namen der Folge: In einer Staffel hiessen sonst alle Knöpfe gleich.
        else -> tx(R.string.x_herunterladen, folge.title)
    }
    IconButton(enabled = !gesperrt, onClick = {
        if (d?.fertig == true || laeuft) onZuDenDownloads()
        else { erlaubnis(); dl.starten(listOf(folge)) }
    }, modifier = Modifier.semantics { contentDescription = beschreibung }) {
        when {
            laeuft -> DownloadRing(d, 22.dp)
            d?.fertig == true -> Icon(Icons.Filled.DownloadForOffline, null, tint = Bobcine.good)
            d?.zustand == Heruntergeladen.FEHLER -> Icon(Icons.Filled.ErrorOutline, null, tint = Bobcine.bad)
            else -> Icon(Icons.Outlined.FileDownload, null, tint = if (gesperrt) Bobcine.label3.copy(alpha = 0.4f) else Bobcine.label2)
        }
    }
}

/** Der Ring mit dem Fortschritt; ohne bekannten Fortschritt dreht er sich. */
@Composable
internal fun DownloadRing(d: Heruntergeladen?, groesse: androidx.compose.ui.unit.Dp) {
    val prozent = when {
        d == null -> 0
        d.zustand == Heruntergeladen.VORBEREITEN -> d.vorbereitet
        d.zustand == Heruntergeladen.LAEDT -> d.prozent
        else -> 0
    }
    if (prozent > 0) CircularProgressIndicator(progress = { prozent / 100f }, color = Bobcine.accent, trackColor = Bobcine.fill,
                                               strokeWidth = 3.dp, modifier = Modifier.size(groesse).padding(2.dp))
    else CircularProgressIndicator(color = Bobcine.accent, trackColor = Bobcine.fill, strokeWidth = 3.dp,
                                   modifier = Modifier.size(groesse).padding(2.dp))
}

/** Fragt ab Android 13 einmal nach der Erlaubnis für Benachrichtigungen. */
@Composable
internal fun benachrichtigungErlauben(): () -> Unit {
    val frage = rememberLauncherForActivityResult(ActivityResultContracts.RequestPermission()) { }
    return { if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU) frage.launch(Manifest.permission.POST_NOTIFICATIONS) }
}

/** Was ein Download gerade tut — für Knopf, Liste und Benachrichtigung. */
internal object DownloadStatus {
    val LAUFEND = setOf(Heruntergeladen.LAEDT, Heruntergeladen.WARTET, Heruntergeladen.VORBEREITEN)

    /** Kurz, unter dem Symbol. */
    fun kurz(d: Heruntergeladen): String = when {
        d.zustand == Heruntergeladen.WARTET -> tx(R.string.wartet_kurz)
        d.zustand == Heruntergeladen.VORBEREITEN -> tx(R.string.prozent_x, d.vorbereitet)
        d.groesse > 0 -> tx(R.string.prozent_x, d.prozent)
        else -> tx(R.string.laedt)
    }

    fun text(d: Heruntergeladen): String = when (d.zustand) {
        Heruntergeladen.WARTET -> tx(R.string.dl_in_warteschlange)
        Heruntergeladen.VORBEREITEN -> tx(R.string.dl_wird_vorbereitet_x, d.vorbereitet)
        else -> if (d.groesse > 0) tx(R.string.laedt_x, d.prozent) else tx(R.string.laedt)
    }
}

/**
 * Qualität und Dringlichkeit wählen: das Original sofort, oder eine
 * kleinere Stufe, die der Server „dringend" (sofort) oder „hat Zeit"
 * (nachts) vorbereitet. Der Server bietet nur Stufen bis zum Original an.
 */
@Composable
private fun QualitaetDialog(
    // Eine Datei — oder alle einer Staffel: dann gelten die Stufen, die jede hat.
    dateien: List<DownloadDatei>,
    vorbereiten: Boolean,
    /** Was auf dem Gerät noch frei ist, in Bytes. */
    frei: Long,
    onAbbrechen: () -> Unit,
    onLos: (DownloadStufe?, Boolean) -> Unit,
) {
    val datei = dateien.first()
    val stufen = datei.stufen.filter { st -> st.original || (vorbereiten && dateien.all { d -> d.stufen.any { it.id == st.id } }) }
    val hevc = "hevc" in DeviceProfile.current.codecs
    var gewaehlt by remember(datei.fileId) { mutableStateOf(stufen.firstOrNull { !it.original } ?: stufen.firstOrNull()) }
    /** Die Grösse über alle Dateien; 0, wenn eine fehlt. */
    fun groesse(st: DownloadStufe): Long =
        dateien.map { d -> if (st.original) d.groesse else d.stufen.firstOrNull { it.id == st.id }?.groesseFuer(hevc) ?: 0L }
            .let { l -> if (l.any { it <= 0 }) 0L else l.sum() }
    var dringend by remember { mutableStateOf(true) }
    AlertDialog(
        onDismissRequest = onAbbrechen,
        title = { Text(tx(if (dateien.size > 1) R.string.staffel_herunterladen else R.string.dl_qualitaet)) },
        text = {
            Column(Modifier.verticalScrollable()) {
                // Bei einer Staffel zuerst, worum es geht: wie viele Folgen, wie
                // viel Platz sie brauchen und wie viel frei ist.
                if (dateien.size > 1) {
                    val braucht = gewaehlt?.let { groesse(it) } ?: 0L
                    Text(listOfNotNull(Texte.n(TxN.FOLGEN_ANZAHL, dateien.size),
                                       braucht.takeIf { it > 0 }?.let { tx(R.string.dl_etwa_x, Herunterladen.groesse(it)) }).joinToString(" · "),
                         color = Bobcine.label)
                    if (frei > 0) Text(tx(R.string.dl_frei_auf_dem_geraet, Herunterladen.groesse(frei)), color = Bobcine.label2, fontSize = 14.sp)
                    Spacer(Modifier.height(10.dp))
                }
                // Ein älterer Server nennt keine Stufen: dann nur das Original.
                if (stufen.isEmpty()) {
                    dateien.sumOf { it.groesse }.takeIf { it > 0 }?.let {
                        Text(tx(R.string.dl_etwa_x, Herunterladen.groesse(it)), color = Bobcine.label2)
                    }
                }
                stufen.forEach { st ->
                    Row(Modifier.fillMaxWidth().clip(RoundedCornerShape(10.dp))
                            .selectable(gewaehlt == st, role = Role.RadioButton) { gewaehlt = st }.heightIn(min = 48.dp),
                        verticalAlignment = Alignment.CenterVertically) {
                        RadioButton(selected = gewaehlt == st, onClick = null, modifier = Modifier.padding(horizontal = 12.dp))
                        Column {
                            Text(if (st.original) tx(R.string.dl_original) else st.id)
                            val zusatz = listOfNotNull(
                                tx(R.string.dl_original_sofort).takeIf { st.original },
                                groesse(st).takeIf { it > 0 }?.let { tx(R.string.dl_etwa_x, Herunterladen.groesse(it)) },
                            ).joinToString(" · ")
                            if (zusatz.isNotEmpty()) Text(zusatz, color = Bobcine.label2, fontSize = 13.sp)
                        }
                    }
                }
                if (gewaehlt?.original == false) {
                    Spacer(Modifier.height(12.dp))
                    Text(tx(R.string.dl_wann), fontWeight = FontWeight.SemiBold)
                    listOf(true to (R.string.dl_dringend to R.string.dl_dringend_text),
                           false to (R.string.dl_hat_zeit to R.string.dl_hat_zeit_text)).forEach { (wert, texte) ->
                        Row(Modifier.fillMaxWidth().clip(RoundedCornerShape(10.dp))
                                .selectable(dringend == wert, role = Role.RadioButton) { dringend = wert }.heightIn(min = 48.dp),
                            verticalAlignment = Alignment.CenterVertically) {
                            RadioButton(selected = dringend == wert, onClick = null, modifier = Modifier.padding(horizontal = 12.dp))
                            Column {
                                Text(tx(texte.first))
                                Text(tx(texte.second), color = Bobcine.label2, fontSize = 13.sp)
                            }
                        }
                    }
                }
            }
        },
        confirmButton = { TextButton(onClick = { onLos(gewaehlt, dringend) }) { Text(tx(R.string.herunterladen)) } },
        dismissButton = { TextButton(onClick = onAbbrechen) { Text(tx(R.string.abbrechen)) } },
    )
}

// ---------------------------------------------------------------- Liste

/**
 * „Downloads": was auf diesem Gerät liegt — zum Abspielen ohne Netz und zum
 * Löschen. Beim Öffnen geht der Stand vom Offline-Schauen an den Server,
 * falls es wieder Netz gibt. Mit [konto] auch ohne Anmeldung, wenn der
 * Server gerade nicht antwortet.
 */
@Composable
fun DownloadsScreen(model: BobcineViewModel, onBack: () -> Unit, onPlay: (Heruntergeladen) -> Unit,
                    konto: DownloadKonto? = model.downloadKonto) {
    val context = LocalContext.current
    val ablage = remember { DownloadAblage(context) }
    var liste by remember { mutableStateOf<List<Heruntergeladen>?>(null) }
    var frei by remember { mutableStateOf(0L) }
    var loeschen by remember { mutableStateOf<Heruntergeladen?>(null) }
    val scope = rememberCoroutineScope()

    LaunchedEffect(konto) {
        if (konto == null) { liste = emptyList(); return@LaunchedEffect }
        liste = withContext(Dispatchers.IO) { ablage.alle(konto) }
        frei = withContext(Dispatchers.IO) { ablage.frei() }
        if (model.me != null) withContext(Dispatchers.IO) { ablage.abgleichen(model.client, konto, model.me?.account?.isKid == true) }
        // Laufende Downloads: alle zwei Sekunden auffrischen.
        while (true) {
            liste = withContext(Dispatchers.IO) { ablage.alle(konto) }
            frei = withContext(Dispatchers.IO) { ablage.frei() }
            delay(2000)
        }
    }

    BackHandler { onBack() }
    val da = liste
    SchmaleSeite {
    LazyColumn(contentPadding = SeitenRand) {
        item(key = "kopf") {
            val fertig = da.orEmpty().filter { it.fertig }
            SeitenKopf(tx(R.string.downloads), onBack, tx(R.string.zum_schauen_ohne_netz_nur))
            if (fertig.isNotEmpty()) {
                Text(listOfNotNull(tx(R.string.titel_und_groesse, txn(R.plurals.n_titel, fertig.size),
                                      Herunterladen.groesse(fertig.sumOf { it.groesse })),
                                   frei.takeIf { it > 0 }?.let { tx(R.string.x_frei, Herunterladen.groesse(it)) }).joinToString(" · "),
                     fontSize = 14.sp, fontWeight = FontWeight.SemiBold, modifier = Modifier.padding(bottom = 8.dp))
            }
        }
        if (da != null && da.isEmpty()) {
            // Mittig auf der leeren Seite, wie auf dem iPhone.
            item(key = "leer") {
                Column(Modifier.fillParentMaxHeight(0.62f).fillMaxWidth().padding(horizontal = 24.dp),
                       verticalArrangement = Arrangement.Center, horizontalAlignment = Alignment.CenterHorizontally) {
                    Icon(Icons.Outlined.FileDownload, null, tint = Bobcine.label3, modifier = Modifier.size(52.dp))
                    Spacer(Modifier.height(14.dp))
                    Text(tx(R.string.dl_noch_nichts_geladen), fontSize = 20.sp, fontWeight = FontWeight.Bold,
                         textAlign = androidx.compose.ui.text.style.TextAlign.Center)
                    Spacer(Modifier.height(6.dp))
                    Text(tx(R.string.dl_wo_steht_download), color = Bobcine.label2, fontSize = 15.sp,
                         textAlign = androidx.compose.ui.text.style.TextAlign.Center)
                }
            }
        }
        // Eine Serie ist eine Gruppe mit ihren Folgen der Reihe nach, ein Film eine Zeile.
        Herunterladen.gruppen(da.orEmpty()).forEach { g ->
            if (g.serie) item(key = "serie:" + g.titel) { SerienZeile(g, ablage.bild(g.eintraege.first())) }
            items(g.eintraege, key = { it.itemId }) { d ->
                DownloadZeile(d, ablage.bild(d).takeIf { !g.serie }, onPlay = { onPlay(d) }, onLoeschen = { loeschen = d }, onErneut = {
                    // Ein gescheiterter vorbereiteter Download fragt den Server neu;
                    // gibt es den Auftrag nicht mehr, wählt man auf der Titelseite neu.
                    scope.launch(Dispatchers.IO) {
                        DownloadAblage.starten(context, d.copy(zustand = Heruntergeladen.WARTET, fehler = null))
                    }
                    Unit
                }.takeIf { d.zustand == Heruntergeladen.FEHLER && model.me != null })
            }
        }
    }
    }

    loeschen?.let { d ->
        AlertDialog(
            onDismissRequest = { loeschen = null },
            title = { Text(if (d.fertig) tx(R.string.download_loeschen) else tx(R.string.download_abbrechen)) },
            text = { Text(tx(R.string.der_titel_bleibt_auf_dem)) },
            confirmButton = {
                TextButton(onClick = {
                    loeschen = null
                    scope.launch {
                        withContext(Dispatchers.IO) { DownloadAblage.entfernen(context, d, model.client) }
                        liste = liste?.filter { it.itemId != d.itemId }
                    }
                }) { Text(tx(R.string.loeschen), color = Bobcine.bad) }
            },
            dismissButton = { TextButton(onClick = { loeschen = null }) { Text(tx(R.string.behalten)) } },
        )
    }
}

/** Über den Folgen einer Serie: Bild, Name, „3 Folgen". */
@Composable
private fun SerienZeile(g: DownloadGruppe, bild: File) {
    Row(Modifier.fillMaxWidth().padding(top = 8.dp, bottom = 2.dp).semantics(mergeDescendants = true) { heading() },
        verticalAlignment = Alignment.CenterVertically) {
        DownloadBild(bild)
        Spacer(Modifier.width(14.dp))
        Text(tx(R.string.titel_und_groesse, g.titel, Texte.n(TxN.FOLGEN_ANZAHL, g.eintraege.size)),
             fontSize = 16.sp, fontWeight = FontWeight.SemiBold, maxLines = 2, overflow = TextOverflow.Ellipsis)
    }
}

@Composable
private fun DownloadBild(bild: File) {
    Box(Modifier.width(56.dp).height(84.dp).clip(RoundedCornerShape(8.dp)).background(Bobcine.fill), Alignment.Center) {
        Icon(Icons.Filled.Movie, null, tint = Bobcine.label3)
        AsyncImage(model = bild, contentDescription = null, contentScale = ContentScale.Crop, modifier = Modifier.fillMaxSize())
    }
}

/**
 * Ein Download: Bild, Name, Stand — ein Tipp spielt ab, was fertig ist. Ohne
 * [bild] eine Folge unter ihrer Serie: eingerückt, „S1 F2 · Titel".
 */
@Composable
private fun DownloadZeile(d: Heruntergeladen, bild: File?, onPlay: () -> Unit, onLoeschen: () -> Unit, onErneut: (() -> Unit)?) {
    Row(Modifier.fillMaxWidth().clip(RoundedCornerShape(12.dp))
            .then(if (d.fertig && !d.gesperrt) Modifier.clickableRow(onPlay) else Modifier).padding(vertical = 8.dp),
        verticalAlignment = Alignment.CenterVertically) {
        if (bild != null) DownloadBild(bild) else Spacer(Modifier.width(56.dp))
        Spacer(Modifier.width(14.dp))
        Column(Modifier.weight(1f)) {
            val folge = d.alsFolge
            if (bild == null && folge != null) {
                Text(folgenName(folge), fontSize = 15.sp, maxLines = 2, overflow = TextOverflow.Ellipsis)
            } else {
                Text(d.titel, fontSize = 16.sp, fontWeight = FontWeight.SemiBold, maxLines = 2, overflow = TextOverflow.Ellipsis)
                if (d.unterzeile.isNotEmpty()) {
                    Text(d.unterzeile, fontSize = 13.sp, color = Bobcine.label2, maxLines = 2, overflow = TextOverflow.Ellipsis)
                }
            }
            val stufe = d.qualitaet
            Text(if (d.gesperrt) tx(R.string.dl_nicht_mehr_freigegeben) else when (d.zustand) {
                Heruntergeladen.FERTIG -> listOfNotNull(stufe, Herunterladen.groesse(d.groesse)).joinToString(" · ")
                in DownloadStatus.LAUFEND -> d.fehler ?: listOfNotNull(stufe, DownloadStatus.text(d)).joinToString(" · ")
                else -> d.fehler ?: tx(R.string.der_download_hat_nicht_geklappt)
            }, fontSize = 13.sp, color = if (d.zustand == Heruntergeladen.FEHLER) Bobcine.bad else Bobcine.label2)
            if ((d.zustand == Heruntergeladen.LAEDT && d.groesse > 0) || d.zustand == Heruntergeladen.VORBEREITEN) {
                Spacer(Modifier.height(6.dp))
                LinearProgressIndicator(progress = { (if (d.zustand == Heruntergeladen.VORBEREITEN) d.vorbereitet else d.prozent) / 100f },
                                        modifier = Modifier.fillMaxWidth(), color = Bobcine.accent, trackColor = Bobcine.fill,
                                        // Ohne den Punkt von Material am rechten Ende: Er sah aus wie ein Fehler.
                                        gapSize = 0.dp, drawStopIndicator = {})
            }
            onErneut?.let {
                TextButton(onClick = it, contentPadding = PaddingValues(0.dp)) { Text(tx(R.string.erneut_herunterladen), color = Bobcine.accent) }
            }
        }
        if (d.fertig && !d.gesperrt) {
            IconButton(onClick = onPlay) {
                Icon(Icons.Filled.PlayArrow, tx(R.string.abspielen), tint = Color.White, modifier = Modifier.size(28.dp))
            }
        }
        IconButton(onClick = onLoeschen) { Icon(Icons.Outlined.Delete, tx(R.string.loeschen), tint = Bobcine.label2) }
    }
}

/** „S1 F2 · Lügen" — ein Special ohne eigene Nummer heisst „Special". */
private fun folgenName(f: Heruntergeladen.Folge): String {
    val kennung = if (f.staffel == 0 && f.folge >= Item.SPECIAL_OHNE_NUMMER_AB) Texte.t(Tx.SPECIAL)
                  else Texte.t(Tx.STAFFEL_FOLGE_KURZ, f.staffel, f.folge)
    return listOf(kennung, f.titel).filter { it.isNotBlank() }.distinct().joinToString(" · ")
}

// ---------------------------------------------------------------- Ohne Netz abspielen

/**
 * Ein heruntergeladener Titel, ohne Netz. Der Stand wird hier gemerkt
 * (alle paar Sekunden und beim Verlassen) und geht an den Server, sobald
 * es wieder Netz gibt — sofort versucht beim Schliessen, sonst beim
 * nächsten Öffnen der Downloads. Untertitel und Tonspuren in der Datei
 * wählt man über die Knöpfe des Players.
 */
@androidx.annotation.OptIn(androidx.media3.common.util.UnstableApi::class)
@Composable
fun OfflineSpieler(model: BobcineViewModel, start: Heruntergeladen, onClose: () -> Unit) {
    val context = LocalContext.current
    val ablage = remember { DownloadAblage(context) }
    val player = remember {
        ExoPlayer.Builder(context).setSeekBackIncrementMs(SPRUNG_MS).setSeekForwardIncrementMs(SPRUNG_MS)
            // Wie im Player mit Netz: Ein Anruf hält den Film an, und ohne
            // Kopfhörer geht es nicht laut weiter.
            .setAudioAttributes(androidx.media3.common.AudioAttributes.Builder()
                .setUsage(androidx.media3.common.C.USAGE_MEDIA)
                .setContentType(androidx.media3.common.C.AUDIO_CONTENT_TYPE_MOVIE).build(), true)
            .setHandleAudioBecomingNoisy(true).build()
    }
    val konto = DownloadKonto(start.kontoId, start.serverId)
    // Warum nichts läuft: die Datei fehlt oder ist kaputt, oder für heute ist Schluss.
    var halt by remember { mutableStateOf<String?>(null) }

    /** Den Stand festhalten — geschrieben im Hintergrund, auch wenn die Seite schon zu ist. */
    fun merken(danach: suspend () -> Unit = {}) {
        val dauer = (player.duration.takeIf { it > 0 } ?: 0L) / 1000.0
        val stelle = player.currentPosition / 1000.0
        // Vor dem ersten Bild steht der Player noch auf 0: Das ist kein Stand.
        val gilt = stelle > 0 && dauer > 0
        model.nebenbei {
            if (gilt) withContext(Dispatchers.IO + kotlinx.coroutines.NonCancellable) {
                ablage.aendern(start) { it.copy(stelle = stelle, dauer = dauer, stelleOffen = true) }
            }
            danach()
        }
    }

    LaunchedEffect(Unit) {
        val datei = withContext(Dispatchers.IO) { ablage.datei(start).takeIf { it.exists() } }
        if (datei == null) { halt = tx(R.string.die_datei_ist_nicht_mehr); return@LaunchedEffect }
        // Für ein Kinderprofil mit Bildschirmzeit fragt die App den Server
        // vor dem Start und dann laufend: Was vom Gerät läuft, sieht er nicht.
        var stumm = 0
        while (true) {
            val zeit = withContext(Dispatchers.IO) { model.schauzeit(konto.konto) }
            when (zeit) {
                is Schauzeit.Frei -> {
                    stumm = 0
                    if (player.mediaItemCount == 0) {
                        player.setMediaItem(MediaItem.fromUri(Uri.fromFile(datei)), (start.startStelle * 1000).toLong())
                        player.prepare()
                        player.playWhenReady = true
                    }
                    if (!zeit.gilt) return@LaunchedEffect
                }
                is Schauzeit.Schluss -> halt = zeit.text
                // Mitten im Film einmal überhören: Das WLAN hustet auch mal.
                is Schauzeit.OhneServer -> if (player.mediaItemCount == 0 || ++stumm >= 2) halt = zeit.text
            }
            if (halt != null) { merken(); player.stop(); return@LaunchedEffect }
            delay(if (stumm > 0) 15_000 else 30_000)
        }
    }
    DisposableEffect(player) {
        val hoerer = object : androidx.media3.common.Player.Listener {
            override fun onPlayerError(error: androidx.media3.common.PlaybackException) {
                halt = tx(R.string.das_laesst_sich_nicht_abspielen)
            }
        }
        player.addListener(hoerer)
        onDispose { player.removeListener(hoerer) }
    }

    Vollbild()
    BeimVerlassenAnhalten(player) { merken() }
    val imFenster = imBildImBild(aktiv = true)
    var steuerung by remember { mutableStateOf(false) }
    var spult by remember { mutableStateOf<Long?>(null) }
    Tasten(player.takeIf { halt == null })
    LaunchedEffect(Unit) {
        while (true) { delay(5000); if (player.isPlaying) merken() }
    }
    DisposableEffect(Unit) {
        onDispose {
            merken {
                // Gibt es Netz, gleich zum Server damit; sonst später.
                val ich = model.me?.account
                if (ich?.id == konto.konto) withContext(Dispatchers.IO) { ablage.abgleichen(model.client, konto, ich.isKid) }
            }
            player.release()
        }
    }
    BackHandler { onClose() }

    // Wie im Player: die Steuerung bleibt aus der Kamera-Aussparung heraus.
    Box(Modifier.fillMaxSize().background(Color.Black).windowInsetsPadding(WindowInsets.displayCutout.fest())) {
        halt?.let {
            Column(Modifier.align(Alignment.Center).padding(28.dp), horizontalAlignment = Alignment.CenterHorizontally) {
                Text(it, color = Bobcine.label2, textAlign = androidx.compose.ui.text.style.TextAlign.Center)
                Spacer(Modifier.height(18.dp))
                QuietButton(tx(R.string.zurueck)) { onClose() }
            }
            return@Box
        }
        AndroidView(
            factory = { ctx ->
                PlayerView(ctx).apply {
                    this.player = player
                    useController = true
                    setShowSubtitleButton(true)
                    setShowNextButton(false)
                    setShowPreviousButton(false)
                    controllerShowTimeoutMs = 2800
                    setControllerVisibilityListener(PlayerView.ControllerVisibilityListener { steuerung = it == android.view.View.VISIBLE })
                    ohneMedia3Zeit { spult = it }
                    // Ohne den dunklen Balken, wie im Player mit Netz.
                    findViewById<android.view.View>(androidx.media3.ui.R.id.exo_bottom_bar)?.background = null
                    // Zu Beginn einmal die ganze Steuerung, wie im Player mit Netz.
                    post { showController() }
                }
            },
            update = { it.useController = !imFenster },
            modifier = Modifier.fillMaxSize())
        // Rechts unten stehen hier Untertitel und Zahnrad von Media3, je 48 dp.
        if (steuerung && !imFenster) SpielzeitZeile(player, spult, Modifier.align(Alignment.BottomCenter), rechts = 96.dp)
    }
}

