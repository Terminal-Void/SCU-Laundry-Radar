package history

import (
	"testing"
	"time"
)

func TestHourBoundariesAndMissingSamples(t *testing.T) {
	// Monday 00:10 in Beijing, still Sunday on a UTC server.
	now := time.Date(2026, 12, 13, 16, 10, 0, 0, time.UTC)
	r := Aggregate([]Sample{
		{now, Counts{Total: 5}},
		{now.Add(-20 * time.Minute), Counts{Idle: 2, Total: 4}},
		{now.Add(-30 * time.Minute), Counts{Idle: 1, Total: 1}},
		{now.Add(-Window - time.Second), Counts{Idle: 1, Total: 1}},
		{now.Add(time.Second), Counts{Idle: 1, Total: 1}},
		{now, Counts{Idle: 3, Total: 1}},
	}, now)
	if r.Samples != 3 || r.LastAt != now.Unix() || r.Week[0][0].Samples != 1 || r.Week[6][23].Samples != 2 {
		t.Fatalf("bad window or timezone: %d %d", r.Samples, r.LastAt)
	}
	if r.Recent[21].MeanIdle != nil || *r.Recent[23].MeanIdle != 0 || *r.Recent[22].MeanIdle != 1.5 || *r.Recent[22].IdleShare != .75 {
		t.Fatalf("unexpected recent stats: %+v", r.Recent[21:])
	}
}

func TestChanceIsNotDeviceShare(t *testing.T) {
	now := time.Date(2026, 12, 12, 23, 45, 0, 0, Beijing)
	samples := []Sample{{now, Counts{Total: 10}}}
	for i := range 4 {
		samples = append(samples, Sample{now.AddDate(0, 0, -1).Add(-time.Duration(i) * 10 * time.Minute), Counts{Idle: 1, Total: 10}})
	}
	r := Aggregate(samples, now)
	if h := r.Outlook[0]; h.Days != 1 || h.Samples != 4 || h.Chance != nil {
		t.Fatalf("same-day repeats or today's reading counted: %+v", h)
	}
	for _, d := range []int{2, 3} {
		samples = append(samples, Sample{now.AddDate(0, 0, -d), Counts{Total: 10}})
	}
	r = Aggregate(samples, now)
	if h := r.Outlook[0]; h.Chance == nil || *h.Chance != 4.0/6 || *h.MeanIdle != 4.0/6 || *h.IdleShare != .4/6 || h.Days != 3 {
		t.Fatalf("wrong chance: %+v", h)
	}
	if time.Unix(r.Outlook[1].At, 0).In(Beijing).Hour() != 0 || r.Outlook[1].Chance != nil {
		t.Fatal("outlook did not wrap midnight")
	}
}

func TestWeekdayOutlookExcludesTodayAndWrapsToMonday(t *testing.T) {
	now := time.Date(2026, 12, 13, 15, 45, 0, 0, time.UTC) // Sunday 23:45 in Beijing.
	samples := []Sample{
		{now, Counts{Idle: 10, Total: 10}},
		{now.Add(-24 * time.Hour), Counts{Total: 10}},
		{now.Add(-23 * time.Hour), Counts{Idle: 10, Total: 10}}, // Today's 00:45 is excluded.
		{now.Add(-47 * time.Hour), Counts{Total: 10}},
	}
	for week := 1; week <= 3; week++ {
		sunday := now.AddDate(0, 0, -7*week)
		samples = append(samples, Sample{sunday, Counts{Idle: 2, Total: 10}}, Sample{sunday.Add(time.Hour), Counts{Idle: 6, Total: 10}})
	}
	r := Aggregate(samples, now)
	for i, want := range []float64{2, 6} {
		h := r.WeekdayOutlook[i]
		if h.At != r.Outlook[i].At || h.Days != 3 || *h.MeanIdle != want || *r.Outlook[i].MeanIdle != want*3/4 {
			t.Fatalf("hour %d: weekday %+v, all %+v", i, h, r.Outlook[i])
		}
	}
	if r.WeekdayOutlook[2].MeanIdle != nil || r.Week[6][23].Samples != 4 {
		t.Fatal("missing hours must stay empty; the heatmap should include today")
	}
}

func TestForecastUsesMatchingWeeksWithEqualWeight(t *testing.T) {
	now := time.Date(2026, 12, 13, 23, 40, 0, 0, Beijing)
	before := Counts{Idle: 1, Total: 6, Endings: &Endings{Within10: 1, Within30: 3}}
	var samples []Sample
	add := func(at time.Time, c Counts, after10, after30 int) {
		samples = append(samples, Sample{at, c}, Sample{at.Add(10 * time.Minute), Counts{Idle: after10, Total: 6}}, Sample{at.Add(30 * time.Minute), Counts{Idle: after30, Total: 6}})
	}
	add(now.AddDate(0, 0, -7), before, 0, 4)
	add(now.AddDate(0, 0, -7).Add(time.Minute), before, 2, 6)
	add(now.AddDate(0, 0, -14), before, 2, 4)
	add(now.AddDate(0, 0, -1), before, 6, 6) // Wrong weekday.
	add(now.AddDate(0, 0, -21).Add(-time.Hour), before, 6, 6)
	add(now.AddDate(0, 0, -21).Add(time.Minute), Counts{Idle: 1, Total: 6, Endings: &Endings{Within10: 1, Within30: 3, Unknown: 1}}, 6, 6)
	add(now.AddDate(0, 0, -21).Add(2*time.Minute), Counts{Idle: 1, Total: 6, Endings: &Endings{Within10: 2, Within30: 4}}, 6, 6)
	add(now.AddDate(0, 0, -21).Add(3*time.Minute), Counts{Idle: 1, Total: 7, Endings: before.Endings}, 6, 6)
	if rows := Aggregate(samples, now).Forecasts; len(rows) != 0 {
		t.Fatalf("only two matching weeks: %+v", rows)
	}
	add(now.AddDate(0, 0, -21), before, 3, 0)
	rows := Aggregate(samples, now).Forecasts
	want := []Forecast{
		{Minutes: 10, Total: 6, Idle: 1, Ending: 1, Weeks: 3, MeanIdle: 2},
		{Minutes: 30, Total: 6, Idle: 1, Ending: 3, Weeks: 3, MeanIdle: 3},
	}
	if len(rows) != len(want) || rows[0] != want[0] || rows[1] != want[1] {
		t.Fatalf("wrong weekly average: %+v", rows)
	}
}

func TestForecastMatchesUnknownEndingsAsTheirOwnCondition(t *testing.T) {
	now := time.Date(2026, 12, 13, 23, 40, 0, 0, Beijing)
	var samples []Sample
	for week := 1; week <= 3; week++ {
		at := now.AddDate(0, 0, -7*week)
		before := Counts{Idle: 1, Total: 3, Endings: &Endings{Unknown: 1}}
		samples = append(samples,
			Sample{At: at, Counts: before},
			Sample{At: at.Add(10 * time.Minute), Counts: Counts{Idle: 2, Total: 3}},
			Sample{At: at.Add(30 * time.Minute), Counts: Counts{Idle: 2, Total: 3}},
		)
	}
	rows := Aggregate(samples, now).Forecasts
	if len(rows) != 2 || rows[0].Unknown != 1 || rows[1].Unknown != 1 || rows[0].Weeks != 3 {
		t.Fatalf("unknown-ending history was not matched: %+v", rows)
	}
}

func TestSameMeanDifferentAvailability(t *testing.T) {
	now := time.Date(2026, 12, 14, 8, 30, 0, 0, Beijing)
	week := Aggregate([]Sample{
		{now.Add(-70 * time.Minute), Counts{Idle: 1, Total: 2}},
		{now.Add(-60 * time.Minute), Counts{Idle: 1, Total: 2}},
		{now.Add(-10 * time.Minute), Counts{Total: 2}},
		{now, Counts{Idle: 2, Total: 2}},
	}, now).Week[0]
	for hour, available := range map[int]int{7: 2, 8: 1} {
		s := week[hour]
		if s.Samples != 2 || *s.IdleShare != .5 || s.Chance != nil || s.AvailableSamples != available {
			t.Fatalf("hour %d: %+v", hour, s)
		}
	}
}

func TestFollowUpsRequireActualLaterObservations(t *testing.T) {
	now := time.Date(2026, 12, 14, 0, 30, 0, 0, Beijing)
	full := Counts{Total: 2, Endings: &Endings{Within10: 1, Within30: 1}}
	rows := Aggregate([]Sample{
		{now.Add(-40 * time.Minute), full},
		{now.Add(-30 * time.Minute), full},
		{now.Add(-20 * time.Minute), Counts{Idle: 1, Total: 2}},
		{now.Add(-10 * time.Minute), Counts{Idle: 1, Total: 3}}, // capacity changed
		{now, Counts{Idle: 1, Total: 2}},
		{now.Add(-50 * time.Minute), Counts{Total: 2}}, // no estimate
		{now.Add(-90 * time.Minute), full},             // missing follow-ups
	}, now).FollowUps
	if len(rows) != 2 || rows[0] != (FollowUp{10, 2, 1}) || rows[1] != (FollowUp{30, 1, 1}) {
		t.Fatalf("unexpected follow-ups: %+v", rows)
	}
}
