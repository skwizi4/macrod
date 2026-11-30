package export

import (
	"reflect"
	"slices"
	"strings"

	"macro-collector/internal/config"
)

// Notes under the metric tables (batch B9, audit W46): where a derived row
// already stands (B3), how the derived series are computed (C3) and which
// series a table shows (C5).

// metricRow is a table row with an embedded Metric.
type metricRow interface{ metric() Metric }

func (m Metric) metric() Metric { return m }

// rowMetrics are the metrics of a slice of rows; rows without a Metric are
// skipped.
func rowMetrics(rows any) []Metric {
	v := reflect.ValueOf(rows)
	if !v.IsValid() || v.Kind() != reflect.Slice {
		return nil
	}
	out := make([]Metric, 0, v.Len())
	for i := range v.Len() {
		if r, ok := v.Index(i).Interface().(metricRow); ok {
			out = append(out, r.metric())
		}
	}
	return out
}

// hasMetric reports whether the rows show the series.
func hasMetric(rows any, m Metric) bool {
	return slices.ContainsFunc(rowMetrics(rows), func(o Metric) bool { return o.Source == m.Source && o.ID == m.ID })
}

// notInTables are the rows (a slice, returned as the same type) whose
// series none of the tables shows.
func notInTables(rows any, tables ...any) any {
	v := reflect.ValueOf(rows)
	if !v.IsValid() || v.Kind() != reflect.Slice {
		return rows
	}
	out := reflect.MakeSlice(v.Type(), 0, v.Len())
	for i := range v.Len() {
		r, ok := v.Index(i).Interface().(metricRow)
		if ok && slices.ContainsFunc(tables, func(t any) bool { return hasMetric(t, r.metric()) }) {
			continue
		}
		out = reflect.Append(out, v.Index(i))
	}
	return out.Interface()
}

// derivedWhere is "Net Liquidity — §2.1, 2s10s — §2.6" for the rows some
// table shows; pairs are the section number and its rows, in turn.
func derivedWhere(rows any, pairs ...any) string {
	var parts []string
	for _, m := range rowMetrics(rows) {
		for i := 0; i+1 < len(pairs); i += 2 {
			if hasMetric(pairs[i+1], m) {
				parts = append(parts, m.Label+" — §"+pairs[i].(string))
				break
			}
		}
	}
	return strings.Join(parts, ", ")
}

// FormulaNote is a derived series of the file and how it is computed (C3).
type FormulaNote struct {
	Label   string `json:"label"`
	Formula string `json:"formula"`
}

// formulaNotes are the formulas of the derived series among the views, once
// each, in order.
func (w *week) formulaNotes(lists ...[]view) []FormulaNote {
	out := []FormulaNote{}
	seen := map[string]bool{}
	for _, vs := range lists {
		for _, v := range vs {
			if v.Source != config.SourceDerived || seen[v.ID] {
				continue
			}
			i := slices.IndexFunc(w.cfg.Derived, func(d config.Derived) bool { return d.Name == v.ID })
			if i < 0 || w.cfg.Derived[i].Formula == "" {
				continue
			}
			seen[v.ID] = true
			f := prettyFormula(w.cfg.Derived[i].Formula)
			if f == v.Label { // "SOFR − IORB" says it already
				continue
			}
			out = append(out, FormulaNote{Label: v.Label, Formula: f})
		}
	}
	return out
}

// prettyFormula writes the minus of a config formula as a minus sign.
func prettyFormula(f string) string { return strings.ReplaceAll(f, " - ", " − ") }

// formulaLine is "Формулы: Net Liquidity = WALCL − WDTGAL − RRPONTSYD; …."
// with a blank line after it, empty without formulas.
func formulaLine(fs []FormulaNote) string {
	if len(fs) == 0 {
		return ""
	}
	parts := make([]string, 0, len(fs))
	for _, f := range fs {
		parts = append(parts, f.Label+" = "+f.Formula)
	}
	return "Формулы: " + strings.Join(parts, "; ") + ".\n\n"
}

// sourceNames are the names of the sources in "Источник:" lines.
func sourceName(source string) string {
	switch source {
	case config.SourceDerived:
		return "производные"
	case config.SourceManual:
		return "ручной ввод"
	case "eurostat":
		return "Евростат"
	case "zew":
		return "ZEW"
	case config.SourceBdF:
		return "Банк Франции (Webstat)"
	case config.SourceDebtDE:
		return "Finanzagentur"
	case config.SourceOFR:
		return "OFR (MMF Monitor)"
	}
	if n, ok := priceSourceNames[source]; ok {
		return n
	}
	return source
}

// sourceLine is "Источник: FRED CPIAUCSL, CPILFESL; Yahoo ^GSPC." under a
// metric table (C5): the series ids by source, in the order of the rows,
// derived and manual ones last; empty for a table without rows.
func sourceLine(rows any) string {
	var order []string
	ids := map[string][]string{}
	for _, m := range rowMetrics(rows) {
		if m.ID == "" {
			continue
		}
		if _, ok := ids[m.Source]; !ok {
			order = append(order, m.Source)
		}
		if !slices.Contains(ids[m.Source], m.ID) {
			ids[m.Source] = append(ids[m.Source], m.ID)
		}
	}
	if len(order) == 0 {
		return ""
	}
	last := func(s string) int {
		switch s {
		case config.SourceDerived:
			return 1
		case config.SourceManual:
			return 2
		}
		return 0
	}
	slices.SortStableFunc(order, func(a, b string) int { return last(a) - last(b) })
	parts := make([]string, 0, len(order))
	for _, s := range order {
		parts = append(parts, sourceName(s)+" "+strings.Join(ids[s], ", "))
	}
	return "\nИсточник: " + strings.Join(parts, "; ") + ".\n"
}

// idLabel is the name cell of a table row (batch B20): "[CPILFESL] Core
// CPI" — the series ID in brackets first, for the agents to cite and
// verify-report to find; a row without a series keeps its label.
func idLabel(row any) string {
	if r, ok := row.(metricRow); ok {
		m := r.metric()
		if m.ID != "" {
			return "[" + m.ID + "] " + m.Label
		}
		return m.Label
	}
	v := reflect.Indirect(reflect.ValueOf(row))
	if v.Kind() != reflect.Struct {
		return ""
	}
	label := ""
	if f := v.FieldByName("Label"); f.IsValid() && f.Kind() == reflect.String {
		label = f.String()
	}
	if f := v.FieldByName("ID"); f.IsValid() && f.Kind() == reflect.String && f.String() != "" {
		return "[" + f.String() + "] " + label // key_metrics rows (KeyMetricRow.ID)
	}
	return label
}
