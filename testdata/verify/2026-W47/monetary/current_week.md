---
region: usa
agent: monetary
iso_week: 2026-W47
period: 2026-11-15 08:00 → 2026-11-22 08:00 (Europe/Bratislava)
generated_at: 2026-11-27T14:18:34+01:00
kind: weekly
sources_ok: [fred, yahoo, fed]
sources_failed: []
stale_series: []
price_dates: FRED 2026-11-20; Yahoo 2026-11-20; FRED 2026-11-14 (недельный)
---

# USA Monetary — 2026-W47

## 1. Что вышло за неделю

| Дата (ET) | Релиз | Показатель | Факт | Пред. | Изменение | Ревизия пред. |
|---|---|---|---|---|---|---|
| 2026-11-18 08:30 | GDPNow | GDPNOW | 3.2% | 3.3% | −0.1 п.п. | — |
| 2026-11-19 08:30 | Unemployment Insurance Weekly Claims Report | ICSA | 203 000 | 202 000 | +1 000 | 200 000 → 202 000 |
| 2026-11-19 08:30 | Unemployment Insurance Weekly Claims Report | CCSA | 1 763 000 | 1 693 000 | +70 000 | 1 697 000 → 1 693 000 |

### 1a. Опросы без наших рядов (PMI и др.)

| Дата | Событие | Факт (Nasdaq) | Прогноз | Сюрприз | Пред. |
|---|---|---|---|---|---|
| 2026-11-19 08:30 EST | Philly Fed (обраб. промышленность) | 6.3 | 20.6 (Nasdaq) | −14.3 | 20.9 |

Факт — Nasdaq (своего источника у нас нет; не проверен), в метрики не входит. Прогноз — консенсус Forex Factory.

## 2. Метрики по блокам

Формат: значения — уровень на дату; `3mA`/`6mA` — динамика в годовом выражении; `z` — z-score (52 нед. для дневных/недельных, 5 лет для месячных/квартальных). Флаги: `stale` — последний релиз по календарю прошёл без новых данных (у рядов без календаря — данные старше ожидаемой частоты), `rev` — значение пересмотрено за неделю, `FRED fallback` — Yahoo недоступен, взят запасной ряд FRED. Δ у GDPNow — в п.п., у сентимента (UMich) — в пунктах; Sticky CPI — г/г, Atlanta Fed.

Формулы: U/V = UNEMPLOY / JTSJOL.

### 2.1 Рост
| Показатель | Дата | Уровень | QoQa / MoM | YoY | 3mA | z | Флаги |
|---|---|---|---|---|---|---|---|
| Real GDP | 2026-Q3 | 24 611 млрд $ | 3.4% | 2.1% | — | — |  |
| GDPNow | 2026-Q4 | 3.2% | Δ −0.1 | — | — | +0.4 | rev |
| Nominal GDP | 2026-Q3 | 33 010 млрд $ | 5.6% | 5.9% | — | — |  |
| GDP Deflator | 2026-Q3 | 134.1 | 2.2% | 3.7% | — | — |  |
| Personal Consumption | 2026-09 | 22 453 млрд $ | 0.5% | 6.3% | 6.6% | — |  |
| Net Exports | 2026-Q3 | −1 217 млрд $ | Δ −337 | — | — | −3.1 |  |
| Personal Saving Rate | 2026-09 | 3.8% | Δ −0.2 | — | — | −1.3 |  |
| Retail Sales | 2026-10 | 748 млрд $ | 0.2% | 6.8% | — | — |  |
| Retail Sales ex Autos | 2026-10 | 611 млрд $ | 0.6% | 8.1% | — | — |  |

Источник: FRED GDPC1, GDPNOW, GDP, GDPDEF, PCE, NETEXP, PSAVERT, RSAFS, RSFSXMV.

### 2.2 Сентимент
| Показатель | Дата | Уровень | Δ | z | Флаги |
|---|---|---|---|---|---|
| UMich Sentiment | 2026-11 | 51.5 | +3.5 | −1.2 | Nasdaq |
| UMich Inflation Exp 1Y | 2026-11 | 3.7% | −1.0 | −0.5 | Nasdaq |

Источник: FRED UMCSENT, MICH.

UMich: FRED публикует с задержкой ~1 мес.

### 2.3 Рынок труда
| Показатель | Дата | Уровень | Изменение | YoY | 3mA / 3m ср. | z | Флаги |
|---|---|---|---|---|---|---|---|
| Unemployment Rate | 2026-10 | 4.1% | −0.1 | — | — | +0.5 |  |
| Nonfarm Payrolls | 2026-10 | — | +165 тыс. | — | 3m ср.: +137 тыс. | — |  |
| Initial Claims | 2026-11-14 | 203 000 | +1 000 | — | 4w ср.: 197 750 | −0.6 | rev |
| Continued Claims | 2026-11-07 | 1 763 000 | +70 000 | — | 4w ср.: 1 717 000 | −0.7 | rev |
| Job Openings | 2026-09 | 7 523 тыс. | +333 тыс. | 4.9% | — | — |  |
| Job Openings Rate | 2026-09 | 4.5% | +0.2 | — | — | −0.8 |  |
| U/V | 2026-09 | 0.94 | −0.04 | — | — | +0.7 |  |
| Quits Rate | 2026-09 | 2.1% | +0.2 | — | — | −0.6 |  |
| Hires | 2026-09 | 5 402 тыс. | +131 тыс. | 3.0% | — | — |  |
| Avg Hourly Earnings | 2026-10 | — | — | 3.1% | 3.9% | — |  |
| Employment Cost Index | 2026-Q3 | — | кв/кв 0.8% | 3.4% | — | — |  |
| Unit Labor Costs | 2026-Q3 | — | — | 2.4% | — | — |  |
| Labour Productivity | 2026-Q3 | — | — | 2.1% | — | — |  |

Источник: FRED UNRATE, PAYEMS, ICSA, CCSA, JTSJOL, JTSJOR, JTSQUR, JTSHIL, CES0500000003, ECIALLCIV, ULCNFB, OPHNFB; производные U_V.

### 2.4 Инфляция
| Показатель | Дата | YoY | MoM | 3mA | 6mA | Флаги |
|---|---|---|---|---|---|---|
| CPI | 2026-10 | —¹ | 0.4% | 5.7% | 3.1% |  |
| Core CPI | 2026-10 | —¹ | 0.3% | 3.7% | 2.7% |  |
| Shelter CPI | 2026-10 | —¹ | — | 3.9% | — |  |
| Supercore CPI (услуги без жилья) | 2026-10 | —¹ | 0.5% | 4.3% | 3.3% |  |
| Core goods CPI (товары без еды и энергии) | 2026-10 | —¹ | 0.2% | 2.1% | 1.0% |  |
| Sticky CPI | 2026-10 | 3.1% | — | — | — |  |
| PPI Final Demand | 2026-10 | 6.5% | 0.3% | — | — |  |
| Core PPI | 2026-10 | 5.0% | 0.3% | — | — |  |
| Core PPI ex trade | 2026-10 | 4.9% | 0.5% | — | — |  |
| PCE Price Index | 2026-09 | 3.6% | — | 3.6% | — |  |
| Core PCE | 2026-09 | 3.1% | 0.3% | 2.9% | 2.9% |  |

¹ YoY: нет значения ряда за 2025-10 — базы для расчёта нет.

Источник: FRED CPIAUCSL, CPILFESL, CUSR0000SAH1, CUSR0000SASL2RS, CUSR0000SACL1E, STICKCPIM159SFRBATL, PPIFIS, PPIFES, WPSFD49116, PCEPI, PCEPILFE.

### 2.5 Инфляционные ожидания
| Показатель | Дата | Уровень | Δ1w (б.п.) | Δ4w (б.п.) |
|---|---|---|---|---|
| 5Y Breakeven | 2026-11-20 | 2.18% | −12 | −30 |
| 5Y5Y Forward | 2026-11-20 | 2.12% | −6 | −8 |
| 10Y Breakeven | 2026-11-20 | 2.15% | −9 | −19 |

Источник: FRED T5YIE, T5YIFR, T10YIE.

### 2.6 ФРС и ожидания рынка
| Показатель | Дата | Уровень | Δ1w (б.п.) | Δ4w (б.п.) |
|---|---|---|---|---|
| Fed Funds | 2026-11-19 | 3.88% | 0 | 0 |
| UST 2Y | 2026-11-20 | 4.63% | −25 | −6 |
| M2 | 2026-09 | YoY 5.7% · 3mA 6.0% | — | — |

Источник: FRED DFF, DGS2, M2SL.

**Траектория ставки из фьючерсов (ZQ)**

Строки — месяц после каждого заседания FOMC в пределах 12 месяцев; implied rate = 100 − цена контракта. «Δ за заседание» — implied rate минус implied предыдущей строки (первой — минус DFF); P = |Δ| / 25 б.п., от 0 до 100%. Все строки — на одну дату цены; «неделю назад» — на 7 дней раньше. Флаги: `нет сделок` — нулевой объём, цена может быть неактуальной; `мало сделок` — средний объём за 5 дней меньше четверти, чем у предыдущей строки; `новый в окне` — контракт вошёл в 12 месяцев на этой неделе. Строки с флагами в итог не входят: итог и его изменение за неделю — по одному и тому же контракту.

| Контракт | После заседания | Implied rate | vs DFF (б.п.) | Δ за заседание (б.п.) | P(повышение/снижение) | Неделю назад | Флаги |
|---|---|---|---|---|---|---|---|
| Янв 2027 | 2026-12-09 | 4.12% | +24 | +24 | повышение 96% | 4.18% |  |
| Фев 2027 | 2027-01-27 | 4.25% | +37 | +13 | повышение 52% | 4.34% |  |
| Апр 2027 | 2027-03-17 | 4.36% | +48 | +12 | повышение 48% | 4.52% |  |
| Май 2027 | 2027-04-28 | 4.41% | +53 | +4 | повышение 16% | 4.61% |  |
| Июл 2027 | 2027-06-09 | 4.45% | +57 | +5 | повышение 20% | 4.71% |  |
| Авг 2027 | 2027-07-28 | 4.46% | +58 | 0 | 0% | 4.75% |  |
| Окт 2027 | 2027-09-15 | 4.47% | +59 | +1 | повышение 4% | 4.78% |  |
| Ноя 2027 | 2027-10-27 | 4.44% | +56 | −2 | снижение 8% | 4.77% |  |

Цены на 2026-11-20.

Итог: к ноя. 2027 заложено **~2.3 повышения** по 25 б.п. (неделю назад: ~3.5 повышения).

Ближайшие 3 заседания (до 2027-03-17): накоплено **+48 б.п.** (неделю назад: +64 б.п.).

### 2.7 Энергия
| Показатель | Дата | Уровень | Δ1w | Δ4w | YoY |
|---|---|---|---|---|---|
| WTI | 2026-11-20 | 83.98 $ | −5.2% | −18.7% | +42.0% |
| Henry Hub | 2026-11-20 | 3.41 $ | +5.6% | +29.2% | — |

Источник: Yahoo CL=F, NG=F.

## 3. Производные
Все производные — в таблицах §2: U/V — §2.3, траектория ставки (ZQ) — §2.6.

## 4. Официальные тексты ФРС

### 2026-11-16 — Речь — Governor Michael S. Barr — «Some Potential Financial Stability Implications of Artificial Intelligence»
Раздела о денежной политике нет (абзацев в тексте: 29) — только заголовок и ссылка.
Ссылка: https://www.federalreserve.gov/newsevents/speech/barr20261116a.htm

### 2026-11-16 — Речь — Chairman Kevin Warsh — «Opening Remarks»
Mary, thank you, and welcome.

And, of course, I think of economic policy in the era of SI. At the Fed, our role in all this is neither advocacy nor opposition. Our responsibility is to recognize that the widespread adoption of this technology will have significant impact on the economy, with important implications for monetary policy down the road.
[Опущено 30 из 32 абзацев.]
Ссылка: https://www.federalreserve.gov/newsevents/speech/warsh20261116a.htm

### 2026-11-17 — Речь — Governor Christopher J. Waller — «Considerations at the Intersection of Payments and Tokenized Markets»
Раздела о денежной политике нет (абзацев в тексте: 28) — только заголовок и ссылка.
Ссылка: https://www.federalreserve.gov/newsevents/speech/waller20261117a.htm

### 2026-11-18 — Речь — Governor Michael S. Barr — «Investing in America’s Underserved Communities»
Thank you to the New York Fed and the organizers of this conference for the opportunity to speak to you today. For two reasons I can think of, New York is an excellent place to discuss ways to increase investments in communities where incomplete or missing markets have resulted in less investment than needed. First, it makes sense to initiate a conversation about incentivizing private investment in the center of American finance. Second, New York has been successful over the past few decades in attracting investment in lower-income neighborhoods, reversing forces that once made parts of this city synonymous with urban decline. I first saw that for myself 30 years ago, touring the South Bronx with Treasury Secretary Bob Rubin, where public–private partnerships were building housing, creating businesses and jobs, and making streets safer, block by block. That progress has continued, and the strategies and partnerships we will be discussing today have been a major engine for that success.

The backdrop for community investment, of course, is the economy—how fast it is growing, how well it is creating jobs, and how well incomes are keeping up with the cost of living. So I will start with the economic outlook. Overall, the economy is strong, with low unemployment, solid consumer spending, and robust business investment. But inflation is too high, making it hard for American families to make ends meet. Many families are struggling. And that's why it is so important for the Fed to bring inflation back down to our target of 2 percent in a timely way. If the economy evolves as I currently forecast, I expect it will be appropriate to raise rates further to achieve that goal on behalf of the American people. Of course, I'll continue to monitor the incoming data, the evolving forecast, and the balance of risks in making that assessment.

By targeting investments to identify root causes of the challenges in a community, public–private partnerships can better help capital find successful strategies at the early stages of the development process. This can help establish the appropriate funding infrastructure to set community-focused projects on a course for long-term investment. As President John Williams said in inaugurating this conference in 2024, this event is about investing in solutions that lead to long-term partnerships and sustainable success. It means addressing root causes, and also the longer-term outlook for the community. Investments that focus on jobs, housing, schools, infrastructure, and the like are critical.

This brings us to why we are gathered today at the Federal Reserve Bank of New York. In one part of this building, staff are working every day to help implement monetary policy, help ensure smooth financial markets, and promote a strong economy. But we can't achieve a strong economy without strong communities. Core to the Fed's mission, the Federal Reserve System's Community Development function can help. I applaud the Federal Reserve Bank of New York for bringing attention to the untapped potential of low- and moderate-income communities all across these beautiful, vast, diverse, and entrepreneurial United States. There's lots more we can do together.
[Опущено 11 из 15 абзацев.]
Ссылка: https://www.federalreserve.gov/newsevents/speech/barr20261118a.htm

### 2026-11-18 — FOMC minutes — «Minutes of the Federal Open Market Committee, October 27-28, 2026»
Minutes of the Federal Open Market Committee

October 27–28, 2026
A joint meeting of the Federal Open Market Committee and the Board of Governors of the Federal Reserve System was held in the offices of the Board of Governors on Tuesday, October 27, 2026, at 9:30 a.m. and continued on Wednesday, October 28, 2026, at 9:00 a.m.

Staff Review and Policymakers' Discussion of Financial Stability
The staff presented an assessment of financial stability vulnerabilities. The staff's presentation used a range of tail scenarios to illustrate how a decline in asset prices could amplify economic shocks, with investors and fund managers being forced to sell assets to deleverage and to meet redemptions, respectively. The staff noted that asset sales by return-sensitive investment vehicles such as hedge funds, bond mutual funds, and target date funds could, in very severe scenarios, be substantial enough to impair market functioning.

The staff also highlighted the rapid growth of debt associated with the artificial intelligence (AI) buildout, noting that off-balance-sheet leasing commitments and circular financing arrangements among AI-related firms could amplify losses if returns on AI investment were to disappoint.

Overall, the staff judged that current vulnerabilities could amplify shocks somewhat more than usual, with elevated asset valuations and leverage at hedge funds representing the most salient vulnerabilities, while strong bank and household balance sheets provided an important buffer against more severe outcomes.

In their discussion of financial stability, almost all participants commented on risks associated with a scenario in which the returns on AI investment turned out to be disappointing to investors. Many participants commented on the potential consequences of an AI-related asset price revaluation should it occur. Most participants observed that AI-related debt had grown rapidly and that much of this growth had taken place through complex and opaque financing structures. A few participants remarked that AI-related exposures were becoming increasingly concentrated among a small number of firms.

Several participants noted that the staff's assessment was that the financial system remained resilient, with the banking sector well capitalized and able to withstand losses under the severe scenarios considered. However, several participants cautioned that past experience suggested that banking system vulnerabilities could emerge rapidly even after seemingly reassuring initial assessments. Several participants expressed concerns that the existing data available to bank supervisors may not fully capture banks' indirect exposure through nonbank financial institutions, including credit lines to private credit funds and other complex linkages.
[Опущено 126 из 133 абзацев; полный текст — по ссылке.]
Ссылка: https://www.federalreserve.gov/monetarypolicy/fomcminutes20261028.htm

### 2026-11-19 — Речь — Vice Chair Philip N. Jefferson — «Monetary Policy amid Frequent and Complex Shocks»
Thank you, Nigel, for that kind introduction, and thank you to the Central Bank of Brazil and International Monetary Fund for hosting this important conference. It is an honor to be here with my fellow panelists. Today, I will briefly discuss issues that are critical for central bankers around the world—that is, how to assess and confront economic shocks. I discussed these issues in more depth in a speech earlier this year at Stanford University.

As a monetary policymaker in the United States, I must consider whether and how shocks impact both sides of our dual mandate—maximum employment and stable prices. When a shock moves the output gap and inflation in the same direction, our objectives are aligned, and policy actions taken to address one also support the other. When a shock pushes them in opposite directions, there is a tradeoff. The recent rise in oil prices tied to the conflict in the Middle East is an example of the latter. An energy price shock can push up inflation while weighing on real incomes and demand. The appropriate response depends on the relative costs of missing each objective and the balance of risks. When the recent energy price shock occurred, inflation in the U.S. was already above our 2 percent target. If inflation expectations risk becoming unanchored, a stronger reaction to inflation is warranted. If price pressures are contained, it may be prudent to prioritize downside risks to employment.

Shocks that affect both aggregate supply and aggregated demand but with differential timing are especially challenging for monetary policymakers. The rapid adoption of artificial intelligence (AI) represents such a shock. Business adoption of AI has risen considerably over the past two years. On the demand side, optimism about the technology has been boosting business investment in data centers, advanced computing equipment, and related products. On the supply side, AI is likely to automate some tasks and augment others, which could raise productivity and, in turn, the growth rate of potential output. Currently, the AI buildout is exerting upward pressure on demand and inflation. In the future, advancements in productivity could exert downward pressure on inflation while continuing to support growth. Labor market effects are relevant as well. AI could cause some job displacement, a meaningful challenge for affected households. Like many technological breakthroughs of the past, however, AI could lead to the creation of new jobs and new firms that we have not yet imagined.

Shocks do not arrive in a vacuum. Energy, trade, and AI shocks are all unfolding at once. My colleagues at the Fed and my peers around the world must weigh them simultaneously. Our task is to remain attentive to our respective mandates and to keep the stance of our policies appropriately calibrated to achieve those stated goals. For the U.S. economy, my goal is to restore price stability while maintaining a solid labor market. That outcome will help the economy grow according to its full potential.
[Опущено 2 из 6 абзацев.]
Ссылка: https://www.federalreserve.gov/newsevents/speech/jefferson20261119a.htm

### 2026-11-20 — Речь — Governor Christopher J. Waller — «Opening Remarks»
Thank you, Robin, and welcome, students and teachers, to the Federal Reserve Board.

We are gathered for the finals of the annual College Fed Challenge, a tradition begun 23 years ago under Chairman Alan Greenspan. The challenge is to prepare and present a monetary policy recommendation that will best promote the Federal Reserve's dual mandate of stable prices and maximum sustainable employment. Students on the seven teams that will compete today represent the University of California, Los Angeles; the University of Chicago; Cleveland State University; Harvard College; the University of Maryland, College Park; Pennsylvania State University; and St. Lawrence University.

A few weeks from now, my colleagues on the Federal Open Market Committee (FOMC) and I will be sitting at this same table, facing the same challenge you face today. Like you, we will be examining publicly available data on economic and financial conditions and will apply our understanding of how monetary policy influences those conditions to render our best judgment of the policy stance that best furthers the Fed's goals.

Crucial to that decision will be clearly explaining the Committee's actions and intentions to the public—the same task that you will face later this morning, when you present your recommendations to our judges. As I hope you have learned, clear communication is essential because monetary policy works to a considerable extent by influencing the public's view of current and future economic and financial conditions.

Monetary policy has evolved since this competition began in 2003. At that time, the FOMC relied on a single tool to influence financial conditions and the broader economy—it set a target for the federal funds rate. In the years since, the Committee expanded its toolkit with unconventional policy tools.

In an important way, the competition you will engage in today is very much like what the FOMC does at its meetings. On December 8, my 18 FOMC colleagues and I will each present our view of the economic outlook, and on December 9, our view of the proper stance of monetary policy. Before we express those views to the public, we communicate with each other, presenting evidence, testing hypotheses, and making arguments that will ultimately help us arrive at a consensus that is summarized in our postmeeting statement. Every monetary policy speech I give has its origins in this room, in the argument I make here, and the extent to which that argument holds up to what I hear from my colleagues. When I engage in the essential task of explaining monetary policy to the public, I am really doing the same thing that I do here at FOMC meetings. And very much what you will do today. Present the evidence. Make an argument. Persuade.
[Опущено 5 из 11 абзацев.]
Ссылка: https://www.federalreserve.gov/newsevents/speech/waller20261120a.htm

### 2026-11-20 — Речь — Governor Lisa D. Cook — «The U.S. Economy in Global Context»
Thank you, Governor Costa, for that kind introduction and for the invitation to deliver this keynote address and to participate in the 29th Annual Conference of the Central Bank of Chile today. It is a distinct privilege to be back in Santiago. I first came to Chile between my second and third years as a Ph.D. student at Berkeley after completing a summer as an intern at the World Bank. I was on a quest to determine whether economic growth in Latin America or in another region of the world would be the subject of my dissertation. It piqued my interest in inflation targeting, a sound fiscal framework, and now, of course, how to think about the economic forces reshaping the global economy. I am grateful for the chance to continue to learn from your experience and to share some of my own thinking.

I want to begin by acknowledging a fact that may seem obvious but is easy to overlook in the day-to-day work of setting monetary policy: The U.S. economy does not sit in isolation. As a member of the Federal Reserve Board of Governors, my mandate is domestic—to promote maximum employment and price stability in the United States. But achieving that mandate requires that I pay careful attention to global developments, including economic and financial developments in Chile and across Latin America. The forces reconfiguring your economies are, in many cases, identical to the forces reconfiguring ours, even if they arrive on our respective shores somewhat differently.

U.S. Economic Outlook
Overall economic growth in the U.S. is strong—and accelerating. The labor market remains solid, and, of great concern to me, inflation is well above the Fed's 2 percent target and has been for 67 months. I will start my forecast, as I typically do, with the price-stability side of our dual mandate, because, given the current state of the economy, this is my focus. Then, I will give my views on the path of monetary policy. One theme I want to emphasize is that waiting to act when a policy adjustment is required has a cost.

Inflation
Inflation, as measured by the personal consumption expenditures (PCE) price index, has exceeded the 2 percent target described in our framework for nearly six years. Based on U.S. inflation data released last week, it is estimated that the 12-month change in the PCE price index was 3.8 percent in October. The 12-month change in core prices—which exclude volatile food and energy costs—was 3.2 percent in October. The core measure underscores that, while energy is a significant contributor to inflation, the sources of price pressure facing American families are increasingly varied.

Inflation soared in 2021 and 2022 because of supply disruptions and surging demand following the reopening of the U.S. and economies around the world as the global pandemic abated. The Fed, much like other central banks, responded by aggressively raising interest rates to fight inflation. I supported those actions as soon as I joined the Fed. From the middle of 2022 until the early part of last year, inflation moved down and appeared to be on a sustainable path back toward the 2 percent objective. However, a series of economic shocks over the past 18 months—including significant changes to trade policy, geopolitical developments, and massive investment in technological infrastructure—partially reversed that progress. Annual inflation in the U.S. has been steadily above 3 percent for much of this year, and, thus far, there is little evidence inflation is declining. In fact, the most recent inflation release showed that prices are rising briskly in a very broad range of categories—including airfare, appliances, furniture, hotels, and restaurants, to name a few.

Monetary Policy
This leads to the path of U.S. monetary policy. The Federal Open Market Committee in September raised the target range for the federal funds rate to 3-3/4 to 4 percent to support a timelier return to the 2 percent objective. I supported that decision. At the most recent meeting, in October, the Committee voted to hold the policy rate steady. I dissented from that decision. I preferred to raise the target range another 1/4 percentage point. Two main reasons informed my decision to dissent.

First, in my view, financial conditions are too accommodative at a time when inflation remains stubbornly above target, with no clear signs of disinflation in train. The current stance of policy does not appear to be curtailing the AI buildout, and equity prices continue to support consumer spending. As a result, holding our policy rate steady will lead to a positive and widening output gap and increasing inflationary pressure. Indeed, we are seeing elevated inflation in a broad swath of goods and services. I see the act of holding the rate steady as much a monetary policy action as the act of increasing the rate.

Second, my vote reflected the urgency I feel to tackle inflation. Inflation has been above target for more than five and a half years, and every additional day poses greater risk that price- and wage-setters will adjust their inflation expectations upward. Furthermore, waiting longer to implement rate increases risks getting behind the curve. If we fall behind, additional and larger rate increases may be required later to catch up, which could increase stress on our financial system and have unnecessarily damaging effects on American households.

I have previously discussed my growing concern about the direction of inflation in several speeches this year. I have called inflation unacceptably high. This remains my view. I have articulated my frustration that inflation has moved in the wrong direction as a series of shocks stacked upon each other. In addition, I noted that the extended time inflation had exceeded our target was an important part of my calculation. In a different environment, the Committee could afford to be patient, but I continue to believe that in this economic climate we do not have that luxury. I am skeptical that September's single 1/4 point rate increase will be enough to change the path of inflation. The number and magnitude of future adjustments should be informed by observations of the economy's reaction to our policy actions. The inflation data received since the September rate increase, including reports last week, fail to provide me with sufficient evidence that inflation is returning to a sustainable path.

Conclusion
Allow me to close where I began. The forces I have described today—geopolitical conflict, shifting trade relationships, and the buildout of AI—extend beyond national borders and weigh on the minds of monetary policymakers, including those in the U.S. and here in Chile. In terms of my view of U.S. policy, there is an overriding issue we must confront: Inflation has been above our target for far too long. I take great encouragement from the resilience of the labor market and the American economy—and the promise of the technologies now reshaping it. This promise will be best supported if we restore stable prices on which sustainable growth depends. Delivering on both sides of the dual mandate is the task before the Federal Reserve, and I am committed to seeing it through.

Thank you for your time today, and thank you for the warm welcome back to Santiago.
[Опущено 16 из 27 абзацев; разделы: «Geopolitics and Trade», «The Global AI Buildout», «Labor market and output».]
Ссылка: https://www.federalreserve.gov/newsevents/speech/cook20261120a.htm

### FOMC
Заседаний за неделю не было. Следующее: 2026-12-08/09 (решение 2026-12-09 14:00 ET, см. calendar_usa.md у мастера).

## 5. Пропущенные / устаревшие данные
- Устаревших рядов нет.
- Источников с ошибками нет.

