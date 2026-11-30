package export

import (
	"regexp"
	"slices"
	"strings"
)

// A plain "—" in a table (C7, lint-export, batch B17): a gap in the data
// has its footnote ("—¹", numberGaps); a plain dash is a value that is not
// computed for the row or does not exist. dashLegends writes under each
// table with plain dashes one line saying what they mean, by column.

// dashMeaning is what a plain dash of a column means; section narrows it to
// the tables under a heading containing it, header is a prefix of the
// column's heading.
type dashMeaning struct {
	section, header, text string
}

// metricDash is the meaning of a dash of a transform of a series.
const metricDash = "для этого ряда не считается или наблюдений для расчёта не хватает"

// dashMeanings are tried in order; a column matching none has metricDash.
var dashMeanings = []dashMeaning{
	{header: "Ревизия пред.", text: "прошлое значение не пересматривалось"},
	{header: "Пред. FF", text: "у Forex Factory прошлого значения нет"},
	{section: "Calendar", header: "Прогноз", text: "консенсуса нет ни у Forex Factory, ни у Nasdaq"},
	{header: "Прогноз", text: "консенсуса нет ни у Forex Factory, ни у Nasdaq (у США — и ожидания в постах недели)"},
	{header: "Прошлое значение", text: "у события в календаре прошлого значения нет"},
	{header: "Сюрприз", text: "не считается: нет ожидания или факта, или их единицы разные"},
	{header: "Hit rate", text: "оценённых прогнозов ещё нет"},
	{header: "Опорная", text: "прогноз ещё не оценён"},
	{header: "Итог", text: "прогноз ещё не оценён"},
	{section: "По неделям", header: "Δ", text: "прогноз ещё не оценён"},
	{section: "Отчёты за неделю", header: "Выручка", text: "числа — из 10-Q/10-K, до него нет (см. «Данные»)"},
	{section: "Отчёты за неделю", header: "EPS", text: "числа — из 10-Q/10-K, до него нет (см. «Данные»)"},
	{section: "Отчёты за неделю", header: "YoY", text: "числа — из 10-Q/10-K, до него нет (см. «Данные»)"},
	{section: "Сезон отчётов", header: "Реакция цены", text: "компания ещё не отчиталась"},
	{section: "Сезон отчётов", header: "Δ кап.", text: "компания ещё не отчиталась"},
	{section: "Сезон отчётов", header: "Выручка YoY", text: "компания ещё не отчиталась или 10-Q ещё нет"},
	{section: "Сезон отчётов", header: "EPS YoY", text: "компания ещё не отчиталась или 10-Q ещё нет"},
	{section: "Сегменты", text: "компания не раскрывает показатель по сегменту (у «Нераспределённое» выручки нет)"},
	{section: "Ближайшие отчёты", text: "даты отчёта в конфиге нет (см. «Дата»)"},
	{section: "Ожидания по ставке ЕЦБ", header: "Заседания", text: "заседаний ЕЦБ в периоде нет"},
	{section: "Ожидания по ставке ЕЦБ", text: "котировки контракта нет (см. строку над таблицей)"},
	{section: "Аукционы", header: "Купон", text: "купон в результатах аукциона не указан"},
	{header: "Прошлое (", text: "в документе прошлого заседания пункта нет"},
	{header: "Это заседание (", text: "в документе этого заседания пункта нет"},
}

func meaningOf(section, header string) string {
	for _, m := range dashMeanings {
		if (m.section == "" || strings.Contains(section, m.section)) && strings.HasPrefix(header, m.header) {
			return m.text
		}
	}
	return metricDash
}

var tableSeparatorRe = regexp.MustCompile(`^\|[-| :]+\|\s*$`)

// dashLegends adds the legend of plain dashes under the tables that have
// them and no legend yet (a line with «—» before the next heading or table).
func dashLegends(md string) string {
	lines := strings.Split(md, "\n")
	out := make([]string, 0, len(lines)+8)
	section := ""
	for i := 0; i < len(lines); i++ {
		l := lines[i]
		if strings.HasPrefix(l, "#") {
			section = strings.TrimLeft(l, "# ")
		}
		if !strings.HasPrefix(l, "|") || i+1 >= len(lines) || !tableSeparatorRe.MatchString(lines[i+1]) {
			out = append(out, l)
			continue
		}
		header := splitCells(l)
		j := i + 2
		var cols []string // headings of the columns with a plain dash, in order
		for ; j < len(lines) && strings.HasPrefix(lines[j], "|"); j++ {
			for k, c := range splitCells(lines[j]) {
				if c == dash && k < len(header) && !slices.Contains(cols, header[k]) {
					cols = append(cols, header[k])
				}
			}
		}
		out = append(out, lines[i:j]...)
		if len(cols) > 0 && !legendBelow(lines, j) {
			out = append(out, "", dashLegend(section, cols))
			if j < len(lines) && lines[j] != "" {
				out = append(out, "")
			}
		}
		i = j - 1
	}
	return strings.Join(out, "\n")
}

// dashLegend is «—» — <column>: <meaning>; … with the columns of one
// meaning together.
func dashLegend(section string, cols []string) string {
	var order []string
	by := map[string][]string{}
	for _, c := range cols {
		t := meaningOf(section, c)
		if _, ok := by[t]; !ok {
			order = append(order, t)
		}
		by[t] = append(by[t], "«"+c+"»")
	}
	parts := make([]string, len(order))
	for i, t := range order {
		parts[i] = strings.Join(by[t], ", ") + " — " + t
	}
	return "«—» в столбцах: " + strings.Join(parts, "; ") + "."
}

// legendBelow: a line from i to the next heading or table explains «—».
func legendBelow(lines []string, i int) bool {
	for ; i < len(lines); i++ {
		l := lines[i]
		if strings.HasPrefix(l, "#") || strings.HasPrefix(l, "|") {
			return false
		}
		if strings.Contains(l, "«—»") {
			return true
		}
	}
	return false
}

// splitCells are the cells of a table row; an escaped "\|" stays in its
// cell.
func splitCells(l string) []string {
	l = strings.TrimSpace(l)
	l = strings.TrimSuffix(strings.TrimPrefix(l, "|"), "|")
	l = strings.ReplaceAll(l, `\|`, "\x00")
	parts := strings.Split(l, "|")
	for i, p := range parts {
		parts[i] = strings.TrimSpace(strings.ReplaceAll(p, "\x00", `\|`))
	}
	return parts
}
