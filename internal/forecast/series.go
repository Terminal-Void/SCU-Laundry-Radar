// Package forecast estimates available machines in one selected pool.
package forecast

import (
	"math"
	"slices"
	"time"

	"laundry/internal/history"
)

const day = 24 * 60

type point struct {
	minute int64
	idle   int
	x      features
}

type series map[int64]history.Counts

// Both live and historical features use only what was known at the origin.
// A missing lag contributes no change, never a fabricated zero-idle reading.
func (s series) point(minute int64, c history.Counts) point {
	n := float64(c.Total)
	change := func(lag int64) float64 {
		if past, ok := s[minute-lag]; ok {
			return float64(c.Idle-past.Idle) / n
		}
		return 0
	}
	local := time.Unix(minute*60, 0).In(history.Beijing)
	phase := 2 * math.Pi * float64(local.Hour()*60+local.Minute()) / day
	weekend := 0.0
	if local.Weekday() == time.Saturday || local.Weekday() == time.Sunday {
		weekend = 1
	}
	e := c.Endings
	return point{minute, c.Idle, features{
		1, float64(c.Idle) / n, float64(e.Within10) / n, float64(e.Within30-e.Within10) / n,
		change(5), change(15), math.Sin(phase), math.Cos(phase), math.Sin(2 * phase), math.Cos(2 * phase), weekend,
	}}
}

func usable(c history.Counts) bool {
	e := c.Endings
	return e != nil && e.Unknown == 0 && e.Within10 >= 0 && e.Within10 <= e.Within30 && e.Within30 <= c.Total-c.Idle
}

func inputs(samples []history.Sample, now time.Time, total int, window time.Duration) series {
	s := make(series, min(len(samples), int(window/time.Minute)+1))
	start := now.Add(-window)
	for _, sample := range samples {
		if sample.Total == total && sample.Idle >= 0 && sample.Idle <= total && !sample.At.Before(start) && !sample.At.After(now) {
			s[sample.At.Unix()/60] = sample.Counts
		}
	}
	return s
}

func (s series) origins() []point {
	minutes := make([]int64, 0, len(s))
	for minute, counts := range s {
		if usable(counts) {
			minutes = append(minutes, minute)
		}
	}
	slices.Sort(minutes)
	points := make([]point, len(minutes))
	for i, minute := range minutes {
		points[i] = s.point(minute, s[minute])
	}
	return points
}
