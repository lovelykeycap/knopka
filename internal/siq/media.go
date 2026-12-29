package siq

import (
	"archive/zip"
	"bytes"
	"io"
	"math"
	"net/url"
	"path"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"golang.org/x/text/encoding/charmap"
	"golang.org/x/text/unicode/norm"

	"quizlan/internal/model"
)

func slash(s string) string {
	return strings.TrimPrefix(strings.ReplaceAll(s, "\\", "/"), "./")
}

// Old .NET packages may URI-escape the archive entry, the XML reference,
// or both. Preserve literal "+" and prefer exact matches before aliases.
func aliases(s string) []string {
	names := []string{s}
	for i := 0; i < 2; i++ {
		decoded, err := url.PathUnescape(s)
		if err != nil || decoded == s {
			break
		}
		names = append(names, decoded)
		s = decoded
	}
	return names
}

type fileIndex struct {
	exact, folded map[string]*zip.File
}

func indexFiles(files []*zip.File, prefix string) fileIndex {
	index := fileIndex{make(map[string]*zip.File), make(map[string]*zip.File)}
	// Register all literal names before URI-decoded aliases.
	for _, f := range files {
		if f.Mode().IsRegular() && utf8.ValidString(f.Name) {
			index.add(strings.TrimPrefix(slash(f.Name), prefix), f)
		}
	}
	for _, f := range files {
		if !f.Mode().IsRegular() {
			continue
		}
		name := strings.TrimPrefix(slash(f.Name), prefix)
		for i, alias := range aliases(name) {
			if utf8.ValidString(alias) {
				if i != 0 {
					index.add(alias, f)
				}
				continue
			}
			// Some old Windows ZIP writers omit the UTF-8 flag.
			for _, charset := range []*charmap.Charmap{charmap.CodePage866, charmap.Windows1251} {
				if decoded, err := charset.NewDecoder().String(alias); err == nil {
					index.add(decoded, f)
				}
			}
		}
	}
	return index
}

func (index fileIndex) add(name string, f *zip.File) {
	name = norm.NFC.String(name)
	key := strings.ToLower(name)
	if index.exact[name] == nil {
		index.exact[name] = f
	}
	if index.folded[key] == nil {
		index.folded[key] = f
	}
}

func (index fileIndex) lookup(name string) *zip.File {
	name = norm.NFC.String(name)
	if f := index.exact[name]; f != nil {
		return f
	}
	return index.folded[strings.ToLower(name)]
}

// A plus is literal in a URI path. Try the old form-style substitution
// only after normal lookups, so "a+b" can never shadow "a%20b" in a ZIP.
func mediaNames(ref string) []string {
	names := aliases(strings.TrimPrefix(slash(ref), "/"))
	for _, name := range names {
		if strings.Contains(name, "+") {
			names = append(names, strings.ReplaceAll(name, "+", " "))
		}
		if strings.Contains(name, " ") {
			names = append(names, strings.ReplaceAll(name, " ", "+"))
		}
	}
	return names
}

func (p *importer) localMedia(folder, ref string) string {
	names := mediaNames(ref)
	if strings.HasPrefix(ref, "@") {
		// Some migrated packs kept the legacy marker alongside isRef.
		names = append(names, mediaNames(ref[1:])...)
	}
	for _, name := range names {
		key := folder + "/" + name
		if f := p.files.lookup(key); f != nil {
			return p.mediaID(f, name)
		}
		if strings.HasPrefix(strings.ToLower(name), strings.ToLower(folder)+"/") {
			if f := p.files.lookup(name); f != nil {
				return p.mediaID(f, name)
			}
		}
	}
	p.warn("В паке не найден файл «%s».", path.Base(slash(ref)))
	return ""
}

var mediaFolders = map[string]string{
	"image": "Images", "audio": "Audio", "video": "Video", "html": "Html",
}

// Normalize a single question or answer fragment. Broken links get a visible
// substitute in addition to the pre-game diagnostic for the host.
func (p *importer) fragment(raw item) model.Item {
	legacyTime, _ := strconv.ParseFloat(strings.TrimSpace(raw.Time), 64)
	out := model.Item{
		Type:      lower(raw.Type),
		Placement: lower(raw.Placement),
		Duration:  seconds(first(raw.Duration, raw.Time)),
		Wait:      lower(raw.Wait) != "false" && strings.TrimSpace(raw.Wait) != "0" && legacyTime != -1,
	}
	if out.Placement == "" {
		out.Placement = "screen"
	}
	switch out.Type {
	case "":
		out.Type = "text"
	case "oral", "say", "replic":
		out.Type, out.Placement = "text", "replic"
	case "voice", "sound":
		out.Type, out.Placement = "audio", "background"
	}
	value := strings.TrimSpace(raw.Value)
	if out.Type == "text" || value == "" {
		out.Type = "text"
		out.Text = value
		return out
	}
	if out.Type == "html" && strings.HasPrefix(value, "<") {
		// Serve through the same sandboxed endpoint as archived HTML.
		out.MediaID = newID()
		out.Interactive = len(value) > maxHTMLScan || activeHTML([]byte(value))
		p.assets[out.MediaID] = &asset{name: "inline.html", kind: "html", inline: `<meta charset="utf-8">` + value}
		return out
	}
	folder, ok := mediaFolders[out.Type]
	if !ok {
		p.warn("Неизвестный тип фрагмента «%s». Показан текст.", out.Type)
		out.Type, out.Text = "text", value
		return out
	}
	ref := value
	if !yes(raw.Ref) {
		ref = strings.TrimPrefix(value, "@")
	}
	remote, err := url.Parse(value)
	if err == nil && remote.Host != "" && (remote.Scheme == "https" || remote.Scheme == "http") && !yes(raw.Ref) {
		if out.Type == "html" || remote.User != nil {
			p.warn("Внешняя HTML-страница или ссылка с логином пропущена.")
			out.Type, out.Text = "text", "Внешняя ссылка недоступна"
			return out
		}
		p.warn("В паке есть внешние медиа. Для них потребуется доступ к сети.")
		out.MediaID = remote.String()
		return out
	}
	out.MediaID = p.localMedia(folder, ref)
	if out.MediaID == "" {
		out.Type, out.Text = "text", "Медиафайл недоступен"
	} else {
		asset := p.assets[out.MediaID]
		asset.kind = out.Type
		if out.Type == "html" {
			if asset.interactive == nil {
				active := p.scanHTML(asset.entry)
				asset.interactive = &active
			}
			out.Interactive = *asset.interactive
		}
	}
	return out
}

const maxHTMLScan = 256 << 10

// This hint selects the player UI. It is never authorization to run scripts.
func (p *importer) scanHTML(file *zip.File) bool {
	if file == nil || file.UncompressedSize64 > maxHTMLScan {
		return true
	}
	p.htmlBytes += int64(file.UncompressedSize64)
	if p.htmlBytes > maxXMLSize {
		return true
	}
	in, err := file.Open()
	if err != nil {
		return true
	}
	defer in.Close()
	data, err := io.ReadAll(io.LimitReader(in, maxHTMLScan+1))
	return err != nil || len(data) > maxHTMLScan || activeHTML(data)
}

var inlineEvent = regexp.MustCompile(`\son[a-z]+\s*=`)

func activeHTML(data []byte) bool {
	lowercase := bytes.ToLower(data)
	return bytes.Contains(lowercase, []byte("<script")) || bytes.Contains(lowercase, []byte("data-si=")) ||
		inlineEvent.Match(lowercase)
}

func seconds(s string) int {
	// v4 atom time is in seconds, v5 duration is a TimeSpan (hh:mm:ss.fff).
	var total float64
	for part := range strings.SplitSeq(strings.Replace(s, ",", ".", 1), ":") {
		n, err := strconv.ParseFloat(part, 64)
		if err != nil || n < 0 || math.IsNaN(n) || math.IsInf(n, 0) {
			return 0
		}
		total = total*60 + n
	}
	if total > 86400 {
		return 0
	}
	return int(math.Ceil(total))
}
