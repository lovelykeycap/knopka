package server

import (
	"slices"
	"testing"
	"time"

	"quizlan/internal/game"
)

func TestJoinTakesSeatOnlyOnFirstSocket(t *testing.T) {
	s := runServer(t)
	host := s.create("")
	h := s.dial(host)
	lobby := phase(t, h, "lobby")
	lost := s.join(host.Code, "Анна", "player")
	info := decode[struct{ Count int }](t, mustGet(s, "/api/rooms/"+host.Code))
	if info.Count != 1 {
		t.Fatal("an unanswered join occupied a seat")
	}
	send(t, h, game.Command{Action: "start", Turn: lobby.Turn})
	board := phase(t, h, "board")
	if !board.Solo || board.Chooser != host.ID {
		t.Fatal("unconfirmed player changed the start of the game")
	}
	send(t, h, game.Command{Action: "pick", Turn: board.Turn})
	phase(t, h, "read")
	retry := s.join(host.Code, "Анна", "player")
	if retry.Name != "Анна" || retry.Role != "player" {
		t.Fatal("join form cannot identify the saved seat")
	}
	r := s.app.lookup(host.Code)
	r.mu.Lock()
	state := r.game.View(host.ID)
	r.mu.Unlock()
	if !slices.Contains(state.Actions, "back") {
		t.Fatal("an unanswered join erased the host's checkpoint")
	}
	player := s.dial(retry)
	state = receive(t, player, "state").State
	if state.Me != retry.ID || len(state.Players) != 2 {
		t.Fatal("retry did not claim exactly one seat")
	}
	receive(t, s.dial(lost), "exit")
}

func TestJoinExpiryKeepsDisconnectedSeats(t *testing.T) {
	s := runServer(t)
	host := s.create("")
	h := s.dial(host)
	phase(t, h, "lobby")
	player := s.join(host.Code, "Саша", "player")
	tab := s.dial(player)
	phase(t, tab, "lobby")
	tab.Close()
	for {
		state := phase(t, h, "lobby")
		if len(state.Players) == 2 && !state.Players[1].Online {
			break
		}
	}
	pending := s.join(host.Code, "Анна", "spectator")
	s.app.sweep(time.Now().Add(joinTimeout), false)
	receive(t, s.dial(pending), "exit")
	state := phase(t, s.dial(player), "lobby")
	if state.Me != player.ID || len(state.Players) != 2 {
		t.Fatal("reservation expiry removed a disconnected participant")
	}
}

func TestJoinRechecksPhaseAtFirstConnection(t *testing.T) {
	s := runServer(t)
	host := s.create("")
	h := s.dial(host)
	lobby := phase(t, h, "lobby")
	send(t, h, game.Command{Action: "start", Turn: lobby.Turn})
	board := phase(t, h, "board")
	pending := s.join(host.Code, "Анна", "player")
	send(t, h, game.Command{Action: "finish", Turn: board.Turn})
	phase(t, h, "finished")
	receive(t, s.dial(pending), "exit")
	viewer := s.join(host.Code, "Анна", "spectator")
	state := phase(t, s.dial(viewer), "finished")
	if len(state.Players) != 2 || state.Players[1].Role != "spectator" {
		t.Fatal("late connection added a player to the results")
	}
}

func TestNinthTabCanRetryWithoutLosingHost(t *testing.T) {
	s := runServer(t)
	host := s.create("")
	first := s.dial(host)
	phase(t, first, "lobby")
	for i := 1; i < 8; i++ {
		phase(t, s.dial(host), "lobby")
	}
	if receive(t, s.dial(host), "retry").Error == "" {
		t.Fatal("missing tab limit message")
	}
	first.Close()
	deadline := time.Now().Add(2 * time.Second)
	for {
		event := receive(t, s.dial(host), "state", "retry")
		if event.Type == "state" {
			if event.State.Me != host.ID {
				t.Fatal("host credential changed")
			}
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("could not reopen a host tab")
		}
		time.Sleep(20 * time.Millisecond)
	}
}
