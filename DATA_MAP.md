# Data map by agent — macro-collector (v2)

**English** · [Русский](DATA_MAP.ru.md)

**Legend**
- ★ — core (collected from day one); no star — extension
- ⚠ — the source has to be found or confirmed
- **We store levels** (raw values). Go computes every transform:
  - `YoY` — vs a year ago, % · `MoM` — vs the previous month
  - `3mA` / `6mA` — 3- and 6-month change, annualised (current momentum; YoY lags)
  - `QoQa` — quarter on quarter, annualised
  - `Δ1w` / `Δ4w` — change over 1 and 4 weeks (rates in bp)
  - `z` — z-score (daily/weekly series — 52-week window, monthly/quarterly — 5 years)
- **Export JSON** (`exchange/json/`, schemas in `docs/schema/`): the same metrics unrounded, in normalised units (spec §17.4), with a `unit` field on every value
- **History: from 2000-01-01**

Strike out what you do not need (~~like this~~) or delete the rows.

Section names, flags and headings in quotes «…» are given in Russian exactly as they appear in the exported files.

---

## Overall layout

```
USA Monetary            ─┐
USA Fiscal & Liquidity  ─┤
USA Micro               ─┼──► USA MASTER ◄── markets_usa.md, calendar_usa.md, key_metrics_usa.md (Go)
USA News                ─┘         │
                                   │ USA Master report — an extra input
                                   ▼
EU Monetary & Macro     ─┐
EU Fiscal & Bonds       ─┤
EU Micro (DAX)          ─┼──► EU MASTER ◄── markets_eu.md, calendar_eu.md, key_metrics_eu.md (Go)
EU News                 ─┘
```

**Principles**
- Official texts (FOMC, ECB, Treasury) go to Monetary/Fiscal: they are primary sources.
- News gets only Telegram, Substack and headlines: narrative and consensus.
- Markets, positioning and the calendar are not analysed by a separate agent — Go puts them straight into the master's folder.
- Europe runs after the US and receives the USA Master report.

**Weekly run order**
1. USA Monetary → USA Fiscal & Liquidity → USA Micro → USA News (any order)
2. USA Master
3. EU agents (any order)
4. EU Master (+ the USA Master report)

**Rollout plan:** the US first (5 projects). Europe later; at the start EU Micro and EU News can be merged into one agent.

---

# 🇺🇸 USA

## U1 — USA Monetary

**Key questions**
1. Is the economy speeding up or slowing down?
2. Is inflation heading to 2% or getting stuck? Where exactly (goods, housing, services)?
3. Is the labour market overheated, balanced or breaking?
4. What will the Fed do next, does the market agree, has the tone changed?

### Growth
| # | Metric | ID | Source | Freq. | Go computes |
|---|---|---|---|---|---|
| 1 | ★ Real GDP | `GDPC1` | FRED | q. | QoQa, YoY |
| 2 | ★ GDPNow | `GDPNOW` | FRED | ~6/mo | level, Δ |
| 3 | Nominal GDP | `GDP` | FRED | q. | QoQa, YoY |
| 4 | GDP Deflator | `GDPDEF` | FRED | q. | QoQa, YoY |
| 5 | ★ Personal consumption expenditures | `PCE` | FRED | mo. | MoM, YoY, 3mA |
| 6 | Net Exports | `NETEXP` | FRED | q. | level, Δ |
| 7 | Personal Saving Rate | `PSAVERT` | FRED | mo. | level, Δ |

### PMI and sentiment
| # | Metric | ID | Source | Freq. | Go computes |
|---|---|---|---|---|---|
| 8 | ★ PMI Manufacturing | — | ⚠ news/TG or S&P Global flash | mo. | level, Δ |
| 9 | ★ PMI Services | — | ⚠ same | mo. | level, Δ |
| 10 | ★ UMich Sentiment | `UMCSENT` | FRED | mo. | level, Δ, z |
| 11 | UMich 1Y inflation expectations | `MICH` | FRED | mo. | level, Δ |
| 12 | ~~Consumer Confidence (OECD)~~ | ~~`CSCICP03USM665S`~~ | — | — | removed: the series is frozen at 2024-01 |
| 13 | Conference Board Consumer Confidence | — | ⚠ news/TG | mo. | level, Δ |

### Labour market
| # | Metric | ID | Source | Freq. | Go computes |
|---|---|---|---|---|---|
| 14 | ★ Unemployment Rate | `UNRATE` | FRED | mo. | level, Δ |
| 15 | ★ Job Openings | `JTSJOL` | FRED | mo. | level, YoY |
| 16 | Job Openings Rate | `JTSJOR` | FRED | mo. | level |
| 17 | Unemployed (for U/V) | `UNEMPLOY` | FRED | mo. | — |
| 18 | ★ U/V = UNEMPLOY / JTSJOL | derived | Go | mo. | level, Δ |
| 19 | ★ Average Hourly Earnings | `CES0500000003` | FRED | mo. | YoY, 3mA |
| 20 | ★ Employment Cost Index | `ECIALLCIV` | FRED | q. | YoY, QoQa |
| 21 | Hires | `JTSHIL` | FRED | mo. | level, YoY |
| 22 | ★ Quits Rate | `JTSQUR` | FRED | mo. | level, Δ |
| 23 | Unit Labor Costs | `ULCNFB` | FRED | q. | YoY |
| 24 | Labour Productivity | `OPHNFB` | FRED | q. | YoY |
| 25 | ★ Nonfarm Payrolls | `PAYEMS` | FRED | mo. | change (thousands), 3m average |
| 26 | ★ Initial Claims | `ICSA` | FRED | wk. | level, 4w average, z |
| 27 | ★ Continued Claims | `CCSA` | FRED | wk. | level, 4w average, z |

### Inflation
| # | Metric | ID | Source | Freq. | Go computes |
|---|---|---|---|---|---|
| 28 | ★ CPI Headline | `CPIAUCSL` | FRED | mo. | YoY, MoM, 3mA, 6mA |
| 29 | ★ Core CPI | `CPILFESL` | FRED | mo. | YoY, MoM, 3mA, 6mA |
| 30 | ★ Shelter CPI | `CUSR0000SAH1` | FRED | mo. | YoY, 3mA |
| 30a | Supercore CPI (services less rent of shelter) — wage-driven services inflation | `CUSR0000SASL2RS` | FRED | mo. | YoY, MoM, 3mA, 6mA |
| 30b | Core goods CPI (goods less food and energy) — goods inflation, Monetary question 2 | `CUSR0000SACL1E` | FRED | mo. | YoY, MoM, 3mA, 6mA |
| 31 | Sticky CPI | `STICKCPIM159SFRBATL` | FRED | mo. | level |
| 32 | ★ PPI Final Demand | `PPIFIS` | FRED | mo. | YoY, MoM |
| 33 | Core PPI (less food and energy) | `PPIFES` | FRED | mo. | YoY, MoM |
| 34 | Core PPI (+ less trade services) | `WPSFD49116` | FRED | mo. | YoY, MoM |
| 35 | PCE Price Index | `PCEPI` | FRED | mo. | YoY, 3mA |
| 36 | ★ Core PCE | `PCEPILFE` | FRED | mo. | YoY, MoM, 3mA, 6mA |

### Inflation expectations
| # | Metric | ID | Source | Freq. | Go computes |
|---|---|---|---|---|---|
| 37 | ★ 5Y Breakeven | `T5YIE` | FRED | daily | Δ1w, Δ4w |
| 38 | ★ 5Y5Y Forward | `T5YIFR` | FRED | daily | Δ1w, Δ4w |
| 39 | 10Y Breakeven | `T10YIE` | FRED | daily | Δ1w, Δ4w |

### The Fed and market expectations
| # | Metric | ID | Source | Freq. | Go computes |
|---|---|---|---|---|---|
| 40 | ★ Fed Funds (effective) | `DFF` | FRED | daily | level |
| 41 | ★ 2Y UST | `DGS2` | FRED | daily | Δ1w, Δ4w |
| 42 | ★ Rate path from futures (replaces FedWatch) | `ZQ=F` + following contracts | Yahoo | daily | implied rate by month, number of cuts/hikes |
| 43 | M2 | `M2SL` | FRED | mo. | YoY, 3mA |

### Energy (as an inflation driver)
| # | Metric | ID | Source | Freq. | Go computes |
|---|---|---|---|---|---|
| 44 | ★ WTI | `CL=F` (fallback `DCOILWTICO`) | Yahoo / FRED | daily | Δ1w, Δ4w, YoY |
| 45 | Henry Hub | `NG=F` | Yahoo | daily | Δ1w, Δ4w |

### Official texts
- ★ FOMC statement + **diff against the previous one**
- ★ Minutes, SEP / dot plot
- ★ Speeches by Warsh and voting members
- Beige Book

---

## U2 — USA Fiscal & Liquidity

**Key questions**
1. Is there more or less liquidity? Why (Fed, TGA, RRP)?
2. How much does the Treasury need to borrow, and with what (bills or coupons)?
3. Is the market absorbing the debt supply? Is the term premium rising?
4. Is there stress in funding markets?

### Liquidity
| # | Metric | ID | Source | Freq. | Go computes |
|---|---|---|---|---|---|
| 46 | ★ Fed Balance Sheet | `WALCL` | FRED | wk. | Δ1w, Δ4w |
| 47 | ★ TGA (Wednesday) | `WDTGAL` | FRED | wk. | Δ1w, Δ4w |
| 48 | ★ TGA daily | DTS operating cash balance | Treasury Fiscal Data | daily | Δ, trend |
| 49 | ★ ON RRP | `RRPONTSYD` | FRED | daily | Δ1w, Δ4w |
| 50 | ★ Bank Reserves | `WRESBAL` | FRED | wk. | Δ1w, Δ4w |
| 51 | ★ **Net Liquidity** = WALCL − TGA − RRP | derived | Go | wk. | level, Δ1w, Δ4w, z |
| 52 | ★ SOFR | `SOFR` | FRED | daily | level |
| 53 | ★ IORB | `IORB` | FRED | daily | level |
| 54 | ★ SOFR − IORB | derived | Go | daily | bp, flag > 0 |
| 55 | Standing Repo Facility | `RPONTSYD` | FRED | daily | level, flag > 0 |

### Budget and debt
| # | Metric | ID | Source | Freq. | Go computes |
|---|---|---|---|---|---|
| 56 | ★ Federal Deficit/Surplus | `MTSDS133FMS` | FRED / Treasury MTS | mo. | level, rolling 12m sum and its YoY (MTS receipts/outlays — the same) |
| 57 | Debt-to-GDP | `GFDEGDQ188S` | FRED | q. | level, Δ |
| 58 | Interest Payments | `A091RC1Q027SBEA` | FRED | q. | YoY; level — annual rate (SAAR) |
| 59 | Government Spending | `GCE` | FRED | q. | YoY (fiscal impulse); level — annual rate (SAAR) |

### Auctions and debt supply
| # | Metric | Source | Freq. | Go computes |
|---|---|---|---|---|
| 60 | ★ Auctions: size, high yield, **tail**, bid-to-cover, indirect/direct/dealer shares | Treasury Fiscal Data / TreasuryDirect | per event | tail (bp), deviation from the average of the last 6 auctions of the same tenor |
| 61 | ★ Quarterly Refunding: sizes, bills vs coupons share; **net issuance** (issues − redemptions of marketable bills and coupons, DTS Public Debt Transactions, cash basis) | Treasury | daily → week, quarter | for the week, quarter to date, previous quarter |
| 62 | Treasury buybacks | Treasury | per event | size |

### Yield curve
| # | Metric | ID | Source | Freq. | Go computes |
|---|---|---|---|---|---|
| 63 | 3M T-bill | `DGS3MO` | FRED | daily | Δ1w |
| 64 | ★ 10Y UST | `DGS10` | FRED | daily | Δ1w, Δ4w, z |
| 65 | ★ 30Y UST | `DGS30` | FRED | daily | Δ1w, Δ4w |
| 66 | ★ 2s10s | Go (`DGS10 − DGS2`) | — | daily | level, Δ |
| 67 | 3m10y | Go (`DGS10 − DGS3MO`) | — | daily | level, Δ |
| 68 | ★ Real Yield 10Y | `DFII10` | FRED | daily | Δ1w, Δ4w |
| 69 | ★ Term Premium 10Y | `THREEFYTP10` | FRED | daily | Δ1w, Δ4w |
| 70 | Term Premium ACM (cross-check) | — | NY Fed | daily | Δ |

### Official texts
- ★ Quarterly Refunding statement, borrowing estimates
- Debt ceiling, budget, CBO (news headlines tagged `usa_fiscal`)

---

## U3 — USA Micro

**Key questions**
1. Do companies confirm the macro picture (demand, prices, hiring)?
2. Are earnings and guidance better or worse than expected?
3. Is the AI capex cycle continuing?
4. How does the market react to the reports?

**Companies:** NVDA, MSFT, AAPL, AMZN, META, GOOGL, AVGO, TSLA

| # | Metric | Source | Go computes |
|---|---|---|---|
| 71 | ★ Revenue and EPS | SEC EDGAR 8-K | YoY |
| 72 | ★ Consensus and surprise | ⚠ news/TG (consensus is paid) | surprise % |
| 73 | ★ **Guidance** | 8-K / press release | change vs previous guidance |
| 74 | ★ **Capex** (MSFT, GOOGL, AMZN, META) | 10-Q | QoQ, YoY, sum of the 4 |
| 75 | ★ Macro comments: demand, prices, tariffs, China, hiring | press releases, news | — (text) |
| 76 | Report dates | Yahoo | → calendar_usa |
| 77 | Stock reaction to the report | Yahoo | % on the report day |
| 73a | Guidance from the call (MSFT, GOOGL) | official transcript on the IR site (HTML) | — (text of the outlook paragraphs) |

**Season aggregates:** share of beats, total hyperscaler capex.

**Financials (phase 5b, spec §18)** — for all 8 companies, latest quarter from the 10-Q/10-K, from XBRL company facts only. Tags per company — `config.yaml` → `edgar.concepts`.

| # | Metric | What it means | Why the agent needs it |
|---|---|---|---|
| 78 | Gross margin | (revenue − cost of revenue) / revenue. META, GOOGL — computed (no line of their own), AMZN — none | pricing power and the cost of AI infrastructure in cost of revenue |
| 79 | Operating income and margin | income from core operations (≈ EBIT), quarter, YoY, margin and its change in pp | is profit growing faster than revenue (operating leverage) |
| 80 | EBITDA (computed) | operating income + depreciation and amortisation from the cash-flow statement; not GAAP | compare profit before depreciation, which grows because of capex |
| 81 | Net income | bottom line after taxes and one-offs | see one-off effects (taxes, investment revaluation) absent from operating income |
| 82 | Operating cash flow | cash from operations for the quarter (derived from year-to-date figures) | earnings quality: is profit backed by cash |
| 83 | FCF and FCF margin (quarter, TTM) | operating cash flow − capex; simplified, the same for everyone | is there enough cash for capex: negative FCF = building on debt/cash reserves |
| 84 | Buybacks, dividends, TTM shareholder return, share of FCF | buybacks + dividends over 4 quarters, share of FCF (`—` when FCF ≤ 0) | are shareholder returns being cut for capex |
| 85 | Net debt | debt (excl. leases) − cash − short-term investments; "−" = net cash | financial cushion and debt growth for AI capex |
| 86 | Share count change YoY | diluted average shares vs a year ago; FQ4 — `—` | real effect of buybacks vs stock issued to employees |

**Micro accuracy (phase 5c, spec §19).**

| # | Metric | What it means | Why the agent needs it |
|---|---|---|---|
| 87 | Other income/expense (a year ago) | pre-tax income − operating income: investment revaluation, interest, FX | explains why net income diverged from operating income |
| 88 | Tax (a year ago) | income tax expense for the quarter | one-off tax charges (META Q3 2025) |
| 89 | ⚠ one-offs | YoY of net and operating income (EPS) diverge by > 30 pp | do not read "profit grew 3.6×" literally |
| 90 | Contract backlog (RPO) and YoY | signed but not yet recognised revenue (not in XBRL for AAPL, AMZN, META) | leading indicator of cloud demand |
| 91 | Capex year to date | sum of the calendar year's quarters ("through Qn" for those yet to report) | compare with annual guidance (minding the different definitions) |
| 92 | Market cap Δ on the report | ≈ price reaction × diluted shares × close of the report day; «ждём close» (waiting for the close) until there is a reaction | which report moved the index most |
| 93 | Macro signals | sentences from 8-Ks and calls by topic: demand, capacity, memory, prices, tariffs, China, hiring, FX | do companies confirm the macro picture (agent question 1) |

**Segments (phase 5d, spec §20)** — from the XBRL file of the 10-Q/10-K (figures of the same filing with a segment axis; HTML is not read).

| # | Metric | What it means | Why the agent needs it |
|---|---|---|---|
| 94 | Segment revenue and YoY | AWS, Google Cloud, NVDA Compute & Networking, Meta Family of Apps / Reality Labs, AAPL regions (Greater China), etc. | where exactly the growth is: cloud and data centres vs the rest of the business; China for Apple |
| 95 | Segment operating income and margin | for TSLA — gross margin («вал.»): segment operating income is not disclosed | profitability of the growth drivers; Reality Labs losses |
| 96 | AMZN RPO | company-wide backlog (mostly AWS) from the XBRL file — SEC company facts do not carry it | cloud demand trend comparable with MSFT/GOOGL |
| 97 | Unallocated (6.4) | company operating income − sum of segments | corporate costs outside segments (R&D at AAPL, Alphabet-level at GOOGL) |
| 98 | Implied Q4 capex (GOOGL) | annual guidance (config.yaml or a confirmed candidate from a call/8-K, phase 14b) − capex year to date | will capex accelerate in Q4 — the key question of the AI trade; only where the definitions match |

---

## U4 — USA News

**Key questions**
1. What is the main narrative of the week? What is everyone talking about?
2. Where is the consensus, and where do authors disagree?
3. What does the market fear and hope for?
4. Which views changed since last week?

**Inputs (Go)**
| # | What | Source | Processing |
|---|---|---|---|
| 78 | ★ Telegram channel posts | [[FILL: channel list]] | dedup, junk filter, topic tag |
| 79 | ★ Substack / author blogs | [[FILL: list]] | same |
| 80 | News headlines | [[FILL: RSS feeds]] | same |

The file is grouped by topic (monetary / fiscal / micro / other), and within a topic by author and date. For each post: author, date, type (news / opinion), link.

**Rule:** News does not analyse data; it describes the landscape of opinions. Comparing opinions with facts is USA Master's job.

---

## USA MASTER

**Receives**
1. Reports U1–U4
2. `markets_usa.md` (Go)
3. `calendar_usa.md` (Go)
4. `key_metrics_usa.md` (Go)
5. Its own previous report + the forecast log (phase 13)

**Key questions**
1. Where do the agents **contradict** each other? Especially: data (U1–U3) vs narrative (U4).
2. What of the macro is already priced into the NASDAQ, and what is not?
3. Base and alternative scenario for the week, invalidation levels.
4. Which events of the week could break the scenario?

### markets_usa.md
| # | Metric | ID | Source | Freq. | Go computes |
|---|---|---|---|---|---|
| 81 | ★ NASDAQ 100 | `^NDX` / `NQ=F` | Yahoo | daily | Δ1w, Δ4w, distance to the 50/200 MA |
| 82 | S&P 500 | `^GSPC` | Yahoo | daily | Δ1w, Δ4w |
| 83 | ★ VIX | `^VIX` | Yahoo | daily | level, Δ1w, z |
| 84 | ★ **MOVE** | `^MOVE` | Yahoo | daily | level, Δ1w, z |
| 85 | ★ HY spread | `BAMLH0A0HYM2` | FRED | daily | Δ1w, Δ4w, z |
| 86 | IG spread | `BAMLC0A0CM` | FRED | daily | Δ1w, Δ4w |
| 87 | ★ Dollar index | `DX-Y.NYB` (fallback `DTWEXBGS`) | Yahoo / FRED | daily | Δ1w, Δ4w |
| 88 | Gold | `GC=F` | Yahoo | daily | Δ1w, Δ4w |
| 89 | Copper | `HG=F` | Yahoo | daily | Δ1w, Δ4w |
| 90 | Bitcoin | `BTC-USD` | Yahoo | daily | Δ1w, Δ4w |
| 91 | CFTC COT: Nasdaq-100 E-mini, 10Y Note | cftc.gov | wk. | speculators' net position, z |

### calendar_usa.md
- ★ FOMC, Fed speakers
- ★ CPI, PCE, NFP, claims, GDP, PMI, UMich, JOLTS
- ★ Auctions (especially 10Y, 20Y, 30Y), Quarterly Refunding
- ★ Earnings of the U3 companies
- Expirations (3rd Friday)

### key_metrics_usa.md (15 rows)
Net Liquidity · Fed Funds · rate path (number of cuts) · 2Y · 10Y · Real 10Y · Term Premium · Core PCE 3mA · Core CPI 3mA · Unemployment · Initial Claims · HY spread · VIX · MOVE · NASDAQ 100

---

# 🇪🇺 EUROPE

## E1 — EU Monetary & Macro

**Key questions**
1. What is the ECB doing and how does it differ from the Fed?
2. Is euro-area inflation under control?
3. Is the German economy recovering or sagging?
4. External factors: gas, the euro, China.

### ECB
| # | Metric | ID | Source | Freq. | Go computes |
|---|---|---|---|---|---|
| 92 | ★ Deposit Facility Rate | ⚠ key | ECB Data Portal | per event | level |
| 93 | €STR | ⚠ key | ECB Data Portal | daily | level |
| 94 | ECB balance sheet | ⚠ key | ECB Data Portal | wk. | Δ1w, Δ4w |

### Inflation
| # | Metric | Source | Freq. | Go computes |
|---|---|---|---|---|
| 95 | ★ HICP headline | ECB / Eurostat | mo. | YoY, MoM |
| 96 | ★ HICP core | ECB / Eurostat | mo. | YoY, 3mA |
| 97 | German flash CPI | Destatis / news | mo. | YoY |

### Activity and sentiment
| # | Metric | Source | Freq. | Go computes |
|---|---|---|---|---|
| 98 | ★ **Ifo** Business Climate + Expectations | ⚠ ifo.de / news | mo. | level, Δ |
| 99 | ★ **ZEW** Economic Sentiment | ⚠ zew.de / news | mo. | level, Δ |
| 100 | ★ Germany / euro-area PMI | ⚠ news/TG | mo. | level, Δ |
| 101 | German industrial production | Destatis | mo. | YoY, MoM |
| 102 | German factory orders | Destatis | mo. | YoY, MoM |
| 103 | Euro-area / German GDP | Eurostat / Destatis | q. | QoQ, YoY |

### Energy, currency, China
| # | Metric | ID | Source | Freq. | Go computes |
|---|---|---|---|---|---|
| 104 | ★ **TTF gas** | `TTF=F` | Yahoo | daily | Δ1w, Δ4w, z |
| 105 | ★ Brent | `BZ=F` | Yahoo | daily | Δ1w, Δ4w |
| 106 | ★ EUR/USD | `EURUSD=X` | Yahoo | daily | Δ1w, Δ4w |
| 107 | USD/CNY | `CNY=X` | Yahoo | daily | Δ1w, Δ4w |
| 108 | China PMI | ⚠ news/TG | mo. | level, Δ |

### Batch 11f — parity with the US (2026-11-12)
| Block | Metrics | Source | Freq. | Why the agent needs it |
|---|---|---|---|---|
| Growth | EA nominal GDP and deflator, consumption, exports, imports, net exports (Go), saving rate; GDP of FR, IT, ES; EA industrial production and retail | Eurostat | q./mo. | structure of growth, who is pulling the euro area; counterpart of US GDP/PCE/NETEXP/PSAVERT |
| Surveys | ESI, consumer confidence, services — euro area | Eurostat (EC) | mo. | sentiment beyond Germany; counterpart of UMich |
| ★ Labour market | unemployment EA/DE/FR/IT/ES, employment, job vacancy rate (lags by 3 q.), negotiated wages (ECB), labour cost index, ULC, productivity | Eurostat, ECB | mo./q. | wage pressure on services inflation — the ECB's main question; counterpart of UNRATE/ECI/ULC |
| ★ Inflation | HICP services, industrial goods, energy, food; HICP FR/IT/ES; PPI and PPI ex energy | ECB, Eurostat | mo. | where inflation sits (services), the producer-price pipeline |
| ★ Expectations | CES (median, 12 months and 3 years), SPF for next year and long term, EC price expectations | ECB, Eurostat | mo./q. | are expectations anchored; a market 5y5y is not openly available |
| ECB and liquidity | €STR − DFR (Go), excess liquidity ≈ current accounts + deposit facility (Go, proxy), government deposits | ECB | wk./daily | rate pass-through and QT; counterpart of SOFR−IORB, reserves, TGA |
| ★ Money and credit | M3, loans to firms and households (adjusted), cost of borrowing for firms and mortgages, BLS: standards and demand | ECB | mo./q. | is transmission working; the bank channel is the main one in Europe |
| Markets | CISS, euro effective exchange rate, EUR/GBP, EUR/JPY | ECB | daily | stress index instead of paid HY/IG spreads |

### Official texts
- ★ ECB decisions + **diff against the previous one**, Lagarde's press conference
- Speeches by Governing Council members, accounts

---

## E2 — EU Fiscal & Bonds

**Key questions**
1. Where are Bund yields heading and why?
2. Is there stress in the periphery (Italy, France)?
3. How does German fiscal policy (defence, infrastructure) affect debt supply?
4. How is the spread to the US behaving?

| # | Metric | Source | Freq. | Go computes |
|---|---|---|---|---|
| 109 | ★ 2Y Bund | ⚠ daily source | daily | Δ1w, Δ4w |
| 110 | ★ 10Y Bund | ⚠ same | daily | Δ1w, Δ4w, z |
| 111 | 30Y Bund | ⚠ same | daily | Δ1w, Δ4w |
| 112 | ★ 10Y BTP | ⚠ same | daily | Δ1w, Δ4w |
| 113 | ★ **BTP-Bund** | Go | daily | bp, Δ, z |
| 114 | OAT-Bund | ⚠ + Go | daily | bp, Δ |
| 115 | ★ 10Y UST − 10Y Bund | Go | daily | bp, Δ |
| 116 | 2s10s Bund | Go | daily | level, Δ |
| 117 | Bund auctions (size, bid-to-cover) | ⚠ Finanzagentur | per event | deviation from the average |
| 118 | German and Italian deficit / debt | Eurostat | q./yr. | level |
| 11f | Bund 5Y; Spain 10Y (ECB, monthly); debt FR/ES/IT/EA, budget balance FR/ES/EA, EA interest expenditure; TARGET balances of Italy and Germany | Bundesbank, ECB, Eurostat | daily/mo./q. | the full curve; fiscal data for all large countries; TARGET — an indicator of capital flight from the periphery |

### Texts
- ★ News on German fiscal policy (defence, infrastructure, debt brake), Italian and French budgets

---

## E3 — EU Micro (DAX)

**Companies (2026-11-10):** SAP, Siemens, Allianz, Airbus, Deutsche Telekom, Siemens Energy (the six largest DAX weights); Rheinmetall and Mercedes-Benz as signals. Amounts in euros. Annual figures as numbers — only SAP (EDGAR 20-F) and Airbus (ESEF); the rest — spec §18.7.

| # | Metric | Source | Go computes |
|---|---|---|---|
| 119 | ★ Revenue and EPS | ⚠ IR pages / press releases | YoY |
| 120 | ★ Consensus and surprise | ⚠ news/TG | surprise % |
| 121 | ★ Guidance | IR / press release | change |
| 122 | ★ Macro comments: China, energy, tariffs, demand | press releases, news | — (text) |
| 123 | Report dates | Yahoo / IR | → calendar_eu |
| 124 | Stock reaction to the report | Yahoo | % on the report day |

---

## E4 — EU News

Same logic as U4.

| # | What | Source |
|---|---|---|
| 125 | ★ Telegram channels on Europe | [[FILL]] |
| 126 | Substack / blogs | [[FILL]] |
| 127 | News headlines | [[FILL: RSS]] |

> Decision 2026-11-10: the channels are the same as for the US; the news file is shared by both regions (`eu_*` posts go into it); Europe has only its own `sentiment.md` — VDAX-NEW, VSTOXX, VDAX/VIX, and the reaction of GER40, Bund 10Y and EUR/USD to events.

---

## EU MASTER

**Receives**
1. Reports E1–E4
2. **The USA Master report**
3. `markets_eu.md`, `calendar_eu.md`, `key_metrics_eu.md` (Go)
4. Its own previous report + the forecast log

**Key questions**
1. Where do the agents contradict each other?
2. How does the US picture transmit to Europe (Fed, dollar, NASDAQ, UST-Bund spread)?
3. What of it is already priced into GER40?
4. Base and alternative scenario for the week, invalidation levels.

### markets_eu.md
| # | Metric | ID | Source | Freq. | Go computes |
|---|---|---|---|---|---|
| 128 | ★ GER40 | `^GDAXI` | Yahoo | daily | Δ1w, Δ4w, distance to the 50/200 MA |
| 129 | Euro Stoxx 50 | `^STOXX50E` | Yahoo | daily | Δ1w, Δ4w |
| 130 | ★ VDAX-NEW | ⚠ | — | daily | level, Δ1w, z |
| 131 | ★ EUR/USD | `EURUSD=X` | Yahoo | daily | Δ1w, Δ4w |
| 132 | ★ GER40 / NASDAQ 100 (relative strength) | Go | — | daily | Δ1w, Δ4w |
| 133 | CFTC COT: Euro FX | cftc.gov | wk. | net position, z |

### calendar_eu.md
- ★ ECB meetings, Lagarde's speeches
- ★ HICP, German flash CPI, Ifo, ZEW, PMI, GDP
- Bund auctions
- ★ Earnings of the E3 companies
- Expirations (3rd Friday)

### key_metrics_eu.md (12 rows)
Deposit Rate · HICP core 3mA · 10Y Bund · BTP-Bund · UST-Bund · DE industrial confidence (EC) · ZEW · TTF · EUR/USD · VDAX-NEW · GER40 · GER40/NDX

---

## Europe: sources and substitutes (phase 11, 2026-11-10)

Source URLs and series keys are in the config and [docs/data-sources.md](docs/data-sources.md). What changed relative to the E1–E4 tables above:

| # | Metric | Source | Note |
|---|---|---|---|
| 92–94 | DFR, €STR, balance sheet | ECB Data Portal | keys found |
| 95–96 | HICP headline / core | ECB Data Portal, `HICP` dataflow | the old `ICP` dataflow stops at 2025-12; m/m and 3mA from the SA series |
| 97 | German flash CPI | German HICP from the ECB dataflow (with the flash) | released together with the euro-area flash, 1–2 days after the national Destatis flash; the national VPI is text only |
| 98 | Ifo | manual input (`macroctl input`) | the site is closed to programs. In `key_metrics` it is replaced by **DE industrial confidence (EC)**, with Germany's ESI next to it in the report (Eurostat `ei_bssi_m_r2`): the European Commission's official survey, released at month end, tracks Ifo closely |
| 99 | ZEW | official zew.de file | expectations and current situation, Germany, since 1991; the gap between them is a signal for the agent |
| 101–102 | German industrial production and orders | Bundesbank | SA, 2021=100 |
| 103 | Euro-area / German GDP | Eurostat | |
| 109–111 | Bund 2Y / 10Y / 30Y | Bundesbank | daily, same day |
| 112–114 | BTP 10Y, BTP-Bund, OAT-Bund | Yahoo, Euronext MTS indices | both legs of the spread from one source; history from 2025-08; monthly ECB series kept separately for cross-checking |
| — | ECB curve: all issuers − AAA, 10Y | ECB Data Portal | `proxy`: periphery risk premium as a whole, not a country spread |
| 117 | Bund auctions | Finanzagentur, xlsx | |
| 118 | German debt; budget balance of Germany, Italy, France, Spain, euro area (SCA) | Eurostat | DE balance — since the W46 audit (EA8) |
| 130 | VDAX-NEW | STOXX history file | since 2005; VSTOXX by the same code |
| 133 | COT Euro FX | cftc.gov | moves from the US report to EU Master |

For EU Master, market volatility expectations are complemented by the VIX from the US data: VDAX-NEW shows expectations for the DAX, the VIX the general risk backdrop.

`quality` on a value: `official` / `proxy` / `manual` — the agent sees where a figure is the primary source, a substitute or manual input.

---

## Criteria for agent files

A file in an agent's folder is everything the agent knows about the week: from it the agent answers its key questions without outside searches or recalculation. Go computes, the agent interprets. Every export (US, Europe, new regions) is checked against C1–C12.

- **C1. Sufficiency** — there is data for each of the agent's key questions; if there is none, this is stated explicitly (C7).
- **C2. Ready-made transforms** — the way a metric is usually read (inflation MoM/YoY/3mA, GDP QoQa, payrolls Δ thousands, rates level + Δ1w/Δ4w, fiscal 12m/SAAR); derived series (Net Liquidity, spreads, U/V, ZQ) are computed in Go.
- **C3. Context of a value** — a key metric has its previous value, change and reference point (z / percentile / year range / expectation); surprise = actual − expectation, where an expectation exists.
- **C4. Units and dates** — unambiguous units per spec §17; `obs_date` on a series, release date on a release; differing price dates within a file are labelled.
- **C5. What changed** — a separate block for what is new this week, revisions after rounding, flags; unchanged data is not repeated.
- **C6. Fact separated from opinion** — source figures, Go calculations, quotes and opinions are separate blocks; quotes and opinions carry author and date; Go adds no interpretations, only flags by config rules.
- **C7. Honesty about gaps** — not in the DB / `stale` / `ждём <what> <date>` (waiting for) / source substitution — stated explicitly; no false stale; no unexplained `—`.
- **C8. No cutting of meaning** — texts are not truncated by characters; savings come only from dropping noise entirely, with a counter.
- **C9. Density** — no duplicates within an agent or between an agent and the master (except key metrics); tables for numbers; >20% noise or repetition is a violation; size in tokens is measured.
- **C10. Stable structure** — headings, section order and columns as in `examples/`; an empty section stays, with a note.
- **C11. Self-description** — header: region, agent, week (§17.1), `generated_at`, export type, format version; non-obvious metrics get a footnote once.
- **C12. Verifiability** — every block has a source (FRED ID, Treasury, EDGAR accession, channel + link).

---

## Export layout

```
exchange_dir/
├── usa/
│   ├── monetary/           → Project «USA Monetary»
│   │   ├── current_week.md
│   │   └── fomc_diff.md
│   ├── fiscal_liquidity/   → Project «USA Fiscal & Liquidity»
│   │   └── current_week.md
│   ├── micro/              → Project «USA Micro»
│   │   └── current_week.md
│   ├── news/               → Project «USA News»
│   │   └── current_week.md
│   └── master/             → Project «USA Master»
│       ├── markets_usa.md
│       ├── calendar_usa.md
│       ├── key_metrics_usa.md
│       └── forecast_scorecard.md   (phase 13: forecast log, hit rate)
├── eu/
│   ├── monetary_macro/     → Project «EU Monetary & Macro»
│   │   ├── current_week.md
│   │   └── ecb_diff.md
│   ├── fiscal_bonds/       → Project «EU Fiscal & Bonds»
│   ├── micro/              → Project «EU Micro»
│   ├── news/               → Project «EU News»
│   └── master/             → Project «EU Master»
│       ├── markets_eu.md
│       ├── calendar_eu.md
│       ├── key_metrics_eu.md
│       └── forecast_scorecard.md
└── archive/2026-W43/...
```

You save the agents' reports to:
```
reports/
├── usa/2026-W43/{monetary,fiscal_liquidity,micro,news,master}.md
└── eu/2026-W43/{...}.md
```
(this is also where the agent gets `previous_report.md` the following week, and where Go gets the master's `forecast:` block for the forecast log, phase 13)

**`forecast_scorecard.md`** (phase 13) — the master's forecast log: for each report week — instrument, direction, invalidation level, reference and final close, Δ and outcome (hit / miss / invalidated / pending), with the hit rate on top (total, last 12 weeks, by direction). Why the master needs it: to score the previous forecast from a ready-made row rather than by eye, and to see in which regime (up/down/range) it is wrong more often.

---

## Agent report format (U1–U4, E1–E4)

> The full agent instructions (role, files, questions, rules, format) are in `prompts/<region>/<agent>.md`; on export they are copied into the agent's folder as `instructions.md` (phase 12). The first line of the report carries the prompt version: `… | Промпт: <prompt_version>`. The instructions are in English; the agent writes the report in Russian, with the Russian headings below.

```
Неделя: 2026-W43 | Агент: ...
Главный вывод (1 строка):
Топ-3 изменения за неделю:
Что изменилось vs мой прошлый отчёт:
Риски на следующую неделю:
Вывод для индекса (NASDAQ / GER40):
Уверенность: низкая / средняя / высокая
```
(Week · Agent · Main takeaway (1 line) · Top 3 changes of the week · What changed vs my previous report · Risks for next week · Takeaway for the index · Confidence: low / medium / high.)

Instead of the "takeaway for the index", News gives: the main narrative · consensus · where views diverge · fears and hopes.

## Master report format

```
Неделя: 2026-W43 | USA Master / EU Master
Главный вывод (1 строка):
Противоречия между агентами (данные vs нарратив):
Что в цене / что не в цене:
Базовый сценарий + уровень слома:
Альтернативный сценарий + триггер:
Ключевые события недели:
forecast:
  - instrument: NASDAQ | GER40
    direction: up | down | range
    invalidation: <level>
```
(Week · Main takeaway · Contradictions between agents (data vs narrative) · What is priced in / not priced in · Base scenario + invalidation level · Alternative scenario + trigger · Key events of the week · `forecast:` block for the forecast log.)

---

## Corrections to the original list

| Was | Now | Why |
|---|---|---|
| `CSCICP03USM665S` = Conference Board | removed | an OECD series, not Conference Board; frozen in FRED at 2024-01 (checked 2026-10-24) |
| PPI Headline = `PPIACO` | `PPIFIS` | PPIACO is commodities; the market watches Final Demand |
| Core PPI = `WPSFD49116` | + `PPIFES` | 49116 also excludes trade services; `WPSFD4111` turned out to be "Finished Consumer Foods" (checked 2026-10-24) |
| U/V without an ID | `UNEMPLOY / JTSJOL` (Go) | no ready-made series |
| PMI from Trading Economics | ⚠ news/TG or S&P flash | TE's API is paid |
| FedWatch | `ZQ=F` futures → Go | CME has no free API |
| Transforms from FRED | levels + calculation in Go | 3mA is needed for momentum |
| Start 2023-01-01 | 2000-01-01 | too little history for z-scores |
| — | + `GDPNOW`, `MICH`, `UNEMPLOY` | real-time growth, expectations |
