package game_test

import (
	"slices"
	"strings"
	"testing"
	"time"

	"quizlan/internal/game"
	"quizlan/internal/model"
)

func TestPointVisibilityGeometryAndRetry(t *testing.T) {
	r := room(t, "a", "b")
	r.enableHost()
	r.load(round(model.Question{Price: 300, AnswerType: "point", AnswerDuration: 16,
		Content: []model.Item{
			{Type: "text", Text: "Где город?", Wait: true},
			{Type: "text", Text: "Уточнить регион", Placement: "replic"},
			{Type: "image", MediaID: "map", Wait: true},
		},
		Right: []string{"0.25,0.5,2"}, Target: &model.Point{X: .25, Y: .5, AspectRatio: 2}, AnswerDeviation: .06,
	}))
	r.do("host", "start")
	r.do("host", "pick")
	if q := r.phase("read").Question; q.AnswerType != "" || q.Target != nil || q.Context != "" {
		t.Fatal("point revealed before map")
	}
	r.do("host", "next")
	r.elapse("read")
	if s := r.phase("buzz"); s.Deadline != r.now.Add(16*time.Second).UnixMilli() || len(s.Question.Content) != 2 {
		t.Fatal("package time or host note missing")
	}
	for _, id := range []string{"host", "a", "b", "tv"} {
		q := r.View(id).Question
		r.hiddenKey(id)
		if q.Target != nil || q.Context != "Где город?" || q.AnswerType != "point" || q.AnswerDeviation != .06 || q.AnswerDuration != 16 {
			t.Fatalf("unexpected point view for %s: %+v", id, q)
		}
		if id != "host" && (len(q.Content) != 1 || q.Content[0].MediaID != "map") {
			t.Fatal("host note leaked")
		}
	}
	r.do("a", "buzz")
	if s := r.phase("answer"); s.Deadline != r.now.Add(10*time.Second).UnixMilli() {
		t.Fatal("buzz winner lost the room answer timer")
	}
	for _, bad := range []string{"[1]", "[0,0,1]", "[-1,0]", "[0,1.01]", "[null,0]", "[NaN,0]", "[true,0]", "{}", "0,0"} {
		r.reject("a", game.Command{Action: "submit", Text: bad})
	}
	r.do("a", "submit", game.Command{Text: "[0.29,0.5]"})
	if p := r.player("a", "a"); p.Point == nil || p.Point.X != .29 || p.Suggested != nil {
		t.Fatal("player point visibility")
	}
	if p := r.player("a", "b"); p.Point != nil || p.Answer != "" || p.Suggested != nil {
		t.Fatal("point leaked to opponent")
	}
	if p := r.player("a", "host"); p.Suggested != nil {
		t.Fatal("uncommitted host saw suggestion")
	}
	r.do("host", "check")
	if q := r.View("host").Question; q.Target == nil || len(q.Right) != 0 {
		t.Fatal("target should replace raw coordinates")
	}
	if p := r.player("a", "host"); p.Suggested == nil || *p.Suggested {
		t.Fatal("wide image should reject horizontal miss")
	}
	r.do("host", "retry")
	if p := r.player("a", "a"); p.Answer != "" || p.Point != nil || p.Suggested != nil {
		t.Fatal("retry retained a submission")
	}
	r.do("a", "buzz")
	r.do("a", "submit", game.Command{Text: "[0.28,0.5]"})
	if p := r.player("a", "host"); p.Suggested == nil || !*p.Suggested {
		t.Fatal("circle boundary rejected")
	}
	r.do("host", "correct")
	r.score("a", 300)
	if q := r.View("tv").Question; q.Target == nil || q.Target.X != .25 || len(q.Right) != 0 {
		t.Fatal("no public target at reveal")
	}
	if p := r.player("a", "tv"); p.Point == nil || p.Point.X != .28 || p.Suggested == nil || !*p.Suggested {
		t.Fatal("no public submission at reveal")
	}
}

func selectQuestion() model.Question {
	return model.Question{Price: 100, AnswerType: "select", AnswerDuration: 14,
		Content:       []model.Item{{Type: "video", MediaID: "v"}},
		AnswerOptions: []model.Option{{Key: "A", Text: "Лето"}, {Key: "B", Text: "Зима"}},
		Right:         []string{"B. Зима"},
	}
}

func TestPointKeyRequiresItsImageEvenOnEarlyReveal(t *testing.T) {
	r := room(t, "a")
	r.load(round(model.Question{
		AnswerType: "point", Right: []string{"0.25,0.5,2"}, Target: &model.Point{X: .25, Y: .5, AspectRatio: 2},
		Content: []model.Item{{Type: "text", Text: "Где город?", Wait: true}, {Type: "image", MediaID: "map"}},
	}))
	r.do("host", "start")
	r.do("a", "pick")
	if q := r.phase("read").Question; q.Target != nil || len(q.Right) > 0 {
		t.Fatal("coordinate key without map")
	}
	r.do("host", "reveal")
	q := r.View("tv").Question
	if q.Target == nil || len(q.Content) != 1 || q.Content[0].MediaID != "map" || len(q.Right) > 0 {
		t.Fatal("early reveal should include point and map")
	}
}

func TestAlternatePointIsAcceptedAndKeptPrivate(t *testing.T) {
	r := room(t, "a", "b")
	q := model.Question{
		Price: 100, Type: "forAll", AnswerType: "point", AnswerDeviation: .05,
		Content:      []model.Item{{Type: "image", MediaID: "map"}},
		Target:       &model.Point{X: .25, Y: .5, AspectRatio: 2},
		ExtraTargets: []model.Point{{X: .75, Y: .5, AspectRatio: 2}},
	}
	r.load(round(q))
	r.do("host", "start")
	r.do("a", "pick")
	r.elapse("read")
	r.do("a", "submit", game.Command{Text: "[0.775,0.5]"})
	r.do("b", "submit", game.Command{Text: "[0.78,0.5]"})
	for _, id := range []string{"a", "b", "tv"} {
		if got := r.View(id).Question; got.Target != nil || len(got.ExtraTargets) != 0 {
			t.Fatalf("coordinates leaked to %s before reveal", id)
		}
	}
	if !slices.Equal(r.phase("judge").Question.ExtraTargets, q.ExtraTargets) {
		t.Fatal("host lost the alternate target")
	}
	for _, id := range []string{"a", "b"} {
		if p := r.player(id, "host"); p.Suggested == nil || *p.Suggested != (id == "a") {
			t.Fatalf("wrong result for the alternate target: %+v", p)
		}
	}
	r.do("host", "correct")
	r.do("host", "wrong")
	if !slices.Equal(r.View("tv").Question.ExtraTargets, q.ExtraTargets) {
		t.Fatal("public reveal lost the alternate target")
	}
}

func TestSecretOptionsAndDirectAnswerDeadline(t *testing.T) {
	r := room(t, "a", "b")
	q := selectQuestion()
	q.Type, q.Min, q.Max = "secret", 250, 250
	r.load(round(q, q))
	r.do("host", "settings", game.Command{Settings: &game.Settings{AutoOpen: true, AnswerTime: 0}})
	r.do("host", "start")
	r.do("a", "pick")
	if q := r.View("b").Question; q.Content != nil || q.AnswerType != "" || q.AnswerOptions != nil {
		t.Fatal("options leaked before transfer")
	}
	r.reject("a", game.Command{Action: "give", Player: "a"})
	r.do("a", "give", game.Command{Player: "b"})
	r.elapse("read")
	s := r.phase("answer")
	if len(s.Question.AnswerOptions) != 2 || s.Question.Price != 250 || s.Deadline != r.now.Add(14*time.Second).UnixMilli() {
		t.Fatal("secret price or time incorrect")
	}
	r.reject("b", game.Command{Action: "submit", Text: "C"})
	r.do("b", "submit", game.Command{Text: "B"})
	if p := r.player("b", "host"); p.Answer != "B. Зима" || p.Suggested == nil || !*p.Suggested {
		t.Fatal("option missing at judgment")
	}
	if r.player("b", "b").Suggested != nil {
		t.Fatal("player saw suggestion")
	}
	r.do("host", "correct")
	r.score("b", 250)
	r.do("host", "next")
	r.do("b", "pick", game.Command{Question: 1})
	r.do("b", "give", game.Command{Player: "a"})
	r.elapse("read")
	r.now = r.now.Add(14 * time.Second)
	if !r.Tick(r.now) || slices.Contains(r.View("a").Actions, "submit") {
		t.Fatal("expired answer still writable")
	}
	r.reject("a", game.Command{Action: "submit", Text: "B"})
	r.do("host", "wrong")
}

func TestFinalOptionsSealedUntilJudgment(t *testing.T) {
	r := room(t, "a", "b")
	final := round(selectQuestion())
	final.Final = true
	r.load(final)
	r.do("host", "start")
	r.phase("bet")
	if q := r.View("a").Question; q.AnswerType != "" || len(q.AnswerOptions) > 0 {
		t.Fatal("options leaked before bets closed")
	}
	r.do("a", "bet", game.Command{Amount: 30})
	r.do("b", "bet", game.Command{Amount: 20})
	r.elapse("read")
	if s := r.phase("write"); s.Deadline != r.now.Add(14*time.Second).UnixMilli() || s.Question.AnswerType != "select" {
		t.Fatal("final options or timer missing")
	}
	r.do("a", "submit", game.Command{Text: "A"})
	if p := r.player("a", "host"); p.Answer != "" || p.Suggested != nil {
		t.Fatal("sealed answer leaked to host")
	}
	r.do("b", "submit", game.Command{Text: "B"})
	r.phase("judge")
	if p := r.player("a", "host"); p.Suggested == nil || *p.Suggested {
		t.Fatal("wrong option not flagged")
	}
	if p := r.player("b", "a"); p.Answer != "" || p.Suggested != nil {
		t.Fatal("answer leaked to opponent")
	}
	r.do("host", "wrong")
	r.do("host", "correct")
	r.score("a", -30)
	r.score("b", 20)
	r.do("host", "next")
	r.phase("finished")
}

func TestNumberToleranceAndManualRuling(t *testing.T) {
	r := room(t, "a", "b")
	r.load(round(model.Question{Price: 50, AnswerType: "number", AnswerDeviation: 1, Right: []string{"десять", "10"}}))
	r.do("host", "start")
	r.do("a", "pick")
	r.do("a", "buzz")
	for _, bad := range []string{"NaN", "Inf", "0x1p4", "1/2", "1e2", "1_000", "1.2.3", "1,5,6", "десять", "100г"} {
		r.reject("a", game.Command{Action: "submit", Text: bad})
	}
	r.do("a", "submit", game.Command{Text: "8,99"})
	if p := r.player("a", "host"); p.Suggested == nil || *p.Suggested || p.Answer != "8,99" {
		t.Fatal("incorrect numeric suggestion")
	}
	r.do("host", "wrong")
	r.do("b", "buzz")
	r.do("b", "submit", game.Command{Text: "11"})
	if p := r.player("b", "host"); p.Suggested == nil || !*p.Suggested {
		t.Fatal("exact tolerance rejected")
	}
	r.do("host", "wrong")
	r.phase("reveal")
	r.score("b", -50)
}

func TestExactDecimalAnswers(t *testing.T) {
	for _, tc := range []struct {
		key, answer string
		deviation   float64
		want        bool
	}{
		{"0.4", "0,3", .1, true},
		{"-0,4", "-.3", .1, true},
		{"0.4", "0.29999999999999999999", .1, false},
		{"9007199254740992", "9007199254740993", 0, false},
		{"010", "+10.", 0, true},
		{strings.Repeat("9", 500), strings.Repeat("9", 500), 0, true},
	} {
		r := room(t, "a")
		r.load(round(model.Question{AnswerType: "number", Right: []string{tc.key}, AnswerDeviation: tc.deviation}))
		r.do("host", "start")
		r.do("a", "pick")
		r.do("a", "buzz")
		r.do("a", "submit", game.Command{Text: tc.answer})
		if p := r.player("a", "host"); p.Suggested == nil || *p.Suggested != tc.want {
			t.Errorf("%s ± %v, answer %s: expected %v", tc.key, tc.deviation, tc.answer, tc.want)
		}
	}
}

func TestLastFragmentDurationAndForAll(t *testing.T) {
	q := model.Question{Type: "forAll", Price: 100, AnswerDuration: 105, Content: []model.Item{{Type: "html", MediaID: "test", Interactive: true, Duration: 1}}}
	r := room(t, "a", "b")
	r.load(round(q, q))
	r.do("host", "start")
	r.do("a", "pick")
	if s := r.phase("read"); !slices.Contains(s.Actions, "open") || s.Deadline != r.now.Add(time.Second).UnixMilli() {
		t.Fatal("explicit fragment duration ignored")
	}
	r.now = r.now.Add(time.Second)
	if !r.Tick(r.now) {
		t.Fatal("timer failed to open answers")
	}
	if s := r.phase("write"); s.Deadline != r.now.Add(105*time.Second).UnixMilli() {
		t.Fatal("package write timer ignored")
	}
	r.do("a", "submit", game.Command{Text: "Да"})
	r.now = r.now.Add(105 * time.Second)
	r.Tick(r.now)
	r.phase("judge")
	r.do("host", "correct")
	r.do("host", "wrong")
	r.do("host", "next")
	r.do("host", "settings", game.Command{Settings: &game.Settings{AutoOpen: false}})
	r.do("host", "pick", game.Command{Question: 1})
	if s := r.phase("read"); s.Deadline != 0 {
		t.Fatal("manual mode should wait for host")
	}
	r.do("host", "open")
	r.phase("write")
}
