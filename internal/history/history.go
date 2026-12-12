// Package history aggregates one building and device selection at a time.
package history

import (
	"time"

	"laundry/internal/domain"
)

const (
	All     = "all"
	Window  = 28 * 24 * time.Hour
	MinDays = 3
)

var Beijing = time.FixedZone("CST", 8*3600)

func ValidKind(kind string) bool {
	switch kind {
	case All, string(domain.Washer), string(domain.Dryer), string(domain.ShoeWasher), string(domain.Other):
		return true
	}
	return false
}

type Sample struct {
	At time.Time
	Counts
}

type Stats struct {
	Samples          int      `json:"samples"`
	AvailableSamples int      `json:"availableSamples"`
	Days             int      `json:"days"`
	MeanIdle         *float64 `json:"meanIdle"`
	IdleShare        *float64 `json:"idleShare"`
	Chance           *float64 `json:"chance"`
}

type Hour struct {
	At int64 `json:"at"`
	Stats
}

type Report struct {
	Recent         [24]Hour     `json:"recent"`
	Week           [7][24]Stats `json:"week"`
	Outlook        [4]Hour      `json:"outlook"`
	WeekdayOutlook [4]Hour      `json:"weekdayOutlook"`
	Forecasts      []Forecast   `json:"forecasts,omitempty"`
	Samples        int          `json:"samples"`
	LastAt         int64        `json:"lastAt"`
	MinDays        int          `json:"minDays"`
	FollowUps      []FollowUp   `json:"followUps,omitempty"`
}

type bucket struct {
	n, idle, available int
	share              float64
	dates              map[int64]bool
}

func (b *bucket) add(s Sample, day int64) {
	if b.dates == nil {
		b.dates = make(map[int64]bool)
	}
	b.dates[day] = true
	b.n++
	b.idle += s.Idle
	b.share += float64(s.Idle) / float64(s.Total)
	if s.Idle > 0 {
		b.available++
	}
}

func (b bucket) stats() Stats {
	result := Stats{Samples: b.n, AvailableSamples: b.available, Days: len(b.dates)}
	if b.n > 0 {
		mean, share := float64(b.idle)/float64(b.n), b.share/float64(b.n)
		result.MeanIdle, result.IdleShare = &mean, &share
	}
	if result.Days >= MinDays {
		chance := float64(b.available) / float64(b.n)
		result.Chance = &chance
	}
	return result
}

func Aggregate(samples []Sample, now time.Time) Report {
	now = now.In(Beijing)
	current := now.Truncate(time.Hour)
	start := current.Add(-23 * time.Hour)
	today := current.Add(-time.Duration(current.Hour()) * time.Hour)
	var recent [24]bucket
	var previous, sameWeekday [4]bucket
	var targets [4]time.Time
	for i := range targets {
		targets[i] = current.Add(time.Duration(i) * time.Hour)
	}
	var week [7][24]bucket
	minutes := make(map[int64]Counts, len(samples))
	r := Report{MinDays: MinDays}
	for _, s := range samples {
		if s.Total <= 0 || s.Idle < 0 || s.Idle > s.Total || s.At.After(now) || s.At.Before(now.Add(-Window)) {
			continue
		}
		at := s.At.In(Beijing)
		minutes[at.Unix()/60] = s.Counts
		day := at.Add(8*time.Hour).Unix() / 86400
		r.Samples++
		r.LastAt = max(r.LastAt, at.Unix())
		week[(int(at.Weekday())+6)%7][at.Hour()].add(s, day)
		if !at.Before(start) {
			recent[at.Sub(start)/time.Hour].add(s, day)
		}
		// Each target hour has its own weekday when the selection spans midnight.
		i := (at.Hour() - current.Hour() + 24) % 24
		if at.Before(today) && i < len(targets) {
			previous[i].add(s, day)
			if at.Weekday() == targets[i].Weekday() {
				sameWeekday[i].add(s, day)
			}
		}
	}
	for i, b := range recent {
		r.Recent[i] = Hour{start.Add(time.Duration(i) * time.Hour).Unix(), b.stats()}
	}
	for d := range week {
		for h := range week[d] {
			r.Week[d][h] = week[d][h].stats()
		}
	}
	for i, at := range targets {
		r.Outlook[i] = Hour{at.Unix(), previous[i].stats()}
		r.WeekdayOutlook[i] = Hour{at.Unix(), sameWeekday[i].stats()}
	}
	r.FollowUps = followUps(minutes)
	r.Forecasts = forecasts(minutes, current)
	return r
}
