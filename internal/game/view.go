package game

import (
	"slices"
	"strings"

	"quizlan/internal/model"
)

// View builds a recipient-specific snapshot. Package metadata and items are
// immutable. Mutable board cells and players are copied before publication.
func (g *Game) View(id string) Snapshot {
	me := g.player(id)
	host := me != nil && me.Role == "host"
	s := Snapshot{
		Duration: g.duration.Milliseconds(), ReadingDuration: g.reading.Milliseconds(),
		Me: id, Turn: g.turn, Phase: g.phase, PhaseID: g.phaseID, Actions: g.actions(me),
		Players: make([]Player, 0, len(g.players)), Settings: g.settings,
		Package: g.info, Solo: g.solo, Chooser: g.chooser,
		Paused: !g.pausedAt.IsZero(), Round: g.round,
	}
	// Import diagnostics may contain filenames that give away an answer.
	if g.info != nil && (!host || g.phase != "lobby") {
		info := *g.info
		info.Warnings = nil
		s.Package = &info
	}
	if !g.deadline.IsZero() {
		if s.Paused {
			s.Remaining = max(0, g.deadline.Sub(g.pausedAt).Milliseconds())
		} else {
			s.Deadline = g.deadline.UnixMilli()
		}
	}
	if g.board != nil {
		r := &g.pack.Rounds[g.round]
		s.RoundName, s.Final = r.Name, r.Final
		if g.play == nil {
			s.Board = cloneBoard(g.board)
		}
	}
	canSeeKey := g.play != nil && (g.phase == "reveal" ||
		host && (!g.playing(me) || g.play.checked || g.play.revealed || g.phase == "judge"))
	for _, player := range g.players {
		p := *player
		p.Ready = g.ready(player)
		if g.phase == "eliminate" {
			p.Eligible = g.canPlayRound(player)
		}
		// During judging, even a score delta would give away a sealed bet.
		if g.phase == "judge" && !host && p.ID != id && p.Bet != nil && p.Correct != nil {
			p.Score, p.Correct = p.scoreBeforeBet, nil
		}
		if p.ID != id && g.phase != "reveal" && !(host && (g.phase == "answer" || g.phase == "judge")) {
			p.Bet, p.Answer, p.Point = nil, "", nil
		}
		if !canSeeKey || p.Answer == "" {
			p.Suggested = nil
		}
		s.Players = append(s.Players, p)
	}
	if g.play != nil {
		s.Question = g.questionView(me, host, canSeeKey)
	}
	return s
}

func visibleItems(items []model.Item, host bool) []model.Item {
	if host {
		return items
	}
	var result []model.Item
	for _, item := range items {
		if item.Placement != "replic" {
			result = append(result, item)
		}
	}
	return result
}

// A standalone media fragment still needs the prompt from the previous
// screen. Host-only notes are never part of a shared prompt.
func (q *play) context() string {
	for i := q.part - 1; i >= 0; i-- {
		var lines []string
		for _, item := range q.content[i] {
			if item.Type == "text" && !item.Option && (item.Placement == "" || item.Placement == "screen") && item.Text != "" {
				if i == q.part-1 {
					return ""
				}
				lines = append(lines, item.Text)
			}
		}
		if len(lines) > 0 {
			return strings.Join(lines, "\n")
		}
	}
	return ""
}

// A point answer needs the most recent shared image even when a separate
// prompt ends the question. Keep each snapshot usable after reconnecting.
func (q *play) withPointImage(items []model.Item) []model.Item {
	for i, group := range slices.Backward(q.content) {
		for _, item := range slices.Backward(group) {
			if item.Type != "image" || item.Placement == "replic" {
				continue
			}
			if i == q.part-1 {
				return items
			}
			return append([]model.Item{item}, items...)
		}
	}
	return items
}

func (g *Game) questionView(me *Player, host, canSeeKey bool) *Question {
	q := g.play
	v := &Question{
		ID: q.id, Type: q.kind, Theme: q.theme, Price: q.price,
		Active: q.active, Leader: q.leader, AllIn: q.allIn,
		Part: q.part, Parts: len(q.content),
	}
	if q.part > 0 {
		v.Content = visibleItems(q.content[q.part-1], host)
		v.Context = q.context()
		if q.part == len(q.content) {
			v.AnswerType, v.AnswerOptions = q.source.AnswerType, q.source.AnswerOptions
			v.AnswerDuration, v.AnswerDeviation = q.source.AnswerDuration, q.source.AnswerDeviation
			if v.AnswerType == "point" {
				v.Content = q.withPointImage(v.Content)
			}
		}
	}
	if canSeeKey {
		v.Right, v.Wrong, v.Comments = q.source.Right, q.source.Wrong, q.source.Comments
		if q.source.Target != nil {
			v.Right = nil
			if v.AnswerType == "point" {
				v.Target = q.source.Target
				v.ExtraTargets = q.source.ExtraTargets
			}
		}
	}
	if host && canSeeKey {
		v.ShowmanComments = q.source.ShowmanComments
		if (g.phase == "answer" || g.phase == "judge") && len(v.Right) == 0 && v.Target == nil {
			v.KeyContent = q.source.Answer
		}
	}
	switch g.phase {
	case "reveal":
		v.Part, v.Parts = q.answerPart, len(q.answers)
		if q.answerPart > 0 {
			v.Answer = visibleItems(q.answers[q.answerPart-1], host)
		}
	case "give", "price":
		if g.phase == "give" && q.kind != "secretPublicPrice" && (!host || g.playing(me)) {
			v.Theme = ""
		} else {
			v.Min, v.Max, v.Step = g.secretRange()
		}
	case "bid":
		v.Min, v.Max = g.bidRange()
		v.Step = 1
	case "bet":
		if me != nil && me.Eligible {
			v.Min, v.Max = g.betRange(me)
			v.Step = 1
		}
	}
	q.addMediaTiming(v, g.phase)
	return v
}

// A single capability list drives both the UI and command authorization.
func (g *Game) actions(p *Player) []string {
	a := []string{}
	if p == nil || !p.Online || p.Role == "spectator" {
		return a
	}
	host := p.Role == "host"
	if host && g.pausedAt.IsZero() {
		// During private judging a playing host already knows the answers
		// and bets. Only allow replay once the result is public.
		if g.selection != nil && !(g.phase == "judge" && g.playing(p)) {
			a = append(a, "back")
		}
		if g.ruling != nil {
			a = append(a, "undo")
		}
	}
	if g.phase == "lobby" {
		if host {
			a = append(a, "settings")
			if g.pack != nil {
				a = append(a, "start")
			}
		}
		return a
	}
	if g.phase == "finished" {
		if host {
			a = append(a, "score", "reset")
		}
		return a
	}
	q := g.play
	// Once the question has been shown, keep its agreed stakes intact until reveal.
	lockedStake := q != nil && (q.kind == "stake" || q.kind == "stakeAll") &&
		g.phase != "bet" && g.phase != "bid" && g.phase != "reveal"
	if host && !lockedStake {
		a = append(a, "score")
	}
	if !g.pausedAt.IsZero() {
		if host {
			a = append(a, "resume", "finish", "reset")
		}
		return a
	}

	if host {
		a = append(a, "pause", "finish", "reset")
		if g.round+1 < len(g.pack.Rounds) {
			a = append(a, "round")
		}
		if q != nil && g.phase != "reveal" && g.phase != "judge" {
			a = append(a, "reveal")
		}
		if q != nil && g.canReportPlayback() {
			a = append(a, "playback")
		}
	}
	switch g.phase {
	case "board", "eliminate":
		if host {
			a = append(a, "chooser", "settings")
		}
		if host || p.ID == g.chooser {
			if g.phase == "board" {
				a = append(a, "pick")
			} else {
				a = append(a, "eliminate")
			}
		}
	case "give":
		if host || p.ID == g.chooser {
			a = append(a, "give")
		}
	case "price":
		if host || p.ID == q.active {
			a = append(a, "price")
		}
	case "bid":
		if host || p.ID == q.active {
			low, _ := g.bidRange()
			active := g.player(q.active)
			if !q.allIn && (q.leader == "" || active != nil && active.Score >= low) {
				a = append(a, "bid")
			}
			if active != nil && active.Score > 0 && active.Score >= low {
				a = append(a, "allIn")
			}
			if q.leader != "" || len(q.bidders) > 1 {
				a = append(a, "pass")
			}
		}
	case "bet", "write":
		if host {
			a = append(a, "close")
		}
		if p.Eligible && !g.ready(p) {
			if g.phase == "bet" {
				a = append(a, "bet")
			} else {
				a = append(a, "submit")
			}
		}
	case "read":
		if g.settings.FalseStarts != "off" && q.buzzIn() && p.Eligible && !p.Tried && p.FalseStartUntil == 0 {
			a = append(a, "falseStart")
		}
		if host {
			if q.part < len(q.content) {
				a = append(a, "next")
			} else {
				a = append(a, "open")
			}
		}
	case "buzz":
		if p.Eligible && !p.Tried && p.FalseStartUntil == 0 {
			a = append(a, "buzz")
		}
	case "answer", "judge":
		answering := g.phase == "answer" && !q.revealed
		if host {
			if answering && g.playing(p) && !q.checked {
				a = append(a, "check")
			}
			a = append(a, "correct", "wrong")
			if answering && q.buzzIn() {
				a = append(a, "retry")
			}
		}
		if answering && p.ID == q.active && (!host || !q.checked) && p.Answer == "" && (g.answerTime() == 0 || !g.deadline.IsZero()) {
			a = append(a, "submit")
		}
	case "reveal":
		if host {
			a = append(a, "next")
		}
	}
	return a
}
