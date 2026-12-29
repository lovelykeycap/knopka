package game

import (
	"errors"
	"slices"
	"time"
)

func (g *Game) hasEligible() bool {
	return slices.ContainsFunc(g.players, func(p *Player) bool { return p.Eligible })
}

// Simultaneous questions collect sealed bets and/or written answers.
// Keep the roster fixed until judging so a late join cannot delay everyone.
func (g *Game) startGroup(now time.Time) {
	final := g.pack.Rounds[g.round].Final
	for _, p := range g.players {
		p.Eligible = g.canPlayRound(p) && (final || p.Online)
	}
	if !g.hasEligible() {
		g.reveal(now)
		return
	}
	if g.play.kind == "stakeAll" {
		g.enter("bet")
		if !final {
			// Finals already have a fixed roster and a score cutoff.
			for _, p := range g.players {
				p.betSeat = p.Eligible
			}
			g.refreshBets(now)
		}
		return
	}
	g.read(now)
}

// Score corrections can change both eligibility and the maximum bet.
// Retain valid submissions and let affected players place a new bet.
func (g *Game) refreshBets(now time.Time) {
	if g.pack.Rounds[g.round].Final {
		g.refreshFinalists()
		for _, p := range g.players {
			p.Eligible = g.canPlayRound(p)
		}
	} else {
		positive := slices.ContainsFunc(g.players, func(p *Player) bool {
			return p.betSeat && p.Score > 0
		})
		for _, p := range g.players {
			p.Eligible = p.betSeat && (!positive || p.Score > 0)
		}
	}
	for _, p := range g.players {
		if p.Bet != nil {
			low, high := g.betRange(p)
			if !p.Eligible || *p.Bet < low || *p.Bet > high {
				p.Bet = nil
			}
		}
	}
	if g.allReady() {
		if !g.pausedAt.IsZero() {
			now = g.pausedAt
		}
		g.closeBets(now)
	}
}

func (g *Game) betRange(p *Player) (int, int) {
	low := 0
	if g.pack.Rounds[g.round].Final {
		low = 1
	}
	high := p.Score
	if high <= 0 {
		// A standalone final without previous rounds still needs to be playable.
		high = max(1, g.play.price)
	}
	return low, high
}

func (g *Game) bet(p *Player, amount int, now time.Time) error {
	low, high := g.betRange(p)
	if amount < low || amount > high {
		return errors.New("Ставка вне доступного диапазона")
	}
	p.Bet = &amount
	if g.allReady() {
		g.closeBets(now)
	}
	return nil
}

func (g *Game) ready(p *Player) bool {
	switch g.phase {
	case "bet":
		return p.Bet != nil
	case "write", "answer", "judge":
		return p.Answer != ""
	}
	return false
}

func (g *Game) allReady() bool {
	for _, p := range g.players {
		if p.Eligible && !g.ready(p) {
			return false
		}
	}
	return true
}

func (g *Game) closeBets(now time.Time) {
	for _, p := range g.players {
		if !p.Eligible {
			continue
		}
		if p.Bet == nil {
			low, _ := g.betRange(p)
			p.Bet = &low
		}
		p.Eligible = *p.Bet > 0
	}
	if !g.hasEligible() {
		g.reveal(now)
	} else {
		g.read(now)
	}
}

func (g *Game) nextJudge(now time.Time) {
	if g.play.source.FirstCorrect {
		for _, id := range g.play.submissions {
			if p := g.player(id); p != nil && p.Eligible && p.Correct == nil {
				g.play.active = id
				g.enter("judge")
				return
			}
		}
		g.play.active = ""
		g.reveal(now)
		return
	}
	for _, p := range g.players {
		if p.Eligible && p.Correct == nil {
			g.play.active = p.ID
			g.enter("judge")
			return
		}
	}
	g.play.active = ""
	g.reveal(now)
}
