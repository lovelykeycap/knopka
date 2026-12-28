package siq

import (
	"archive/zip"
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"golang.org/x/text/encoding/charmap"
	"golang.org/x/text/encoding/unicode"
)

// All packages are generated from small original XML fixtures at test time.
func zipFile(t *testing.T, files map[string]string) string {
	t.Helper()
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	for name, content := range files {
		part, err := w.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := io.WriteString(part, content); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return writePack(t, buf.Bytes())
}

func writePack(t *testing.T, b []byte) string {
	t.Helper()
	filename := filepath.Join(t.TempDir(), "sample.siq")
	if err := os.WriteFile(filename, b, 0600); err != nil {
		t.Fatal(err)
	}
	return filename
}

func load(t *testing.T, files map[string]string) *Archive {
	t.Helper()
	a, err := Open(zipFile(t, files))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := a.Close(); err != nil {
			t.Error(err)
		}
	})
	return a
}

func media(t *testing.T, a *Archive, id string) (string, string) {
	t.Helper()
	f, name, err := a.Open(id)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	data, err := io.ReadAll(f)
	if err != nil {
		t.Fatal(err)
	}
	return string(data), name
}

func TestLegacyScenario(t *testing.T) {
	a := load(t, map[string]string{
		"content.xml": `<?xml version="1.0" encoding="utf-8"?>
		<package xmlns="urn:old" name="Сад" version="4">
			<info><authors><author>@author-id</author></authors><comments>Разминка</comments></info>
			<rounds><round name="Первый" type="standart"><themes><theme name="Птицы">
			<info><sources><source>@book#с. 13</source></sources></info>
			<questions>
				<question price="-1" />
				<question price="300">
					<info><comments>Комментарий к ответу</comments></info>
					<type name="bagcat"><param name="self">true</param>
						<param name="cost">[100;500]/100</param>
						<param name="theme">Ночные птицы</param><param name="knows">before</param>
					</type>
					<scenario>
						<atom type="oral">Прочитайте загадку</atom>
						<atom time="-1" type="voice">@файл 1.wav</atom>
						<atom time="2.4"><![CDATA[Кто это?]]></atom>
						<atom type="marker" />
						<atom type="image">@bird+2.jpg</atom>
					</scenario>
					<right><answer>Филин</answer><answer>Сова</answer></right>
					<wrong><answer>Сыч</answer></wrong>
				</question>
			</questions></theme></themes></round></rounds>
		</package>`,
		"Texts/authors.xml":                      `<Authors><Author id="author-id"><Name>Ирина</Name><Surname>Борова</Surname></Author></Authors>`,
		"Texts/sources.xml":                      `<Sources><Source id="book"><Author>М. Дубов</Author><Title>Атлас</Title><Year>2022</Year></Source></Sources>`,
		"Audio/%D1%84%D0%B0%D0%B9%D0%BB%201.wav": "mock sound",
		"images/bird+2.JPG":                      "plus",
		"images/bird 2.JPG":                      "space",
	})
	p := a.Package
	if p.Name != "Сад" || p.Author != "Ирина Борова" || p.Comments != "Разминка" || len(p.Warnings) != 0 {
		t.Fatalf("metadata: %+v", p)
	}
	row := p.Rounds[0].Themes[0]
	if row.Questions[0].Price != -1 {
		t.Fatal("lost unavailable cell")
	}
	q := row.Questions[1]
	if q.Price != 300 || q.Type != "secretPublicPrice" || !q.Self || q.Min != 100 || q.Max != 500 || q.Step != 100 || q.Theme != "Ночные птицы" {
		t.Fatalf("legacy secret: %+v", q)
	}
	if strings.Join(q.Right, ",") != "Филин,Сова" || q.Wrong[0] != "Сыч" || !strings.Contains(q.Comments, "Атлас, 2022, с. 13") {
		t.Fatalf("answers: %+v", q)
	}
	if len(q.Content) != 3 || len(q.Answer) != 1 || q.Content[0].Placement != "replic" || q.Content[2].Duration != 3 || !q.Content[2].Wait {
		t.Fatalf("legacy scenario: %+v", q)
	}
	if voice := q.Content[1]; voice.Type != "audio" || voice.Wait || voice.Placement != "background" {
		t.Fatalf("legacy voice: %+v", voice)
	}
	if data, name := media(t, a, q.Content[1].MediaID); data != "mock sound" || name != "файл 1.wav" {
		t.Fatalf("audio: %q, %q", data, name)
	}
	if data, _ := media(t, a, q.Answer[0].MediaID); data != "plus" {
		t.Fatalf("expected literal +, got %q", data)
	}
}

func TestV5Parameters(t *testing.T) {
	a := load(t, map[string]string{
		"set/CONTENT.XML": `<package version="5.0" xmlns="https://github.com/VladimirKhil/SI/blob/master/assets/siq_5.xsd" name="Проба"
			logo="@cover.jpg" restriction="12+" date="2026" difficulty="3" language="ru-RU">
			<tags><tag> Погода </tag><tag/><tag>Природа</tag></tags>
			<info><authors><author>@writer</author></authors></info>
			<global><Authors><Author id="writer"><Name>Тест</Name></Author></Authors>
				<Sources id="src"><Title>Книга</Title></Sources></global>
			<rounds><round name="Основной"><themes><theme name="Погода"><questions>
				<question price="200" type="secret">
					<info><showmanComments>Пауза</showmanComments><sources><source>@src</source></sources></info>
					<params>
						<param name="price" type="numberSet"><numberSet minimum="200" maximum="600" step="50"/></param>
						<param name="self">true</param>
						<param name="selectionMode">exceptCurrent</param>
						<param name="theme">Гроза</param>
						<param name="question" type="content">
							<item placement="replic">Сейчас смотрим</item>
							<item type="image" isRef="true" waitForFinish="false">фото%25201.png</item>
							<item type="video" isRef="true" duration="00:01:02">1.mp4</item>
						</param>
						<param name="answerType">select</param>
						<param name="answerDuration">14</param>
						<param name="answerOptions" type="group">
							<param name="A" type="content"><item>Снег</item></param>
							<param name="B" type="content"><item>Дождь</item></param>
						</param>
						<param name="answer" type="content"><item type="html" isRef="true">page.html</item>
							<item type="html"><![CDATA[<b>Дождь</b>]]></item>
						</param>
					</params>
					<right><answer>B</answer></right>
				</question>
			</questions></theme></themes></round>
			<round type="final"><themes><theme name="Финал"><questions>
				<question price="0"><params><param name="question" type="content"><item>Финальный вопрос</item></param></params></question>
			</questions></theme></themes></round></rounds>
		</package>`,
		"set/Images/фото 1.png": "mock image",
		"set/Images/cover.jpg":  "mock cover",
		"set/Video/1.mp4":       "mock video",
		"set/Html/page.html":    "<p>Пример</p>",
	})
	p := a.Package
	if p.Author != "Тест" || len(p.Warnings) > 0 {
		t.Fatalf("global: %+v", p)
	}
	if p.Restriction != "12+" || p.Difficulty != "3" || p.Date != "2026" || p.Language != "ru-RU" || strings.Join(p.Tags, ",") != "Погода,Природа" {
		t.Fatalf("metadata: %+v", p)
	}
	if data, _ := media(t, a, p.Logo); data != "mock cover" || strings.Contains(p.Logo, "cover") {
		t.Fatal("package cover is not an opaque media reference")
	}
	q := p.Rounds[0].Themes[0].Questions[0]
	if q.Type != "secret" || q.Self || q.Min != 200 || q.Max != 600 || q.Step != 50 || q.ShowmanComments != "Пауза" || !strings.Contains(q.Comments, "Книга") {
		t.Fatalf("v5 secret: %+v", q)
	}
	if len(q.Content) != 3 || q.Content[0].Placement != "replic" || q.Content[1].Wait || q.Content[2].Duration != 62 || !q.Content[2].Wait {
		t.Fatalf("v5 content: %+v", q)
	}
	if q.AnswerType != "select" || q.AnswerDuration != 14 || len(q.AnswerOptions) != 2 || q.AnswerOptions[0].Key != "A" || q.AnswerOptions[1].Text != "Дождь" || q.Right[0] != "B. Дождь" {
		t.Fatalf("v5 options: %+v", q)
	}
	if data, _ := media(t, a, q.Content[1].MediaID); data != "mock image" {
		t.Fatal(data)
	}
	if data, _ := media(t, a, q.Content[2].MediaID); data != "mock video" {
		t.Fatal(data)
	}
	if data, _ := media(t, a, q.Answer[0].MediaID); data != "<p>Пример</p>" {
		t.Fatal(data)
	}
	if data, name := media(t, a, q.Answer[1].MediaID); !strings.Contains(data, "<b>Дождь</b>") || !strings.HasSuffix(name, ".html") {
		t.Fatal(name, data)
	}
	if !p.Rounds[1].Final || p.Rounds[1].Themes[0].Questions[0].Type != "stakeAll" {
		t.Fatal("final round lost")
	}
}

const oneQuestion = `<package version="3.1" name="Проверка"><rounds><round><themes><theme><questions>
	<question price="100"><scenario><atom type="image">@ёж.jpg</atom><atom type="image">@ёж.jpg</atom></scenario></question>
</questions></theme></themes></round></rounds></package>`

func TestEncodings(t *testing.T) {
	cp, err := charmap.Windows1251.NewEncoder().String(`<?xml version="1.0" encoding="windows-1251"?>` + oneQuestion)
	if err != nil {
		t.Fatal(err)
	}
	le, err := unicode.UTF16(unicode.LittleEndian, unicode.UseBOM).NewEncoder().String(`<?xml version="1.0" encoding="utf-16"?>` + oneQuestion)
	if err != nil {
		t.Fatal(err)
	}
	name, err := charmap.CodePage866.NewEncoder().String("Images/ёж.jpg")
	if err != nil {
		t.Fatal(err)
	}
	for _, data := range []string{"\xef\xbb\xbf" + oneQuestion, cp, le} {
		a := load(t, map[string]string{"content.xml": data, name: "media"})
		if p := a.Package; p.Name != "Проверка" || len(p.Warnings) > 0 {
			t.Fatalf("encoding: %+v", p)
		}
	}
}

func TestConcurrentMediaAccessAndCleanup(t *testing.T) {
	a := load(t, map[string]string{"content.xml": oneQuestion, "Images/е\u0308ж.jpg": "123456789"})
	items := a.Package.Rounds[0].Themes[0].Questions[0].Content
	id := items[0].MediaID
	if id == "" || id != items[1].MediaID {
		t.Fatalf("media identity: %+v", items)
	}
	if _, _, err := a.Open("../content.xml"); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("unexpected path lookup: %v", err)
	}
	before, _ := os.ReadDir(a.dir)
	if len(before) != 0 {
		t.Error("eager extraction")
	}
	var wg sync.WaitGroup
	for offset := range 8 {
		wg.Go(func() {
			f, _, err := a.Open(id)
			if err != nil {
				t.Error(err)
				return
			}
			defer f.Close()
			if _, err := f.Seek(int64(offset), io.SeekStart); err != nil {
				t.Error(err)
				return
			}
			got, err := io.ReadAll(f)
			if err != nil || string(got) != "123456789"[offset:] {
				t.Errorf("seek %d: %s %v", offset, got, err)
			}
		})
	}
	wg.Wait()
	after, _ := os.ReadDir(a.dir)
	if len(after) != 1 || after[0].Name() != id {
		t.Fatal("cache should contain only one generated file")
	}
	if err := a.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(a.dir); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("temporary cache still exists")
	}
	if _, _, err := a.Open(id); !errors.Is(err, os.ErrClosed) {
		t.Fatal("open after close")
	}
}

func TestInvalidInput(t *testing.T) {
	tests := map[string]map[string]string{
		"нет content.xml":        {"empty.txt": ""},
		"не удалось прочитать":   {"content.xml": "<package>"},
		"нет доступных вопросов": {"content.xml": "<package/>"},
		"слишком сложная":        {"content.xml": "<package>" + strings.Repeat("<a>", 100) + strings.Repeat("</a>", 100) + "</package>"},
	}
	for message, files := range tests {
		if _, err := Open(zipFile(t, files)); err == nil || !strings.Contains(err.Error(), message) {
			t.Errorf("%s: %v", message, err)
		}
	}
	if _, err := Open(writePack(t, []byte("broken"))); err == nil {
		t.Error("not a ZIP")
	}
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	if _, err := w.CreateRaw(&zip.FileHeader{Name: "content.xml", UncompressedSize64: maxEntrySize + 1}); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(writePack(t, buf.Bytes())); err == nil || !strings.Contains(err.Error(), "1 ГиБ") {
		t.Fatalf("oversized entry: %v", err)
	}
}
