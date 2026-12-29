package siq

import (
	"archive/zip"
	"bytes"
	"io"
	"testing"
)

func TestMediaReferencePriority(t *testing.T) {
	// Deliberately write the answer first. A form-style '+' substitution
	// must not take precedence over a URI-encoded space in a later entry.
	var buf bytes.Buffer
	writer := zip.NewWriter(&buf)
	for _, file := range []struct{ name, data string }{
		{"Images/bird+1.jpg", "answer"},
		{"Images/bird%201.jpg", "question"},
		{"Images/@bird.jpg", "with at"},
		{"Images/bird.jpg", "without at"},
		{"Images/old+file.jpg", "legacy plus"},
		{"Images/new file.jpg", "legacy space"},
		{"content.xml", `<package version="5"><rounds><round><themes><theme><questions>
			<question price="100"><scenario>
				<atom type="image">@bird 1.jpg</atom><atom type="marker"/><atom type="image">@bird+1.jpg</atom>
			</scenario></question>
			<question price="200"><params><param name="question" type="content">
				<item type="image" isRef="True">@bird.jpg</item>
				<item type="image" isRef="True">bird.jpg</item>
				<item type="image" isRef="True">bird 1.jpg</item>
				<item type="image" isRef="True">bird%2B1.jpg</item>
				<item type="image" isRef="True">old file.jpg</item>
				<item type="image" isRef="True">@new+file.jpg</item>
			</param></params></question>
		</questions></theme></themes></round></rounds></package>`},
	} {
		part, err := writer.Create(file.name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := io.WriteString(part, file.data); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	a, err := Open(writePack(t, buf.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	if len(a.Package.Warnings) > 0 {
		t.Fatal(a.Package.Warnings)
	}
	qs := a.Package.Rounds[0].Themes[0].Questions
	if qs[0].Content[0].MediaID != qs[1].Content[2].MediaID || qs[0].Answer[0].MediaID != qs[1].Content[3].MediaID {
		t.Fatal("legacy and SIQ 5 media references disagree")
	}
	for i, want := range []string{"with at", "without at", "question", "answer", "legacy plus", "legacy space"} {
		if data, _ := media(t, a, qs[1].Content[i].MediaID); data != want {
			t.Errorf("item %d: got %q, want %q", i, data, want)
		}
	}
}

func TestInlineEventHTML(t *testing.T) {
	for _, markup := range []string{
		`<button onclick="this.textContent='5'">3+2?</button>`,
		`<select onChange = 'showAnswer()'></select>`,
	} {
		if !activeHTML([]byte(markup)) {
			t.Errorf("missed event handler in %s", markup)
		}
	}
	if activeHTML([]byte("<p>Что означает onclick?</p>")) {
		t.Fatal("plain text misclassified as interactive")
	}
}
