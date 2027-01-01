// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package org.bobcine.texte

import android.content.Context
import android.content.pm.ApplicationInfo
import android.os.StrictMode

/**
 * Nur in der Debug-Fassung: Was den Hauptfaden aufhält (Platte, Netz) und
 * was offen liegen bleibt (Player, Cursor, Activities), kommt mit der Stelle
 * im Code ins Protokoll. Der Rundgang im Emulator sammelt das ein
 * (tools/simulator/android_rundgang.py, „strictmode.txt"). In der
 * Release-Fassung geschieht hier nichts.
 */
object Strenge {
    fun einschalten(context: Context) {
        if (context.applicationInfo.flags and ApplicationInfo.FLAG_DEBUGGABLE == 0) return
        StrictMode.setThreadPolicy(StrictMode.ThreadPolicy.Builder().detectAll().penaltyLog().build())
        StrictMode.setVmPolicy(StrictMode.VmPolicy.Builder()
            .detectActivityLeaks().detectLeakedClosableObjects().detectLeakedRegistrationObjects()
            .detectLeakedSqlLiteObjects().detectFileUriExposure().penaltyLog().build())
    }
}
