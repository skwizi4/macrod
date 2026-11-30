-- 0018: the maturity wall of marketable Treasury debt (batch B22). One
-- snapshot per MSPD month end (record_date): the amount outstanding that
-- matures on each day, by class (bills, notes, bonds, tips, frn), summed
-- over CUSIPs. A level, kept as published; buckets are computed at export.
CREATE TABLE ust_maturities (
  record_date   DATE NOT NULL,
  maturity_date DATE NOT NULL,
  class         TEXT NOT NULL,
  amount_mn     REAL NOT NULL,
  fetched_at    TIMESTAMP NOT NULL,
  PRIMARY KEY (record_date, maturity_date, class)
);
