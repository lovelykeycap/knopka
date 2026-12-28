// Package siq reads question sets with legacy scenarios and SIQ 5 parameters.
// It does not execute package scripts or fetch network resources.
package siq

import (
	"archive/zip"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"

	"quizlan/internal/model"
)

const (
	maxArchiveSize  = 2 << 30
	maxExpandedSize = 6 << 30
	maxEntrySize    = 1 << 30
	maxXMLSize      = 16 << 20
	maxEntries      = 20000
)

// Archive owns the open ZIP and its temporary media cache. The caller retains
// ownership of the uploaded file and can remove it after Close.
type Archive struct {
	Package        *model.Package
	mu             sync.RWMutex
	z              *zip.ReadCloser
	dir            string
	media          map[string]*asset
	convertedBytes atomic.Int64
}

type asset struct {
	entry       *zip.File
	name        string
	inline      string
	kind        string
	interactive *bool
	mu          sync.Mutex
	ready       bool
	convertMu   sync.Mutex
	convertErr  error
}

// Open indexes the media and reads XML and bounded HTML samples at upload time.
func Open(filename string) (*Archive, error) {
	info, err := os.Stat(filename)
	if err != nil {
		return nil, err
	}
	if info.Size() > maxArchiveSize {
		return nil, errors.New("пак больше 2 ГиБ")
	}
	z, err := zip.OpenReader(filename)
	// Older packages can have backslashes. ZIP names are lookup keys only,
	// never file paths. File creation always uses our own opaque IDs.
	if err != nil && !errors.Is(err, zip.ErrInsecurePath) {
		return nil, errors.New("не удалось открыть архив, выберите неповреждённый файл .siq")
	}
	a := &Archive{z: z, media: make(map[string]*asset)}
	if err := a.parse(); err != nil {
		a.Close()
		return nil, err
	}
	if len(a.media) > 0 {
		a.dir, err = os.MkdirTemp("", "siq-media-")
		if err != nil {
			a.Close()
			return nil, fmt.Errorf("не удалось создать папку для медиа: %w", err)
		}
	}
	return a, nil
}

func (a *Archive) parse() error {
	if len(a.z.File) > maxEntries {
		return errors.New("в архиве более 20 000 файлов")
	}
	var total uint64
	var main *zip.File
	for _, f := range a.z.File {
		if f.UncompressedSize64 > maxEntrySize {
			return errors.New("внутри архива есть файл размером более 1 ГиБ")
		}
		total += f.UncompressedSize64
		if total > maxExpandedSize {
			return errors.New("распакованный архив больше 6 ГиБ")
		}
		if len(f.Name) > 4096 {
			return errors.New("слишком длинное имя файла в архиве")
		}
		name := slash(f.Name)
		if strings.EqualFold(path.Base(name), "content.xml") && (main == nil || !strings.Contains(name, "/")) {
			main = f
		}
	}
	if main == nil {
		return errors.New("в архиве нет content.xml с вопросами")
	}
	var data document
	if err := readXML(main, &data); err != nil {
		return fmt.Errorf("не удалось прочитать content.xml: %w", err)
	}
	dir, _ := path.Split(slash(main.Name))
	p := importer{
		files:  indexFiles(a.z.File, dir),
		assets: a.media,
		ids:    make(map[*zip.File]string),
	}
	p.resolveReferences(&data)
	a.Package = p.convert(data)
	if len(a.Package.Rounds) == 0 {
		return errors.New("в паке нет доступных вопросов")
	}
	return nil
}

// Open returns a separate seekable reader for each client, suitable for HTTP
// range requests. The second return value is the original display filename.
func (a *Archive) Open(id string) (io.ReadSeekCloser, string, error) {
	a.mu.RLock()
	defer a.mu.RUnlock()
	if a.z == nil {
		return nil, "", os.ErrClosed
	}
	m := a.media[id]
	if m == nil {
		return nil, "", os.ErrNotExist
	}
	if m.inline != "" {
		return inlineReader{strings.NewReader(m.inline)}, m.name, nil
	}
	file, err := m.open(filepath.Join(a.dir, id))
	if err != nil {
		return nil, "", err
	}
	return file, m.name, nil
}

func (m *asset) open(filename string) (*os.File, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.ready {
		if err := m.extract(filename); err != nil {
			return nil, err
		}
		m.ready = true
	}
	return os.Open(filename)
}

type inlineReader struct{ *strings.Reader }

func (inlineReader) Close() error { return nil }

func (m *asset) extract(filename string) error {
	in, err := m.entry.Open()
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(filename, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0600)
	if err != nil {
		return err
	}
	// Read one byte past the declared size to reach EOF and verify the CRC.
	size := int64(m.entry.UncompressedSize64)
	n, copyErr := io.Copy(out, io.LimitReader(in, size+1))
	closeErr := out.Close()
	if n != size || copyErr != nil || closeErr != nil {
		os.Remove(filename)
		return errors.Join(copyErr, closeErr, errors.New("не удалось извлечь медиафайл"))
	}
	return nil
}

// Close is safe to call more than once.
func (a *Archive) Close() error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.z == nil {
		return nil
	}
	err := a.z.Close()
	a.z = nil
	if a.dir != "" {
		err = errors.Join(err, os.RemoveAll(a.dir))
	}
	return err
}

func newID() string {
	var key [16]byte
	rand.Read(key[:])
	return hex.EncodeToString(key[:])
}

func (p *importer) mediaID(f *zip.File, name string) string {
	if id, ok := p.ids[f]; ok {
		return id
	}
	if f.Flags&1 != 0 || (f.Method != zip.Store && f.Method != zip.Deflate) {
		p.warn("Файл «%s» зашифрован или сжат неподдерживаемым способом.", path.Base(name))
		return ""
	}
	id := newID()
	p.ids[f] = id
	p.assets[id] = &asset{entry: f, name: path.Base(name)}
	return id
}
