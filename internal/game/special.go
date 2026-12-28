package game

import (
	"errors"
	"slices"
	"time"
)

func (g *Game) recipients() {
	canKeep := g.play.source.Self || !slices.ContainsFunc(g.players, func(p *Player) bool {
		return g.playing(p) && p.ID != g.chooser
	})
	for _, p := range g.players {
		p.Eligible = g.playing(p) && (p.ID != g.chooser || canKeep)
	}
}

// A secret with no explicit price permits just the two round extremes.
func (g *Game) secretRange() (int, int, int) {
	src := g.play.source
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
	if !g.playing(g.player(g.chooser)) {
		g.reveal(now)
		return
	}
	q.bidders = append(q.bidders, g.chooser)
	for _, p := range g.players {
		if g.playing(p) && p.Online && p.ID != g.chooser && p.Score >= q.price {
			q.bidders = append(q.bidders, p.ID)
		}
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
			q.bidders = append(q.bidders, q.leader)
		}
		q.leader, q.price, q.allIn = q.active, c.Amount, c.Action == "allIn"
	}
	q.bidders = q.bidders[1:]
	g.advanceBid(now)
	return nil
}

func (g *Game) advanceBid(now time.Time) {
	q := g.play
	for len(q.bidders) > 0 {
		p := g.player(q.bidders[0])
		if p != nil && (q.leader == "" || p.Score > q.price) {
			q.active = p.ID
			g.enter("bid")
			return
		}
		q.bidders = q.bidders[1:]
	}

	if q.leader == "" {
		g.reveal(now)
		return
	}
	q.active = q.leader
	g.read(now)
}
