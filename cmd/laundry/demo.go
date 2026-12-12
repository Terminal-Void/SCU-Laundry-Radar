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

func simulateHours(ctx context.Context, db *store.Store, school, building string, rooms []domain.Room, end time.Time, rng *rand.Rand) error {
	starts := demoStarts(rooms)
	for at := end.Add(-history.Window + time.Hour); at.Before(end); at = at.Add(time.Hour) {
		load := []int{12, 6, 3, 3, 3, 4, 8, 22, 45, 62, 52, 39, 55, 61, 39, 26, 29, 42, 58, 75, 87, 95, 80, 45}[at.Hour()]
		if (at.Weekday() == time.Saturday || at.Weekday() == time.Sunday) && at.Hour() >= 9 {
			load += 12
		}
		counts := make(history.AreaCounts)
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
		// Replay the fixture's range of possible countdowns in the preceding weeks.
		// Leave the most recent 24 hours to the hourly load simulation above.
		if !at.Before(end.Add(-24 * time.Hour)) {
			continue
		}
		for i, start := range starts {
			base := at.Add(time.Duration(i+1) * time.Minute)
			if err := db.RecordCounts(ctx, school, building, base, time.Minute, start); err != nil {
				return err
			}
			for _, delay := range []int{10, 30} {
				after := base.Add(time.Duration(delay) * time.Minute)
				if err := db.RecordCounts(ctx, school, building, after, time.Minute, demoOutcome(start, delay, load, rng)); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

// Stagger finishes across running machines so each room and kind sees both
// quiet and busy windows. Only the mock inventory is used, never real readings.
func demoStarts(rooms []domain.Room) []history.AreaCounts {
	var starts []history.AreaCounts
	// Start at minutes 1..10 so neither follow-up can overwrite a start.
	for later := 0; later < 10; later++ {
		var snapshot []domain.Room
		running := 0
		for _, room := range rooms {
			simulated := domain.Room{ID: room.ID}
			for _, m := range room.Machines {
				if m.Operation == domain.Running && m.Reservation != domain.Reserved && m.EstimatedEnd != nil {
					running++
					end := int64(45 * 60)
					if running < later {
						end = 5 * 60
					} else if running == later {
						end = 20 * 60
					}
					m.EstimatedEnd = &end
				}
				simulated.Machines = append(simulated.Machines, m)
			}
			snapshot = append(snapshot, simulated)
		}
		starts = append(starts, history.Observe(snapshot, time.Unix(0, 0)))
		if later > running || running == 0 {
			break
		}
	}
	return starts
}

func demoOutcome(start history.AreaCounts, minutes, load int, rng *rand.Rand) history.AreaCounts {
	out := make(history.AreaCounts)
	for room, kinds := range start {
		out[room] = make(map[domain.Kind]history.Counts)
		for kind, before := range kinds {
			ending := before.Endings.Within10
			if minutes == 30 {
				ending = before.Endings.Within30
			}
			after := history.Counts{Total: before.Total}
			for range before.Idle + ending {
				if rng.IntN(100) >= load*minutes/60 {
					after.Idle++
				}
			}
			out[room][kind] = after
		}
	}
	return out
}
