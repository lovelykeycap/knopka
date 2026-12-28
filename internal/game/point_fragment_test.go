package game_test

import (
	"slices"
	"testing"

	"quizlan/internal/game"
	"quizlan/internal/model"
)

func TestPointImageBeforePrompt(t *testing.T) {
	image := model.Item{Type: "image", MediaID: "map", Wait: true}
	prompt := model.Item{Type: "text", Text: "Где город?", Wait: true}
	for _, kind := range []string{"forAll", "stakeAll"} {
		t.Run(kind, func(t *testing.T) {
			r := room(t, "a")
			r.enableHost()
			q := model.Question{
				Type: kind, AnswerType: "point", Content: []model.Item{image, prompt},
				Right: []string{"0.25,0.5,2"}, Target: &model.Point{X: .25, Y: .5, AspectRatio: 2},
			}
			rd := round(q)
			rd.Final = kind == "stakeAll"
			r.load(rd)
			r.do("host", "start")
			if rd.Final {
				if v := r.phase("bet").Question; len(v.Content) != 0 || v.Target != nil {
					t.Fatal("map visible before betting ended")
				}
				r.do("a", "bet", game.Command{Amount: 1})
				r.do("host", "bet", game.Command{Amount: 1})
			} else {
				r.do("host", "pick")
			}
			if v := r.phase("read").Question; v.Part != 1 || v.Parts != 2 || !slices.Equal(v.Content, []model.Item{image}) || v.AnswerType != "" {
				t.Fatal("first fragment should show only the map")
			}
			r.do("host", "next")
			r.elapse("read")
			r.phase("write")
			r.SetOnline("a", false)
			r.SetOnline("a", true)
			for _, id := range []string{"host", "a", "tv"} {
				v := r.View(id).Question
				r.hiddenKey(id)
				if v.Part != 2 || v.Parts != 2 || !slices.Equal(v.Content, q.Content) || v.AnswerType != "point" || v.Target != nil {
					t.Fatalf("missing map or leaked key for %s: %+v", id, v)
				}
			}
			r.do("a", "submit", game.Command{Text: "[0.25,0.5]"})
			if r.player("a", "host").Point != nil {
				t.Fatal("host saw a sealed mark")
			}
			r.do("host", "submit", game.Command{Text: "[0.25,0.5]"})
			if v := r.phase("judge").Question; !slices.Equal(v.Content, q.Content) || v.Target == nil || r.View("a").Question.Target != nil {
				t.Fatal("only the judge should see the target on the map")
			}
			r.do("host", "correct")
			r.do("host", "correct")
			r.phase("reveal")
			if v := r.View("tv").Question; !slices.Equal(v.Content, q.Content) || v.Target == nil || *v.Target != *q.Target || len(v.Right) != 0 {
				t.Fatal("public reveal should mark the target on the same map")
			}
		})
	}
}

func TestPointImageSelection(t *testing.T) {
	old := model.Item{Type: "image", MediaID: "old", Wait: true}
	image := model.Item{Type: "image", MediaID: "map", Wait: true}
	private := model.Item{Type: "image", MediaID: "private", Placement: "replic", Wait: true}
	prompt := model.Item{Type: "text", Text: "Где город?", Wait: true}
	simultaneous := image
	simultaneous.Wait = false
	for _, tc := range []struct {
		name        string
		items, want []model.Item
	}{
		{"previous public image", []model.Item{old, image, private, prompt}, []model.Item{image, prompt}},
		{"image last", []model.Item{old, prompt, image}, []model.Item{image}},
		{"same screen", []model.Item{old, simultaneous, prompt}, []model.Item{simultaneous, prompt}},
		{"private only", []model.Item{private, prompt}, []model.Item{prompt}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := room(t, "a")
			r.load(round(model.Question{AnswerType: "point", Content: tc.items, Target: &model.Point{X: .5, Y: .5, AspectRatio: 1}}))
			r.do("host", "start")
			r.do("a", "pick")
			r.do("host", "reveal")
			for _, id := range []string{"host", "a", "tv"} {
				if v := r.View(id).Question; !slices.Equal(v.Content, tc.want) {
					t.Fatalf("unexpected map on early reveal for %s: %+v", id, v.Content)
				}
			}
		})
	}
}
