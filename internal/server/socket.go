package server

import (
	"encoding/json"
	"net/http"
	"time"

	"github.com/gorilla/websocket"

	"quizlan/internal/game"
)

const (
	writeTimeout = 5 * time.Second
	readTimeout  = 35 * time.Second
)

var upgrader = websocket.Upgrader{
	HandshakeTimeout: writeTimeout,
	CheckOrigin:      sameOrigin,
}

type command struct {
	game.Command
	Seq        uint64  `json:"seq"`
	ClientTime float64 `json:"clientTime"`
}

type client struct {
	basicVideo bool
	conn       *websocket.Conn
	user       *member
	events     chan []byte
	latest     chan game.Snapshot
	done       chan string
}

func (s *Server) socket(w http.ResponseWriter, req *http.Request) {
	select {
	case s.sockets <- struct{}{}:
		defer func() { <-s.sockets }()
	default:
		fail(w, http.StatusServiceUnavailable, "Слишком много подключений")
		return
	}
	ws, err := upgrader.Upgrade(w, req, nil)
	if err != nil {
		return
	}
	ws.SetReadLimit(16 << 10)
	_ = ws.SetReadDeadline(time.Now().Add(10 * time.Second))
	// Keep the secret out of URLs, proxy logs, and browser histories.
	var auth struct {
		Token      string
		BasicVideo bool
	}
	if err := ws.ReadJSON(&auth); err != nil {
		_ = ws.Close()
		return
	}
	c := &client{
		basicVideo: auth.BasicVideo,
		conn:       ws, events: make(chan []byte, 16),
		latest: make(chan game.Snapshot, 1), done: make(chan string, 1),
	}
	r := s.lookup(req.PathValue("code"))
	err = errExpiredLogin
	if r != nil {
		err = r.connect(c, auth.Token)
	}
	if err != nil {
		if err == errTabLimit {
			_ = c.write(websocket.TextMessage, encode(map[string]string{"type": "retry", "error": err.Error()}))
		} else {
			c.exit(err.Error())
		}
		_ = ws.Close()
		return
	}
	defer r.disconnect(c)
	defer c.stop("")
	go c.writeLoop()
	_ = ws.SetReadDeadline(time.Now().Add(readTimeout))
	ws.SetPongHandler(func(string) error {
		return ws.SetReadDeadline(time.Now().Add(readTimeout))
	})

	var rate bucket
	for {
		kind, data, err := ws.ReadMessage()
		if err != nil {
			return
		}
		if !rate.take(time.Now(), 40, 15) {
			// A temporary disconnect must not revoke login credentials.
			return
		}
		var msg command
		if kind != websocket.TextMessage || json.Unmarshal(data, &msg) != nil {
			c.reject(0, "Не удалось прочитать команду")
			continue
		}
		if msg.Action == "ping" {
			c.send(encode(map[string]any{
				"type": "pong", "clientTime": msg.ClientTime, "now": time.Now().UnixMilli(),
			}))
			continue
		}
		if r.handle(c, msg) {
			s.remove(r)
			return
		}
	}
}

// encode is used only with JSON primitives and known snapshot types.
func encode(data any) []byte {
	payload, err := json.Marshal(data)
	if err != nil {
		return []byte(`{"type":"error","error":"Не удалось подготовить сообщение"}`)
	}
	return payload
}

func (c *client) stop(reason string) {
	select {
	case c.done <- reason:
	default:
	}
}

// Coalesce snapshots when the network is slow. The room lock guarantees
// exactly one producer. ACKs and errors go through a separate FIFO.
func (c *client) state(snapshot game.Snapshot) {
	select {
	case <-c.latest:
	default:
	}
	c.latest <- snapshot
}

func (c *client) send(payload []byte) {
	select {
	case c.events <- payload:
	default:
		c.stop("") // Reconnect and resync instead of blocking the room.
	}
}

func (c *client) reject(seq uint64, message string) {
	c.send(encode(map[string]any{"type": "error", "error": message, "seq": seq}))
}

func (c *client) ack(seq uint64) {
	c.send(encode(map[string]any{"type": "ack", "seq": seq}))
}

func (c *client) exit(reason string) {
	if reason != "" {
		_ = c.write(websocket.TextMessage, encode(map[string]string{"type": "exit", "error": reason}))
	}
}

func (c *client) write(kind int, data []byte) error {
	_ = c.conn.SetWriteDeadline(time.Now().Add(writeTimeout))
	return c.conn.WriteMessage(kind, data)
}

func (c *client) writeLoop() {
	defer c.conn.Close()
	ping := time.NewTicker(10 * time.Second)
	defer ping.Stop()
	for {
		var data []byte
		kind := websocket.TextMessage
		select {
		case reason := <-c.done:
			c.exit(reason)
			return
		case data = <-c.events:
		case state := <-c.latest:
			data = encode(map[string]any{"type": "state", "state": state, "now": time.Now().UnixMilli()})
		case <-ping.C:
			kind = websocket.PingMessage
		}
		if c.write(kind, data) != nil {
			return
		}
	}
}
