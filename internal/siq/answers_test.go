package siq

import (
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
