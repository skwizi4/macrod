---
region: usa
agent: monetary
iso_week: 2026-W43
period: 2026-10-18 16:00 → 2026-10-25 16:00 (Europe/Bratislava)
generated_at: 2026-10-25T16:00:04+01:00
kind: weekly
sources_ok: [fred, fed]
sources_failed: [yahoo]
stale_series: []
price_dates: FRED 2026-10-23; Yahoo 2026-10-23; FRED 2026-10-17 (недельный)
---

# USA Monetary — 2026-W43

## 1. Что вышло за неделю

| Дата (ET) | Релиз | Показатель | Факт | Прогноз | Сюрприз | Пред. | Изменение | Ревизия пред. |
|---|---|---|---|---|---|---|---|---|
| 2026-10-22 08:30 | Unemployment Insurance Weekly Claims Report | ICSA | 268 242 | 198 тис. (пост) | +70 тис. | 270 609 | −2 367 | 267 609 → 270 609 |
| 2026-10-22 08:30 | Unemployment Insurance Weekly Claims Report | CCSA | 2 238 135 | — | — | 2 243 077 | −4 942 | — |
| 2026-10-23 10:00 | Surveys of Consumers | UMCSENT | 76.4 | — | — | 76.4 | 0.0 | — |
| 2026-10-23 10:00 | Surveys of Consumers | MICH | 4.1% | — | — | 4.1% | 0.0 п.п. | — |
| 2026-10-24 | GDPNow | GDPNOW | 2.4% | — | — | 3.2% | −0.8 п.п. | — |

«—» в столбцах: «Прогноз» — консенсуса нет ни у Forex Factory, ни у Nasdaq (у США — и ожидания в постах недели); «Сюрприз» — не считается: нет ожидания или факта, или их единицы разные; «Ревизия пред.» — прошлое значение не пересматривалось.

Прогноз — консенсус Forex Factory (последний снимок до релиза); «(Nasdaq)» — консенсус Nasdaq, когда у Forex Factory его нет. Сюрприз — факт − прогноз в единицах прогноза (у процентов — п.п.).
«(пост)» — ожидание из Telegram-поста, где у Forex Factory и Nasdaq прогноза нет; не проверено, в метрики не входит (D11): ICSA — @marketnews_ua 22.10, https://t.me/marketnews_ua/110.

## 2. Метрики по блокам

Формат: значения — уровень на дату; `3mA`/`6mA` — динамика в годовом выражении; `z` — z-score (52 нед. для дневных/недельных, 5 лет для месячных/квартальных). Флаги: `stale` — последний релиз по календарю прошёл без новых данных (у рядов без календаря — данные старше ожидаемой частоты), `rev` — значение пересмотрено за неделю, `FRED fallback` — Yahoo недоступен, взят запасной ряд FRED. Δ у GDPNow — в п.п., у сентимента (UMich) — в пунктах; Sticky CPI — г/г, Atlanta Fed. Маркеры истории (считает Go): `max/min с ГГГГ-ММ` — значение самое высокое/низкое с этого месяца (не меньше 12 мес.; `за всю историю` — с начала ряда), у трендовых рядов (индексы цен, суммы, долг, занятость) — по YoY; `рост/снижение N-й мес. (кв.) подряд` — серия от 3 периодов.

Формулы: U/V = UNEMPLOY / JTSJOL.

### 2.1 Рост
| Показатель | Дата | Уровень | QoQa / MoM | YoY | 3mA | z | Флаги |
|---|---|---|---|---|---|---|---|
| [GDPC1] Real GDP | 2026-Q2 | 30 526 млрд $ | 0.9% | 1.3% | — | — | YoY min с 2022-10, YoY снижение 6-й кв. подряд |
| [GDPNOW] GDPNow | 2026-Q3 | 2.4% | Δ −0.8 | — | — | −7.7 | rev, min за всю историю (с 2015-01) |
| [GDP] Nominal GDP | 2026-Q2 | 39 304 млрд $ | 0.9% | 1.0% | — | — | YoY min с 2022-01, YoY снижение 8-й кв. подряд |
| [GDPDEF] GDP Deflator | 2026-Q2 | 163.5 | 2.7% | 2.9% | — | — |  |
| [PCE] Personal Consumption | 2026-08 | 26 783 млрд $ | 0.4% | 1.0% | 4.2% | — |  |
| [NETEXP] Net Exports | 2026-Q2 | −1 146 млрд $ | Δ −2.8 | — | — | −1.7 | YoY min с 2023-01, YoY снижение 6-й кв. подряд |
| [PSAVERT] Personal Saving Rate | 2026-08 | 5.8% | Δ 0.0 | — | — | +2.0 |  |
| [RSAFS] Retail Sales | 2026-09 | 957 млрд $ | −0.1% | 2.5% | — | — | YoY снижение 3-й мес. подряд |
| [RSFSXMV] Retail Sales ex Autos | 2026-09 | 778 млрд $ | −0.1% | 1.5% | — | — | YoY min с 2025-09, YoY снижение 5-й мес. подряд |

«—» в столбцах: «3mA», «z», «YoY» — для этого ряда не считается или наблюдений для расчёта не хватает.

Источник: FRED GDPC1, GDPNOW, GDP, GDPDEF, PCE, NETEXP, PSAVERT, RSAFS, RSFSXMV.

### 2.2 Сентимент
| Показатель | Дата | Уровень | Δ | z | Флаги |
|---|---|---|---|---|---|
| [UMCSENT] UMich Sentiment | 2026-10 | 76.4 | 0.0 | +1.4 |  |
| [MICH] UMich Inflation Exp 1Y | 2026-10 | 4.1% | 0.0 | +1.9 |  |

Источник: FRED UMCSENT, MICH.

UMich: FRED публикует с задержкой ~1 мес.

### 2.3 Рынок труда
| Показатель | Дата | Уровень | Изменение | YoY | 3mA / 3m ср. | z | Флаги |
|---|---|---|---|---|---|---|---|
| [UNRATE] Unemployment Rate | 2026-09 | 5.4% | 0.0 | — | — | +1.8 |  |
| [PAYEMS] Nonfarm Payrolls | 2026-09 | — | +323 тыс. | — | 3m ср.: +157 тыс. | — | YoY min с 2025-03, YoY снижение 8-й мес. подряд |
| [ICSA] Initial Claims | 2026-10-17 | 268 242 | −2 367 | — | 4w ср.: 267 933 | +1.8 | rev |
| [CCSA] Continued Claims | 2026-10-10 | 2 238 135 | −4 942 | — | 4w ср.: 2 246 075 | +0.1 |  |
| [JTSJOL] Job Openings | 2026-08 | 9 353 тыс. | −7 тыс. | 2.9% | — | — |  |
| [JTSJOR] Job Openings Rate | 2026-08 | 5.6% | 0.0 | — | — | +1.5 |  |
| [U_V] U/V | 2026-08 | 0.98 | 0.00 | — | — | −1.2 |  |
| [JTSQUR] Quits Rate | 2026-08 | 2.5% | 0.0 | — | — | +1.4 |  |
| [JTSHIL] Hires | 2026-08 | 6 804 тыс. | +27 тыс. | 2.2% | — | — | YoY рост 5-й мес. подряд |
| [CES0500000003] Avg Hourly Earnings | 2026-09 | — | — | 1.5% | −1.1% | — | YoY min с 2025-09, YoY снижение 5-й мес. подряд |
| [ECIALLCIV] Employment Cost Index | 2026-Q2 | — | кв/кв 0.5% | 2.6% | — | — | YoY min с 2024-10, YoY снижение 3-й кв. подряд |
| [ULCNFB] Unit Labor Costs | 2026-Q2 | — | — | 2.2% | — | — | YoY max с 2023-07, YoY рост 5-й кв. подряд |
| [OPHNFB] Labour Productivity | 2026-Q2 | — | — | 1.3% | — | — | YoY min с 2022-10, YoY снижение 6-й кв. подряд |

«—» в столбцах: «YoY», «3mA / 3m ср.», «Уровень», «z», «Изменение» — для этого ряда не считается или наблюдений для расчёта не хватает.

Источник: FRED UNRATE, PAYEMS, ICSA, CCSA, JTSJOL, JTSJOR, JTSQUR, JTSHIL, CES0500000003, ECIALLCIV, ULCNFB, OPHNFB; производные U_V.

### 2.4 Инфляция
| Показатель | Дата | YoY | MoM | 3mA | 6mA | Флаги |
|---|---|---|---|---|---|---|
| [CPIAUCSL] CPI | 2026-09 | 1.7% | −0.1% | −1.1% | −0.5% | YoY снижение 5-й мес. подряд |
| [CPILFESL] Core CPI | 2026-09 | 3.4% | 0.1% | 2.6% | 3.7% | YoY max с 2025-03, YoY рост 8-й мес. подряд |
| [CUSR0000SAH1] Shelter CPI | 2026-09 | 1.0% | — | 4.2% | — |  |
| [CUSR0000SASL2RS] Supercore CPI (услуги без жилья) | 2026-09 | 1.6% | −0.1% | −1.1% | −0.6% | YoY снижение 5-й мес. подряд |
| [CUSR0000SACL1E] Core goods CPI (товары без еды и энергии) | 2026-09 | 3.0% | −0.1% | 0.1% | 1.5% |  |
| [STICKCPIM159SFRBATL] Sticky CPI | 2026-09 | 4.1% | — | — | — |  |
| [PPIFIS] PPI Final Demand | 2026-09 | 2.8% | 0.3% | — | — | YoY max с 2025-07, YoY рост 6-й мес. подряд |
| [PPIFES] Core PPI | 2026-09 | 3.1% | 0.3% | — | — | YoY max с 2025-06, YoY рост 7-й мес. подряд |
| [WPSFD49116] Core PPI ex trade | 2026-09 | 2.9% | −0.1% | — | — |  |
| [PCEPI] PCE Price Index | 2026-08 | 0.6% | — | 0.5% | — | YoY min с 2025-03, YoY снижение 8-й мес. подряд |
| [PCEPILFE] Core PCE | 2026-08 | 0.6% | 0.3% | 2.9% | 1.4% |  |

«—» в столбцах: «MoM», «6mA», «3mA» — для этого ряда не считается или наблюдений для расчёта не хватает.

Источник: FRED CPIAUCSL, CPILFESL, CUSR0000SAH1, CUSR0000SASL2RS, CUSR0000SACL1E, STICKCPIM159SFRBATL, PPIFIS, PPIFES, WPSFD49116, PCEPI, PCEPILFE.

### 2.5 Инфляционные ожидания
| Показатель | Дата | Уровень | Δ1w (б.п.) | Δ4w (б.п.) |
|---|---|---|---|---|
| [T5YIE] 5Y Breakeven | 2026-10-23 | 2.47% | −3 | −1 |
| [T5YIFR] 5Y5Y Forward | 2026-10-23 | 2.39% | +2 | 0 |
| [T10YIE] 10Y Breakeven | 2026-10-23 | 2.43% | −1 | −1 |

Источник: FRED T5YIE, T5YIFR, T10YIE.

### 2.6 ФРС и ожидания рынка
| Показатель | Дата | Уровень | Δ1w (б.п.) | Δ4w (б.п.) |
|---|---|---|---|---|
| [DFF] Fed Funds | 2026-10-23 | 3.99% | −3 | −1 |
| [DGS2] UST 2Y | 2026-10-23 | 3.58% | −3 | 0 |
| [M2SL] M2 | 2026-09 | YoY 3.3% · 3mA 1.0% | — | — |

«—» в столбцах: «Δ1w (б.п.)», «Δ4w (б.п.)» — для этого ряда не считается или наблюдений для расчёта не хватает.

Источник: FRED DFF, DGS2, M2SL.

**Траектория ставки из фьючерсов (ZQ)**

Строки — месяц после каждого заседания FOMC в пределах 12 месяцев; implied rate = 100 − цена контракта. «Δ за заседание» — implied rate минус implied предыдущей строки (первой — минус DFF); P = |Δ| / 25 б.п., от 0 до 100%. Все строки — на одну дату цены; «неделю назад» — на 7 дней раньше. Флаги: `нет сделок` — нулевой объём, цена может быть неактуальной; `мало сделок` — средний объём за 5 дней меньше четверти, чем у предыдущей строки; `новый в окне` — контракт вошёл в 12 месяцев на этой неделе. Строки с флагами в итог не входят: итог и его изменение за неделю — по одному и тому же контракту.

| Контракт | После заседания | Implied rate | vs DFF (б.п.) | Δ за заседание (б.п.) | P(повышение/снижение) | Неделю назад | Флаги |
|---|---|---|---|---|---|---|---|
| Ноя 2026 | 2026-10-28 | 3.91% | −8 | −8 | снижение 32% | 3.92% |  |
| Янв 2027 | 2026-12-09 | 4.10% | +11 | +19 | повышение 76% | 4.15% |  |
| Фев 2027 | 2027-01-27 | 4.17% | +18 | +8 | повышение 32% | 4.23% |  |
| Апр 2027 | 2027-03-17 | 4.33% | +34 | +15 | повышение 60% | 4.41% |  |
| Май 2027 | 2027-04-28 | 4.40% | +41 | +8 | повышение 32% | 4.48% |  |
| Июл 2027 | 2027-06-09 | 4.50% | +51 | +10 | повышение 40% | 4.58% |  |
| Авг 2027 | 2027-07-28 | 4.53% | +54 | +3 | повышение 12% | 4.59% |  |
| Окт 2027 | 2027-09-15 | 4.56% | +57 | +3 | повышение 12% | 4.62% |  |

Цены на 2026-10-23.

Итог: к окт. 2027 заложено **~2.3 повышения** по 25 б.п. (неделю назад: ~2.4 повышения).

Ближайшие 3 заседания (до 2027-01-27): накоплено **+18 б.п.** (неделю назад: +22 б.п.).

### 2.7 Энергия
| Показатель | Дата | Уровень | Δ1w | Δ4w | YoY |
|---|---|---|---|---|---|
| [CL=F] WTI | 2026-10-23 | 103.27 $ | +1.8% | +11.8% | —¹ |
| [NG=F] Henry Hub | 2026-10-23 | 3.08 $ | +1.0% | 0.0% | — |

«—» в столбцах: «YoY» — для этого ряда не считается или наблюдений для расчёта не хватает.

¹ YoY: в базе ряд только с 2026-09-01 — базы для расчёта нет.

Источник: Yahoo CL=F, NG=F.

## 3. Производные
Все производные — в таблицах §2: U/V — §2.3, траектория ставки (ZQ) — §2.6.

## 4. Официальные тексты ФРС

### 2026-10-21 — Речь — Governor Christopher J. Waller — «Economic Outlook»
Inflation has moved down but remains above our 2 percent goal. Inflation has moved down but remains above our 2 percent goal. Inflation has moved down but remains above our 2 percent goal. Inflation has moved down but remains above our 2 percent goal. Inflation has moved down but remains above our 2 percent goal. Inflation has moved down but remains above our 2 percent goal. Inflation has moved down but remains above our 2 percent goal. Inflation has moved down but remains above our 2 percent goal. Inflation has moved down but remains above our 2 percent goal. Inflation has moved down but remains above our 2 percent goal. Inflation has moved down but remains above our 2 percent goal. Inflation has moved down but remains above our 2 percent goal. Inflation has moved down but remains above our 2 percent goal. Inflation has moved down but remains above our 2 percent goal. Inflation has moved down but remains above our 2 percent goal. Inflation has moved down but remains above our 2 percent goal. Inflation has moved down but remains above our 2 percent goal. Inflation has moved down but remains above our 2 percent goal. Inflation has moved down but remains above our 2 percent goal. Inflation has moved down but remains above our 2 percent goal. Inflation has moved down but remains above our 2 percent goal. Inflation has moved down but remains above our 2 percent goal. Inflation has moved down but remains above our 2 percent goal. Inflation has moved down but remains above our 2 percent goal. Inflation has moved down but remains above our 2 percent goal. Inflation has moved down but remains above our 2 percent goal. Inflation has moved down but remains above our 2 percent goal. Inflation has moved down but remains above our 2 percent goal. Inflation has moved down but remains above our 2 percent goal. Inflation has moved down but remains above our 2 percent goal. Inflation has moved down but remains above our 2 percent goal. Inflation has moved down but remains above our 2 percent goal. Inflation has moved down but remains above our 2 percent goal. Inflation has moved down but remains above our 2 percent goal. Inflation has moved down but remains above our 2 percent goal. Inflation has moved down but remains above our 2 percent goal. Inflation has moved down but remains above our 2 percent goal. Inflation has moved down but remains above our 2 percent goal. Inflation has moved down but remains above our 2 percent goal. Inflation has moved down but remains above our 2 percent goal. Inflation has moved down but remains above our 2 percent goal. Inflation has moved down but remains above our 2 percent goal. Inflation has moved down but remains above our 2 percent goal. Inflation has moved down but remains above our 2 percent goal. Inflation has moved down but remains above our 2 percent goal. Inflation has moved down but remains above our 2 percent goal. Inflation has moved down but remains above our 2 percent goal. Inflation has moved down but remains above our 2 percent goal. Inflation has moved down but remains above our 2 percent goal. Inflation has moved down but remains above our 2 percent goal. Inflation has moved down but remains above our 2 percent goal. Inflation has moved down but remains above our 2 percent goal. Inflation has moved down but remains above our 2 percent goal. Inflation has moved down but remains above our 2 percent goal. Inflation has moved down but remains above our 2 percent goal. Inflation has moved down but remains above our 2 percent goal. Inflation has moved down but remains above our 2 percent goal. Inflation has moved down but remains above our 2 percent goal. Inflation has moved down but remains above our 2 percent goal. Inflation has moved down but remains above our 2 percent goal.
Ссылка: https://www.federalreserve.gov/newsevents/speech/waller20261021a.htm

### 2026-10-22 — Beige Book
Overall Economic Activity

Economic activity was little changed in most Districts.
Ссылка: https://www.federalreserve.gov/monetarypolicy/beigebook202611-summary.htm

### FOMC
Заседаний за неделю не было. Следующее: 2026-10-27/28 (решение 2026-10-28 14:00 ET, см. calendar_usa.md у мастера).

## 5. Пропущенные / устаревшие данные
- Устаревших рядов нет.
- Источник yahoo:DX-Y.NYB: ошибка с 2026-10-24 22:30 — yahoo DX-Y.NYB: GET …: status 429.

