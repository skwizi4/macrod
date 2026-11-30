package verify

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"macro-collector/internal/config"
)

// The files of a check: the week as the agent read it, from the export
// archive (exchange/archive/<week>/), and the report as the daemon keeps it
// (reports/<region>/<week>/<agent>.md).

// ReportPath is the saved report of an agent.
func ReportPath(cfg *config.Config, region, week, agent string) string {
	return filepath.Join(cfg.Export.ReportsDir, region, week, agent+".md")
}

// ScorecardPath is the scorecard written next to the report.
func ScorecardPath(cfg *config.Config, region, week, agent string) string {
	return filepath.Join(cfg.Export.ReportsDir, region, week, agent+".verify.md")
}

// WeekOf loads what the agent read in week: its folder of the archive; the
// master (the forecast agent) reads the whole region and the analysts'
// reports of the week.
func WeekOf(cfg *config.Config, region, week, agent string) (*Week, error) {
	r, ok := cfg.Region(region)
	if !ok {
		return nil, fmt.Errorf("verify: no region %q", region)
	}
	a := r.AgentByID(agent)
	if a == nil {
		return nil, fmt.Errorf("verify: no agent %q in region %s", agent, region)
	}
	base := filepath.Join(cfg.Export.ExchangeDir, "archive", week, region)
	if agent != cfg.Forecast.Agent {
		return LoadWeek(filepath.Join(base, a.FolderName()))
	}
	w, err := LoadWeek(base)
	if err != nil {
		return nil, err
	}
	reports, _ := filepath.Glob(filepath.Join(cfg.Export.ReportsDir, region, week, "*.md"))
	for _, p := range reports {
		name := filepath.Base(p)
		if name == agent+".md" || strings.HasSuffix(name, ".verify.md") {
			continue
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return nil, fmt.Errorf("verify: %w", err)
		}
		w.add("reports/"+name, string(b))
	}
	return w, nil
}

// Run checks the saved report of agent in week and writes its scorecard
// next to it.
func Run(cfg *config.Config, region, week, agent string) (Result, error) {
	b, err := os.ReadFile(ReportPath(cfg, region, week, agent))
	if err != nil {
		return Result{}, fmt.Errorf("verify: report: %w", err)
	}
	w, err := WeekOf(cfg, region, week, agent)
	if err != nil {
		return Result{}, err
	}
	res := Check(string(b), w)
	out := ScorecardPath(cfg, region, week, agent)
	if err := os.WriteFile(out, []byte(res.Markdown(region+"/"+agent+" "+week)), 0o644); err != nil {
		return res, fmt.Errorf("verify: scorecard: %w", err)
	}
	return res, nil
}
