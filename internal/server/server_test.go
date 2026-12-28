package server

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"image/png"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/gorilla/websocket"

	"quizlan/internal/game"
	"quizlan/internal/model"
)

type testServer struct {
	*httptest.Server
	app *Server
	t   *testing.T
}

func runServer(t *testing.T) *testServer {
	t.Helper()
	q := model.Question{Price: 200, Content: []model.Item{{Type: "text", Text: "Сколько граней у куба?"}}, Right: []string{"Шесть"}}
	demo := &model.Package{Name: "Набор", Rounds: []model.Round{{Themes: []model.Theme{{Questions: []model.Question{q}}}}}}
	s := New(fstest.MapFS{"index.html": {Data: []byte("page")}}, demo)
	h := httptest.NewServer(s)
	t.Cleanup(func() { h.Close(); s.Close() })
	return &testServer{h, s, t}
}

func (s *testServer) request(method, path string, body io.Reader, headers map[string]string, status int) ([]byte, http.Header) {
	s.t.Helper()
	req, err := http.NewRequest(method, s.URL+path, body)
	if err != nil {
		s.t.Fatal(err)
	}
	for key, v := range headers {
		req.Header.Set(key, v)
	}
	res, err := s.Client().Do(req)
	if err != nil {
		s.t.Fatal(err)
	}
	defer res.Body.Close()
	data, err := io.ReadAll(res.Body)
	if err != nil || res.StatusCode != status {
		s.t.Fatalf("%s %s: %v, status %d want %d, body %s", method, path, err, res.StatusCode, status, data)
	}
	return data, res.Header
}

func (s *testServer) post(path string, value any, status int) []byte {
	s.t.Helper()
	data, _ := s.request("POST", path, bytes.NewReader(encode(value)), map[string]string{"Content-Type": "application/json"}, status)
	return data
}

func (s *testServer) form(path string, fields map[string]string, file []byte, status int) []byte {
	s.t.Helper()
	var body bytes.Buffer
	w := multipart.NewWriter(&body)
	for k, v := range fields {
		if err := w.WriteField(k, v); err != nil {
			s.t.Fatal(err)
		}
	}
	if file != nil {
		part, err := w.CreateFormFile("file", "quiz.siq")
		if err != nil {
			s.t.Fatal(err)
		}
		if _, err = part.Write(file); err != nil {
			s.t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		s.t.Fatal(err)
	}
	data, _ := s.request("POST", path, &body, map[string]string{"Content-Type": w.FormDataContentType()}, status)
	return data
}

func decode[T any](t *testing.T, data []byte) T {
	t.Helper()
	var result T
	if err := json.Unmarshal(data, &result); err != nil {
		t.Fatalf("invalid JSON %s: %v", data, err)
	}
	return result
}

func (s *testServer) create(key string) login {
	s.t.Helper()
	data := s.form("/api/rooms", map[string]string{"name": "Ведущий", "key": key}, nil, 201)
	host := decode[login](s.t, data)
	if len(host.Code) != 4 || host.Token == "" || host.ID == "" || host.ID == host.Token {
		s.t.Fatalf("wrong login %s", data)
	}
	return host
}

func (s *testServer) join(code, name, role string) login {
	s.t.Helper()
	data := s.post("/api/rooms/"+code+"/join", map[string]string{"name": name, "role": role}, 200)
	return decode[login](s.t, data)
}

func (s *testServer) dial(login login) *websocket.Conn {
	s.t.Helper()
	ws, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(s.URL, "http")+"/api/rooms/"+login.Code+"/ws", http.Header{"Origin": []string{s.URL}})
	if err != nil {
		s.t.Fatal(err)
	}
	s.t.Cleanup(func() { ws.Close() })
	if err := ws.WriteJSON(map[string]string{"token": login.Token}); err != nil {
		s.t.Fatal(err)
	}
	return ws
}

type event struct {
	Type            string
	Seq             uint64
	State           game.Snapshot
	Error           string
	Messages        []chatMessage
	Now, ClientTime int64
}

func receive(t *testing.T, ws *websocket.Conn, kinds ...string) event {
	t.Helper()
	ws.SetReadDeadline(time.Now().Add(4 * time.Second))
	for {
		var e event
		if err := ws.ReadJSON(&e); err != nil {
			t.Fatalf("waiting for %v: %v", kinds, err)
		}
		for _, k := range kinds {
			if k == e.Type {
				return e
			}
		}
		if e.Type == "error" || e.Type == "exit" {
			t.Fatalf("unwanted %s: %s", e.Type, e.Error)
		}
	}
}

func phase(t *testing.T, ws *websocket.Conn, expected string) game.Snapshot {
	t.Helper()
	for {
		state := receive(t, ws, "state").State
		if state.Phase == expected {
			return state
		}
	}
}

func send(t *testing.T, ws *websocket.Conn, data any) {
	t.Helper()
	if err := ws.WriteJSON(data); err != nil {
		t.Fatal(err)
	}
}

func TestLANAndOrigin(t *testing.T) {
	s := runServer(t)
	page, _ := s.request("GET", "/1234", nil, nil, 200)
	if string(page) != "page" {
		t.Fatal("SPA fallback")
	}
	s.request("GET", "/api/missing", nil, nil, 404)
	s.request("GET", "/api/info", nil, nil, 200)
	qr, _ := s.request("GET", "/api/qr?url="+url.QueryEscape(s.URL+"/1234"), nil, nil, 200)
	if _, err := png.Decode(bytes.NewReader(qr)); err != nil {
		t.Fatal(err)
	}
	s.request("GET", "/api/qr?url=https://example.com", nil, nil, 400)
	for _, pair := range [][2]string{{"GET", "/api/rooms/1234/ws"}, {"POST", "/api/rooms"}, {"DELETE", "/api/preview/x"}} {
		s.request(pair[0], pair[1], nil, map[string]string{"Origin": "https://example.com"}, 403)
	}
}

func TestFirstBuzzWinsAndReconnectRestoresScore(t *testing.T) {
	s := runServer(t)
	host := s.create("")
	a, b := s.join(host.Code, "Мила", "player"), s.join(host.Code, "Саша", "player")
	h, p1, p2 := s.dial(host), s.dial(a), s.dial(b)
	lobby := phase(t, h, "lobby")
	phase(t, p1, "lobby")
	phase(t, p2, "lobby")
	send(t, h, game.Command{Action: "start", Turn: lobby.Turn})
	board := phase(t, h, "board")
	send(t, h, game.Command{Action: "pick", Turn: board.Turn})
	buzz := phase(t, h, "buzz")
	for _, ws := range []*websocket.Conn{p1, p2} {
		if len(phase(t, ws, "buzz").Question.Right) != 0 {
			t.Fatal("answer leaked")
		}
	}
	start := make(chan struct{})
	for i, ws := range []*websocket.Conn{p1, p2} {
		go func() {
			<-start
			if err := ws.WriteJSON(map[string]any{"action": "buzz", "turn": buzz.Turn, "seq": i + 1}); err != nil {
				t.Error(err)
			}
		}()
	}
	close(start)
	answer := phase(t, h, "answer")
	for i, ws := range []*websocket.Conn{p1, p2} {
		e := receive(t, ws, "ack", "error")
		if e.Seq != uint64(i+1) || (e.Type == "ack") != (answer.Question.Active == []string{a.ID, b.ID}[i]) {
			t.Fatalf("buzz result %v, winner %s", e, answer.Question.Active)
		}
	}
	send(t, h, game.Command{Action: "correct", Turn: answer.Turn})
	phase(t, h, "reveal")
	p1.Close()
	p2.Close()
	h.Close()
	reconnected := s.dial(host)
	reveal := phase(t, reconnected, "reveal")
	var total int
	for _, p := range reveal.Players {
		total += p.Score
		if p.ID == answer.Question.Active && p.Score != 200 {
			t.Fatalf("lost score %v", p)
		}
	}
	if total != 200 || reveal.Me != host.ID {
		t.Fatalf("reconnect: %+v", reveal)
	}
}

func TestChatTabsAndPermissions(t *testing.T) {
	s := runServer(t)
	host := s.create("")
	s.post("/api/rooms/"+host.Code+"/join", map[string]string{"role": "host", "name": "Тест"}, 400)
	spectator := s.join(host.Code, "Антон", "spectator")
	h, guest, tab := s.dial(host), s.dial(spectator), s.dial(spectator)
	state := phase(t, guest, "lobby")
	phase(t, tab, "lobby")
	phase(t, h, "lobby")
	send(t, guest, game.Command{Action: "start", Turn: state.Turn})
	receive(t, guest, "error")
	send(t, guest, game.Command{Action: "kick", Player: host.ID})
	receive(t, guest, "error")
	send(t, guest, map[string]any{"action": "ping", "clientTime": 123})
	if e := receive(t, guest, "pong"); e.Now == 0 || e.ClientTime != 123 {
		t.Fatal("ping")
	}
	send(t, guest, game.Command{Action: "chat", Text: "Привет!"})
	for {
		e := receive(t, h, "chat")
		if len(e.Messages) == 0 {
			continue
		}
		if e.Messages[0].ID != spectator.ID || e.Messages[0].Text != "Привет!" {
			t.Fatal("chat mismatch")
		}
		break
	}
	send(t, h, game.Command{Action: "kick", Player: spectator.ID})
	for _, c := range []*websocket.Conn{guest, tab, s.dial(spectator)} {
		receive(t, c, "exit")
	}
	send(t, h, game.Command{Action: "leave"})
	receive(t, h, "exit")
	receive(t, s.dial(host), "exit")
	s.request("GET", "/api/rooms/"+host.Code, nil, nil, 404)
}

func fixture(t *testing.T) []byte {
	t.Helper()
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	for path, body := range map[string]string{
		"content.xml":    `<package name="Тест" version="4"><rounds><round><themes><theme><questions><question price="100"><scenario><atom type="voice">@звук.mp3</atom><atom type="html">&lt;b&gt;тест&lt;/b&gt;</atom></scenario><right><answer>Ключ</answer></right></question></questions></theme></themes></round></rounds></package>`,
		"Audio/звук.mp3": "0123456789",
	} {
		part, err := w.Create(path)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := io.WriteString(part, body); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestPreviewAndMediaLifetime(t *testing.T) {
	s := runServer(t)
	s.form("/api/preview", nil, []byte("not a ZIP"), 400)
	data := fixture(t)
	info := decode[preview](t, s.form("/api/preview", nil, data, 200))
	if info.Key == "" || info.Questions != 1 || info.Name != "Тест" || info.Warnings == nil {
		t.Fatalf("preview %+v", info)
	}
	host := s.create(info.Key)
	base := "/api/rooms/" + host.Code
	s.form("/api/rooms", map[string]string{"name": "Ведущий", "key": info.Key}, nil, 410)
	r := s.app.lookup(host.Code)
	p := r.pack
	items := p.data.Rounds[0].Themes[0].Questions[0].Content
	audio := base + "/media/" + items[0].MediaID
	body, h := s.request("GET", audio, nil, map[string]string{"Range": "bytes=2-5"}, 206)
	if string(body) != "2345" || h.Get("Content-Range") != "bytes 2-5/10" || h.Get("Content-Type") != "audio/mpeg" {
		t.Fatalf("range %s %v", body, h)
	}
	_, h = s.request("GET", base+"/media/"+items[1].MediaID, nil, nil, 200)
	if !strings.HasPrefix(h.Get("Content-Type"), "text/html") || !strings.Contains(h.Get("Content-Security-Policy"), "sandbox") {
		t.Fatal("HTML policy")
	}
	s.request("GET", audio, nil, map[string]string{"Range": "bytes=12-20"}, 416)
	s.request("GET", base+"/media/content.xml", nil, nil, 404)
	guest := s.join(host.Code, "Мария", "player")
	s.post(base+"/pack", map[string]string{"token": guest.Token}, 403)
	// Hold a current reader across a lobby pack change.
	p.refs.Add(1)
	s.post(base+"/pack", map[string]string{"token": host.Token, "key": ""}, 200)
	if _, err := os.Stat(p.path); err != nil {
		t.Fatalf("active archive removed: %v", err)
	}
	p.close()
	if _, err := os.Stat(p.path); !os.IsNotExist(err) {
		t.Fatal("old archive still present")
	}
	s.request("GET", audio, nil, nil, 404)
	info = decode[preview](t, s.form("/api/preview", nil, data, 200))
	s.post(base+"/pack", map[string]string{"token": host.Token, "key": info.Key}, 200)
	state := decode[map[string]any](t, mustGet(s, base))
	if state["title"] != "Тест" || state["phase"] != "lobby" {
		t.Fatal("room info not updated")
	}
	s.app.sweep(time.Now().Add(4*time.Hour), false)
	s.request("GET", base, nil, nil, 404)
}

func mustGet(s *testServer, path string) []byte {
	data, _ := s.request("GET", path, nil, nil, 200)
	return data
}

func TestDropPreview(t *testing.T) {
	s := runServer(t)
	for _, method := range []string{"DELETE", "TTL"} {
		p := decode[preview](t, s.form("/api/preview", nil, fixture(t), 200))
		s.app.mu.Lock()
		file := s.app.previews[p.Key].path
		s.app.mu.Unlock()
		if method == "TTL" {
			s.app.sweep(time.Now().Add(16*time.Minute), false)
		} else {
			s.request("DELETE", fmt.Sprintf("/api/preview/%s", p.Key), nil, nil, 200)
		}
		if _, err := os.Stat(file); !os.IsNotExist(err) {
			t.Fatalf("%s: preview still present", method)
		}
	}
}
