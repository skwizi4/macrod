package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"

	"macro-collector/internal/app"
	"macro-collector/internal/collect"
	"macro-collector/internal/store"
)

const consensusUsage = "consensus fetch [--source ff|nasdaq|all] [--from 2026-11-16 --to 2026-11-22]   (ff: the current week; nasdaq: days in UTC−5, default the last nasdaq_days)\n" +
	"  consensus unmatched [--days 14]   (High/Medium events of the feed with no consensus.events alias)"

func consensusCmd(env *app.Env, args []string) error {
	if len(args) == 0 {
		return errors.New("usage: macroctl " + consensusUsage)
	}
	if !env.Config.Consensus.Enabled {
		fmt.Println("consensus: disabled in config")
		return nil
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	st, err := store.Open(ctx, env.Config.DBPath)
	if err != nil {
		return err
	}
	defer st.Close()
	switch args[0] {
	case "fetch":
		return consensusFetch(ctx, env, st, args[1:])
	case "unmatched":
		return consensusUnmatched(ctx, env, st, args[1:])
	}
	return errors.New("usage: macroctl " + consensusUsage)
}

func consensusFetch(ctx context.Context, env *app.Env, st *store.Store, args []string) error {
	fs := flag.NewFlagSet("consensus fetch", flag.ExitOnError)
	source := fs.String("source", "all", "ff | nasdaq | all")
	fromS := fs.String("from", "", "nasdaq: first day (YYYY-MM-DD)")
	toS := fs.String("to", "", "nasdaq: last day (YYYY-MM-DD)")
	_ = fs.Parse(args)
	cfg := env.Config
	clients := collect.NewConsensusClients(cfg, env.Root)
	now := time.Now()
	var errs []error
	if *source == "ff" || *source == "all" {
		rep, err := collect.RunConsensusFF(ctx, cfg, st, clients, now)
		if err != nil {
			errs = append(errs, err)
		}
		fmt.Printf("consensus ff: events %d — new %d, updated %d, frozen %d, removed %d\n", rep.Events, rep.Inserted, rep.Updated, rep.Frozen, rep.Pruned)
	}
	if *source == "nasdaq" || *source == "all" {
		from, to := collect.NasdaqWindow(cfg, now)
		var err error
		if *fromS != "" {
			if from, err = time.Parse(time.DateOnly, *fromS); err != nil {
				return fmt.Errorf("--from: %w", err)
			}
		}
		if *toS != "" {
			if to, err = time.Parse(time.DateOnly, *toS); err != nil {
				return fmt.Errorf("--to: %w", err)
			}
		}
		if to.Before(from) {
			return errors.New("--to is before --from")
		}
		rep, err := collect.RunConsensusNasdaq(ctx, cfg, st, clients, from, to, now)
		if err != nil {
			errs = append(errs, err)
		}
		fmt.Printf("consensus nasdaq %s → %s: events %d — new %d, updated %d, actuals %d\n", from.Format(time.DateOnly), to.Format(time.DateOnly), rep.Events, rep.Inserted, rep.Updated, rep.Actuals)
	}
	if *source != "ff" && *source != "nasdaq" && *source != "all" {
		return fmt.Errorf("--source %q: want ff, nasdaq or all", *source)
	}
	return errors.Join(errs...)
}

// consensusUnmatched lists the stored High/Medium events of the feed that
// no alias of consensus.events covers: candidates to add.
func consensusUnmatched(ctx context.Context, env *app.Env, st *store.Store, args []string) error {
	fs := flag.NewFlagSet("consensus unmatched", flag.ExitOnError)
	days := fs.Int("days", 14, "days back and ahead of today")
	_ = fs.Parse(args)
	now := time.Now()
	rows, err := st.Consensus(ctx, now.AddDate(0, 0, -*days), now.AddDate(0, 0, *days))
	if err != nil {
		return err
	}
	seen := map[string]bool{}
	n := 0
	for _, r := range rows {
		if r.Source != store.ConsensusFF || (r.Impact != "High" && r.Impact != "Medium") {
			continue
		}
		if _, ok := env.Config.Consensus.ByKey(r.Area, r.Title); ok || seen[r.Area+"|"+r.Title] {
			continue
		}
		seen[r.Area+"|"+r.Title] = true
		n++
		fmt.Printf("%s %-6s %-3s %q  forecast %q  previous %q\n", r.ScheduledAt.Format("2006-01-02 15:04Z"), r.Impact, r.Area, r.Title, r.Forecast, r.Previous)
	}
	if n == 0 {
		fmt.Println("consensus: every High/Medium event has an alias")
	}
	return nil
}
