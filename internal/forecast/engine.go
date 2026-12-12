package forecast

import (
	"slices"
	"strings"
	"sync"
	"time"

	"laundry/internal/history"
)

// Engine keeps just the fitted coefficients and scores for the current
// ten-minute interval. Its zero value is ready for use by concurrent readers.
type Engine struct {
	mu     sync.Mutex
	cutoff int64
	models map[modelKey][]model
}

type modelKey struct {
	school, building, rooms, kind string
	total                         int
	busy                          bool
}

func (e *Engine) Predict(school, building, kind string, rooms []string, samples []history.Sample, now time.Time, live history.Counts) *Outlook {
	if live.Total <= 0 || live.Idle < 0 || !usable(live) {
		return nil
	}
	ids := slices.Clone(rooms)
	slices.Sort(ids)
	key := modelKey{school, building, strings.Join(ids, ","), kind, live.Total, live.Idle*2 < live.Total}
	cutoff := now.Unix() / 60 / refitEvery * refitEvery
	e.mu.Lock()
	if e.models == nil || cutoff > e.cutoff {
		e.cutoff, e.models = cutoff, make(map[modelKey][]model)
	}
	models := e.models[key]
	sameWindow := e.cutoff == cutoff
	e.mu.Unlock()
	if sameWindow && models != nil {
		// Re-read both lags even when the coefficients are cached.
		s := inputs(samples, now, live.Total, 16*time.Minute)
		return s.predict(models, now, live)
	}
	s := inputs(samples, now, live.Total, history.Window)
	models = s.train(cutoff, live)
	e.mu.Lock()
	if e.cutoff == cutoff && len(e.models) < 512 {
		e.models[key] = models
	}
	e.mu.Unlock()
	return s.predict(models, now, live)
}
