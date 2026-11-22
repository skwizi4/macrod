# macro-collector

[![CI](https://img.shields.io/github/actions/workflow/status/skwizi4/macrod/ci.yml?branch=master&label=CI)](https://github.com/skwizi4/macrod/actions/workflows/ci.yml)
[![Go](https://img.shields.io/github/go-mod/go-version/skwizi4/macrod)](go.mod)
[![License: MIT](https://img.shields.io/badge/license-MIT-blue.svg)](LICENSE)
[![Release](https://img.shields.io/github/v/release/skwizi4/macrod)](https://github.com/skwizi4/macrod/releases/latest)

**English** · [Русский](README.ru.md)

A self-hosted Go daemon that collects macro and market data for the US and Europe (FRED, US Treasury, ECB, Bundesbank, Eurostat, SEC EDGAR, Fed and ECB texts, and more), stores it in SQLite, computes the derived metrics and once a week exports compact Markdown briefings for LLM agents (Claude Projects or any other). A read-only dashboard shows the same data as charts.

**Live demo (open data only):** https://skwizi4.github.io/macro-site/

![Dashboard — USA](docs/img/dashboard-usa.png)
![Dashboard — Europe](docs/img/dashboard-eu.png)

- One static binary pair, no cgo: `macrod` (daemon) and `macroctl` (CLI, dashboard, exports).
- Runs on a laptop or a small ARM VM with `docker compose up -d`.
- Regions, agents and their files are configuration, not code: presets for US equities, European equities and rates only.
- The dashboard is in English with a Russian switch (`RU` in the top bar; the choice is kept in the browser). Page, chart and series names come from the config: `title` / `label`, with optional English `title_en` / `label_en` (the presets have both). The exported briefings are in Russian; the agent prompts in `prompts/` are in English and ask the agent to write its report in Russian. Templates and prompts are plain files you can translate.
- **The code is open (MIT), the data is not.** You connect your own keys; nothing downloaded is redistributed. See [docs/data-sources.md](docs/data-sources.md).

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

## How it works

```mermaid
flowchart LR
  S[Sources<br/>FRED · Treasury · ECB · Bundesbank · Eurostat<br/>EDGAR · Fed/ECB texts · Yahoo · CFTC · …] --> DB[(SQLite<br/>levels only)]
  DB --> T[transform / derived<br/>YoY, z-scores, spreads,<br/>curves, fed path]
  T --> M[ReportModel<br/>Go structs]
  M --> MD[Markdown<br/>exchange/&lt;region&gt;/&lt;agent&gt;/]
  M --> JS[JSON<br/>exchange/json/]
  MD --> A[LLM agents<br/>Claude Projects]
  JS --> D[Dashboard<br/>macroctl serve / site]
  MD --> DL[Delivery<br/>git · webhook · Telegram]
```

- **Collect.** Each source has its own client (`internal/sources/*`) with retries and pacing; the scheduler polls on release calendars (FRED, ECB, Eurostat, Treasury), so data arrives minutes after publication. All writes go through a single SQLite writer goroutine.
- **Transform.** Only levels are stored; every transformation (YoY, annualised rates, z-scores, spreads, curve shape, fed funds path from futures) is computed in `internal/transform` and `internal/derived`.
- **Export.** Once a week, and right after an FOMC or ECB decision, one Go `ReportModel` per file is rendered twice: Markdown for the agents and JSON for machines and the dashboard ([docs/schema](docs/schema)). Agent instructions live in [`prompts/`](prompts) and are copied next to the files as `instructions.md`.
- **Deliver.** The export folder is the result; optionally the daemon commits it to your private git repository, posts a signed webhook and sends a Telegram message (optionally with the files as one zip per region to `notify.file_recipients`).
- **Look.** `macroctl serve` is a read-only dashboard (vanilla JS + ECharts, embedded in the binary); `macroctl site --demo` builds a static site with open data only.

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

With a `daily:` section in `config.yaml` the daemon also writes `exchange/daily/morning.md` on weekdays (`daily.cron`, default 08:00 in the config timezone): the previous trading day's closes of the configured indices and stocks with day / 5-day / 4-week changes, government curves by tenor (1/2/5/10/30Y) with the 10Y−2Y spread, yesterday's events with the market reaction (first 30 minutes and to the close), today's calendar with the previous value, the week's important events, new Fed/ECB texts and the posts of the last hours by tag. It is built for a scheduled Claude task that reads only this file. Delivery is git only. Run it by hand with `macroctl export --daily [--dry-run --out FILE]`. Optional sources for the curves: `ust_curve` (U.S. Treasury par yield curve) and `boe` (Bank of England gilt spot curve; personal, non-commercial use only — it can never be listed in `dashboard.demo_allow`).

## CLI

```
macroctl init --preset us-equities   write a preset to config.yaml
macroctl doctor                       check config, keys, sources, database, disk
macroctl backfill --source fred       load history (also treasury, yahoo, cftc, ecb, eurostat, …)
macroctl fetch --source all           incremental update of every enabled source
macroctl status                       freshness of sources and series
macroctl calendar --days 14           upcoming releases
macroctl export --region all          weekly export now (--week 2026-W45, --dry-run)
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
