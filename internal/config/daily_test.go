package config

import (
	"strings"
	"testing"
)

const dailyYAML = `daily:
  enabled: true
  indices: ["yahoo/^NDX"]
  stocks:
    - {name: "США", earnings: nasdaq, symbols: ["SPY", "QQQ"]}
  bonds:
    - {country: "США", tenors: {2Y: ust_curve/UST_2Y, 10Y: ust_curve/UST_10Y}}
`

func TestDailyDefaults(t *testing.T) {
	cfg, err := loadPresetWith(t, "\ncftc:\n", "\n"+dailyYAML+"cftc:\n")
	if err != nil {
		t.Fatal(err)
	}
	d := cfg.Daily
	if d.Cron != "0 8 * * 1-5" || d.Dir != "daily" || d.File != "morning.md" || d.MaxChars != 24000 || d.PostHours != 24 || d.PostsPerTag != 3 || d.PostChars != 280 {
		t.Errorf("defaults: %+v", d)
	}
	if got := cfg.DailyNasdaqTickers(); strings.Join(got, ",") != "SPY,QQQ" {
		t.Errorf("nasdaq tickers %v", got)
	}
	if len(cfg.DailyRegions()) != len(cfg.Regions) {
		t.Errorf("regions %d", len(cfg.DailyRegions()))
	}
	if DailyTicker("SAP.DE") != "SAP" || DailyTicker("NVDA") != "NVDA" {
		t.Error("DailyTicker")
	}
}

func TestDailyValidate(t *testing.T) {
	for _, tc := range []struct{ name, old, new, want string }{
		{"bad tenor", "2Y: ust_curve/UST_2Y", "3Y: ust_curve/UST_2Y", `tenor "3Y"`},
		{"unknown series", "10Y: ust_curve/UST_10Y", "10Y: ust_curve/UST_11Y", "is not a configured series"},
		{"not a yahoo symbol", `"SPY", "QQQ"`, `"SPY", "SAP.DE"`, "SAP.DE is not in yahoo.symbols"},
		{"bad earnings", "earnings: nasdaq", "earnings: yahoo", "want nasdaq or nothing"},
		{"region dir", "  enabled: true\n", "  enabled: true\n  dir: usa\n", "other than a region's"},
		{"bad cron", "  enabled: true\n", "  enabled: true\n  cron: \"0 8 *\"\n", "daily.cron"},
		{"unknown region", "  enabled: true\n", "  enabled: true\n  regions: [mars]\n", `unknown region "mars"`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			y := strings.Replace(dailyYAML, tc.old, tc.new, 1)
			_, err := loadPresetWith(t, "\ncftc:\n", "\n"+y+"cftc:\n")
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("err = %v, want %q", err, tc.want)
			}
		})
	}
	// Off: nothing is checked.
	if _, err := loadPresetWith(t, "\ncftc:\n", "\n"+strings.Replace(dailyYAML, "enabled: true", "enabled: false\n  dir: usa", 1)+"cftc:\n"); err != nil {
		t.Errorf("disabled section: %v", err)
	}
}
