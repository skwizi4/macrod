package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"macro-collector/internal/app"
	"macro-collector/internal/collect"
	"macro-collector/internal/config"
	"macro-collector/internal/ingest"
	"macro-collector/internal/logging"
	"macro-collector/internal/sources/ecbtexts"
	"macro-collector/internal/sources/fred"
	"macro-collector/internal/sources/irtranscript"
)

// The --source values of backfill, fetch and record-fixtures: the tables
// below are both the dispatch and the lists of the usage and the errors,
// so they cannot drift apart. The numeric sources (config.NumericSources)
// are served by every command on top of them.

// backfillers run a backfill; since is the --since flag, "" if not given.
var backfillers = map[string]func(env *app.Env, since string) error{
	"fred": func(env *app.Env, since string) error {
		var t time.Time
		if since != "" {
			var err error
			if t, err = time.Parse(time.DateOnly, since); err != nil {
				return fmt.Errorf("--since: %w", err)
			}
		}
		return runFRED(env, ingest.Backfill, t)
	},
	"treasury":      noSince("treasury", "history_start is used", func(env *app.Env) error { return runTreasury(env, ingest.Backfill) }),
	"yahoo":         noSince("yahoo", "history_start is used", func(env *app.Env) error { return runYahoo(env, ingest.Backfill) }),
	"cftc":          noSince("cftc", "history_start is used", func(env *app.Env) error { return runCFTC(env, ingest.Backfill) }),
	"cboe":          noSince("cboe", "cboe.history_days is used", func(env *app.Env) error { return runCboe(env, ingest.Backfill) }),
	"prediction":    noSince("prediction", "prediction_markets.history_days is used", func(env *app.Env) error { return runPredict(env, ingest.Backfill) }),
	"telegram":      noSince("telegram", "posts.history_days and history_days of a source are used", func(env *app.Env) error { return runPosts(env, "telegram", true) }),
	"rss":           noSince("rss", "posts.history_days and history_days of a source are used", func(env *app.Env) error { return runPosts(env, "rss", true) }),
	"edgar":         noSince("edgar", "edgar.history_start is used", func(env *app.Env) error { return runEDGAR(env, ingest.Backfill) }),
	"finanzagentur": noSince("finanzagentur", "the history file starts in 1999", func(env *app.Env) error { return runBundAuctions(env, ingest.Backfill) }),
}

// noSince is a backfill that takes no --since.
func noSince(name, why string, run func(*app.Env) error) func(*app.Env, string) error {
	return func(env *app.Env, since string) error {
		if since != "" {
			return fmt.Errorf("--since is not supported for %s (%s)", name, why)
		}
		return run(env)
	}
}

// fetchers run an incremental fetch; days is the --days flag of views.
var fetchers = map[string]func(env *app.Env, days int) error{
	"fred":          func(env *app.Env, _ int) error { return runFRED(env, ingest.Incremental, time.Time{}) },
	"fed":           func(env *app.Env, _ int) error { return runFed(env) },
	"ecb_texts":     func(env *app.Env, _ int) error { return runECBTexts(env) },
	"treasury":      func(env *app.Env, _ int) error { return runTreasury(env, ingest.Incremental) },
	"yahoo":         func(env *app.Env, _ int) error { return runYahoo(env, ingest.Incremental) },
	"cftc":          func(env *app.Env, _ int) error { return runCFTC(env, ingest.Incremental) },
	"cboe":          func(env *app.Env, _ int) error { return runCboe(env, ingest.Incremental) },
	"prediction":    func(env *app.Env, _ int) error { return runPredict(env, ingest.Incremental) },
	"intraday":      func(env *app.Env, _ int) error { return runIntraday(env) },
	"telegram":      func(env *app.Env, _ int) error { return runPosts(env, "telegram", false) },
	"rss":           func(env *app.Env, _ int) error { return runPosts(env, "rss", false) },
	"posts":         func(env *app.Env, _ int) error { return runPosts(env, "posts", false) },
	"views":         func(env *app.Env, days int) error { return runViews(env, days) },
	"edgar":         func(env *app.Env, _ int) error { return runEDGAR(env, ingest.Incremental) },
	"finanzagentur": func(env *app.Env, _ int) error { return runBundAuctions(env, ingest.Incremental) },
	"issuers":       func(env *app.Env, _ int) error { return runIssuers(env) },
	"all":           func(env *app.Env, _ int) error { return fetchAll(env) },
}

// fetchAll fetches every source; one failing does not stop the others.
func fetchAll(env *app.Env) error {
	var ecbErr, faErr, isErr error
	if env.Config.Issuers.Enabled {
		isErr = runIssuers(env)
	}
	if env.Config.ECBTexts.Enabled {
		ecbErr = runECBTexts(env)
	}
	if env.Config.Finanzagentur.Enabled {
		faErr = runBundAuctions(env, ingest.Incremental)
	}
	return errors.Join(runFRED(env, ingest.Incremental, time.Time{}), runFed(env), ecbErr, faErr, isErr,
		runTreasury(env, ingest.Incremental), runYahoo(env, ingest.Incremental), runCFTC(env, ingest.Incremental),
		runCboe(env, ingest.Incremental), runPredict(env, ingest.Incremental), runPosts(env, "posts", false), runEDGAR(env, ingest.Incremental),
		runNumeric(env, ingest.Incremental, true, numericSourceNames(env.Config)...))
}

// recordFlags are the flags of record-fixtures.
type recordFlags struct {
	dir    string
	ticker string
	fy, q  int
}

// recorders write the fixtures of a source into f.dir.
var recorders = map[string]func(env *app.Env, f recordFlags) error{
	"fred": func(env *app.Env, f recordFlags) error {
		client, err := fred.New(os.Getenv(fred.EnvAPIKey), fred.WithLogger(logging.For(env.Root, "fred")))
		if err != nil {
			return err
		}
		return client.RecordFixtures(context.Background(), f.dir)
	},
	"fed":               func(env *app.Env, f recordFlags) error { return recordFed(env, f.dir) },
	irtranscript.Source: func(env *app.Env, f recordFlags) error { return recordTranscript(env, f.dir, f.ticker, f.fy, f.q) },
	"ecb_texts": func(env *app.Env, f recordFlags) error {
		e := &env.Config.ECBTexts
		if !e.Enabled {
			return fmt.Errorf("ecb_texts is not enabled in the config")
		}
		site := collect.ECBSite(env.Config, collect.NewECBClient(env.Config, env.Root), env.Root)
		return site.RecordFixtures(context.Background(), f.dir, e.RSS, e.MeetingCalendar, map[string]string{
			ecbtexts.DocDecision: e.Lists.Decisions, ecbtexts.DocStatement: e.Lists.Statements, ecbtexts.DocAccounts: e.Lists.Accounts,
		}, time.Now().In(e.Location).Year())
	},
	"treasury": func(env *app.Env, f recordFlags) error {
		return newTreasuryClient(env).RecordFixtures(context.Background(), f.dir)
	},
	"yahoo": func(env *app.Env, f recordFlags) error {
		return newYahooClient(env).RecordFixtures(context.Background(), f.dir)
	},
	"cftc": func(env *app.Env, f recordFlags) error {
		return newCFTCClient(env).RecordFixtures(context.Background(), f.dir)
	},
	"gemini": func(env *app.Env, f recordFlags) error {
		g, err := newGemini(env)
		if err != nil {
			return err
		}
		return g.RecordFixtures(context.Background(), f.dir)
	},
	"edgar": func(env *app.Env, f recordFlags) error {
		c, err := newEDGARClient(env)
		if err != nil {
			return err
		}
		return c.RecordFixtures(context.Background(), f.dir)
	},
	// phase 5d: trimmed XBRL instances next to the edgar fixtures
	"edgar-instances": func(env *app.Env, f recordFlags) error {
		c, err := newEDGARClient(env)
		if err != nil {
			return err
		}
		return c.RecordInstanceFixtures(context.Background(), f.dir, collect.InstanceSelects(env.Config))
	},
	"finanzagentur": func(env *app.Env, f recordFlags) error { return recordBundAuctions(env, f.dir) },
}

// fixtureDir is the default directory of record-fixtures --source name.
func fixtureDir(name string) string {
	switch name {
	case "gemini":
		return filepath.Join("testdata", "classify")
	case irtranscript.Source:
		return filepath.Join("testdata", "ir")
	case "edgar-instances":
		return filepath.Join("testdata", "edgar")
	}
	return filepath.Join("testdata", name)
}

// allNumericSources are the names of the numeric source sections, enabled
// or not, as config.NumericSources lists them.
func allNumericSources() []string {
	var out []string
	for _, s := range (&config.Config{}).NumericSources() {
		out = append(out, s.Name)
	}
	return out
}

// sourceNames are the keys of a table (sorted, "all" last) and then the
// numeric sources.
func sourceNames[F any](table map[string]F) []string {
	var out []string
	for n := range table {
		if n != "all" {
			out = append(out, n)
		}
	}
	slices.Sort(out)
	out = append(out, allNumericSources()...)
	if _, ok := table["all"]; ok {
		out = append(out, "all")
	}
	return out
}

// sourceList is the names for a usage line: a|b|c.
func sourceList[F any](table map[string]F) string { return strings.Join(sourceNames(table), "|") }

// unknownSource is the error of a --source not in the table.
func unknownSource[F any](table map[string]F, got string) error {
	return fmt.Errorf("--source must be one of %s, got %q", strings.Join(sourceNames(table), ", "), got)
}
