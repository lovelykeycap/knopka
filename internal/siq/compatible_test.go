package siq

import (
	"bytes"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"testing"
)

func TestPackagedFFmpegIgnoresPath(t *testing.T) {
	server, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	previous := bundledFFmpeg
	t.Cleanup(func() { bundledFFmpeg = previous })
	// Use the test binary as a stand-in. No process is launched.
	bundledFFmpeg = filepath.Base(server)
	t.Setenv("PATH", t.TempDir())
	if got, err := ffmpegPath(); err != nil || got != server {
		t.Fatalf("expected %q next to the executable, got %q (%v)", server, got, err)
	}
	bundledFFmpeg = filepath.Join("missing", filepath.Base(server))
	t.Setenv("PATH", filepath.Dir(server))
	if _, err := ffmpegPath(); err == nil {
		t.Fatal("missing bundled encoder should not fall back to PATH")
	}
}

func TestCompatibleClick(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("optional FFmpeg not installed")
	}
	filename := filepath.Join(t.TempDir(), "sample.siq")
	if out, err := exec.Command("go", "run", "../../tests/fixture", filename).CombinedOutput(); err != nil {
		t.Fatalf("generate click: %s (%v)", out, err)
	}
	a, err := Open(filename)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	items := a.Package.Rounds[0].Themes[0].Questions
	id := items[1].Content[1].MediaID
	var wg sync.WaitGroup
	for client := range 5 {
		wg.Go(func() {
			offset := client % 4
			f, name, err := a.Compatible(id, "audio")
			if err != nil {
				t.Error(err)
				return
			}
			defer f.Close()
			if name != "compatible.m4a" {
				t.Errorf("unexpected filename %s", name)
			}
			if _, err := f.Seek(4+int64(offset), io.SeekStart); err != nil {
				t.Error(err)
				return
			}
			var typ [4]byte
			if _, err := io.ReadFull(f, typ[:4-offset]); err != nil || string(typ[:4-offset]) != "ftyp"[offset:] {
				t.Errorf("bad MP4 header: %v, %v", typ, err)
			}
		})
	}
	wg.Wait()
	info, err := os.Stat(filepath.Join(a.dir, id+".m4a"))
	if err != nil || info.Size() != a.convertedBytes.Load() {
		t.Fatalf("expected one cached audio file: %v", err)
	}
	if original, _ := media(t, a, id); original[:4] != "RIFF" {
		t.Fatal("original media changed")
	}
	t.Setenv("PATH", t.TempDir())
	f, _, err := a.Compatible(id, "audio")
	if err != nil {
		t.Fatalf("cached media should not require FFmpeg: %v", err)
	}
	f.Close()
	if err := a.Close(); err != nil {
		t.Fatal(err)
	}
	if _, _, err := a.Compatible(id, "audio"); !errors.Is(err, os.ErrClosed) {
		t.Fatal("expected a closed archive")
	}
}

func TestCompatibleVideo(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("optional FFmpeg not installed")
	}
	encoders, err := exec.Command("ffmpeg", "-hide_banner", "-encoders").Output()
	if err != nil || !bytes.Contains(encoders, []byte(" libx264 ")) {
		t.Skip("FFmpeg lacks the optional libx264 encoder")
	}
	// A solid colour test signal, with no external file or audio.
	source, err := exec.Command("ffmpeg", "-v", "error", "-f", "lavfi", "-i", "color=c=blue:s=64x64:d=0.25",
		"-c:v", "mpeg4", "-f", "matroska", "pipe:1").Output()
	if err != nil {
		t.Skip("FFmpeg cannot generate a video test signal")
	}
	a := load(t, map[string]string{
		"content.xml": `<package><rounds><round><themes><theme><questions><question price="100">
		<scenario><atom type="video">@clip.mkv</atom></scenario>
		</question></questions></theme></themes></round></rounds></package>`,
		"Video/clip.mkv": string(source),
	})
	id := a.Package.Rounds[0].Themes[0].Questions[0].Content[0].MediaID
	f, name, err := a.Compatible(id, "video")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	out, err := io.ReadAll(f)
	if err != nil || name != "compatible.mp4" || !bytes.Contains(out, []byte("avc1")) {
		t.Fatalf("invalid H.264 video: %s %v", name, err)
	}
}

func TestCompatibleRequiresLocalMediaAndEncoder(t *testing.T) {
	a := load(t, map[string]string{
		"content.xml": `<package><rounds><round><themes><theme><questions><question price="100">
		<scenario><atom type="image">@pic.png</atom><atom type="voice">@test.wav</atom></scenario>
		</question></questions></theme></themes></round></rounds></package>`,
		"Images/pic.png": "mock image", "Audio/test.wav": "not a WAV",
	})
	parts := a.Package.Rounds[0].Themes[0].Questions[0].Content
	id := parts[1].MediaID
	for _, tc := range [][2]string{{parts[0].MediaID, "image"}, {parts[0].MediaID, "video"}, {id, "video"}, {"https://example.invalid/test.wav", "audio"}, {"../content.xml", "audio"}} {
		if _, _, err := a.Compatible(tc[0], tc[1]); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("invalid input %v => %v", tc, err)
		}
	}
	t.Run("missing encoder", func(t *testing.T) {
		t.Setenv("PATH", t.TempDir())
		if _, _, err := a.Compatible(id, "audio"); err == nil {
			t.Fatal("expected missing FFmpeg error")
		}
	})
	if _, err := exec.LookPath("ffmpeg"); err == nil {
		if _, _, err := a.Compatible(id, "audio"); !errors.Is(err, errConversion) {
			t.Fatalf("bad audio should fail: %v", err)
		}
		if a.convertedBytes.Load() != 0 {
			t.Fatal("cache should not include failed conversions")
		}
	}
}
