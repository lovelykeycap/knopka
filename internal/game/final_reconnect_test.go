package game_test

import (
	"testing"

	"quizlan/internal/game"
	"quizlan/internal/model"
)

func tableBeforeFinal(t *testing.T, themes ...string) table {
	t.Helper()
	r := room(t, "a", "b")
	final := model.Round{Final: true}
	for _, theme := range themes {
		final.Themes = append(final.Themes, model.Theme{Name: theme, Questions: []model.Question{{}}})
	}
	r.load(round(model.Question{}), final)
	r.do("host", "start")
	r.do("host", "score", game.Command{Player: "a", Amount: 200})
	return r
}

func TestFinalReconnectAfterLastElimination(t *testing.T) {
	r := tableBeforeFinal(t, "А", "Б")
	r.do("host", "round")
	r.SetOnline("a", false)
	r.do("host", "eliminate")
	r.phase("bet")
	r.reject("a", game.Command{Action: "bet", Amount: 1})
	r.reject("b", game.Command{Action: "bet", Amount: 1})

	r.SetOnline("a", true)
	r.score("a", 200)
	if q := r.View("a").Question; q.Min != 1 || q.Max != 200 {
		t.Fatalf("bet range after reconnect = %d..%d", q.Min, q.Max)
	}
	r.do("a", "bet", game.Command{Amount: 120})
	r.phase("write")
	r.reject("b", game.Command{Action: "submit", Text: "Ответ"})
	r.do("a", "submit", game.Command{Text: "Ответ"})
	r.do("host", "correct")
	r.phase("reveal")
	r.score("a", 320)
	r.score("b", 0)
}

func TestFinalWaitsForDisconnectedBettor(t *testing.T) {
	r := tableBeforeFinal(t, "А", "Б")
	r.do("host", "score", game.Command{Player: "b", Amount: 100})
	r.do("host", "round")
	r.do("host", "chooser", game.Command{Player: "a"})
	r.SetOnline("b", false)
	r.do("a", "eliminate")
	r.do("a", "bet", game.Command{Amount: 50})
	r.phase("bet")
	r.SetOnline("b", true)
	r.do("b", "bet", game.Command{Amount: 100})
	r.phase("write")
}

func TestFinalHostCanEliminateAndCloseWithoutConnectedFinalists(t *testing.T) {
	r := tableBeforeFinal(t, "А", "Б", "В")
	r.SetOnline("a", false)
	r.do("host", "round")
	if got := r.phase("eliminate").Chooser; got != "a" {
		t.Fatalf("initial chooser = %q, want a", got)
	}
	r.do("host", "eliminate")
	r.reject("b", game.Command{Action: "eliminate", Theme: 1})
	r.do("host", "eliminate", game.Command{Theme: 1})
	r.phase("bet")
	r.do("host", "close")
	r.phase("write")
	r.do("host", "close")
	if got := r.phase("judge").Question.Active; got != "a" {
		t.Fatalf("judging %q, want a", got)
	}
	r.do("host", "wrong")
	r.score("a", 199)
	r.do("host", "next")
	r.phase("finished")
}

func TestFinalWithoutPositiveScoresKeepsDisconnectedSeats(t *testing.T) {
	r := room(t, "a", "b", "c")
	final := round(model.Question{Type: "stakeAll", Price: 100})
	final.Final = true
	r.load(round(model.Question{}), final)
	r.do("host", "start")
	r.do("host", "score", game.Command{Player: "a", Amount: -50})
	r.do("host", "score", game.Command{Player: "c", Amount: 100})
	r.Leave("c")
	r.SetOnline("a", false)
	r.do("host", "round")
	r.join("c", "player")
	r.reject("c", game.Command{Action: "bet", Amount: 1})
	r.do("b", "bet", game.Command{Amount: 10})
	r.phase("bet")
	r.SetOnline("a", true)
	r.do("a", "bet", game.Command{Amount: 10})
	r.phase("write")
	r.reject("c", game.Command{Action: "submit", Text: "Ответ"})
}

func TestOrdinaryGroupsSkipDisconnectedPlayers(t *testing.T) {
	r := room(t, "a", "b")
	r.load(round(model.Question{Type: "forAll"}, model.Question{Type: "stakeAll", Price: 100}))
	r.do("host", "start")
	r.do("host", "score", game.Command{Player: "a", Amount: 200})
	r.SetOnline("a", false)
	r.do("host", "pick")
	r.do("b", "submit", game.Command{Text: "Ответ"})
	r.phase("judge")
	r.do("host", "correct")
	r.do("host", "next")
	r.do("host", "pick", game.Command{Question: 1})
	r.SetOnline("a", true)
	r.reject("a", game.Command{Action: "bet", Amount: 1})
	r.do("b", "bet", game.Command{Amount: 10})
	r.phase("write")
}
