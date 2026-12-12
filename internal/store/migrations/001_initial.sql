CREATE TABLE schools (
  id TEXT PRIMARY KEY, name TEXT NOT NULL
) STRICT;
CREATE TABLE campuses (
  school TEXT NOT NULL REFERENCES schools ON DELETE CASCADE,
  id TEXT NOT NULL, name TEXT NOT NULL,
  PRIMARY KEY (school, id)
) STRICT;
CREATE TABLE buildings (
  school TEXT NOT NULL, campus TEXT NOT NULL, id TEXT NOT NULL, name TEXT NOT NULL,
  PRIMARY KEY (school, id),
  FOREIGN KEY (school, campus) REFERENCES campuses ON DELETE CASCADE
) STRICT;
CREATE TABLE rooms (
  school TEXT NOT NULL, building TEXT NOT NULL, id TEXT NOT NULL, name TEXT NOT NULL,
  sort_order INTEGER NOT NULL,
  PRIMARY KEY (school, id),
  FOREIGN KEY (school, building) REFERENCES buildings ON DELETE CASCADE
) STRICT;
CREATE TABLE sources (
  id INTEGER PRIMARY KEY,
  school TEXT NOT NULL REFERENCES schools ON DELETE CASCADE,
  provider TEXT NOT NULL, point TEXT NOT NULL,
  observed_at INTEGER, failed INTEGER NOT NULL DEFAULT 0 CHECK (failed IN (0,1)),
  UNIQUE (school, provider, point), UNIQUE (school, id)
) STRICT;
CREATE TABLE room_sources (
  school TEXT NOT NULL, room TEXT NOT NULL, source INTEGER NOT NULL,
  selector TEXT NOT NULL,
  PRIMARY KEY (source, selector),
  FOREIGN KEY (school, room) REFERENCES rooms ON DELETE CASCADE,
  FOREIGN KEY (school, source) REFERENCES sources (school,id) ON DELETE CASCADE
) STRICT;
CREATE TABLE machines (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  source INTEGER NOT NULL REFERENCES sources ON DELETE CASCADE,
  external_id TEXT NOT NULL, group_key TEXT NOT NULL, name TEXT NOT NULL,
  kind TEXT NOT NULL CHECK (kind IN ('washer','dryer','shoe_washer','other')),
  UNIQUE (source, external_id)
) STRICT;
CREATE TABLE machine_states (
  machine INTEGER PRIMARY KEY REFERENCES machines ON DELETE CASCADE,
  operation TEXT NOT NULL CHECK (operation IN ('idle','running','fault','offline','unknown')),
  reservation TEXT NOT NULL CHECK (reservation IN ('open','reserved','disabled','unknown')),
  estimated_end INTEGER
) STRICT;
