package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"laundry/internal/domain"
	"laundry/internal/history"
)

var ErrInvalidScope = errors.New("unknown or duplicate room in building")

type AreaCounts map[string]map[domain.Kind]history.Counts

func (s *Store) RecordCurrent(ctx context.Context, school, building string, at time.Time, interval, ttl time.Duration) error {
	rooms, err := s.Rooms(ctx, school, building, at, ttl)
	if err != nil {
		return err
	}
	counts := make(AreaCounts)
	for _, room := range rooms {
		if room.Incomplete || len(room.Machines) == 0 {
			continue
		}
		counts[room.ID] = make(map[domain.Kind]history.Counts)
		for _, machine := range room.Machines {
			if machine.Stale || machine.Operation == domain.Unknown {
				delete(counts, room.ID)
				break
			}
			c := counts[room.ID][machine.Kind]
			c.Total++
			if machine.Operation == domain.Idle && machine.Reservation != domain.Reserved {
				c.Idle++
			}
			counts[room.ID][machine.Kind] = c
		}
	}
	return s.RecordCounts(ctx, school, building, at, interval, counts)
}

func (s *Store) RecordCounts(ctx context.Context, school, building string, at time.Time, interval time.Duration, counts AreaCounts) error {
	if len(counts) == 0 {
		return nil
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	slot := at.Truncate(interval).Unix()
	// Never combine readings taken at different times in one sampling slot.
	var exists bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM history_samples WHERE school=? AND building=? AND slot=?)`, school, building, slot).Scan(&exists); err != nil || exists {
		return err
	}
	for room, kinds := range counts {
		if room == "" {
			return ErrInvalidScope
		}
		for kind, c := range kinds {
			if _, err := tx.ExecContext(ctx, `INSERT INTO history_samples(school,building,room,slot,sampled_at,kind,idle,total)
				VALUES (?,?,?,?,?,?,?,?)`, school, building, room, slot, at.Unix(), kind, c.Idle, c.Total); err != nil {
				return err
			}
		}
	}
	return tx.Commit()
}

func (s *Store) PruneHistory(ctx context.Context, before time.Time) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM history_samples WHERE sampled_at < ?`, before.Unix())
	return err
}

func (s *Store) History(ctx context.Context, school, building, kind string, since time.Time, rooms ...string) ([]history.Sample, error) {
	selection, err := json.Marshal(rooms)
	if err != nil {
		return nil, err
	}
	var n, selected int
	if err := s.db.QueryRowContext(ctx, `SELECT count(*), count(*) FILTER (WHERE id IN (SELECT value FROM json_each(?)))
		FROM rooms WHERE school=? AND building=?`, string(selection), school, building).Scan(&n, &selected); err != nil {
		return nil, err
	}
	if n == 0 {
		return nil, sql.ErrNoRows
	}
	if selected != len(rooms) {
		return nil, ErrInvalidScope
	}
	whole := selected == 0
	if !whole {
		n = selected
	}
	// Check coverage across all kinds: a floor with no dryer is not an outage.
	// Pre-migration building totals (room='') must never count for a subset.
	rows, err := s.db.QueryContext(ctx, `SELECT sampled_at,
		SUM(idle) FILTER (WHERE ?='all' OR kind=?) AS available,
		SUM(total) FILTER (WHERE ?='all' OR kind=?) AS capacity
		FROM history_samples WHERE school=? AND building=? AND slot>=? AND sampled_at>=?
		AND ((? AND (room='' OR room IN (SELECT id FROM rooms WHERE school=? AND building=?)))
			OR room IN (SELECT value FROM json_each(?)))
		GROUP BY slot, sampled_at
		HAVING capacity>0 AND (COUNT(DISTINCT room)=? OR (? AND MAX(room)=''))
		ORDER BY slot`, kind, kind, kind, kind, school, building, since.Add(-time.Hour).Unix(), since.Unix(),
		whole, school, building, string(selection), n, whole)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var samples []history.Sample
	for rows.Next() {
		var at int64
		var sample history.Sample
		if err := rows.Scan(&at, &sample.Idle, &sample.Total); err != nil {
			return nil, err
		}
		sample.At = time.Unix(at, 0)
		samples = append(samples, sample)
	}
	return samples, rows.Err()
}
