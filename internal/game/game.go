package game

import (
	"crypto/rand"
	"errors"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"quizlan/internal/model"
)

// One Game is owned by a single room. Its caller serializes all access.
type Game struct {
	pack     *model.Package
	info     *PackageInfo
	settings Settings
	players  []*Player
	solo     bool

	phase    string
	turn     uint64
	phaseID  uint64
	deadline time.Time
	pausedAt time.Time
	presentation

	round             int
	board             []Theme
	chooser           string
	play              *play
	selection, ruling *checkpoint
	checkedKeys       map[*model.Question]bool // Private checks survive restoring a board checkpoint.
}

func New() *Game {
	return &Game{
		phase:    "lobby",
		turn:     1,
		settings: Settings{FalseStarts: "all", ReadingSpeed: 20, FalseStartTime: 3, AutoOpen: true, Penalty: true, BuzzTime: 15, AnswerTime: 10, WriteTime: 30},
	}
}

// SetPackage takes ownership of a read-only question set. Failed imports do
// not change the selected package or invalidate commands from the lobby.
func (g *Game) SetPackage(pack *model.Package) error {
	if g.phase != "lobby" {
		return errors.New("Пакет можно сменить в лобби")
	}
	if pack == nil {
		return errors.New("Пакет не выбран")
	}
	info := Describe(pack)
	if info.Questions == 0 {
		return errors.New("В пакете нет доступных вопросов")
	}

	info.SessionID = rand.Text()
	g.pack, g.info = pack, info
	g.turn++
	return nil
}

func Describe(pack *model.Package) *PackageInfo {
	if pack == nil {
		return nil
	}
	info := &PackageInfo{
		Name: pack.Name, Author: pack.Author, Version: pack.Version,
		Logo: pack.Logo, Restriction: pack.Restriction, Difficulty: pack.Difficulty,
		Date: pack.Date, Language: pack.Language, Tags: pack.Tags,
		Comments: pack.Comments, Warnings: pack.Warnings, Rounds: len(pack.Rounds),
	}
	for _, r := range pack.Rounds {
		for _, t := range r.Themes {
			for _, q := range t.Questions {
				if q.Price >= 0 {
					info.Questions++
				}
			}
		}
	}
	return info
}

func (g *Game) CanJoin(id, name, role string) error {
	name = strings.TrimSpace(name)
	if name == "" || utf8.RuneCountInString(name) > 24 || strings.IndexFunc(name, unicode.IsControl) >= 0 {
		return errors.New("Введите имя от 1 до 24 символов")
	}
	if id == "" || g.player(id) != nil {
		return errors.New("Недопустимый идентификатор участника")
	}
	if role != "host" && role != "player" && role != "spectator" {
		return errors.New("Неизвестная роль")
	}
	if role == "player" && g.phase == "finished" {
		return errors.New("Игра завершена. Войдите зрителем или дождитесь новой игры")
	}
	for _, p := range g.players {
		if strings.EqualFold(name, p.Name) {
			return errors.New("Такое имя уже занято")
		}
		if role == "host" && p.Role == "host" {
			return errors.New("В комнате уже есть ведущий")
		}
	}

	return nil
}

func (g *Game) Join(id, name, role string) error {
	if err := g.CanJoin(id, name, role); err != nil {
		return err
	}
	p := &Player{ID: id, Name: strings.TrimSpace(name), Role: role, Online: true}
	g.players = append(g.players, p)
	if role == "player" {
		p.Waiting = g.board != nil && (g.pack.Rounds[g.round].Final || g.play != nil && g.phase != "give")
		if !p.Waiting {
			g.clearHistory()
		}
		if g.chooser == "" && g.board != nil && g.canPlayRound(p) {
			g.chooser = id
		}
		if g.phase == "give" {
			g.recipients()
		}
	}
	return nil
}

func (g *Game) player(id string) *Player {
	for _, p := range g.players {
		if p.ID == id {
			return p
		}
	}
	return nil
}

func (g *Game) playing(p *Player) bool {
	return p != nil && (p.Role == "player" || (g.solo || g.settings.HostPlays) && p.Role == "host")
}

func (g *Game) SetOnline(id string, online bool) {
	if p := g.player(id); p != nil {
		p.Online = online
	}
}

// Leave is a permanent removal. Transient disconnects only call SetOnline,
// keeping the same score, submitted answer, and right to play on reconnect.
func (g *Game) Leave(id string) {
	i := slices.IndexFunc(g.players, func(p *Player) bool { return p.ID == id })
	if i < 0 {
		return
	}
	p := g.players[i]
	g.players = slices.Delete(g.players, i, i+1)
	if !g.playing(p) {
		return
	}
	g.clearHistory()
	if g.board == nil {
		return
	}
	if g.chooser == id {
		g.chooser = g.firstPlayer()
		// Only the chooser's own decisions change hands. Preserve in-flight
		// buzzes, bets and answers while their original window is still open.
		switch g.phase {
		case "board", "eliminate", "give":
			g.turn++
		}
	}
	q := g.play
	if q == nil || g.phase == "reveal" {
		return
	}
	now := time.Now()
	if !g.pausedAt.IsZero() {
		now = g.pausedAt
	}
	switch {
	case g.chooser == "":
		g.reveal(now)
	case g.phase == "buzz":
		g.openBuzz(now)
	case g.phase == "give":
		g.recipients()
	case g.phase == "bid":
		g.removeBidder(id, now)
	case g.phase == "bet" && g.allReady():
		g.closeBets(now)
	case g.phase == "write" && g.allReady():
		g.nextJudge(now)
	case g.phase == "judge" && q.active == id:
		g.nextJudge(now)
	case q.active == id:
		if q.buzzIn() {
			g.openBuzz(now)
		} else {
			g.reveal(now)
		}
	}
}

// Changing turn invalidates old button presses without invalidating concurrent
// private submissions on the same turn.
func (g *Game) enter(phase string) {
	g.phase, g.deadline = phase, time.Time{}
	g.presentation = presentation{}
	g.turn++
	g.phaseID = g.turn
}

// Tick advances at most one phase. A delayed server tick never uses up the
// next player's time budget. Oral answers always get a human ruling.
func (g *Game) Tick(now time.Time) bool {
	if !g.pausedAt.IsZero() {
		return false
	}
	changed := false
	for _, p := range g.players {
		if p.FalseStartUntil != 0 && p.FalseStartUntil <= now.UnixMilli() {
			p.FalseStartUntil = 0
			changed = true
		}
	}
	if g.deadline.IsZero() || now.Before(g.deadline) {
		return changed
	}
	switch g.phase {
	case "read":
		if g.play.part == len(g.play.content) {
			g.open(now)
		} else {
			g.read(now)
		}
	case "buzz":
		g.reveal(now)
	case "reveal":
		g.afterReveal(now)
	case "answer":
		g.enter("answer") // End text input, keep the host's decision open.
	case "write":
		g.nextJudge(now)
	default:
		return false
	}
	return true
}

// Apply checks the same capabilities advertised to the client. A caller
// should Tick before Apply to broadcast timer transitions even on stale input.
func (g *Game) Apply(id string, c Command, now time.Time) error {
	g.Tick(now)
	if c.Turn != g.turn {
		return errors.New("Ход уже изменился")
	}
	p := g.player(id)
	if !slices.Contains(g.actions(p), c.Action) {
		return errors.New("Сейчас это действие недоступно")
	}

	switch c.Action {
	case "settings":
		s := c.Settings
		if s == nil || min(s.BuzzTime, s.AnswerTime, s.WriteTime) < 0 || max(s.BuzzTime, s.AnswerTime, s.WriteTime) > 600 {
			return errors.New("Укажите время от 0 до 600 секунд")
		}
		if g.phase != "lobby" && s.HostPlays != g.settings.HostPlays {
			return errors.New("Участие ведущего можно изменить только в комнате ожидания")
		}
		next := *s
		if next.FalseStarts == "" {
			next.FalseStarts = g.settings.FalseStarts
		}
		if next.ReadingSpeed == 0 {
			next.ReadingSpeed = g.settings.ReadingSpeed
		}
		if next.FalseStartTime == 0 {
			next.FalseStartTime = g.settings.FalseStartTime
		}
		if next.FalseStarts != "all" && next.FalseStarts != "text" && next.FalseStarts != "off" {
			return errors.New("Неизвестный режим фальстарта")
		}
		if next.ReadingSpeed < 5 || next.ReadingSpeed > 60 || next.FalseStartTime < 1 || next.FalseStartTime > 10 {
			return errors.New("Задайте скорость от 5 до 60 знаков в секунду и блокировку от 1 до 10 секунд")
		}
		if next == g.settings {
			return nil
		}
		g.settings = next
		g.clearHistory()
		g.turn++
	case "start":
		g.solo = !slices.ContainsFunc(g.players, func(p *Player) bool { return p.Role == "player" })
		g.startRound(0, now)
	case "finish":
		g.clearHistory()
		g.finish()
	case "reset":
		g.clearHistory()
		g.checkedKeys = nil
		g.reset()
	case "round":
		g.clearHistory()
		g.startRound(g.round+1, now)
	case "pause":
		g.pausedAt = now
		g.turn++
	case "resume":
		if !g.deadline.IsZero() {
			g.deadline = g.deadline.Add(now.Sub(g.pausedAt))
		}
		for _, player := range g.players {
			if player.FalseStartUntil != 0 {
				player.FalseStartUntil += now.Sub(g.pausedAt).Milliseconds()
			}
		}
		g.pausedAt = time.Time{}
		g.turn++
	case "score":
		target := g.player(c.Player)
		if !g.playing(target) || c.Amount < -scoreLimit || c.Amount > scoreLimit {
			return errors.New("Проверьте игрока и значение счёта")
		}
		if c.ExpectedScore != nil && target.Score != *c.ExpectedScore {
			return errors.New("Счёт уже изменился. Проверьте новое значение")
		}
		if target.Score == c.Amount {
			return nil
		}
		target.Score = c.Amount
		target.Waiting = false
		g.clearHistory()
		// Only invalidate decisions that depend on the adjusted score.
		switch g.phase {
		case "eliminate":
			previous := g.chooser
			g.refreshFinalists()
			if g.chooser != previous {
				g.turn++
			}
		case "bid":
			g.refreshBid(now)
		case "bet":
			g.refreshBets(now)
		}
	case "chooser":
		if !g.canPlayRound(g.player(c.Player)) {
			return errors.New("Выберите игрока")
		}
		if g.chooser == c.Player {
			return nil
		}
		g.chooser = c.Player
		g.clearHistory()
		g.turn++
	case "pick":
		if !g.available(c.Theme, c.Question) {
			return errors.New("Вопрос недоступен")
		}
		g.pick(c.Theme, c.Question, now)
	case "eliminate":
		return g.eliminate(c.Theme, now)
	case "give":
		return g.give(c.Player, now)
	case "price":
		return g.choosePrice(c.Amount, now)
	case "bid", "allIn", "pass":
		return g.bid(c, now)
	case "bet":
		return g.bet(p, c.Amount, now)
	case "next":
		if g.phase == "reveal" {
			g.afterReveal(now)
		} else {
			g.read(now)
		}
	case "open":
		g.open(now)
	case "playback":
		if c.Amount < 1 || c.Amount > 3600 {
			return errors.New("Укажите длительность от 1 до 3600 секунд")
		}
		return g.reportPlayback(c, now)
	case "falseStart":
		p.FalseStartUntil = now.UnixMilli() + int64(g.settings.FalseStartTime)*1000
	case "buzz":
		// The player pauses here. Save only the unused media time before
		// the answer replaces the deadline. Each reopening gets fresh thinking time.
		g.play.interrupt(g.phaseElapsed(now))
		g.answer(p.ID, now)
	case "submit":
		return g.submit(p, c.Text, now)
	case "close":
		if g.phase == "bet" {
			g.closeBets(now)
		} else {
			g.nextJudge(now)
		}
	case "check":
		g.check(p)
	case "correct", "wrong":
		g.ruling = g.save(now)
		g.judge(c.Action == "correct", now)
	case "undo":
		g.restore(g.ruling, now)
	case "back":
		g.restore(g.selection, now)
	case "retry":
		active := g.player(g.play.active)
		active.Answer, active.Point, active.Suggested = "", nil, nil
		g.openBuzz(now)
	case "reveal":
		g.reveal(now)
	}
	return nil
}
