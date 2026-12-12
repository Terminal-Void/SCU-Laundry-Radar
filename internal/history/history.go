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

var beijing = time.FixedZone("CST", 8*3600)

func ValidKind(kind string) bool {
	switch kind {
	case All, string(domain.Washer), string(domain.Dryer), string(domain.ShoeWasher), string(domain.Other):
		return true
	}
	return false
}

type Counts struct{ Idle, Total int }

type Sample struct {
	At time.Time
	Counts
}

type Stats struct {
	Samples   int      `json:"samples"`
	Days      int      `json:"days"`
	MeanIdle  *float64 `json:"meanIdle"`
	IdleShare *float64 `json:"idleShare"`
	Chance    *float64 `json:"chance"`
}

type Hour struct {
	At int64 `json:"at"`
	Stats
}

type Report struct {
	Recent  [24]Hour     `json:"recent"`
	Week    [7][24]Stats `json:"week"`
	Outlook [4]Hour      `json:"outlook"`
	Samples int          `json:"samples"`
	LastAt  int64        `json:"lastAt"`
	MinDays int          `json:"minDays"`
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
	result := Stats{Samples: b.n, Days: len(b.dates)}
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
	now = now.In(beijing)
	current := now.Truncate(time.Hour)
	start := current.Add(-23 * time.Hour)
	today := current.Add(-time.Duration(current.Hour()) * time.Hour)
	var recent, previous [24]bucket
	var week [7][24]bucket
	r := Report{MinDays: MinDays}
	for _, s := range samples {
		if s.Total <= 0 || s.Idle < 0 || s.Idle > s.Total || s.At.After(now) || s.At.Before(now.Add(-Window)) {
			continue
		}
		at := s.At.In(beijing)
		day := at.Add(8*time.Hour).Unix() / 86400
		r.Samples++
		r.LastAt = max(r.LastAt, at.Unix())
		week[(int(at.Weekday())+6)%7][at.Hour()].add(s, day)
		if !at.Before(start) {
			recent[at.Sub(start)/time.Hour].add(s, day)
		}
		// Today's partial hour must not influence the historical comparison.
		if at.Before(today) {
			previous[at.Hour()].add(s, day)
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
	for i := range r.Outlook {
		at := current.Add(time.Duration(i) * time.Hour)
		r.Outlook[i] = Hour{at.Unix(), previous[at.Hour()].stats()}
	}
	return r
}
