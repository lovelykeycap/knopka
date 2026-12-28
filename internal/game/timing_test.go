package game_test

import (
	"slices"
	"testing"
	"time"

	"quizlan/internal/game"
	"quizlan/internal/model"
)

func (r *table) elapse(phase string) {
	r.t.Helper()
	s := r.phase(phase)
	if s.Deadline <= r.now.UnixMilli() || s.Duration <= 0 {
		r.t.Fatalf("%s has no running timer", phase)
	}
	r.now = time.UnixMilli(s.Deadline)
	if !r.Tick(r.now) || r.View("host").Turn == s.Turn {
		r.t.Fatalf("%s didn't advance automatically", phase)
	}
}

func TestTimedQuestionAndAnswer(t *testing.T) {
	r := room(t, "a", "b")
	r.load(round(model.Question{Content: []model.Item{
		{Type: "text", Text: "Раз", Wait: true},
		{Type: "text", Text: "Один два три"},
		{Type: "video", MediaID: "test", Wait: true},
	}, Answer: []model.Item{{Type: "text", Text: "Решение", Wait: true, Duration: 2}, {Type: "audio", MediaID: "example"}}}, model.Question{}))
	r.do("host", "start")
	r.do("a", "pick")
	first := r.phase("read")
	if first.ReadingDuration != 150 || first.Duration < first.ReadingDuration {
		t.Fatal("wrong reading time")
	}
	r.elapse("read")
	if r.phase("read").Question.Part != 2 {
		t.Fatal("no second screen")
	}
	r.reject("a", game.Command{Action: "playback", Amount: 10})
	r.do("host", "playback", game.Command{Amount: 7})
	r.do("host", "playback", game.Command{Amount: 4})
	if s := r.phase("read"); s.Duration != 7500 || s.ReadingDuration != 600 {
		t.Fatalf("media and text not concurrent: %+v", s)
	}
	r.elapse("read")
	if s := r.phase("buzz"); s.Duration != 15000 || slices.Contains(s.Actions, "playback") {
		t.Fatal("double playback allowance")
	}
	r.elapse("buzz")
	if r.phase("reveal").Duration != 2000 {
		t.Fatal("explicit answer duration ignored")
	}
	r.elapse("reveal")
	r.do("host", "playback", game.Command{Amount: 20})
	if s := r.phase("reveal"); s.Question.Part != 2 || s.Duration != 20500 {
		t.Fatal("answer media was truncated")
	}
	r.elapse("reveal")
	r.phase("board")
}

func TestEarlyPressIsPrivateAndExpires(t *testing.T) {
	r := room(t, "a", "b")
	r.load(round(model.Question{Content: []model.Item{{Type: "text", Text: "Кто?"}}}))
	r.do("host", "start")
	r.do("a", "pick")
	s := r.phase("read")
	r.reject("a", game.Command{Action: "buzz"})
	r.reject("host", game.Command{Action: "falseStart"})
	r.reject("tv", game.Command{Action: "falseStart"})
	r.do("a", "falseStart")
	r.reject("a", game.Command{Action: "falseStart"})
	if r.phase("read").Turn != s.Turn || r.player("a", "a").FalseStartUntil != r.now.Add(3*time.Second).UnixMilli() {
		t.Fatal("early press changed the turn or missed the timer")
	}
	r.now = r.now.Add(500 * time.Millisecond)
	r.do("host", "pause")
	r.now = r.now.Add(time.Minute)
	if r.Tick(r.now) {
		t.Fatal("pause did not freeze the timers")
	}
	r.SetOnline("a", false)
	r.SetOnline("a", true)
	r.do("host", "resume")
	r.elapse("read")
	turn := r.phase("buzz").Turn
	r.reject("a", game.Command{Action: "buzz"})
	r.reject("b", game.Command{Action: "falseStart", Turn: s.Turn})
	if !slices.Contains(r.View("b").Actions, "buzz") {
		t.Fatal("other player blocked")
	}
	r.now = r.now.Add(1499 * time.Millisecond)
	r.reject("a", game.Command{Action: "buzz"})
	r.now = r.now.Add(time.Millisecond)
	if !r.Tick(r.now) || r.phase("buzz").Turn != turn {
		t.Fatal("personal timer did not expire independently")
	}
	r.do("a", "buzz")
	r.phase("answer")
}

func TestSkipAndTextOnlyMode(t *testing.T) {
	r := room(t, "a", "b")
	q := model.Question{Content: []model.Item{{Type: "text", Text: "Вопрос", Wait: true}, {Type: "video", MediaID: "clip"}}}
	r.load(round(q, q))
	r.do("host", "start")
	r.do("a", "pick")
	r.do("host", "next")
	r.do("b", "falseStart")
	r.do("host", "open")
	r.do("a", "buzz")
	r.do("host", "correct")
	r.do("host", "next")
	if r.player("b", "b").FalseStartUntil != 0 {
		t.Fatal("false start leaked across questions")
	}
	settings := r.phase("board").Settings
	settings.FalseStarts = "text"
	r.do("host", "settings", game.Command{Settings: &settings})
	r.do("a", "pick", game.Command{Question: 1})
	r.elapse("read")
	r.phase("buzz")
	r.do("host", "playback", game.Command{Amount: 20})
	if r.phase("buzz").Duration != 35000 {
		t.Fatal("simultaneous playback time lost")
	}
}

func TestTextOnlyModeCountsSharedPlaybackOnce(t *testing.T) {
	r := room(t, "a")
	r.load(round(model.Question{Content: []model.Item{{Type: "text", Text: "Вопрос"}, {Type: "audio", MediaID: "track"}}}))
	settings := r.View("host").Settings
	settings.FalseStarts = "text"
	r.do("host", "settings", game.Command{Settings: &settings})
	r.do("host", "start")
	r.do("a", "pick")
	r.elapse("read")
	r.do("host", "playback", game.Command{Amount: 1})
	if r.phase("buzz").Duration != 15000 {
		t.Fatal("already finished audio added to timer")
	}
	r.do("host", "playback", game.Command{Amount: 10})
	if r.phase("buzz").Duration != 23500 {
		t.Fatal("text and audio overlap counted twice")
	}
}
