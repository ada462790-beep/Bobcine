# Bobcine — eigener Streaming-Server fürs Heimnetz.
# Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
#
# Proprietär – siehe LICENSE.
# SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary
"""Rauchtest für ein fertiges Bobcine-Abbild (oder einen laufenden Server).

Prüft das, was nach einem Wechsel von Alpine oder FFmpeg kaputtgehen kann:
Testdateien mit dem FFmpeg des Abbilds erzeugen, Mediathek anlegen,
einlesen (ffprobe), abspielen (direkt, umgepackt, umgewandelt, HLS),
Untertitel (eingebettet und daneben) als WebVTT, Standbilder, Download.

  python3 tools/abbild_rauchtest.py --url http://127.0.0.1:8097 \
      --medien /medien --ffmpeg "docker exec -i rauch ffmpeg"

--medien ist der Ordner, wie ihn Server UND ffmpeg sehen (im Abbild
eingehängt). Ohne --ffmpeg wird das ffmpeg auf diesem Rechner genommen.
"""
import argparse, json, os, re, shlex, subprocess, sys, time, urllib.error, urllib.parse, urllib.request

ap = argparse.ArgumentParser()
ap.add_argument("--url", required=True)
ap.add_argument("--medien", required=True)
ap.add_argument("--ffmpeg", default="ffmpeg")
ap.add_argument("--passwort", default="rauchtest-1234")
a = ap.parse_args()
URL = a.url.rstrip("/")
FF = shlex.split(a.ffmpeg)
M = a.medien
fehler = []


def ff(*args):
    cmd = FF + ["-nostdin", "-v", "error", "-y"] + list(args)
    r = subprocess.run(cmd, capture_output=True, text=True, stdin=subprocess.DEVNULL)
    if r.returncode != 0:
        sys.exit("ffmpeg scheitert: %s\n%s" % (" ".join(cmd), r.stderr))


def anfrage(methode, pfad, body=None, tok=None, roh=False, grenze=None, kopf=None):
    daten = json.dumps(body).encode() if body is not None else None
    req = urllib.request.Request(URL + pfad, data=daten, method=methode)
    if daten is not None:
        req.add_header("Content-Type", "application/json")
    if tok:
        req.add_header("Authorization", "Bearer " + tok)
    for k, v in (kopf or {}).items():
        req.add_header(k, v)
    with urllib.request.urlopen(req, timeout=120) as res:
        inhalt = res.read(grenze) if grenze else res.read()
        if roh:
            return res.status, res.headers, inhalt
        return json.loads(inhalt or b"null")


def pruefe(name, bedingung, info=""):
    print(("ok    " if bedingung else "FEHLER") + "  " + name + ("" if bedingung else "  " + str(info)[:400]))
    if not bedingung:
        fehler.append(name)


def holen(name, pfad, tok, grenze=None, versuche=60, kopf=None):
    """GET mit Geduld: 503 heisst „entsteht noch“."""
    letzter = None
    for _ in range(versuche):
        try:
            return anfrage("GET", pfad, tok=tok, roh=True, grenze=grenze, kopf=kopf)
        except urllib.error.HTTPError as e:
            letzter = "%s %s" % (e.code, e.read()[:300])
            if e.code not in (503, 425, 409):
                break
        except Exception as e:  # Zeitüberschreitung, abgebrochene Leitung
            letzter = repr(e)
        time.sleep(1)
    pruefe(name, False, letzter)
    return None, None, b""


# 1. Testdateien — erzeugt mit dem FFmpeg, das geprüft wird.
ORDNER = ("filme/Direkt (2020)", "filme/Umpacken (2021)", "filme/Umwandeln (2019)", "serien/Testserie/Staffel 1")
IM_ABBILD = a.ffmpeg != "ffmpeg"
if IM_ABBILD:
    # Ordner im Abbild anlegen, mit demselben Befehl wie ffmpeg (ohne „ffmpeg“).
    subprocess.run(FF[:-1] + ["mkdir", "-p"] + [M + "/" + d for d in ORDNER], check=True)
else:
    for d in ORDNER:
        os.makedirs(os.path.join(M, d), exist_ok=True)
srt = "1\n00:00:00,500 --> 00:00:03,000\nHallo Welt\n\n2\n00:00:04,000 --> 00:00:06,000\nZweite Zeile\n"
srt_pfad = M + "/filme/Direkt (2020)/Direkt (2020).de.srt"
if not IM_ABBILD:
    open(srt_pfad, "w").write(srt)
else:
    subprocess.run(FF[:-1] + ["sh", "-c", "cat > " + shlex.quote(srt_pfad)], input=srt, text=True, check=True)
bild = ["-f", "lavfi", "-i", "testsrc2=size=640x360:rate=25:duration=12",
        "-f", "lavfi", "-i", "sine=frequency=440:duration=12"]
# Direkt: H.264/AAC in MP4 — läuft im Browser ohne Arbeit.
ff(*bild, "-c:v", "libx264", "-pix_fmt", "yuv420p", "-g", "50", "-c:a", "aac", "-movflags", "+faststart",
   M + "/filme/Direkt (2020)/Direkt (2020).mp4")
# Umpacken: H.264 + AC-3 + eingebetteter Text-Untertitel in MKV.
ff(*bild, "-i", srt_pfad, "-map", "0:v", "-map", "1:a", "-map", "2:s", "-c:v", "libx264", "-pix_fmt", "yuv420p",
   "-g", "50", "-c:a", "ac3", "-c:s", "subrip", "-metadata:s:s:0", "language=ger",
   M + "/filme/Umpacken (2021)/Umpacken (2021).mkv")
# Umwandeln: HEVC 10 bit + MP3 in MKV und MPEG-4 Part 2 in AVI.
ff(*bild, "-c:v", "libx265", "-pix_fmt", "yuv420p10le", "-x265-params", "log-level=error", "-c:a", "libmp3lame",
   M + "/filme/Umwandeln (2019)/Umwandeln (2019).mkv")
ff(*bild, "-c:v", "mpeg4", "-q:v", "5", "-c:a", "libmp3lame", "-t", "8",
   M + "/serien/Testserie/Staffel 1/Testserie S01E01.avi")

# 2. Einrichten und einlesen.
for _ in range(120):
    try:
        anfrage("GET", "/api/v1/hello"); break
    except Exception:
        time.sleep(0.5)
else:
    sys.exit("Server antwortet nicht")
tok = anfrage("POST", "/api/v1/setup", {"name": "Rauch", "password": a.passwort,
                                        "deviceName": "Rauchtest", "deviceKind": "browser"})["token"]
filme = anfrage("POST", "/api/v1/admin/libraries", {"name": "Filme", "kind": "movie", "path": M + "/filme"}, tok)
serien = anfrage("POST", "/api/v1/admin/libraries", {"name": "Serien", "kind": "series", "path": M + "/serien"}, tok)
anfrage("POST", "/api/v1/admin/libraries/%s/scan" % filme["id"], {}, tok)
anfrage("POST", "/api/v1/admin/libraries/%s/scan" % serien["id"], {}, tok)


def liste(kind):
    t = anfrage("GET", "/api/v1/items?kind=" + kind, None, tok)
    return t.get("items", t) if isinstance(t, dict) else t


for _ in range(300):
    fl, fo = liste("movie"), liste("episode")
    if len(fl) >= 3 and len(fo) >= 1:
        break
    time.sleep(0.5)
pruefe("Einlesen: 3 Filme", len(fl) >= 3, [x.get("title") for x in fl])
pruefe("Einlesen: 1 Folge", len(fo) >= 1, [x.get("title") for x in fo])

caps = urllib.parse.urlencode({"codecs": "h264", "containers": "mp4", "audio": "aac,mp3",
                               "maxHeight": "1080", "home": "1"})
for it in fl + fo:
    name = it.get("title", "?")
    d = anfrage("GET", "/api/v1/items/" + it["id"], None, tok)
    files = d.get("files") or []
    pruefe(name + ": Datei", len(files) == 1, files)
    if not files:
        continue
    f = files[0]
    fid = urllib.parse.quote(f["id"])
    # ffprobe hat gemessen
    pruefe(name + ": Dauer gemessen", 10_000 <= (f.get("durationMs") or 0) <= 13_000 or
           ("S01E01" in f["path"] and 7_000 <= (f.get("durationMs") or 0) <= 9_000), f.get("durationMs"))
    pruefe(name + ": Bild erkannt", bool(f.get("videoCodec")) and f.get("width") == 640, (f.get("videoCodec"), f.get("width")))
    pruefe(name + ": Tonspur erkannt", any(t["kind"] == "audio" for t in f.get("tracks") or []), f.get("tracks"))
    # Plan
    _, _, plan = holen(name + ": Plan", "/api/v1/stream/%s/plan?%s" % (fid, caps), tok)
    plan = json.loads(plan or b"{}").get("plan", {})
    print("      Plan:", json.dumps(plan)[:200])
    # Browser-Strom (direkt, umgepackt oder umgewandelt): ganz holen und prüfen
    st, h, mp4 = holen(name + ": browser.mp4", "/api/v1/stream/%s/browser.mp4?%s&untertitel=-1" % (fid, caps), tok,
                       versuche=5)
    if st:
        pruefe(name + ": browser.mp4 ist MP4", b"ftyp" in mp4[:64] and len(mp4) > 50_000, (st, len(mp4), mp4[:16]))
        tmp = "/tmp/rauch-%s.mp4" % f["id"][:8]
        open(tmp, "wb").write(mp4)
        r = subprocess.run(["ffprobe", "-v", "error", "-show_entries", "stream=codec_name:format=duration",
                            "-of", "json", tmp], capture_output=True, text=True) if subprocess.run(
            ["which", "ffprobe"], capture_output=True).returncode == 0 else None
        if r is not None:
            j = json.loads(r.stdout or "{}")
            codecs = sorted(s["codec_name"] for s in j.get("streams", []))
            dauer = float(j.get("format", {}).get("duration", 0) or 0)
            pruefe(name + ": browser.mp4 H.264 + Ton, volle Länge", "h264" in codecs and len(codecs) >= 2 and dauer > 6,
                   (codecs, dauer, r.stderr[:200]))
    # HLS: Master, Medienliste, erstes Stück
    st, h, master = holen(name + ": HLS master", "/api/v1/stream/%s/hls/master.m3u8?%s" % (fid, caps), tok)
    if st:
        zeilen = [z for z in master.decode().splitlines() if z and not z.startswith("#")]
        pruefe(name + ": HLS master hat Liste", len(zeilen) >= 1, master[:300])
        if zeilen:
            ziel = urllib.parse.urljoin(URL + "/api/v1/stream/%s/hls/master.m3u8" % fid, zeilen[0])
            pfad = ziel[len(URL):]
            st, h, media = holen(name + ": HLS media", pfad, tok)
            stuecke = [z for z in media.decode().splitlines() if z and not z.startswith("#")]
            pruefe(name + ": HLS Stücke", len(stuecke) >= 1, media[:300])
            if stuecke:
                s1 = urllib.parse.urljoin(URL + pfad, stuecke[0])[len(URL):]
                st, h, seg = holen(name + ": HLS erstes Stück", s1, tok)
                pruefe(name + ": HLS Stück hat Inhalt", len(seg) > 10_000, len(seg))
    # Untertitel
    for t in f.get("tracks") or []:
        if t["kind"] != "subtitle":
            continue
        st, h, vtt = holen(name + ": Untertitel %d" % t["index"],
                           "/api/v1/stream/%s/subtitles/%d.vtt" % (fid, t["index"]), tok)
        pruefe(name + ": Untertitel %d ist WebVTT mit Text" % t["index"],
               vtt.startswith(b"WEBVTT") and b"Hallo Welt" in vtt, vtt[:200])
    # Download mit Bereich
    st, h, teil = holen(name + ": Download", "/api/v1/stream/%s/download" % fid, tok, grenze=100,
                        kopf={"Range": "bytes=0-99"})
    pruefe(name + ": Download Bereich", st in (200, 206) and len(teil) == 100, (st, len(teil)))

# Untertitel: Datei daneben und eingebettet müssen auftauchen
alle = {}
for it in fl:
    d = anfrage("GET", "/api/v1/items/" + it["id"], None, tok)
    for f in d.get("files") or []:
        alle[os.path.basename(f["path"])] = [t for t in f.get("tracks") or [] if t["kind"] == "subtitle"]
pruefe("Untertitel daneben erkannt", any(t.get("external") for t in alle.get("Direkt (2020).mp4", [])), alle)
pruefe("Untertitel eingebettet erkannt", any(not t.get("external") for t in alle.get("Umpacken (2021).mkv", [])), alle)

# Standbilder (ohne TMDb das Bild aus dem Film)
for it in fl:
    it2 = anfrage("GET", "/api/v1/items/" + it["id"], None, tok)["item"]
    fr = it2.get("frame") or it.get("frame")
    if not fr:
        pruefe(it.get("title", "?") + ": Standbild-Adresse", False, it2)
        continue
    st, h, img = holen(it.get("title", "?") + ": Standbild", fr, tok, versuche=90)
    pruefe(it.get("title", "?") + ": Standbild ist JPEG/PNG/WebP",
           img[:3] == b"\xff\xd8\xff" or img[:4] == b"\x89PNG" or img[8:12] == b"WEBP", (st, img[:12]))

print()
if fehler:
    print("%d Prüfungen fehlgeschlagen:" % len(fehler))
    for f in fehler:
        print("  -", f)
    sys.exit(1)
print("Alles in Ordnung.")
