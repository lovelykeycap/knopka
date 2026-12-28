package siq

import (
	"strings"
	"testing"
)

func TestQuestionKindsAndPrices(t *testing.T) {
	p := &importer{}
	for _, test := range []struct {
		name, knows, want string
	}{
		{"simple", "", "simple"}, {"auction", "", "stake"}, {"sponsored", "", "noRisk"},
		{"cat", "", "secret"}, {"bagcat", "after", "secret"}, {"bagcat", "before", "secretPublicPrice"},
		{"bagcat", "never", "secretNoQuestion"}, {"stakeAll", "", "stakeAll"},
		{"forAll", "", "forAll"}, {"forYourself", "", "forYourself"},
	} {
		if got := p.kind(test.name, map[string]param{"knows": {Value: test.knows}}, false); got != test.want {
			t.Errorf("%s %s: %s", test.name, test.knows, got)
		}
	}
	for _, test := range []struct {
		raw                    param
		minimum, maximum, step int
	}{
		{param{Value: "0"}, 0, 0, 0},
		{param{Value: "300"}, 300, 300, 0},
		{param{Value: "[200;400]"}, 200, 400, 200},
		{param{Value: "[200;400]/50"}, 200, 400, 50},
		{param{Range: &numberSet{Minimum: "50"}}, 50, 50, 0},
		{param{Range: &numberSet{Minimum: "100", Maximum: "1000", Step: "100"}}, 100, 1000, 100},
	} {
		if lo, hi, step := priceRange(test.raw); lo != test.minimum || hi != test.maximum || step != test.step {
			t.Errorf("%+v => %d,%d,%d", test.raw, lo, hi, step)
		}
	}
}

func TestMixedPackageAndDiagnostics(t *testing.T) {
	a := load(t, map[string]string{"content.xml": `<package version="5"><rounds><round><themes><theme><questions>
		<question price="100" type="custom">
			<scenario><atom>Старый текст</atom><atom type="marker"/><atom>Ответ</atom></scenario>
			<params><param name="question"><item>Новый текст</item>
				<item type="image">https://example.invalid/test.png</item>
				<item type="image" isRef="true">missing.jpg</item>
				<item type="video">file:///private/movie.mp4</item>
				<item type="html">https://example.invalid/</item>
			</param></params>
			<script><step/></script>
		</question>
		<question price="200"><type name="bagcat"><param name="knows">never</param></type></question>
		<question price="300"/>
	</questions></theme></themes></round></rounds></package>`})
	qs := a.Package.Rounds[0].Themes[0].Questions
	q := qs[0]
	if q.Type != "simple" || len(q.Content) != 5 || q.Content[0].Text != "Новый текст" || q.Answer[0].Text != "Ответ" {
		t.Fatal(q)
	}
	if q.Content[1].MediaID != "https://example.invalid/test.png" {
		t.Fatal(q.Content[1])
	}
	for _, item := range q.Content[2:] {
		if item.Type != "text" || item.MediaID != "" || item.Text == "" {
			t.Fatal(item)
		}
	}
	if qs[1].Price != 200 || qs[1].Type != "secretNoQuestion" || qs[2].Price != -1 {
		t.Fatal(qs)
	}
	warnings := strings.Join(a.Package.Warnings, "\n")
	for _, keyword := range []string{"custom", "сценарий", "missing.jpg", "медиа", "HTML", "Ячейка"} {
		if !strings.Contains(warnings, keyword) {
			t.Fatalf("missing warning %q in %s", keyword, warnings)
		}
	}
}
