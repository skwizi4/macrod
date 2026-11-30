-- 0016: failed fetches in a row since the last success. The source alert
-- needs two (a job that runs on weekdays only fails once on Monday morning
-- and is already more than a day past its Friday success).
ALTER TABLE fetch_state ADD COLUMN failures INTEGER NOT NULL DEFAULT 0;
UPDATE fetch_state SET failures = 1 WHERE last_error IS NOT NULL;
