package history

import (
	"slices"
	"time"

	"laundry/internal/domain"
)

type AreaCounts map[string]map[domain.Kind]Counts

type Counts struct {
	Idle, Total int
	Endings     *Endings // nil for legacy or synthetic samples
}

// Endings are cumulative estimates frozen at the sampling instant.
type Endings struct{ Within10, Within30, Unknown int }

// Selected applies the same all-rooms coverage rule as the history query.
func Selected(rooms []domain.Room, ids []string, kind string, at time.Time) Counts {
	var selected []domain.Room
	for _, room := range rooms {
		if len(ids) == 0 || slices.Contains(ids, room.ID) {
			selected = append(selected, room)
		}
	}
	areas := Observe(selected, at)
	if len(areas) != len(selected) || (len(ids) > 0 && len(selected) != len(ids)) {
		return Counts{}
	}
	result := Counts{Endings: &Endings{}}
	for _, kinds := range areas {
		for k, c := range kinds {
			if kind != All && string(k) != kind {
				continue
			}
			result.Total += c.Total
			result.Idle += c.Idle
			result.Endings.Within10 += c.Endings.Within10
			result.Endings.Within30 += c.Endings.Within30
			result.Endings.Unknown += c.Endings.Unknown
		}
	}
	return result
}

func Observe(rooms []domain.Room, at time.Time) AreaCounts {
	counts := make(AreaCounts)
roomsLoop:
	for _, room := range rooms {
		if room.Incomplete || len(room.Machines) == 0 {
			continue
		}
		kinds := make(map[domain.Kind]Counts)
		for _, m := range room.Machines {
			if m.Stale || m.Operation == domain.Unknown {
				continue roomsLoop
			}
			c := kinds[m.Kind]
			c.add(m, at.Unix())
			kinds[m.Kind] = c
		}
		counts[room.ID] = kinds
	}
	return counts
}

func (c *Counts) add(m domain.Machine, at int64) {
	if c.Endings == nil {
		c.Endings = new(Endings)
	}
	c.Total++
	if m.Reservation == domain.Reserved {
		return
	}
	switch m.Operation {
	case domain.Idle:
		c.Idle++
	case domain.Running:
		if m.Reservation == domain.Unspecified || m.EstimatedEnd == nil || *m.EstimatedEnd <= at {
			c.Endings.Unknown++
			return
		}
		seconds := *m.EstimatedEnd - at
		if seconds <= 10*60 {
			c.Endings.Within10++
		}
		if seconds <= 30*60 {
			c.Endings.Within30++
		}
	}
}
