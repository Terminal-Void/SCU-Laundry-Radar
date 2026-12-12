package collector

import (
	"context"
	"log/slog"
	"time"

	"laundry/internal/history"
	"laundry/internal/store"
)

// RunSampler spreads one pass over the interval. No background work overlaps,
// and a long pause (e.g. sleep) never queues a backlog of missed observations.
func (c *Collector) RunSampler(ctx context.Context, db *store.Store, interval time.Duration) {
	if interval <= 0 || len(c.order) == 0 {
		return
	}
	step := interval / time.Duration(len(c.order))
	var cleanup time.Time
	timer := time.NewTimer(0)
	defer timer.Stop()
	for i := 0; ; i = (i + 1) % len(c.order) {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
		}
		started := time.Now()
		if !started.Before(cleanup) {
			if err := db.PruneHistory(ctx, started.Add(-history.Window)); err != nil {
				slog.Warn("history cleanup failed", "error", err)
			}
			cleanup = started.Add(24 * time.Hour)
		}
		key := c.order[i]
		if err := c.sample(ctx, db, key, interval); err != nil && ctx.Err() == nil {
			slog.Warn("history sample failed", "school", key.school, "building", key.building, "error", err)
		}
		timer.Reset(max(0, step-time.Since(started)))
	}
}

func (c *Collector) sample(ctx context.Context, db *store.Store, key buildingKey, interval time.Duration) error {
	if err := c.Refresh(ctx, db, key.school, key.building); err != nil {
		return err
	}
	return db.RecordCurrent(ctx, key.school, key.building, time.Now(), interval, MaxAge)
}
