package collector

import (
	"context"
	"testing"
	"testing/synctest"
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
	synctest.Test(t, func(t *testing.T) {
		schools, err := config.Load("../../configs/demo")
		if err != nil {
			t.Fatal(err)
		}
		db, err := store.Open(":memory:", schools)
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()
		p := monitoredProvider{make(chan string, 12)}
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
		go func() { defer close(done); c.RunSampler(ctx, db, time.Minute) }()
		defer func() { cancel(); <-done }()
		for _, want := range []string{"south", "north", "east", "west", "south"} {
			if got := <-p.calls; got != want {
				t.Fatalf("got point %s, want %s", got, want)
			}
		}
		synctest.Wait()
		rows, err := db.History(ctx, "scu", "ja-1", "all", time.Now().Add(-time.Hour))
		if err != nil || len(rows) != 2 || rows[0].Idle != 5 || rows[0].Total != 12 || rows[1].At.Sub(rows[0].At) != time.Minute {
			t.Fatalf("background samples: %+v, %v", rows, err)
		}
		if err := c.Refresh(ctx, db, "scu", "ja-1"); err != nil || len(p.calls) != 0 {
			t.Fatalf("snapshot not shared: %v", err)
		}
	})
}
