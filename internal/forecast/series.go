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

const featureCount = 13

type features struct {
	bias, idleShare                        float64
	ending10, ending10to30, unknownEnding  float64
	endingCoverage                         float64
	change5, change15                      float64
	daySin, dayCos, halfDaySin, halfDayCos float64
	weekend                                float64
}

func (f features) values() [featureCount]float64 {
	return [featureCount]float64{
		f.bias, f.idleShare, f.ending10, f.ending10to30, f.unknownEnding, f.endingCoverage,
		f.change5, f.change15, f.daySin, f.dayCos, f.halfDaySin, f.halfDayCos, f.weekend,
	}
}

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
	f := features{bias: 1, idleShare: float64(c.Idle) / n,
		change5: change(5), change15: change(15),
		daySin: math.Sin(phase), dayCos: math.Cos(phase),
		halfDaySin: math.Sin(2 * phase), halfDayCos: math.Cos(2 * phase), weekend: weekend}
	if e := c.Endings; e != nil {
		f.endingCoverage = 1
		f.ending10 = float64(e.Within10) / n
		f.ending10to30 = float64(e.Within30-e.Within10) / n
		f.unknownEnding = float64(e.Unknown) / n
	}
	return point{minute, c.Idle, f}
}

func validCounts(c history.Counts) bool {
	if c.Total <= 0 || c.Idle < 0 || c.Idle > c.Total {
		return false
	}
	e := c.Endings
	return e == nil || e.Within10 >= 0 && e.Within10 <= e.Within30 && e.Within30 <= c.Total-c.Idle && e.Unknown >= 0 && e.Unknown <= c.Total-c.Idle-e.Within30
}

func inputs(samples []history.Sample, now time.Time, total int, window time.Duration) series {
	s := make(series, min(len(samples), int(window/time.Minute)+1))
	start := now.Add(-window)
	for _, sample := range samples {
		if sample.Total == total && validCounts(sample.Counts) && !sample.At.Before(start) && !sample.At.After(now) {
			s[sample.At.Unix()/60] = sample.Counts
		}
	}
	return s
}

func (s series) origins() []point {
	minutes := make([]int64, 0, len(s))
	for minute, counts := range s {
		if validCounts(counts) {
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
