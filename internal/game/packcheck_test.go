package game_test

import (
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"quizlan/internal/game"
	"quizlan/internal/model"
	"quizlan/internal/siq"
)

// SIQ_TEST_FILE=/absolute/path.siq go test -count=1 -run TestPackWalkthrough -v ./internal/game
// Play every cell, starting the final once per possible surviving theme.
// Keep the log free of prompts, clues, file names and answer keys.
func TestPackWalkthrough(t *testing.T) {
	path := os.Getenv("SIQ_TEST_FILE")
	if path == "" {
		t.Skip("set SIQ_TEST_FILE to a local SIQ package")
	}
	a, err := siq.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	p := a.Package
	if len(p.Warnings) > 0 {
		t.Errorf("import produced %d warnings; check the host's preview", len(p.Warnings))
	}
	counts := map[string]int{}
	for ri, round := range p.Rounds {
		for keep := range round.Themes {
			r := room(t, "a", "b")
			single := *p
			single.Rounds = []model.Round{round}
			if err := r.SetPackage(&single); err != nil {
				t.Fatal(err)
			}
			info := r.View("a").Package
			if info.Logo != p.Logo || info.Language != p.Language || info.Date != p.Date || info.Restriction != p.Restriction || info.Difficulty != p.Difficulty || !slices.Equal(info.Tags, p.Tags) {
				t.Fatal("package metadata mismatch")
			}
			r.do("host", "start")
			if round.Final {
				for i := range round.Themes {
					if i != keep {
						r.do("host", "eliminate", game.Command{Theme: i})
					}
				}
			}
			for ti, theme := range round.Themes {
				if round.Final && ti != keep {
					continue
				}
				for qi, q := range theme.Questions {
					if q.Price < 0 {
						continue
					}
					if !round.Final {
						r.do("host", "pick", game.Command{Theme: ti, Question: qi})
					}
					walkQuestion(r, q, fmt.Sprintf("%d.%d.%d", ri+1, ti+1, qi+1), counts)
				}
			}
			r.phase("finished")
			if !round.Final {
				break
			}
		}
	}
	total := game.Describe(p).Questions
	if counts["played"] != total {
		t.Fatalf("played %d of %d questions", counts["played"], total)
	}
	t.Logf("%d rounds, %d tags, logo=%t, %v", len(p.Rounds), len(p.Tags), p.Logo != "", counts)
}

func walkQuestion(r table, q model.Question, pos string, counts map[string]int) {
	r.t.Helper()
	counts["played"]++
	counts[q.Type]++
	if q.AnswerType != "" {
		counts[q.AnswerType]++
	}
	if q.AnswerDuration > 0 {
		counts["duration"]++
	}
	for _, item := range q.Content {
		if item.Placement == "replic" {
			counts["notes"]++
		}
		if item.Type == "html" {
			counts["html"]++
		}
		if item.Interactive {
			counts["interactive"]++
		}
	}
	var content, answers []model.Item
	// A question may have arbitrarily many fragments; allow separate
	// extra steps for bids, two judgments, opening, and early closure.
	for step := 0; step < len(q.Content)+len(q.Answer)+30; step++ {
		s := r.View("host")
		v := s.Question
		if v == nil {
			r.t.Fatalf("%s: no question during %s", pos, s.Phase)
		}
		checkPublicViews(r, s, pos)
		switch s.Phase {
		case "give":
			id := "a"
			if s.Chooser == id {
				id = "b"
			}
			r.do("host", "give", game.Command{Player: id})
		case "price":
			r.do("host", "price", game.Command{Amount: v.Min})
		case "bid":
			if v.Leader != "" {
				r.do("host", "pass")
			} else {
				r.do("host", "bid", game.Command{Amount: v.Min})
			}
		case "bet":
			for _, id := range []string{"a", "b"} {
				if me := r.View(id); slices.Contains(me.Actions, "bet") {
					r.do(id, "bet", game.Command{Amount: max(1, me.Question.Min)})
				}
			}
		case "read":
			if v.Part < v.Parts {
				content = append(content, v.Content...)
			}
			if slices.Contains(s.Actions, "playback") {
				counts["readPlayback"]++
				r.do("host", "playback", game.Command{Amount: 20})
			}
			r.elapse("read")
		case "buzz", "write", "answer":
			// A won buzz starts a fresh, room-defined answer timer.
			if !slices.Contains(s.Actions, "retry") {
				if q.AnswerDuration > 0 && s.Deadline != r.now.Add(time.Duration(q.AnswerDuration)*time.Second).UnixMilli() {
					r.t.Fatalf("%s: wrong answer period", pos)
				}
				if slices.Contains(s.Actions, "playback") {
					counts["playback"]++
					r.do("host", "playback", game.Command{Amount: 20})
					r.now = r.now.Add(20 * time.Second)
					if r.Tick(r.now) || r.View("host").Deadline != s.Deadline+20000 {
						r.t.Fatalf("%s: missing playback extension", pos)
					}
				}
			}
			if s.Phase == "buzz" {
				r.do("a", "buzz")
				continue
			}
			content = append(content, v.Content...)
			if v.AnswerType != q.AnswerType || !slices.Equal(v.AnswerOptions, q.AnswerOptions) || v.AnswerDeviation != q.AnswerDeviation {
				r.t.Fatalf("%s: response format lost", pos)
			}
			if v.Context != "" {
				counts["context"]++
			}
			for _, id := range []string{"a", "b"} {
				if slices.Contains(r.View(id).Actions, "submit") {
					r.do(id, "submit", game.Command{Text: trialAnswer(r.t, q, pos)})
					counts["submitted"]++
				}
			}
			if s.Phase == "write" {
				continue
			}
			fallthrough
		case "judge":
			if q.AnswerType != "" {
				suggestion := r.player(v.Active, "host").Suggested
				if suggestion == nil || !*suggestion {
					r.t.Fatalf("%s: typed answer rejected", pos)
				}
			}
			r.do("host", "correct")
		case "reveal":
			answers = append(answers, v.Answer...)
			r.elapse("reveal")
			if v.Part == v.Parts {
				if !slices.Equal(content, expectedWalkthroughContent(q)) || !slices.Equal(answers, q.Answer) {
					r.t.Fatalf("%s: fragments lost or duplicated", pos)
				}
				return
			}
		default:
			r.t.Fatalf("%s: unhandled phase %s", pos, s.Phase)
		}
	}
	r.t.Fatalf("%s: question stalled", pos)
}

// Check every source item in order, including exactly one extra copy of
// the point image when it must be carried over to the last screen.
func expectedWalkthroughContent(q model.Question) []model.Item {
	if q.AnswerType != "point" {
		return q.Content
	}
	lastStart, image := 0, -1
	for i, item := range q.Content {
		if i > 0 && q.Content[i-1].Wait {
			lastStart = i
		}
		if item.Type == "image" && item.Placement != "replic" {
			image = i
		}
	}
	if image >= 0 && image < lastStart {
		return slices.Insert(slices.Clone(q.Content), lastStart, q.Content[image])
	}
	return q.Content
}

func checkPublicViews(r table, s game.Snapshot, pos string) {
	r.t.Helper()
	visible := func(items []model.Item) []model.Item {
		return slices.DeleteFunc(slices.Clone(items), func(m model.Item) bool { return m.Placement == "replic" })
	}
	content, answer := visible(s.Question.Content), visible(s.Question.Answer)
	for _, id := range []string{"a", "b", "tv"} {
		view := r.View(id)
		q := view.Question
		if q.ShowmanComments != "" || !slices.Equal(content, q.Content) || !slices.Equal(answer, q.Answer) {
			r.t.Fatalf("%s: private note leaked or content lost for %s", pos, id)
		}
		if q.AnswerType != s.Question.AnswerType || !slices.Equal(q.AnswerOptions, s.Question.AnswerOptions) || q.Context != s.Question.Context {
			r.t.Fatalf("%s: prompt or options differ for %s", pos, id)
		}
		if s.Phase == "reveal" {
			continue
		}
		if len(q.Right) > 0 || len(q.Wrong) > 0 || q.Target != nil || len(q.ExtraTargets) > 0 || len(q.KeyContent) > 0 || len(q.Answer) > 0 {
			r.t.Fatalf("%s: premature answer for %s", pos, id)
		}
		for _, p := range view.Players {
			if p.Suggested != nil || p.ID != id && (p.Bet != nil || p.Point != nil || p.Answer != "") {
				r.t.Fatalf("%s: private submission leaked", pos)
			}
		}
	}
}

func trialAnswer(t *testing.T, q model.Question, pos string) string {
	t.Helper()
	switch q.AnswerType {
	case "point":
		if q.Target != nil {
			data, err := json.Marshal([]float64{q.Target.X, q.Target.Y})
			if err == nil {
				return string(data)
			}
		}
	case "number":
		for _, v := range q.Right {
			if _, err := strconv.ParseFloat(strings.Replace(v, ",", ".", 1), 64); err == nil {
				return v
			}
		}
	case "select":
		for _, o := range q.AnswerOptions {
			if slices.Contains(q.Right, o.Label()) || slices.Contains(q.Right, o.Text) {
				return o.Key
			}
		}
	default:
		return "Пробный ответ"
	}
	t.Fatalf("%s: no valid typed answer in key", pos)
	return ""
}
