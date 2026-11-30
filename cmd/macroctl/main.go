// Command macroctl is the CLI for one-off operations (ТЗ §13).
package main

import (
	"flag"
	"fmt"
	"os"
	"sort"
	"strings"

	"macro-collector/internal/app"
	"macro-collector/internal/classify"
	"macro-collector/internal/collect"
	"macro-collector/internal/config"
	"macro-collector/internal/logging"

	// Embedded zone database: the Docker image has no /usr/share/zoneinfo.
	_ "time/tzdata"
)

type command struct {
	usage string
	run   func(env *app.Env, args []string) error
}

var commands = map[string]command{
	"backfill": {
		usage: "backfill --source " + sourceList(backfillers) + " [--since 2000-01-01]   (telegram|rss: reload history_days)",
		run:   backfill,
	},
	"fetch": {
		usage: "fetch --source " + sourceList(fetchers) + "   (views: Telegram views of the last 8 days)",
		run:   fetch,
	},
	"calendar": {
		usage: "calendar [--days 14] [--refresh] [--all]",
		run:   calendarCmd,
	},
	"export": {
		usage: "export [--region usa|eu|all] [--week 2026-W43] [--dry-run] [--no-deliver] | export --daily [--dry-run [--out FILE]] [--no-deliver]   (writes exchange/, then git push, webhook and Telegram if configured)",
		run:   exportCmd,
	},
	"diff": {
		usage: "diff --type fomc|ecb [--latest | --a <id> --b <id>]",
		run:   diffCmd,
	},
	"status": {
		usage: "status [--all]",
		run:   statusCmd,
	},
	"classify": {
		usage: "classify [--reprocess [--since 2026-10-01]] [--keywords-only]   (tags pending posts)",
		run:   classifyCmd,
	},
	"source-check": {
		usage: "source-check [--days 30] tg:<handle> | rss:<url>   (try a channel or feed before adding it; stores nothing)",
		run:   sourceCheck,
	},
	"serve": {
		usage: "serve [--addr 127.0.0.1:8080]   (read-only dashboard; not loopback needs MACRO_DASHBOARD_PASSWORD)",
		run:   serveCmd,
	},
	"site": {
		usage: "site [--out site] [--demo] | site --publish   (static dashboard; --demo: only open data; --publish: demo build to site.repo now)",
		run:   siteCmd,
	},
	"forecast": {
		usage: forecastUsage,
		run:   forecastCmd,
	},
	"consensus": {
		usage: consensusUsage,
		run:   consensusCmd,
	},
	"guidance": {
		usage: guidanceUsage,
		run:   guidanceCmd,
	},
	"doctor": {
		usage: "doctor [--local] [--min-free-gb 1] [--timeout 30s]   (config, keys, one request per source, database, disk; exit 1 on failure)",
		run:   doctorCmd,
	},
	"issuers": {
		usage: issuersUsage,
		run:   issuersCmd,
	},
	"input": {
		usage: inputUsage,
		run:   inputCmd,
	},
	"lint-export": {
		usage: lintUsage,
		run:   lintCmd,
	},
	"verify-report": {
		usage: verifyUsage,
		run:   verifyCmd,
	},
	"record-fixtures": {
		usage: "record-fixtures [--source " + sourceList(recorders) + "] [--dir testdata/<source>] [--ticker T --fy N --q N]   (overwrites fixtures with live responses; gemini: answers on testdata/classify/labeled.json)",
		run:   recordFixtures,
	},
}

func recordFixtures(env *app.Env, args []string) error {
	fs := flag.NewFlagSet("record-fixtures", flag.ExitOnError)
	source := fs.String("source", "fred", "source: "+sourceList(recorders))
	var f recordFlags
	fs.StringVar(&f.dir, "dir", "", "output directory (default testdata/<source>)")
	fs.StringVar(&f.ticker, "ticker", "", "transcript: company of edgar.transcripts.companies")
	fs.IntVar(&f.fy, "fy", 0, "transcript: fiscal year")
	fs.IntVar(&f.q, "q", 0, "transcript: fiscal quarter 1–4")
	_ = fs.Parse(args)
	if f.dir == "" {
		f.dir = fixtureDir(*source)
	}
	if isNumericSource(env.Config, *source) {
		src, ok := collect.NewNumericSource(env.Config, *source, env.Root)
		if !ok {
			return fmt.Errorf("source %s is not enabled in the config", *source)
		}
		return recordNumeric(env, *source, src, f.dir)
	}
	run, ok := recorders[*source]
	if !ok {
		return unknownSource(recorders, *source)
	}
	return run(env, f)
}

// newGemini is the Gemini classifier of the config; it needs GEMINI_API_KEY.
func newGemini(env *app.Env) (*classify.Gemini, error) {
	cfg := env.Config.Classify.Gemini
	key := os.Getenv(config.EnvGeminiKey)
	if key == "" {
		return nil, fmt.Errorf("%s is not set (.env)", config.EnvGeminiKey)
	}
	prompt, err := classify.LoadPrompt(cfg.PromptPath, cfg.Tags)
	if err != nil {
		return nil, err
	}
	return classify.NewGemini(cfg, key, prompt, logging.For(env.Root, "classify")), nil
}

func main() {
	global := flag.NewFlagSet("macroctl", flag.ExitOnError)
	configPath := global.String("config", "config.yaml", "path to config.yaml")
	envPath := global.String("env", ".env", "path to .env (missing file is fine)")
	dataDir := global.String("data-dir", "", "data directory; overrides env "+config.EnvDataDir+" and data_dir in the config")
	global.Usage = func() { usage(global) }
	_ = global.Parse(os.Args[1:])

	if global.NArg() == 0 {
		usage(global)
		os.Exit(2)
	}
	name := global.Arg(0)
	if name == initCommand {
		if err := runInit(*configPath, global.Args()[1:]); err != nil {
			fmt.Fprintf(os.Stderr, "macroctl %s: %v\n", name, err)
			os.Exit(1)
		}
		return
	}
	cmd, ok := commands[name]
	if !ok {
		fmt.Fprintf(os.Stderr, "macroctl: unknown command %q\n\n", name)
		usage(global)
		os.Exit(2)
	}

	env, err := app.Setup("macroctl", *configPath, *envPath, *dataDir)
	if err != nil {
		fmt.Fprintln(os.Stderr, "macroctl:", err)
		os.Exit(1)
	}
	err = cmd.run(env, global.Args()[1:])
	env.Close()
	if err != nil {
		fmt.Fprintf(os.Stderr, "macroctl %s: %v\n", name, err)
		os.Exit(1)
	}
}

func usage(fs *flag.FlagSet) {
	names := make([]string, 0, len(commands))
	for n := range commands {
		names = append(names, n)
	}
	sort.Strings(names)
	var b strings.Builder
	b.WriteString("usage: macroctl [--config config.yaml] [--env .env] [--data-dir DIR] <command> [flags]\n\ncommands:\n")
	fmt.Fprintf(&b, "  %s\n", initUsage)
	for _, n := range names {
		fmt.Fprintf(&b, "  %s\n", commands[n].usage)
	}
	b.WriteString("\nglobal flags:\n")
	fmt.Fprint(os.Stderr, b.String())
	fs.SetOutput(os.Stderr)
	fs.PrintDefaults()
}
