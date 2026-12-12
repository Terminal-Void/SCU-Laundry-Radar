package collector

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"laundry/internal/history"
	"laundry/internal/store"
)

const maxSamplingJobs = 3

// RunSampler spaces starts across the interval. A slow building cannot overlap
// itself, and a pause never schedules catch-up reads of the same snapshot.
func (c *Collector) RunSampler(ctx context.Context, db *store.Store, interval time.Duration) {
	if interval <= 0 || len(c.order) == 0 {
		return
	}
	step := interval / time.Duration(len(c.order))
	var cleanup time.Time
	var wg sync.WaitGroup
	defer wg.Wait()
	active := make([]sync.Mutex, len(c.order))
	slots := make(chan struct{}, maxSamplingJobs)
	timer := time.NewTimer(0)
	defer timer.Stop()
	for i := 0; ; i = (i + 1) % len(c.order) {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
		}
		now := time.Now()
		if !now.Before(cleanup) {
			if err := db.PruneHistory(ctx, now.Add(-history.Window)); err != nil && ctx.Err() == nil {
				slog.Warn("history cleanup failed", "error", err)
			}
			cleanup = now.Add(time.Hour)
		}
		select {
		case <-ctx.Done():
			return
		case slots <- struct{}{}:
		}
		timer.Reset(step)
		if !active[i].TryLock() {
			<-slots
			continue
		}
		key := c.order[i]
		wg.Go(func() {
			defer func() { active[i].Unlock(); <-slots }()
			if err := c.sample(ctx, db, key, interval); err != nil && ctx.Err() == nil {
				slog.Warn("history sample failed", "school", key.school, "building", key.building, "error", err)
			}
		})
	}
}

func (c *Collector) sample(ctx context.Context, db *store.Store, key buildingKey, interval time.Duration) error {
	if err := c.refresh(ctx, db, key, fetchTimeout); err != nil {
		return err
	}
	return db.RecordCurrent(ctx, key.school, key.building, time.Now(), interval, MaxAge)
}
