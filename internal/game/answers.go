package game

import (
	"encoding/json"
	"errors"
	"math"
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
		for _, right := range q.Right {
			if target, ok := decimal(right); ok {
				matched := number >= target-q.AnswerDeviation && number <= target+q.AnswerDeviation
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
		if t := q.Target; t != nil {
			// x and y are normalized separately. Measure both in image
			// heights so the allowed region is circular on a wide image.
			distance := math.Hypot((point.X-t.X)*t.AspectRatio, point.Y-t.Y)
			matched := distance <= max(.02, q.AnswerDeviation)+1e-12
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

func decimal(text string) (float64, bool) {
	text = strings.Replace(strings.TrimSpace(text), ",", ".", 1)
	if strings.ContainsAny(text, "xXeE_") {
		return 0, false
	}
	n, err := strconv.ParseFloat(text, 64)
	return n, err == nil && !math.IsNaN(n) && !math.IsInf(n, 0)
}
