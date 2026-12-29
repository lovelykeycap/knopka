// Package model defines the normalized, read-only question set used by the game.
package model

import "strings"

type Package struct {
	Name, Author, Comments, Version               string
	Logo, Restriction, Difficulty, Date, Language string
	Tags                                          []string
	Rounds                                        []Round
	Warnings                                      []string
}

type Round struct {
	Name   string
	Final  bool
	Themes []Theme
}

type Theme struct {
	Name, Comments string
	Questions      []Question
}

type Question struct {
	Price                     int    // Negative means an unavailable cell.
	Type                      string // simple, withButton, stake, stakeAll, secret, secretPublicPrice, secretNoQuestion, noRisk, forAll, forYourself
	Theme                     string // Override for a secret question.
	Min, Max, Step            int
	UseNominal                bool // A secret with no SIQ 5 price parameter keeps its cell price, even zero.
	Self                      bool
	Content, Answer           []Item
	AnswerType                string // select, number, point, or empty for a free answer.
	AnswerOptions             []Option
	AnswerDuration            int // Seconds for buzzing or submitting a direct answer.
	FirstCorrect              bool
	AnswerDeviation           float64
	Target                    *Point
	ExtraTargets              []Point
	Right, Wrong              []string
	Comments, ShowmanComments string
}

type Option struct {
	Key  string `json:"key"`
	Text string `json:"text"`
}

func (o Option) Label() string {
	return strings.TrimSpace(o.Key + ". " + o.Text)
}

// Coordinates are fractions of the unpadded image. A pack target also
// records the width/height ratio for measuring circular tolerances.
type Point struct {
	X           float64 `json:"x"`
	Y           float64 `json:"y"`
	AspectRatio float64 `json:"aspectRatio,omitempty"`
}

type Item struct {
	Type        string `json:"type"` // text, image, audio, video, html
	Option      bool   `json:"option,omitempty"`
	Interactive bool   `json:"interactive,omitempty"`
	Text        string `json:"text,omitempty"`
	MediaID     string `json:"url,omitempty"` // Opaque local asset id or explicit external URL.
	Placement   string `json:"placement,omitempty"`
	Duration    int    `json:"duration,omitempty"` // Seconds, 0 for automatic.
	Wait        bool   `json:"wait,omitempty"`     // Group consecutive items while false.
}
