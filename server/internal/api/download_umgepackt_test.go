// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"bobcine/internal/store"
	"bobcine/internal/stream"
)

// apfelAbfrage: was die Apple-App beim Herunterladen meldet
// (DeviceProfile.fuerDownload).
const apfelAbfrage = "codecs=h264,hevc&containers=mp4,mov&audio=aac,ac3,eac3,mp3,alac,flac,pcm&hdr=1"

func dlTestGeraet(t *testing.T, abfrage string) *stream.Device {
	t.Helper()
	r, err := http.NewRequest("GET", "http://x/?"+abfrage, nil)
	if err != nil {
		t.Fatal(err)
	}
	return dlGeraet(r)
}

func TestDownloadStufenFuerGeraet(t *testing.T) {
	const stunde = int64(3_600_000)
	datei := func(container, codec string, b, h, rate int) store.MediaFile {
		return store.MediaFile{Container: container, VideoCodec: codec, Width: b, Height: h, Bitrate: rate,
			DurationMS: stunde, SizeBytes: int64(rate) * stunde / 1000 / 8}
	}
	ton := func(codec string, kanaele int) []store.Track {
		return []store.Track{{Index: 1, Kind: "audio", Codec: codec, Channels: kanaele}}
	}
	mitHDR := datei("mkv", "hevc", 3840, 2160, 15_000_000)
	mitHDR.HDR = "HDR"
	ohneZeit := datei("mkv", "av1", 1920, 1080, 0)
	ohneZeit.DurationMS, ohneZeit.SizeBytes = 0, 1<<30
	for _, fall := range []struct {
		name     string
		f        store.MediaFile
		ton      []store.Track
		geraet   string
		soll     string
		spielbar string // "" = nicht genannt
		kopie    bool
	}{
		{"MKV HEVC kleine Rate", datei("mkv", "hevc", 1920, 1080, 3_000_000), ton("eac3", 6), apfelAbfrage, "original,original-mp4,480p", "nein", true},
		{"MKV HEVC sehr klein", datei("mkv", "hevc", 1920, 1080, 1_200_000), ton("aac", 2), apfelAbfrage, "original,original-mp4", "nein", true},
		{"MKV H.264", datei("mkv", "h264", 1920, 1080, 12_000_000), ton("aac", 2), apfelAbfrage, "original,original-mp4,1080p,720p,480p", "nein", true},
		{"MKV mit DTS", datei("mkv", "h264", 1920, 1080, 8_000_000), ton("dts", 6), apfelAbfrage, "original,original-mp4,720p,480p", "nein", true},
		{"MKV 4K HDR", mitHDR, ton("truehd", 8), apfelAbfrage, "original,original-mp4,1080p,720p,480p", "nein", true},
		{"MP4", datei("mp4", "h264", 1920, 1080, 3_000_000), ton("aac", 2), apfelAbfrage, "original,480p", "ja", false},
		{"MP4 mit DTS wäre stumm", datei("mp4", "h264", 1920, 1080, 1_200_000), ton("dts", 6), apfelAbfrage, "original,original-mp4", "nein", true},
		{"AVI MPEG-4", datei("avi", "mpeg4", 640, 352, 1_000_000), ton("mp3", 2), apfelAbfrage, "original,360p", "nein", false},
		{"DVD MPEG-2", datei("mkv", "mpeg2video", 720, 576, 5_000_000), ton("ac3", 6), apfelAbfrage, "original,576p,480p", "nein", false},
		{"MKV AV1 sparsam", datei("mkv", "av1", 1920, 1080, 1_200_000), ton("opus", 2), apfelAbfrage, "original,1080p", "nein", false},
		{"MKV VC-1 gross", datei("mkv", "vc1", 1920, 1080, 25_000_000), ton("dts", 6), apfelAbfrage, "original,1080p,720p,480p", "nein", false},
		{"4K AV1 höchstens 1080p", datei("mkv", "av1", 3840, 2160, 4_000_000), ton("aac", 2), apfelAbfrage, "original,1080p,480p", "nein", false},
		{"HEVC, das Gerät kann nur H.264", datei("mkv", "hevc", 1920, 1080, 1_200_000), ton("aac", 2), "codecs=h264&containers=mp4&audio=aac", "original,1080p", "nein", false},
		{"nur HLS zählt nicht", datei("mkv", "h264", 1280, 720, 1_200_000), ton("aac", 2), "codecs=h264&containers=mp4,hls&audio=aac", "original,original-mp4", "nein", true},
		{"Gerät spielt MKV", datei("mkv", "hevc", 1920, 1080, 1_200_000), ton("dts", 6), "codecs=h264,hevc&containers=mp4,mkv&audio=aac,dts", "original", "ja", false},
		{"Gerät meldet nichts", datei("mkv", "hevc", 1920, 1080, 1_200_000), ton("aac", 2), "", "original", "", false},
		{"nicht ausgemessen", store.MediaFile{Container: "mkv", SizeBytes: 1 << 30}, nil, apfelAbfrage, "original", "", false},
		{"ohne Laufzeit nichts neu rechnen", ohneZeit, nil, apfelAbfrage, "original", "nein", false},
	} {
		t.Run(fall.name, func(t *testing.T) {
			dev := dlTestGeraet(t, fall.geraet)
			liste := downloadStufenFuer(&fall.f, fall.ton, dev, 50<<30)
			var ids []string
			for _, s := range liste {
				ids = append(ids, s.ID)
				if s.Groesse <= 0 {
					t.Errorf("%s ohne Grösse", s.ID)
				}
				// Jede genannte Stufe lässt sich auch bestellen.
				if s.ID != "original" {
					st, kopie := dlStufeWaehlenFuer(&fall.f, fall.ton, dev, 50<<30, s.ID)
					if st == nil || kopie != (s.ID == dlUmgepackt) {
						t.Errorf("%s nicht wählbar: %+v %v", s.ID, st, kopie)
					}
				}
			}
			if got := strings.Join(ids, ","); got != fall.soll {
				t.Errorf("Stufen %s, erwartet %s", got, fall.soll)
			}
			spielbar := ""
			if p := liste[0].Spielbar; p != nil {
				spielbar = map[bool]string{true: "ja", false: "nein"}[*p]
			}
			if spielbar != fall.spielbar {
				t.Errorf("spielbar %q, erwartet %q", spielbar, fall.spielbar)
			}
			if slices.Contains(ids, dlUmgepackt) != fall.kopie {
				t.Errorf("umgepackt: %v", ids)
			}
		})
	}
	// Was nie in den Platz für vorbereitete Dateien passt, wird nicht angeboten.
	gross := datei("mkv", "hevc", 3840, 2160, 60_000_000)
	for _, s := range downloadStufenFuer(&gross, nil, dlTestGeraet(t, apfelAbfrage), 10<<30) {
		if s.ID == dlUmgepackt {
			t.Error("27 GB bei 10 GB Platz angeboten")
		}
	}
}

func TestDownloadTonBeimUmpacken(t *testing.T) {
	spuren := []store.Track{
		{Index: 1, Kind: "audio", Codec: "dts", Channels: 6},
		{Index: 2, Kind: "audio", Codec: "ac3", Channels: 6},
		{Index: 3, Kind: "audio", Codec: "aac", Channels: 2},
		{Index: 4, Kind: "subtitle", Codec: "subrip"},
		{Index: 5, Kind: "audio", Codec: "opus", Channels: 2},
	}
	soll := []dlTon{{1, false, 6}, {2, true, 0}, {3, true, 0}, {5, false, 2}}
	if got := dlTonspuren(spuren, *dlTestGeraet(t, apfelAbfrage)); !slices.Equal(got, soll) {
		t.Errorf("mit Mehrkanalton: %+v", got)
	}
	soll = []dlTon{{1, false, 2}, {2, false, 2}, {3, true, 0}, {5, false, 2}}
	if got := dlTonspuren(spuren, *dlTestGeraet(t, "codecs=h264&containers=mp4&audio=aac")); !slices.Equal(got, soll) {
		t.Errorf("nur AAC: %+v", got)
	}
}

func TestDownloadUmpackenArgs(t *testing.T) {
	h := newHarness(t)
	bauen := func(codec string, ton []dlTon) string {
		f := &store.MediaFile{Path: "/filme/a.mkv", VideoCodec: codec}
		return strings.Join(h.api.dlKopieArgs(&dlAuftrag{Kopie: true, Ton: ton, geschaetzt: 1000 << 20}, f, "/ziel.mp4"), " ")
	}
	hat := func(t *testing.T, args string, teile ...string) {
		t.Helper()
		for _, x := range teile {
			if !strings.Contains(args, x) {
				t.Errorf("%q fehlt in: %s", x, args)
			}
		}
	}
	args := bauen("hevc", []dlTon{{1, false, 6}, {3, true, 0}})
	hat(t, args, "-map 0:v:0 -c:v copy -tag:v hvc1", "-map 0:1 -map_metadata:s:a:0 0:s:1 -c:a:0 aac -b:a:0 384k -ac:a:0 6",
		"-map 0:3 -map_metadata:s:a:1 0:s:3 -c:a:1 copy", "-movflags +faststart -f mp4",
		fmt.Sprintf("-fs %d", dlHoechstGroesse(1000<<20)), "-y /ziel.mp4")
	if strings.Contains(args, "-filter_complex") || strings.Contains(args, "libx26") {
		t.Errorf("das Bild wird neu gerechnet: %s", args)
	}
	args = bauen("h264", nil)
	hat(t, args, "-map 0:v:0 -c:v copy", "-map 0:a? -c:a aac -b:a 160k -ac 2")
	if strings.Contains(args, "hvc1") {
		t.Errorf("H.264 als hvc1: %s", args)
	}
}

// Alte Apps fragen ohne Fähigkeiten: Sie sehen die neue Stufe nicht und
// können sie nicht bestellen.
func TestDownloadUmgepacktNurAufNachfrage(t *testing.T) {
	h := newHarness(t)
	dlMitAttrappe(t, h)
	itemID, fileID := dlFilm(h, "Nordlicht", 1)
	_, raw := h.do("GET", "/api/v1/items/"+itemID+"/download/info", "", h.tok)
	if strings.Contains(string(raw), dlUmgepackt) || strings.Contains(string(raw), "spielbar") {
		t.Fatalf("ohne Fähigkeiten: %s", raw)
	}
	if code, _, _ := dlAnlegenTest(t, h, h.tok, fileID, dlUmgepackt, true); code != http.StatusBadRequest {
		t.Fatalf("ohne Fähigkeiten bestellt: %d", code)
	}
	_, raw = h.do("GET", "/api/v1/items/"+itemID+"/download/info?"+apfelAbfrage, "", h.tok)
	if !strings.Contains(string(raw), `"id":"original-mp4"`) || !strings.Contains(string(raw), `"spielbar":false`) {
		t.Fatalf("mit Fähigkeiten: %s", raw)
	}
}

// Die Rechte gelten auch für die neue Stufe.
func TestDownloadUmgepacktOhneRecht(t *testing.T) {
	h := newHarness(t)
	dlMitAttrappe(t, h)
	_, fileID := dlFilm(h, "Nordlicht", 1)
	gast := h.gast("Ohne", false, h.lib.ID)
	accs, _ := h.st.Accounts(t.Context())
	for _, a := range accs {
		if a.Name == "Ohne" {
			lim, _ := h.st.Limits(t.Context(), a.ID)
			lim.AllowDownload = false
			_ = h.st.SetLimits(t.Context(), a.ID, lim)
		}
	}
	body := fmt.Sprintf(`{"fileId":%q,"stufe":%q,"dringend":true}`, fileID, dlUmgepackt)
	resp, raw := h.do("POST", "/api/v1/downloads?"+apfelAbfrage, body, gast)
	if resp.StatusCode != http.StatusForbidden || !strings.Contains(string(raw), "kein_download") {
		t.Fatalf("ohne Recht: %d %s", resp.StatusCode, raw)
	}
}

// Ein echter Lauf mit FFmpeg: vom MKV zur MP4, Bild und Ton nachgemessen.
func TestDownloadUmpackenMitFFmpeg(t *testing.T) {
	if _, err := exec.LookPath("ffprobe"); err != nil {
		t.Skip("ohne ffprobe")
	}
	zweiSpuren := []string{"-map", "0:v", "-map", "1:a", "-map", "1:a",
		"-metadata:s:a:0", "language=ger", "-metadata:s:a:1", "language=eng", "-shortest"}
	for _, fall := range []struct {
		name, endung, codec string
		args                []string
		ton                 [2]string
		stufe, soll         string // soll: codec_name,codec_tag_string,pix_fmt
		sollTon             [2]string
	}{
		{"HEVC 10 Bit", ".mkv", "hevc", []string{"-c:v", "libx265", "-pix_fmt", "yuv420p10le", "-x265-params", "log-level=error", "-c:a:0", "eac3", "-c:a:1", "aac"},
			[2]string{"eac3", "aac"}, dlUmgepackt, "hevc,hvc1,yuv420p10le", [2]string{"eac3,ger", "aac,eng"}},
		{"H264 mit DTS", ".mkv", "h264", []string{"-c:v", "libx264", "-pix_fmt", "yuv420p", "-strict", "-2", "-c:a:0", "dca", "-c:a:1", "ac3"},
			[2]string{"dts", "ac3"}, dlUmgepackt, "h264,avc1,yuv420p", [2]string{"aac,ger", "ac3,eng"}},
		{"H264 10 Bit wird neu gerechnet", ".mkv", "h264", []string{"-c:v", "libx264", "-pix_fmt", "yuv420p10le", "-c:a", "aac"},
			[2]string{"aac", "aac"}, dlUmgepackt, "h264,avc1,yuv420p", [2]string{"aac,und", "aac,und"}},
		{"AVI MPEG4", ".avi", "mpeg4", []string{"-c:v", "mpeg4", "-c:a", "mp3"},
			[2]string{"mp3", "mp3"}, "144p", "h264,avc1,yuv420p", [2]string{"aac,und", "aac,und"}},
	} {
		t.Run(fall.name, func(t *testing.T) {
			h := newHarness(t)
			_, f := altFilm(t, h, "Klein", fall.endung, append(slices.Clone(zweiSpuren), fall.args...)...)
			f.Width, f.Height, f.VideoCodec = 176, 144, fall.codec
			f.Container = strings.TrimPrefix(fall.endung, ".")
			f.Spuren = []store.Track{{Index: 1, Kind: "audio", Codec: fall.ton[0], Channels: 1},
				{Index: 2, Kind: "audio", Codec: fall.ton[1], Channels: 1}}
			if err := h.st.UpsertFile(t.Context(), f); err != nil {
				t.Fatal(err)
			}
			if err := h.st.SpurenSetzen(t.Context(), f.ID, f.Spuren, nil); err != nil {
				t.Fatal(err)
			}
			body := fmt.Sprintf(`{"fileId":%q,"stufe":%q,"dringend":true,"codecs":["h264"],"container":"mp4"}`, f.ID, fall.stufe)
			resp, raw := h.do("POST", "/api/v1/downloads?"+apfelAbfrage, body, h.tok)
			var an dlAnsicht
			_ = json.Unmarshal(raw, &an)
			if resp.StatusCode != http.StatusAccepted {
				t.Fatalf("anlegen: %d %s", resp.StatusCode, raw)
			}
			if fall.stufe == dlUmgepackt && an.Dateiname != "Klein.mp4" {
				t.Errorf("Dateiname %q", an.Dateiname)
			}
			ende := time.Now().Add(60 * time.Second)
			for time.Now().Before(ende) && an.Zustand != dlFertig && an.Zustand != dlFehler {
				time.Sleep(50 * time.Millisecond)
				_, an = dlLesen(t, h, h.tok, an.ID)
			}
			if an.Zustand != dlFertig {
				t.Fatalf("nicht fertig: %+v", an)
			}
			_, daten := h.do("GET", an.Adresse, "", h.tok)
			ziel := filepath.Join(t.TempDir(), "x.mp4")
			_ = os.WriteFile(ziel, daten, 0o600)
			messen := func(was, spur string) string {
				out, err := exec.Command("ffprobe", "-v", "error", "-select_streams", spur, "-show_entries", was, "-of", "csv=p=0", ziel).Output()
				if err != nil {
					t.Fatal(err)
				}
				return strings.Trim(strings.TrimSpace(string(out)), ",")
			}
			if got := messen("stream=codec_name,codec_tag_string,pix_fmt", "v"); got != fall.soll {
				t.Errorf("Bild: %s, erwartet %s", got, fall.soll)
			}
			for i, soll := range fall.sollTon {
				if got := messen("stream=codec_name:stream_tags=language", fmt.Sprintf("a:%d", i)); got != soll {
					t.Errorf("Tonspur %d: %s, erwartet %s", i, got, soll)
				}
			}
			// Abgeholt und beim Server gelöscht: nichts bleibt liegen.
			h.do("DELETE", "/api/v1/downloads/"+an.ID, "", h.tok)
			if reste, _ := os.ReadDir(h.api.dlv().ordner); len(reste) != 0 {
				t.Errorf("Reste im Ordner: %v", reste)
			}
		})
	}
}
