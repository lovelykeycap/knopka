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
		{"forAll", "", "forAll"}, {"forYourself", "", "noRisk"}, {"withButton", "", "simple"},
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
		{param{Range: &numberSet{Minimum: "100", Maximum: "200", Step: "500"}}, 100, 200, 100},
	} {
		if lo, hi, step := priceRange(test.raw); lo != test.minimum || hi != test.maximum || step != test.step {
			t.Errorf("%+v => %d,%d,%d", test.raw, lo, hi, step)
		}
	}
}

func TestFinalAndExplicitQuestionTypes(t *testing.T) {
	a := load(t, map[string]string{"content.xml": `<package version="5"><rounds>
		<round type="table"><themes><theme><questions>
			<question type="forAll" price="100"><params><param name="question"><item>А</item></param>
				<param name="completionMode">firstCorrect</param></params></question>
			<question type="forAll" price="200"><params><param name="question"><item>Б</item></param></params></question>
			<question type="forYourself" price="300"><params><param name="question"><item>В</item></param>
				<param name="completionMode">firstCorrect</param></params></question>
		</questions></theme></themes></round>
		<round type="themeList"><themes><theme><questions>
			<question price="0"><params><param name="question"><item>Г</item></param></params></question>
			<question price="0"><type name="simple"/><scenario><atom>Д</atom></scenario></question>
			<question price="100" type="simple"><params><param name="question"><item>Е</item></param></params></question>
			<question price="200" type="withButton"><params><param name="question"><item>Ж</item></param></params></question>
		</questions></theme></themes></round>
	</rounds></package>`})
	p := a.Package
	if len(p.Warnings) != 0 || p.Rounds[0].Final || !p.Rounds[1].Final {
		t.Fatal(p)
	}
	qs := p.Rounds[0].Themes[0].Questions
	if !qs[0].FirstCorrect || qs[1].FirstCorrect || qs[2].FirstCorrect || qs[2].Type != "noRisk" {
		t.Fatal(qs)
	}
	for i, want := range []string{"stakeAll", "stakeAll", "withButton", "withButton"} {
		if got := p.Rounds[1].Themes[0].Questions[i].Type; got != want {
			t.Errorf("final question %d: got %s, want %s", i, got, want)
		}
	}
}

func TestSecretPriceDefaults(t *testing.T) {
	a := load(t, map[string]string{"content.xml": `<package version="5"><rounds><round><themes><theme><questions>
		<question price="100" type="secretNoQuestion"/>
		<question price="200" type="secret"><params><param name="question"><item>А</item></param></params></question>
		<question price="300" type="secretNoQuestion"><params><param name="price" type="numberSet">
			<numberSet minimum="0" maximum="0"/></param></params></question>
		<question price="400"><type name="bagcat"><param name="knows">never</param></type></question>
		<question price="500"><type name="cat"><param name="cost">1000</param></type><scenario><atom>Б</atom></scenario></question>
	</questions></theme></themes></round></rounds></package>`})
	for i, want := range []int{0, 0, 0, 0, 1000} {
		q := a.Package.Rounds[0].Themes[0].Questions[i]
		if q.UseNominal != (i < 2) || q.Min != want || q.Max != want {
			t.Errorf("question %d: unexpected price settings %+v", i, q)
		}
	}
}

func TestEmptyItemsAndLegacyFallback(t *testing.T) {
	a := load(t, map[string]string{"content.xml": `<package version="5"><rounds><round><themes><theme><questions>
		<question price="100">
			<scenario><atom>Вопрос</atom><atom type="marker"/><atom>Ответ</atom></scenario>
			<params><param name="question"><item> </item></param><param name="answer"><item/></param></params>
		</question>
		<question price="200">
			<scenario><atom>Старое</atom><atom type="marker"/><atom time="3"/><atom>Ответ</atom></scenario>
			<params><param name="question"><item waitForFinish="false">Раз</item><item duration="00:00:10"/>
				<item waitForFinish="false">Два</item><item/><item>Три</item></param></params>
		</question>
	</questions></theme></themes></round></rounds></package>`})
	qs := a.Package.Rounds[0].Themes[0].Questions
	if len(a.Package.Warnings) != 0 || qs[0].Price < 0 || len(qs[0].Content) != 1 || qs[0].Content[0].Text != "Вопрос" ||
		len(qs[0].Answer) != 1 || qs[0].Answer[0].Text != "Ответ" {
		t.Fatal(qs[0], a.Package.Warnings)
	}
	items := qs[1].Content
	if len(items) != 4 || items[0].Wait || items[1].Duration != 10 || !items[1].Wait || !items[2].Wait ||
		items[3].Text != "Три" || len(qs[1].Answer) != 2 || qs[1].Answer[0].Duration != 3 {
		t.Fatal(qs[1])
	}
}

func TestShowmanCommentsStayPrivate(t *testing.T) {
	a := load(t, map[string]string{"content.xml": `<package version="5">
		<info><comments>Пак</comments><showmanComments>Проверить звук</showmanComments></info>
		<rounds><round><info><showmanComments>Объяснить правила</showmanComments></info>
		<themes><theme><info><comments>Тема</comments><showmanComments>Закрыть экран</showmanComments></info>
		<questions>
			<question price="100"><info><comments>Ответ</comments><showmanComments> Пауза </showmanComments></info>
				<scenario><atom>Раз</atom></scenario></question>
			<question price="200"><info><showmanComments>Проверить звук</showmanComments></info>
				<scenario><atom>Два</atom></scenario></question>
		</questions></theme></themes></round></rounds></package>`})
	row := a.Package.Rounds[0].Themes[0]
	qs := row.Questions
	const shared = "Проверить звук\nОбъяснить правила\nЗакрыть экран"
	if qs[0].ShowmanComments != shared+"\nПауза" || qs[1].ShowmanComments != shared {
		t.Fatal(qs)
	}
	if a.Package.Comments != "Пак" || row.Comments != "Тема" || qs[0].Comments != "Ответ" || qs[1].Comments != "" {
		t.Fatal("showman notes entered public comments")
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
