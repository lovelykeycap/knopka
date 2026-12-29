// Package game implements the synchronous rules of one quiz room.
// The transport owns authentication, serialization of calls, and wall time.
package game

import "quizlan/internal/model"

// All game commands carry the latest visible turn. Other fields depend on Action.
type Command struct {
	Track         string    `json:"track,omitempty"`    // playback: media ID on this screen
	Position      int       `json:"position,omitempty"` // playback: position in milliseconds
	Action        string    `json:"action"`
	Turn          uint64    `json:"turn"`
	Theme         int       `json:"theme,omitempty"`         // pick, eliminate (zero-based)
	Question      int       `json:"question,omitempty"`      // pick (zero-based within theme)
	Player        string    `json:"player,omitempty"`        // give, chooser, score
	Amount        int       `json:"amount,omitempty"`        // bid, bet, price, score (absolute), playback (seconds)
	ExpectedScore *int      `json:"expectedScore,omitempty"` // Reject edits based on an outdated score.
	Text          string    `json:"text,omitempty"`          // submit
	Settings      *Settings `json:"settings,omitempty"`      // settings
}

type Settings struct {
	FalseStarts    string `json:"falseStarts"`    // all, text or off
	ReadingSpeed   int    `json:"readingSpeed"`   // Characters per second
	FalseStartTime int    `json:"falseStartTime"` // Seconds blocked after an early press
	HostPlays      bool   `json:"hostPlays"`      // May change only in the lobby.
	AutoOpen       bool   `json:"autoOpen"`       // Advance presentation and answer screens on the clock.
	Penalty        bool   `json:"penalty"`        // Subtract points for wrong ordinary answers.
	BuzzTime       int    `json:"buzzTime"`       // Seconds, 0 disables timer.
	AnswerTime     int    `json:"answerTime"`
	WriteTime      int    `json:"writeTime"` // Applies to simultaneous written answers.
}

type Snapshot struct {
	BasicVideo      bool         `json:"basicVideo,omitempty"` // The room includes a device without AV1/Opus playback.
	Duration        int64        `json:"duration"`             // Current timer length, milliseconds
	ReadingDuration int64        `json:"readingDuration"`      // Text animation length, milliseconds
	Me              string       `json:"me"`                   // ID from Players
	Turn            uint64       `json:"turn"`
	PhaseID         uint64       `json:"phaseId"` // Stable while this phase is paused or resumed.
	Phase           string       `json:"phase"`   // lobby board eliminate give price bid bet read buzz answer write judge reveal finished
	Actions         []string     `json:"actions"` // Only currently available commands, see below.
	Players         []Player     `json:"players"` // Includes host and spectators.
	Settings        Settings     `json:"settings"`
	Package         *PackageInfo `json:"package,omitempty"`
	Solo            bool         `json:"solo"` // Host plays if started without players.
	Paused          bool         `json:"paused"`
	Deadline        int64        `json:"deadline"`  // Unix milliseconds, zero if no timer or paused.
	Remaining       int64        `json:"remaining"` // Frozen milliseconds when paused.
	Round           int          `json:"round"`     // Zero-based
	RoundName       string       `json:"roundName"`
	Final           bool         `json:"final"`
	Board           []Theme      `json:"board,omitempty"`
	Chooser         string       `json:"chooser"` // Selects a cell, gives a secret or eliminates.
	Question        *Question    `json:"question,omitempty"`
}

type PackageInfo struct {
	SessionID   string   `json:"sessionId,omitempty"`
	Name        string   `json:"name"`
	Author      string   `json:"author"`
	Comments    string   `json:"comments"`
	Version     string   `json:"version"`
	Logo        string   `json:"logo,omitempty"`
	Restriction string   `json:"restriction,omitempty"`
	Difficulty  string   `json:"difficulty,omitempty"`
	Date        string   `json:"date,omitempty"`
	Language    string   `json:"language,omitempty"`
	Tags        []string `json:"tags,omitempty"`
	Rounds      int      `json:"rounds"`
	Questions   int      `json:"questions"`
	Warnings    []string `json:"warnings,omitempty"`
}

type Player struct {
	scoreBeforeBet  int
	Finalist        bool `json:"-"`
	finalSeat       bool
	betSeat         bool
	FalseStartUntil int64        `json:"falseStartUntil,omitempty"`
	ID              string       `json:"id"`
	Name            string       `json:"name"`
	Role            string       `json:"role"` // host player spectator
	Online          bool         `json:"online"`
	Waiting         bool         `json:"waiting,omitempty"` // Joined too late to play the current question.
	Score           int          `json:"score"`
	Tried           bool         `json:"tried"`            // Already attempted a buzz-in answer.
	Ready           bool         `json:"ready"`            // Bet or answer submitted this phase.
	Eligible        bool         `json:"eligible"`         // May receive a secret / participate in simultaneous play.
	Bet             *int         `json:"bet,omitempty"`    // Own bet, or public after reveal.
	Answer          string       `json:"answer,omitempty"` // Own, host when judging, public at reveal.
	Point           *model.Point `json:"point,omitempty"`
	Suggested       *bool        `json:"suggested,omitempty"` // Advisory check for the host, public at reveal.
	Correct         *bool        `json:"correct,omitempty"`   // Result after judging.
}

type Theme struct {
	Name       string `json:"name"`
	Comments   string `json:"comments,omitempty"`
	Eliminated bool   `json:"eliminated"`
	Cells      []Cell `json:"cells"`
}

type Cell struct {
	Price int  `json:"price"` // Negative means unavailable.
	Used  bool `json:"used"`
}

type Question struct {
	MediaElapsed    int64            `json:"mediaElapsed,omitempty"` // Media time before this phase, excluding pauses and spoken answers.
	MediaStarts     map[string]int64 `json:"mediaStarts,omitempty"`  // Start offset per ready recording, milliseconds.
	ID              uint64           `json:"id"`
	Type            string           `json:"type"`
	Theme           string           `json:"theme"`
	Price           int              `json:"price"`
	Active          string           `json:"active"`          // Player choosing price, bidding, answering or being judged.
	Leader          string           `json:"leader"`          // Current highest bidder.
	AllIn           bool             `json:"allIn,omitempty"` // Only a higher all-in can beat the current bid.
	Min             int              `json:"min"`             // Allowed range for bid, bet or price.
	Max             int              `json:"max"`
	Step            int              `json:"step"`
	Part            int              `json:"part"` // 1-based visible fragment.
	Parts           int              `json:"parts"`
	Content         []model.Item     `json:"content,omitempty"`
	Context         string           `json:"context,omitempty"`
	AnswerType      string           `json:"answerType,omitempty"`
	AnswerDuration  int              `json:"answerDuration,omitempty"`
	AnswerDeviation float64          `json:"answerDeviation,omitempty"`
	AnswerOptions   []model.Option   `json:"answerOptions,omitempty"`
	Target          *model.Point     `json:"target,omitempty"` // Gated by the same permissions as Right.
	ExtraTargets    []model.Point    `json:"extraTargets,omitempty"`
	KeyContent      []model.Item     `json:"keyContent,omitempty"` // Host only, when the key is a media fragment.
	Answer          []model.Item     `json:"answer,omitempty"`     // After reveal only.
	Right           []string         `json:"right,omitempty"`      // A playing host must check before seeing this.
	Wrong           []string         `json:"wrong,omitempty"`
	Comments        string           `json:"comments,omitempty"`
	ShowmanComments string           `json:"showmanComments,omitempty"` // Host only.
}

// Host actions: start, settings, reset (return to lobby), finish, round
// (skip to next round), pause, resume, score, chooser, next (fragment or back
// to board), open (after manual reading), reveal (end question), close (close
// bet/write early), check (see the key), correct, wrong (judge active player), retry (cancel buzz),
// undo (reconsider last ruling), back (restore board before last selection),
// playback (report the duration of a recording on the current screen).
// Shared actions: pick, eliminate, give, price, bid, allIn, pass, bet, falseStart, buzz, submit.
// Host can act for absent players on turn-based choices, never buzz on behalf.
