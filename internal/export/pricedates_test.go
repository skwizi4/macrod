package export

import (
	"testing"
	"time"

	"macro-collector/internal/config"
)

// C1: a file mixing closes of different days names each source's date.
func TestPriceDates(t *testing.T) {
	d := func(s string) time.Time { return day(s) }
	vs := []view{
		{ref: ref{"yahoo", "^GDAXI"}, Freq: "d", Last: d("2026-11-13")},
		{ref: ref{"yahoo", "EURUSD=X"}, Freq: "d", Last: d("2026-11-12")},
		{ref: ref{"fred", "DGS10"}, Freq: "d", Last: d("2026-11-12")},
		{ref: ref{"bundesbank", "BUND_10Y"}, Freq: "d", Last: d("2026-11-13")},
		{ref: ref{config.SourceDerived, "UST_BUND"}, Freq: "d", Last: d("2026-11-12")},
		{ref: ref{"ecb", "ECB_ASSETS"}, Freq: "w", Last: d("2026-11-07")},
		{ref: ref{"eurostat", "GDP_EA"}, Freq: "q", Last: d("2026-07-01")},
		{ref: ref{"fred", "DGS2"}, Freq: "d"}, // no data
	}
	ps := priceDates(vs)
	want := "Yahoo 2026-11-13; Бундесбанк 2026-11-13; FRED 2026-11-12 (лаг 1 д.); ЕЦБ 2026-11-07 (недельный)"
	if got := priceDatesLine(ps); got != want {
		t.Errorf("line = %q, want %q", got, want)
	}
	// one day and no weekly series: nothing to say
	if got := priceDatesLine(priceDates(vs[:1])); got != "" {
		t.Errorf("one source: %q", got)
	}
	if got := priceDatesLine(nil); got != "" {
		t.Errorf("no prices: %q", got)
	}
}

// EC1: the units line of key_metrics names only what the file has — no
// dollar amounts and no VIX ratios in Europe's.
func TestKeyLegendByRows(t *testing.T) {
	d := Day{day("2026-11-13")}
	pct := Quantity{Unit: unitPercent}
	eu := []KeyMetricRow{
		{Form: keyFormSeries, Label: "Deposit Rate (ЕЦБ)", Kind: kindRate, Freq: "d", Date: d},
		{Form: keyFormTransform, Label: "HICP core 3mA", Freq: "m", Date: d},
		{Form: keyFormSeries, Label: "UST-Bund 10Y", Kind: kindBP, Freq: "d", Date: d},
		{Form: keyFormSeries, Label: "ZEW Economic Sentiment", Kind: kindIndex, Freq: "m", Date: d},
		{Form: keyFormSeries, Label: "EUR/USD", Kind: kindFX, Freq: "d", Date: d, Change1W: pct},
		{Form: keyFormSeries, Label: "VDAX-NEW (STOXX)", Kind: kindIndex, Freq: "d", Date: d},
		{Form: keyFormSeries, Label: "GER40/NDX", Kind: kindIndex, Freq: "d", Date: d, Change1W: pct},
	}
	want := "Δ1w / Δ4w: ставки, доходности и спреды — в б.п.; цены и индексы — в %; VDAX-NEW — в пунктах. Для месячных рядов Δ1w = `—`, а в Δ4w — значение прошлого релиза (`пред.: …`)."
	if got := keyLegend(eu); got != want {
		t.Errorf("EU legend:\n%s\nwant\n%s", got, want)
	}
}
