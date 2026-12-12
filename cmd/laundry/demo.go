package main

import (
	"context"
	"errors"
	"math/rand/v2"
	"time"

	"laundry/internal/collector"
	"laundry/internal/config"
	"laundry/internal/domain"
	"laundry/internal/history"
	"laundry/internal/store"
)

func checkDemo(path string, schools []config.School) error {
	if path != ":memory:" {
		return errors.New("demo-history requires an in-memory database")
	}
	for _, school := range schools {
		sources, err := school.Sources()
		if err != nil {
			return err
		}
		for _, source := range sources {
			if source.Provider != "mock" {
				return errors.New("demo-history requires exclusively mock sources")
			}
		}
	}
	return nil
}

// The offline preview uses the configured fixture inventory, never real points.
func seedDemo(ctx context.Context, db *store.Store, c *collector.Collector, schools []config.School) error {
	rng := rand.New(rand.NewPCG(1, 2))
	end := time.Now().In(time.FixedZone("CST", 8*3600)).Truncate(time.Hour)
	for _, school := range schools {
		for _, campus := range school.Campuses {
			for _, b := range campus.Buildings {
				if err := c.Refresh(ctx, db, school.ID, b.ID); err != nil {
					return err
				}
				rooms, err := db.Rooms(ctx, school.ID, b.ID, time.Now(), collector.MaxAge)
				if err != nil {
					return err
				}
				if err := simulateHours(ctx, db, school.ID, b.ID, rooms, end, rng); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

func simulateHours(ctx context.Context, db *store.Store, school, building string, rooms []store.Room, end time.Time, rng *rand.Rand) error {
	for at := end.Add(-history.Window + time.Hour); at.Before(end); at = at.Add(time.Hour) {
		load := []int{12, 6, 3, 3, 3, 4, 8, 22, 45, 62, 52, 39, 55, 61, 39, 26, 29, 42, 58, 75, 87, 95, 80, 45}[at.Hour()]
		if (at.Weekday() == time.Saturday || at.Weekday() == time.Sunday) && at.Hour() >= 9 {
			load += 12
		}
		counts := make(store.AreaCounts)
		for _, room := range rooms {
			counts[room.ID] = make(map[domain.Kind]history.Counts)
			for _, m := range room.Machines {
				tally := counts[room.ID][m.Kind]
				tally.Total++
				if rng.IntN(100) >= load {
					tally.Idle++
				}
				counts[room.ID][m.Kind] = tally
			}
		}
		if err := db.RecordCounts(ctx, school, building, at, time.Hour, counts); err != nil {
			return err
		}
	}
	return nil
}
