package game

import (
	"errors"
	"maps"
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
	awaitMedia bool
	mediaWait  time.Duration
}

// Each screen has its own timeline. It advances across reading and buzzing,
// but stops during a spoken answer. A track can become ready at any point.
type mediaClock struct {
	starts         map[string]time.Duration // Negative until the first report.
	elapsed        time.Duration            // Time used in prior phases.
	end            time.Duration            // Latest known end on this timeline.
	playback       time.Duration            // Extra time in the current answer window.
	playbackLocked bool                     // Reading alone owns the recording, or all tracks were interrupted.
}

func (g *Game) phaseElapsed(now time.Time) time.Duration {
	return min(g.duration, max(0, g.duration-g.deadline.Sub(now)))
}

func (m *mediaClock) pending() bool {
	for _, start := range m.starts {
		if start < 0 {
			return true
		}
	}
	return false
}

func (m *mediaClock) interrupt(played time.Duration) {
	m.elapsed += played
	m.playback = max(0, m.playback-played)
	if !m.pending() {
		m.playbackLocked = true
	}
}

func (m *mediaClock) allowance(thinking time.Duration) time.Duration {
	if m.playbackLocked || thinking <= 0 {
		return 0
	}
	extra := max(0, m.end-m.elapsed)
	if m.pending() {
		// Even a one-second answer window should allow the player to load.
		// Replace this provisional limit with actual playback once ready.
		extra = max(extra, 5*time.Second-m.elapsed-thinking)
	}
	return extra
}

func (m *mediaClock) addMediaTiming(v *Question, phase string) {
	items := v.Content
	if phase == "reveal" {
		items = v.Answer
	}
	// Only include IDs visible to this recipient (not a host-only clip).
	for _, item := range items {
		if item.Type != "audio" && item.Type != "video" {
			continue
		}
		v.MediaElapsed = m.elapsed.Milliseconds()
		if start, ok := m.starts[item.MediaID]; ok && start >= 0 {
			if v.MediaStarts == nil {
				v.MediaStarts = make(map[string]int64)
			}
			v.MediaStarts[item.MediaID] = start.Milliseconds()
		}
	}
}

func (g *Game) setTimer(now time.Time, d time.Duration) {
	if d > 0 {
		g.duration = d
		g.deadline = now.Add(d)
	}
}

func (g *Game) timer(now time.Time, seconds int) {
	if seconds > 0 && seconds <= 86400 {
		d := time.Duration(seconds) * time.Second
		if g.phase == "write" || g.phase == "answer" && !g.play.buzzIn() {
			g.play.playback = g.play.allowance(d)
			d += g.play.playback
		}
		g.setTimer(now, d)
	}
}

func recording(item model.Item) bool {
	return (item.Type == "audio" || item.Type == "video") && item.Duration == 0 && !item.Option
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
	q := g.play
	q.mediaClock = mediaClock{}
	var chars, notes, seconds int
	var image bool
	for _, item := range items {
		if recording(item) {
			if q.starts == nil {
				q.starts = make(map[string]time.Duration)
			}
			q.starts[item.MediaID] = -1
		}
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
	g.awaitMedia = waitMedia && len(q.starts) > 0
	if explicit > 0 && !g.awaitMedia {
		g.reading = min(g.reading, explicit)
		g.setTimer(now, explicit)
		return
	}
	d := g.minimum
	if g.awaitMedia {
		// The host normally supplies metadata immediately. A broken or
		// unsupported file must not leave the whole room waiting forever.
		g.minimum = max(g.minimum, explicit)
		g.mediaWait = 15 * time.Second
		d = max(g.minimum, g.mediaWait)
	}
	g.setTimer(now, d)
}

// Allow a slow conversion to finish before the provisional deadline. Only
// pending tracks on the active screen qualify. A retry cannot add more time.
func (g *Game) WaitForConversion(track string, budget time.Duration) bool {
	if !g.awaitMedia || g.play == nil || g.mediaWait >= budget {
		return false
	}
	if start, ok := g.play.starts[track]; !ok || start >= 0 {
		return false
	}
	g.mediaWait = budget
	if budget <= g.duration {
		return false
	}
	g.deadline = g.deadline.Add(budget - g.duration)
	g.duration = budget
	return true
}

func (g *Game) reportPlayback(c Command, now time.Time) error {
	q := g.play
	track := time.Duration(c.Amount) * time.Second
	if c.Position < 0 || c.Position > c.Amount*1000 {
		return errors.New("Проверьте позицию записи")
	}
	var start time.Duration
	if c.Track != "" {
		previous, ok := q.starts[c.Track]
		if !ok {
			return errors.New("На экране нет такой записи")
		}
		if previous >= 0 {
			return nil // Reconnection, duplicate tab, or a retry.
		}
		start = max(0, q.elapsed+g.phaseElapsed(now)-time.Duration(c.Position)*time.Millisecond)
		// A saved ruling may still reference the old set of ready tracks.
		q.starts = maps.Clone(q.starts)
		q.starts[c.Track] = start
	} else if q.pending() {
		// Older clients sent a duration per element without an ID. Consume
		// only one pending slot, retaining their original simultaneous timing.
		var items []model.Item
		if g.phase == "reveal" {
			items = q.answers[q.answerPart-1]
		} else {
			items = q.content[q.part-1]
		}
		for _, item := range items {
			if q.starts[item.MediaID] < 0 {
				if g.awaitMedia {
					start = g.phaseElapsed(now)
				}
				q.starts = maps.Clone(q.starts)
				q.starts[item.MediaID] = start
				break
			}
		}
	}
	q.end = max(q.end, start+track)
	d := g.duration
	if g.awaitMedia {
		d = max(g.minimum, q.end+500*time.Millisecond)
		if q.pending() {
			d = max(d, g.mediaWait)
		}
	} else if g.phase != "read" {
		thinking := g.duration - q.playback
		q.playback = q.allowance(thinking)
		d = thinking + q.playback
	}
	// Keep the start fixed so that neither text nor parallel tracks rewind.
	g.deadline = g.deadline.Add(d - g.duration)
	g.duration = d
	return nil
}
