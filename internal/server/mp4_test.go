package server

import (
	"encoding/binary"
	"io"
	"os"
	"strings"
	"testing"

	"quizlan/internal/model"
	"quizlan/internal/siq"
)

func mp4Word(n int) string {
	return string(binary.BigEndian.AppendUint32(nil, uint32(n)))
}

func mp4Box(kind, body string) string {
	return mp4Word(len(body)+8) + kind + body
}

func mp4Track(handler string, codecs ...string) string {
	hdlr := mp4Box("hdlr", mp4Word(0)+mp4Word(0)+handler+strings.Repeat("\x00", 12))
	entries := mp4Word(0) + mp4Word(len(codecs))
	for _, codec := range codecs {
		entries += mp4Box(codec, strings.Repeat("\x00", 32))
	}
	stbl := mp4Box("stbl", mp4Box("stsd", entries))
	return mp4Box("trak", mp4Box("mdia", hdlr+mp4Box("minf", stbl)))
}

func TestInspectMP4(t *testing.T) {
	h264 := mp4Track("vide", "avc1")
	av1 := mp4Track("vide", "av01")
	aac := mp4Track("soun", "mp4a")
	opus := mp4Track("soun", "Opus")
	noEntries := strings.Replace(opus, "stsd"+mp4Word(0)+mp4Word(1), "stsd"+mp4Word(0)+mp4Word(0), 1)
	extended := mp4Word(1) + "moov" + mp4Word(0) + mp4Word(16+len(av1)+len(aac)) + av1 + aac
	for _, tt := range []struct {
		name, file         string
		audio, needsCompat bool
	}{
		{"silent", mp4Box("moov", h264), false, false},
		{"AAC", mp4Box("moov", aac+h264), true, false},
		{"Opus", mp4Box("moov", h264+opus), true, true},
		{"AV1", mp4Box("moov", av1), false, true},
		{"later sample entry", mp4Box("moov", mp4Track("soun", "mp4a", "Opus")), true, true},
		{"empty sample table", mp4Box("moov", noEntries), true, false},
		{"codec label inside sample", mp4Box("moov", strings.Replace(h264, "avc1"+mp4Word(0), "avc1av01", 1)), false, false},
		{"extended size", extended, true, true},
		{"to EOF", mp4Word(0) + "moov" + aac, true, false},
		{"metadata", mp4Box("moov", mp4Box("udta", opus)+h264), false, false},
		{"truncated", mp4Box("moov", opus)[:30], false, false},
		{"short header", mp4Word(5) + "moov" + opus, false, false},
		{"oversize", mp4Word(1) + "moov" + strings.Repeat("\xff", 8) + opus, false, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := strings.NewReader(tt.file)
			r.Seek(3, io.SeekStart)
			if audio, compat := inspectMP4(r); audio != tt.audio || compat != tt.needsCompat {
				t.Fatalf("got audio=%t needsCompat=%t", audio, compat)
			}
			if pos, _ := r.Seek(0, io.SeekCurrent); pos != 3 {
				t.Fatalf("stream moved to %d", pos)
			}
		})
	}
}

type countedMP4 struct {
	*strings.Reader
	read int
}

func (r *countedMP4) Read(buf []byte) (int, error) {
	n, err := r.Reader.Read(buf)
	r.read += n
	return n, err
}

func TestMP4SkipsPayloadAndBoundsWork(t *testing.T) {
	mdat := mp4Box("mdat", mp4Box("moov", mp4Track("soun", "Opus"))+strings.Repeat("x", 1<<16))
	movie := mp4Box("moov", mp4Track("soun", "mp4a"))
	r := &countedMP4{Reader: strings.NewReader(mdat + movie)}
	if audio, compat := inspectMP4(r); !audio || compat || r.read > 128 {
		t.Fatalf("mdat not skipped: audio=%t compat=%t bytes=%d", audio, compat, r.read)
	}
	r = &countedMP4{Reader: strings.NewReader(strings.Repeat(mp4Box("free", ""), mp4BoxLimit*2) + movie)}
	if audio, compat := inspectMP4(r); audio || compat || r.read > mp4BoxLimit*8 {
		t.Fatalf("box limit exceeded: %d bytes", r.read)
	}
}

func TestPackMP4Inspection(t *testing.T) {
	path := os.Getenv("SIQ_TEST_FILE")
	if path == "" {
		t.Skip("set SIQ_TEST_FILE to a local SIQ package")
	}
	a, err := siq.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	seen := map[string]bool{}
	var audio, compat int
	scan := func(items []model.Item) {
		for _, m := range items {
			if m.Type != "video" || seen[m.MediaID] || strings.Contains(m.MediaID, ":") {
				continue
			}
			f, _, err := a.Open(m.MediaID)
			if err != nil {
				t.Fatal(err)
			}
			hasAudio, needsCompat := inspectMP4(f)
			f.Close()
			seen[m.MediaID] = true
			if hasAudio {
				audio++
			}
			if needsCompat {
				compat++
			}
		}
	}
	for _, r := range a.Package.Rounds {
		for _, theme := range r.Themes {
			for _, q := range theme.Questions {
				scan(q.Content)
				scan(q.Answer)
			}
		}
	}
	t.Logf("video=%d hasAudio=%d needsCompatibility=%d", len(seen), audio, compat)
}
