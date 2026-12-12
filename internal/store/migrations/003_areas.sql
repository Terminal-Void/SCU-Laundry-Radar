ALTER TABLE room_sources ADD COLUMN operator TEXT NOT NULL DEFAULT '';

-- Only old, indivisible building totals use an empty room ID.
ALTER TABLE history_samples RENAME TO building_history;
CREATE TABLE history_samples (
  school TEXT NOT NULL,
  building TEXT NOT NULL,
  room TEXT NOT NULL,
  slot INTEGER NOT NULL,
  sampled_at INTEGER NOT NULL,
  kind TEXT NOT NULL CHECK (kind IN ('washer','dryer','shoe_washer','other')),
  idle INTEGER NOT NULL CHECK (idle BETWEEN 0 AND total),
  total INTEGER NOT NULL CHECK (total > 0),
  PRIMARY KEY (school, building, slot, room, kind)
) STRICT, WITHOUT ROWID;
INSERT INTO history_samples (school,building,room,slot,sampled_at,kind,idle,total)
  SELECT school,building,'',slot,sampled_at,kind,idle,total FROM building_history;
DROP TABLE building_history;
CREATE INDEX history_expiry ON history_samples (sampled_at);

-- Old cached provider groups used raw codes. Refresh them before counting.
UPDATE sources SET failed=1 WHERE observed_at IS NOT NULL;
