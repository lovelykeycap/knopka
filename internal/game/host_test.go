package game_test

import (
	"slices"
	"testing"

	"quizlan/internal/game"
	"quizlan/internal/model"
)

func (r table) enableHost() {
	r.t.Helper()
	settings := r.View("host").Settings
	settings.HostPlays = true
	r.do("host", "settings", game.Command{Settings: &settings})
}

func (r table) hiddenKey(id string) {
	r.t.Helper()
	q := r.View(id).Question
	if q.Right != nil || q.Wrong != nil || q.Answer != nil || q.Comments != "" || q.ShowmanComments != "" {
		r.t.Fatalf("answer leaked to %s: %+v", id, q)
	}
}

func TestPlayingHostCanAnswerOnTrust(t *testing.T) {
	r := room(t, "a")
	r.load(round(model.Question{Price: 200, Right: []string{"А"}}))
	r.enableHost()
	r.do("host", "start")
	s := r.phase("board")
	if s.Solo || !s.Settings.HostPlays || s.Chooser != "host" {
		t.Fatalf("unexpected setup: %+v", s)
	}
	settings := s.Settings
	settings.HostPlays = false
	r.reject("host", game.Command{Action: "settings", Settings: &settings})
	r.do("host", "pick")
	r.hiddenKey("host")
	r.do("a", "buzz")
	r.hiddenKey("host")
	r.do("host", "wrong")
	r.do("host", "buzz")
	r.hiddenKey("host")
	r.do("host", "submit", game.Command{Text: "А"})
	r.do("host", "correct")
	r.score("host", 200)
	r.score("a", -200)
	r.do("host", "next")
	r.do("host", "reset")
	r.do("host", "settings", game.Command{Settings: &settings})
	r.do("host", "start")
	r.do("a", "pick")
	if len(r.View("host").Question.Right) == 0 || slices.Contains(r.View("host").Actions, "buzz") {
		t.Fatal("ordinary host did not regain spectator privileges")
	}
}

func TestPlayingHostCannotBuzzAfterChecking(t *testing.T) {
	r := room(t, "a", "b")
	r.load(round(model.Question{
		Price: 200, Right: []string{"А"}, Wrong: []string{"Б"},
		Comments: "Пояснение", ShowmanComments: "Подсказка",
		Answer: []model.Item{{Type: "image", MediaID: "Ответ"}},
	}))
	r.enableHost()
	r.do("host", "start")
	r.do("host", "pick")
	r.reject("host", game.Command{Action: "check"})
	r.do("a", "buzz")
	r.reject("a", game.Command{Action: "check"})
	r.hiddenKey("host")
	turn := r.View("a").Turn
	r.do("host", "check")
	r.hiddenKey("a")
	r.hiddenKey("tv")
	if q := r.phase("answer").Question; len(q.Right) == 0 || len(q.Wrong) == 0 || q.Comments == "" || q.ShowmanComments == "" {
		t.Fatalf("missing key for judge: %+v", q)
	}
	if err := r.Apply("a", game.Command{Action: "submit", Text: "Б", Turn: turn}, r.now); err != nil {
		t.Fatal("checking key blocked concurrent player input", err)
	}
	r.do("host", "wrong")
	r.score("host", 0)
	if !r.player("host", "b").Tried {
		t.Fatal("checking key should cost host their attempt")
	}
	r.reject("host", game.Command{Action: "buzz"})
	r.do("b", "buzz")
	r.do("host", "wrong")
	r.phase("reveal")
}

func TestUndoCannotRestoreHostAttemptAfterCheck(t *testing.T) {
	r := room(t, "a", "b")
	r.load(round(model.Question{Price: 200, Right: []string{"А"}}))
	r.enableHost()
	r.do("host", "start")
	r.do("host", "pick")
	r.do("a", "buzz")
	r.do("host", "wrong")
	r.do("b", "buzz")
	r.do("host", "check")
	r.do("host", "undo")
	r.do("host", "wrong")
	r.reject("host", game.Command{Action: "buzz"})
	r.do("b", "buzz")
}

func TestPlayingHostCannotSeeSecretOrOpponentsBet(t *testing.T) {
	r := room(t, "a")
	r.load(round(
		model.Question{Type: "secret", Theme: "Тайна", Min: 50, Max: 100, Right: []string{"Ответ"}},
		model.Question{Type: "stakeAll", Price: 100, Right: []string{"Другой ответ"}},
	))
	r.enableHost()
	r.do("host", "start")
	r.do("host", "pick")
	r.hiddenKey("host")
	if q := r.phase("give").Question; q.Theme != "" || q.Min != 0 || q.Max != 0 {
		t.Fatalf("secret visible before assignment: %+v", q)
	}
	r.do("host", "give", game.Command{Player: "a"})
	r.do("a", "price", game.Command{Amount: 50})
	r.do("host", "reveal")
	r.do("host", "next")
	r.do("a", "pick", game.Command{Question: 1})
	r.do("a", "bet", game.Command{Amount: 50})
	r.hiddenKey("host")
	if r.player("a", "host").Bet != nil {
		t.Fatal("host saw a sealed bet")
	}
	r.do("host", "bet", game.Command{Amount: 60})
	r.do("a", "submit", game.Command{Text: "Б"})
	r.hiddenKey("host")
	if a := r.player("a", "host"); a.Bet != nil || a.Answer != "" {
		t.Fatal("host saw private answer")
	}
	r.do("host", "submit", game.Command{Text: "А"})
	if len(r.phase("judge").Question.Right) == 0 || r.player("a", "host").Answer != "Б" {
		t.Fatal("host cannot judge answers")
	}
	r.hiddenKey("a")
	r.do("host", "correct")
	r.do("host", "wrong")
	r.score("host", 60)
	r.score("a", -50)
}

func TestSoloCheckBeforeScoring(t *testing.T) {
	r := room(t)
	r.load(round(model.Question{Price: 100, Right: []string{"Ответ"}}))
	r.do("host", "start")
	r.do("host", "pick")
	r.do("host", "buzz")
	r.hiddenKey("host")
	r.do("host", "check")
	if len(r.phase("answer").Question.Right) == 0 {
		t.Fatal("solo player cannot check their answer")
	}
	r.reject("host", game.Command{Action: "submit", Text: "Ответ"})
	r.do("host", "correct")
	r.score("host", 100)
}

func TestOnlyJudgeSeesKeyProvidedAsContent(t *testing.T) {
	r := room(t, "a")
	r.enableHost()
	r.load(round(model.Question{Type: "forAll", Answer: []model.Item{
		{Type: "text", Text: "Решение", Wait: true}, {Type: "image", MediaID: "key"},
	}}))
	r.do("host", "start")
	r.do("host", "pick")
	r.do("a", "submit", game.Command{Text: "Ответ"})
	if r.View("host").Question.KeyContent != nil {
		t.Fatal("answer visible to playing host")
	}
	r.do("host", "close")
	r.reject("host", game.Command{Action: "back"})
	if key := r.phase("judge").Question.KeyContent; len(key) != 2 || key[1].MediaID != "key" {
		t.Fatal("judge missing the answer stored in fragments")
	}
	for _, id := range []string{"a", "tv"} {
		if r.View(id).Question.KeyContent != nil {
			t.Fatalf("key exposed to %s", id)
		}
	}
}

func TestPrivateHostChecksSurviveBoardReturnPerCell(t *testing.T) {
	r := room(t, "a")
	q := model.Question{Price: 100, Right: []string{"Ответ"}}
	r.load(round(q, q))
	r.enableHost()
	r.do("host", "start")
	for i := range 2 {
		r.do("host", "pick", game.Command{Question: i})
		r.hiddenKey("host")
		r.do("host", "buzz")
		r.do("host", "retry")
		r.do("a", "buzz")
		r.do("host", "check")
		r.do("host", "back")
	}

	r.do("host", "pick")
	r.reject("host", game.Command{Action: "buzz"})
	r.hiddenKey("a")
	r.do("a", "buzz")
	r.do("host", "correct")
	r.phase("reveal")
	r.do("host", "undo")
	r.reject("host", game.Command{Action: "retry"})
	r.do("host", "back")

	// A public reveal permits a full replay of this cell only.
	r.do("host", "pick")
	r.hiddenKey("host")
	r.do("host", "buzz")
	r.do("host", "back")
	r.do("host", "pick", game.Command{Question: 1})
	r.reject("host", game.Command{Action: "buzz"})

	r.do("host", "reset")
	r.do("host", "start")
	r.do("host", "pick", game.Command{Question: 1})
	r.hiddenKey("host")
	r.do("host", "buzz")
}

func TestPrivateHostCheckClosesDirectAnswerOnReplay(t *testing.T) {
	r := room(t)
	r.load(round(model.Question{Type: "noRisk", Price: 100, Right: []string{"Ответ"}}))
	r.do("host", "start")
	r.do("host", "pick")
	r.do("host", "check")
	r.do("host", "back")
	r.do("host", "pick")
	r.reject("host", game.Command{Action: "submit", Text: "Ответ"})
}
