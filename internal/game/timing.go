package game

import (
	"slices"
	"time"
	"unicode/utf8"

	"quizlan/internal/model"
)

// One timer drives the whole room. Text may finish before a recording on
// the same screen. Updating a recording length must not restart the text.
type presentation struct {
	duration   time.Duration
	reading    time.Duration
	minimum    time.Duration
	measured   time.Duration
	awaitMedia bool
}

func (g *Game) setTimer(now time.Time, d time.Duration) {
	if d > 0 {
		g.duration = d
		g.deadline = now.Add(d)
	}
}

func (g *Game) timer(now time.Time, seconds int) {
	if seconds > 0 && seconds <= 86400 {
		g.setTimer(now, time.Duration(seconds)*time.Second)
	}
}

func recording(item model.Item) bool {
	return (item.Type == "audio" || item.Type == "video") && item.Duration == 0
}

func (g *Game) textTime(n int) time.Duration {
	return time.Duration(n*1000/g.settings.ReadingSpeed) * time.Millisecond
}

func (g *Game) read(now time.Time) {
	q := g.play
	if q.part == len(q.content) {
		if g.settings.AutoOpen {
			g.open(now)
		} else {
			g.enter("read")
		}
		return
	}
	q.part++
	g.enter("read")
	items := q.content[q.part-1]
	last := q.part == len(q.content)
	if !g.settings.AutoOpen {
		// In manual mode keep authored transitions between screens only.
		if !last {
			g.timer(now, items[len(items)-1].Duration)
		}
		return
	}

	waitMedia := !last || g.settings.FalseStarts == "all"
	g.present(now, items, waitMedia, last && g.settings.FalseStarts == "off")
	if last && g.duration == 0 {
		g.open(now)
	} else if last && waitMedia {
		// The buzzer gets its own full period after media has played.
		q.playbackLocked = true
	}
}

func (g *Game) showAnswer(now time.Time) {
	g.enter("reveal")
	if !g.settings.AutoOpen {
		return
	}
	var items []model.Item
	q := g.play
	if q.answerPart != 0 {
		items = q.answers[q.answerPart-1]
	}
	g.present(now, items, true, false)
}

func (g *Game) present(now time.Time, items []model.Item, waitMedia, immediate bool) {
	var chars, notes, seconds int
	var image bool
	for _, item := range items {
		if item.Duration > 0 && item.Duration <= 86400 {
			seconds = max(seconds, item.Duration)
		}
		switch item.Type {
		case "text":
			if item.Placement == "replic" {
				notes += utf8.RuneCountInString(item.Text)
			} else {
				chars += utf8.RuneCountInString(item.Text)
			}
		case "image":
			image = true
		}
	}
	explicit := time.Duration(seconds) * time.Second
	if immediate {
		g.setTimer(now, explicit)
		return
	}

	if g.phase == "reveal" {
		q := g.play.source
		for _, answer := range q.Right {
			chars += utf8.RuneCountInString(answer)
		}
		chars += utf8.RuneCountInString(q.Comments)
		g.minimum = max(6*time.Second, g.textTime(chars+notes)+time.Second)
	} else {
		g.reading = g.textTime(chars)
		if waitMedia || chars+notes > 0 {
			g.minimum = max(1500*time.Millisecond, g.textTime(max(chars, notes))+500*time.Millisecond)
		}
		if waitMedia && image {
			g.minimum = max(g.minimum, 2500*time.Millisecond)
		}
	}
	if explicit > 0 {
		g.reading = min(g.reading, explicit)
		g.setTimer(now, explicit)
		return
	}
	d := g.minimum
	if waitMedia && slices.ContainsFunc(items, recording) {
		// The host normally supplies metadata immediately. A broken or
		// unsupported file must not leave the whole room waiting forever.
		g.awaitMedia = true
		d = max(d, 15*time.Second)
	}
	g.setTimer(now, d)
}

func (g *Game) reportPlayback(seconds int) {
	track := time.Duration(seconds) * time.Second
	if g.awaitMedia {
		if track <= g.measured {
			return
		}
		g.measured = track
		d := max(g.minimum, track+500*time.Millisecond)
		g.deadline = g.deadline.Add(d - g.duration)
		g.duration = d
		return
	}
	// In simultaneous playback mode preserve the whole thinking period.
	track -= g.play.playbackElapsed
	if track > g.play.playback {
		extra := track - g.play.playback
		g.deadline = g.deadline.Add(extra)
		g.duration += extra
		g.play.playback = track
	}
}
