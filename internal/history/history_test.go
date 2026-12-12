package history

import (
	"testing"
	"time"
)

func TestHourBoundariesAndMissingSamples(t *testing.T) {
	// Monday 00:10 in Beijing, still Sunday on a UTC server.
	now := time.Date(2026, 12, 13, 16, 10, 0, 0, time.UTC)
	r := Aggregate([]Sample{
		{now, Counts{0, 5}},
		{now.Add(-20 * time.Minute), Counts{2, 4}},
		{now.Add(-30 * time.Minute), Counts{1, 1}},
		{now.Add(-Window - time.Second), Counts{1, 1}},
		{now.Add(time.Second), Counts{1, 1}},
		{now, Counts{3, 1}},
	}, now)
	if r.Samples != 3 || r.LastAt != now.Unix() || r.Week[0][0].Samples != 1 || r.Week[6][23].Samples != 2 {
		t.Fatalf("bad window or timezone: %d %d", r.Samples, r.LastAt)
	}
	if r.Recent[21].MeanIdle != nil || *r.Recent[23].MeanIdle != 0 || *r.Recent[22].MeanIdle != 1.5 || *r.Recent[22].IdleShare != .75 {
		t.Fatalf("unexpected recent stats: %+v", r.Recent[21:])
	}
}

func TestChanceIsNotDeviceShare(t *testing.T) {
	now := time.Date(2026, 12, 12, 23, 45, 0, 0, beijing)
	samples := []Sample{{now, Counts{0, 10}}}
	for i := range 4 {
		samples = append(samples, Sample{now.AddDate(0, 0, -1).Add(-time.Duration(i) * 10 * time.Minute), Counts{1, 10}})
	}
	r := Aggregate(samples, now)
	if h := r.Outlook[0]; h.Days != 1 || h.Samples != 4 || h.Chance != nil {
		t.Fatalf("same-day repeats or today's reading counted: %+v", h)
	}
	for _, d := range []int{2, 3} {
		samples = append(samples, Sample{now.AddDate(0, 0, -d), Counts{0, 10}})
	}
	r = Aggregate(samples, now)
	if h := r.Outlook[0]; h.Chance == nil || *h.Chance != 4.0/6 || *h.MeanIdle != 4.0/6 || *h.IdleShare != .4/6 || h.Days != 3 {
		t.Fatalf("wrong chance: %+v", h)
	}
	if time.Unix(r.Outlook[1].At, 0).In(beijing).Hour() != 0 || r.Outlook[1].Chance != nil {
		t.Fatal("outlook did not wrap midnight")
	}
}
