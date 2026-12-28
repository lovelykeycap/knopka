// Package demo contains the original, offline starter quiz.
package demo

import "quizlan/internal/model"

func fact(price int, question, answer string) model.Question {
	return model.Question{Type: "simple", Price: price, Content: []model.Item{{Type: "text", Text: question, Wait: true}}, Right: []string{answer}}
}

func special(kind string, q model.Question) model.Question {
	q.Type = kind
	return q
}

func Package() *model.Package {
	secret := special("secret", fact(300, "Какого цвета закат на Марсе, если смотреть в сторону Солнца?", "Голубого"))
	secret.Theme, secret.Min, secret.Max, secret.Step = "Соседняя планета", 100, 500, 100
	two := fact(400, "Она нужна и программисту, и музыканту.", "Клавиатура")
	two.Content = append(two.Content, model.Item{Type: "text", Text: "У рояля на ней обычно 88 клавиш. Что это?", Wait: true})
	return &model.Package{
		Name: "Разминка", Author: "Кнопка", Version: "5",
		Rounds: []model.Round{
			{Name: "Первый раунд", Themes: []model.Theme{
				{Name: "Выше неба", Questions: []model.Question{
					fact(100, "Какая звезда ближе всего к Земле?", "Солнце"),
					fact(200, "На какой планете Солнечной системы сутки длиннее её года?", "На Венере"),
					secret,
					fact(400, "Как называется граница чёрной дыры, из-за которой не может вернуться даже свет?", "Горизонт событий"),
					fact(500, "Какой спутник Сатурна знаменит морями жидкого метана и этана?", "Титан"),
				}},
				{Name: "Съедобное", Questions: []model.Question{
					fact(100, "Какой орех прячется в названии цвета между зелёным и жёлтым, а ещё даёт вкус популярному мороженому?", "Фисташка"),
					fact(200, "Из каких бобов готовят тофу?", "Соевых"),
					special("noRisk", fact(300, "Из какой части цветка крокуса делают шафран?", "Из рылец пестика")),
					fact(400, "Как по-французски называется смесь из взбитых белков и сахара, которую подсушивают в духовке?", "Меренга или безе"),
					fact(500, "Слово «помидор» пришло из итальянского. Каким яблоком в Италии называли этот плод?", "Золотым"),
				}},
				{Name: "Двойной смысл", Questions: []model.Question{
					fact(100, "Что можно завязать на шнурке и измерить в мореходстве как единицу скорости?", "Узел"),
					fact(200, "Им можно причесаться, он есть у волны и у петуха. Что это?", "Гребень"),
					fact(300, "Что общего у лучника и репчатого овоща?", "Лук"),
					two,
					special("stake", fact(500, "Одно слово означает и родник, и знак в начале нотной строки. Назовите его.", "Ключ")),
				}},
				{Name: "Живой мир", Questions: []model.Question{
					fact(100, "У какой большой кошки бывает пышная грива?", "У льва"),
					fact(200, "Сколько сердец у осьминога?", "Три"),
					fact(300, "Какого цвета кожа белого медведя под шерстью?", "Чёрного"),
					fact(400, "Какое млекопитающее откладывает яйца и имеет клюв, похожий на утиный?", "Утконос"),
					fact(500, "Как называют птиц, которые умеют летать задом наперёд и зависать у цветка?", "Колибри"),
				}},
			}},
			{Name: "Финал", Final: true, Themes: []model.Theme{
				{Name: "География", Questions: []model.Question{special("stakeAll", fact(0, "У какого государства национальный флаг имеет форму двух соединённых треугольников?", "Непал"))}},
				{Name: "Выдумки", Questions: []model.Question{special("stakeAll", fact(0, "Название какой страны в переводе с греческого буквально означает «место, которого нет»?", "Утопия"))}},
				{Name: "Время", Questions: []model.Question{special("stakeAll", fact(0, "Сколько раз за ровно 12 часов минутная стрелка обгоняет часовую?", "11 раз"))}},
			}},
		},
	}
}
