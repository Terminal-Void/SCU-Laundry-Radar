package collector

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"laundry/internal/config"
	"laundry/internal/domain"
	"laundry/internal/store"
)

type countedProvider struct{ calls atomic.Int32 }

func (p *countedProvider) Fetch(_ context.Context, point string) ([]domain.Observation, error) {
	p.calls.Add(1)
	return []domain.Observation{{ExternalID: "1", Name: "01", Group: "1", Kind: domain.Washer, Operation: domain.Idle, Reservation: domain.Unspecified}}, nil
}

func testCollector(t *testing.T) (*Collector, *store.Store, *countedProvider) {
	t.Helper()
	school := config.School{ID: "test", Name: "test", Campuses: []config.Campus{{ID: "c", Name: "C", Buildings: []config.Building{{
		ID: "b", Name: "B", Rooms: []config.Room{{ID: "r", Name: "R", Sources: []config.Binding{{Provider: "mock", Point: "1"}}}},
	}}}}}
	schools := []config.School{school}
	p := new(countedProvider)
	c, err := New(schools, map[string]Provider{"mock": p})
	if err != nil {
		t.Fatal(err)
	}
	db, err := store.Open(":memory:", schools)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return c, db, p
}

func TestConcurrentReadersSharePoint(t *testing.T) {
	c, db, p := testCollector(t)
	var wg sync.WaitGroup
	for range 16 {
		wg.Go(func() {
			if err := c.Refresh(t.Context(), db, "test", "b"); err != nil {
				t.Error(err)
			}
			rooms, err := db.Rooms(t.Context(), "test", "b", time.Now(), MaxAge)
			if err != nil || len(rooms) != 1 || rooms[0].Incomplete || len(rooms[0].Machines) != 1 {
				t.Errorf("rooms: %+v, %v", rooms, err)
			}
		})
	}
	wg.Wait()
	if p.calls.Load() != 1 {
		t.Fatalf("upstream calls: %d", p.calls.Load())
	}
}

func TestScheduledRefreshWaitsForMinuteBoundary(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		c, db, p := testCollector(t)
		key := c.order[0]
		start := time.Now()
		if err := c.sample(t.Context(), db, key, time.Minute); err != nil {
			t.Fatal(err)
		}
		time.Sleep(59 * time.Second)
		if err := c.Refresh(t.Context(), db, key.school, key.building); err != nil || p.calls.Load() != 1 || time.Since(start) != 59*time.Second {
			t.Fatalf("reader waited or bypassed cache: %v", err)
		}
		if err := c.sample(t.Context(), db, key, time.Minute); err != nil || p.calls.Load() != 2 || time.Since(start) != time.Minute {
			t.Fatalf("missed scheduled refresh: %v", err)
		}
	})
}
