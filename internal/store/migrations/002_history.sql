-- Campus bindings are rebuilt on startup. Keep samples independently of that cascade.
CREATE TABLE history_samples (
  school TEXT NOT NULL,
  building TEXT NOT NULL,
  slot INTEGER NOT NULL,
  sampled_at INTEGER NOT NULL,
  kind TEXT NOT NULL CHECK (kind IN ('washer','dryer','shoe_washer','other')),
  idle INTEGER NOT NULL CHECK (idle BETWEEN 0 AND total),
  total INTEGER NOT NULL CHECK (total > 0),
  PRIMARY KEY (school, building, slot, kind)
) STRICT, WITHOUT ROWID;

CREATE INDEX history_expiry ON history_samples (sampled_at);
