package game

import (
	"encoding/json"
	"errors"
	"math"
	"math/big"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"quizlan/internal/model"
)

// Validate before modifying the player. A failed submission should never
// consume an attempt. A suggested result is a hint, not a scoring decision.
func recordAnswer(p *Player, q *model.Question, text string) error {
	text = strings.TrimSpace(text)
	if text == "" || utf8.RuneCountInString(text) > 500 {
		return errors.New("Введите ответ от 1 до 500 символов")
	}
	var point *model.Point
	var suggested *bool
	switch q.AnswerType {
	case "select":
		option, ok := choice(q.AnswerOptions, text)
		if !ok {
			return errors.New("Выберите один из предложенных вариантов")
		}
		text = option.Label()
		if len(q.Right) > 0 {
			matched := false
			for _, right := range q.Right {
				if right == option.Key || right == text || right == option.Text {
					matched = true
					break
				}
			}
			suggested = &matched
		}
	case "number":
		number, ok := decimal(text)
		if !ok {
			return errors.New("Укажите число")
		}
		// Compare the decimal values players and judges see. Subtracting
		// binary floats would put 0.3 outside the range 0.4 ± 0.1.
		tolerance, ok := decimal(strconv.FormatFloat(q.AnswerDeviation, 'f', -1, 64))
		if !ok {
			break
		}
		for _, right := range q.Right {
			if target, ok := decimal(right); ok {
				difference := new(big.Rat).Sub(number, target)
				matched := difference.Abs(difference).Cmp(tolerance) <= 0
				suggested = &matched
				if matched {
					break
				}
			}
		}
	case "point":
		var xy []*float64
		if err := json.Unmarshal([]byte(text), &xy); err != nil || len(xy) != 2 || xy[0] == nil || xy[1] == nil ||
			*xy[0] < 0 || *xy[0] > 1 || *xy[1] < 0 || *xy[1] > 1 {
			return errors.New("Отметьте точку на изображении")
		}
		point = &model.Point{X: *xy[0], Y: *xy[1]}
		text = "Отметка на изображении"
		if q.Target != nil {
			// x and y are normalized separately. Measure both in image
			// heights so the allowed region is circular on a wide image.
			inside := func(t model.Point) bool {
				ratio := t.AspectRatio
				if ratio <= 0 {
					ratio = 1
				}
				distance := math.Hypot((point.X-t.X)*ratio, point.Y-t.Y)
				return distance <= max(.02, q.AnswerDeviation)+1e-12
			}
			matched := inside(*q.Target) || slices.ContainsFunc(q.ExtraTargets, inside)
			suggested = &matched
		}
	}
	p.Answer, p.Point, p.Suggested = text, point, suggested
	return nil
}

func choice(options []model.Option, key string) (model.Option, bool) {
	for _, o := range options {
		if o.Key == key {
			return o, true
		}
	}
	return model.Option{}, false
}

var decimalSyntax = regexp.MustCompile(`^[+-]?([0-9]+(\.[0-9]*)?|\.[0-9]+)$`)

func decimal(text string) (*big.Rat, bool) {
	text = strings.Replace(strings.TrimSpace(text), ",", ".", 1)
	// Bound imported keys too. SetString alone also accepts fractions,
	// exponents and non-decimal bases that the input does not offer.
	if len(text) > 500 || !decimalSyntax.MatchString(text) {
		return nil, false
	}
	return new(big.Rat).SetString(text)
}
