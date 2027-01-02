<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/bobcine-wortmarke-dunkel.svg">
  <img src="docs/bobcine-wortmarke.svg" alt="Bobcine" height="64">
</picture>

# Bobcine

> **The source code is viewable but not free to use.** Copying, modifying, redistributing and running it yourself are not permitted without a licence. Versions up to and including v0.1.43 remain under the AGPL-3.0 (see [LICENSE](LICENSE)).

*[Deutsche, ausführliche Fassung](README.md)* — the German README is the
complete documentation; this page is a short English summary. Website:
[bobcine.com](https://bobcine.com). Bobcine was called **Bobine** (and
**Lumen** before that) — see [Bobine is now Bobcine](#bobine-is-now-bobcine).

Bobcine is your own streaming service at home. Movies and shows from your
own disks, on every device in the house — calm, tidy, with an interface
that looks like Apple built it. Bobcine runs as a single Docker container
on your NAS and needs no account and no cloud. From version 0.1.44 on,
Bobcine is proprietary software (see [License](#license)).

Bobcine is deliberately a server for **movies and TV shows** only — there
are no music or photo libraries. Music and photo libraries from older
versions are removed on the first start of a newer version (files on disk
stay untouched; a backup `bobcine.db.vor-umbau` is written first).

**The promise: the admin never sees who watches what.** You run the server
and decide who belongs and what they may see. But when someone watches
something, for how long, and what — that stays with them. Bobcine keeps no
watch history, the admin pages don't show it, and there is no query for it.
Tests make sure it stays that way. What is stored and what isn't is listed
(in German) in [DATENSCHUTZ.md](DATENSCHUTZ.md).

## Features

- **One server, every device:** browser, Windows app, iPhone, iPad, Mac,
  Apple TV, Android, Android TV and Fire TV.
- **Understands your library:** movies, shows, collections, several
  versions of one movie, movies split into parts, NFO files and local
  artwork. Metadata from TMDb, IMDb and Rotten Tomatoes ratings via OMDb.
- **Several versions of one movie:** *Play* starts the version an admin
  set as default. Without one, Bobcine picks a version the device can play
  without transcoding (e.g. H.264 instead of HEVC for a browser without
  HEVC), otherwise the highest resolution. Anyone can pick another version
  in the player under *Quality* — no admin rights needed.
- **Plays everything:** direct play when the device can handle the file,
  otherwise transcoding — with hardware acceleration (VAAPI, Quick Sync,
  NVENC) if available. Audio tracks, subtitles (including download from
  OpenSubtitles), skip intro, continue watching, trickplay thumbnails,
  downloads for offline viewing.
- **For every person:** own profiles, watchlist, ratings, shared and
  collaborative lists, kids' profiles with age limits, invitations by link.
- **Remote access without opening ports:** through a small relay that
  cannot see inside — Bobcine encrypts end to end, the key stays at home.
- **Moving from Emby or Jellyfin:** each profile brings over its own
  watched state, progress and favorites.
- **Languages:** German (Switzerland, Germany, Austria) and English (US, UK).

## Windows app

Bobcine is also available as a Windows program (Windows 10 and 11, 64-bit)
with a Start menu entry and its own icon on the desktop and taskbar. It
shows your server's web interface in a window of its own:

- **Several servers:** On first launch, enter the address, for example
  `192.168.1.10:8097` (without a port Bobcine tries 8097). Bobcine checks that
  a Bobcine server answers there and shows its name. Add more servers like in
  Emby and switch with **Ctrl+Shift+S**, with "Switch Server" (on "Who’s
  Watching?" and under *Me*) or from the window menu (Alt+Space). You stay
  signed in on each server.
- **Own player (mpv):** the app plays movies and episodes itself with
  [mpv](https://mpv.io) — the original file straight from the server, no
  transcoding on the NAS: MKV, HEVC and AV1 (10-bit, 4K, HDR too), AC3,
  E-AC3, DTS and TrueHD audio, PGS and styled ASS subtitles. The controls
  are the familiar ones of the web app (timeline with previews, ±10 s,
  audio, subtitles, chapters, skip intro, next episode with countdown, full
  screen via double-click, F or F11, Esc to go back). The sound comes from
  **Bobcine.exe itself**, so the volume mixer and mixing tools such as Logi
  MIXLINE list it as "Bobcine"; pick the output device under the gear icon.
  When the server limits bandwidth away from home, mpv plays the
  transcoded stream (HLS). Progress and "watched" reach the server as in
  the browser.
- **Full screen:** F11 (or Alt+Enter) for the window; the player's full
  screen button fills the whole screen.
- **Media keys:** play/pause, next, previous and stop on the keyboard; with
  the browser player also in Windows' media controls.
- **Links to IMDb, TMDb etc.** open in your default browser.
- **Updates:** At most once a day Bobcine asks GitHub for a newer version and
  offers it in the bottom right corner. It downloads only when you click,
  and checks signature and checksum like the server update does. If you
  like, turn on **Install updates automatically** on the app's start page
  (server list, Ctrl+Shift+S; off by default): Bobcine then downloads and
  checks new versions itself and installs them silently when you quit
  Bobcine — never in the middle of a movie.

**Download** `Bobcine-Setup-<version>-windows-x64.exe` from the
[releases](https://github.com/ada462790-beep/Bobcine/releases/latest).
The installer doesn't need administrator rights (it installs just for you
into `%LOCALAPPDATA%\Programs\Bobcine`). If Microsoft's WebView2 Runtime is
missing (it ships with Windows 11 and nearly every Windows 10), the
installer fetches it.

**Windows warns on first run ("Windows protected your PC").** The installer
isn't signed with a paid code signing certificate. Click **More info › Run
anyway**. To be sure, compare its checksum with `pruefsummen.txt` of the
same release first (`Get-FileHash Bobcine-Setup-….exe` in PowerShell).

Uninstall it under *Settings › Apps*; Bobcine asks whether to remove the
server list and sign-ins as well. Built with Go and WebView2 (the Chromium
that comes with Windows) — no bundled browser, no Electron — plus
`libmpv-2.dll` (mpv with FFmpeg, GPL-3.0-or-later, built by Bobcine from
fixed versions in [`desktop/windows/mpv/bau/`](desktop/windows/mpv/bau/),
sources attached to every release, see [THIRD_PARTY.md](THIRD_PARTY.md));
the installer is about 20 MB.
Without the DLL Bobcine falls back to the web app's player. Source:
[`desktop/windows/`](desktop/windows/).

## Install with Docker

> **Step-by-step guide (PDF, German):** [Bobcine-Installationsanleitung.pdf](docs/Bobcine-Installationsanleitung.pdf)

The image is public: **`ghcr.io/ada462790-beep/bobcine`** (amd64 and
arm64). No registry login, no token.

1. Create a data folder, e.g. `/volume1/docker/bobcine/daten` on a Synology
   or `/srv/bobcine/daten` on Linux.
2. Copy [`docker-compose.yml`](docker-compose.yml) into the folder above it
   and adjust:
   - the data folder (`source:` under `volumes`),
   - your media folders, e.g. `/volume1/video:/volume1/video:rw`
     (`:rw` lets Bobcine merge movies split into parts; it never deletes
     anything),
   - `PUID`/`PGID` — the user that may read your media (Synology: usually
     `1026`/`100`, Linux: usually `1000`/`1000`),
   - `TZ`, your time zone.
   - Access times: mount your media volume with `noatime`, so file access
     times don't reveal what was watched when. Bobcine itself opens media
     files with `O_NOATIME` on Linux where allowed (only if the files belong
     to the `PUID` user), but FFmpeg reads them on its own. Synology: in
     Storage Manager, set the volume's file access time recording to
     *Never*; Linux: `noatime` instead of `relatime` in `/etc/fstab`.
   - Leave `network_mode: host` as it is: Bobcine then runs in the NAS's
     network and sees the real addresses of your devices (see
     [Home or away](#home-or-away-docker-and-addresses)). There is no
     `ports:` block; Bobcine listens directly on port 8097 of the NAS.
3. Start it:

   ```bash
   sudo docker compose up -d
   ```

   On a Synology: *Container Manager › Project › Create*, paste the file.
4. If the NAS firewall is on (Synology: *Control Panel › Security ›
   Firewall*), allow port **8097/TCP** from your home network only (e.g.
   `192.168.1.0/24`). With `network_mode: host` the firewall applies to
   Bobcine like to any other service.
5. Open `http://<your-nas>:8097`, create the owner account and add your
   libraries.

Updating: `sudo docker compose pull && sudo docker compose up -d`, or with
one click in the admin pages — see [One-click updates](#one-click-updates).
Bobcine always
listens on port **8097**. To watch away from home, see
[below](#watch-away-from-home); don't forward port 8920.

### Home or away: Docker and addresses

Bobcine decides by the sender address whether a device is at home (profile
picker, setup, import from Emby/Jellyfin, no quality limit for remote
streaming). In bridge mode (the old `ports: - "8097:8097"` block) Docker
on some NAS — Synology included — passes every connection through the
container network's gateway (`172.17.0.1` or similar). Bobcine then sees
the same address for every device and, to be safe, treats all of them as
away ("Import from Emby or Jellyfin only works at home").

*Admin › This device* shows what Bobcine sees: the address, whether it
counts as home, and why — plus a hint when requests arrive via Docker's
gateway. To switch: in the `bobcine` service delete the `ports:` block and
add `network_mode: host`; with the updater enabled set
`BOBCINE_AKTUALISIERER_URL=http://127.0.0.1:8080` and give the updater
`ports: - "127.0.0.1:8080:8080"`; if Emby or Jellyfin with HTTPS runs on
the same NAS and Bobcine has HTTPS on (`BOBCINE_TLS` or the relay), set
`BOBCINE_TLS_ADDR=:8921`; allow 8097 in the NAS firewall; then *Action ›
Build*. Requests from the NAS itself (e.g. its reverse proxy), from other
containers, via the router, with `X-Forwarded-For` or via the relay still
count as away. A public IPv6 address never counts as home either — open
Bobcine via the NAS's IPv4 address at home.

### Watch away from home

Turn on *Admin › Watch away from home*. Bobcine checks whether it answers
from outside, otherwise asks your router for the port forward it needs, and
tells you in one sentence where things stand:

- **Green, “Works”:** someone has already come in this way. Done.
- **Yellow, “Not seen from outside yet”:** turn off Wi-Fi on your phone and
  scan the code on the screen. Once the phone says “It works!”, the light
  turns green by itself. In Docker, Bobcine often can't see where a request
  comes from; the page on the phone then asks whether Wi-Fi is really off. A
  device on your own Wi-Fi never turns the light green, even if it uses the
  outside name.
- **Red:** the one thing that is still missing is written below it.

After that there is nothing to set up: **every device that was signed in at
home once finds the server by itself when you're away.** Server and apps
must be 0.1.72 or later.

**To invite someone who was never at your home:** *Admin › Accounts and
Permissions › Create Invitation Link* gives you a ready-made message, for the
family chat, say. The person installs the Bobcine app (0.1.73 or later),
copies the whole message and taps *Paste Invitation* in the app. Then a name
and a PIN, done. The link works once and expires after seven days. For a new
phone of someone who already has a profile, Admin shows a separate code under
*Sign in a new phone away from home*.

Both links start with `bobcine://` and belong in the app. In a browser your
outside address shows a warning because your server issues its own
certificate; the app checks for exactly that certificate instead.

| What it says | What to do |
|---|---|
| *A name is still missing* | Your provider changes your number from time to time; a name always points to the current one. Free on a Synology NAS: *Control Panel › External Access › DDNS › Add*, provider *Synology*. Enter the name in Bobcine. |
| *In the router, forward port 8097 (TCP) to 192.168.…* | Routers call this *port forwarding* or *NAT*. Enter exactly the numbers Bobcine shows. If someone else manages the router, send them this sentence. |
| Yellow, and the page doesn't load on the phone | If the NAS firewall is on, its rule for port 8097 must allow *All* sources, not just the home network. Otherwise the port forward isn't right yet. |
| *Your internet provider doesn't give you your own address* | Several customers share one address (CGNAT). Ask the provider for a public IPv4 address, or use the relay. |

Port 8097 is enough. It speaks plain HTTP at home as before and HTTPS as
well; unencrypted requests from the internet are refused before a PIN or a
movie crosses the line. Bobcine issues its own certificate, and the apps
don't trust it blindly: the server must prove that it knows this device's
sign-in, and the proof only holds for exactly this certificate. Strangers
who find the port see that a Bobcine runs there and its version — no names,
no profiles, no titles. Turning the switch off removes Bobcine's own port
forward and refuses requests from the internet even if the router still
forwards them; home network, VPN, reverse proxy and relay aren't affected.
A browser away from home warns about the self-issued certificate; the apps
don't. In Docker's old bridge mode Bobcine can't ask the router; forward
the port by hand or switch to `network_mode: host`.

Other ways — the relay (no open port at all), your own reverse proxy, or a
VPN such as Tailscale — are folded away under *Other ways*.

### Your own address from outside

If you already reach Bobcine under a name of your own — a DDNS name like
`name.synology.me`, your own domain behind a reverse proxy (Synology,
Nginx Proxy Manager, Caddy, Traefik) or a Tailscale name — enter it under
*Admin › Watch away from home › Other ways*, e.g.
`https://name.synology.me`. A host name or IP address is allowed,
optionally with a port and `https://` or `http://`; without a scheme
Bobcine assumes `https://` (except for ports 80 and 8097). Paths, queries
and user names are rejected; non-ASCII names become punycode. Only the
owner can change it, and the admin code is asked again.

What it does:

- **The name is allowed** (DNS-rebinding protection), just like
  `BOBCINE_HOSTS`, which keeps working and is shown read-only.
- **Admin shows every way out** with its state: the relay (connected or
  not) and your address — *entered*, or when a request from outside last
  arrived through it. Bobcine keeps only times and yes/no flags (did
  `X-Forwarded-For` arrive, was it encrypted), in memory, never addresses.
  Requests from outside **without** `X-Forwarded-For` mean a port forward
  instead of a proxy; unencrypted ones are refused.
- **"Test"** fetches `<address>/api/v1/health` from your browser. On the
  home network this often fails because the router doesn't loop requests
  to its own public address back (no hairpin NAT) — check from your phone
  with Wi-Fi off.
- **Invitations and apps know it.** A new invitation comes with a message
  containing a link for the app and, behind a reverse proxy or with a
  recognized certificate, one for the browser. `/hello` reports it to
  devices at home as `adresseAussen`, and so does every response that
  hands out a token (sign-in, invitation, TV code).
- **The apps switch by themselves.** If the home address doesn't answer
  (2–3 seconds), the phone, tablet, Mac, TV and Windows apps try the
  outside address — with its ordinary certificate (Let's Encrypt), never
  with the relay's pinned one. They only send their token there once
  `kennung` in `/hello` matches the one seen at home. After a network
  change (Wi-Fi ↔ mobile) the home address comes first again.
- **Double protection.** The identifier alone is public — someone who
  forges `/hello` at home could plant their own address that shows the
  real identifier. So the server at the outside address must also prove
  that it knows the device's token: `POST /api/v1/hello/beweis` with a
  fresh random nonce; the answer is an HMAC-SHA256 keyed with
  SHA-256(token) (which the server stores instead of the token anyway)
  over nonce, identifier and the address the app is talking to. The token
  itself never crosses the network for this. The server only computes the
  proof for its own outside address (and, at home, for home-network
  addresses), so a fake address that just forwards the question to the
  real server gets no matching answer. Unknown devices get an answer of
  the same shape with a random key. Apps that aren't signed in don't
  switch to the outside address; a server without the proof (older) gets
  no token there. If the device doesn't know the certificate, the app asks
  for version 2 of the proof (`"v": 2`), which also covers the SHA-256 of
  the certificate used on this very connection; someone in the middle would
  show a different one. Windows keeps only SHA-256 of the web app's token for
  this. The same applies at home over http: on a foreign Wi-Fi with the
  same address (say 192.168.1.10), someone can show the copied
  identifier. Once the server has given the proof at the home address,
  the app remembers that and asks for it there after every start and
  network change before the token goes there (Windows doesn't load the
  web app or let any request through before that). If it fails, the app
  continues via the outside address or says why. Behind a Docker bridge
  (or without a matching `BOBCINE_HEIMNETZ`) the server only sees the
  gateway at home and never gives the proof — the app doesn't remember
  such servers, and nothing changes for them. If you set the server up
  differently and are locked out afterwards, remove it in the app and add
  it again. What remains: someone who takes over the name of your outside
  address (DNS) and keeps relaying requests to the real server isn't
  stopped by this — only a name nobody else controls helps there.

It changes **nothing** about home vs. away: a request through your own
name doesn't count as home because the name is known. Requests via a proxy
(with `X-Forwarded-For`) or from outside the home network are away.

### Bobine is now Bobcine

Bobcine was called **Bobine** until December 2026 (repository `Bobine`,
image `ghcr.io/ada462790-beep/bobine`) and **Lumen** before that
(repository `lumen-media`, image `ghcr.io/ada462790-beep/lumen-media`).
The project website is [bobcine.com](https://bobcine.com). **Existing
installations keep running**, but updates are only published under the
new name:

- Since v0.1.67, releases are pushed (and signed) only as
  `ghcr.io/ada462790-beep/bobcine` (relay: `bobcine-relay`). `…/bobine`
  and `…/lumen-media` stay at v0.1.66 — switch as described below.
  Admin › Updates shows a hint while a container still runs an old name.
- Environment variables are now `BOBCINE_…`; the old `BOBINE_…` and
  `LUMEN_…` names still work (`BOBCINE_…` wins, then `BOBINE_…`, then
  `LUMEN_…`).
- On first start Bobcine renames `bobine.db` (or `lumen.db`, with
  `-wal`/`-shm` and companion files) to `bobcine.db` and the backups
  `sicherungen/bobine-N.db` to `bobcine-N.db`, after closing the database
  cleanly. The data folder stays where it is.
- Service and container name (`bobine`, `lumen`), folders and port 8097 may
  stay; `docker exec bobine bobine zuruecksetzen` still works.
- Servers up to v0.1.42 check `ada462790-beep/bobine` for updates; GitHub
  redirects the old repository address, and releases carry the packages
  under the old names for a while, so they update without any action.
- The Android, iPhone/iPad and Apple TV apps have new app IDs
  (`org.bobcine.app`, `org.bobcine.tv`, `org.bobcine.app.tv`): install the
  new one next to the old, then uninstall the old one and add your server
  again. Invite links with `bobine://` and `lumen://` still open the new
  app. On the Mac, the Bobcine app takes over the Bobine app's server list,
  settings and downloads (you sign in once more). The Windows app updates
  itself as before; the Bobcine setup takes over the server list and
  sign-ins and removes the old Bobine (or Lumen) app and its shortcuts.

To switch (one line, data stays): in your existing `docker-compose.yml`
replace `ghcr.io/ada462790-beep/bobine:latest` (or
`ghcr.io/ada462790-beep/lumen-media:latest`, or the very old, private
`ghcr.io/ada462790-beep/lumen:latest`) with
`ghcr.io/ada462790-beep/bobcine:latest` and recreate the container. Don't
copy the new template over an existing one — it uses different folders.

Without Docker: download the package for your platform from the
[releases](https://github.com/ada462790-beep/Bobcine/releases), unpack
it and run `./bobcine` (FFmpeg should be installed; Linux needs glibc 2.34 or
newer, e.g. Debian 12 or Ubuntu 22.04). Then open
`http://<address-of-that-machine>:8097` **from another device on your home
network** and create the owner. Setup from the machine itself (`localhost`)
is refused, because a reverse proxy could be sitting there; to allow it,
start with `BOBCINE_HEIMNETZ=192.168.1.0/24,127.0.0.1,::1` (your own network).
The new version is test-started before an update is installed, and if it
gives up on its first start, the previous one comes back. The admin pages check
for new versions and install signed updates — no GitHub token required.
Updates come from the releases of this repository
(`BOBCINE_UPDATE_REPO` selects another one).

**Forgot the owner PIN?** Reset it over SSH on the server:
`sudo docker exec -it bobcine bobcine zuruecksetzen` lists the profiles,
`... zuruecksetzen --konto NAME` sets a new PIN (`--art password` for a
password, `--verwaltung` also clears the admin PIN). The owner keeps all
history; resetting someone else's profile this way deletes their history,
watchlist and ratings, just like in the app, and the new PIN only works as
a one-time code: at the next sign-in that person sets their own PIN (or
password, if the profile uses one), entering it twice. A one-time code is
valid for 72 hours; after that an admin has to issue a new one. App versions
older than this release cannot finish this step — use the web app or update
the app first.
On a Synology this also works **without SSH**: create a user-defined
script task as **root** in *Control Panel › Task Scheduler* with
`printf '2580\n2580\n' | /usr/local/bin/docker exec -i bobcine bobcine zuruecksetzen --konto NAME --verwaltung > /volume1/docker/bobcine/zuruecksetzen.txt 2>&1`
(the new PIN twice), run it once, check the text file, then delete the
task and the file — the script contains the new PIN.

The full admin pages are **desktop only** by design (browser or Mac app).
The phone apps have a small admin page (status, update, library check, log,
wishes), always behind the admin code; tablets and TVs are for watching. Open invitations can be listed
and revoked under *Admin › Accounts*. Arrow keys and a TV remote's D-pad
move focus between cards and buttons, Backspace/Back goes back, F6 jumps
between content and navigation; text follows the browser/system text size.

## Re-encoding with the conversion helper

Old movies (DivX/XviD, MPEG-2, WMV …) can be converted to HEVC or H.264 in
MKV under Admin › Re-encode, either on a second computer or overnight on the
server itself. The helper detects the graphics card by itself (NVIDIA,
Intel, AMD, otherwise the CPU). The original goes to `.bobcine-papierkorb`
in the same folder for 14 days or is kept as a second version; watched
status, ratings and lists are kept.

- **Windows app:** "Add helper" in the admin area shows a code that you
  enter in the app. While the app is playing something, the helper pauses.
  The best choice with an NVIDIA card.
- **Docker on a second computer:** template
  [`docker-compose.helfer.yml`](docker-compose.helfer.yml) (also attached to
  every release): enter the server address and the code, then
  `docker compose -f docker-compose.helfer.yml up -d`. Same image as the
  server, with `BOBCINE_ROLE=helfer`. NVENC most likely does not work in the
  (Alpine) image.

Part of Bobcine Plus (free for everyone as long as there are no paid plans).

## Synology without Docker (Package Center)

Bobcine also comes as a DSM package (SPK) for **DSM 7.2 and later** — no
Container Manager, installed and updated in Package Center. Two files per
release: `bobcine-vX-synology-x86_64.spk` for Intel/AMD (the “+” models)
and `bobcine-vX-synology-aarch64.spk` for 64-bit ARM (Realtek
RTD1296/RTD1619B, e.g. DS218, DS220j, DS223, DS124). Background, limits and
the answers to issue #1 (German): [docs/synology-paket.md](docs/synology-paket.md).

**Install**

1. *Package Center › Settings › Package Sources › Add*: name
   `SynoCommunity`, location `https://packages.synocommunity.com`. Then
   install **FFmpeg 8** under *Community* (Bobcine needs it for transcoding;
   Package Center requires it as a dependency).
2. Download the matching SPK from the
   [release](https://github.com/ada462790-beep/Bobcine/releases/latest)
   (*Control Panel › Info Center* shows the processor).
3. *Package Center › Manual Install › Browse* → pick the SPK → accept the
   license. DSM warns because the package is not from Synology — confirm
   with *Yes*.
4. **Grant access to your media:** *Control Panel › Shared Folder*, select
   the folder with your movies › *Edit › Permissions*, choose **System
   internal user** in the drop-down at the top and tick *Read* for
   **bobcine** (*Read/Write* if Bobcine should merge multi-part movies or
   turn ISOs into MKV). Repeat for every media folder.
5. Open Bobcine from the main menu (or `http://NAS-address:8097`), create
   the owner, add a library: the folder picker shows `/volume1` (and other
   volumes); locked folders are the ones without read access from step 4.

**Update:** *Admin › Updates* reports a new version and links the matching
SPK. Install it on top via *Manual Install* — data and settings stay.
Inside the package Bobcine never replaces itself, so “Update automatically”
is off there.

**Uninstalling** removes the package's data folder too
(`/var/packages/bobcine/var/daten`: database, profiles, watch history,
backups). Your movies stay. So never uninstall to update.

**Limits:** DSM does not give a third-party package hardware transcoding
(`/dev/dri`) on its own — Bobcine then transcodes on the CPU. How to add the
package user to the `videodriver` group via SSH is described in
[docs/synology-paket.md](docs/synology-paket.md#grenzen). If you want
hardware acceleration without tinkering, stay with the container. Custom
settings (`BOBCINE_…`) go into the file `/var/packages/bobcine/var/umgebung`.

## One-click updates

Inside a container Bobcine can't replace itself — the whole image is
swapped. A small companion does that: the **updater**
([Watchtower](https://github.com/nicholas-fedor/watchtower), the
maintained fork by Nick Fedor, pinned to `nickfedor/watchtower:1.24.0`).
Once it is set up, *Admin › Updates* shows an **Update Now** button, and
*Update automatically* (night window) works in a container too.

When you press it, Bobcine asks first if someone is watching, asks for your
PIN or password again, writes the database cleanly to disk, logs the
update and tells the updater "now". The updater pulls the new image, stops
Bobcine (30 seconds to shut down cleanly), starts it with the new image and
removes the old one. The page shows "Updating" and reports back once the
new version is running. In the night window the same happens, but only
when nobody is watching.

**Security:** only the updater gets Docker access (`/var/run/docker.sock`),
Bobcine does not. The updater is published only on the NAS's own
`127.0.0.1:8080` (not reachable from other devices) and accepts only requests carrying the secret
token, so all Bobcine can tell it is "update now". It only touches
containers labelled `com.centurylinklabs.watchtower.enable=true` — i.e.
Bobcine. The token never appears in API responses, logs or error messages,
and the address can only be set in `docker-compose.yml`, not in the UI.

Settings on the `bobcine` service: `BOBCINE_AKTUALISIERER_URL`
(`http://127.0.0.1:8080` with `network_mode: host`, as in the template;
`http://bobcine-aktualisierer:8080` — older templates: `http://aktualisierer:8080` — if Bobcine still runs in bridge mode) and `BOBCINE_AKTUALISIERER_TOKEN` (same value
as the updater's `WATCHTOWER_HTTP_API_TOKEN`). The
[`docker-compose.yml`](docker-compose.yml) in this repository has the
lines for the `bobcine` service; the updater itself is commented out because
it gets access to Docker — switch it on deliberately. To enable it (or with
an older file), on a Synology:

1. **Create the token** — one line in a `.env` file next to
   `docker-compose.yml`. Without SSH: *Control Panel › Task Scheduler ›
   Create › Scheduled Task › User-defined script*, user **root**, with this
   script, then select the task and *Run* it once (delete it afterwards):

   ```sh
   grep -qs BOBCINE_AKTUALISIERER_TOKEN /volume1/docker/bobcine/.env || \
     echo "BOBCINE_AKTUALISIERER_TOKEN=$(openssl rand -hex 32)" >> /volume1/docker/bobcine/.env
   ```

   Any random 64-character string of letters and digits works too. If you
   prefer no `.env`, put the token directly in both places below instead of
   `${BOBCINE_AKTUALISIERER_TOKEN:-}`.
2. **Edit the YAML:** *Container Manager › Project › bobcine*, *Stop*, then
   edit the *YAML configuration*. Add to the `bobcine` service (`labels` at
   the same level as `restart`, the two lines under `environment`):

   ```yaml
       labels:
         - com.centurylinklabs.watchtower.enable=true
       environment:
         # … existing lines, plus:
         - BOBCINE_AKTUALISIERER_URL=http://127.0.0.1:8080
         - BOBCINE_AKTUALISIERER_TOKEN=${BOBCINE_AKTUALISIERER_TOKEN:-}
   ```

   and a second service under `services:`, at the same level as `bobcine:`:

   ```yaml
     bobcine-aktualisierer:
       image: nickfedor/watchtower:1.24.0
       container_name: bobcine-aktualisierer
       restart: unless-stopped
       volumes:
         - /var/run/docker.sock:/var/run/docker.sock
       ports:
         - "127.0.0.1:8080:8080"
       command: ["--http-api-update"]   # only the update endpoint (POST /v1/update)
       environment:
         - TZ=Europe/Zurich
         - WATCHTOWER_HTTP_API_TOKEN=${BOBCINE_AKTUALISIERER_TOKEN:-}
         - WATCHTOWER_LABEL_ENABLE=true
         - WATCHTOWER_CLEANUP=true
         - WATCHTOWER_TIMEOUT=30s
         - WATCHTOWER_NO_STARTUP_MESSAGE=true
   ```
   Bobcine runs in the NAS's network, so it reaches the updater via
   `127.0.0.1:8080`, not by its name. If port 8080 is taken on the NAS, use
   e.g. `127.0.0.1:18080:8080` and `http://127.0.0.1:18080`.
3. **Save, then *Action › Build*.** The button appears in *Admin › Updates*
   as soon as a newer version is available (*Check Now*).

The updater does nothing on its own: with its HTTP API on, its own
schedule is off, and Bobcine's night window decides — only Bobcine knows
whether someone is watching. Its version is pinned; bump it now and then.
Your Synology may report that container "bobcine" stopped unexpectedly
during an update — that's the updater and harmless. If something goes
wrong, the page says why (token rejected, updater not reachable, no newer
image yet); details are in the log of container `bobcine-aktualisierer`.

### Verifying images (signature)

Every image is signed with [cosign](https://docs.sigstore.dev/), keyless:
GitHub attests that exactly the `abbilder.yml` workflow in this repository
built it, and the signature is recorded in Sigstore's public transparency
log. This covers `bobcine` and `bobcine-relay` (up to v0.1.66 also the old
names `bobine`, `lumen-media`, `bobine-relay` and `lumen-media-relay`);
images from before signing was introduced are unsigned.

The updater (Watchtower) **cannot** verify signatures; it pulls whatever
the tag points to (as of December 2026, including the maintained fork by
nickfedor). To be sure, verify yourself with cosign 3:

```sh
cosign verify ghcr.io/ada462790-beep/bobcine:latest \
  --certificate-identity-regexp '^https://github\.com/ada462790-beep/[^/]+/\.github/workflows/abbilder\.yml@refs/(tags/v[0-9.]+|heads/main)$' \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com
```

If cosign reports `The following checks were performed …` and exits
without an error, the image is genuine. Use `bobcine-relay` instead of `bobcine` for the relay. To
run only verified images, leave the updater off, verify as above and pin
the digest (`image: ghcr.io/ada462790-beep/bobcine@sha256:…`; `cosign
verify` prints it as `docker-manifest-digest`).

## Contributing

Bug reports and feature requests go to the
[issues](https://github.com/ada462790-beep/Bobcine/issues) of the
public release repository. Please report security vulnerabilities
privately, see [SECURITY.md](SECURITY.md). Bobcine is proprietary: code
contributions are only accepted under a prior written agreement; pull
requests without one are closed. See [CONTRIBUTING.md](CONTRIBUTING.md);
the [Code of Conduct](CODE_OF_CONDUCT.md) applies.

## License

**Proprietary.** © 2026 Die Bobcine-Autoren (the Bobcine authors). All rights
reserved. See [LICENSE](LICENSE) (German, authoritative, with an English
translation). You may install the published programs and use them for
yourself and your household; copying, modifying, reverse engineering (unless
the law permits it), circumventing license or payment checks, redistribution,
renting, operating it as a service for others and reusing the code in other
projects are not permitted. Third-party components keep their own licenses;
for the LGPL library libmpv in the Windows app, the license expressly allows
replacing it and debugging (section 5.2).

**Earlier versions.** Bobcine up to and including **v0.1.43** was released
under the GNU Affero General Public License v3.0 (AGPL-3.0-only), with
additional permissions under section 7. Anyone who received one of those
versions keeps the AGPL rights for exactly that version — that cannot be
revoked. The proprietary license applies from v0.1.44.

`GET /api/v1/hello` now reports the license as `LicenseRef-Bobcine-Proprietary`
and no longer names a source location (formerly `sourceUrl` and
`BOBCINE_SOURCE_URL`, AGPL section 13). **About Bobcine** links to the
license and the third-party list.

The LICENSE is a draft: have it reviewed by a lawyer and fill in the place
of jurisdiction before commercial use.

### Licenses and third-party software

Everything not written by the Bobcine authors is listed with version, license
and source in [THIRD_PARTY.md](THIRD_PARTY.md) (German:
[DRITTSOFTWARE.md](DRITTSOFTWARE.md)). In short:

- Built into the binary: only `go-sqlite3` (MIT, bundling public-domain
  SQLite), `go-qrcode` (MIT) and the Go standard library (BSD-3-Clause).
  Their license texts ship with the release archive and the Docker image.
- FFmpeg is only executed, not linked, and keeps its own license (in the
  image: the Alpine package, GPL). The Alpine packages in an image and where
  to get their source are listed inside it under `/usr/share/licenses/bobcine/`;
  the source of all GPL and LGPL components is attached to every release.
- The Windows app loads libmpv (`libmpv-2.dll`) as an **LGPL build** —
  dynamically and replaceable, with the license texts in the `lizenztexte`
  folder and the source attached to every release.
- The Android phone app includes Google's Cast library, the iPhone app the
  Google Cast SDK for iOS (both proprietary, by Google).
- The web app contains no Google code. Only if you turn on “Chromecast in
  the browser” in Chrome (off by default) and press Cast in the player does
  it load Google's Cast program from Google at runtime (see
  [DATENSCHUTZ.md](DATENSCHUTZ.md#chromecast-im-browser), German).
- The updater (Watchtower, Apache-2.0) is **not part of Bobcine**: whoever
  enables it pulls it themselves from its publisher's Docker Hub account.
- Posters and descriptions come from TMDB, using your own key. This product
  uses the TMDB API but is not endorsed or certified by TMDB. Ratings come
  via OMDb (CC BY-NC 4.0), some biographies from Wikipedia (CC BY-SA 4.0).
  The app shows this under **Settings › Data sources and third-party
  software**.
