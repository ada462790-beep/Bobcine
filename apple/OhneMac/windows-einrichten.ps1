# Bobcine — eigener Streaming-Server fürs Heimnetz.
# Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
#
# Proprietär – siehe LICENSE.
# SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

<#
Richtet Windows für den iPhone-Bau ohne Mac ein (Schritt 1 von 2).

  1. WSL mit Ubuntu 24.04 — darin laufen Swift und xtool.
  2. Apple Devices aus dem Microsoft Store — der Apple-Dienst von Windows
     spricht mit dem iPhone über USB. WSL selbst kommt an USB-Geräte nur
     über Umwege (usbipd), und das klappt mit iPhones laut xtool-Fehlerliste
     (Issue 19) schlecht.
  3. WSL so einstellen, dass es diesen Dienst erreicht: 'mirrored'-Netz
     (WSL sieht dann 127.0.0.1 von Windows). Auf älterem Windows 10 geht das
     nicht; dann leitet eine Portweiterleitung nur von WSL aus weiter.

Aufruf in einer PowerShell **als Administrator**:

    Set-ExecutionPolicy -Scope Process Bypass
    .\windows-einrichten.ps1

Danach: neu starten, falls das Skript es sagt, dann Ubuntu öffnen und
wsl-einrichten.sh ausführen (siehe LIESMICH.md).
#>

# 'Continue', nicht 'Stop': Windows PowerShell 5.1 würde sonst schon eine
# harmlose Meldung von wsl.exe auf stderr als Abbruch werten. Fehler prüft
# das Skript selbst über $LASTEXITCODE.
$ErrorActionPreference = "Continue"

function Schritt($text) { Write-Host "`n==> $text" -ForegroundColor Cyan }
function Hinweis($text) { Write-Host "    $text" -ForegroundColor Yellow }

$admin = ([Security.Principal.WindowsPrincipal][Security.Principal.WindowsIdentity]::GetCurrent()
    ).IsInRole([Security.Principal.WindowsBuiltInRole]::Administrator)
if (-not $admin) {
    Write-Host "Bitte PowerShell mit Rechtsklick → 'Als Administrator ausführen' öffnen." -ForegroundColor Red
    exit 1
}

$neustartNoetig = $false
$build = [Environment]::OSVersion.Version.Build

# --- 1. WSL und Ubuntu --------------------------------------------------
Schritt "WSL und Ubuntu 24.04"
$distros = @()
try { $distros = (wsl.exe --list --quiet 2>$null) -replace "`0", "" | Where-Object { $_.Trim() } } catch {}
if ($distros -match "Ubuntu-24.04") {
    Hinweis "Ubuntu 24.04 ist schon da."
} else {
    wsl.exe --install --distribution Ubuntu-24.04 --no-launch
    if ($LASTEXITCODE -ne 0) { throw "wsl --install ist fehlgeschlagen (Code $LASTEXITCODE)." }
    $neustartNoetig = $true
    Hinweis "Installiert. Beim ersten Öffnen von Ubuntu legst du einen Linux-Benutzer und ein Passwort fest."
}
wsl.exe --update 2>$null | Out-Null

# --- 2. Apple Devices ---------------------------------------------------
Schritt "Apple-Gerätedienst (Apple Devices oder iTunes)"
$appleDa = (Get-Service -Name "Apple Mobile Device Service" -ErrorAction SilentlyContinue) -or
           (Get-AppxPackage -Name "AppleInc.AppleDevices" -ErrorAction SilentlyContinue) -or
           (Get-AppxPackage -Name "AppleInc.iTunes" -ErrorAction SilentlyContinue)
if ($appleDa) {
    Hinweis "Schon installiert."
} else {
    # 9NP83LWLPZ9K = 'Apple Devices' im Microsoft Store
    winget install --id 9NP83LWLPZ9K --source msstore --accept-package-agreements --accept-source-agreements
    if ($LASTEXITCODE -ne 0) {
        Hinweis "Ging nicht automatisch. Bitte 'Apple Devices' im Microsoft Store von Hand installieren."
    }
}

# --- 3. WSL erreicht den Apple-Dienst ----------------------------------
Schritt "Verbindung WSL -> Apple-Dienst (Port 27015)"
$mirrored = $false
if ($build -ge 22621) {
    # Windows 11 22H2 oder neuer: mirrored-Netz, WSL sieht 127.0.0.1 von Windows.
    $wslconfig = Join-Path $env:USERPROFILE ".wslconfig"
    $inhalt = if (Test-Path $wslconfig) { Get-Content $wslconfig -Raw } else { "" }
    if (-not $inhalt) { $inhalt = "" }
    if ($inhalt -match "(?im)^\s*networkingMode\s*=\s*(\w+)") {
        $mirrored = ($Matches[1] -eq "mirrored")
        Hinweis "In .wslconfig ist networkingMode=$($Matches[1]) schon gesetzt - lasse ich so."
    } else {
        if ($inhalt -match "(?im)^\s*\[wsl2\]") {
            $inhalt = $inhalt -replace "(?im)^(\s*\[wsl2\][ \t]*)$", "`$1`r`nnetworkingMode=mirrored"
        } else {
            $inhalt = $inhalt.TrimEnd() + "`r`n[wsl2]`r`nnetworkingMode=mirrored`r`n"
        }
        # Ohne BOM: WSL liest die Datei sonst nicht richtig.
        [IO.File]::WriteAllText($wslconfig, $inhalt.TrimStart())
        $mirrored = $true
        Hinweis ".wslconfig: networkingMode=mirrored gesetzt."
        wsl.exe --shutdown 2>$null
    }
}
if (-not $mirrored) {
    # Sonst: Portweiterleitung; die Firewall laesst nur die WSL-Netzwerkkarte durch.
    netsh interface portproxy add v4tov4 listenport=27015 listenaddress=0.0.0.0 connectport=27015 connectaddress=127.0.0.1 | Out-Null
    if (-not (Get-NetFirewallRule -DisplayName "Bobcine WSL usbmuxd" -ErrorAction SilentlyContinue)) {
        New-NetFirewallRule -DisplayName "Bobcine WSL usbmuxd" -Direction Inbound -Protocol TCP `
            -LocalPort 27015 -InterfaceAlias "vEthernet (WSL*)" -Action Allow | Out-Null
    }
    Hinweis "Portweiterleitung 27015 eingerichtet (nur aus WSL erreichbar)."
}

# --- Fertig -------------------------------------------------------------
Schritt "Fertig mit Windows"
if ($neustartNoetig) {
    Write-Host "    Bitte jetzt den PC NEU STARTEN. Danach 'Ubuntu 24.04' im Startmenü öffnen." -ForegroundColor Green
} else {
    Write-Host "    'Ubuntu 24.04' im Startmenü öffnen." -ForegroundColor Green
}
$wslPfad = "/mnt/" + $PSScriptRoot.Substring(0, 1).ToLower() + $PSScriptRoot.Substring(2).Replace("\", "/")
Write-Host "    Dort dann Schritt 2 eingeben:" -ForegroundColor Green
Write-Host "    bash '$wslPfad/wsl-einrichten.sh'"
