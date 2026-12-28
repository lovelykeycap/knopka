package server

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"os"
	"strings"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"quizlan/internal/game"
	"quizlan/internal/model"
	"quizlan/internal/siq"
)

const maxUpload = 2 << 30

// A pack has exactly one owner: an upload handler, a pending preview, or
// a room. Starting from a preview transfers the existing archive without
// uploading, copying or parsing the large file again.
type pack struct {
	data        *model.Package
	archive     *siq.Archive
	path        string
	until       time.Time
	refs        atomic.Int64
	localUpload bool
}

func newPack(data *model.Package, archive *siq.Archive, path string) *pack {
	p := &pack{data: data, archive: archive, path: path}
	p.refs.Store(1)
	return p
}

func (p *pack) close() {
	// A media reader holds an extra reference until its HTTP request ends.
	// Replacing a pack therefore never interrupts playback or blocks the room.
	if p.refs.Add(-1) != 0 {
		return
	}
	if p.archive != nil {
		_ = p.archive.Close()
	}
	if p.path != "" {
		_ = os.Remove(p.path)
	}
}

type upload struct {
	name string
	key  string
	file *pack
}

var (
	errLarge = errors.New("Размер пака не должен превышать 2 ГиБ")
	errForm  = errors.New("Ожидается форма с файлом .siq")
)

func (s *Server) readUpload(w http.ResponseWriter, req *http.Request) (*upload, error) {
	select {
	case s.uploads <- struct{}{}:
		defer func() { <-s.uploads }()
	default:
		return nil, errors.New("Сервер уже загружает паки. Попробуйте через минуту")
	}
	req.Body = http.MaxBytesReader(w, req.Body, maxUpload+(1<<20))
	mr, err := req.MultipartReader()
	if err != nil {
		return nil, errForm
	}
	u := &upload{}
	var tmp string
	defer func() {
		if tmp != "" {
			_ = os.Remove(tmp)
		}
	}()
	for i := 0; ; i++ {
		part, err := mr.NextPart()
		if err == io.EOF {
			break
		}
		if err != nil || i >= 4 {
			return nil, errForm
		}
		switch part.FormName() {
		case "name", "key":
			b, err := io.ReadAll(io.LimitReader(part, 257))
			if err != nil || len(b) > 256 || !utf8.Valid(b) {
				return nil, errForm
			}
			value := strings.TrimSpace(string(b))
			if part.FormName() == "name" {
				u.name = value
			} else {
				u.key = value
			}
		case "file":
			if tmp != "" {
				return nil, errForm
			}
			f, err := os.CreateTemp("", "quizlan-*.siq")
			if err != nil {
				return nil, errors.New("Не удалось создать временный файл")
			}
			tmp = f.Name()
			n, err := io.Copy(f, io.LimitReader(part, maxUpload+1))
			closeErr := f.Close()
			if n > maxUpload {
				return nil, errLarge
			}
			if err != nil || closeErr != nil {
				return nil, errors.New("Не удалось сохранить пак. Проверьте соединение и свободное место")
			}
		default:
			return nil, errForm
		}
	}
	if tmp != "" {
		if u.key != "" {
			return nil, errForm
		}
		a, err := siq.Open(tmp)
		if err != nil {
			return nil, err
		}
		u.file = newPack(a.Package, a, tmp)
		// Only archives selected on the server computer may be passed to
		// an optional external decoder. LAN uploads still play natively.
		ip, _, _ := net.SplitHostPort(req.RemoteAddr)
		u.file.localUpload = net.ParseIP(ip).IsLoopback()
		tmp = ""
	}
	return u, nil
}

func formError(w http.ResponseWriter, err error) {
	if errors.Is(err, errLarge) {
		fail(w, http.StatusRequestEntityTooLarge, err.Error())
	} else {
		fail(w, http.StatusBadRequest, err.Error())
	}
}

type preview struct {
	*game.PackageInfo
	Key      string   `json:"key"`
	Warnings []string `json:"warnings"`
}

func describe(data *model.Package, key string) preview {
	return preview{
		PackageInfo: game.Describe(data), Key: key, Warnings: append([]string{}, data.Warnings...),
	}
}

func (s *Server) demoInfo(w http.ResponseWriter, req *http.Request) {
	writeJSON(w, http.StatusOK, describe(s.demo, ""))
}

func (s *Server) preview(w http.ResponseWriter, req *http.Request) {
	u, err := s.readUpload(w, req)
	if err != nil {
		formError(w, err)
		return
	}
	if u.file == nil {
		formError(w, errForm)
		return
	}
	key := rand.Text()
	info := describe(u.file.data, key)
	s.mu.Lock()
	select {
	case <-s.done:
		s.mu.Unlock()
		u.file.close()
		fail(w, http.StatusServiceUnavailable, "Сервер останавливается")
		return
	default:
	}
	if len(s.previews) >= maxPreviews {
		s.mu.Unlock()
		u.file.close()
		fail(w, http.StatusTooManyRequests, "Слишком много загруженных паков. Попробуйте позже")
		return
	}
	u.file.until = time.Now().Add(previewLifetime)
	s.previews[key] = u.file
	s.mu.Unlock()
	writeJSON(w, http.StatusOK, info)
}

func (s *Server) discard(w http.ResponseWriter, req *http.Request) {
	if p := s.claim(req.PathValue("key")); p != nil {
		p.close()
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) claim(key string) *pack {
	s.mu.Lock()
	defer s.mu.Unlock()
	p := s.previews[key]
	if p == nil || !time.Now().Before(p.until) {
		return nil
	}
	delete(s.previews, key)
	return p
}

func (s *Server) changePack(w http.ResponseWriter, req *http.Request) {
	r := s.lookup(req.PathValue("code"))
	if r == nil {
		fail(w, http.StatusNotFound, "Комната не найдена")
		return
	}
	var body struct{ Token, Key string }
	data, err := io.ReadAll(http.MaxBytesReader(w, req.Body, 4096))
	if err != nil || json.Unmarshal(data, &body) != nil {
		fail(w, http.StatusBadRequest, "Не удалось прочитать запрос")
		return
	}
	r.mu.Lock()
	host := r.members[body.Token]
	if r.closed || host == nil || host.role != "host" {
		r.mu.Unlock()
		fail(w, http.StatusForbidden, "Только ведущий может менять пак")
		return
	}
	if r.game.View(host.id).Phase != "lobby" {
		r.mu.Unlock()
		fail(w, http.StatusConflict, "Сменить пак можно только в лобби")
		return
	}
	var next *pack
	if body.Key == "" {
		next = newPack(s.demo, nil, "")
	} else if next = s.claim(body.Key); next == nil {
		r.mu.Unlock()
		fail(w, http.StatusGone, "Срок хранения пака истёк. Загрузите его ещё раз")
		return
	}
	if err := r.game.SetPackage(next.data); err != nil {
		r.mu.Unlock()
		next.close()
		fail(w, http.StatusBadRequest, err.Error())
		return
	}
	previous := r.pack
	r.pack = next
	r.broadcast()
	r.mu.Unlock()
	previous.close()
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}
