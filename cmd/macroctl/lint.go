package main

import (
	"bufio"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"macro-collector/internal/app"
	"macro-collector/internal/export"
	"macro-collector/internal/lint"
)

const lintUsage = "lint-export [--week 2026-W47] [--region usa|eu|all] [--examples examples] [--strict]   (checks the exported files by C1–C12 without a model; --week: the archived week; exit 1 on findings only with --strict)"

func lintCmd(env *app.Env, args []string) error {
	fs := flag.NewFlagSet("lint-export", flag.ExitOnError)
	region := fs.String("region", "all", "region id from the config, or all")
	weekStr := fs.String("week", "", "ISO week of exchange/archive (default: the current files of exchange/)")
	examples := fs.String("examples", "examples", "directory of the reference files")
	strict := fs.Bool("strict", false, "exit 1 when there are findings")
	_ = fs.Parse(args)
	regions, err := env.Config.SelectRegions(*region)
	if err != nil {
		return err
	}
	o := lint.Options{Examples: *examples, MaxChars: env.Config.Export.MaxFileChars}
	for _, r := range regions {
		o.Regions = append(o.Regions, r.ID)
	}
	exchange := env.Config.Export.ExchangeDir
	archive := filepath.Join(exchange, "archive")
	week := *weekStr
	if week != "" {
		o.Dir = filepath.Join(archive, week)
		if _, err := os.Stat(o.Dir); err != nil {
			return fmt.Errorf("lint-export: no archived week %s: %w", week, err)
		}
	} else {
		o.Dir = exchange
		if week = currentWeek(exchange, o.Regions); week == "" {
			return fmt.Errorf("lint-export: no exported files in %s", exchange)
		}
	}
	prev, err := previousWeek(week, env.Config.Location)
	if err != nil {
		return err
	}
	if _, err := os.Stat(filepath.Join(archive, prev)); err == nil {
		o.PrevDir = filepath.Join(archive, prev)
	}
	findings, err := lint.Run(o)
	if err != nil {
		return err
	}
	files := map[string]int{}
	for _, f := range findings {
		fmt.Println(f)
		files[f.File]++
	}
	against := "без прошлой недели"
	if o.PrevDir != "" {
		against = "прошлая неделя " + prev
	}
	fmt.Printf("\n%s: %d замечаний в %d файлах (%s)\n", week, len(findings), len(files), against)
	if *strict && len(findings) > 0 {
		os.Exit(1)
	}
	return nil
}

// previousWeek is the ISO week before week: the period containing a
// minute before its start (the start itself opens week).
func previousWeek(week string, loc *time.Location) (string, error) {
	end, err := export.PeriodEndOfWeek(week, loc)
	if err != nil {
		return "", err
	}
	return export.ISOWeek(end.AddDate(0, 0, -7).Add(-time.Minute), loc), nil
}

// currentWeek is the iso_week in the header of the first exported file.
func currentWeek(exchange string, regions []string) string {
	for _, r := range regions {
		files, _ := filepath.Glob(filepath.Join(exchange, r, "*", "*.md"))
		for _, path := range files {
			if w := headerWeek(path); w != "" {
				return w
			}
		}
	}
	return ""
}

func headerWeek(path string) string {
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for n := 0; sc.Scan() && n < 20; n++ {
		if w, ok := strings.CutPrefix(sc.Text(), "iso_week: "); ok {
			return strings.TrimSpace(w)
		}
	}
	return ""
}
