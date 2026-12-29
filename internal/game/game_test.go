package game_test

import (
	"slices"
	"strings"
	"testing"
	"time"

	"quizlan/internal/game"
	"quizlan/internal/model"
)

type table struct {
	*game.Game
	t   *testing.T
	now time.Time
}

func room(t *testing.T, names ...string) table {
	t.Helper()
	r := table{game.New(), t, time.Unix(1_000_000, 0)}
	r.join("host", "host")
	r.join("tv", "spectator")
	for _, id := range names {
		r.join(id, "player")
	}
	return r
}

func (r table) join(id, role string) {
	r.t.Helper()
	if err := r.Join(id, id, role); err != nil {
		r.t.Fatal(err)
	}
}

func (r table) load(rounds ...model.Round) {
	r.t.Helper()
	if err := r.SetPackage(&model.Package{Name: "Пример", Rounds: rounds}); err != nil {
		r.t.Fatal(err)
	}
}

func round(q ...model.Question) model.Round {
	return model.Round{Name: "Раунд", Themes: []model.Theme{{Name: "Тема", Questions: q}}}
}

func (r table) do(id, name string, args ...game.Command) {
	r.t.Helper()
	var c game.Command
	if len(args) > 0 {
		c = args[0]
	}
	c.Action, c.Turn = name, r.View(id).Turn
	if err := r.Apply(id, c, r.now); err != nil {
		r.t.Fatalf("%s / %s / %s: %v", r.View(id).Phase, id, name, err)
	}
}

func (r table) reject(id string, c game.Command) {
	r.t.Helper()
	if c.Turn == 0 {
		c.Turn = r.View(id).Turn
	}
	if err := r.Apply(id, c, r.now); err == nil {
		r.t.Fatalf("unexpected success for %s / %+v", id, c)
	}
}

func (r table) phase(name string) game.Snapshot {
	r.t.Helper()
	s := r.View("host")
	if s.Phase != name {
		r.t.Fatalf("phase: got %s, expected %s", s.Phase, name)
	}
	return s
}

func (r table) player(id, as string) game.Player {
	r.t.Helper()
	for _, p := range r.View(as).Players {
		if p.ID == id {
			return p
		}
	}
	r.t.Fatalf("unknown player %q", id)
	return game.Player{}
}

func (r table) score(id string, want int) {
	r.t.Helper()
	if got := r.player(id, id).Score; got != want {
		r.t.Fatalf("score %s = %d, want %d", id, got, want)
	}
}

func TestLobbyAndBoard(t *testing.T) {
	r := room(t, "a", "b")
	for _, p := range [][3]string{{"x", "A", "player"}, {"x", " ", "player"}, {"", "x", "player"}, {"x", "x", "host"}, {"x", "x", "judge"}} {
		if err := r.Join(p[0], p[1], p[2]); err == nil {
			t.Fatalf("invalid join %+v", p)
		}
	}
	r.reject("host", game.Command{Action: "start"})
	r.load(model.Round{}, round(model.Question{Price: -1}, model.Question{}, model.Question{Price: 100}))
	if r.SetPackage(nil) == nil || r.SetPackage(&model.Package{}) == nil || r.View("").Package.Questions != 2 {
		t.Fatal("invalid import replaced current pack")
	}
	r.reject("a", game.Command{Action: "start"})
	r.reject("host", game.Command{Action: "settings", Settings: &game.Settings{BuzzTime: -1}})
	r.do("host", "start")
	s := r.phase("board")
	if s.Round != 1 || s.Chooser != "a" || len(s.Board[0].Cells) != 3 {
		t.Fatal(s)
	}
	r.reject("a", game.Command{Action: "pick"})
	r.reject("host", game.Command{Action: "pick", Theme: -1})
	r.reject("b", game.Command{Action: "pick", Question: 1})
	r.reject("tv", game.Command{Action: "pick", Question: 1})
	r.reject("host", game.Command{Action: "chooser", Player: "tv"})
	r.do("host", "chooser", game.Command{Player: "b"})
	r.do("b", "pick", game.Command{Question: 1})
	r.do("host", "reveal")
	r.do("host", "next")
	if s.Board[0].Cells[1].Used || !r.phase("board").Board[0].Cells[1].Used {
		t.Fatal("mutable snapshot or missing used marker")
	}
	r.reject("host", game.Command{Action: "pick", Question: 1})
	r.do("host", "finish")
	r.do("host", "score", game.Command{Player: "b", Amount: -100})
	r.score("b", -100)
	r.do("host", "reset")
	r.phase("lobby")
	r.score("b", 0)
}

func TestBuzzRaceRetryAndReconnect(t *testing.T) {
	r := room(t, "a", "b")
	r.load(round(model.Question{Price: 200, Right: []string{"А"}, ShowmanComments: "Секрет"}))
	r.do("host", "start")
	r.do("a", "pick")
	s := r.phase("buzz")
	if r.View("a").Question.Right != nil || r.View("tv").Question.ShowmanComments != "" || len(s.Question.Right) == 0 {
		t.Fatal("answer visibility")
	}
	r.reject("host", game.Command{Action: "buzz"})
	r.reject("tv", game.Command{Action: "buzz"})
	r.do("a", "buzz")
	r.reject("b", game.Command{Action: "buzz", Turn: s.Turn})
	r.reject("a", game.Command{Action: "correct"})
	r.do("host", "retry")
	r.do("a", "buzz")
	r.SetOnline("a", false)
	r.reject("a", game.Command{Action: "submit", Text: "Ответ"})
	r.SetOnline("a", true)
	r.do("a", "submit", game.Command{Text: "  Ответ "})
	if r.player("a", "host").Answer != "Ответ" || r.player("a", "b").Answer != "" {
		t.Fatal("private answer visibility")
	}
	r.do("host", "wrong")
	r.score("a", -200)
	r.reject("a", game.Command{Action: "buzz"})
	r.reject("b", game.Command{Action: "buzz", Turn: s.Turn})
	r.do("b", "buzz")
	r.do("host", "correct")
	r.score("b", 200)
	if r.phase("reveal").Chooser != "b" || r.View("tv").Question.Right[0] != "А" || r.View("tv").Question.ShowmanComments != "" {
		t.Fatal("reveal")
	}
	r.do("host", "next")
	r.phase("finished")
}

func TestReadPauseManualOpenAndTimeout(t *testing.T) {
	r := room(t, "a")
	r.load(round(model.Question{Price: 200,
		Content: []model.Item{
			{Type: "image", MediaID: "image"},
			{Type: "text", Placement: "replic", Text: "Ведущему", Wait: true, Duration: 4},
			{Type: "text", Text: "Вопрос"},
		},
		Answer: []model.Item{{Type: "text", Text: "Ответ", Wait: true}, {Type: "image", MediaID: "answer"}},
	}))
	r.do("host", "settings", game.Command{Settings: &game.Settings{BuzzTime: 3, AnswerTime: 4}})
	r.do("host", "start")
	r.do("host", "pick")
	s := r.phase("read")
	if s.Question.Parts != 2 || len(s.Question.Content) != 2 || len(r.View("tv").Question.Content) != 1 {
		t.Fatal("content groups")
	}
	r.reject("a", game.Command{Action: "buzz"})
	r.now = r.now.Add(time.Second)
	r.do("host", "pause")
	if r.View("a").Remaining != 3000 {
		t.Fatal("remaining time")
	}
	r.now = r.now.Add(time.Minute)
	if r.Tick(r.now) {
		t.Fatal("advanced while paused")
	}
	r.do("host", "resume")
	r.now = r.now.Add(3 * time.Second)
	if !r.Tick(r.now) || r.phase("read").Question.Part != 2 {
		t.Fatal("timer failed to reveal second fragment")
	}
	r.do("host", "open")
	r.do("a", "buzz")
	r.now = r.now.Add(4 * time.Second)
	r.Tick(r.now)
	r.reject("a", game.Command{Action: "submit", Text: "Я опоздал"})
	r.do("host", "wrong")
	r.score("a", 0)
	if r.phase("reveal").Question.Answer[0].Text != "Ответ" {
		t.Fatal("answer text")
	}
	r.do("host", "next")
	if r.phase("reveal").Question.Answer[0].MediaID != "answer" {
		t.Fatal("answer media")
	}
	r.do("host", "next")
	r.phase("finished")
}

func TestSoloAndLateBuzzer(t *testing.T) {
	r := room(t)
	r.load(round(model.Question{Right: []string{"Скрыто"}}, model.Question{Price: 100}))
	r.do("host", "start")
	r.do("host", "pick")
	s := r.phase("buzz")
	if !s.Solo || len(s.Question.Right) > 0 {
		t.Fatal("solo host sees answer")
	}
	r.now = time.UnixMilli(s.Deadline)
	r.reject("host", game.Command{Action: "buzz", Turn: s.Turn})
	r.phase("reveal")
	r.do("host", "next")
	r.do("host", "pick", game.Command{Question: 1})
	r.do("host", "buzz")
	r.do("host", "correct")
	r.score("host", 100)
	r.do("host", "next")
	r.phase("finished")
}

func TestLeaveDuringQuestion(t *testing.T) {
	r := room(t, "a", "b")
	r.load(round(model.Question{Price: 20}))
	r.do("host", "start")
	r.do("host", "pick")
	r.do("a", "buzz")
	r.Leave("a")
	if !slices.Contains(r.View("b").Actions, "buzz") {
		t.Fatal("remaining player cannot buzz")
	}
	r.do("b", "buzz")
	r.reject("b", game.Command{Action: "submit", Text: strings.Repeat("ё", 501)})
	r.Leave("b")
	r.phase("reveal")
}

func TestNoopAndStaleEditsPreserveHistory(t *testing.T) {
	r := room(t, "a", "b")
	r.load(round(model.Question{Price: 100}, model.Question{Price: 200}))
	r.do("host", "start")
	r.do("a", "pick")
	r.do("a", "buzz")
	r.do("host", "correct")
	r.do("host", "next")
	s := r.phase("board")
	old := 0
	r.reject("host", game.Command{Action: "score", Player: "a", Amount: 25, ExpectedScore: &old})
	r.do("host", "score", game.Command{Player: "a", Amount: 100})
	r.do("host", "settings", game.Command{Settings: &s.Settings})
	r.do("host", "chooser", game.Command{Player: s.Chooser})
	if got := r.phase("board"); got.Turn != s.Turn || !slices.Contains(got.Actions, "back") || !slices.Contains(got.Actions, "undo") {
		t.Fatal("unchanged settings or score invalidated the previous ruling")
	}
	r.do("host", "undo")
	r.score("a", 0)
}

func TestWaitingSeatCannotWinFinishedGame(t *testing.T) {
	r := room(t, "a")
	r.load(round(model.Question{Price: 100}))
	r.do("host", "start")
	r.do("a", "pick")
	r.do("a", "buzz")
	r.do("host", "wrong")
	r.join("b", "player")
	r.do("host", "next")
	r.phase("finished")
	if !r.player("b", "host").Waiting {
		t.Fatal("late seat counted in the results")
	}
	if err := r.Join("c", "c", "player"); err == nil {
		t.Fatal("player joined a finished game")
	}
	r.join("d", "spectator")
	r.do("host", "undo")
	r.do("host", "correct")
	r.score("a", 100)
	r.do("host", "next")
	r.do("host", "reset")
	if r.player("b", "host").Waiting {
		t.Fatal("new game still waiting")
	}
}
