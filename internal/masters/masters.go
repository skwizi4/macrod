// Package masters takes the reports the agents publish to the exchange
// repository after the user's approval in the chat (beyond the spec,
// approved by the user 2026-11-22) — the masters' to
// masters/<region>/<iso_week>.md, the analysts' to
// reports/<region>/<iso_week>/<agent>.md — into the daemon's
// reports/<region>/<week>/<agent>.md, where previous_report.md, the forecast
// log and the dashboard read them, and finds the latest master's report for
// the morning brief.
package masters

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"time"

	"macro-collector/internal/config"
	"macro-collector/internal/forecast"
	"macro-collector/internal/store"
	"macro-collector/internal/verify"
)

// Dir is the folder of exchange/ the masters publish to.
const Dir = "masters"

// AgentsDir is the folder of exchange/ the analysts publish to.
const AgentsDir = "reports"

var fileRe = regexp.MustCompile(`^(\d{4}-W\d{2})\.md$`)

// Report is one published report.
type Report struct {
	Region string
	Agent  string // agent id; the master's is the forecast agent
	Week   string
	Path   string // in exchange/, from its root: masters/usa/2026-W47.md
	Body   []byte
	// Forecast is the parsed forecast block; ForecastErr why there is none.
	Forecast    []store.ForecastItem
	ForecastErr error
	// Verify is the check of the report's figures against its week (batch
	// B20), VerifyErr why there is none.
	Verify    *verify.Result
	VerifyErr error
}

// agent is the id the report is saved under: the forecast agent, if the
// region has it.
func agent(cfg *config.Config, r *config.Region) (string, bool) {
	id := cfg.Forecast.Agent
	return id, r.AgentByID(id) != nil
}

// Reports are the published reports of region, oldest week first.
func Reports(cfg *config.Config, region string) ([]Report, error) {
	dir := filepath.Join(cfg.Export.ExchangeDir, Dir, region)
	entries, err := os.ReadDir(dir)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("masters read %s: %w", dir, err)
	}
	var out []Report
	for _, e := range entries {
		m := fileRe.FindStringSubmatch(e.Name())
		if e.IsDir() || m == nil {
			continue
		}
		body, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			return nil, fmt.Errorf("masters read %s: %w", e.Name(), err)
		}
		rep := Report{Region: region, Agent: cfg.Forecast.Agent, Week: m[1], Path: filepath.ToSlash(filepath.Join(Dir, region, e.Name())), Body: body}
		rep.Forecast, rep.ForecastErr = forecast.Parse(body, func(name string) bool { _, ok := cfg.ForecastInstrument(name); return ok })
		out = append(out, rep)
	}
	slices.SortFunc(out, func(a, b Report) int { return cmpWeek(a.Week, b.Week) })
	return out, nil
}

// cmpWeek orders "2026-W47" strings (zero-padded: plain comparison).
func cmpWeek(a, b string) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	}
	return 0
}

// Latest is the newest report of region published for a week up to week
// (inclusive); ok is false without one.
func Latest(cfg *config.Config, region, week string) (Report, bool, error) {
	reps, err := Reports(cfg, region)
	if err != nil {
		return Report{}, false, err
	}
	for i := len(reps) - 1; i >= 0; i-- {
		if reps[i].Week <= week {
			return reps[i], true, nil
		}
	}
	return Report{}, false, nil
}

// AgentReports are the analysts' published reports of region:
// reports/<region>/<iso_week>/<agent>.md for the region's agents other than
// the master; files of unknown agents are left alone.
func AgentReports(cfg *config.Config, r *config.Region) ([]Report, error) {
	dir := filepath.Join(cfg.Export.ExchangeDir, AgentsDir, r.ID)
	weeks, err := os.ReadDir(dir)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("masters read %s: %w", dir, err)
	}
	var out []Report
	for _, wk := range weeks {
		if !wk.IsDir() || !weekRe.MatchString(wk.Name()) {
			continue
		}
		for _, a := range r.Agents {
			if a.ID == cfg.Forecast.Agent {
				continue // the master publishes to masters/
			}
			rel := filepath.Join(AgentsDir, r.ID, wk.Name(), a.ID+".md")
			body, err := os.ReadFile(filepath.Join(cfg.Export.ExchangeDir, rel))
			if os.IsNotExist(err) {
				continue
			}
			if err != nil {
				return nil, fmt.Errorf("masters read %s: %w", rel, err)
			}
			out = append(out, Report{Region: r.ID, Agent: a.ID, Week: wk.Name(), Path: filepath.ToSlash(rel), Body: body})
		}
	}
	return out, nil
}

var weekRe = regexp.MustCompile(`^\d{4}-W\d{2}$`)

// Import copies each published report of every region — the master's and
// the analysts' — into reports/ when it is new or changed, and imports the
// master's forecast (forecast.enabled). It returns the reports copied.
func Import(ctx context.Context, cfg *config.Config, st *store.Store, now time.Time) ([]Report, error) {
	var out []Report
	for i := range cfg.Regions {
		r := &cfg.Regions[i]
		var reps []Report
		if _, ok := agent(cfg, r); ok {
			m, err := Reports(cfg, r.ID)
			if err != nil {
				return out, err
			}
			reps = m
		}
		a, err := AgentReports(cfg, r)
		if err != nil {
			return out, err
		}
		reps = append(reps, a...)
		for _, rep := range reps {
			dst := filepath.Join(cfg.Export.ReportsDir, r.ID, rep.Week, rep.Agent+".md")
			if old, err := os.ReadFile(dst); err == nil && bytes.Equal(old, rep.Body) {
				continue
			}
			if err := writeFile(dst, rep.Body); err != nil {
				return out, err
			}
			if rep.Agent == cfg.Forecast.Agent && cfg.Forecast.Enabled && st != nil {
				log := &forecast.Log{Store: st, Config: cfg}
				if _, err := log.Import(ctx, r.ID, rep.Week, now); err != nil {
					return out, fmt.Errorf("masters forecast %s %s: %w", r.ID, rep.Week, err)
				}
			}
			// The figures against the week's files (B20): a scorecard next to
			// the report; a failure does not stop the import.
			res, err := verify.Run(cfg, r.ID, rep.Week, rep.Agent)
			if err != nil {
				rep.VerifyErr = err
			} else {
				rep.Verify = &res
			}
			out = append(out, rep)
		}
	}
	return out, nil
}

// writeFile writes through a temporary file, so a reader never sees half.
func writeFile(path string, body []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("masters mkdir: %w", err)
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, body, 0o644); err != nil {
		return fmt.Errorf("masters write %s: %w", path, err)
	}
	if err := os.Rename(tmp, path); err != nil {
		return fmt.Errorf("masters write %s: %w", path, err)
	}
	return nil
}

// Message is the Telegram line about a report taken: region, week and the
// forecast or why it does not count.
func Message(cfg *config.Config, rep Report) string {
	if rep.Agent != cfg.Forecast.Agent {
		return fmt.Sprintf("📥 Отчёт %s %s, %s принят демоном (%s)", cfg.RegionTitle(rep.Region), rep.Agent, rep.Week, rep.Path) + verifyLine(rep)
	}
	s := fmt.Sprintf("📥 Отчёт мастера %s, %s принят демоном (%s)", cfg.RegionTitle(rep.Region), rep.Week, rep.Path)
	if rep.ForecastErr != nil {
		return s + "\n⚠ блок forecast: " + rep.ForecastErr.Error() + " — прогноз не засчитан" + verifyLine(rep)
	}
	for _, f := range rep.Forecast {
		s += fmt.Sprintf("\nпрогноз: %s %s, слом %s", f.Instrument, f.Direction, trimFloat(f.Invalidation))
	}
	return s + verifyLine(rep)
}

// verifyLine is the check of the figures under the message: the summary,
// ⚠ when a figure disagrees with its cited row.
func verifyLine(rep Report) string {
	switch {
	case rep.VerifyErr != nil:
		return "\n⚠ сверка не выполнена: " + rep.VerifyErr.Error()
	case rep.Verify == nil:
		return ""
	}
	mark := ""
	if rep.Verify.Count(verify.Mismatch)+rep.Verify.Count(verify.UnknownID) > 0 {
		mark = "⚠ "
	}
	return "\n" + mark + rep.Verify.Summary() + " (разбор — " + rep.Agent + ".verify.md)"
}

func trimFloat(v float64) string {
	return fmt.Sprintf("%g", v)
}
