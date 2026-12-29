package game

import (
	"errors"
	"slices"
	"time"
)

func (g *Game) recipients() {
	canKeep := g.play.source.Self || !slices.ContainsFunc(g.players, func(p *Player) bool {
		return g.canPlayRound(p) && p.ID != g.chooser
	})
	for _, p := range g.players {
		p.Eligible = g.canPlayRound(p) && (p.ID != g.chooser || canKeep)
	}
}

// An explicit zero range offers the two round extremes.
func (g *Game) secretRange() (int, int, int) {
	src := g.play.source
	if src.UseNominal {
		price := min(src.Price, scoreLimit)
		return price, price, 1
	}
	low, high := min(max(src.Min, 0), scoreLimit), min(max(src.Max, 0), scoreLimit)
	if low == 0 && high == 0 {
		for _, t := range g.board {
			for _, c := range t.Cells {
				if c.Price <= 0 {
					continue
				}
				n := min(c.Price, scoreLimit)
				if low == 0 || n < low {
					low = n
				}
				high = max(high, n)
			}
		}
	}
	high = max(low, high)
	step := src.Step
	if step <= 0 || step > scoreLimit {
		step = max(1, high-low)
	}
	return low, high, step
}

func (g *Game) give(id string, now time.Time) error {
	if p := g.player(id); p == nil || !p.Eligible {
		return errors.New("Выберите получателя из списка")
	}
	g.play.active, g.chooser = id, id
	low, high, _ := g.secretRange()
	if low == high {
		return g.choosePrice(low, now)
	}
	g.enter("price")
	return nil
}

func (g *Game) choosePrice(price int, now time.Time) error {
	low, high, step := g.secretRange()
	if price < low || price > high || (price-low)%step != 0 {
		return errors.New("Такая стоимость недоступна")
	}
	g.play.price = price
	if g.play.kind == "secretNoQuestion" {
		g.judge(true, now)
	} else {
		g.read(now)
	}
	return nil
}

// The auction is a rotating queue. An outbid leader returns to the queue,
// whereas passing permanently removes the bidder from the current question.
func (g *Game) startBid(now time.Time) {
	q := g.play
	// Fix the seats when the question opens. Only the opener can bid
	// face value when their score is lower.
	for _, p := range g.players {
		if !g.playing(p) || !p.Online && !g.pack.Rounds[g.round].Final {
			continue
		}
		if p.ID == g.chooser {
			q.bidOrder = slices.Insert(q.bidOrder, 0, p.ID)
		} else {
			q.bidOrder = append(q.bidOrder, p.ID)
		}
	}
	// When the host picked for a disconnected chooser, another player
	// must still be able to open the auction even at the start of a game.
	if len(q.bidOrder) > 0 {
		q.bidOpener = q.bidOrder[0]
	}
	g.advanceBid(now)
}

func (g *Game) bidRange() (int, int) {
	q := g.play
	low := q.price
	if q.leader != "" {
		low++
	}
	high := low
	if p := g.player(q.active); p != nil {
		high = max(high, p.Score)
	}
	return low, high
}

func (g *Game) bid(c Command, now time.Time) error {
	q := g.play
	if c.Action != "pass" {
		low, high := g.bidRange()
		if c.Action == "allIn" {
			c.Amount = g.player(q.active).Score
		}
		if c.Amount < low || c.Amount > high {
			return errors.New("Ставка вне доступного диапазона")
		}
		if q.leader != "" {
			q.bidOrder = append(q.bidOrder, q.leader)
		}
		q.leader, q.price, q.allIn = q.active, c.Amount, c.Action == "allIn"
	}
	g.removeBidder(q.active, now)
	return nil
}

func (g *Game) removeBidder(id string, now time.Time) {
	q := g.play
	match := func(v string) bool { return v == id }
	q.bidOrder = slices.DeleteFunc(q.bidOrder, match)
	if id != q.active && id != q.leader {
		// A waiting player left. The active player's pending bid is still valid.
		q.bidders = slices.DeleteFunc(q.bidders, match)
		return
	}
	g.advanceBid(now)
}

func (g *Game) validBid(p *Player) bool {
	if !g.canPlayRound(p) {
		return false
	}
	q := g.play
	if q.allIn {
		return p.Score == q.price
	}
	return p.Score >= q.price || p.ID == q.bidOpener && q.price == min(q.source.Price, scoreLimit)
}

// A correction can change both who can bid and the amount of an all-in.
// Never silently change a committed bid or accept a tap for the old balance.
func (g *Game) refreshBid(now time.Time) {
	if !g.pausedAt.IsZero() {
		now = g.pausedAt
	}
	if g.pack.Rounds[g.round].Final {
		g.refreshFinalists()
		g.play.bidOpener = g.chooser
	}
	g.advanceBid(now)
}

func (g *Game) advanceBid(now time.Time) {
	q := g.play
	if q.leader != "" {
		p := g.player(q.leader)
		if !g.validBid(p) {
			if p != nil {
				q.bidOrder = slices.Insert(q.bidOrder, 0, p.ID)
			}
			q.leader, q.price, q.allIn = "", min(q.source.Price, scoreLimit), false
		}
	}

	q.bidders = q.bidders[:0]
	for _, id := range q.bidOrder {
		p := g.player(id)
		if !g.canPlayRound(p) {
			continue
		}
		canBid := p.Score > q.price
		if q.leader == "" {
			canBid = id == q.bidOpener || p.Score >= q.price
		}
		if canBid {
			q.bidders = append(q.bidders, id)
		}
	}
	if len(q.bidders) > 0 {
		q.active = q.bidders[0]
		g.enter("bid")
		return
	}
	q.bidOrder = nil
	if q.leader == "" {
		q.active = ""
		g.reveal(now)
		return
	}
	q.active = q.leader
	g.read(now)
}
