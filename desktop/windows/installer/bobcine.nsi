; Bobcine — eigener Streaming-Server fürs Heimnetz.
; Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
;
; Proprietär – siehe LICENSE.
; SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary
;
; Installer für Bobcine für Windows (NSIS 3).
;
;   makensis /DVERSION=0.4.0 /DEXE=..\Bobcine.exe /DAUSGABE=..\Bobcine-Setup-0.4.0-windows-x64.exe
;            [/DWEBVIEW2_SETUP=MicrosoftEdgeWebview2Setup.exe] [/DLIBMPV=..\libmpv-2.dll]
;            [/DDOKU=..\..\..] [/DLIZENZ=lizenz.txt]
;            [/DHELFER=..\bobcine-helfer.exe] [/DFFMPEG=..\ffmpeg.exe] [/DFFPROBE=..\ffprobe.exe] bobcine.nsi
;
; LIBMPV: libmpv-2.dll für den eigenen Player (mpv als LGPL-Fassung,
; LGPL-2.1-or-later; siehe DRITTSOFTWARE.md). Ohne sie spielt Bobcine im
; Player der Web-App.
;
; HELFER, FFMPEG, FFPROBE: der Umwandlungs-Helfer (desktop/windows/helfer.go,
; helfer/laden.sh): bobcine-helfer.exe und FFmpeg als eigene Programme
; neben Bobcine.exe (FFmpeg als GPL-Fassung, siehe DRITTSOFTWARE.md). Ohne
; sie zeigt die App „Helfer fehlt in dieser Installation".
;
; LIZENZ: die Lizenz (EULA) für die Lizenzseite. NSIS liest UTF-8 nur mit
; BOM richtig; desktop.yml legt darum eine Abschrift mit BOM an. Ohne
; Angabe nimmt der Installer LICENSE aus DOKU.
;
; Installiert wird für den angemeldeten Benutzer nach
; %LOCALAPPDATA%\Programs\Bobcine — ohne Administratorrechte, ohne
; UAC-Abfrage, wie bei vielen Programmen, die sich selbst aktuell halten.
; Fehlt die WebView2-Laufzeit (selten, nur auf altem Windows 10), startet
; der Installer den kleinen Bootstrapper von Microsoft, der sie holt.

Unicode true
ManifestDPIAware true
SetCompressor /SOLID lzma

!ifndef VERSION
  !define VERSION "0.0.0"
!endif
!ifndef EXE
  !define EXE "..\Bobcine.exe"
!endif
!ifndef AUSGABE
  !define AUSGABE "Bobcine-Setup-${VERSION}-windows-x64.exe"
!endif
!ifndef DOKU
  !define DOKU "..\..\.."
!endif
!ifndef LIZENZ
  !define LIZENZ "${DOKU}\LICENSE"
!endif

!define NAME "Bobcine"
!define HERAUSGEBER "Die Bobcine-Autoren"
; Die Webseite des Projekts — nur ein Link in „Apps und Features"; weder
; Installer noch App rufen sie von selbst auf.
!define WEBSEITE "https://bobcine.com"
!define UNINST_KEY "Software\Microsoft\Windows\CurrentVersion\Uninstall\Bobcine"
!define FENSTERKLASSE "BobcineDesktopFenster"
; So hiess die App früher (Bobine, davor Lumen). Eine solche Installation
; übernimmt dieser Installer und entfernt sie (siehe AltUebernehmen).
; WebView2-Laufzeit (Evergreen), so steht es in Microsofts Anleitung.
!define WEBVIEW2_ID "{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}"

Name "${NAME}"
OutFile "${AUSGABE}"

; Authenticode (desktop.yml): SIGNIEREN ist der Pfad zu signieren.ps1. Dann
; signiert NSIS den Deinstaller, bevor er in den Installer kommt (ab NSIS
; 3.08). Den Installer selbst signiert desktop.yml danach.
!ifdef SIGNIEREN
  !uninstfinalize 'powershell -NoProfile -ExecutionPolicy Bypass -File "${SIGNIEREN}" "%1"' = 0
!endif
InstallDir "$LOCALAPPDATA\Programs\Bobcine"
InstallDirRegKey HKCU "Software\Bobcine" "Pfad"
RequestExecutionLevel user
BrandingText "Bobcine ${VERSION}"

; Versionsangaben am Installer selbst (Eigenschaften › Details).
VIProductVersion "${VERSION}.0"
VIAddVersionKey /LANG=0 "ProductName" "Bobcine"
VIAddVersionKey /LANG=0 "FileDescription" "Bobcine Setup"
VIAddVersionKey /LANG=0 "CompanyName" "${HERAUSGEBER}"
VIAddVersionKey /LANG=0 "LegalCopyright" "© 2026 ${HERAUSGEBER}. Alle Rechte vorbehalten."
VIAddVersionKey /LANG=0 "FileVersion" "${VERSION}"
VIAddVersionKey /LANG=0 "ProductVersion" "${VERSION}"

!include "MUI2.nsh"
!include "LogicLib.nsh"
!include "FileFunc.nsh"
!include "x64.nsh"
!include "WinMessages.nsh"

!define MUI_ICON "bobcine.ico"
!define MUI_UNICON "bobcine.ico"
!define MUI_ABORTWARNING

!define MUI_WELCOMEPAGE_TITLE "$(TitelWillkommen)"
!define MUI_WELCOMEPAGE_TEXT "$(TextWillkommen)"
!insertmacro MUI_PAGE_WELCOME
; Wer installiert, nimmt die Lizenz (EULA) an — ohne „Annehmen“ geht es
; nicht weiter. Ohne Rückfrage (/S) gilt sie mit dem Aufruf als angenommen.
!insertmacro MUI_PAGE_LICENSE "${LIZENZ}"
!insertmacro MUI_PAGE_DIRECTORY
!insertmacro MUI_PAGE_INSTFILES
!define MUI_FINISHPAGE_TEXT "$(TextFertig)"
!define MUI_FINISHPAGE_RUN "$INSTDIR\Bobcine.exe"
!define MUI_FINISHPAGE_RUN_TEXT "$(TextStarten)"
; Der zweite Haken der Abschlussseite legt das Symbol auf den Desktop.
!define MUI_FINISHPAGE_SHOWREADME ""
!define MUI_FINISHPAGE_SHOWREADME_TEXT "$(TextDesktop)"
!define MUI_FINISHPAGE_SHOWREADME_FUNCTION DesktopSymbol
!insertmacro MUI_PAGE_FINISH

!insertmacro MUI_UNPAGE_CONFIRM
!insertmacro MUI_UNPAGE_INSTFILES

!insertmacro MUI_LANGUAGE "German"
!insertmacro MUI_LANGUAGE "English"

; Eigene Texte. Die deutschen von NSIS schreiben „schließen" — Bobcine
; schreibt Schweizer Hochdeutsch und meidet ß-Wörter, damit es überall passt.
LangString TitelWillkommen ${LANG_GERMAN} "Bobcine installieren"
LangString TitelWillkommen ${LANG_ENGLISH} "Install Bobcine"
LangString TextWillkommen ${LANG_GERMAN} "Bobcine bringt deine Filme und Serien von deinem Bobcine-Server in ein eigenes Fenster – mit eigenem Player (mpv), der jede Datei direkt abspielt, Vollbild, Medientasten und mehreren Servern.$\r$\n$\r$\nBobcine wird nur für dich installiert und braucht keine Administratorrechte.$\r$\n$\r$\n$_CLICK"
LangString TextWillkommen ${LANG_ENGLISH} "Bobcine brings the movies and shows on your Bobcine server into a window of its own – with its own player (mpv) that plays every file directly, full screen, media keys and multiple servers.$\r$\n$\r$\nBobcine is installed just for you and doesn't need administrator rights.$\r$\n$\r$\n$_CLICK"
LangString TextFertig ${LANG_GERMAN} "Bobcine ist installiert. Du findest es im Startmenü.$\r$\n$\r$\nBeim ersten Start gibst du die Adresse deines Servers ein, etwa 192.168.1.10:8097."
LangString TextFertig ${LANG_ENGLISH} "Bobcine is installed. You'll find it in the Start menu.$\r$\n$\r$\nWhen you first open it, enter your server's address, for example 192.168.1.10:8097."
LangString TextStarten ${LANG_GERMAN} "Bobcine jetzt öffnen"
LangString TextStarten ${LANG_ENGLISH} "Open Bobcine now"
LangString TextDesktop ${LANG_GERMAN} "Symbol auf dem Desktop"
LangString TextDesktop ${LANG_ENGLISH} "Desktop shortcut"
LangString TextWebView2 ${LANG_GERMAN} "Bobcine braucht die Microsoft-Edge-WebView2-Laufzeit. Sie wird jetzt von Microsoft geladen …"
LangString TextWebView2 ${LANG_ENGLISH} "Bobcine needs the Microsoft Edge WebView2 Runtime. Downloading it from Microsoft …"
LangString TextWebView2Fehlt ${LANG_GERMAN} "Die WebView2-Laufzeit liess sich nicht installieren (keine Verbindung?). Bobcine fragt beim Start noch einmal danach."
LangString TextWebView2Fehlt ${LANG_ENGLISH} "The WebView2 Runtime couldn't be installed (no connection?). Bobcine will ask again when it starts."
LangString TextAltGefunden ${LANG_GERMAN} "Die App unter dem früheren Namen von Bobcine wird übernommen und entfernt …"
LangString TextAltGefunden ${LANG_ENGLISH} "Taking over the app under Bobcine's former name and removing it …"
LangString TextDatenWeg ${LANG_GERMAN} "Auch die Serverliste, die Anmeldungen und die Downloads von Bobcine auf diesem Rechner löschen?$\r$\n$\r$\nDownloads in einem selbst gewählten Ordner bleiben liegen."
LangString TextDatenWeg ${LANG_ENGLISH} "Also delete Bobcine's server list, sign-ins and downloads on this computer?$\r$\n$\r$\nDownloads in a folder you chose yourself are kept."

Function .onInit
  ${IfNot} ${RunningX64}
    MessageBox MB_ICONSTOP "Bobcine für Windows braucht ein 64-Bit-Windows (10 oder 11).$\r$\nBobcine for Windows needs 64-bit Windows (10 or 11)."
    Abort
  ${EndIf}
FunctionEnd

; Ein laufendes Bobcine höflich bitten, sich zu schliessen (es merkt sich
; dabei die Fensterlage), sonst fragen.
!macro FensterSchliessen KLASSE
  FindWindow $0 "${KLASSE}"
  ${If} $0 <> 0
    SendMessage $0 ${WM_CLOSE} 0 0 /TIMEOUT=3000
    StrCpy $1 0
    ${Do}
      Sleep 250
      FindWindow $0 "${KLASSE}"
      IntOp $1 $1 + 1
      ${If} $0 = 0
      ${OrIf} $1 > 20
        ${Break}
      ${EndIf}
    ${Loop}
  ${EndIf}
!macroend

!macro BobcineSchliessen
  !insertmacro FensterSchliessen "${FENSTERKLASSE}"
  !insertmacro HelferWarten
!macroend

; Der Umwandlungs-Helfer läuft als Kind von Bobcine und hört nach dem
; Schliessen des Fensters von selbst auf — er gibt dabei seinen Auftrag
; zurück, das dauert einen Moment. Bis zu 20 Sekunden warten (so lange,
; bis sich bobcine-helfer.exe löschen lässt), dann hart beenden.
!macro HelferWarten
  ${If} ${FileExists} "$INSTDIR\bobcine-helfer.exe"
    StrCpy $1 0
    ${Do}
      ClearErrors
      Delete "$INSTDIR\bobcine-helfer.exe"
      ${IfNot} ${Errors}
      ${AndIfNot} ${FileExists} "$INSTDIR\bobcine-helfer.exe"
        ${Break}
      ${EndIf}
      IntOp $1 $1 + 1
      ${If} $1 > 40
        nsExec::Exec '"$SYSDIR\taskkill.exe" /F /IM bobcine-helfer.exe'
        Pop $0
        Sleep 500
        ${Break}
      ${EndIf}
      Sleep 500
    ${Loop}
  ${EndIf}
!macroend

; Eine Programmdatei freimachen, bevor die neue kommt: Auch ohne Bobcine und
; Helfer hält Windows sie manchmal noch fest — ffmpeg hört einen Moment
; später auf, oder ein Virenscanner liest gerade mit. Sonst fragte NSIS
; „Fehler beim Überschreiben". Bis zu 10 Sekunden versuchen, dann zur Seite
; legen: Eine laufende .exe lässt sich umbenennen, nur nicht überschreiben.
; Nicht nach dem Namen beenden — ffmpeg.exe gehört vielleicht einem anderen
; Programm. Den Rest (.alt) räumt das nächste Update weg.
!macro DateiFreimachen NAME
  Delete "$INSTDIR\${NAME}.alt"
  ${If} ${FileExists} "$INSTDIR\${NAME}"
    StrCpy $1 0
    ${Do}
      ClearErrors
      Delete "$INSTDIR\${NAME}"
      ${IfNot} ${Errors}
        ${Break}
      ${EndIf}
      IntOp $1 $1 + 1
      ${If} $1 > 20
        ClearErrors
        Rename "$INSTDIR\${NAME}" "$INSTDIR\${NAME}.alt"
        ${Break}
      ${EndIf}
      Sleep 500
    ${Loop}
    ClearErrors
  ${EndIf}
!macroend

!macro ProgrammeFreimachen
  !insertmacro DateiFreimachen "ffmpeg.exe"
  !insertmacro DateiFreimachen "ffprobe.exe"
  !insertmacro DateiFreimachen "libmpv-2.dll"
  !insertmacro DateiFreimachen "Bobcine.exe"
!macroend

; Bobcine hiess früher Bobine, davor Lumen. Liegt noch eine Installation
; unter einem dieser Namen da (Eintrag unter „Apps" oder Software\Bobine bzw.
; Software\Lumen), wird sie übernommen und entfernt — erst Bobine, dann
; Lumen; die Daten kommen von der jüngeren, die ältere wird nur entfernt:
;   1. die laufende alte App schliessen (gibt Dateien und das
;      WebView2-Profil frei),
;   2. die Daten umziehen: %APPDATA%\Bobine → %APPDATA%\Bobcine
;      (Serverliste, Fenster) und %LOCALAPPDATA%\Bobine → %LOCALAPPDATA%\Bobcine
;      (WebView2-Profil mit den Anmeldungen) — nur, wenn es den neuen
;      Ordner noch nicht gibt; klappt das nicht, holt die App es beim
;      ersten Start nach (ordner.go),
;   3. Programmdateien, Startmenü- und Desktop-Verknüpfung und den
;      Eintrag unter „Apps" entfernen. Lag eine Desktop-Verknüpfung da,
;      bekommt Bobcine eine.
; Der alte Deinstaller wird nicht aufgerufen: Er fragte nach den Daten,
; und die sollen ja bleiben.
!macro AltUebernehmen ALT ALT_KLASSE
  ReadRegStr $R8 HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\${ALT}" "InstallLocation"
  ${If} $R8 == ""
    ReadRegStr $R8 HKCU "Software\${ALT}" "Pfad"
  ${EndIf}
  ${If} $R8 == ""
  ${AndIf} ${FileExists} "$LOCALAPPDATA\Programs\${ALT}\${ALT}.exe"
    StrCpy $R8 "$LOCALAPPDATA\Programs\${ALT}"
  ${EndIf}
  ${If} $R8 != ""
  ${OrIf} ${FileExists} "$APPDATA\${ALT}\*.*"
  ${OrIf} ${FileExists} "$LOCALAPPDATA\${ALT}\*.*"
    DetailPrint "$(TextAltGefunden) (${ALT})"
    !insertmacro FensterSchliessen "${ALT_KLASSE}"
    ; Das WebView2 der alten App braucht einen Moment, bis es das Profil
    ; loslässt.
    Sleep 1000
    ${IfNot} ${FileExists} "$APPDATA\Bobcine\*.*"
    ${AndIf} ${FileExists} "$APPDATA\${ALT}\*.*"
      ClearErrors
      Rename "$APPDATA\${ALT}" "$APPDATA\Bobcine"
      ${If} ${Errors}
        DetailPrint "${ALT}: $APPDATA\${ALT} bleibt (die App übernimmt es beim Start)"
      ${EndIf}
    ${EndIf}
    ${IfNot} ${FileExists} "$LOCALAPPDATA\Bobcine\*.*"
    ${AndIf} ${FileExists} "$LOCALAPPDATA\${ALT}\*.*"
      ClearErrors
      Rename "$LOCALAPPDATA\${ALT}" "$LOCALAPPDATA\Bobcine"
      ${If} ${Errors}
        DetailPrint "${ALT}: $LOCALAPPDATA\${ALT} bleibt (die App übernimmt es beim Start)"
      ${EndIf}
    ${EndIf}
    ${If} $R8 != ""
      Delete "$R8\${ALT}.exe"
      Delete "$R8\libmpv-2.dll"
      Delete "$R8\LICENSE.txt"
      ; Nur in Fassungen bis v0.1.43 (damals AGPL).
      Delete "$R8\LICENSE-EXCEPTIONS.txt"
      Delete "$R8\THIRD_PARTY.md"
      Delete "$R8\DRITTSOFTWARE.md"
      Delete "$R8\Deinstallieren.exe"
      RMDir "$R8"
    ${EndIf}
    ${If} ${FileExists} "$DESKTOP\${ALT}.lnk"
      StrCpy $R9 "desktop"
    ${EndIf}
    Delete "$SMPROGRAMS\${ALT}.lnk"
    Delete "$DESKTOP\${ALT}.lnk"
    DeleteRegKey HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\${ALT}"
    DeleteRegKey HKCU "Software\${ALT}"
  ${EndIf}
!macroend

Section "Bobcine" SecBobcine
  SectionIn RO
  !insertmacro BobcineSchliessen
  StrCpy $R9 ""
  !insertmacro AltUebernehmen "Bobine" "BobineDesktopFenster"
  !insertmacro AltUebernehmen "Lumen" "LumenDesktopFenster"

  SetOutPath "$INSTDIR"
  !insertmacro ProgrammeFreimachen
  ; Ist eine Datei trotzdem gesperrt, bietet NSIS selbst „Wiederholen" an.
  File "/oname=Bobcine.exe" "${EXE}"
!ifdef LIBMPV
  File "/oname=libmpv-2.dll" "${LIBMPV}"
!endif
!ifdef HELFER
  File "/oname=bobcine-helfer.exe" "${HELFER}"
!endif
!ifdef FFMPEG
  File "/oname=ffmpeg.exe" "${FFMPEG}"
!endif
!ifdef FFPROBE
  File "/oname=ffprobe.exe" "${FFPROBE}"
!endif
  ; Die Lizenz und die Liste der Drittsoftware samt deren Lizenzen
  ; begleiten jede Installation — Letzteres verlangen die Lizenzen von
  ; libmpv, FFmpeg und den übrigen Bausteinen.
  File "/oname=LICENSE.txt" "${DOKU}\LICENSE"
  ; Stammt aus einer Fassung bis v0.1.43 (damals AGPL), gehört nicht mehr dazu.
  Delete "$INSTDIR\LICENSE-EXCEPTIONS.txt"
  File "/oname=THIRD_PARTY.md" "${DOKU}\THIRD_PARTY.md"
  File "/oname=DRITTSOFTWARE.md" "${DOKU}\DRITTSOFTWARE.md"
  ; libmpv-2.dll steht unter der LGPL (Teile Apache-2.0): deren Texte, dazu
  ; die GPL, auf die die LGPL verweist, gehören zu jeder Kopie — die GPL
  ; auch für ffmpeg.exe und ffprobe.exe des Umwandlungs-Helfers.
  SetOutPath "$INSTDIR\lizenztexte"
  File "${DOKU}\lizenztexte\*.txt"
  SetOutPath "$INSTDIR"

  WriteUninstaller "$INSTDIR\Deinstallieren.exe"
  CreateShortcut "$SMPROGRAMS\Bobcine.lnk" "$INSTDIR\Bobcine.exe" "" "$INSTDIR\Bobcine.exe" 0
  ; Hatte Bobine (oder Lumen) ein Symbol auf dem Desktop, bekommt Bobcine eines.
  ${If} $R9 == "desktop"
    CreateShortcut "$DESKTOP\Bobcine.lnk" "$INSTDIR\Bobcine.exe" "" "$INSTDIR\Bobcine.exe" 0
  ${EndIf}

  WriteRegStr HKCU "Software\Bobcine" "Pfad" "$INSTDIR"
  WriteRegStr HKCU "${UNINST_KEY}" "DisplayName" "Bobcine"
  WriteRegStr HKCU "${UNINST_KEY}" "DisplayVersion" "${VERSION}"
  WriteRegStr HKCU "${UNINST_KEY}" "DisplayIcon" "$INSTDIR\Bobcine.exe,0"
  WriteRegStr HKCU "${UNINST_KEY}" "Publisher" "${HERAUSGEBER}"
  WriteRegStr HKCU "${UNINST_KEY}" "URLInfoAbout" "${WEBSEITE}"
  WriteRegStr HKCU "${UNINST_KEY}" "HelpLink" "${WEBSEITE}"
  WriteRegStr HKCU "${UNINST_KEY}" "InstallLocation" "$INSTDIR"
  WriteRegStr HKCU "${UNINST_KEY}" "UninstallString" '"$INSTDIR\Deinstallieren.exe"'
  WriteRegStr HKCU "${UNINST_KEY}" "QuietUninstallString" '"$INSTDIR\Deinstallieren.exe" /S'
  WriteRegDWORD HKCU "${UNINST_KEY}" "NoModify" 1
  WriteRegDWORD HKCU "${UNINST_KEY}" "NoRepair" 1
  ${GetSize} "$INSTDIR" "/S=0K" $0 $1 $2
  IntFmt $0 "0x%08X" $0
  WriteRegDWORD HKCU "${UNINST_KEY}" "EstimatedSize" "$0"
SectionEnd

Section "WebView2" SecWebView2
  ; Schon da? Maschinenweit (32-Bit-Ansicht der Registry) oder nur für
  ; diesen Benutzer. „0.0.0.0" heisst: deinstalliert.
  SetRegView 32
  ReadRegStr $0 HKLM "SOFTWARE\Microsoft\EdgeUpdate\Clients\${WEBVIEW2_ID}" "pv"
  SetRegView lastused
  ${If} $0 == ""
  ${OrIf} $0 == "0.0.0.0"
    ReadRegStr $0 HKCU "Software\Microsoft\EdgeUpdate\Clients\${WEBVIEW2_ID}" "pv"
  ${EndIf}
  ${If} $0 != ""
  ${AndIf} $0 != "0.0.0.0"
    DetailPrint "WebView2 $0"
    Return
  ${EndIf}
!ifdef WEBVIEW2_SETUP
  DetailPrint "$(TextWebView2)"
  InitPluginsDir
  File "/oname=$PLUGINSDIR\MicrosoftEdgeWebview2Setup.exe" "${WEBVIEW2_SETUP}"
  ExecWait '"$PLUGINSDIR\MicrosoftEdgeWebview2Setup.exe" /silent /install' $1
  ${If} $1 <> 0
    DetailPrint "WebView2-Bootstrapper: $1"
    MessageBox MB_ICONEXCLAMATION "$(TextWebView2Fehlt)" /SD IDOK
  ${EndIf}
!else
  DetailPrint "$(TextWebView2Fehlt)"
!endif
SectionEnd

Function DesktopSymbol
  CreateShortcut "$DESKTOP\Bobcine.lnk" "$INSTDIR\Bobcine.exe" "" "$INSTDIR\Bobcine.exe" 0
FunctionEnd

Section "Uninstall"
  !insertmacro BobcineSchliessen
  !insertmacro ProgrammeFreimachen
  Delete "$INSTDIR\bobcine-helfer.exe"
  Delete "$INSTDIR\LICENSE.txt"
  Delete "$INSTDIR\LICENSE-EXCEPTIONS.txt"
  Delete "$INSTDIR\THIRD_PARTY.md"
  Delete "$INSTDIR\DRITTSOFTWARE.md"
  Delete "$INSTDIR\lizenztexte\*.txt"
  RMDir "$INSTDIR\lizenztexte"
  Delete "$INSTDIR\Deinstallieren.exe"
  RMDir "$INSTDIR"
  Delete "$SMPROGRAMS\Bobcine.lnk"
  Delete "$DESKTOP\Bobcine.lnk"
  DeleteRegKey HKCU "${UNINST_KEY}"
  DeleteRegKey HKCU "Software\Bobcine"
  ; „Mit Windows starten" (Umwandlungs-Helfer) zeigte auf die gelöschte .exe.
  DeleteRegValue HKCU "Software\Microsoft\Windows\CurrentVersion\Run" "Bobcine"
  ; Einstellungen, Anmeldungen und Downloads nur auf Nachfrage — wer neu installiert,
  ; will seine Server meist behalten. Ohne Rückfrage (/S) bleiben sie.
  MessageBox MB_YESNO|MB_ICONQUESTION|MB_DEFBUTTON2 "$(TextDatenWeg)" /SD IDNO IDNO behalten
    RMDir /r "$APPDATA\Bobcine"
    RMDir /r "$LOCALAPPDATA\Bobcine"
  behalten:
SectionEnd
