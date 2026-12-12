package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"laundry/internal/history"
)

var ErrInvalidScope = errors.New("unknown or duplicate room in building")

func (s *Store) RecordCurrent(ctx context.Context, school, building string, at time.Time, interval, ttl time.Duration) error {
	rooms, err := s.Rooms(ctx, school, building, at, ttl)
	if err != nil {
		return err
	}
	return s.RecordCounts(ctx, school, building, at, interval, history.Observe(rooms, at))
}

func (s *Store) RecordCounts(ctx context.Context, school, building string, at time.Time, interval time.Duration, counts history.AreaCounts) error {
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
			var near, later, unknown any
			if e := c.Endings; e != nil {
				near, later, unknown = e.Within10, e.Within30, e.Unknown
			}
			if _, err := tx.ExecContext(ctx, `INSERT INTO history_samples(school,building,room,slot,sampled_at,kind,idle,total,ending_10m,ending_30m,ending_unknown)
				VALUES (?,?,?,?,?,?,?,?,?,?,?)`, school, building, room, slot, at.Unix(), kind, c.Idle, c.Total, near, later, unknown); err != nil {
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
	rows, err := s.db.QueryContext(ctx, `WITH scoped AS (
		SELECT *, (?1='all' OR kind=?1) AS included
		FROM history_samples WHERE school=? AND building=? AND slot>=? AND sampled_at>=?
		AND ((? AND (room='' OR room IN (SELECT id FROM rooms WHERE school=? AND building=?)))
			OR room IN (SELECT value FROM json_each(?)))
		)
		SELECT sampled_at, SUM(idle) FILTER (WHERE included), SUM(total) FILTER (WHERE included) AS capacity,
		SUM(ending_10m) FILTER (WHERE included), SUM(ending_30m) FILTER (WHERE included),
		CASE WHEN COUNT(*) FILTER (WHERE included AND (ending_10m IS NULL OR ending_30m IS NULL OR ending_unknown IS NULL))=0
			THEN SUM(ending_unknown) FILTER (WHERE included) END
		FROM scoped
		GROUP BY slot, sampled_at
		HAVING capacity>0 AND (COUNT(DISTINCT room)=? OR (? AND MAX(room)=''))
		ORDER BY slot`, kind, school, building, since.Add(-time.Hour).Unix(), since.Unix(),
		whole, school, building, string(selection), n, whole)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var samples []history.Sample
	for rows.Next() {
		var at int64
		var sample history.Sample
		var near, later, unknown sql.Null[int]
		if err := rows.Scan(&at, &sample.Idle, &sample.Total, &near, &later, &unknown); err != nil {
			return nil, err
		}
		if near.Valid && later.Valid && unknown.Valid {
			sample.Endings = &history.Endings{Within10: near.V, Within30: later.V, Unknown: unknown.V}
		}
		sample.At = time.Unix(at, 0)
		samples = append(samples, sample)
	}
	return samples, rows.Err()
}
