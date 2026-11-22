package export

import (
	"context"
	"strings"
	"testing"
	"text/template"
	"time"

	"macro-collector/internal/config"
	"macro-collector/internal/model"
	"macro-collector/internal/transform"
)

type gapsModel struct {
	Inflation []InflationRow
	Other     []InflationRow
}

const gapsTemplate = `{{range .Inflation}}| {{.Label}} | {{pct1 .YoY}} | {{pct1 .MoM}} | {{pct1 .A6M}} |
{{end}}{{gapNotes .Inflation}}--
{{range .Other}}| {{.Label}} | {{pct1 .YoY}} |
{{end}}{{gapNotes .Other}}`

// monthsWithout is a monthly index from 2025-08 to 2026-10 without the
// months in skip.
func monthsWithout(skip ...string) []model.Observation {
	var obs []model.Observation
	for m := day("2025-08-01"); !m.After(day("2026-10-01")); m = m.AddDate(0, 1, 0) {
		if !strings.Contains(strings.Join(skip, " "), m.Format("2006-01")) {
			obs = append(obs, model.Observation{Date: m, Value: 300 + float64(m.Month())})
		}
	}
	return obs
}

func gapRow(t *testing.T, label string, obs []model.Observation) InflationRow {
	t.Helper()
	res, err := transform.Compute(transform.Input{Obs: obs, Freq: "m"}, []string{transform.YoY, transform.MoM})
	if err != nil {
		t.Fatal(err)
	}
	return InflationRow{Metric: Metric{Label: label, Flags: []string{}}, YoY: qty(res.Values[transform.YoY], unitPercent),
		MoM: qty(res.Values[transform.MoM], unitPercent), A6M: qty(transform.Value{}, unitPercent)} // A6M: not configured
}

func renderGaps(t *testing.T, m gapsModel) string {
	t.Helper()
	tm := template.Must(template.New("t").Funcs(templateFuncs).Parse(gapsTemplate))
	var b strings.Builder
	if err := tm.Execute(&b, numberGaps(&m)); err != nil {
		t.Fatal(err)
	}
	return b.String()
}

// A YoY over a hole at t−12 is "—¹" with one footnote naming the month for
// every row with that hole; a row without it has its number; a transform
// that is not configured stays a bare "—"; a table without holes has no
// footnote; a value copied into another table gets that table's number.
func TestGapFootnotes(t *testing.T) {
	cpi := gapRow(t, "CPI", monthsWithout("2025-10"))
	core := gapRow(t, "Core CPI", monthsWithout("2025-10"))
	clean := gapRow(t, "PCE", monthsWithout())
	got := renderGaps(t, gapsModel{Inflation: []InflationRow{clean, cpi, core}, Other: []InflationRow{cpi}})
	want := `| PCE | 0.0% | 0.3% | — |
| CPI | —¹ | 0.3% | — |
| Core CPI | —¹ | 0.3% | — |

¹ YoY: нет значения ряда за 2025-10 — базы для расчёта нет.
--
| CPI | —¹ |

¹ YoY: нет значения ряда за 2025-10 — базы для расчёта нет.
`
	if got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
	got = renderGaps(t, gapsModel{Inflation: []InflationRow{clean}})
	if strings.Contains(got, "¹") {
		t.Errorf("a table without holes has a footnote:\n%s", got)
	}
	// Outside a numbered table the reason is written in the cell.
	if s := gapped(pct1)(cpi.YoY); s != "— (нет базы: 2025-10)" && s != "—¹" {
		t.Errorf("unnumbered cell %q", s)
	}
}

// A manual series without a value: before its release "ждём Ifo 11-24",
// after it "нет ввода" and a line in the missing section, without release
// days "нет ввода" and a line; a value typed in is shown as it is.
func TestManualBlank(t *testing.T) {
	cfg, err := presetConfigErr(t, "eu-equities", "eu", t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	berlin, _ := time.LoadLocation("Europe/Berlin")
	for _, c := range []struct {
		name       string
		last, next time.Time
		cell, gap  string
	}{
		{"before the release", time.Time{}, time.Date(2026, 11, 24, 0, 0, 0, 0, berlin), "ждём Ifo 11-24", ""},
		{"after the release", time.Date(2026, 11, 24, 0, 0, 0, 0, berlin), time.Time{}, "нет ввода", "релиз 2026-11-24 прошёл, значение не введено"},
		{"no release days", time.Time{}, time.Time{}, "нет ввода", "дат релиза нет"},
	} {
		ix := &ReleaseIndex{last: map[string]time.Time{}, next: map[string]time.Time{}}
		if !c.last.IsZero() {
			ix.last["IFO_CLIMATE"] = c.last
		}
		if !c.next.IsZero() {
			ix.next["IFO_CLIMATE"] = c.next
		}
		w := &week{cfg: cfg, releases: ix}
		v := view{ref: ref{config.SourceManual, "IFO_CLIMATE"}, Label: "Ifo Business Climate", Kind: kindIndex, V: map[string]transform.Value{}}
		if err := w.manualBlank(ctx, &v); err != nil {
			t.Fatal(err)
		}
		q := levelQty(v)
		if s := gapped(kindIndex.level)(q); s != c.cell {
			t.Errorf("%s: cell %q, want %q", c.name, s, c.cell)
		}
		if c.gap == "" && v.Gap != "" || !strings.Contains(v.Gap, c.gap) {
			t.Errorf("%s: missing line %q, want %q", c.name, v.Gap, c.gap)
		}
		v.V[transform.Level] = some(88.4)
		if s := gapped(kindIndex.level)(levelQty(v)); s != "88.4" {
			t.Errorf("%s: a typed-in value shows as %q", c.name, s)
		}
	}
}

// COT at the end of W46 (Sunday 11-15): the report of 11-03 waits for the
// Monday 11-16 release of the schedule; without the moved day the Friday
// 11-13 has passed and the row is stale; a week later, nothing to say.
func TestCOTStatus(t *testing.T) {
	cfg := &config.Config{}
	cfg.CFTC.Delayed = []time.Time{day("2026-11-16")}
	bratislava, _ := time.LoadLocation("Europe/Bratislava")
	w := &week{cfg: cfg, to: time.Date(2026, 11, 15, 16, 0, 0, 0, bratislava)}
	next, status := w.cotStatus(day("2026-11-03"))
	r := COTRow{Date: Day{day("2026-11-03")}, NextRelease: next, Status: status}
	if got := cotDateCell(r); got != "2026-11-03 · ждём COT 11-16" {
		t.Errorf("moved release: %q", got)
	}
	cfg.CFTC.Delayed = nil
	next, status = w.cotStatus(day("2026-11-03"))
	if got := cotDateCell(COTRow{Date: Day{day("2026-11-03")}, NextRelease: next, Status: status}); got != "2026-11-03 · stale" {
		t.Errorf("missed release: %q", got)
	}
	w.to = time.Date(2026, 11, 22, 16, 0, 0, 0, bratislava)
	next, status = w.cotStatus(day("2026-11-17"))
	if got := cotDateCell(COTRow{Date: Day{day("2026-11-17")}, NextRelease: next, Status: status}); got != "2026-11-17" {
		t.Errorf("plain week: %q", got)
	}
}

// EU Micro: no share count is said in the Δ cap. cell.
func TestIssuerCapNoShares(t *testing.T) {
	r := IssuerReaction{Pct: qty(some(2.1), unitPercent), CapChange: Quantity{Unit: unitEURBn, Missing: &Missing{Reason: reasonNoShares, Text: "нет числа акций"}}}
	if got := issuerCapCell(r); got != "нет числа акций" {
		t.Errorf("cap cell %q", got)
	}
	r.CapChange = qty(some(4.2), unitEURBn)
	if got := issuerCapCell(r); got != "≈ +4.2 млрд €" {
		t.Errorf("cap cell %q", got)
	}
}
