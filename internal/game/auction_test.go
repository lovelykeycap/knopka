package game_test

import (
	"testing"
	"time"

	"quizlan/internal/game"
	"quizlan/internal/model"
)

func twoPlayerAuction(t *testing.T, a, b int) table {
	t.Helper()
	r := room(t, "a", "b")
	r.load(round(model.Question{Type: "stake", Price: 100}))
	r.do("host", "start")
	r.do("host", "score", game.Command{Player: "a", Amount: a})
	r.do("host", "score", game.Command{Player: "b", Amount: b})
	r.do("a", "pick")
	return r
}

func TestAuctionLeaderLeavesRestoresSkippedBiddersOnly(t *testing.T) {
	r := room(t, "a", "b", "c", "d")
	r.load(round(model.Question{Type: "stake", Price: 100}))
	r.do("host", "start")
	for id, score := range map[string]int{"a": 600, "b": 300, "c": 250, "d": 400} {
		r.do("host", "score", game.Command{Player: id, Amount: score})
	}
	r.do("a", "pick")
	r.do("a", "pass")
	r.do("b", "allIn")
	if q := r.phase("bid").Question; q.Active != "d" {
		t.Fatal(q)
	}
	r.Leave("b")
	if q := r.phase("bid").Question; q.Active != "c" || q.Leader != "" || q.AllIn || q.Price != 100 {
		t.Fatal(q)
	}
	r.do("c", "bid", game.Command{Amount: 100})
	r.do("d", "pass")
	if q := r.phase("answer").Question; q.Active != "c" {
		t.Fatal(q)
	}
}

func TestAuctionScoreChangesBeforeFirstBid(t *testing.T) {
	r := twoPlayerAuction(t, 200, 0)
	r.do("host", "score", game.Command{Player: "b", Amount: 600})
	r.do("a", "allIn")
	r.do("b", "allIn")
	if q := r.phase("answer").Question; q.Active != "b" || q.Price != 600 {
		t.Fatal(q)
	}

	r = twoPlayerAuction(t, 300, 300)
	r.do("host", "score", game.Command{Player: "b", Amount: 0})
	r.reject("a", game.Command{Action: "pass"})
	r.do("a", "bid", game.Command{Amount: 100})
	r.phase("answer")
}

func TestAuctionRejectsAllInForOldBalance(t *testing.T) {
	r := twoPlayerAuction(t, 200, 400)
	turn := r.View("a").Turn
	r.do("host", "score", game.Command{Player: "a", Amount: 600})
	r.reject("a", game.Command{Action: "allIn", Turn: turn})
	r.do("a", "allIn")
	if q := r.phase("answer").Question; q.Price != 600 {
		t.Fatal(q)
	}
}

func TestAuctionWaitingPlayerLeavesDuringBid(t *testing.T) {
	r := twoPlayerAuction(t, 200, 400)
	turn := r.phase("bid").Turn
	r.Leave("b")
	r.reject("a", game.Command{Action: "pass"})
	if err := r.Apply("a", game.Command{Action: "allIn", Turn: turn}, r.now); err != nil {
		t.Fatal(err)
	}
	r.phase("answer")
}

func TestAuctionReopensInvalidLeaderBid(t *testing.T) {
	for _, tc := range []struct {
		action string
		score  int
	}{
		{"bid", 150},
		{"allIn", 100},
		{"allIn", 400},
	} {
		r := twoPlayerAuction(t, 300, 500)
		r.do("a", tc.action, game.Command{Amount: 250})
		r.do("host", "score", game.Command{Player: "a", Amount: tc.score})
		if q := r.phase("bid").Question; q.Active != "a" || q.Leader != "" || q.AllIn || q.Price != 100 {
			t.Fatalf("after %s and score %d: %+v", tc.action, tc.score, q)
		}
		r.do("a", "allIn")
		r.do("b", "pass")
		r.do("host", "wrong")
		r.score("a", 0)
	}
}

func TestAuctionKeepsValidManualBid(t *testing.T) {
	r := twoPlayerAuction(t, 200, 400)
	r.do("a", "bid", game.Command{Amount: 200})
	r.do("host", "score", game.Command{Player: "a", Amount: 300})
	if q := r.phase("bid").Question; q.Active != "b" || q.Leader != "a" || q.AllIn || q.Price != 200 {
		t.Fatal(q)
	}
	r.do("b", "bid", game.Command{Amount: 201})
	r.do("a", "pass")
	r.phase("answer")
}

func TestAuctionScoreCorrectionDuringPause(t *testing.T) {
	r := twoPlayerAuction(t, 200, 400)
	r.do("a", "allIn")
	r.do("host", "pause")
	r.now = r.now.Add(time.Minute)
	r.do("host", "score", game.Command{Player: "b", Amount: 100})
	s := r.phase("answer")
	if !s.Paused || s.Remaining != int64(s.Settings.AnswerTime)*1000 {
		t.Fatal("ending the auction during pause changed the answer timer")
	}
	r.do("host", "resume")
	if r.phase("answer").Deadline != r.now.UnixMilli()+s.Remaining {
		t.Fatal("wrong deadline after resume")
	}
}

func TestAuctionOfflineSeatsOnlyInFinal(t *testing.T) {
	for _, final := range []bool{false, true} {
		r := room(t, "a", "b")
		auction := round(model.Question{Type: "stake", Price: 100})
		auction.Final = final
		r.load(round(model.Question{}), auction)
		r.do("host", "start")
		r.do("host", "score", game.Command{Player: "a", Amount: 200})
		r.do("host", "score", game.Command{Player: "b", Amount: 500})
		r.SetOnline("b", false)
		r.do("host", "round")
		if !final {
			r.do("a", "pick")
		}
		r.SetOnline("b", true)
		r.do("a", "allIn")
		if final {
			r.do("b", "allIn")
		}
		r.phase("answer")
	}
}

func TestAuctionOfflineChooserAtStart(t *testing.T) {
	r := room(t, "a", "b")
	r.load(round(model.Question{Type: "stake", Price: 100}))
	r.do("host", "start")
	r.SetOnline("a", false)
	r.do("host", "pick")
	r.do("b", "bid", game.Command{Amount: 100})
	r.phase("answer")
}

func TestFinalAuctionScoreCorrection(t *testing.T) {
	r := room(t, "a", "b", "c")
	final := round(model.Question{Type: "stake", Price: 0})
	final.Final = true
	r.load(round(model.Question{}), final)
	r.do("host", "start")
	r.do("host", "score", game.Command{Player: "a", Amount: 200})
	r.do("host", "round")
	r.reject("a", game.Command{Action: "pass"})
	r.do("host", "score", game.Command{Player: "b", Amount: 500})
	r.do("a", "pass")
	r.reject("b", game.Command{Action: "pass"})
	r.do("b", "allIn")
	r.phase("answer")
}

func TestFinalAuctionOpenerNoLongerQualifies(t *testing.T) {
	r := room(t, "a", "b")
	final := round(model.Question{Type: "stake", Price: 100})
	final.Final = true
	r.load(final)
	r.do("host", "start")
	r.do("host", "score", game.Command{Player: "b", Amount: 50})
	r.reject("a", game.Command{Action: "bid", Amount: 100})
	r.do("b", "bid", game.Command{Amount: 100})
	r.phase("answer")
}
