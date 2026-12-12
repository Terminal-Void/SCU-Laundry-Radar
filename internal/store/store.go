package store

import (
	"context"
	"database/sql"
	_ "embed"
	"errors"
	"fmt"
	"strings"
	"time"

	"laundry/internal/config"
	"laundry/internal/domain"
	_ "modernc.org/sqlite"
)

//go:embed migrations/001_initial.sql
var initialSQL string

//go:embed migrations/002_history.sql
var historySQL string

//go:embed migrations/003_areas.sql
var areasSQL string

//go:embed migrations/004_endings.sql
var endingsSQL string

type Store struct{ db *sql.DB }

func Open(path string, schools []config.School) (*Store, error) {
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, err
	}
	// SQLite pragmas are connection-local. Keep a single connection for this small cache.
	db.SetMaxOpenConns(1)
	s := &Store{db}
	if err := s.init(schools); err != nil {
		db.Close()
		return nil, err
	}
	return s, nil
}

func (s *Store) Close() error { return s.db.Close() }

func (s *Store) init(schools []config.School) error {
	if _, err := s.db.Exec(`PRAGMA foreign_keys=ON; PRAGMA busy_timeout=5000; PRAGMA journal_mode=WAL;`); err != nil {
		return err
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var version int
	if err := tx.QueryRow(`PRAGMA user_version`).Scan(&version); err != nil {
		return err
	}
	migrations := []string{initialSQL, historySQL, areasSQL, endingsSQL}
	if version < 0 || version > len(migrations) {
		return fmt.Errorf("unsupported schema version %d", version)
	}
	for i := version; i < len(migrations); i++ {
		if _, err := tx.Exec(migrations[i] + fmt.Sprintf("PRAGMA user_version=%d;", i+1)); err != nil {
			return fmt.Errorf("migration %d: %w", i+1, err)
		}
	}
	// Rebuild directory bindings, not the last good observations, on config changes.
	if _, err := tx.Exec(`DELETE FROM campuses`); err != nil {
		return err
	}
	for _, sc := range schools {
		if err := syncSchool(tx, sc); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(`DELETE FROM sources WHERE NOT EXISTS (SELECT 1 FROM room_sources WHERE source=sources.id);
		DELETE FROM schools WHERE NOT EXISTS (SELECT 1 FROM campuses WHERE school=schools.id)`); err != nil {
		return err
	}
	return tx.Commit()
}

func syncSchool(tx *sql.Tx, sc config.School) error {
	if _, err := tx.Exec(`INSERT INTO schools VALUES (?,?) ON CONFLICT(id) DO UPDATE SET name=excluded.name`, sc.ID, sc.Name); err != nil {
		return err
	}
	for _, c := range sc.Campuses {
		if _, err := tx.Exec(`INSERT INTO campuses VALUES (?,?,?)`, sc.ID, c.ID, c.Name); err != nil {
			return err
		}
		for _, b := range c.Buildings {
			if _, err := tx.Exec(`INSERT INTO buildings VALUES (?,?,?,?)`, sc.ID, c.ID, b.ID, b.Name); err != nil {
				return err
			}
			for i, r := range b.Rooms {
				if _, err := tx.Exec(`INSERT INTO rooms VALUES (?,?,?,?,?)`, sc.ID, b.ID, r.ID, r.Name, i); err != nil {
					return err
				}
				for _, binding := range r.Sources {
					if _, err := tx.Exec(`INSERT INTO sources(school,provider,point) VALUES (?,?,?) ON CONFLICT DO NOTHING`, sc.ID, binding.Provider, binding.Point); err != nil {
						return err
					}
					if _, err := tx.Exec(`INSERT INTO room_sources(school,room,source,selector,operator) SELECT school,?,id,?,? FROM sources WHERE school=? AND provider=? AND point=?`, r.ID, binding.Group, binding.OperatorName(), sc.ID, binding.Provider, binding.Point); err != nil {
						return err
					}
				}
			}
		}
	}
	return nil
}

func (s *Store) MarkFailed(ctx context.Context, src domain.Source) error {
	_, err := s.db.ExecContext(ctx, `UPDATE sources SET failed=1 WHERE school=? AND provider=? AND point=?`, src.School, src.Provider, src.Point)
	return err
}

// Replace publishes a complete snapshot atomically. No partial pages or duplicate IDs.
func (s *Store) Replace(ctx context.Context, src domain.Source, items []domain.Observation, now time.Time) error {
	if len(items) == 0 {
		return errors.New("empty snapshot")
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var source int64
	err = tx.QueryRow(`UPDATE sources SET observed_at=?, failed=0 WHERE school=? AND provider=? AND point=? RETURNING id`, now.Unix(), src.School, src.Provider, src.Point).Scan(&source)
	if err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM machine_states WHERE machine IN (SELECT id FROM machines WHERE source=?)`, source); err != nil {
		return err
	}
	for _, m := range items {
		if strings.TrimSpace(m.ExternalID) == "" || strings.TrimSpace(m.Name) == "" {
			return errors.New("missing machine identity")
		}
		var id int64
		err = tx.QueryRow(`INSERT INTO machines(source,external_id,group_key,name,kind) VALUES (?,?,?,?,?)
			ON CONFLICT(source,external_id) DO UPDATE SET group_key=excluded.group_key,name=excluded.name,kind=excluded.kind RETURNING id`, source, m.ExternalID, m.Group, m.Name, m.Kind).Scan(&id)
		if err != nil {
			return err
		}
		var end *int64
		if m.EstimatedEnd != nil && m.Operation == domain.Running {
			value := m.EstimatedEnd.Unix()
			end = &value
		}
		if _, err := tx.Exec(`INSERT INTO machine_states VALUES (?,?,?,?)`, id, m.Operation, m.Reservation, end); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(`DELETE FROM machines WHERE source=? AND NOT EXISTS (SELECT 1 FROM machine_states WHERE machine=machines.id)`, source); err != nil {
		return err
	}
	var missing bool
	err = tx.QueryRow(`SELECT EXISTS(SELECT 1 FROM room_sources r WHERE r.source=? AND NOT EXISTS (
		SELECT 1 FROM machines m WHERE m.source=r.source AND (r.selector='' OR m.group_key=r.selector)))`, source).Scan(&missing)
	if err != nil {
		return err
	}
	if missing {
		return errors.New("snapshot missing a configured group")
	}
	return tx.Commit()
}
