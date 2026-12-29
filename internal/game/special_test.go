package game_test

import (
	"slices"
	"testing"
	"time"

	"quizlan/internal/game"
	"quizlan/internal/model"
)

func TestFinalAndSealedSubmissions(t *testing.T) {
	r := room(t, "a", "b", "c")
	final := model.Round{Final: true}
	for _, name := range []string{"А", "Б", "В"} {
		final.Themes = append(final.Themes, model.Theme{Name: name, Questions: []model.Question{{
			Content: []model.Item{{Type: "text", Text: "Финал"}},
			Right:   []string{"Синий"},
		}}})
	}
	r.load(round(model.Question{Price: 10}), final)
	r.do("host", "start")
	r.do("host", "score", game.Command{Player: "a", Amount: 100})
	r.do("host", "score", game.Command{Player: "b", Amount: 200})
	r.do("host", "round")
	r.phase("eliminate")
	r.do("host", "eliminate", game.Command{Theme: 2})
	r.reject("host", game.Command{Action: "eliminate", Theme: 2})
	r.do("host", "eliminate", game.Command{Theme: 1})
	if q := r.phase("bet").Question; q.Theme != "А" || q.Content != nil {
		t.Fatal("wrong final theme, or question leaked before bets closed")
	}
	r.do("host", "back")
	r.phase("eliminate")
	r.do("host", "eliminate", game.Command{Theme: 1})

	r.reject("c", game.Command{Action: "bet", Amount: 1})
	r.reject("b", game.Command{Action: "bet", Amount: 201})
	turn := r.View("b").Turn
	r.do("a", "bet", game.Command{Amount: 50})
	r.reject("a", game.Command{Action: "bet", Amount: 10})
	if r.player("a", "host").Bet != nil || r.player("a", "b").Bet != nil || !r.player("a", "tv").Ready || r.View("b").Turn != turn {
		t.Fatal("bet must stay sealed and preserve concurrent commands")
	}
	r.do("b", "bet", game.Command{Amount: 150})
	r.elapse("read")
	if len(r.phase("write").Question.Content) != 1 {
		t.Fatal("missing question after betting")
	}

	r.do("a", "submit", game.Command{Text: "Синий"})
	if r.player("a", "host").Answer != "" || r.player("a", "tv").Answer != "" {
		t.Fatal("leaked simultaneous answer")
	}
	r.do("b", "submit", game.Command{Text: "Другой"})
	if r.phase("judge").Question.Active != "a" || r.player("a", "host").Answer != "Синий" {
		t.Fatal("missing answer for host")
	}
	r.do("host", "correct")
	r.do("host", "wrong")
	r.phase("reveal")
	if r.player("b", "tv").Answer != "Другой" || *r.player("a", "tv").Bet != 50 {
		t.Fatal("missing answers or bets after reveal")
	}
	r.score("a", 150)
	r.score("b", 50)
	r.do("host", "next")
	r.phase("finished")
	r.do("host", "undo")
	if r.phase("judge").Question.Active != "b" {
		t.Fatal("undo restored wrong ruling")
	}
	r.score("a", 150)
	r.score("b", 200)
	r.do("host", "correct")
	r.score("b", 350)
}

func TestAllPlayersAndTimeout(t *testing.T) {
	r := room(t, "a", "b")
	r.load(round(model.Question{Type: "forAll", Price: 50}, model.Question{Type: "stakeAll", Price: 100}))
	r.do("host", "settings", game.Command{Settings: &game.Settings{AutoOpen: true, WriteTime: 5}})
	r.do("host", "start")
	r.do("host", "pick")
	r.phase("write")
	r.do("b", "submit", game.Command{Text: "Вариант"})
	r.now = r.now.Add(5 * time.Second)
	if !r.Tick(r.now) {
		t.Fatal("did not close simultaneous answers")
	}
	r.phase("judge")
	r.do("host", "wrong")
	r.do("host", "wrong")
	r.score("a", 0)
	r.score("b", 0)
	r.do("host", "next")
	r.do("host", "pick", game.Command{Question: 1})
	r.do("a", "bet", game.Command{Amount: 50})
	r.do("host", "close")
	r.phase("write")
	r.reject("b", game.Command{Action: "submit", Text: "Не участвую"})
	r.do("host", "close")
	r.do("host", "wrong")
	r.score("a", -50)
	r.phase("reveal")
}

func TestFirstCorrectFollowsSubmissionOrder(t *testing.T) {
	r := room(t, "a", "b", "c")
	r.load(round(model.Question{Type: "forAll", Price: 100, FirstCorrect: true}))
	r.do("host", "start")
	r.do("a", "pick")
	for _, id := range []string{"c", "b", "a"} {
		r.do(id, "submit", game.Command{Text: id})
	}
	if r.phase("judge").Question.Active != "c" {
		t.Fatal("did not start with the first submitted answer")
	}
	r.do("host", "wrong")
	if r.phase("judge").Question.Active != "b" {
		t.Fatal("did not advance in submission order")
	}
	r.do("host", "correct")
	r.phase("reveal")
	r.score("c", -100)
	r.score("b", 100)
	r.score("a", 0)
	r.do("host", "undo")
	r.do("host", "wrong")
	r.do("host", "correct")
	r.score("b", -100)
	r.score("a", 100)
}

func TestJudgingDoesNotRevealTheBetThroughTheScore(t *testing.T) {
	r := room(t, "a", "b")
	r.load(round(model.Question{Type: "stakeAll", Price: 100}))
	r.do("host", "start")
	r.do("a", "pick")
	for _, id := range []string{"a", "b"} {
		r.do(id, "bet", game.Command{Amount: 79})
	}
	r.reject("host", game.Command{Action: "score", Player: "a", Amount: 10})
	r.do("host", "close")
	r.do("host", "wrong")
	for _, id := range []string{"b", "tv"} {
		if p := r.player("a", id); p.Score != 0 || p.Bet != nil || p.Correct != nil {
			t.Fatalf("bet visible to %s before reveal", id)
		}
	}
	r.do("host", "correct")
	if p := r.player("a", "tv"); p.Score != -79 || p.Bet == nil || *p.Bet != 79 {
		t.Fatal("bet or score missing after reveal")
	}
}

func TestSecretAndGift(t *testing.T) {
	r := room(t, "a", "b")
	r.load(round(
		model.Question{Type: "secret", Price: 100, Theme: "Тайна"},
		model.Question{Type: "secretPublicPrice", Price: 500, Theme: "Заранее", Min: 20, Max: 100, Step: 20, Self: true},
		model.Question{Type: "secretNoQuestion", Price: 200, Min: 300, Max: 300},
	))
	r.do("host", "start")
	r.do("a", "pick")
	if r.View("a").Question.Theme != "" {
		t.Fatal("secret theme visible too soon")
	}
	r.reject("a", game.Command{Action: "give", Player: "a"})
	r.do("a", "give", game.Command{Player: "b"})
	q := r.phase("price").Question
	if q.Theme != "Тайна" || q.Min != 100 || q.Max != 500 || q.Step != 400 {
		t.Fatal(q)
	}
	r.reject("b", game.Command{Action: "price", Amount: 200})
	r.do("b", "price", game.Command{Amount: 500})
	r.phase("answer")
	r.do("host", "correct")
	r.score("b", 500)
	r.do("host", "next")
	r.do("b", "pick", game.Command{Question: 1})
	if r.View("b").Question.Theme != "Заранее" {
		t.Fatal("public theme hidden")
	}
	r.do("b", "give", game.Command{Player: "b"})
	r.do("b", "price", game.Command{Amount: 60})
	r.do("host", "wrong")
	r.score("b", 440)
	r.do("host", "next")
	r.do("b", "pick", game.Command{Question: 2})
	r.do("b", "give", game.Command{Player: "a"})
	r.phase("reveal")
	r.score("a", 300)
}

func TestNoRiskAndForYourself(t *testing.T) {
	r := room(t, "a")
	r.load(round(model.Question{Type: "noRisk", Price: 50}, model.Question{Type: "forYourself", Price: 50}))
	r.do("host", "start")
	r.do("a", "pick")
	if q := r.phase("answer").Question; q.Active != "a" || q.Price != 100 {
		t.Fatal(q)
	}
	r.do("host", "wrong")
	r.score("a", 0)
	r.do("host", "undo")
	r.do("host", "correct")
	r.score("a", 100)
	r.do("host", "next")
	r.do("a", "pick", game.Command{Question: 1})
	r.do("host", "wrong")
	r.score("a", 50)
}

func TestAuction(t *testing.T) {
	r := room(t, "a", "b", "c")
	r.load(round(model.Question{Type: "stake", Price: 100}))
	r.do("host", "start")
	for i, id := range []string{"a", "b", "c"} {
		r.do("host", "score", game.Command{Player: id, Amount: 200 + i*100})
	}
	r.do("a", "pick")
	r.reject("b", game.Command{Action: "bid", Amount: 150})
	r.reject("a", game.Command{Action: "bid", Amount: 250})
	r.do("a", "bid", game.Command{Amount: 150})
	r.do("b", "allIn")
	q := r.phase("bid").Question
	if !q.AllIn || q.Active != "c" || q.Leader != "b" || q.Price != 300 {
		t.Fatal(q)
	}
	r.reject("c", game.Command{Action: "bid", Amount: 350})
	r.do("c", "allIn")
	if r.phase("answer").Question.Active != "c" {
		t.Fatal("highest bidder was not chosen")
	}
	r.do("host", "wrong")
	r.score("c", 0)
	r.do("host", "back")
	r.score("c", 400)
	r.do("a", "pick")
	r.do("a", "bid", game.Command{Amount: 100})
	r.do("b", "bid", game.Command{Amount: 120})
	r.do("c", "pass")
	r.do("a", "pass")
	r.do("host", "correct")
	r.score("b", 420)
}

func TestResetSwitchPackAndRollback(t *testing.T) {
	r := room(t, "a", "b")
	r.load(round(model.Question{}))
	r.load(round(model.Question{Price: 150}, model.Question{Price: 300}))
	r.do("host", "start")
	if r.SetPackage(&model.Package{}) == nil {
		t.Fatal("replaced a live pack")
	}
	r.do("a", "pick")
	r.do("a", "buzz")
	r.do("host", "wrong")
	r.do("b", "buzz")
	r.do("host", "correct")
	r.do("host", "next")
	r.SetOnline("b", false)
	r.do("host", "undo")
	if r.phase("answer").Question.Active != "b" || r.player("b", "host").Online {
		t.Fatal("undo lost active answer or restored stale connection status")
	}
	r.score("b", 0)
	r.score("a", -150)
	r.do("host", "back")
	if r.phase("board").Board[0].Cells[0].Used {
		t.Fatal("board cell still marked used")
	}
	r.score("a", 0)
	r.do("host", "reset")
	r.load(round(model.Question{Price: 20}))
	if r.phase("lobby").Package.Questions != 1 || slices.Contains(r.View("host").Actions, "undo") {
		t.Fatal("lobby retained game or history after changing pack")
	}
}

func TestEveryoneLeavesBeforeOrDuringAuction(t *testing.T) {
	r := room(t, "a", "b")
	r.load(round(model.Question{Type: "stake", Price: 10}, model.Question{Type: "stake", Price: 20}))
	r.do("host", "start")
	r.do("host", "score", game.Command{Player: "b", Amount: 50})
	r.do("a", "pick")
	r.do("a", "bid", game.Command{Amount: 10})
	r.do("host", "pause")
	r.SetOnline("a", false)
	r.SetOnline("b", false)
	r.Leave("a")
	r.phase("bid")
	r.Leave("b")
	if !r.phase("reveal").Paused {
		t.Fatal("connection changes canceled pause")
	}
	r.do("host", "resume")
	r.do("host", "next")
	r.do("host", "pick", game.Command{Question: 1})
	r.phase("reveal")
	r.do("host", "next")
	r.phase("finished")
}

func TestGroupPlayerLeavesDuringBetsWritingAndJudging(t *testing.T) {
	r := room(t, "a", "b", "c", "d")
	final := round(model.Question{Type: "stakeAll"}, model.Question{Type: "stakeAll"})
	final.Final = true
	r.load(final)
	r.do("host", "start")
	r.phase("bet")
	for _, id := range []string{"a", "b", "c"} {
		r.do(id, "bet", game.Command{Amount: 1})
	}
	r.Leave("d")
	r.phase("write")
	r.do("a", "submit", game.Command{Text: "А"})
	r.do("b", "submit", game.Command{Text: "Б"})
	r.Leave("c")
	if r.phase("judge").Question.Active != "a" {
		t.Fatal("wrong first answer")
	}
	r.Leave("a")
	if r.phase("judge").Question.Active != "b" {
		t.Fatal("removed player still awaiting ruling")
	}
	r.do("host", "correct")
	r.score("b", 1)
	r.do("host", "next")
	r.phase("bet")
}

func TestSoloStartsWithAnotherPlayerAndNoStakes(t *testing.T) {
	r := room(t)
	r.load(round(model.Question{Type: "stakeAll", Price: 100}))
	r.do("host", "start")
	r.do("host", "pick")
	r.join("a", "player")
	r.reject("a", game.Command{Action: "bet", Amount: 100})
	r.do("host", "bet", game.Command{Amount: 0})
	r.phase("reveal")
}

func TestPlayerLeavesWhileGivingSecret(t *testing.T) {
	r := room(t, "a", "b")
	r.load(round(model.Question{Type: "secret", Price: 100}))
	r.do("host", "start")
	r.do("host", "pick")
	r.Leave("b")
	r.do("a", "give", game.Command{Player: "a"})
	r.phase("answer")
}

func TestSecretRecipientsAfterJoin(t *testing.T) {
	r := room(t, "a")
	r.load(round(model.Question{Type: "secret", Price: 100}))
	r.do("host", "start")
	r.do("a", "pick")
	if !r.player("a", "a").Eligible {
		t.Fatal("only contestant cannot keep the secret")
	}
	r.join("b", "player")
	r.reject("a", game.Command{Action: "give", Player: "a"})
	r.reject("a", game.Command{Action: "give", Player: "tv"})
	r.do("a", "give", game.Command{Player: "b"})
	if r.phase("answer").Question.Active != "b" {
		t.Fatal("new contestant did not receive the secret")
	}
}

func TestSecretRecipientsInFinalKeepDisconnectedSeats(t *testing.T) {
	r := room(t, "a", "b", "c")
	final := round(model.Question{Type: "secret", Price: 100})
	final.Final = true
	r.load(round(model.Question{}), final)
	r.do("host", "start")
	r.do("host", "score", game.Command{Player: "a", Amount: 100})
	r.do("host", "score", game.Command{Player: "c", Amount: 200})
	r.SetOnline("c", false)
	r.do("host", "round")
	r.phase("give")
	r.reject("a", game.Command{Action: "give", Player: "a"})
	r.reject("a", game.Command{Action: "give", Player: "b"})
	if !r.player("c", "a").Eligible {
		t.Fatal("disconnected finalist lost their seat")
	}
	r.Leave("c")
	r.join("d", "player")
	r.reject("a", game.Command{Action: "give", Player: "d"})
	r.do("a", "give", game.Command{Player: "a"})
	r.phase("answer")
}
