package config

import (
	"strings"
	"testing"
)

const consensusOK = `consensus:
  enabled: true
  ff_url: "https://ff.example/thisweek.json"
  ff_cron: "7 */3 * * *"
  nasdaq_url: "https://nq.example/economicevents?date={date}"
  nasdaq_cron: "40 6 * * *"
  nasdaq_days: 3
  holiday_importance: high
  currencies: {USD: usa}
  countries: {"United States": usa}
  actuals:
    - {nasdaq: "10-Year Note Yield", country: "United States", series: DGS10}
  events:
    - {ff: "10-y Yield", currency: USD, series: DGS10, transform: level}
    - {ff: "Flash Manufacturing PMI", currency: USD, nasdaq: "S&P Global Manufacturing PMI", country: "United States", calendar: true, actual: nasdaq, name: "PMI", importance: high}
`

func TestConsensusValidate(t *testing.T) {
	t.Setenv(EnvDataDir, "")
	c, err := Load(writeConfig(t, minimal+consensusOK))
	if err != nil {
		t.Fatal(err)
	}
	a, ok := c.Consensus.ByKey("USD", "10-y Yield")
	if !ok || a.Scale != 1 || c.Consensus.Region(a) != "usa" {
		t.Errorf("alias %+v %v", a, ok)
	}
	if got := c.Consensus.CurrencyList(); len(got) != 1 || got[0] != "USD" {
		t.Errorf("currencies %v", got)
	}
	// D33: Nasdaq's actual completes DGS10 here (a stand-in for UMCSENT).
	if f, ok := c.FillOf(SourceFRED, "DGS10"); !ok || f.Source != SourceNasdaq || f.ID != "DGS10" {
		t.Errorf("fill of DGS10 = %+v, %v", f, ok)
	}
	if a, ok := c.Consensus.ActualFor("United States", "10-Year Note Yield"); !ok || a.Series != "DGS10" {
		t.Errorf("actual = %+v, %v", a, ok)
	}
	bad := func(old, new string) string { return minimal + strings.Replace(consensusOK, old, new, 1) }
	for _, tt := range []struct{ name, cfg, wantErr string }{
		{"region", bad("{USD: usa}", "{USD: mars}"), `unknown region "mars"`},
		{"series", bad("series: DGS10", "series: NOPE"), `unknown series "NOPE"`},
		{"transform", bad("transform: level", "transform: z"), `transform "z"`},
		{"currency", bad("currency: USD, series", "currency: JPY, series"), `currency "JPY"`},
		{"country", bad(`country: "United States"`, "country: Mars"), `country "Mars"`},
		{"calendar row", bad(`name: "PMI", `, ""), "needs a name"},
		{"neither", bad("series: DGS10, transform: level", ""), "want series or calendar"},
		{"actual", bad("actual: nasdaq", "actual: ff"), `actual "ff"`},
		{"date", bad("{date}", ""), "no {date}"},
		{"actual series", bad("country: \"United States\", series: DGS10}", "country: \"United States\", series: NOPE}"), `actuals[0] "10-Year Note Yield": unknown series "NOPE"`},
		{"actual country", bad("{nasdaq: \"10-Year Note Yield\", country: \"United States\"", "{nasdaq: \"10-Year Note Yield\", country: Mars"), `country "Mars" not in consensus.countries`},
		{"cron", bad(`"7 */3 * * *"`, `"x"`), "ff_cron"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			_, err := Load(writeConfig(t, tt.cfg))
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Errorf("err = %v, want %q", err, tt.wantErr)
			}
		})
	}
}
