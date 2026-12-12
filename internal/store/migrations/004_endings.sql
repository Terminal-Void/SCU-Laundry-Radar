-- Frozen at sample time. NULL denotes legacy or synthetic counts, not zero.
ALTER TABLE history_samples ADD COLUMN ending_10m INTEGER CHECK (ending_10m BETWEEN 0 AND total - idle);
ALTER TABLE history_samples ADD COLUMN ending_30m INTEGER CHECK (ending_30m BETWEEN ending_10m AND total - idle);
ALTER TABLE history_samples ADD COLUMN ending_unknown INTEGER CHECK (ending_unknown BETWEEN 0 AND total - idle - ending_30m);
