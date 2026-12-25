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
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.ArrowBack
import androidx.compose.material.icons.filled.Delete
import androidx.compose.material.icons.filled.Download
import androidx.compose.material.icons.filled.DownloadDone
import androidx.compose.material.icons.filled.Downloading
import androidx.compose.material.icons.filled.ErrorOutline
import androidx.compose.material.icons.filled.PlayArrow
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.compose.ui.viewinterop.AndroidView
import androidx.core.app.NotificationCompat
import androidx.media3.common.MediaItem
import androidx.media3.exoplayer.ExoPlayer
import androidx.media3.ui.PlayerView
import androidx.work.BackoffPolicy
import androidx.work.Constraints
import androidx.work.CoroutineWorker
import androidx.work.ExistingWorkPolicy
import androidx.work.ForegroundInfo
import androidx.work.NetworkType
import androidx.work.OneTimeWorkRequestBuilder
import androidx.work.WorkManager
import androidx.work.WorkerParameters
import androidx.work.workDataOf
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import org.bobcine.core.*
import java.io.File
import java.util.concurrent.TimeUnit

// ---------------------------------------------------------------- Ablage

/**
 * Wo heruntergeladene Filme liegen: im eigenen Ordner der App auf dem
 * Gerät (keine Berechtigung nötig, beim Deinstallieren weg). Neben jeder
 * Datei eine kleine JSON-Datei mit dem, was die Liste und der Player ohne
 * Netz brauchen — und dem Stand beim Offline-Schauen, bis er beim Server ist.
 *
 * Downloads gehören einem Profil auf einem Server: die Liste zeigt nur
 * die des angemeldeten Profils.
 */
internal class DownloadAblage(private val context: Context) {
    private val ordner: File
        get() = File(context.getExternalFilesDir(null) ?: context.filesDir, "downloads").also { it.mkdirs() }

    private fun metaDatei(itemId: String) = File(ordner, Herunterladen.sichererName(itemId) + ".json")

    /** Die Datei des Films selbst. */
    fun datei(d: Heruntergeladen): File =
        File(ordner, Herunterladen.sichererName(d.itemId) + "-" + Herunterladen.sichererName(d.dateiname))

    fun lesen(itemId: String): Heruntergeladen? =
        metaDatei(itemId).takeIf { it.exists() }?.let { Heruntergeladen.aus(it.readText()) }

    /** Alle Downloads dieses Profils, die neuesten zuerst. */
    fun alle(kontoId: String, serverId: String): List<Heruntergeladen> =
        (ordner.listFiles { f -> f.name.endsWith(".json") } ?: emptyArray())
            .sortedByDescending { it.lastModified() }
            .mapNotNull { Heruntergeladen.aus(it.readText()) }
            .filter { it.kontoId == kontoId && it.serverId == serverId }

    /** Alle Downloads auf dem Gerät, gleich welches Profil und welcher Server. */
    fun alleAufDemGeraet(): List<Heruntergeladen> =
        (ordner.listFiles { f -> f.name.endsWith(".json") } ?: emptyArray())
            .mapNotNull { Heruntergeladen.aus(it.readText()) }

    /** Schreiben — über eine Zwischendatei, damit nie eine halbe übrig bleibt. */
    @Synchronized fun schreiben(d: Heruntergeladen) {
        val ziel = metaDatei(d.itemId)
        val tmp = File(ordner, ziel.name + ".tmp")
        tmp.writeText(d.alsJson())
        if (!tmp.renameTo(ziel)) { ziel.delete(); tmp.renameTo(ziel) }
    }

    /** Nur, wenn es den Eintrag noch gibt — ein gelöschter Download kommt so nicht zurück. */
    @Synchronized fun aktualisieren(d: Heruntergeladen) {
        if (metaDatei(d.itemId).exists()) schreiben(d)
    }

    @Synchronized fun loeschen(d: Heruntergeladen) {
        datei(d).delete()
        metaDatei(d.itemId).delete()
    }

    /**
     * Den Stand vom Offline-Schauen zum Server bringen — sobald es wieder
     * Netz gibt. Was nicht ankommt, bleibt markiert und versucht es beim
     * nächsten Mal wieder. Blockiert.
     */
    fun abgleichen(client: ApiClient, kontoId: String, serverId: String) {
        for (d in alle(kontoId, serverId).filter { it.stelleOffen && it.dauer > 0 }) {
            try {
                client.saveProgress(d.itemId, d.stelle, d.dauer)
                if (d.stelle / d.dauer >= SessionController.FINISHED_AT) client.markFinished(d.itemId)
                aktualisieren(d.copy(stelleOffen = false))
            } catch (e: BobcineException) {
                return // kein Netz oder kein Server — später noch einmal
            }
        }
    }

    companion object {
        /** Einen Download anstossen — er läuft weiter, auch wenn die App zu ist. */
        fun starten(context: Context, d: Heruntergeladen) {
            DownloadAblage(context).schreiben(d)
            val auftrag = OneTimeWorkRequestBuilder<DownloadArbeiter>()
                .setInputData(workDataOf(DownloadArbeiter.ITEM to d.itemId))
                .setConstraints(Constraints.Builder().setRequiredNetworkType(NetworkType.CONNECTED).build())
                // Ein vorbereiteter Download fragt mit wachsendem Abstand nach,
                // ob der Server fertig ist — kein Dauerfragen.
                .setBackoffCriteria(BackoffPolicy.LINEAR, 20, TimeUnit.SECONDS)
                .addTag(DownloadArbeiter.TAG)
                .build()
            WorkManager.getInstance(context)
                .enqueueUniqueWork(DownloadArbeiter.name(d.itemId), ExistingWorkPolicy.KEEP, auftrag)
        }

        /** Wie [entfernen], und den Auftrag beim Server abbrechen (best effort). Blockiert. */
        fun entfernen(context: Context, d: Heruntergeladen, client: ApiClient?) {
            if (d.auftragId.isNotEmpty() && !d.fertig) {
                try { client?.downloadAuftragLoeschen(d.auftragId) } catch (e: BobcineException) { }
            }
            entfernen(context, d)
        }

        fun entfernen(context: Context, d: Heruntergeladen) {
            WorkManager.getInstance(context).cancelUniqueWork(DownloadArbeiter.name(d.itemId))
            DownloadAblage(context).loeschen(d)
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
        fun name(itemId: String) = "download-$itemId"
    }

    override suspend fun doWork(): Result {
        val itemId = inputData.getString(ITEM) ?: return Result.failure()
        val ablage = DownloadAblage(applicationContext)
        val d = ablage.lesen(itemId) ?: return Result.failure()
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
                    fortschritt = { geladen, gesamt ->
                        val jetzt = System.currentTimeMillis()
                        if (jetzt - zuletzt > 1000) {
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

// ---------------------------------------------------------------- Knopf auf der Titelseite

/**
 * „Herunterladen" auf der Titelseite eines Films oder einer Folge — nur,
 * wenn der Server es kennt und dem Profil erlaubt. Läuft der Download,
 * zeigt der Knopf, wie weit; ist er fertig, steht das da.
 */
@Composable
fun DownloadKnopf(model: BobcineViewModel, item: Item, onZuDenDownloads: () -> Unit,
                  // In der Symbolreihe der Titelseite: Symbol und kurzes
                  // Wort, mit diesem Modifier (meist weight(1f)).
                  alsSymbol: Modifier? = null) {
    val context = LocalContext.current
    val ablage = remember { DownloadAblage(context) }
    var info by remember(item.id) { mutableStateOf<DownloadInfo?>(null) }
    var eintrag by remember(item.id) { mutableStateOf(ablage.lesen(item.id)) }
    var wahlOffen by remember { mutableStateOf(false) }
    var meldung by remember { mutableStateOf<String?>(null) }
    var qualitaetFuer by remember { mutableStateOf<DownloadDatei?>(null) }
    val scope = rememberCoroutineScope()
    // Android 13+: ohne Erlaubnis keine Benachrichtigung — der Download läuft
    // trotzdem, man sieht ihn dann nur in der App.
    val erlaubnis = rememberLauncherForActivityResult(ActivityResultContracts.RequestPermission()) { }

    LaunchedEffect(item.id) { info = model.abfragen { it.downloadInfo(item.id) }.wert }
    // Solange er lädt oder vorbereitet wird, alle zwei Sekunden nachsehen
    // (nur in der eigenen Ablage auf dem Gerät).
    LaunchedEffect(item.id, eintrag?.zustand) {
        while (eintrag?.zustand in DownloadStatus.LAUFEND) {
            delay(2000)
            eintrag = ablage.lesen(item.id)
        }
    }

    fun starten(datei: DownloadDatei, stufe: DownloadStufe? = null, dringend: Boolean = true) {
        val ich = model.me?.account?.id ?: return
        val server = model.aktiverServer?.id ?: return
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU) {
            erlaubnis.launch(Manifest.permission.POST_NOTIFICATIONS)
        }
        val basis = Heruntergeladen(
            itemId = item.id, fileId = datei.fileId, titel = item.title,
            unterzeile = if (item.kind == "episode")
                Titelseite.folgenKennung(item)
            else item.jahresText ?: "",
            dateiname = datei.dateiname, groesse = datei.groesse, zustand = Heruntergeladen.LAEDT,
            dauer = item.runtimeSeconds, kontoId = ich, serverId = server,
            stufe = DownloadStufe.ORIGINAL)
        if (stufe == null || stufe.original) {
            DownloadAblage.starten(context, basis)
            eintrag = basis
            meldung = null
            return
        }
        // Eine kleinere Stufe: erst beim Server bestellen, dann wartet der
        // Arbeiter, bis die Datei fertig ist.
        scope.launch {
            val codecs = DeviceProfile.current.codecs.filter { it == "h264" || it == "hevc" }
            val antwort = model.abfragen { it.downloadVorbereiten(datei.fileId, stufe.id, dringend, codecs) }
            val auftrag = antwort.wert
            if (auftrag == null) {
                meldung = antwort.fehler
                return@launch
            }
            val d = basis.copy(auftragId = auftrag.id, stufe = stufe.id, dringend = dringend,
                dateiname = auftrag.dateiname.ifEmpty { datei.dateiname }, groesse = auftrag.groesse,
                zustand = if (auftrag.zustand == "laeuft") Heruntergeladen.VORBEREITEN else Heruntergeladen.WARTET)
            DownloadAblage.starten(context, d)
            eintrag = d
            meldung = null
        }
    }

    fun waehlen(datei: DownloadDatei) {
        if (info?.vorbereiten == true && datei.stufen.size > 1) qualitaetFuer = datei else starten(datei)
    }

    // Ein Download desselben Titels von einem anderen Profil (oder Server)
    // auf diesem Gerät: nicht als den eigenen zeigen — „Heruntergeladen"
    // führte sonst zu einer Liste, in der er fehlt, und ein neuer Download
    // überschriebe den des anderen. Dann eben kein Knopf.
    val fremd = eintrag?.let { it.kontoId != model.me?.account?.id || it.serverId != model.aktiverServer?.id } == true
    if (fremd) return
    val e = eintrag
    val i = info
    if (alsSymbol != null) when {
        e != null && e.fertig -> AktionsKnopf(Icons.Filled.DownloadDone, tx(R.string.geladen_kurz),
            beschreibung = tx(R.string.heruntergeladen), aktiv = true, modifier = alsSymbol, onClick = onZuDenDownloads)
        e != null && e.zustand in DownloadStatus.LAUFEND -> AktionsKnopf(Icons.Filled.Downloading,
            when {
                e.zustand == Heruntergeladen.WARTET -> tx(R.string.wartet_kurz)
                e.zustand == Heruntergeladen.VORBEREITEN -> tx(R.string.prozent_x, e.vorbereitet)
                e.groesse > 0 -> tx(R.string.prozent_x, e.prozent)
                else -> tx(R.string.laedt)
            },
            beschreibung = DownloadStatus.text(e), aktiv = true, modifier = alsSymbol, onClick = onZuDenDownloads)
        i == null || !i.erlaubt || i.dateien.isEmpty() -> Unit
        else -> AktionsKnopf(if (e?.zustand == Heruntergeladen.FEHLER) Icons.Filled.ErrorOutline else Icons.Filled.Download,
            tx(R.string.download_kurz),
            beschreibung = if (e?.zustand == Heruntergeladen.FEHLER) tx(R.string.erneut_herunterladen) else tx(R.string.herunterladen),
            modifier = alsSymbol) {
            if (i.dateien.size == 1) waehlen(i.dateien[0]) else wahlOffen = true
        }
    } else when {
        e != null && e.fertig -> QuietButton(tx(R.string.heruntergeladen), onClick = onZuDenDownloads)
        e != null && e.zustand in DownloadStatus.LAUFEND ->
            QuietButton(DownloadStatus.text(e), onClick = onZuDenDownloads)
        i == null || !i.erlaubt || i.dateien.isEmpty() -> Unit
        else -> QuietButton(if (e?.zustand == Heruntergeladen.FEHLER) tx(R.string.erneut_herunterladen) else tx(R.string.herunterladen)) {
            if (i.dateien.size == 1) waehlen(i.dateien[0]) else wahlOffen = true
        }
    }
    if (wahlOffen && i != null) {
        AlertDialog(
            onDismissRequest = { wahlOffen = false },
            title = { Text(tx(R.string.welche_fassung)) },
            text = {
                Column {
                    i.dateien.forEach { f ->
                        TextButton(onClick = { wahlOffen = false; waehlen(f) }) { Text(f.beschriftung) }
                    }
                }
            },
            confirmButton = { TextButton(onClick = { wahlOffen = false }) { Text(tx(R.string.abbrechen)) } },
        )
    }
    qualitaetFuer?.let { datei ->
        QualitaetDialog(datei, onAbbrechen = { qualitaetFuer = null }) { stufe, dringend ->
            qualitaetFuer = null
            starten(datei, stufe, dringend)
        }
    }
    meldung?.let { Text(it, color = Bobcine.bad, fontSize = 13.sp) }
}

/** Was ein Download gerade tut — für Knopf, Liste und Benachrichtigung. */
internal object DownloadStatus {
    val LAUFEND = setOf(Heruntergeladen.LAEDT, Heruntergeladen.WARTET, Heruntergeladen.VORBEREITEN)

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
    datei: DownloadDatei,
    onAbbrechen: () -> Unit,
    onLos: (DownloadStufe, Boolean) -> Unit,
) {
    val hevc = "hevc" in DeviceProfile.current.codecs
    var gewaehlt by remember(datei.fileId) { mutableStateOf(datei.stufen.firstOrNull { !it.original } ?: datei.stufen.first()) }
    var dringend by remember { mutableStateOf(true) }
    AlertDialog(
        onDismissRequest = onAbbrechen,
        title = { Text(tx(R.string.dl_qualitaet)) },
        text = {
            Column {
                datei.stufen.forEach { st ->
                    Row(Modifier.fillMaxWidth().padding(vertical = 2.dp), verticalAlignment = Alignment.CenterVertically) {
                        RadioButton(selected = gewaehlt == st, onClick = { gewaehlt = st })
                        Column {
                            Text(if (st.original) tx(R.string.dl_original) else st.id)
                            val zusatz = listOfNotNull(
                                tx(R.string.dl_original_sofort).takeIf { st.original },
                                st.groesseFuer(hevc).takeIf { it > 0 }?.let { tx(R.string.dl_etwa_x, Herunterladen.groesse(it)) },
                            ).joinToString(" · ")
                            if (zusatz.isNotEmpty()) Text(zusatz, color = Bobcine.label2, fontSize = 13.sp)
                        }
                    }
                }
                if (!gewaehlt.original) {
                    Spacer(Modifier.height(12.dp))
                    Text(tx(R.string.dl_wann), fontWeight = FontWeight.SemiBold)
                    listOf(true to (R.string.dl_dringend to R.string.dl_dringend_text),
                           false to (R.string.dl_hat_zeit to R.string.dl_hat_zeit_text)).forEach { (wert, texte) ->
                        Row(Modifier.fillMaxWidth().padding(vertical = 2.dp), verticalAlignment = Alignment.CenterVertically) {
                            RadioButton(selected = dringend == wert, onClick = { dringend = wert })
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
 * „Downloads" im Profil: was auf diesem Gerät liegt — zum Abspielen ohne
 * Netz und zum Löschen. Beim Öffnen geht der Stand vom Offline-Schauen an
 * den Server, falls es wieder Netz gibt.
 */
@Composable
fun DownloadsScreen(model: BobcineViewModel, onBack: () -> Unit, onPlay: (Heruntergeladen) -> Unit) {
    val context = LocalContext.current
    val ablage = remember { DownloadAblage(context) }
    val ich = model.me?.account?.id ?: ""
    val server = model.aktiverServer?.id ?: ""
    var liste by remember { mutableStateOf(ablage.alle(ich, server)) }
    var loeschen by remember { mutableStateOf<Heruntergeladen?>(null) }
    val scope = rememberCoroutineScope()

    LaunchedEffect(Unit) {
        withContext(Dispatchers.IO) { ablage.abgleichen(model.client, ich, server) }
        // Laufende Downloads: alle zwei Sekunden auffrischen.
        while (true) {
            liste = withContext(Dispatchers.IO) { ablage.alle(ich, server) }
            delay(2000)
        }
    }

    BackHandler { onBack() }
    LazyColumn(contentPadding = PaddingValues(16.dp)) {
        item {
            IconButton(onClick = onBack) { Icon(Icons.Filled.ArrowBack, tx(R.string.zurueck), tint = Color.White) }
            Text(tx(R.string.downloads), fontSize = 28.sp, fontWeight = FontWeight.Bold)
            Text(tx(R.string.zum_schauen_ohne_netz_nur),
                 color = Bobcine.label2, fontSize = 14.sp)
            Spacer(Modifier.height(16.dp))
        }
        if (liste.isEmpty()) {
            item {
                Text(tx(R.string.noch_nichts_heruntergeladen_auf_der),
                     color = Bobcine.label2)
            }
        }
        items(liste, key = { it.itemId }) { d ->
            Row(Modifier.fillMaxWidth().padding(vertical = 8.dp), verticalAlignment = Alignment.CenterVertically) {
                Column(Modifier.weight(1f)) {
                    Text(d.titel, fontSize = 16.sp, maxLines = 1, overflow = TextOverflow.Ellipsis)
                    val zeile = when (d.zustand) {
                        Heruntergeladen.FERTIG -> listOf(d.unterzeile, Herunterladen.groesse(d.groesse))
                            .filter { it.isNotEmpty() }.joinToString(" · ")
                        in DownloadStatus.LAUFEND -> d.fehler ?: listOf(d.stufe.takeIf { it.isNotEmpty() && it != DownloadStufe.ORIGINAL },
                            DownloadStatus.text(d)).filterNotNull().joinToString(" · ")
                        else -> d.fehler ?: tx(R.string.der_download_hat_nicht_geklappt)
                    }
                    Text(zeile, fontSize = 13.sp,
                         color = if (d.zustand == Heruntergeladen.FEHLER) Bobcine.bad else Bobcine.label2)
                    if ((d.zustand == Heruntergeladen.LAEDT && d.groesse > 0) || d.zustand == Heruntergeladen.VORBEREITEN) {
                        Spacer(Modifier.height(4.dp))
                        LinearProgressIndicator(progress = { (if (d.zustand == Heruntergeladen.VORBEREITEN) d.vorbereitet else d.prozent) / 100f },
                                                modifier = Modifier.fillMaxWidth(), color = Bobcine.label)
                    }
                }
                if (d.fertig) {
                    IconButton(onClick = { onPlay(d) }) { Icon(Icons.Filled.PlayArrow, tx(R.string.abspielen), tint = Color.White) }
                } else if (d.zustand == Heruntergeladen.FEHLER) {
                    TextButton(onClick = {
                        // Ein gescheiterter vorbereiteter Download fragt den Server neu;
                        // gibt es den Auftrag nicht mehr, wählt man auf der Titelseite neu.
                        DownloadAblage.starten(context, d.copy(
                            zustand = if (d.auftragId.isNotEmpty()) Heruntergeladen.WARTET else Heruntergeladen.LAEDT, fehler = null))
                    }) {
                        Text(tx(R.string.erneut), color = Bobcine.label2)
                    }
                }
                IconButton(onClick = { loeschen = d }) { Icon(Icons.Filled.Delete, tx(R.string.loeschen), tint = Bobcine.label2) }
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
                        liste = liste.filter { it.itemId != d.itemId }
                    }
                }) { Text(tx(R.string.loeschen), color = Bobcine.bad) }
            },
            dismissButton = { TextButton(onClick = { loeschen = null }) { Text(tx(R.string.behalten)) } },
        )
    }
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
    val datei = remember { ablage.datei(start) }
    val player = remember {
        ExoPlayer.Builder(context).build().apply {
            setMediaItem(MediaItem.fromUri(Uri.fromFile(datei)), (start.stelle * 1000).toLong())
            prepare()
            playWhenReady = true
        }
    }
    val ich = model.me?.account?.id ?: ""
    val server = model.aktiverServer?.id ?: ""

    fun merken() {
        val dauer = (player.duration.takeIf { it > 0 } ?: 0L) / 1000.0
        val stelle = player.currentPosition / 1000.0
        if (stelle <= 0) return
        val alt = ablage.lesen(start.itemId) ?: return
        ablage.aktualisieren(alt.copy(stelle = stelle, dauer = if (dauer > 0) dauer else alt.dauer, stelleOffen = true))
    }

    Vollbild()
    BeimVerlassenAnhalten(player) { merken() }
    val imFenster = imBildImBild(aktiv = true)
    Tasten(player)
    LaunchedEffect(Unit) {
        while (true) { delay(5000); merken() }
    }
    DisposableEffect(Unit) {
        onDispose {
            merken()
            player.release()
            // Gibt es Netz, gleich zum Server damit; sonst später.
            model.send { c -> ablage.abgleichen(c, ich, server) }
        }
    }
    BackHandler { onClose() }

    // Wie im Player: die Steuerung bleibt aus der Kamera-Aussparung heraus.
    Box(Modifier.fillMaxSize().background(Color.Black).windowInsetsPadding(WindowInsets.displayCutout)) {
        AndroidView(
            factory = { ctx ->
                PlayerView(ctx).apply {
                    this.player = player
                    useController = true
                    setShowSubtitleButton(true)
                    setShowNextButton(false)
                    setShowPreviousButton(false)
                    controllerShowTimeoutMs = 2800
                }
            },
            update = { it.useController = !imFenster },
            modifier = Modifier.fillMaxSize())
        if (!datei.exists()) {
            Text(tx(R.string.die_datei_ist_nicht_mehr), modifier = Modifier.align(Alignment.Center))
        }
    }
}

