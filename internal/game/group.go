package game

import (
	"errors"
	"slices"
	"time"
)

// Finalists keep their seats through a disconnect. Only Leave removes a seat.
func (g *Game) betCandidate(p *Player) bool {
	return g.playing(p) && (p.Online || g.pack.Rounds[g.round].Final)
}

func (g *Game) hasPositiveScore() bool {
	return slices.ContainsFunc(g.players, func(p *Player) bool {
		return g.betCandidate(p) && p.Score > 0
	})
}

// Simultaneous questions collect sealed bets and/or written answers.
// Keep the roster fixed until judging so a late join cannot delay everyone.
func (g *Game) startGroup(now time.Time) {
	if g.play.kind == "stakeAll" {
		positive := g.hasPositiveScore()
		for _, p := range g.players {
			p.Eligible = g.betCandidate(p) && (!positive || p.Score > 0)
		}
		g.enter("bet")
		return
	}
	for _, p := range g.players {
		p.Eligible = g.playing(p) && p.Online
	}
	g.read(now)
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
	participants := 0
	for _, p := range g.players {
		if !p.Eligible {
			continue
		}
		if p.Bet == nil {
			low, _ := g.betRange(p)
			p.Bet = &low
		}
		p.Eligible = *p.Bet > 0
		if p.Eligible {
			participants++
		}
	}
	if participants == 0 {
		g.reveal(now)
	} else {
		g.read(now)
	}
}

func (g *Game) nextJudge(now time.Time) {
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
