package game_test

import (
	"slices"
	"testing"
	"time"

	"quizlan/internal/game"
	"quizlan/internal/model"
)

func TestParallelMediaWaitForEveryTrack(t *testing.T) {
	r := room(t, "a")
	r.load(round(model.Question{Content: []model.Item{
		{Type: "audio", MediaID: "short"},
		{Type: "audio", MediaID: "authored", Duration: 1},
		{Type: "video", MediaID: "slow", Wait: true},
		{Type: "text", Text: "Next"},
	}}))
	r.do("host", "start")
	r.do("a", "pick")
	initial := r.phase("read")
	r.reject("host", game.Command{Action: "playback", Track: "authored", Amount: 20})
	r.reject("host", game.Command{Action: "playback", Track: "missing", Amount: 20})
	r.reject("host", game.Command{Action: "playback", Track: "short", Amount: 1, Position: 1001})
	r.do("host", "playback", game.Command{Track: "short", Amount: 1})
	r.now = r.now.Add(4 * time.Second)
	if r.Tick(r.now) {
		t.Fatal("short track or authored duration cut off the slow track")
	}
	r.do("host", "playback", game.Command{Track: "short", Amount: 50})
	r.do("host", "playback", game.Command{Track: "slow", Amount: 2, Position: 250})
	s := r.phase("read")
	if s.Duration != 6250 || s.Deadline != r.now.UnixMilli()+2250 || s.Turn != initial.Turn {
		t.Fatalf("expected 1.75 s remaining and a 500 ms margin, got %d ms", s.Deadline-r.now.UnixMilli())
	}
	if s.Question.MediaStarts["slow"] != 3750 || initial.Question.MediaStarts != nil {
		t.Fatal("incorrect or mutable start offsets")
	}
	r.elapse("read")
	if next := r.phase("read").Question; next.Part != 2 || next.MediaStarts != nil || next.MediaElapsed != 0 {
		t.Fatal("media state leaked into the next fragment")
	}
}

func TestSlowConversionOnlyExtendsPendingScreen(t *testing.T) {
	r := room(t, "a")
	r.load(round(model.Question{Content: []model.Item{
		{Type: "audio", MediaID: "sound"},
		{Type: "video", MediaID: "movie", Wait: true},
	}}))
	r.do("host", "start")
	r.do("a", "pick")
	r.now = r.now.Add(8 * time.Second)
	if r.WaitForConversion("other", 50*time.Second) || !r.WaitForConversion("movie", 50*time.Second) ||
		r.WaitForConversion("movie", 50*time.Second) {
		t.Fatal("only the first request for a pending track should extend the deadline")
	}
	r.do("host", "playback", game.Command{Track: "sound", Amount: 3})
	if r.phase("read").Duration != 50000 {
		t.Fatal("a second track cancelled the conversion window")
	}
	r.now = r.now.Add(12 * time.Second)
	if r.Tick(r.now) {
		t.Fatal("buzzer opened while the movie was still being converted")
	}
	r.do("host", "playback", game.Command{Track: "movie", Amount: 12})
	if r.phase("read").Deadline != r.now.Add(12500*time.Millisecond).UnixMilli() ||
		r.WaitForConversion("movie", time.Minute) {
		t.Fatal("expected only the movie duration and the normal lead-out")
	}
	r.elapse("read")
	if r.WaitForConversion("movie", time.Minute) {
		t.Fatal("a late conversion changed the buzzer period")
	}
}

func TestParallelMediaAfterInterruptedBuzz(t *testing.T) {
	r := simultaneousRoom(t, "a", "b")
	r.load(round(model.Question{AnswerDuration: 1, Content: []model.Item{
		{Type: "audio", MediaID: "short"},
		{Type: "video", MediaID: "slow"},
	}}))
	r.do("host", "start")
	r.do("a", "pick")
	r.do("host", "playback", game.Command{Track: "short", Amount: 1})
	r.now = r.now.Add(500 * time.Millisecond)
	r.do("a", "buzz")
	r.now = r.now.Add(3 * time.Second)
	r.do("host", "wrong")
	if s := r.phase("buzz"); s.Question.MediaElapsed != 500 || !slices.Contains(s.Actions, "playback") {
		t.Fatal("the late track must still be reportable after an interruption")
	}
	r.now = r.now.Add(2 * time.Second)
	r.do("host", "pause")
	r.now = r.now.Add(time.Minute)
	r.do("host", "resume")
	r.do("host", "playback", game.Command{Track: "slow", Amount: 12})
	if s := r.phase("buzz"); s.Question.MediaStarts["slow"] != 2500 || s.Deadline != r.now.UnixMilli()+13000 {
		t.Fatal("timer included a pause or the previous player's answer")
	}
	r.now = r.now.Add(time.Second)
	r.do("b", "buzz")
	r.do("host", "retry")
	if s := r.phase("buzz"); s.Duration != 12000 || s.Question.MediaElapsed != 3500 || slices.Contains(s.Actions, "playback") {
		t.Fatal("reopening restarted a loaded track")
	}
}

func TestMediaFallbackAndAnswerClips(t *testing.T) {
	r := room(t, "a")
	r.load(round(model.Question{
		Content: []model.Item{{Type: "audio", MediaID: "option", Option: true}, {Type: "video", MediaID: "broken"}},
		Answer: []model.Item{
			{Type: "audio", MediaID: "private", Placement: "replic"},
			{Type: "audio", MediaID: "public"},
			{Type: "image", Duration: 9},
		},
	}))
	r.do("host", "start")
	r.do("a", "pick")
	r.reject("host", game.Command{Action: "playback", Track: "option", Amount: 42})
	if r.phase("read").Duration != 15000 {
		t.Fatal("missing fallback for an unavailable clip")
	}
	r.elapse("read")
	r.elapse("buzz")
	r.do("host", "playback", game.Command{Track: "private", Amount: 3})
	r.do("host", "playback", game.Command{Track: "public", Amount: 2})
	if s := r.phase("reveal"); s.Duration != 9000 || len(s.Question.MediaStarts) != 2 {
		t.Fatal("explicit minimum lost or wrong tracks in answer")
	}
	if starts := r.View("a").Question.MediaStarts; len(starts) != 1 || starts["public"] != 0 {
		t.Fatal("host-only playback metadata was disclosed")
	}
}

func TestTextPlaybackCarriesIntoWrite(t *testing.T) {
	r := room(t, "a")
	s := r.View("host").Settings
	s.FalseStarts = "text"
	r.do("host", "settings", game.Command{Settings: &s})
	r.load(round(model.Question{
		Type: "forAll", AnswerDuration: 5,
		Content: []model.Item{{Type: "text", Text: "Вопрос"}, {Type: "audio", MediaID: "track"}},
	}))
	r.do("host", "start")
	r.do("a", "pick")
	r.now = r.now.Add(500 * time.Millisecond)
	r.do("host", "playback", game.Command{Track: "track", Amount: 10})
	if r.phase("read").Duration != 1500 {
		t.Fatal("media blocked a text-only reading")
	}
	r.elapse("read")
	if s := r.phase("write"); s.Duration != 14000 || s.Question.MediaElapsed != 1500 {
		t.Fatal("one shared second of sound should leave nine seconds plus the writing window")
	}
}
