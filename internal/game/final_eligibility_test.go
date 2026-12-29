package game_test

import (
	"testing"
	"time"

	"quizlan/internal/game"
	"quizlan/internal/model"
)

func TestFinalEliminationUsesCorrectedScoresAndOriginalSeats(t *testing.T) {
	r := tableBeforeFinal(t, "А", "Б", "В")
	r.do("host", "round")
	r.join("late", "player")
	r.reject("host", game.Command{Action: "chooser", Player: "b"})
	r.do("host", "score", game.Command{Player: "b", Amount: 100})
	r.do("host", "score", game.Command{Player: "a", Amount: -10})
	if got := r.phase("eliminate").Chooser; got != "b" {
		t.Fatalf("chooser after score correction = %q, want b", got)
	}
	r.reject("a", game.Command{Action: "eliminate"})
	r.do("b", "eliminate")
	r.do("host", "score", game.Command{Player: "b", Amount: 0})
	r.reject("host", game.Command{Action: "chooser", Player: "late"})
	r.do("b", "eliminate", game.Command{Theme: 1})
	r.reject("late", game.Command{Action: "bet", Amount: 1})
	r.do("a", "bet", game.Command{Amount: 1})
	r.do("b", "bet", game.Command{Amount: 1})
	r.phase("write")
}

func TestFinalForAllReservesDisconnectedFinalistSeat(t *testing.T) {
	r := room(t, "a", "b")
	final := round(model.Question{Type: "forAll", Price: 500})
	final.Final = true
	r.load(round(model.Question{}), final)
	r.do("host", "start")
	r.do("host", "score", game.Command{Player: "a", Amount: 100})
	r.SetOnline("a", false)
	r.do("host", "round")
	r.phase("write")
	r.reject("b", game.Command{Action: "submit", Text: "Б"})
	r.SetOnline("a", true)
	r.do("a", "submit", game.Command{Text: "А"})
	r.do("host", "correct")
	r.phase("reveal")
	r.score("a", 600)
	r.score("b", 0)
}

func TestFinalNextQuestionDoesNotReinstateEliminatedPlayers(t *testing.T) {
	r := room(t, "a", "b")
	final := round(model.Question{}, model.Question{Price: 10})
	final.Final = true
	r.load(round(model.Question{}), final)
	r.do("host", "start")
	r.do("host", "score", game.Command{Player: "a", Amount: 100})
	r.do("host", "round")
	r.do("a", "bet", game.Command{Amount: 100})
	r.join("late", "player")
	r.do("a", "submit", game.Command{Text: "А"})
	r.do("host", "wrong")
	r.score("a", 0)
	r.do("host", "next")
	r.phase("bet")
	r.reject("b", game.Command{Action: "bet", Amount: 1})
	r.reject("late", game.Command{Action: "bet", Amount: 1})
	r.do("a", "bet", game.Command{Amount: 10})
	r.phase("write")
}

func TestFinalScoreCorrectionReopensOnlyInvalidBets(t *testing.T) {
	r := tableBeforeFinal(t, "А")
	r.do("host", "round")
	r.do("host", "score", game.Command{Player: "b", Amount: 100})
	r.do("a", "bet", game.Command{Amount: 150})
	r.phase("bet")
	r.do("host", "score", game.Command{Player: "a", Amount: 160})
	if a := r.player("a", "a"); !a.Ready || a.Bet == nil || *a.Bet != 150 {
		t.Fatal("valid bet discarded")
	}
	r.do("host", "score", game.Command{Player: "a", Amount: 10})
	if a := r.player("a", "a"); a.Ready || a.Bet != nil || r.View("a").Question.Max != 10 {
		t.Fatal("bet above corrected score still active")
	}
	r.reject("a", game.Command{Action: "bet", Amount: 150})
	r.do("a", "bet", game.Command{Amount: 10})
	r.do("host", "score", game.Command{Player: "b", Amount: -5})
	r.phase("write")
	r.reject("b", game.Command{Action: "submit", Text: "Б"})
	r.do("a", "submit", game.Command{Text: "А"})
	r.do("host", "wrong")
	r.phase("reveal")
	r.score("a", 0)
	r.score("b", -5)
}

func TestOrdinaryBetCorrectionKeepsInitialConnections(t *testing.T) {
	r := room(t, "a", "b", "c")
	r.load(round(model.Question{Type: "stakeAll", Price: 100}))
	r.do("host", "start")
	r.SetOnline("c", false)
	r.do("host", "pick")
	r.do("a", "bet", game.Command{Amount: 80})
	r.SetOnline("c", true)
	r.join("late", "player")
	r.do("host", "score", game.Command{Player: "b", Amount: 100})
	if a := r.player("a", "a"); a.Bet != nil || a.Eligible {
		t.Fatal("new score cutoff retained ineligible bet")
	}
	r.do("host", "score", game.Command{Player: "b", Amount: 0})
	for _, id := range []string{"c", "late"} {
		r.reject(id, game.Command{Action: "bet", Amount: 1})
	}
	r.do("a", "bet", game.Command{Amount: 10})
	r.do("b", "bet", game.Command{Amount: 10})
	r.phase("write")
}

func TestEmptyGroupsSkipBetAndWrite(t *testing.T) {
	r := room(t, "a")
	r.load(round(model.Question{Type: "stakeAll"}, model.Question{Type: "forAll"}))
	r.do("host", "start")
	r.SetOnline("a", false)
	for i := range 2 {
		r.do("host", "pick", game.Command{Question: i})
		r.phase("reveal")
		r.do("host", "next")
	}
	r.phase("finished")
}

func TestLastBettorLeavesDuringReading(t *testing.T) {
	r := room(t, "a", "b")
	r.load(round(model.Question{Type: "stakeAll", Price: 100,
		Content: []model.Item{{Type: "text", Text: "Вопрос"}}}))
	r.do("host", "start")
	r.do("host", "pick")
	r.do("a", "bet", game.Command{Amount: 100})
	r.do("b", "bet", game.Command{Amount: 0})
	r.phase("read")
	r.Leave("a")
	r.elapse("read")
	r.phase("reveal")
}

func TestPausedScoreCorrectionClosesBetsWithoutExtendingWriteTime(t *testing.T) {
	r := tableBeforeFinal(t, "А")
	r.do("host", "score", game.Command{Player: "b", Amount: 100})
	r.do("host", "round")
	r.do("a", "bet", game.Command{Amount: 10})
	r.do("host", "pause")
	r.now = r.now.Add(time.Minute)
	r.do("host", "score", game.Command{Player: "b", Amount: 0})
	s := r.phase("write")
	if !s.Paused || s.Remaining != int64(s.Settings.WriteTime)*1000 {
		t.Fatalf("paused = %t, write time remaining = %d ms", s.Paused, s.Remaining)
	}
	r.do("host", "resume")
	r.elapse("write")
	r.phase("judge")
}

func TestBoardPriceMatchesCappedQuestion(t *testing.T) {
	r := room(t, "a")
	r.load(round(model.Question{Price: 2_000_000_000}))
	r.do("host", "start")
	price := r.phase("board").Board[0].Cells[0].Price
	r.do("a", "pick")
	if q := r.phase("buzz").Question; q.Price != price || price != 999_999_999 {
		t.Fatalf("board price = %d, question price = %d", price, q.Price)
	}
}
