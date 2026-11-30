package main

import (
	"flag"
	"fmt"
	"os"
	"time"

	"macro-collector/internal/app"
	"macro-collector/internal/export"
	"macro-collector/internal/verify"
)

const verifyUsage = "verify-report --region usa [--week 2026-W48] (--agent monetary | --all) [--file report.md] [--strict]   (figures of an agent's report against the files of its week: [ID] citations and the rest; writes reports/<region>/<week>/<agent>.verify.md; exit 1 on mismatches only with --strict)"

func verifyCmd(env *app.Env, args []string) error {
	fs := flag.NewFlagSet("verify-report", flag.ExitOnError)
	region := fs.String("region", "", "region id")
	weekStr := fs.String("week", "", "ISO week (default: the last finished one)")
	agent := fs.String("agent", "", "agent id (monetary, master, …)")
	all := fs.Bool("all", false, "every agent of the region with a saved report for the week")
	file := fs.String("file", "", "a report file to check instead of the saved one (no scorecard is written)")
	strict := fs.Bool("strict", false, "exit 1 on a mismatch or an unknown ID")
	_ = fs.Parse(args)
	cfg := env.Config
	r, ok := cfg.Region(*region)
	if !ok {
		return fmt.Errorf("verify-report: --region: no region %q", *region)
	}
	week := *weekStr
	if week == "" {
		week = export.ISOWeek(export.LastPeriodEnd(time.Now(), cfg.Location).Add(-time.Minute), cfg.Location)
	}
	var agents []string
	switch {
	case *all:
		for _, a := range r.Agents {
			if _, err := os.Stat(verify.ReportPath(cfg, r.ID, week, a.ID)); err == nil {
				agents = append(agents, a.ID)
			}
		}
		if len(agents) == 0 {
			return fmt.Errorf("verify-report: no saved reports of %s %s", r.ID, week)
		}
	case *agent != "":
		agents = []string{*agent}
	default:
		return fmt.Errorf("verify-report: --agent or --all")
	}
	bad := 0
	for _, a := range agents {
		var res verify.Result
		var err error
		if *file != "" {
			b, rerr := os.ReadFile(*file)
			if rerr != nil {
				return rerr
			}
			w, werr := verify.WeekOf(cfg, r.ID, week, a)
			if werr != nil {
				return werr
			}
			res = verify.Check(string(b), w)
		} else if res, err = verify.Run(cfg, r.ID, week, a); err != nil {
			return err
		}
		fmt.Println(res.Markdown(r.ID + "/" + a + " " + week))
		bad += res.Count(verify.Mismatch) + res.Count(verify.UnknownID)
	}
	if *strict && bad > 0 {
		os.Exit(1)
	}
	return nil
}
