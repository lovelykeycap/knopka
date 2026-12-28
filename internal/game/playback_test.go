package game_test

import (
	"slices"
	"testing"
	"time"

	"quizlan/internal/game"
	"quizlan/internal/model"
)

// These tests cover the mode in which players can interrupt a recording.
func simultaneousRoom(t *testing.T, names ...string) table {
	r := room(t, names...)
	settings := r.View("host").Settings
	settings.FalseStarts = "off"
	r.do("host", "settings", game.Command{Settings: &settings})
	return r
}

func TestPlaybackResumesWithRemainingTime(t *testing.T) {
	r := simultaneousRoom(t, "a", "b")
	r.load(round(model.Question{AnswerDuration: 16, Content: []model.Item{
		{Type: "text", Text: "Вопрос", Wait: true},
		{Type: "audio", MediaID: "sound", Placement: "background"},
		{Type: "video", MediaID: "clip", Wait: true},
	}}))
	r.do("host", "start")
	r.do("a", "pick")
	r.reject("host", game.Command{Action: "playback", Amount: 10})
	r.do("host", "next")
	initial := r.phase("buzz")
	for _, id := range []string{"a", "b", "tv"} {
		r.reject(id, game.Command{Action: "playback", Amount: 10})
	}
	for _, n := range []int{-1, 0, 3601} {
		r.reject("host", game.Command{Action: "playback", Amount: n})
	}
	r.now = r.now.Add(3 * time.Second)
	for _, report := range []struct{ seconds, added int }{{21, 21}, {21, 21}, {12, 21}, {45, 45}, {19, 45}} {
		r.do("host", "playback", game.Command{Amount: report.seconds})
		for _, id := range []string{"a", "tv", "host"} {
			s := r.View(id)
			if s.Turn != initial.Turn || s.Deadline != initial.Deadline+int64(report.added)*1000 {
				t.Fatalf("report %+v changed turn or deadline incorrectly", report)
			}
		}
	}
	r.now = time.UnixMilli(initial.Deadline)
	if r.Tick(r.now) {
		t.Fatal("went to reveal during playback")
	}
	r.do("a", "buzz", game.Command{Turn: initial.Turn})
	r.reject("host", game.Command{Action: "playback", Amount: 50})
	r.now = r.now.Add(2 * time.Second)
	r.do("host", "retry")
	r.reject("host", game.Command{Action: "playback", Amount: 50})
	// The longer recording has 29 seconds left. The question allows 16
	// more seconds to think, independent of the room's default.
	if s := r.phase("buzz"); s.Deadline != r.now.Add(45*time.Second).UnixMilli() {
		t.Fatal("retry lost the rest of the track or restarted it")
	}
	r.now = r.now.Add(30 * time.Second)
	r.do("a", "buzz")
	r.do("host", "wrong")
	if s := r.phase("buzz"); s.Deadline != r.now.Add(16*time.Second).UnixMilli() || slices.Contains(s.Actions, "playback") {
		t.Fatal("playback allowance reused after an incorrect answer")
	}
	r.now = r.now.Add(16 * time.Second)
	r.Tick(r.now)
	r.phase("reveal")
}

func TestPlaybackSurvivesInterruptions(t *testing.T) {
	r := simultaneousRoom(t, "a", "b")
	r.load(round(model.Question{Content: []model.Item{{Type: "audio", MediaID: "track"}}}))
	r.do("host", "start")
	r.do("a", "pick")
	r.do("host", "playback", game.Command{Amount: 22})

	r.now = r.now.Add(750 * time.Millisecond)
	r.do("a", "buzz")
	if s := r.phase("answer"); s.Deadline != r.now.Add(10*time.Second).UnixMilli() {
		t.Fatal("the recording extended the spoken answer")
	}
	r.now = r.now.Add(4 * time.Second)
	r.do("host", "retry")
	if s := r.phase("buzz"); s.Deadline != r.now.Add(36250*time.Millisecond).UnixMilli() {
		t.Fatal("retry consumed playback time during an answer")
	}

	r.now = r.now.Add(2 * time.Second)
	r.do("host", "pause")
	r.now = r.now.Add(time.Minute)
	r.do("host", "resume")
	r.now = r.now.Add(3250 * time.Millisecond)
	r.do("a", "buzz")
	r.do("host", "retry")
	if s := r.phase("buzz"); s.Deadline != r.now.Add(31*time.Second).UnixMilli() {
		t.Fatal("repeated retry or pause changed the remaining 16 seconds of playback")
	}

	r.now = r.now.Add(time.Second)
	r.do("a", "buzz")
	r.do("a", "submit", game.Command{Text: "1"})
	r.now = r.now.Add(20 * time.Second)
	r.do("host", "wrong")
	if s := r.phase("buzz"); s.Deadline != r.now.Add(30*time.Second).UnixMilli() {
		t.Fatal("wrong answer should leave 15 seconds of playback and 15 seconds to think")
	}
	r.now = r.now.Add(16 * time.Second)
	r.do("b", "buzz")
	r.do("host", "retry")
	if s := r.phase("buzz"); s.Deadline != r.now.Add(15*time.Second).UnixMilli() {
		t.Fatal("finished track extended the timer")
	}
}

func TestPlaybackAfterEarlyBuzzAndLeave(t *testing.T) {
	r := simultaneousRoom(t, "a", "b")
	r.load(round(model.Question{Content: []model.Item{{Type: "video", MediaID: "clip"}}}))
	r.do("host", "start")
	r.do("a", "pick")
	report := game.Command{Action: "playback", Amount: 30, Turn: r.phase("buzz").Turn}
	r.do("a", "buzz")
	r.reject("host", report) // In flight when the buzzer closed.
	r.reject("host", game.Command{Action: "playback", Amount: 30})
	r.do("host", "retry")
	r.do("host", "playback", game.Command{Amount: 30})
	r.do("host", "playback", game.Command{Amount: 30})
	if s := r.phase("buzz"); s.Deadline != r.now.Add(45*time.Second).UnixMilli() {
		t.Fatal("late metadata should extend the timer once")
	}
	r.now = r.now.Add(5 * time.Second)
	r.do("a", "buzz")
	r.do("host", "pause")
	r.now = r.now.Add(time.Minute)
	r.Leave("a")
	if s := r.phase("buzz"); !s.Paused || s.Remaining != 40000 {
		t.Fatal("leaving during pause lost the rest of the video")
	}
	r.do("host", "resume")
	if s := r.phase("buzz"); s.Deadline != r.now.Add(40*time.Second).UnixMilli() {
		t.Fatal("resuming after a player left changed the time budget")
	}
}

func TestPlaybackForDirectAndSimultaneousAnswers(t *testing.T) {
	for _, test := range []struct{ kind, phase string }{{"forAll", "write"}, {"forYourself", "answer"}} {
		t.Run(test.kind, func(t *testing.T) {
			r := simultaneousRoom(t, "a", "b")
			r.load(round(model.Question{Type: test.kind, AnswerDuration: 9, Content: []model.Item{{Type: "audio", MediaID: "track"}}}))
			r.do("host", "start")
			r.do("a", "pick")
			s := r.phase(test.phase)
			r.do("host", "playback", game.Command{Amount: 30})
			r.do("host", "pause")
			r.reject("host", game.Command{Action: "playback", Amount: 80})
			r.now = r.now.Add(7 * time.Second)
			r.do("host", "resume")
			r.do("host", "playback", game.Command{Amount: 30})
			if current := r.phase(test.phase); current.Deadline != s.Deadline+37000 {
				t.Fatal("pause or metadata reload reset extension")
			}
			r.do("a", "submit", game.Command{Text: "Ответ"})
			if test.phase == "write" {
				r.do("b", "submit", game.Command{Text: "Ответ"})
			}
			r.reject("host", game.Command{Action: "playback", Amount: 60})
		})
	}
}

func TestPlaybackRequiresAutomaticTimedMedia(t *testing.T) {
	for _, test := range []struct {
		name            string
		items           []model.Item
		manual, noTimer bool
	}{
		{"manual", []model.Item{{Type: "video"}}, true, false},
		{"no timer", []model.Item{{Type: "video"}}, false, true},
		{"html", []model.Item{{Type: "html", Interactive: true}}, false, false},
		{"explicit duration", []model.Item{{Type: "video", Duration: 20}}, false, false},
		{"earlier video", []model.Item{{Type: "video", Wait: true}, {Type: "text", Text: "Вопрос"}}, false, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			r := simultaneousRoom(t, "a")
			r.load(round(model.Question{Content: test.items}))
			settings := r.View("host").Settings
			settings.AutoOpen = !test.manual
			if test.noTimer {
				settings.BuzzTime = 0
			}
			r.do("host", "settings", game.Command{Settings: &settings})
			r.do("host", "start")
			r.do("a", "pick")
			if s := r.View("host"); s.Phase == "read" {
				if slices.Contains(s.Actions, "next") {
					// The preceding clip has its own timer, independent of the final prompt.
					r.do("host", "playback", game.Command{Amount: 50})
					r.do("host", "next")
				} else {
					r.reject("host", game.Command{Action: "playback", Amount: 50})
					r.do("host", "open")
				}
			}
			initial := r.phase("buzz")
			r.reject("host", game.Command{Action: "playback", Amount: 50})
			r.do("a", "buzz")
			r.do("host", "retry")
			r.reject("host", game.Command{Action: "playback", Amount: 50})
			if r.phase("buzz").Deadline != initial.Deadline {
				t.Fatal("retry changed the timer without a playback allowance")
			}
		})
	}
}
