package game_test

import (
	"slices"
	"testing"
	"time"

	"quizlan/internal/game"
	"quizlan/internal/model"
)

func TestChooserLeavingKeepsConcurrentCommands(t *testing.T) {
	for _, tc := range []struct {
		phase, kind string
		command     game.Command
	}{
		{"read", "simple", game.Command{Action: "falseStart"}},
		{"buzz", "simple", game.Command{Action: "buzz"}},
		{"answer", "simple", game.Command{Action: "submit", Text: "4"}},
		{"bet", "stakeAll", game.Command{Action: "bet", Amount: 10}},
		{"write", "forAll", game.Command{Action: "submit", Text: "4"}},
	} {
		t.Run(tc.phase, func(t *testing.T) {
			r := room(t, "a", "b", "c")
			r.load(round(model.Question{Type: tc.kind, Price: 200, Content: []model.Item{{Type: "text", Text: "2+2?"}}}))
			r.do("host", "start")
			r.do("a", "pick")
			if tc.phase != "read" && tc.phase != "bet" {
				r.elapse("read")
			}
			switch tc.phase {
			case "buzz":
				r.do("a", "buzz")
				r.do("host", "wrong")
			case "answer":
				r.do("b", "buzz")
			}

			before := r.phase(tc.phase)
			cmd := tc.command
			cmd.Turn = before.Turn
			if before.Chooser != "a" || !slices.Contains(r.View("b").Actions, cmd.Action) {
				t.Fatal("expected a to choose and b to have an action in flight")
			}
			r.now = r.now.Add(500 * time.Millisecond)
			r.Leave("a")
			after := r.phase(tc.phase)
			if after.Chooser != "b" || after.Deadline != before.Deadline {
				t.Fatal("expected a new chooser with the same deadline")
			}
			if err := r.Apply("b", cmd, r.now); err != nil {
				t.Fatalf("rejected in-flight %s: %v", cmd.Action, err)
			}
			if tc.phase == "buzz" {
				r.reject("c", cmd)
				if r.phase("answer").Question.Active != "b" {
					t.Fatal("first buzz lost the race")
				}
			}
		})
	}
}

func TestChooserLeavingInvalidatesChoice(t *testing.T) {
	r := room(t, "a", "b", "c")
	r.load(round(model.Question{Type: "secret", Price: 100}))
	r.do("host", "start")
	pick := game.Command{Action: "pick", Turn: r.phase("board").Turn}
	r.Leave("a")
	r.reject("host", pick)
	r.do("b", "pick")
	give := game.Command{Action: "give", Player: "c", Turn: r.phase("give").Turn}
	r.Leave("b")
	r.reject("host", give)
	r.do("c", "give", game.Command{Player: "c"})
}

func TestBuzzAttemptBelongsToOriginalSeat(t *testing.T) {
	r := room(t, "a", "b")
	q := model.Question{Price: 200, Content: []model.Item{{Type: "text", Text: "2+2?"}}}
	r.load(round(q, q))
	r.do("host", "start")
	r.do("a", "pick")
	r.join("late", "player")
	r.reject("late", game.Command{Action: "falseStart"})
	r.elapse("read")
	r.reject("late", game.Command{Action: "buzz"})
	r.do("a", "buzz")
	r.SetOnline("b", false)
	r.do("host", "wrong")
	r.phase("buzz")
	r.SetOnline("a", false)
	r.SetOnline("a", true)
	r.reject("a", game.Command{Action: "buzz"})
	r.Leave("a")
	if err := r.Join("again", "a", "player"); err != nil {
		t.Fatal(err)
	}
	r.reject("again", game.Command{Action: "buzz"})
	r.SetOnline("b", true)
	r.do("b", "buzz")
	r.do("host", "retry")
	r.reject("again", game.Command{Action: "buzz"})
	r.do("b", "buzz")
	r.do("host", "wrong")
	r.phase("reveal")

	r.do("host", "next")
	r.do("host", "pick", game.Command{Question: 1})
	r.elapse("read")
	r.do("again", "buzz")
}

func TestLastBuzzCandidateLeaves(t *testing.T) {
	r := room(t, "a", "b")
	r.load(round(model.Question{Price: 100}))
	settings := r.View("host").Settings
	settings.BuzzTime = 0
	r.do("host", "settings", game.Command{Settings: &settings})
	r.do("host", "start")
	r.do("a", "pick")
	r.do("a", "buzz")
	r.do("host", "wrong")
	r.join("late", "player")
	r.phase("buzz")
	r.Leave("b")
	r.phase("reveal")
}
