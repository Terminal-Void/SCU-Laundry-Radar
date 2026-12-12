package collector

import (
	"context"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"laundry/internal/config"
	"laundry/internal/domain"
	"laundry/internal/store"
)

// Provider returns one complete point. Adapters must reject incomplete pages.
type Provider interface {
	Fetch(ctx context.Context, point string) ([]domain.Observation, error)
}

const Interval = time.Minute
const MaxAge = 90 * time.Second

type buildingKey struct{ school, building string }

type pointJob struct {
	src      domain.Source
	provider Provider
	mu       sync.Mutex
	next     time.Time
	delay    time.Duration
}

type Collector struct {
	buildings map[buildingKey][]*pointJob
	order     []buildingKey
}

func New(schools []config.School, providers map[string]Provider) (*Collector, error) {
	c := &Collector{buildings: make(map[buildingKey][]*pointJob)}
	for _, school := range schools {
		sources, err := school.Sources()
		if err != nil {
			return nil, err
		}
		jobs := make(map[domain.Source]*pointJob)
		for _, src := range sources {
			if providers[src.Provider] == nil {
				return nil, fmt.Errorf("provider %q not registered", src.Provider)
			}
			jobs[src] = &pointJob{src: src, provider: providers[src.Provider]}
		}
		for _, campus := range school.Campuses {
			for _, building := range campus.Buildings {
				key := buildingKey{school.ID, building.ID}
				c.order = append(c.order, key)
				seen := map[domain.Source]bool{}
				for _, room := range building.Rooms {
					for _, binding := range room.Sources {
						src := domain.Source{School: school.ID, Provider: binding.Provider, Point: binding.Point}
						if !seen[src] {
							c.buildings[key] = append(c.buildings[key], jobs[src])
							seen[src] = true
						}
					}
				}
			}
		}
	}
	return c, nil
}

func (c *Collector) Refresh(ctx context.Context, db *store.Store, school, building string) error {
	for _, job := range c.buildings[buildingKey{school, building}] {
		if err := job.refresh(ctx, db); err != nil {
			return err
		}
	}
	return nil
}

func (j *pointJob) refresh(ctx context.Context, db *store.Store) error {
	// Requests for rooms sharing this point wait for the same bounded fetch.
	j.mu.Lock()
	defer j.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return err
	}
	if time.Now().Before(j.next) {
		return nil
	}
	request, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	items, err := j.provider.Fetch(request, j.src.Point)
	if err == nil {
		err = db.Replace(request, j.src, items, time.Now())
	}
	if err == nil {
		j.delay = 0
		j.next = time.Now().Add(Interval)
		return nil
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	slog.Warn("collection failed", "source", j.src, "error", err)
	j.delay = min(10*Interval, max(Interval, 2*j.delay))
	if err := db.MarkFailed(ctx, j.src); err != nil {
		return err
	}
	j.next = time.Now().Add(j.delay)
	return nil
}
