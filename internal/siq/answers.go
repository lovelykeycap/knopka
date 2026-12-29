package siq

import (
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"math"
	"slices"
	"strconv"
	"strings"

	"quizlan/internal/model"
)

func (p *importer) answerRules(q *model.Question, params map[string]param) {
	q.AnswerDuration = seconds(strings.TrimSpace(params["answerduration"].Value))
	q.AnswerType = lower(params["answertype"].Value)
	deviation := strings.Replace(strings.TrimSpace(params["answerdeviation"].Value), ",", ".", 1)
	if n, err := strconv.ParseFloat(deviation, 64); err == nil && n > 0 && !math.IsInf(n, 0) {
		q.AnswerDeviation = n
	}
	options := params["answeroptions"].Params
	if q.AnswerType == "" && len(options) > 0 {
		q.AnswerType = "select"
	}
	switch q.AnswerType {
	case "select":
		p.addOptions(q, options)
		if len(q.AnswerOptions) < 2 {
			p.warn("Для выбора нужно хотя бы два варианта. Использован свободный ответ.")
			q.AnswerOptions = nil
			q.AnswerType = ""
		}
	case "point":
		mapID := p.pointImage(params["question"].Items, q.Content)
		if mapID == "" {
			p.warn("Для отметки нет доступного изображения. Использован свободный ответ.")
			q.AnswerType = ""
			break
		}
		var ratio float64
		for _, right := range q.Right {
			t := targetPoint(right)
			if t == nil {
				continue
			}
			if t.AspectRatio == 0 {
				if ratio == 0 {
					ratio = p.imageRatio(mapID)
				}
				t.AspectRatio = ratio
			}
			if q.Target == nil {
				q.Target = t
			} else {
				q.ExtraTargets = append(q.ExtraTargets, *t)
			}
		}
		if q.Target == nil {
			p.warn("Не удалось прочитать координаты ответа. Использован свободный ответ.")
			q.AnswerType = ""
		} else {
			q.AnswerDeviation = max(.02, q.AnswerDeviation)
		}
	case "number":
	case "", "text":
		q.AnswerType = ""
	default:
		p.warn("Неизвестный формат ответа «%s». Использован свободный ответ.", q.AnswerType)
		q.AnswerType = ""
	}
}

func (p *importer) pointImage(items []item, content []model.Item) string {
	// A broken link turns into text in content. Check the original last
	// image first so that an earlier illustration cannot replace the map.
	for _, raw := range slices.Backward(items) {
		if lower(raw.Type) == "image" && lower(raw.Placement) != "replic" {
			return p.fragment(raw).MediaID
		}
	}
	// Legacy scenarios have no question parameter.
	for _, part := range slices.Backward(content) {
		if part.Type == "image" && part.Placement != "replic" {
			return part.MediaID
		}
	}
	return ""
}

// Two-coordinate keys omit the image dimensions. Read only a bounded header
// of the local asset. For unknown formats and remote images both the server
// and the client use the same normalized x/y tolerance.
func (p *importer) imageRatio(id string) float64 {
	a := p.assets[id]
	if a == nil || a.entry == nil {
		return 1
	}
	r, err := a.entry.Open()
	if err != nil {
		return 1
	}
	defer r.Close()
	config, _, err := image.DecodeConfig(io.LimitReader(r, 256<<10))
	if err != nil || config.Width <= 0 || config.Height <= 0 {
		return 1
	}
	return float64(config.Width) / float64(config.Height)
}

func targetPoint(raw string) *model.Point {
	fields := strings.Split(raw, ",")
	if len(fields) < 2 || len(fields) > 3 {
		return nil
	}
	var values [3]float64
	for i, field := range fields {
		value, err := strconv.ParseFloat(strings.TrimSpace(field), 64)
		if err != nil || math.IsNaN(value) || math.IsInf(value, 0) {
			return nil
		}
		values[i] = value
	}
	if values[0] < 0 || values[0] > 1 || values[1] < 0 || values[1] > 1 || len(fields) == 3 && values[2] <= 0 {
		return nil
	}
	return &model.Point{X: values[0], Y: values[1], AspectRatio: values[2]}
}

func optionText(raw item) bool {
	kind := lower(raw.Type)
	return (kind == "" || kind == "text") && lower(raw.Placement) != "replic" && strings.TrimSpace(raw.Value) != ""
}

// Text choices are separate controls and never duplicate the question body.
// For multimedia choices the keyed media still belong to the last group.
func (p *importer) addOptions(q *model.Question, options []param) {
	labels := make(map[string]string)
	var extras []model.Item
	for i, option := range options {
		key := first(option.Name, strconv.Itoa(i+1))
		items := p.fragments(option, nil)
		if len(items) == 0 {
			continue
		}
		if _, ok := labels[key]; ok {
			p.warn("Вариант «%s» повторяется. Использован первый.", key)
			continue
		}
		var texts []string
		var media []model.Item
		for _, part := range items {
			if part.Placement == "replic" {
				continue
			}
			if part.Type == "text" {
				texts = append(texts, part.Text)
			} else {
				part.Wait = false
				part.Option = true
				media = append(media, part)
			}
		}
		text := strings.Join(texts, "\n")
		// If all referenced files are missing, the importer substitutes a
		// diagnostic message. That message is not a selectable answer.
		if len(media) == 0 && (text == "" || len(option.Items) > 0 && !slices.ContainsFunc(option.Items, optionText)) {
			continue
		}
		if len(media) > 0 {
			extras = append(extras, model.Item{Type: "text", Text: key + ".", Placement: "screen", Option: true})
			extras = append(extras, media...)
		}
		choice := model.Option{Key: key, Text: text}
		q.AnswerOptions = append(q.AnswerOptions, choice)
		labels[key] = choice.Label()
	}
	if len(q.AnswerOptions) >= 2 && len(extras) > 0 {
		if len(q.Content) > 0 {
			q.Content[len(q.Content)-1].Wait = false
		}
		extras[len(extras)-1].Wait = true
		q.Content = append(q.Content, extras...)
	}
	for _, values := range [][]string{q.Right, q.Wrong} {
		for i, value := range values {
			if label := labels[value]; label != "" {
				values[i] = label
			}
		}
	}
}
