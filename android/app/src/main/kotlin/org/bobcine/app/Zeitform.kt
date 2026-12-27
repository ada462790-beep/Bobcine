// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package org.bobcine.app

import org.bobcine.core.Texte
import org.bobcine.core.Tx
import java.time.Instant
import java.time.ZoneId
import java.time.format.DateTimeFormatter
import java.time.format.FormatStyle

/** „27.12.2026" — überall dieselbe Form, das Muster kommt mit der Sprache. */
internal fun datum(ms: Long): String =
    DateTimeFormatter.ofPattern(Texte.t(Tx.MUSTER_DATUM), Texte.locale)
        .format(Instant.ofEpochMilli(ms).atZone(ZoneId.systemDefault()))

/** „27.12.2026, 13:29" */
internal fun datumZeit(ms: Long): String =
    datum(ms) + ", " + DateTimeFormatter.ofLocalizedTime(FormatStyle.SHORT).withLocale(Texte.locale)
        .format(Instant.ofEpochMilli(ms).atZone(ZoneId.systemDefault()))
