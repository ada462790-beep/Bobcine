# Third-party software and data sources

*As of 2 December 2026 · [Deutsche Fassung](DRITTSOFTWARE.md)*

From version 0.1.44 on, Bobcine itself is **proprietary** (© 2026 The Bobcine
authors, all rights reserved; see [LICENSE](LICENSE)). Versions up to 0.1.43
were released under the AGPL-3.0-only and remain under that license. This
file lists everything that is **not** written by the Bobcine authors: what is
built into Bobcine, what ships in the Docker images and apps, what you obtain
separately yourself, and which online services Bobcine queries — and, for
each component, whether it is compatible with proprietary distribution and
which obligations follow.

The full license texts of the libraries inside the Bobcine binary are in the
[appendix](#appendix-license-texts) below; the texts of GPL-2.0, GPL-3.0,
LGPL-2.1, LGPL-3.0 and Apache-2.0 are in the folder
[`lizenztexte/`](lizenztexte/), unmodified, and ship with every archive,
every image and every Windows installation.

## Overview: compatible with proprietary distribution?

| Component | License | How combined | Compatible? | Obligations and how Bobcine meets them |
|---|---|---|---|---|
| Go, go-sqlite3, SQLite, go-qrcode (server) | BSD-3-Clause, MIT, public domain | built in (static) | yes | notices in every copy: THIRD_PARTY.md ships in archive and image |
| go-webview2, go-winloader, x/sys (Windows) | MIT, ISC, BSD-3-Clause | built in | yes | notices in the installation folder (THIRD_PARTY.md) |
| **libmpv** (Windows, `libmpv-2.dll`) | **LGPL-3.0-or-later** as a whole (from the next build, see section 9) | dynamic, loaded at run time, replaceable | **yes, only as an LGPL build** | ship license texts (`lizenztexte/`), notice in the About window, offer source (`bobcine-vX-libmpv-quellen.tar.xz`), allow replacing the DLL and reverse engineering for debugging (LICENSE section 5.2) |
| FFmpeg for the conversion helper (Windows, `ffmpeg.exe`, `ffprobe.exe`) | GPL-3.0-or-later (static GPL build with x264, x265 etc.) | separate programs, run by the helper as processes (aggregate) | yes | ship license texts (`lizenztexte/`), offer the source of exactly this build (section 9, point 6; `bobcine-vX-ffmpeg-windows-quellen.tar.teil00` …) |
| FFmpeg, x264, x265, BusyBox, 7-Zip etc. (Docker image) | GPL-2.0/3.0-or-later, GPL-2.0-only, LGPL | separate programs, run as processes (aggregate) | yes | license texts in the image, offer source (`bobcine-vX-gpl-quellen.tar`, written offer below) |
| AndroidX, Compose, Media3, Coil, Kotlin, Tink (Android) | Apache-2.0 | built in | yes | pass on license text and NOTICE files — Android: in the app under Settings › About › “Third-Party Licenses”; iOS: open point 2 |
| desugar_jdk_libs (Android) | GPL-2.0-only WITH Classpath-exception-2.0 | built in | yes (Classpath exception) | notice and license text (`lizenztexte/GPL-2.0.txt`, `lizenztexte/Classpath-exception-2.0.txt`), in the app under “Third-Party Licenses” |
| Google Play services Cast (Android), Google Cast iOS SDK | proprietary (Google) | built in | yes | Google's terms; the SDK's bundled open-source notices |
| GTMSessionFetcher (iOS) | Apache-2.0 | built in | yes | as Apache-2.0 above |
| Inter Display (letterforms in the wordmark only) | OFL-1.1 | converted to paths | yes | no font file distributed |
| TMDB logo | TMDB trademark | image | yes | unmodified, per TMDB's terms |

**Nothing under the GPL or AGPL is linked into Bobcine's own program code**
once the Windows app is built with the new LGPL libmpv (see section 9 and
open point 1). Until then, the most recently published DLL
(`libmpv-20261126`) contains a GPL build of mpv — it must **not** be
distributed with a proprietary `Bobcine.exe`.

Column **"How"**:

- **built in** – part of the Bobcine binary or app that the project distributes
- **in image** – included in the Docker image `ghcr.io/ada462790-beep/bobcine`, but a separate program
- **separate** – not part of Bobcine; you download it yourself from its publisher
- **service** – an online service your server queries (with your own key)
- **build only** – used only to build or test, not shipped

---

## 1. Bobcine server (binaries `bobcine`, `bobcine-relay`)

| Name | Version | License (SPDX) | Source | How | Obligations / met |
|---|---|---|---|---|---|
| Go standard library and runtime | 1.27 (build image `golang:1.27-alpine`) | BSD-3-Clause | <https://go.dev/LICENSE> | built in | Notice in every copy: text in the appendix; this file ships in the image and the release archive |
| github.com/mattn/go-sqlite3 | v1.14.53 | MIT | <https://github.com/mattn/go-sqlite3> | built in (`bobcine` only) | as above; text in `server/vendor/github.com/mattn/go-sqlite3/LICENSE` |
| SQLite (amalgamation, bundled in go-sqlite3) | 3.54.1 | blessing (public domain) | <https://sqlite.org/copyright.html> | built in (`bobcine` only) | none |
| github.com/skip2/go-qrcode | v0.0.0-20200617195104-da1b6568686e | MIT | <https://github.com/skip2/go-qrcode> | built in | as above; text in `server/vendor/github.com/skip2/go-qrcode/LICENSE` |
| musl (C library, via Zig 0.17.1) | 1.2.5 | MIT | <https://musl.libc.org> | built in, statically — only `bobcine` in the Synology package (SPK) | license notice in every copy: text in the appendix below, ships in the SPK under `share/` |

All of these licenses permit proprietary distribution. They only require
their copyright and license notice to accompany every copy — met:
THIRD_PARTY.md (with the texts in the appendix) ships in the release archive
and in the image under `/usr/share/licenses/bobcine/`.

On Linux, `bobcine` links dynamically against the system C library (glibc in
the release archive, musl in the image) – System Libraries in the GPL sense.
On Windows, MinGW-w64 runtime parts are added (GCC Runtime Library Exception
or MIT/ZPL), which permit this.

Exception: in the **Synology package** (`bobcine-vX-synology-*.spk`),
`bobcine` is linked statically against musl (MIT, notice above) so it does
not depend on DSM's glibc — deliberately not against glibc, whose LGPL would
require that Bobcine can be relinked when linked statically. Zig's runtime
parts (compiler-rt) are Apache-2.0 with the LLVM exception and need no notice
for compiled programs. **FFmpeg is not in the SPK:** the package depends on
SynoCommunity's “FFmpeg 8” package (`ffmpeg8`), which the user installs from
their package source and which SynoCommunity distributes with its source;
Bobcine only runs it as a separate program.

## 2. Docker image `bobcine` (formerly `bobine`, before that `lumen-media`)

The image is based on **Alpine Linux 3.25** (`alpine:3.25`). Apart from the
Bobcine binary and `docker-start.sh`, everything comes from Alpine packages.
Bobcine runs FFmpeg (and 7-Zip) as **separate programs** and does not link
them; they stay under their own licenses (an "aggregate" in the GPL sense,
not a combined work). This also holds with a proprietary Bobcine binary:
distribution is permitted as long as license texts and the source offer for
the GPL programs come along. **The image contains a GPL build of FFmpeg**
(Alpine builds with `--enable-gpl --enable-version3`, i.e.
GPL-3.0-or-later) together with x264 and x265 — fine for a separate program
that is only executed.

Versions in Alpine 3.25 (x86_64, as of 2026-12-11; the exact list for each
image is inside it at `/usr/share/licenses/bobcine/alpine-pakete.txt`):

| Package | Version | License per Alpine | How |
|---|---|---|---|
| ffmpeg, ffmpeg-libav* | 9.1-r0 | GPL-2.0-or-later AND LGPL-2.1-or-later; built with `--enable-gpl --enable-version3` (so as a whole **GPL-3.0-or-later**), without `--enable-nonfree` | in image |
| x264-libs | 0.164.3108-r1 | GPL-2.0-or-later | in image (pulled in by ffmpeg) |
| x265-libs | 4.2-r0 | GPL-2.0-or-later | in image (pulled in by ffmpeg) |
| other ffmpeg codec libraries (dav1d, aom, opus, vorbis, vpx, lame, libass …) | per Alpine | BSD, LGPL, MIT and others | in image |
| libssl3 / libcrypto3 (OpenSSL) | 3.5.x | Apache-2.0 | in image |
| 7zip (7-Zip, program `7zz`) | 26.06-r0 | LGPL-2.0-only per Alpine (7-Zip itself: LGPL-2.1-or-later, some parts BSD-3-Clause); Alpine builds it without the RAR code (`DISABLE_RAR=1`), so the unRAR restriction does not apply | in image; Bobcine runs it as a separate program (unpacking ISO images for “Convert to MKV”), source via `tools/gpl_quellen.sh` |
| busybox | 1.38.0-r9 | GPL-2.0-only | in image (base) |
| musl | 1.2.6-r7 | MIT | in image (base) |
| alpine-baselayout, apk-tools | 3.8.0-r0, 3.0.11-r0 | GPL-2.0-only | in image (base) |
| zlib | 1.4-r0 | Zlib | in image |
| tzdata | 2026f-r0 | Public-Domain | in image |
| ca-certificates | 20261020-r0 | MPL-2.0 AND MIT | in image |
| su-exec | 0.3-r0 | MIT | in image |
| libva | 2.24.1-r0 | MIT | in image |
| mesa-va-gallium | 26.3.1-r0 | MIT AND SGI-B-2.0 AND BSL-1.0 | in image |
| intel-media-driver (x86_64 only) | 26.2.4-r0 | BSD-3-Clause AND MIT | in image |
| libva-intel-driver (x86_64 only) | 2.4.1-r2 | MIT | in image |
| onevpl-intel-gpu, libvpl (x86_64 only) | 26.2.4-r0, 2.17.0-r0 | MIT | in image |

Note: should the `onevpl-intel-gpu` package ever be missing (older Alpine
releases did not have it), the Dockerfile falls back to `intel-media-driver` alone.

**GPL obligations and how Bobcine meets them.** Whoever distributes an image
containing GPL programs must include the license text and make the
corresponding source available. The GPL and LGPL texts are in the image under
`/usr/share/licenses/bobcine/lizenztexte/`. Every release has
`bobcine-vX-gpl-quellen.tar` attached, with Alpine's recipes and the verified
source archives of all GPL and LGPL packages in the image (`quellen.yml`) —
with the secret `RELEASE_REPO_TOKEN` also in the public release repository,
so the offer stays reachable when the code repository is private. The image
also points to:

- the exact Alpine release and every package version in
  `/usr/share/licenses/bobcine/alpine-pakete.txt` (generated at build time),
- the build recipes and patches: Alpine *aports*, branch `3.25-stable`,
  <https://gitlab.alpinelinux.org/alpine/aports/-/tree/3.25-stable>
  (mirror: <https://github.com/alpinelinux/aports/tree/3.25-stable>),
- the unmodified source archives: <https://distfiles.alpinelinux.org/distfiles/v3.25/>
  (e.g. `ffmpeg-9.1.tar.xz`, `x265_4.2.tar.gz`, `busybox-1.38.0.tar.bz2`).

**Written offer (GPL-2.0 section 3 b, GPL-3.0 section 6 b, LGPL).** For at
least three years after the last distribution of a version, the Bobcine
authors will give anyone who asks the complete corresponding source of the
GPL and LGPL components of that version (Docker image and `libmpv-2.dll`) on
a customary medium or for download, for no more than the cost of
distribution. Requests via an issue in the public release repository
<https://github.com/ada462790-beep/bobcine-releases/issues>.

**Relay image `bobcine-relay`** (formerly `bobine-relay`, before that `lumen-media-relay`): `scratch`, no Alpine packages; contains
only `bobcine-relay` (own code, proprietary, with the Go standard library
under BSD-3-Clause), `LICENSE` and `THIRD_PARTY.md`.

## 3. Web UI (`server/cmd/bobcine/web`)

No third-party scripts, stylesheets, fonts or images.

- Every file carries the Bobcine header (proprietary,
  `LicenseRef-Bobcine-Proprietary`).
- Icons are Bobcine's own simple SVG paths in the code (`I = {…}` in
  `app.js`); the Bobcine logo is generated by `tools/symbol_bauen.py`.
- Font: only a reference to system fonts (`-apple-system`, `"SF Pro Text"`,
  `Inter`, `system-ui`). **No** font file is shipped; on Apple devices the
  browser uses the installed system font. No SF Symbols artwork, no copied
  Apple images.
- 🍅 is a system-font emoji. "IMDb" and "Rotten Tomatoes" are only named as
  the source (descriptive use, no logos).
- The **TMDB logo** (`web/tmdb.svg`) is TMDB\'s official logo, unmodified, as
  TMDB\'s API terms require in the "About" section. It is a TMDB trademark and
  not covered by Bobcine\'s license.

## 4. Android apps (`android/`)

| Name | Version | License (SPDX) | Source | How |
|---|---|---|---|---|
| AndroidX Core, Lifecycle, Activity, WorkManager, Security-Crypto, MediaRouter | 1.15.0 / 2.8.7 / 1.9.3 / 2.12.0 / 1.1.0 / 1.9.0 | Apache-2.0 | <https://android.googlesource.com/platform/frameworks/support> | built in |
| Jetpack Compose (UI, Material 3, Material Icons Extended) | BOM 2026.12.00 | Apache-2.0 | as above | built in |
| AndroidX TV (tv-foundation, tv-material) | 1.0.0 / 1.1.0 | Apache-2.0 | as above | built in (TV app) |
| AndroidX Media3 (ExoPlayer, HLS, UI, Session) | 1.5.1 | Apache-2.0 | <https://github.com/androidx/media> | built in |
| Coil (with OkHttp, Okio) | 2.7.0 | Apache-2.0 | <https://github.com/coil-kt/coil> | built in |
| Kotlin standard library, kotlinx-coroutines | 2.5.0 | Apache-2.0 | <https://github.com/JetBrains/kotlin> | built in |
| Google Tink (via security-crypto) | – | Apache-2.0 | <https://github.com/tink-crypto> | built in |
| desugar_jdk_libs | 2.1.5 | GPL-2.0-only WITH Classpath-exception-2.0 | <https://github.com/google/desugar_jdk_libs> | built in |
| **Google Play services Cast Framework** (with play-services-base, -basement, -cast, -tasks, datatransport) | 23.0.0 | **proprietary** (Android Software Development Kit License) | <https://developers.google.com/cast> | built in (**phone app only**) |
| JUnit | 4.13.2 | EPL-1.0 | <https://junit.org/junit4/> | build only |
| Android Gradle Plugin, Gradle, Kotlin compiler | 9.5.3 / 9.6.1 / 2.5.0 | Apache-2.0 | – | build only |

All components permit a proprietary app. Apache-2.0 requires a copy of the
license and the libraries' NOTICE files to be passed on with the app. Both
apps therefore show them themselves under Settings › About › “Third-Party
Licenses”: the Gradle task in `android/drittsoftware.gradle.kts` collects,
at build time, name, version, license (from the POM) and the
NOTICE/LICENSE/third_party_licenses files from each JAR and AAR of every
variant's runtime dependencies and stores them, with the texts from
`lizenztexte/`, as an asset. `desugar_jdk_libs` is under the GPL with the Classpath exception, which
expressly permits combining it with code under any license. The **Cast
SDK** is proprietary; under the AGPL it needed an additional permission
(LICENSE-EXCEPTIONS up to v0.1.43), with a proprietary app there is no
conflict any more. The TV app contains no Cast and no Google Play library.

## 5. Apple apps (`apple/`)

- `BobcineKit` is Bobcine's own package.
- **Google Cast iOS SDK** (only in the iPhone/iPad build, not on the Mac or
  Apple TV), see the table below. It starts only when Chromecast is turned on
  under Settings › Playback (default: off).

| Name | Version | License (SPDX) | Source | How |
|---|---|---|---|---|
| **Google Cast iOS SDK** (`GoogleCast.xcframework`, product `GoogleCastDynamic`) | 4.8.6 | **proprietary** (Google APIs Terms of Service and Google Cast SDK Additional Developer Terms of Service) | <https://developers.google.com/cast/docs/ios_sender>, binary from dl.google.com | built in (**iPhone/iPad only**); its own open-source notices (`OpenSourceLicenses` in the archive) ship in the app as `apple/Lizenzen/GoogleCast-OpenSource.txt` (generated by `tools/apple_cast_lizenzen.py`) |
| google-cast-ios-sdk (Swift package manifest only) | 4.8.6 | Apache-2.0 | <https://github.com/googlecast/google-cast-ios-sdk> | build only |
| GTMSessionFetcher (dependency of the Cast SDK) | 3.x | Apache-2.0 | <https://github.com/google/gtm-session-fetcher> | built in (iPhone/iPad only) |

The proprietary Cast SDK and a proprietary app are compatible; the former
open point (the AGPL exception did not cover the iOS SDK) is resolved. The
license text of GTMSessionFetcher (Apache-2.0, no NOTICE) and the Cast SDK's
open-source notices are bundled with the app and shown under Settings ›
About › Third-party licenses (iPhone, iPad, Mac, Apple TV; list:
`apple/Lizenzen/drittsoftware.json`). The Mac and Apple TV apps include no
third-party package; the screen says so.

- Uses only Apple system frameworks (SwiftUI, AVKit, AVFoundation,
  UIKit/AppKit, CryptoKit, Security, ImageIO, PhotosUI, Observation) – part
  of the operating system, not shipped.
- SF Symbols are only requested from the system via `Image(systemName:)`,
  not copied; Apple permits this in apps for Apple platforms.
- App icons are generated by `tools/symbol_bauen.py` (own artwork).
- XcodeGen and XCTest: build only.

## 6. Optional companion: updater (Watchtower)

| Name | Version | License | Source | How |
|---|---|---|---|---|
| Watchtower (maintained fork) | `nickfedor/watchtower:1.24.0` | Apache-2.0 | <https://github.com/nicholas-fedor/watchtower> | **separate** |

**Not part of Bobcine.** Bobcine neither ships nor builds Watchtower. The lines
in `docker-compose.yml` are commented out; whoever enables them pulls the
image themselves from the publisher's Docker Hub account
(`nickfedor/watchtower`). Its own license (Apache-2.0) and notices apply.
Watchtower derives from `containrrr/watchtower` (also Apache-2.0); the label
`com.centurylinklabs.watchtower.enable` is just a name Watchtower expects.

## 7. Online services

Bobcine only queries these services when an admin enters **their own key**
(for Wikipedia: when TMDB has no biography). The terms of each service apply;
whoever creates the key accepts them.

| Service | What Bobcine fetches | Terms | Notice in Bobcine |
|---|---|---|---|
| **TMDB** (The Movie Database) | posters, descriptions, cast, episodes | <https://www.themoviedb.org/api-terms-of-use>; free for non-commercial use only; attribution required in the "About" section | Settings › "Data sources and third-party software" and Admin › Posters and descriptions: "This product uses the TMDB API but is not endorsed or certified by TMDB." (verbatim in English, translated in German UIs) |
| **OMDb** | IMDb and Rotten Tomatoes ratings | content under CC BY-NC 4.0, <https://www.omdbapi.com/legal.htm> | Settings › "Data sources and third-party software" |
| **Wikipedia** | short biographies | text under CC BY-SA 4.0, <https://foundation.wikimedia.org/wiki/Policy:Terms_of_Use> | Person page: "Source: Wikipedia" with a link to the article; license named in Settings |
| **OpenSubtitles** | subtitles | terms at <https://www.opensubtitles.com>, API: <https://opensubtitles.tawk.help/article/about-the-api> | Settings › "Data sources and third-party software" |
| **GitHub** (api.github.com) | checking for new versions in the public release repository `ada462790-beep/bobcine-releases` (configurable with `BOBCINE_UPDATE_REPO`) | GitHub Terms of Service | – |
| **TMDB account** of a profile | syncing that profile's ratings (send and fetch), only if the profile connects itself; via `api.themoviedb.org`, sign-in on `www.themoviedb.org` | as above | Me › Ratings, with a note on public averages and the watchlist there |
| **Trakt** | syncing a profile's ratings via `api.trakt.tv`, only with the owner's own Trakt app (`BOBCINE_TRAKT_CLIENT_ID`/`BOBCINE_TRAKT_CLIENT_SECRET` or Admin › Metadata) and only if the profile connects itself | <https://trakt.tv/terms>, API: <https://trakt.docs.apiary.io> | Me › Ratings |
| TheTVDB, IMDb | links to their pages only, no data (IMDb: ratings only as an uploaded export, no requests to IMDb) | – | – |
| Google Cast (Default Media Receiver) | playback on Chromecast (Android, iPhone/iPad, Chrome) | Google's terms, see [DATENSCHUTZ.md](DATENSCHUTZ.md#chromecast) | – |

## 8. Tools and CI

GitHub Actions (used, not shipped): `actions/checkout`, `actions/setup-go`,
`actions/setup-java`, `actions/upload-artifact`, `actions/download-artifact`
(MIT), `docker/setup-qemu-action`, `docker/setup-buildx-action`,
`docker/login-action`, `docker/build-push-action` (Apache-2.0),
`gradle/actions/setup-gradle` (MIT), `softprops/action-gh-release` (MIT).
The Windows app is packaged with NSIS (on GitHub's Windows runner, via
Chocolatey if needed).
The scripts in `tools/` are Bobcine's own; `tools/symbol_bauen.py` and
`tools/logo/logo_bauen.py` use Pillow (MIT-CMU), fontTools (MIT) and
rsvg-convert (LGPL), none of which is shipped. The wordmark (reel +
"Bobcine", `docs/bobcine-wortmarke*.svg` and the image in the PDF guide)
contains letterforms from **Inter Display** (© The Inter Project Authors,
SIL Open Font License 1.1, converted to outlines, which the OFL expressly
permits). No font file is shipped.

## 9. Windows app (`desktop/windows/`)

| Name | Version | License (SPDX) | Source | How | Obligations / met |
|---|---|---|---|---|---|
| Go standard library and runtime | 1.27 | BSD-3-Clause | <https://go.dev/LICENSE> | built in (`Bobcine.exe`) | text in the appendix; THIRD_PARTY.md is installed next to the program |
| github.com/wailsapp/go-webview2 (packages `edge`, `webviewloader`) | v1.0.23 | MIT (`webviewloader`: ISC) | <https://github.com/wailsapp/go-webview2> | built in | texts in the appendix |
| github.com/jchv/go-winloader | v0.0.0-20210711035445-715c2860da7e | ISC | <https://github.com/jchv/go-winloader> | built in | text in the appendix |
| golang.org/x/sys | v0.51.0 | BSD-3-Clause | <https://go.googlesource.com/sys> | built in | same text as Go (appendix) |
| github.com/tc-hib/winres (with nfnt/resize, golang.org/x/image) | v0.3.1 | 0BSD-style (ISC without notice requirement); ISC; BSD-3-Clause | <https://github.com/tc-hib/winres> | build only | creates icon, manifest and version info of the `.exe` (`werkzeuge/ressourcen`) |
| NSIS (installer framework) | 3.x | zlib/libpng (some parts bzip2, CPL) | <https://nsis.sourceforge.io/License> | in the installer (the small stub that runs it) | zlib requires no notice in binaries; listed for completeness |
| FFmpeg for the conversion helper (`ffmpeg.exe`, `ffprobe.exe`: FFmpeg with x264, x265 and further libraries, statically built, with the NVENC, QSV and AMF hardware encoders) | pinned in [`desktop/windows/helfer/ffmpeg.txt`](desktop/windows/helfer/ffmpeg.txt) (archive and SHA-256) | **GPL-3.0-or-later** as a whole (FFmpeg with `--enable-gpl --enable-version3`; x264, x265 GPL-2.0-or-later; other libraries LGPL, BSD, MIT etc.) | <https://ffmpeg.org/> and the source address in `ffmpeg.txt` | in the installer next to `Bobcine.exe`, unmodified; **separate programs** that `bobcine-helfer.exe` starts as processes — neither `Bobcine.exe` nor the helper load them into their own process (aggregate, like FFmpeg in the Docker image) | license texts (GPL-2.0, GPL-3.0, LGPL) are in the `lizenztexte` folder; offer the source of exactly this build — `bobcine-vX-ffmpeg-windows-quellen.tar.teil00` … on every release (point 6); downloaded with checksum at build time ([`helfer/laden.sh`](desktop/windows/helfer/laden.sh)), not in the repository |
| Conversion helper (`bobcine-helfer.exe`) | same as Bobcine | proprietary (Bobcine) | `server/cmd/bobcine-helfer` | in the installer next to `Bobcine.exe`; the app starts it as a child process | not third-party software — libraries as for the server (section 1) |
| Microsoft Edge WebView2 Runtime | Evergreen | Microsoft license (proprietary) | <https://developer.microsoft.com/microsoft-edge/webview2/> | **separate** – part of Windows or downloaded from Microsoft | Bobcine neither ships nor links it; it is a system component |
| WebView2 bootstrapper (`MicrosoftEdgeWebview2Setup.exe`) | current at build time | Microsoft, redistribution permitted (WebView2 distribution) | <https://developer.microsoft.com/microsoft-edge/webview2/#download> | inside the installer, unmodified; only runs if WebView2 is missing | downloaded from Microsoft at build time and checked for Microsoft's signature; not in the repository |
| libmpv (`libmpv-2.dll`: mpv with FFmpeg, libplacebo, libass, HarfBuzz, FreeType, FriBidi, dav1d, Little CMS, shaderc with glslang and SPIRV-Tools, SPIRV-Cross, zlib; all statically linked into one DLL) | built by Bobcine from fixed versions: [`desktop/windows/mpv/bau/pakete.txt`](desktop/windows/mpv/bau/pakete.txt) (tag and commit per package, e.g. mpv v0.42.0, FFmpeg n9.0.2, libplacebo v7.387.0); which DLL goes into the installer: [`desktop/windows/mpv/libmpv.txt`](desktop/windows/mpv/libmpv.txt) (pre-release `libmpv-YYYYMMDD`, SHA-256) | **LGPL-3.0-or-later** as a whole, from the next build (mpv with `-Dgpl=false` LGPL-2.1-or-later; FFmpeg LGPL-2.1-or-later, without `--enable-gpl` and without `--enable-nonfree`; libplacebo and FriBidi LGPL-2.1-or-later; libass ISC; HarfBuzz and Little CMS MIT; FreeType under the FreeType License (FTL); dav1d BSD-2-Clause; glslang BSD-3-Clause and others (the Bison parser with the Bison exception); shaderc, SPIRV-Tools, SPIRV-Cross Apache-2.0; SPIRV-Headers MIT-style; zlib zlib license; plus the MinGW-w64 runtime: libgcc and libstdc++ GPL-3.0 with the GCC Runtime Library Exception, winpthreads MIT). The DLL pinned so far, `libmpv-20261126`, is still built with `-Dgpl=true` (GPL-3.0-or-later) | <https://github.com/mpv-player/mpv> and the sources in `pakete.txt` | in the installer next to `Bobcine.exe`, unmodified; `Bobcine.exe` loads it into its own process at run time (own player, `mpv_windows.go`); it can be replaced (also via `BOBCINE_LIBMPV`) | see below; built in [`libmpv.yml`](.github/workflows/libmpv.yml), downloaded with checksum when the app is built, not in the repository |

The built-in licenses (MIT, ISC, BSD-3-Clause) permit a proprietary
`Bobcine.exe`. The WebView2 Runtime is an operating system component that
Bobcine calls at run time. `go-webview2` also contains a copy of Microsoft's
`WebView2Loader.dll`; it is only embedded with the build tag
`native_webview2loader`, which Bobcine doesn't set — `Bobcine.exe` doesn't
contain it (the loader is reimplemented in Go).

**libmpv and the proprietary `Bobcine.exe`.** `Bobcine.exe` loads
`libmpv-2.dll` into its own process and calls its functions — unlike FFmpeg
in the Docker image, this is a *combined work*. A proprietary program may
not do that with a GPL library. With an **LGPL** library it may (LGPL-3.0
section 4, LGPL-2.1 section 6), provided that

1. the library is a separate, replaceable DLL loaded at run time (it is:
   `LoadLibraryEx` on `libmpv-2.dll` next to the `.exe`, no checksum at run
   time, path changeable via `BOBCINE_LIBMPV`);
2. every copy states prominently that libmpv is used and covered by the
   LGPL, with the GPL and LGPL texts included (the app's About window,
   `lizenztexte/` in the installation folder, this file);
3. the library's source is offered (see below);
4. the app's license does not prohibit replacing the library or reverse
   engineering for debugging such modifications (LICENSE section 5.2).

That is why Bobcine builds libmpv as an **LGPL build**: mpv with
`-Dgpl=false` (this only drops the legacy Direct3D 9 output `vo_direct3d`;
Bobcine uses gpu-next/gpu via Direct3D 11), FFmpeg without `--enable-gpl` and
without `--enable-nonfree`, with `--disable-autodetect` — only what
[`bauen.sh`](desktop/windows/mpv/bau/bauen.sh) lists goes in, so no GPL-only
libraries such as x264, x265, libvidstab or librubberband. libass (ISC),
HarfBuzz (MIT), FreeType (FTL) and FriBidi (LGPL) are compatible. `bauen.sh`
stops if FFmpeg (`CONFIG_GPL`, `CONFIG_NONFREE`) or mpv (`HAVE_GPL`) were
configured as GPL after all, and both `bauen.sh` and `laden.sh` read the
license FFmpeg and mpv record in the DLL; a release build stops on a GPL
DLL. Because shaderc, SPIRV-Tools and SPIRV-Cross are Apache-2.0, which is
incompatible with LGPL-2.1 but compatible with LGPL-3.0, the DLL as a whole
is LGPL-3.0-or-later (all LGPL parts allow "or later").

FreeType requires an acknowledgement in the documentation under the FTL:
*Portions of this software are copyright © 2026 The FreeType Project
(www.freetype.org). All rights reserved.*

**Still to do (open point 1):** the new LGPL DLL has not been built and
published yet. Until then `libmpv.txt` points to `libmpv-20261126` (GPL
build). Before the first proprietary release of the Windows app,
`libmpv.yml` must build and publish the LGPL build and `libmpv.txt` must
point to the new tag.

**Source of libmpv.** Whoever distributes `libmpv-2.dll` must offer the
corresponding source (LGPL-3.0 section 4 d, GPL-3.0 section 6). That is why Bobcine builds the DLL
itself (workflow [`libmpv.yml`](.github/workflows/libmpv.yml)): every
package is fixed in [`pakete.txt`](desktop/windows/mpv/bau/pakete.txt) by
tag *and* commit, the build stops if a tag points elsewhere, and the tools
(MinGW-w64 GCC, binutils, Meson …) come from a fixed Debian state (image
pinned by digest, `snapshot.debian.org`). The same run packs exactly the
source trees it builds, the build script and a list of all commits and tool
versions into `libmpv-quellen.tar.xz` (about 55 MB), and checks after the
build that the sources are unchanged. DLL and archive are attached together
to a pre-release `libmpv-YYYYMMDD`; both checksums are in
[`libmpv.txt`](desktop/windows/mpv/libmpv.txt).
[`tools/mpv_quellen.sh`](tools/mpv_quellen.sh) fetches exactly this archive
for every Bobcine release and verifies its checksum, and `quellen.yml`
attaches it as `bobcine-vX-libmpv-quellen.tar.xz` — with
`RELEASE_REPO_TOKEN` also in the public release repository (the
`libmpv-YYYYMMDD` pre-releases live in the code repository and are no longer
public once it becomes private).

The installer puts `libmpv-2.dll`, `LICENSE.txt` (the license it shows as
its license page first), `THIRD_PARTY.md`, `DRITTSOFTWARE.md` and the folder
`lizenztexte` next to `Bobcine.exe` — and, once the conversion helper ships,
`bobcine-helfer.exe`, `ffmpeg.exe` and `ffprobe.exe`.

**FFmpeg in the conversion helper.** Unlike libmpv, no Bobcine program loads
FFmpeg into its own process: `bobcine-helfer.exe` starts `ffmpeg.exe` and
`ffprobe.exe` as separate programs and talks to them only through
command-line arguments, files and output — like the server in the Docker
image. That is why a GPL build is fine here (with x264/x265 and the hardware
encoders) without the GPL extending to Bobcine. The GPL obligations remain:
license texts in every installation (`lizenztexte/`) and the offer of the
complete source of exactly this build (open point 6).

---

## Open points (for the Bobcine authors to decide)

1. **Build and pin the LGPL libmpv (required before the next Windows
   release).** Run `libmpv.yml` on `main` with "veroeffentlichen" (it builds
   the LGPL build from `bauen.sh`), then set
   `desktop/windows/mpv/libmpv.txt` to the new tag `libmpv-YYYYMMDD` and its
   checksums. The previous DLL `libmpv-20261126` is a GPL build and must not
   be distributed with a proprietary `Bobcine.exe`.
2. **Apache notices in the mobile apps.** Done: Android and Apple show the
   license texts and NOTICE files in the app (Settings › About › “Third-Party
   Licenses”; Android generated from the Gradle dependencies,
   `android/drittsoftware.gradle.kts`; Apple with the texts in the bundle).
3. **Legal review of the LICENSE (EULA)** before commercial use; fill in the
   place of jurisdiction.
4. **Resolved by the switch:** the former AGPL exceptions for the Cast SDK
   (Android) and for app stores (LICENSE-EXCEPTIONS, granted 2026-11-12)
   continue to apply to the AGPL versions up to v0.1.43; the proprietary
   versions don't need them. The iOS Cast SDK (former open point 6) is no
   longer a conflict.
5. **Done:** source of the GPL packages in the image (`quellen.yml`), TMDB
   logo, self-built libmpv with source archive.
6. **Done: FFmpeg for the conversion helper is pinned.** A monthly build
   from BtbN/FFmpeg-Builds (`autobuild-2026-11-30-12-45`, FFmpeg n8.1.3 (NVENC API 13.0, driver 570 or newer — also works on GTX 10 series cards),
   win64, GPL, static, with x264, x265, NVENC, QSV and AMF, no "nonfree").
   Archive and SHA-256 in `desktop/windows/helfer/ffmpeg.txt`. The complete
   source of exactly this build (the FFmpeg commit, the FFmpeg-Builds build
   scripts at the tag and every bundled library at its commit) is collected
   once by `ffmpeg-windows.yml` (`tools/ffmpeg_windows_sammeln.sh`) and
   published, together with a mirror of the archive, as the pre-release
   `ffmpeg-windows-<date>`; `quellen.yml` attaches it to every release as
   `bobcine-vX-ffmpeg-windows-quellen.tar.teil00` … (`tools/ffmpeg_quellen.sh`, with
   checksum).

## Appendix: license texts

### Go (BSD-3-Clause)

```
Copyright 2009 The Go Authors.

Redistribution and use in source and binary forms, with or without
modification, are permitted provided that the following conditions are
met:

   * Redistributions of source code must retain the above copyright
notice, this list of conditions and the following disclaimer.
   * Redistributions in binary form must reproduce the above
copyright notice, this list of conditions and the following disclaimer
in the documentation and/or other materials provided with the
distribution.
   * Neither the name of Google LLC nor the names of its
contributors may be used to endorse or promote products derived from
this software without specific prior written permission.

THIS SOFTWARE IS PROVIDED BY THE COPYRIGHT HOLDERS AND CONTRIBUTORS
"AS IS" AND ANY EXPRESS OR IMPLIED WARRANTIES, INCLUDING, BUT NOT
LIMITED TO, THE IMPLIED WARRANTIES OF MERCHANTABILITY AND FITNESS FOR
A PARTICULAR PURPOSE ARE DISCLAIMED. IN NO EVENT SHALL THE COPYRIGHT
OWNER OR CONTRIBUTORS BE LIABLE FOR ANY DIRECT, INDIRECT, INCIDENTAL,
SPECIAL, EXEMPLARY, OR CONSEQUENTIAL DAMAGES (INCLUDING, BUT NOT
LIMITED TO, PROCUREMENT OF SUBSTITUTE GOODS OR SERVICES; LOSS OF USE,
DATA, OR PROFITS; OR BUSINESS INTERRUPTION) HOWEVER CAUSED AND ON ANY
THEORY OF LIABILITY, WHETHER IN CONTRACT, STRICT LIABILITY, OR TORT
(INCLUDING NEGLIGENCE OR OTHERWISE) ARISING IN ANY WAY OUT OF THE USE
OF THIS SOFTWARE, EVEN IF ADVISED OF THE POSSIBILITY OF SUCH DAMAGE.
```

### github.com/mattn/go-sqlite3 (MIT)

```
The MIT License (MIT)

Copyright (c) 2014 Yasuhiro Matsumoto

Permission is hereby granted, free of charge, to any person obtaining a copy
of this software and associated documentation files (the "Software"), to deal
in the Software without restriction, including without limitation the rights
to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
copies of the Software, and to permit persons to whom the Software is
furnished to do so, subject to the following conditions:

The above copyright notice and this permission notice shall be included in all
copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE
SOFTWARE.
```

### github.com/skip2/go-qrcode (MIT)

```
Copyright (c) 2014 Tom Harwood

Permission is hereby granted, free of charge, to any person obtaining a copy
of this software and associated documentation files (the "Software"), to deal
in the Software without restriction, including without limitation the rights
to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
copies of the Software, and to permit persons to whom the Software is
furnished to do so, subject to the following conditions:

The above copyright notice and this permission notice shall be included in
all copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN
THE SOFTWARE.
```

### musl (MIT)

Only in the Synology package (statically linked into `bobcine`).

```
Copyright © 2005-2020 Rich Felker, et al.

Permission is hereby granted, free of charge, to any person obtaining
a copy of this software and associated documentation files (the
"Software"), to deal in the Software without restriction, including
without limitation the rights to use, copy, modify, merge, publish,
distribute, sublicense, and/or sell copies of the Software, and to
permit persons to whom the Software is furnished to do so, subject to
the following conditions:

The above copyright notice and this permission notice shall be
included in all copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND,
EXPRESS OR IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF
MERCHANTABILITY, FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT.
IN NO EVENT SHALL THE AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY
CLAIM, DAMAGES OR OTHER LIABILITY, WHETHER IN AN ACTION OF CONTRACT,
TORT OR OTHERWISE, ARISING FROM, OUT OF OR IN CONNECTION WITH THE
SOFTWARE OR THE USE OR OTHER DEALINGS IN THE SOFTWARE.
```

### SQLite

SQLite is in the public domain: "The author disclaims copyright to this source code. In place of a legal notice, here is a blessing: May you do good and not evil. May you find forgiveness for yourself and forgive others. May you share freely, never taking more than you give." (<https://sqlite.org/copyright.html>)

### github.com/wailsapp/go-webview2 (MIT)

```
MIT License

Copyright (c) 2020 John Chadwick
Some portions Copyright (c) 2017 Serge Zaitsev

Permission is hereby granted, free of charge, to any person obtaining a copy
of this software and associated documentation files (the "Software"), to deal
in the Software without restriction, including without limitation the rights
to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
copies of the Software, and to permit persons to whom the Software is
furnished to do so, subject to the following conditions:

The above copyright notice and this permission notice shall be included in all
copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE
SOFTWARE.
```

### github.com/wailsapp/go-webview2/webviewloader (ISC)

```
ISC License (ISC)

Copyright (c) 2020 John Chadwick
Copyright (c) 2022 Wails Project Developers

Permission to use, copy, modify, and/or distribute this software for any
purpose with or without fee is hereby granted, provided that the above
copyright notice and this permission notice appear in all copies.

THE SOFTWARE IS PROVIDED "AS IS" AND THE AUTHOR DISCLAIMS ALL WARRANTIES WITH
REGARD TO THIS SOFTWARE INCLUDING ALL IMPLIED WARRANTIES OF MERCHANTABILITY
AND FITNESS. IN NO EVENT SHALL THE AUTHOR BE LIABLE FOR ANY SPECIAL, DIRECT,
INDIRECT, OR CONSEQUENTIAL DAMAGES OR ANY DAMAGES WHATSOEVER RESULTING FROM
LOSS OF USE, DATA OR PROFITS, WHETHER IN AN ACTION OF CONTRACT, NEGLIGENCE OR
OTHER TORTIOUS ACTION, ARISING OUT OF OR IN CONNECTION WITH THE USE OR
PERFORMANCE OF THIS SOFTWARE.
```

### github.com/jchv/go-winloader (ISC)

```
ISC License

Copyright © 2021, John Chadwick <john@jchw.io>

Permission to use, copy, modify, and/or distribute this software for any
purpose with or without fee is hereby granted, provided that the above
copyright notice and this permission notice appear in all copies.

THE SOFTWARE IS PROVIDED "AS IS" AND THE AUTHOR DISCLAIMS ALL WARRANTIES WITH
REGARD TO THIS SOFTWARE INCLUDING ALL IMPLIED WARRANTIES OF MERCHANTABILITY
AND FITNESS. IN NO EVENT SHALL THE AUTHOR BE LIABLE FOR ANY SPECIAL, DIRECT,
INDIRECT, OR CONSEQUENTIAL DAMAGES OR ANY DAMAGES WHATSOEVER RESULTING FROM
LOSS OF USE, DATA OR PROFITS, WHETHER IN AN ACTION OF CONTRACT, NEGLIGENCE OR
OTHER TORTIOUS ACTION, ARISING OUT OF OR IN CONNECTION WITH THE USE OR
PERFORMANCE OF THIS SOFTWARE.
```

golang.org/x/sys is under the same BSD-3-Clause text as Go ("Copyright 2009
The Go Authors"), see above.
