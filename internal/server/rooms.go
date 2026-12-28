package server

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"io"
	"math/big"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"quizlan/internal/game"
)

const maxMembers = 40

// All mutations (including timers and reconnects) and snapshot construction
// are serialized by mu. JSON encoding of game state and socket writes run
// separately, one writer per tab.
type room struct {
	mu        sync.Mutex
	code      string
	game      *game.Game
	pack      *pack
	members   map[string]*member // private login token -> participant
	chat      []chatMessage
	closed    bool
	idleSince time.Time
}

type member struct {
	id, name, role string
	tabs           map[*client]bool
	chatRate       bucket
}

type login struct {
	Code  string `json:"code"`
	Token string `json:"token"`
	ID    string `json:"id"`
}

type chatMessage struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Text string `json:"text"`
	At   int64  `json:"at"`
}

func (s *Server) create(w http.ResponseWriter, req *http.Request) {
	u, err := s.readUpload(w, req)
	if err != nil {
		formError(w, err)
		return
	}
	p := u.file
	defer func() {
		if p != nil {
			p.close()
		}
	}()

	r := &room{
		game: game.New(), members: make(map[string]*member),
		idleSince: time.Now(), chat: []chatMessage{},
	}
	host, err := r.add(u.name, "host")
	if err != nil {
		fail(w, http.StatusBadRequest, err.Error())
		return
	}
	if u.key != "" {
		p = s.claim(u.key)
		if p == nil {
			fail(w, http.StatusGone, "Срок хранения пака истёк. Загрузите его ещё раз")
			return
		}
	} else if p == nil {
		p = newPack(s.demo, nil, "")
	}
	if err := r.game.SetPackage(p.data); err != nil {
		fail(w, http.StatusBadRequest, err.Error())
		return
	}
	r.pack = p
	if !s.register(r) {
		fail(w, http.StatusServiceUnavailable, "Сейчас нельзя открыть новую комнату. Закройте неиспользуемые комнаты")
		return
	}
	p = nil // The registered room now owns the archive.
	host.Code = r.code
	writeJSON(w, http.StatusCreated, host)
}

func (s *Server) register(r *room) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	select {
	case <-s.done:
		return false
	default:
	}
	if len(s.rooms) >= maxRooms {
		return false
	}
	for {
		number, _ := rand.Int(rand.Reader, big.NewInt(9000))
		code := strconv.Itoa(1000 + int(number.Int64()))
		if s.rooms[code] == nil {
			r.code = code
			s.rooms[code] = r
			return true
		}
	}
}

func (s *Server) roomInfo(w http.ResponseWriter, req *http.Request) {
	r := s.lookup(req.PathValue("code"))
	if r == nil {
		fail(w, http.StatusNotFound, "Комната не найдена")
		return
	}
	r.mu.Lock()
	closed := r.closed
	title, count, phase := r.pack.data.Name, len(r.members), r.game.View("").Phase
	r.mu.Unlock()
	if closed {
		fail(w, http.StatusNotFound, "Комната закрыта")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"title": title, "count": count, "phase": phase})
}

func (s *Server) join(w http.ResponseWriter, req *http.Request) {
	r := s.lookup(req.PathValue("code"))
	if r == nil {
		fail(w, http.StatusNotFound, "Комната не найдена. Проверьте код")
		return
	}
	var input struct{ Name, Role string }
	data, err := io.ReadAll(http.MaxBytesReader(w, req.Body, 4096))
	if err != nil || json.Unmarshal(data, &input) != nil || (input.Role != "player" && input.Role != "spectator") {
		fail(w, http.StatusBadRequest, "Укажите имя и выберите роль игрока или зрителя")
		return
	}

	r.mu.Lock()
	login, err := r.add(input.Name, input.Role)
	if err == nil {
		r.broadcast()
	}
	r.mu.Unlock()
	if err != nil {
		fail(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, login)
}

func (r *room) add(name, role string) (login, error) {
	if r.closed {
		return login{}, errors.New("Комната закрыта")
	}
	if len(r.members) >= maxMembers {
		return login{}, errors.New("В комнате нет свободных мест")
	}
	user := &member{id: rand.Text()[:12], name: strings.TrimSpace(name), role: role, tabs: make(map[*client]bool)}
	if err := r.game.Join(user.id, user.name, role); err != nil {
		return login{}, err
	}
	r.game.SetOnline(user.id, false)
	token := rand.Text()
	r.members[token] = user
	return login{Code: r.code, ID: user.id, Token: token}, nil
}

func (r *room) connect(c *client, token string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	member := r.members[token]
	if r.closed || member == nil || len(member.tabs) >= 8 {
		return false
	}
	c.user = member
	member.tabs[c] = true
	r.idleSince = time.Time{}
	r.game.SetOnline(member.id, true)
	r.broadcast()
	c.send(r.history())
	return true
}

func (r *room) disconnect(c *client) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if !r.closed && c.user.tabs[c] {
		delete(c.user.tabs, c)
		if len(c.user.tabs) == 0 {
			r.game.SetOnline(c.user.id, false)
			r.broadcast()
			r.checkIdle()
		}
	}
}

func (r *room) checkIdle() {
	for _, m := range r.members {
		if len(m.tabs) != 0 {
			return
		}
	}
	r.idleSince = time.Now()
}

func (r *room) shutdown(reason string) {
	if r.closed {
		return
	}
	r.closed = true
	for _, m := range r.members {
		for c := range m.tabs {
			c.stop(reason)
		}
	}
}

func (r *room) removeMember(id, reason string) bool {
	for token, user := range r.members {
		if user.id != id || user.role == "host" {
			continue
		}
		for tab := range user.tabs {
			tab.stop(reason)
		}
		clear(user.tabs)
		delete(r.members, token)
		r.game.Leave(id)
		r.broadcast()
		r.checkIdle()
		return true
	}
	return false
}

func (r *room) tick() {
	r.mu.Lock()
	defer r.mu.Unlock()
	if !r.closed && r.game.Tick(time.Now()) {
		r.broadcast()
	}
}

func (r *room) broadcast() {
	for _, m := range r.members {
		if len(m.tabs) == 0 {
			continue
		}
		// Different roles and players may see different answers or bets.
		state := r.game.View(m.id)
		for c := range m.tabs {
			c.state(state)
		}
	}
}

func (r *room) history() []byte {
	return encode(map[string]any{"type": "chat", "messages": r.chat})
}

func (r *room) sendChat(c *client, msg command, now time.Time) {
	body := strings.TrimSpace(msg.Text)
	if body == "" || utf8.RuneCountInString(body) > 500 {
		c.reject(msg.Seq, "Введите сообщение до 500 символов")
		return
	}
	if !c.user.chatRate.take(now, 5, 1) {
		c.reject(msg.Seq, "Подождите немного перед отправкой сообщения")
		return
	}
	if len(r.chat) == 50 {
		r.chat = r.chat[1:]
	}
	r.chat = append(r.chat, chatMessage{c.user.id, c.user.name, body, now.UnixMilli()})
	c.ack(msg.Seq)
	payload := r.history()
	for _, m := range r.members {
		for tab := range m.tabs {
			tab.send(payload)
		}
	}
}

// A true result asks the caller to remove a closed room after releasing mu.
func (r *room) handle(c *client, msg command) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed || !c.user.tabs[c] {
		return false
	}
	now := time.Now()
	switch msg.Action {
	case "chat":
		r.sendChat(c, msg, now)
	case "kick":
		if c.user.role != "host" || !r.removeMember(msg.Player, "Ведущий исключил вас из комнаты") {
			c.reject(msg.Seq, "Не удалось исключить участника")
		} else {
			c.ack(msg.Seq)
		}
	case "leave":
		if c.user.role == "host" {
			r.shutdown("Ведущий закрыл комнату")
			return true
		}
		r.removeMember(c.user.id, "Вы вышли из комнаты")
	default:
		changed := r.game.Tick(now)
		if err := r.game.Apply(c.user.id, msg.Command, now); err != nil {
			c.reject(msg.Seq, err.Error())
		} else {
			// Acknowledge the successful buzz before preparing any snapshots.
			c.ack(msg.Seq)
			changed = true
		}
		if changed {
			r.broadcast()
		}
	}
	return false
}
