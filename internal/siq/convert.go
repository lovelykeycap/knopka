package siq

import (
	"archive/zip"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"quizlan/internal/model"
)

type importer struct {
	files            fileIndex
	assets           map[string]*asset
	ids              map[*zip.File]string
	authors, sources map[string]string
	warnings         []string
	htmlBytes        int64
}

func (p *importer) warn(format string, args ...any) {
	const maxWarnings = 30
	if len(p.warnings) >= maxWarnings {
		if len(p.warnings) == maxWarnings {
			p.warnings = append(p.warnings, "Показаны только первые 30 предупреждений.")
		}
		return
	}
	message := fmt.Sprintf("%.200s", fmt.Sprintf(format, args...))
	if !slices.Contains(p.warnings, message) {
		p.warnings = append(p.warnings, message)
	}
}

func (p *importer) convert(data document) *model.Package {
	base := p.credits(data.Info, credits{})
	pack := &model.Package{
		Name:        first(data.Name, "Пак без названия"),
		Version:     strings.TrimSpace(data.Version),
		Author:      base.author,
		Comments:    strings.TrimSpace(data.Info.Comments),
		Restriction: strings.TrimSpace(data.Restriction),
		Difficulty:  strings.TrimSpace(data.Difficulty),
		Date:        strings.TrimSpace(data.Date),
		Language:    strings.TrimSpace(data.Language),
		Tags:        nonempty(data.Tags),
	}
	if logo := strings.TrimSpace(data.Logo); logo != "" {
		pack.Logo = p.localMedia("Images", strings.TrimPrefix(logo, "@"))
		if pack.Logo != "" {
			p.assets[pack.Logo].kind = "image"
		}
	}
	if v, _ := strconv.ParseFloat(pack.Version, 64); v > 5 {
		p.warn("Версия SIQ %s новее версии 5. Некоторые настройки могут не поддерживаться.", pack.Version)
	}
	for i, raw := range data.Rounds {
		roundCredits := p.credits(raw.Info, base)
		roundType := lower(raw.Type)
		r := model.Round{
			Name:  first(raw.Name, fmt.Sprintf("Раунд %d", i+1)),
			Final: roundType == "final" || roundType == "themelist",
		}
		for j, t := range raw.Themes {
			themeCredits := p.credits(t.Info, roundCredits)
			row := model.Theme{
				Name:     first(t.Name, fmt.Sprintf("Тема %d", j+1)),
				Comments: strings.TrimSpace(t.Info.Comments),
			}
			available := false
			for k, src := range t.Questions {
				q := p.question(src, r.Final, k, themeCredits)
				row.Questions = append(row.Questions, q)
				available = available || q.Price >= 0
			}
			if available {
				r.Themes = append(r.Themes, row)
			}
		}
		if len(r.Themes) > 0 {
			pack.Rounds = append(pack.Rounds, r)
		}
	}
	pack.Warnings = p.warnings
	return pack
}

func (p *importer) question(src question, final bool, index int, parent credits) model.Question {
	price, err := strconv.ParseInt(strings.TrimSpace(src.Price), 10, 32)
	if err != nil {
		price = 0
		if !final {
			price = int64(index+1) * 100
			p.warn("У вопроса не указана корректная цена. Использована цена по позиции в теме.")
		}
	}
	if price < 0 {
		return model.Question{Price: -1}
	}
	params := make(map[string]param)
	for _, values := range [][]param{src.Legacy.Params, src.Params} {
		for _, v := range values {
			params[lower(v.Name)] = v
		}
	}
	// Legacy <type name="simple"/> meant the round default. In SIQ 5 an
	// explicit type="simple" requests a buzzer even in a final round.
	name := strings.TrimSpace(src.Type)
	if name == "" && lower(src.Legacy.Name) != "simple" {
		name = src.Legacy.Name
	}
	kind := p.kind(name, params, final)
	questionCredits := p.credits(src.Info, parent)
	q := model.Question{
		Type:            kind,
		FirstCorrect:    kind == "forAll" && lower(params["completionmode"].Value) == "firstcorrect",
		Price:           int(price),
		Theme:           strings.TrimSpace(params["theme"].Value),
		Self:            yes(params["self"].Value),
		Right:           nonempty(src.Right),
		Wrong:           nonempty(src.Wrong),
		Comments:        questionCredits.comment(src.Info.Comments),
		ShowmanComments: questionCredits.showman,
	}
	if src.Script != nil {
		p.warn("В паке есть пользовательский сценарий. Использованы стандартные правила типа вопроса.")
	}
	if strings.HasPrefix(kind, "secret") {
		switch lower(params["selectionmode"].Value) {
		case "any":
			q.Self = true
		case "exceptcurrent":
			q.Self = false
		}
		v, ok := params["price"]
		if !ok {
			v, ok = params["cost"]
		}
		// In SIQ 5 an omitted price keeps the nominal value. An explicit
		// zero range (or a legacy cat without cost) offers round extremes.
		q.UseNominal = !ok && strings.HasPrefix(lower(src.Type), "secret")
		q.Min, q.Max, q.Step = priceRange(v)
	}
	// Some packages contain both a migration result and the old scenario.
	// Prefer each v5 side independently, never display the question twice.
	body, answer := src.Scenario, []item(nil)
	for i, atom := range src.Scenario {
		if lower(atom.Type) == "marker" {
			body, answer = src.Scenario[:i], src.Scenario[i+1:]
			break
		}
	}
	q.Content = p.fragments(params["question"], body)
	q.Answer = p.fragments(params["answer"], answer)
	p.answerRules(&q, params)
	if len(q.Content) == 0 && kind != "secretNoQuestion" {
		p.warn("Ячейка без текста или медиа пропущена.")
		q.Price = -1
	}
	return q
}

func (p *importer) fragments(v param, legacy []item) []model.Item {
	if len(v.Items) == 0 && strings.TrimSpace(v.Value) != "" {
		v.Items = []item{{Value: v.Value}}
	}
	if parts := p.parts(v.Items); len(parts) != 0 {
		return parts
	}
	return p.parts(legacy)
}

func (p *importer) parts(items []item) []model.Item {
	var out []model.Item
	for _, raw := range items {
		if lower(raw.Type) == "marker" {
			continue
		}
		part := p.fragment(raw)
		if part.Text != "" || part.MediaID != "" || part.Duration > 0 {
			out = append(out, part)
		} else if part.Wait && len(out) > 0 {
			// A blank separator still ends a simultaneous group.
			out[len(out)-1].Wait = true
		}
	}
	return out
}

func (p *importer) kind(name string, params map[string]param, final bool) string {
	switch lower(name) {
	case "":
		if final {
			return "stakeAll"
		}
		return "simple"
	case "simple", "withbutton":
		if final {
			return "withButton"
		}
		return "simple"
	case "stake", "auction":
		return "stake"
	case "stakeall":
		return "stakeAll"
	case "norisk", "sponsored", "foryourself":
		return "noRisk"
	case "secretpublicprice":
		return "secretPublicPrice"
	case "secretnoquestion":
		return "secretNoQuestion"
	case "secret", "cat", "bagcat":
		switch lower(params["knows"].Value) {
		case "before":
			return "secretPublicPrice"
		case "never":
			return "secretNoQuestion"
		}
		return "secret"
	case "forall":
		return "forAll"
	default:
		p.warn("Тип «%s» не поддерживается. Использованы правила раунда.", name)
		if final {
			return "stakeAll"
		}
		return "simple"
	}
}

// A zero range lets the engine choose the round minimum or maximum. Legacy
// cost is a single price or [min;max]/step. Without a step only endpoints apply.
func priceRange(v param) (int, int, int) {
	num := v.Range
	if num == nil {
		rangeText, step, _ := strings.Cut(strings.TrimSpace(v.Value), "/")
		a, b, _ := strings.Cut(strings.Trim(rangeText, "[] "), ";")
		num = &numberSet{Minimum: a, Maximum: b, Step: step}
	}
	read := func(s string) int {
		n, err := strconv.ParseInt(strings.TrimSpace(s), 10, 32)
		if err != nil || n < 0 {
			return 0
		}
		return int(n)
	}
	lo, hi, step := read(num.Minimum), read(num.Maximum), read(num.Step)
	if hi < lo {
		hi = lo
	}
	if step == 0 || step > hi-lo {
		step = hi - lo
	}
	return lo, hi, step
}

func lower(s string) string { return strings.ToLower(strings.TrimSpace(s)) }

func yes(s string) bool { return lower(s) == "true" || strings.TrimSpace(s) == "1" }

func first(values ...string) string {
	for _, raw := range values {
		if s := strings.TrimSpace(raw); s != "" {
			return s
		}
	}
	return ""
}

func nonempty(values []string) []string {
	out := values[:0]
	for _, value := range values {
		if s := strings.TrimSpace(value); s != "" {
			out = append(out, s)
		}
	}
	return out
}
