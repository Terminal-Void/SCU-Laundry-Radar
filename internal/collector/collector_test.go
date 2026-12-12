package collector

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"laundry/internal/config"
	"laundry/internal/domain"
	"laundry/internal/provider/mock"
	"laundry/internal/store"
)

type monitoredProvider struct{ calls chan string }

func (p monitoredProvider) Fetch(ctx context.Context, point string) ([]domain.Observation, error) {
	p.calls <- point
	return mock.Provider{}.Fetch(ctx, point)
}

func TestSamplerWithoutReaders(t *testing.T) {
	schools, err := config.Load("../../configs/demo")
	if err != nil {
		t.Fatal(err)
	}
	db, err := store.Open(":memory:", schools)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	p := monitoredProvider{make(chan string, 8)}
	c, err := New(schools, map[string]Provider{"mock": p})
	if err != nil {
		t.Fatal(err)
	}
	c.RunSampler(t.Context(), db, 0)
	if len(p.calls) != 0 {
		t.Fatal("disabled sampler called provider")
	}
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() {
		defer close(done)
		c.RunSampler(ctx, db, 80*time.Millisecond)
	}()
	defer func() {
		cancel()
		select {
		case <-done:
		case <-time.After(2 * time.Second):
			t.Error("sampler did not stop")
		}
	}()
	deadline := time.After(3 * time.Second)
	for _, want := range []string{"south", "north", "east", "west"} {
		select {
		case got := <-p.calls:
			if got != want {
				t.Fatalf("got point %s, want %s", got, want)
			}
		case <-deadline:
			t.Fatal("no background refresh")
		}
	}
	rows, err := db.History(ctx, "scu", "ja-1", "all", time.Now().Add(-time.Hour))
	if err != nil || len(rows) == 0 || rows[0].Idle != 5 || rows[0].Total != 12 {
		t.Fatalf("background sample: %+v, %v", rows, err)
	}
	if err := c.Refresh(ctx, db, "scu", "ja-1"); err != nil || len(p.calls) != 0 {
		t.Fatalf("snapshot not shared: %v", err)
	}
}

type countedProvider struct{ calls atomic.Int32 }

func (p *countedProvider) Fetch(_ context.Context, point string) ([]domain.Observation, error) {
	p.calls.Add(1)
	return []domain.Observation{{ExternalID: "1", Name: "01", Group: "1", Kind: domain.Washer, Operation: domain.Idle, Reservation: domain.Unspecified}}, nil
}

func TestConcurrentReadersSharePoint(t *testing.T) {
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
	defer db.Close()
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
