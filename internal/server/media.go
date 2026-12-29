package server

import (
	"errors"
	"io"
	"net/http"
	"os"
	"path"
	"strings"
	"time"
)

var mediaTypes = map[string]string{
	".html": "text/html", ".htm": "text/html", ".svg": "image/svg+xml",
	".webp": "image/webp", ".avif": "image/avif", ".jpg": "image/jpeg",
	".jpeg": "image/jpeg", ".png": "image/png", ".gif": "image/gif", ".bmp": "image/bmp",
	".mp3": "audio/mpeg", ".wav": "audio/wav", ".flac": "audio/flac", ".aac": "audio/aac",
	".m4a": "audio/mp4", ".ogg": "audio/ogg", ".oga": "audio/ogg", ".opus": "audio/ogg",
	".mp4": "video/mp4", ".m4v": "video/mp4", ".mov": "video/quicktime", ".ogv": "video/ogg",
	".webm": "video/webm", ".mkv": "video/x-matroska", ".avi": "video/x-msvideo",
	".wmv": "video/x-ms-wmv", ".wma": "audio/x-ms-wma", ".mpg": "video/mpeg", ".mpeg": "video/mpeg",
}

// SIQ editors may recompress an image without changing its extension. Prefer
// the bytes for raster formats. Never promote markup to active content by
// sniffing. Keep known multimedia types for ambiguous containers such as
// .m4a/.mp4 and .mkv/.webm, which DetectContentType cannot distinguish.
func mediaContentType(file io.ReadSeeker, name string) (string, error) {
	kind := mediaTypes[strings.ToLower(path.Ext(name))]
	if kind != "" && (!strings.HasPrefix(kind, "image/") || kind == "image/svg+xml") {
		return kind, nil
	}
	var data [512]byte
	n, err := io.ReadFull(file, data[:])
	if err != nil && err != io.EOF && err != io.ErrUnexpectedEOF {
		return "", err
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return "", err
	}
	if n >= 12 && (string(data[4:12]) == "ftypavif" || string(data[4:12]) == "ftypavis") {
		return "image/avif", nil
	}
	detected := http.DetectContentType(data[:n])
	if strings.HasPrefix(detected, "image/") || strings.HasPrefix(detected, "audio/") || strings.HasPrefix(detected, "video/") {
		return detected, nil
	}
	if kind == "" {
		kind = "application/octet-stream"
	}
	return kind, nil
}

func (r *room) compatible(p *pack, id, kind string) (io.ReadSeekCloser, string, error) {
	// Most conversions finish well inside the normal loading window. Extend
	// only when needed, never holding the room lock while the encoder works.
	wait := time.AfterFunc(8*time.Second, func() {
		r.mu.Lock()
		defer r.mu.Unlock()
		if !r.closed && r.pack == p && r.game.WaitForConversion(id, 50*time.Second) {
			r.broadcast()
		}
	})
	defer wait.Stop()
	return p.archive.Compatible(id, kind)
}

func (s *Server) media(w http.ResponseWriter, req *http.Request) {
	r := s.lookup(req.PathValue("code"))
	if r == nil {
		http.NotFound(w, req)
		return
	}
	r.mu.Lock()
	p := r.pack
	if r.closed || p.archive == nil {
		r.mu.Unlock()
		http.NotFound(w, req)
		return
	}
	p.refs.Add(1)
	r.mu.Unlock()
	defer p.close()

	id := req.PathValue("asset")
	var file io.ReadSeekCloser
	var name string
	var err error
	variant := req.URL.Query().Get("compat")
	auto := variant == "auto"
	if auto {
		variant = ""
	}
	if variant != "" {
		if !p.localUpload {
			fail(w, http.StatusForbidden, "Для преобразования загрузите пак через localhost на компьютере с сервером")
			return
		}
		file, name, err = r.compatible(p, id, variant)
	} else {
		file, name, err = p.archive.Open(id)
	}
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			http.NotFound(w, req)
		} else if variant != "" {
			fail(w, http.StatusUnprocessableEntity, err.Error())
		} else {
			fail(w, http.StatusUnprocessableEntity, "Не удалось извлечь файл из пака")
		}
		return
	}
	// Inspect MP4 metadata only when a client needs a format decision. The
	// ordinary GET (including byte ranges) can serve original bytes directly.
	if auto || req.Method == http.MethodHead && variant == "" {
		if ext := strings.ToLower(path.Ext(name)); ext == ".mp4" || ext == ".m4v" || ext == ".mov" {
			hasAudio, needsCompatibility := inspectMP4(file)
			if hasAudio {
				w.Header().Set("X-Knopka-Has-Audio", "1")
			}
			if auto && needsCompatibility && p.localUpload {
				// Keep the original available if the converter cannot read
				// this clip. The browser may still be able to play it.
				if converted, label, err := r.compatible(p, id, "video"); err == nil {
					file.Close()
					file, name, variant = converted, label, "video"
				}
			}
		}
	}
	defer file.Close()
	kind, err := mediaContentType(file, name)
	if err != nil {
		fail(w, http.StatusUnprocessableEntity, "Не удалось прочитать медиафайл")
		return
	}
	if strings.HasPrefix(kind, "text/html") && req.URL.Query().Get("interactive") == "1" {
		interactiveHTML(w, req, file)
		return
	}
	// The package author controls file contents. Even a direct navigation to
	// HTML or SVG must never gain script access to a participant's login.
	w.Header().Set("Content-Security-Policy", "sandbox; default-src 'none'; frame-ancestors 'self'; img-src data:; style-src 'unsafe-inline'; base-uri 'none'; form-action 'none'")
	w.Header().Set("Content-Type", kind)
	w.Header().Set("Cache-Control", "private, max-age=3600, immutable")
	w.Header().Set("ETag", `"`+id+variant+`"`)
	http.ServeContent(w, req, name, time.Time{}, file)
}
