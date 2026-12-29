package game_test

import (
	"testing"
	"time"

	"quizlan/internal/game"
	"quizlan/internal/model"
)

func TestUndoAfterRevealOnlyRejudgesOriginalAnswer(t *testing.T) {
	r := room(t, "a", "b")
	r.load(round(model.Question{Price: 100, Right: []string{"А"}}, model.Question{Price: 200}))
	r.do("host", "start")
	r.do("a", "pick")
	r.do("b", "buzz")
	r.do("b", "submit", game.Command{Text: "Б"})
	r.do("host", "correct")
	r.score("b", 100)
	if r.phase("reveal").Chooser != "b" || r.View("a").Question.Right[0] != "А" {
		t.Fatal("expected a public answer and a new chooser")
	}

	for _, action := range []string{"wrong", "wrong", "correct"} {
		r.do("host", "undo")
		r.score("b", 0)
		if r.phase("answer").Question.Active != "b" || r.player("b", "host").Answer != "Б" {
			t.Fatal("undo lost the original answer")
		}
		r.reject("host", game.Command{Action: "retry"})
		r.reject("b", game.Command{Action: "submit", Text: "А"})
		r.do("host", action)
		s := r.phase("reveal")
		r.reject("a", game.Command{Action: "buzz"})
		if action == "wrong" {
			r.score("b", -100)
			if s.Chooser != "a" {
				t.Fatal("wrong ruling did not restore the original chooser")
			}
		} else {
			r.score("b", 100)
		}
		r.do("host", "next")
		r.phase("board")
	}

	r.do("host", "back")
	r.score("b", 0)
	r.do("a", "pick")
	r.do("b", "buzz")
	r.do("host", "retry")
	r.do("a", "buzz")
	r.do("a", "submit", game.Command{Text: "А"})
}

func TestUndoAfterRevealClosesOralAnswer(t *testing.T) {
	for _, tc := range []struct {
		name    string
		kind    string
		seconds int
	}{
		{"timed", "simple", 10},
		{"untimed", "simple", 0},
		{"direct", "forYourself", 10},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := room(t, "a", "b")
			r.load(round(model.Question{Type: tc.kind, Price: 100, Right: []string{"А"}}))
			settings := r.View("host").Settings
			settings.AnswerTime = tc.seconds
			r.do("host", "settings", game.Command{Settings: &settings})
			r.do("host", "start")
			r.do("a", "pick")
			if tc.kind == "simple" {
				r.do("a", "buzz")
			}
			r.do("host", "correct")
			r.do("host", "undo")
			if r.phase("answer").Deadline != 0 || r.Tick(r.now.Add(time.Minute)) {
				t.Fatal("undo restarted the answer timer")
			}
			r.reject("a", game.Command{Action: "submit", Text: "А"})
			r.Leave("a")
			r.phase("reveal")
			r.reject("b", game.Command{Action: "buzz"})
		})
	}
}

func TestUndoBeforeAndAfterBuzzTimeout(t *testing.T) {
	r := room(t, "a", "b")
	r.load(round(model.Question{Price: 100, Right: []string{"А"}}))
	r.do("host", "start")
	r.do("a", "pick")
	r.do("a", "buzz")
	deadline := r.phase("answer").Deadline
	r.do("host", "wrong")
	r.do("b", "buzz")
	r.do("host", "undo")
	if s := r.phase("answer"); s.Question.Active != "a" || s.Deadline != deadline {
		t.Fatal("undo before reveal did not restore the answering turn")
	}
	r.do("a", "submit", game.Command{Text: "Б"})
	r.do("host", "wrong")
	r.now = time.UnixMilli(r.phase("buzz").Deadline)
	r.Tick(r.now)
	r.phase("reveal")
	r.do("host", "undo")
	r.do("host", "wrong")
	r.phase("reveal")
	r.reject("b", game.Command{Action: "buzz"})
	r.score("a", -100)
}

func TestUndoKeepsFalseStartAfterPause(t *testing.T) {
	r := room(t, "a", "b")
	r.load(round(model.Question{Content: []model.Item{{Type: "text", Text: "Кто?"}}}))
	r.do("host", "start")
	r.do("host", "pick")
	r.do("a", "falseStart")
	r.elapse("read")
	r.do("b", "buzz")
	r.do("host", "wrong")
	r.do("host", "pause")
	r.now = r.now.Add(time.Minute)
	r.do("host", "resume")

	until := r.player("a", "a").FalseStartUntil
	r.reject("a", game.Command{Action: "buzz"})
	r.do("host", "undo")
	r.do("host", "wrong")
	if got := r.player("a", "a").FalseStartUntil; got != until {
		t.Fatalf("undo moved the false start deadline from %d to %d", until, got)
	}
	r.reject("a", game.Command{Action: "buzz"})
	r.now = time.UnixMilli(until)
	r.do("a", "buzz")
}
