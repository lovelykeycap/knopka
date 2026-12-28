package main

import (
	"bytes"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"testing"

	"quizlan/internal/siq"
)

func TestFixture(t *testing.T) {
	var buf bytes.Buffer
	if err := writeFixture(&buf); err != nil {
		t.Fatal(err)
	}
	filename := filepath.Join(t.TempDir(), "media.siq")
	if err := os.WriteFile(filename, buf.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	a, err := siq.Open(filename)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	p := a.Package
	if len(p.Warnings) != 0 || len(p.Rounds) != 2 || !p.Rounds[1].Final {
		t.Fatalf("unexpected fixture metadata: %+v", p)
	}
	qs := p.Rounds[0].Themes[0].Questions
	for i, kind := range []string{"image", "audio", "html"} {
		q := qs[i]
		if len(q.Content) != 2 || q.Content[0].Wait || q.Content[1].Type != kind {
			t.Fatalf("question %d: %+v", i, q)
		}
		for _, item := range append(q.Content[1:], q.Answer...) {
			r, _, err := a.Open(item.MediaID)
			if err != nil {
				t.Fatal(err)
			}
			data, err := io.ReadAll(r)
			r.Close()
			if err != nil {
				t.Fatal(err)
			}
			switch item.Type {
			case "image":
				if _, err := png.Decode(bytes.NewReader(data)); err != nil {
					t.Fatal(err)
				}
			case "audio":
				if len(data) < 44 || string(data[8:12]) != "WAVE" {
					t.Fatal("missing WAV header")
				}
			case "html":
				if string(data) != sequence {
					t.Fatal("HTML changed during import")
				}
			}
		}
	}
}
