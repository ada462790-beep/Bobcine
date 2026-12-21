// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package scan

import "testing"

// Eine Datei in ihrem eigenen Ordner, die an einem fremden Film hing
// („Tron Ares (2025)" an „Timeline", gleiche Sprache, ähnliche Laufzeit),
// wird abgetrennt — und landet nicht über ihren eigenen Ordner wieder am
// alten Eintrag. Vorher fand FilmeImOrdner die Datei selbst, noch an
// „Timeline", und hängte sie bei jedem Durchlauf dorthin zurück.
func TestAbgetrennteDateiBleibtNichtAmAltenEintrag(t *testing.T) {
	werdenGetrenntSpr(t, "Timeline", "Timeline",
		[]int64{6_928_463, 7_198_464}, []string{"de", "de"},
		"Timeline (2003)/Timeline (2003).mkv",
		"Tron Ares (2025)/Tron Ares (2025).mkv")
}
