-- 0017: consensus forecasts of macro releases (batch B0, D31). The Forex
-- Factory weekly feed is the consensus of record: its forecast is a
-- snapshot taken before the release and frozen once the release time has
-- passed. Nasdaq's economic calendar is the fallback and the history, and
-- the actual value of releases we have no series for (PMI). Not written
-- to observations: no metrics, no z (D2).
CREATE TABLE consensus (
  source         TEXT NOT NULL,      -- ff | nasdaq
  area           TEXT NOT NULL,      -- ff: currency (USD, EUR); nasdaq: country (United States, Germany)
  title          TEXT NOT NULL,      -- as the source writes it
  scheduled_at   TIMESTAMP NOT NULL, -- UTC, whole seconds
  impact         TEXT NOT NULL DEFAULT '',
  forecast       TEXT NOT NULL DEFAULT '',
  previous       TEXT NOT NULL DEFAULT '',
  actual         TEXT NOT NULL DEFAULT '',
  forecast_value REAL,
  actual_value   REAL,
  unit           TEXT NOT NULL DEFAULT '',
  first_seen     TIMESTAMP NOT NULL,
  last_seen      TIMESTAMP NOT NULL,
  PRIMARY KEY (source, area, title, scheduled_at)
);
CREATE INDEX consensus_time ON consensus (scheduled_at);
