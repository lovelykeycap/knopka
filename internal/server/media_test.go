package server

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"testing"

	"quizlan/internal/model"
)

func TestMediaContentType(t *testing.T) {
	for _, tt := range []struct{ file, bytes, want string }{
		{"recompressed.png", "\xff\xd8\xff\xe0\x00\x10JFIF", "image/jpeg"},
		{"wrong.jpg", "\x89PNG\r\n\x1a\n", "image/png"},
		{"noextension", "\x00\x00\x00\x20ftypavif", "image/avif"},
		{"audio.m4a", "\x00\x00\x00\x14ftypisom\x00\x00\x00\x00mp42", "audio/mp4"},
		{"markup", "<html>unsafe</html>", "application/octet-stream"},
	} {
		t.Run(tt.file, func(t *testing.T) {
			r := strings.NewReader(tt.bytes)
			got, err := mediaContentType(r, tt.file)
			if err != nil || got != tt.want {
				t.Fatalf("got %q (%v), want %q", got, err, tt.want)
			}
			if n, err := r.Seek(0, io.SeekCurrent); err != nil || n != 0 {
				t.Fatalf("sniffing changed stream position: %d (%v)", n, err)
			}
		})
	}
}

// Optional real-package audit. Only opaque local asset IDs are forwarded
// to Playwright. No HTML, external links, questions or answers are evaluated.
func TestPackMediaAudit(t *testing.T) {
	path := os.Getenv("SIQ_MEDIA")
	if path == "" {
		t.Skip("set SIQ_MEDIA to the absolute path of a local .siq file")
	}
	s := runServer(t)
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	info := decode[preview](t, s.form("/api/preview", nil, data, 200))
	host := s.create(info.Key)
	p := s.app.lookup(host.Code).pack.data
	type asset struct{ Kind, ID, Position string }
	var assets []asset
	seen := map[string]bool{}
	add := func(kind, id, pos string) {
		if id == "" || seen[id] || strings.ContainsAny(id, ":/") {
			return
		}
		if kind == "image" || kind == "audio" || kind == "video" {
			assets = append(assets, asset{kind, id, pos})
			seen[id] = true
		}
	}
	add("image", p.Logo, "logo")
	for ri, r := range p.Rounds {
		for ti, theme := range r.Themes {
			for qi, q := range theme.Questions {
				for side, items := range [][]model.Item{q.Content, q.Answer} {
					for i, m := range items {
						add(m.Type, m.MediaID, fmt.Sprintf("%d.%d.%d/%d/%d", ri+1, ti+1, qi+1, side, i+1))
					}
				}
			}
		}
	}
	if len(assets) == 0 {
		t.Fatal("no local binary media found")
	}
	cmd := exec.Command("node", "../../tests/media-audit.mjs", s.URL+"/api/rooms/"+host.Code+"/media/")
	cmd.Stdin = bytes.NewReader(encode(assets))
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		t.Fatal(err)
	}
}
