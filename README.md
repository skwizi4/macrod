# macro-collector

[![CI](https://img.shields.io/github/actions/workflow/status/skwizi4/macrod/ci.yml?branch=master&label=CI)](https://github.com/skwizi4/macrod/actions/workflows/ci.yml)
[![Go](https://img.shields.io/github/go-mod/go-version/skwizi4/macrod)](go.mod)
[![License: MIT](https://img.shields.io/badge/license-MIT-blue.svg)](LICENSE)
[![Release](https://img.shields.io/github/v/release/skwizi4/macrod)](https://github.com/skwizi4/macrod/releases/latest)

**English** · [Русский](README.ru.md)

> A self-hosted Go pipeline that turns 25+ official and market data sources for the US and Europe into **verified, citation-ready weekly briefings** for a team of ten LLM analyst agents — with point-in-time storage, explicit data-quality rules and an automatic check of every number the agents write.

**Live demo (open data only):** https://skwizi4.github.io/macro-site/

![Dashboard — USA](docs/img/dashboard-usa.png)
![Dashboard — Europe](docs/img/dashboard-eu.png)

## Why this exists

A language model can reason about the macro picture, but on its own it invents or mixes up numbers, does not know what was known on a given date, confuses a monthly change with an annualised three-month rate, and treats one noisy headline as a trend. Raw APIs do not help: FRED, the ECB, Eurostat and the Treasury disagree on units and dates, revise history, publish weekend bars, lag by days and sometimes go silent.

This project draws a hard line: **Go computes, the model interprets.** Every number an agent sees is collected from a primary source, stored with the moment it became known, transformed by tested code, labelled with its source and units — and checked again after the agent has written its report.

## From raw source to briefing

```mermaid
flowchart LR
  S["25+ sources<br/>FRED · Treasury · ECB · Bundesbank · Eurostat<br/>BoE · BoC · MoF Japan · Banque de France · Finanzagentur<br/>SEC EDGAR · Fed/ECB texts · CFTC · Cboe<br/>Forex Factory · Nasdaq · Telegram · RSS"] --> I["ingest<br/>one client per source<br/>polling on release calendars"]
  I --> DB[("SQLite<br/>levels + when known<br/>single writer")]
  DB --> T["transform / derived<br/>YoY · 3mA · z · spreads<br/>fed path · history markers"]
  T --> M["one Go model per file"]
  M --> MD["Markdown for agents<br/>row IDs · sources · units"]
  M --> JS["JSON + schema<br/>dashboard · demo site"]
  MD --> L["lint-export<br/>criteria C1–C12"]
  L --> A["10 LLM agents"]
  A -->|published reports| V["verify-report<br/>figures vs rows"]
  V --> R["reports · forecast log<br/>previous_report"]
  MD --> D["delivery<br/>git · Telegram · webhook"]
```

- **Collect.** Each source has its own client (`internal/sources/*`) with pacing, retries and recorded test fixtures. The scheduler polls on the publishers' release calendars, so a release arrives minutes after it is out — and a release that does not arrive is noticed.
- **Store.** SQLite keeps levels only, each with the time it was first seen; revisions go to their own table. All writes go through one goroutine.
- **Transform.** `internal/transform` and `internal/derived` compute every rate of change, z-score, spread, curve and the market's fed-funds path from futures — once, with tests.
- **Export.** Weekly, and right after an FOMC or ECB decision, one Go model per file is rendered twice: Markdown for the agents and JSON for machines ([docs/schema](docs/schema)). Every file starts with a YAML header (week, period, sources ok/failed, stale series).
- **Check.** `lint-export` holds the files to explicit criteria; `verify-report` checks the agents' reports against the files they read.
- **Deliver.** git (the agents read from it and publish back to it), Telegram, a signed webhook, a read-only dashboard and a static demo site.

## Why the data can be trusted

- **Point-in-time, not just the latest value.** Every observation keeps the moment it was first seen; the initial history load is flagged, so it never counts as "this week's release"; revisions are stored and shown as `old → new`. Re-exporting an old week shows what was known then, and a surprise is measured against the first print, not a later revision.
- **Levels in, transforms in code.** Only levels are stored. Month-on-month, year-on-year, annualised 3- and 6-month rates, annualised quarter-on-quarter, z-scores (52 weeks for daily and weekly series, 5 years for monthly and quarterly), rolling 12-month fiscal sums, spreads and the rate path from fed-funds futures are computed here, with units normalised once — never taken pre-computed from a third-party API.
- **One reference source per number, and substitutions are labelled.** Facts come from the primary publisher. Release consensus comes from one feed (Forex Factory); Nasdaq is a labelled fallback, never blended in. When a primary source lags, a stand-in may fill the gap only with a flag in the row: the Treasury completes FRED yields, Nasdaq completes a UMich or ZEW month, the Bundesbank's Bund replaces a missing leg of a spread.
- **Cleaning is never silent.** Weekend bars and one-day spikes are dropped and logged; reposted and duplicate Telegram posts are merged; off-topic posts are filtered with a counter and kept in an archive file; texts are cut only at paragraph boundaries, with what was left out counted. An empty cell always says why — a footnote ("no observation for 2025-10, no base for YoY") or a legend under the table.
- **Freshness is judged against the calendar.** A series is `stale` only when its scheduled release has passed without new data (calendars of FRED, the ECB, Eurostat, the Treasury and the issuers' IR pages), not by a fixed age rule — a quarterly series is not stale in its second month, and a missed release is flagged on the day.
- **Stable, reproducible files.** File names, section order and columns are fixed, and one model renders both Markdown and JSON, so the agents, the dashboard and the site never disagree.
- **Licences checked per source.** The code is MIT; the data is not redistributed. The public demo site shows only series whose terms allow it, each provider credited ([docs/data-sources.md](docs/data-sources.md)).

## Quality gates

- **Criteria C1–C12 for every agent file** — sufficiency, ready-made transforms, context of a value, units and dates, what changed, fact separated from opinion, honesty about gaps, no cutting of meaning, density, stable structure, self-description, verifiability ([DATA_MAP.md](DATA_MAP.md)).
- **`macroctl lint-export`** checks the rendered files against those criteria without a model: section order against [`examples/`](examples), unexplained dashes, cut texts, weekend dates of daily series, a week repeated without an "unchanged" mark, file size.
- **Row IDs and `macroctl verify-report` against hallucinations.** Every metric row starts with its series ID — `| [CPILFESL] Core CPI | 2026-10 | …`. The agents cite the ID next to each figure they state; when a report is published, the daemon checks every cited figure against that row (with the rounding the agent used), flags IDs that do not exist, writes a scorecard and sends a one-line summary to Telegram. On real reports the parser yields no false "not found" across about 700 figures.
- **How unusual a value is — computed, not guessed.** The flags of each row carry history markers computed over the full history and compared as displayed: highest since a given month, lowest in the whole history, the n-th monthly rise in a row (by year-on-year change for trending series such as price indexes and amounts).
- **Tests never touch the network.** Recorded responses in `testdata/`, golden files for every report, JSON Schemas generated from the Go structs, the race detector in CI, and [`scripts/check-public.sh`](scripts/check-public.sh) to keep secrets and personal data out of the open code.

## The agent layer

Ten Claude agents — four analysts (Monetary, Fiscal & Liquidity, Micro, News) and a master per region (US, Europe) — each read one folder of the export. Their instructions live in [`prompts/`](prompts), are versioned and copied next to the data as `instructions.md`; every report states the prompt version it used. Approved reports are published back to git, where the daemon imports and verifies them, hands each agent its own last report as `previous_report.md`, and scores the masters' forecasts (up / down / range with an invalidation level → hit, miss or invalidated). A weekday morning brief summarises the previous session and the day ahead for a scheduled task.

## Key design decisions

| Decision | Why |
|---|---|
| SQLite with a single writer goroutine | One file and no server on a free ARM VM; one writer means no lock contention and ordered writes |
| Store levels, compute every transform in Go | One tested definition of each rate of change; units normalised once |
| Poll on release calendars | Data minutes after publication; "stale" means a release was actually missed |
| Point-in-time storage with revisions | Old weeks are reproducible; surprises are measured against the first print |
| One consensus source, labelled fallback | A surprise against a blend of sources means nothing |
| Company figures from XBRL only, no HTML scraping | Numbers come with tags and periods; press-release prose is quoted, not parsed |
| Telegram posts tagged by Gemini, keywords as fallback | Classification degrades gracefully when the quota runs out |
| Regions, agents and tables are configuration | A new region or agent is YAML, not code |
| One model, two renderers (Markdown and JSON) | Agents, dashboard and site read the same numbers |
| Row IDs are series IDs, not positions | A citation means the same thing every week |
| Code open, data not redistributed; demo with open data only | Providers' terms respected |

## What's next: signal-lab

A separate Python project will read `macro.db` read-only and do the quantitative part this repository deliberately leaves out: surprises against the consensus and against each series' trend (in line — priced in; against the trend — the narrative breaks; beyond it — the narrative gains strength), market positioning and calibrated probabilities, handed back weekly to the master agents as `model_forecasts.json`. This collector's job is to make that history clean: point-in-time values, first prints, timestamped consensus snapshots and the market's reaction to each release.

## Quick start (Docker, ~15 minutes)

You need Docker with Compose and a free [FRED API key](https://fred.stlouisfed.org/docs/api/api_key.html). Nothing else is required for the first run.

```bash
git clone https://github.com/skwizi4/macrod.git
cd macrod
cp presets/us-equities.yaml config.yaml
cp .env.example .env
mkdir -p data secrets   # on Linux also: sudo chown 10001:10001 data
```

1. In `.env` set `FRED_API_KEY=<your key>` and a dashboard password `MACRO_DASHBOARD_PASSWORD=<anything>`.
2. In `config.yaml` set `edgar.user_agent` to `"macro-collector <your e-mail>"` — the SEC rejects requests without a contact.
3. Start the daemon and check the setup:

   ```bash
   docker compose up -d
   docker compose exec macrod macroctl --config /app/config.yaml doctor
   ```

   Every line should be ✅ (config, keys, one request per source, database write, disk space).
4. Load history and build the first export (about two minutes; a shorter `--since` is faster):

   ```bash
   docker compose exec macrod macroctl --config /app/config.yaml backfill --source fred --since 2015-01-01
   docker compose exec macrod macroctl --config /app/config.yaml export --region all
   ```
5. Start the dashboard and open http://127.0.0.1:8080 (user `macro`, your password):

   ```bash
   docker compose --profile dashboard up -d
   ```
6. Optional: fill every other source now instead of waiting for the daemon's schedule (Treasury, Yahoo, CFTC, Fed texts, EDGAR — about 10–12 minutes), then export again:

   ```bash
   docker compose exec macrod macroctl --config /app/config.yaml fetch --source all
   docker compose exec macrod macroctl --config /app/config.yaml export --region all
   ```

From now on the daemon polls each source on its own schedule and writes the weekly export on Sunday 16:00 (config `timezone`) into `data/exchange/`. The time of `export.weekly_cron` is also the end of the export week, so move them together by editing the cron only.

**Without Docker:** Go (version in `go.mod`), then `make build`, `./bin/macroctl --config config.yaml doctor`, `make backfill`, `./bin/macroctl --config config.yaml export --region all` and `make serve` (http://127.0.0.1:8080, no password on loopback). Release archives for macOS, Linux and Windows are on the [Releases](https://github.com/skwizi4/macrod/releases) page; the image is `ghcr.io/skwizi4/macrod`.

## Presets

| Preset | Region(s) | What you get |
|---|---|---|
| `us-equities` (= `config.example.yaml`) | USA | Monetary, Fiscal & Liquidity, Micro (8 large caps from EDGAR), News, Master (markets, calendar, key metrics, sentiment) |
| `eu-equities` | Europe | Monetary & Macro (ECB, Eurostat), Fiscal & Bonds (Bund curve, auctions, spreads), Micro (8 issuers), News, Master |
| `rates-only` | USA | FRED rates and the release calendar only — the smallest setup |

`macroctl init --preset <name>` writes the preset to `config.yaml` (`--force` to overwrite). Both regions fit in one config: add the `eu` region and the European sections from `presets/eu-equities.yaml`.

Optional features are off in the presets and need their own keys: Telegram channels + Gemini classification (`GEMINI_API_KEY`), git delivery (`GIT_SSH_KEY_PATH`), Telegram bot notifications (`TG_BOT_TOKEN`, `TG_CHAT_ID`), webhook (`WEBHOOK_URL`), the public demo site (`SITE_SSH_KEY_PATH`). `macroctl doctor` lists what an enabled feature is missing.

## Output

```
data/exchange/
  usa/monetary/current_week.md       usa/master/markets_usa.md
  usa/fiscal_liquidity/…             usa/master/calendar_usa.md
  usa/micro/…                        usa/news/current_week.md
  eu/…                               json/…   (same files as JSON)
  archive/<iso_week>/…
```

Each file starts with a YAML header (region, agent, ISO week, period, sources ok/failed, stale series) followed by tables with fixed units and short methodology notes. What every metric means and why an agent needs it: [DATA_MAP.md](DATA_MAP.md) ([Russian](DATA_MAP.ru.md)). Examples of the format: [examples/](examples).

### Morning brief (optional)

With a `daily:` section in `config.yaml` the daemon also writes `exchange/daily/morning.md` on weekdays (`daily.cron`, default 08:00 in the config timezone): the previous trading day's closes of the configured indices and stocks with day / 5-day / 4-week changes, government curves by tenor (1/2/5/10/30Y) with the 10Y−2Y spread, yesterday's events with the market reaction (first 30 minutes and to the close), today's calendar with the previous value, the week's important events, new Fed/ECB texts and the posts of the last hours by tag. It is built for a scheduled Claude task that reads only this file. Delivery is git only. Section 0 («Неделя на сегодня») points to the latest report each master published to `masters/<region>/<iso_week>.md` (with its forecast and the distance of the last close to the invalidation level), the moves since the close before Monday and the reactions to the week's events. Run it by hand with `macroctl export --daily [--dry-run --out FILE]`. Optional sources for the curves: `ust_curve` (U.S. Treasury par yield curve, nominal `BC_*` and real `TC_*` keys; a FRED series with `fill_from: ust_curve/…` is completed by its later days in the weekly export, flagged `Treasury`) and `boe` (Bank of England gilt spot curve; personal, non-commercial use only — it can never be listed in `dashboard.demo_allow`).

### Agents' reports in git (optional)

The agents can publish their approved weekly reports to the exchange repository themselves, through a GitHub connector in claude.ai (GitHub's remote MCP server with a fine-grained token limited to that repository). Each prompt allows `create_or_update_file` of its own file only after the user approves the report in the chat: the analysts write `reports/<region>/<iso_week>/<agent>.md`, the masters read those four files and write `masters/<region>/<iso_week>.md`. `{{exchange_repo}}` in `prompts/` becomes `git.repo` in `instructions.md`. The daemon takes the remote's commits before each push (`fetch` + `rebase --autostash`) and copies new reports to `reports/<region>/<week>/<agent>.md` hourly, importing the masters' forecasts and verifying every report (`<agent>.verify.md` next to it, a summary line in Telegram).

## CLI

```
macroctl init --preset us-equities   write a preset to config.yaml
macroctl doctor                       check config, keys, sources, database, disk
macroctl backfill --source fred       load history (also treasury, yahoo, cftc, ecb, eurostat, …)
macroctl fetch --source all           incremental update of every enabled source
macroctl status                       freshness of sources and series
macroctl calendar --days 14           upcoming releases
macroctl consensus fetch|unmatched    consensus forecasts of releases (Forex Factory feed, Nasdaq fallback)
macroctl export --region all          weekly export now (--week 2026-W45, --dry-run)
macroctl lint-export [--week …]       check the exported files against the C1–C12 criteria, no model involved
macroctl verify-report --region usa --agent monetary   check an agent's report: every cited figure against its row
macroctl serve                        dashboard on 127.0.0.1:8080
macroctl site --out site --demo       static demo site (open data only)
macroctl forecast import|score        log of the agents' forecasts and their scorecard
macroctl input <series> <value> --period YYYY-MM   a value typed by hand (e.g. Ifo)
```

`macroctl` without arguments prints every command. The full reference (in Russian) is in [README.ru.md](README.ru.md).

## FAQ

**Which keys do I really need?** Only `FRED_API_KEY` and an e-mail in `edgar.user_agent`. Treasury, ECB, Bundesbank, Eurostat, CFTC and EDGAR need no key. Everything else is optional; see [docs/data-sources.md](docs/data-sources.md) for keys, limits and terms of every source.

**Why is there no data in the repository?** Many providers do not allow redistribution (Yahoo, ICE, S&P, UMich, Cboe, Telegram content). Everyone downloads under their own key and terms. The demo site shows only data whose licence allows it (public-domain FRED series, Treasury, EDGAR facts, ECB, the Bundesbank's own series, Eurostat).

**Yahoo and Telegram?** Both are optional and unofficial for this use: Yahoo has no documented API and its terms prohibit automated collection and redistribution; Telegram channels are read through the public web preview and their posts belong to the authors. Enable them only for personal use — details in [docs/data-sources.md](docs/data-sources.md).

**Does it work on Windows?** The binaries build for Windows (release archives); Docker Desktop is the tested path. On macOS with Docker, don't open `data/macro.db` from the host while the container runs.

**How do I run it on a server?** The same `docker compose up -d` on any Linux host (tested on an Oracle Cloud Always Free ARM VM). Keep the dashboard on 127.0.0.1 and reach it through an SSH tunnel: `ssh -L 8080:127.0.0.1:8080 user@server`. Step-by-step notes are in [README.ru.md](README.ru.md#деплой-на-сервер-oracle-cloud-always-free-arm-ubuntu).

**Can I add a region, agent or series?** Yes, in `config.yaml` without touching Go code: `regions:` defines folders, agents and the tables of each file; templates can be overridden with `templates_dir`. A new source is code — see [CONTRIBUTING.md](CONTRIBUTING.md).

## Contributing and license

See [CONTRIBUTING.md](CONTRIBUTING.md). Tests never touch the network (`make check`). Licensed under the [MIT License](LICENSE). Data belongs to its providers.
