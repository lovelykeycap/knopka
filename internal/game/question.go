package game

import (
	"slices"
	"time"

	"quizlan/internal/model"
)

// Bound both imported points and accumulated scores so values stay in the
// safe integer range on every client, including repeated all-in wins.
const scoreLimit = 999_999_999

type play struct {
	submissions []string // Arrival order for firstCorrect questions.
	id          uint64
	allIn       bool
	checked     bool
	revealed    bool // The key was public before the host undid a ruling.
	mediaClock
	source           *model.Question
	kind, theme      string
	price            int
	active, leader   string
	bidOpener        string
	bidOrder         []string // Waiting seats, including those unable to meet the current price.
	bidders          []string // Subset that can bid now.
	content, answers [][]model.Item
	part, answerPart int
}

func (q *play) buzzIn() bool {
	switch q.kind {
	case "stake", "secret", "secretPublicPrice", "secretNoQuestion", "noRisk", "forYourself", "stakeAll", "forAll":
		return false
	}
	return true
}

// A non-blocking item belongs on the same screen as the item following it.
func fragments(items []model.Item) [][]model.Item {
	var result [][]model.Item
	start := 0
	for i, item := range items {
		if item.Wait || i == len(items)-1 {
			result = append(result, items[start:i+1])
			start = i + 1
		}
	}
	return result
}

func (g *Game) pick(theme, question int, now time.Time) {
	if g.phase != "eliminate" {
		g.clearHistory()
		if g.phase == "board" && !g.pack.Rounds[g.round].Final {
			g.selection = g.save(now)
		}
	}
	g.board[theme].Cells[question].Used = true
	r := &g.pack.Rounds[g.round]
	t := &r.Themes[theme]
	src := &t.Questions[question]
	q := &play{
		id: g.turn + 1, source: src, kind: src.Type, theme: t.Name, price: min(src.Price, scoreLimit),
		content: fragments(src.Content), answers: fragments(src.Answer),
	}
	if q.kind == "" {
		q.kind = "simple"
	}
	if r.Final && q.kind == "simple" {
		q.kind = "stakeAll"
	} else if q.kind == "withButton" {
		q.kind = "simple"
	}
	if src.Theme != "" {
		q.theme = src.Theme
	}
	g.play = q
	q.checked = g.checkedKeys[src]
	for _, p := range g.players {
		p.Eligible = g.canPlayRound(p)
		if p.Eligible {
			p.Waiting = false
		}
		if q.checked && p.Role == "host" && q.buzzIn() {
			p.Tried = true
		}
	}
	switch q.kind {
	case "secret", "secretPublicPrice", "secretNoQuestion":
		g.recipients()
		if r.Final && !g.hasEligible() {
			g.reveal(now)
			return
		}
		g.enter("give")
	case "stake":
		g.startBid(now)
	case "stakeAll", "forAll":
		g.startGroup(now)
	case "noRisk", "forYourself":
		if q.kind == "noRisk" {
			q.price = min(2*q.price, scoreLimit)
		}
		q.active = g.chooser
		g.read(now)
	default:
		g.read(now)
	}
}

// SIQ overrides the time to request or provide an answer. Once someone
// wins a buzz, the room's separate spoken answer timer still applies.
func (q *play) duration(fallback int) int {
	if n := q.source.AnswerDuration; n > 0 && n <= 86400 {
		return n
	}
	return fallback
}

func (g *Game) answerTime() int {
	if g.play.buzzIn() {
		return g.settings.AnswerTime
	}
	return g.play.duration(g.settings.AnswerTime)
}

func (g *Game) buzzTime() time.Duration {
	return time.Duration(g.play.duration(g.settings.BuzzTime)) * time.Second
}

// If the first buzz beats the metadata, the host can report it when the
// buzzer reopens. Never extend the separate spoken answer timer.
func (g *Game) canReportPlayback() bool {
	q := g.play
	if g.awaitMedia {
		return true
	}
	if !g.settings.AutoOpen || g.deadline.IsZero() || q.playbackLocked || len(q.starts) == 0 {
		return false
	}
	if g.phase == "answer" && q.buzzIn() {
		return false
	}
	switch g.phase {
	case "read", "buzz", "answer", "write":
		return true
	}
	return false
}

func (g *Game) open(now time.Time) {
	q := g.play
	if g.phase == "read" {
		q.elapsed = g.phaseElapsed(now)
		if q.buzzIn() {
			q.playback = q.allowance(g.buzzTime())
		}
	}
	switch {
	case q.buzzIn():
		g.openBuzz(now)
	case q.kind == "stakeAll" || q.kind == "forAll":
		if !g.hasEligible() {
			g.reveal(now)
			return
		}
		g.enter("write")
		g.timer(now, q.duration(g.settings.WriteTime))
	case g.playing(g.player(q.active)):
		g.answer(q.active, now)
	default:
		g.reveal(now)
	}
}

func (g *Game) openBuzz(now time.Time) {
	g.play.active = ""
	if g.play.revealed || !slices.ContainsFunc(g.players, func(p *Player) bool { return p.Eligible && !p.Tried }) {
		g.reveal(now)
		return
	}
	// A player left an open race. Keep the remaining players' turn and timer.
	if g.phase == "buzz" {
		return
	}
	g.enter("buzz")
	if thinking := g.buzzTime(); thinking > 0 {
		g.setTimer(now, thinking+g.play.playback)
	}
}

func (g *Game) answer(id string, now time.Time) {
	g.play.active = id
	g.enter("answer")
	g.timer(now, g.answerTime())
}

func (g *Game) submit(p *Player, text string, now time.Time) error {
	if err := recordAnswer(p, g.play.source, text); err != nil {
		return err
	}
	if g.phase == "write" && g.play.source.FirstCorrect {
		g.play.submissions = append(g.play.submissions, p.ID)
	}
	if g.phase == "answer" {
		g.enter("answer")
	} else if g.allReady() {
		g.nextJudge(now)
	}
	return nil
}

// Checking a key costs the host their attempt. A simultaneous text submission
// from another player stays valid because the answering turn does not change.
func (g *Game) check(host *Player) {
	if g.checkedKeys == nil {
		g.checkedKeys = make(map[*model.Question]bool)
	}
	g.checkedKeys[g.play.source] = true
	g.play.checked = true
	if !g.play.buzzIn() {
		return
	}
	host.Tried = true
	// Undoing a previous ruling cannot undo knowledge of the answer.
	if c := g.ruling; c != nil && c.play.source == g.play.source {
		c.play.checked = true
		prior := c.players[host.ID]
		prior.Tried = true
		c.players[host.ID] = prior
	}
}

func (g *Game) judge(correct bool, now time.Time) {
	q := g.play
	p := g.player(q.active)
	amount := q.price
	if p.Bet != nil {
		p.scoreBeforeBet = p.Score
		amount = *p.Bet
	}
	p.Correct = &correct
	switch {
	case correct:
		p.Score = min(scoreLimit, p.Score+amount)
	case q.kind == "noRisk":
		// This question carries no penalty.
	case g.settings.Penalty || q.kind == "stake" || q.kind == "stakeAll":
		p.Score = max(-scoreLimit, p.Score-amount)
	}

	switch {
	case g.phase == "judge" && correct && q.source.FirstCorrect:
		g.reveal(now)
	case g.phase == "judge":
		g.nextJudge(now)
	case correct:
		g.chooser = p.ID
		g.reveal(now)
	case q.buzzIn():
		p.Tried = true
		g.openBuzz(now)
	default:
		g.reveal(now)
	}
}

func (g *Game) reveal(now time.Time) {
	// Once everyone has seen the key, a full board replay treats all players alike.
	delete(g.checkedKeys, g.play.source)

	// Undo may outlive this question on the board. Preserve the ruling for
	// correction, but never restore an opportunity to answer a known key.
	if c := g.ruling; c != nil && c.play.source == g.play.source {
		c.play.revealed = true
		c.remaining = 0
	}

	if g.play.source.Target != nil {
		// Even an early reveal needs the image that the point belongs to.
		g.play.part = len(g.play.content)
	}
	if len(g.play.answers) > 0 {
		g.play.answerPart = 1
	}
	g.showAnswer(now)
}
