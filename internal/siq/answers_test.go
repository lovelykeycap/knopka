package siq

import (
	"bytes"
	"image"
	"image/png"
	"strings"
	"testing"
)

func TestTypedQuestionParameters(t *testing.T) {
	a := load(t, map[string]string{
		"content.xml": `<package version="5"><rounds><round><themes><theme><questions>
		<question type="forAll" price="100">
			<params>
				<param name="answerType">point</param>
				<param name="answerDeviation">0.06</param>
				<param name="answerDuration">00:00:25</param>
				<param name="question"><item>Найдите город</item>
					<item placement="replic" waitForFinish="False">Уточните регион</item>
					<item type="image" isRef="True">map.jpg</item>
				</param>
			</params>
			<right><answer>0.25, 0.9, 1.5</answer></right>
		</question>
		<question type="secret" price="200">
			<params>
				<param name="question">Сколько?</param>
				<param name="selectionMode">any</param>
				<param name="price"><numberSet minimum="250" maximum="250" /></param>
				<param name="answerType">number</param>
				<param name="answerDeviation">1</param>
			</params>
			<right><answer>50</answer><answer>пятьдесят</answer></right>
		</question>
		</questions></theme></themes></round></rounds></package>`,
		"Images/map.jpg": "placeholder",
	})
	questions := a.Package.Rounds[0].Themes[0].Questions
	q := questions[0]
	if len(a.Package.Warnings) != 0 || q.Type != "forAll" || q.AnswerType != "point" || q.AnswerDuration != 25 || q.AnswerDeviation != .06 || q.Target == nil || q.Target.X != .25 || q.Target.Y != .9 || q.Target.AspectRatio != 1.5 {
		t.Fatalf("point import: %+v", q)
	}
	if len(q.Content) != 3 || !q.Content[0].Wait || q.Content[1].Wait || q.Content[1].Placement != "replic" {
		t.Fatalf("media groups: %+v", q.Content)
	}
	q = questions[1]
	if !q.Self || q.Min != 250 || q.Max != 250 || q.AnswerType != "number" || q.AnswerDeviation != 1 || len(q.Right) != 2 {
		t.Fatalf("number import: %+v", q)
	}
}

func TestInvalidPointFallback(t *testing.T) {
	for _, raw := range []string{"1", "1,0,1,1", "1,0,0", "NaN,0", "+Inf,0", "1,-1", "0,1.5", "0,0,NaN"} {
		if targetPoint(raw) != nil {
			t.Errorf("accepted invalid point %q", raw)
		}
	}
	a := load(t, map[string]string{"content.xml": `<package><rounds><round><themes><theme><questions>
		<question price="1"><params><param name="question">Где?</param><param name="answerType">point</param></params>
			<right><answer>Некорректная запись</answer></right></question>
		<question price="2"><params><param name="question">Что?</param><param name="answerType">select</param></params></question>
	</questions></theme></themes></round></rounds></package>`})
	if len(a.Package.Warnings) != 2 {
		t.Fatalf("missing diagnostics: %v", a.Package.Warnings)
	}
	for _, q := range a.Package.Rounds[0].Themes[0].Questions {
		if q.Price < 0 || q.AnswerType != "" || q.Target != nil {
			t.Fatalf("no free answer fallback: %+v", q)
		}
	}
}

func TestPointTargetsUseLastPublicImageDimensions(t *testing.T) {
	var data bytes.Buffer
	if err := png.Encode(&data, image.NewRGBA(image.Rect(0, 0, 24, 12))); err != nil {
		t.Fatal(err)
	}
	a := load(t, map[string]string{
		"Images/map.png": data.String(), "Images/logo.png": "logo",
		"content.xml": `<package version="5"><rounds><round><themes><theme><questions>
			<question price="1"><params><param name="answerType">point</param>
			<param name="question"><item type="image">@logo.png</item><item type="image">@map.png</item>
			<item type="image" placement="replic">@logo.png</item><item>Где?</item></param></params>
			<right><answer>Город</answer><answer>0.25,0.5</answer><answer>0.75,0.5</answer></right>
			</question>
			<question price="2"><params><param name="answerType">point</param>
			<param name="question"><item type="image">https://example.test/map.png</item></param></params>
			<right><answer>0.5,0.5</answer></right></question>
		</questions></theme></themes></round></rounds></package>`,
	})
	q := a.Package.Rounds[0].Themes[0].Questions
	if q[0].Target == nil || q[0].Target.X != .25 || q[0].Target.AspectRatio != 2 || len(q[0].ExtraTargets) != 1 ||
		q[0].ExtraTargets[0].X != .75 || q[0].ExtraTargets[0].AspectRatio != 2 {
		t.Fatalf("wrong point geometry: %+v", q[0])
	}
	if q[1].Target == nil || q[1].Target.AspectRatio != 1 {
		t.Fatalf("remote image should use normalized coordinates: %+v", q[1])
	}
}

func TestUnavailableAnswerControlsFallBackToText(t *testing.T) {
	a := load(t, map[string]string{
		"Images/map.png": "map",
		"content.xml": `<package version="5"><rounds><round><themes><theme><questions>
			<question price="1"><params><param name="answerType">point</param>
			<param name="question"><item type="image">@map.png</item><item type="image">@missing.png</item></param></params>
			<right><answer>0.5,0.5</answer></right></question>
			<question price="2"><params><param name="answerType">point</param>
			<param name="question"><item type="image" placement="replic">@map.png</item><item>Где?</item></param></params>
			<right><answer>0.5,0.5</answer></right></question>
			<question price="3"><params><param name="question">Что?</param>
			<param name="answerOptions"><param name="A"><item type="image">@map.png</item></param>
			<param name="A">Дубль</param><param name="B"><item type="image">@missing.png</item></param>
			</param></params></question>
		</questions></theme></themes></round></rounds></package>`,
	})
	q := a.Package.Rounds[0].Themes[0].Questions
	for _, v := range q {
		if v.AnswerType != "" || v.Target != nil || len(v.ExtraTargets) != 0 || len(v.AnswerOptions) != 0 {
			t.Fatalf("unusable answer control: %+v", v)
		}
	}
	if len(q[2].Content) != 1 || !q[2].Content[0].Wait {
		t.Fatalf("discarded choice changed the question: %+v", q[2].Content)
	}
}

func TestMultimediaChoiceItems(t *testing.T) {
	a := load(t, map[string]string{
		"Audio/a.mp3": "audio", "Images/map.png": "map",
		"content.xml": `<package version="5"><rounds><round><themes><theme><questions>
			<question price="1"><params><param name="question">Что?</param>
			<param name="answerOptions"><param name="A"><item type="audio">@a.mp3</item></param>
			<param name="B"><item type="image">@map.png</item></param></param></params>
			<right><answer>B</answer></right></question>
		</questions></theme></themes></round></rounds></package>`,
	})
	q := a.Package.Rounds[0].Themes[0].Questions[0]
	if len(q.Content) != 5 || len(q.AnswerOptions) != 2 || q.Right[0] != "B." {
		t.Fatalf("media choices: %+v", q)
	}
	for i, part := range q.Content {
		if part.Option != (i != 0) || part.Wait != (i == 4) {
			t.Fatalf("wrong option or wait flag on item %d: %+v", i, part)
		}
	}
}

func TestHTMLHintsForInlineAndArchivedContent(t *testing.T) {
	a := load(t, map[string]string{
		"content.xml": `<package><rounds><round><themes><theme><questions>
			<question price="1"><params><param name="question">
			<item type="html"><![CDATA[<b>Статика</b>]]></item>
			<item type="html"><![CDATA[<ScRiPt></ScRiPt>]]></item>
			<item type="html" isRef="True">small.html</item>
			<item type="html" isRef="True" duration="00:00:01">interactive.html</item>
			<item type="html" isRef="True">large.html</item>
			<item type="html" isRef="True">interactive.html</item>
			</param></params></question>
		</questions></theme></themes></round></rounds></package>`,
		"Html/small.html":       "<div>Статика</div>",
		"Html/interactive.html": `<div data-si="test"></div>`,
		"Html/large.html":       strings.Repeat("x", maxHTMLScan+1),
	})
	items := a.Package.Rounds[0].Themes[0].Questions[0].Content
	if len(items) != 6 || items[3].Duration != 1 || items[3].MediaID != items[5].MediaID {
		t.Fatalf("HTML import: %+v", items)
	}
	for i, active := range []bool{false, true, false, true, true, true} {
		if item := items[i]; item.Type != "html" || item.Interactive != active || item.MediaID == "" || item.Text != "" {
			t.Fatalf("HTML item %d: %+v", i, item)
		}
	}
}
