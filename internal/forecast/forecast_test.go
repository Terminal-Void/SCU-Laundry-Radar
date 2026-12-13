package forecast

import (
	"math"
	"reflect"
	"slices"
	"sync"
	"testing"
	"time"

	"laundry/internal/history"
)

var now = time.Date(2026, 12, 13, 12, 0, 0, 0, time.UTC)

func predict(samples []history.Sample, now time.Time, live history.Counts) *Outlook {
	return new(Engine).Predict("s", "b", "all", nil, samples, now, live)
}

func sample(at time.Time, idle int) history.Sample {
	return history.Sample{At: at, Counts: history.Counts{Idle: idle, Total: 10}}
}

func start(at time.Time, idle, near, later int) history.Sample {
	s := sample(at, idle)
	s.Endings = &history.Endings{Within10: near, Within30: near + later}
	return s
}

func TestLearnFrozenEndingsAndScoreBothHorizons(t *testing.T) {
	var samples []history.Sample
	for hour := 1; hour <= 10*24; hour++ {
		at := now.Add(-time.Duration(hour) * time.Hour)
		near, later := hour%4, (hour/4)%4
		samples = append(samples, start(at, 2, near, later), sample(at.Add(10*time.Minute), 2+near), sample(at.Add(30*time.Minute), 2+near+later))
	}
	live := start(now, 2, 2, 3).Counts
	got := predict(samples, now, live)
	for i, want := range []float64{4, 7} {
		row := got.Rows[i]
		wantTraining := 240
		wantChecks := 168
		if row.Minutes == 30 {
			wantTraining = 479
			wantChecks = 232
		}
		if row.Training != wantTraining || row.Checks != wantChecks || row.Days < 7 || len(row.Scores) != 3 || row.Method == "unchanged" {
			t.Fatalf("incomplete replay: %+v", row)
		}
		if row.MeanIdle == nil || math.Abs(*row.MeanIdle-want) > .6 || row.Scores[1].MAE >= row.Scores[0].MAE {
			t.Fatalf("expected close to %v, got %+v", want, row)
		}
	}
	slices.Reverse(samples)
	if !reflect.DeepEqual(got, predict(samples, now, live)) {
		t.Fatal("rebuilding from the same observations changed the result")
	}
	live.Endings.Within10 = 0
	updated := predict(samples, now, live)
	if *updated.Rows[0].MeanIdle >= *got.Rows[0].MeanIdle-1 {
		t.Fatal("revised 10-minute ending estimate was ignored")
	}
}

func TestBacktestUsesMatureOutcomesAndSamePressure(t *testing.T) {
	// A dense burst spans two refits but none of its 30-minute outcomes
	// can be known at either boundary. Only the subsequent date can score.
	var samples []history.Sample
	for i := range minTraining - 1 {
		// Leave a gap after each outcome so it cannot pair with the next origin.
		at := now.Add(-time.Duration(200+2*i) * time.Hour)
		samples = append(samples, start(at, 2, 1, 0), sample(at.Add(30*time.Minute), 3))
	}
	for i := range 20 {
		at := now.Add(-48*time.Hour + time.Duration(i)*time.Minute)
		samples = append(samples, start(at, 2, 1, 0), sample(at.Add(30*time.Minute), 4))
	}
	for i := range 2 {
		at := now.Add(-time.Duration(24+2*i) * time.Hour)
		samples = append(samples, start(at, 2+i*3, 1, 0), sample(at.Add(30*time.Minute), 4))
	}
	row := predict(samples, now, start(now, 2, 1, 0).Counts).Rows[1]
	if row.Training != 81 || row.Checks != 1 || row.Days != 1 || row.Scores != nil || row.MeanIdle == nil {
		t.Fatalf("future labels, other pressure group, or premature scores: %+v", row)
	}
}

func TestPersistenceWinsAndChecksRequireDates(t *testing.T) {
	var samples []history.Sample
	for i := range 120 {
		at := now.Add(-time.Duration(200+i) * time.Hour)
		samples = append(samples, start(at, 5, 2, 0), sample(at.Add(10*time.Minute), 7))
	}
	live := start(now, 5, 2, 0).Counts
	for d := range 3 {
		for i := range 40 {
			at := now.Add(-time.Duration(24*(d+1))*time.Hour + time.Duration(i)*20*time.Minute)
			samples = append(samples, start(at, 5, 2, 0), sample(at.Add(10*time.Minute), 5))
		}
		row := predict(samples, now, live).Rows[0]
		if d == 0 && (row.Checks < minChecks || row.Days >= minDays || row.Scores != nil) {
			t.Fatalf("dense readings cannot replace distinct dates: %+v", row)
		}
		if d == 2 && (row.Method != "unchanged" || *row.MeanIdle != 5 || row.Scores[0].MAE != 0) {
			t.Fatalf("expected persistence after a change in behaviour: %+v", row)
		}
	}
}

func TestMissingUnknownAndChangedCapacity(t *testing.T) {
	live := start(now, 1, 1, 0).Counts
	for _, invalid := range []history.Counts{
		{}, {Total: 10},
		{Total: 10, Endings: &history.Endings{Within10: 2, Within30: 1}},
		{Total: 10, Endings: &history.Endings{Unknown: -1}},
		{Total: 10, Idle: 7, Endings: &history.Endings{Within30: 2, Unknown: 2}},
	} {
		if predict(nil, now, invalid) != nil {
			t.Fatal("unusable live state produced an estimate")
		}
	}
	uncertain := start(now, 1, 1, 0).Counts
	uncertain.Endings.Unknown = 1
	if got := predict(nil, now, uncertain); got == nil || got.Unknown != 1 {
		t.Fatalf("valid live counts with an unknown ending were rejected: %+v", got)
	}
	var samples []history.Sample
	for i := range 7 {
		at := now.Add(-time.Duration(i+1) * time.Hour)
		before, after := start(at, 1, 1, 0), sample(at.Add(10*time.Minute), 3)
		switch i {
		case 1:
			before.Endings.Unknown = 1
		case 2:
			before.Endings = nil
		case 3:
			after.Total++
		case 4:
			after.At = after.At.Add(time.Minute)
		case 5:
			before.At, after.At = now.Add(-history.Window-time.Minute), now.Add(-history.Window+9*time.Minute)
		case 6:
			before.At, after.At = now.Add(-9*time.Minute), now.Add(time.Minute)
		}
		samples = append(samples, before, after)
	}
	rows := predict(samples, now, live).Rows
	if rows[0].Training != 3 || rows[1].Training != 0 || rows[0].MeanIdle != nil || rows[1].MeanIdle != nil {
		t.Fatalf("invalid pairs included: %+v", rows)
	}
}

func TestUnknownAndLegacyEndingMetadataRemainUsable(t *testing.T) {
	var samples []history.Sample
	for i := range 100 {
		at := now.Add(-time.Duration(i+1) * time.Hour)
		before := start(at, 2, 1, 1)
		switch i % 3 {
		case 0:
			before.Endings.Unknown = 1
		case 1:
			before.Endings = nil
		}
		samples = append(samples, before, sample(at.Add(10*time.Minute), 3))
	}

	series := inputs(samples, now, 10, history.Window)
	origins := series.origins()
	var unknown, legacy int
	for _, p := range origins {
		if p.x.unknownEnding > 0 {
			unknown++
		}
		if p.x.endingCoverage == 0 {
			legacy++
		}
	}
	if len(origins) != 200 || unknown != 34 || legacy != 133 {
		t.Fatalf("ending uncertainty was not represented independently: origins=%d unknown=%d legacy=%d", len(origins), unknown, legacy)
	}

	live := start(now, 2, 1, 1).Counts
	live.Endings.Unknown = 1
	got := predict(samples, now, live)
	if got == nil || got.Rows[0].Training != 100 || got.Rows[0].MeanIdle == nil || got.Unknown != 1 {
		t.Fatalf("unknown and legacy samples did not support a prediction: %+v", got)
	}
}

func TestUnknownShareChangesPredictionWithCachedFit(t *testing.T) {
	var samples []history.Sample
	for i := range 120 {
		at := now.Add(-time.Duration(i+1) * time.Hour)
		before := start(at, 2, 0, 0)
		before.Endings.Unknown = i % 2 * 8
		// In this fixture half of the unknown machines become idle.
		samples = append(samples, before, sample(at.Add(10*time.Minute), 2+before.Endings.Unknown/2))
	}
	var engine Engine
	live := start(now, 2, 0, 0).Counts
	known := engine.Predict("s", "b", "washer", nil, samples, now, live).Rows[0]
	live.Endings.Unknown = 8
	unknown := engine.Predict("s", "b", "washer", nil, nil, now, live).Rows[0]
	if known.MeanIdle == nil || unknown.MeanIdle == nil || math.Abs(*known.MeanIdle-2) > .5 || math.Abs(*unknown.MeanIdle-6) > .5 {
		t.Fatalf("unknown share was not learned: known=%+v unknown=%+v", known, unknown)
	}
}

func TestRecencyAndCapacityBounds(t *testing.T) {
	x := features{bias: 1}
	uniform, recent := newRegression(0), newRegression(day)
	for _, r := range []*regression{uniform, recent} {
		r.observe(1, x, 1)
		r.observe(1+day, x, -1)
	}
	plain, ok := uniform.fit()
	weighted, ok2 := recent.fit()
	if !ok || !ok2 || plain[0] != 0 || math.Abs(weighted[0]+.2) > 1e-9 {
		t.Fatalf("unexpected ridge weights: %v, %v", plain[0], weighted[0])
	}
	if (coefficients{1}).predict(x, 5, 10) != 10 || (coefficients{-1}).predict(x, 5, 10) != 0 {
		t.Fatal("predictions outside the physical capacity")
	}
}

func TestEngineReusesModelButNotLivePrediction(t *testing.T) {
	var e Engine
	var samples []history.Sample
	for i := range 100 {
		at := now.Add(-time.Duration(i+1) * time.Hour)
		samples = append(samples, start(at, 2, i%5, 0), sample(at.Add(10*time.Minute), 2+i%5))
	}
	rooms := []string{"b", "a"}
	live := start(now, 2, 1, 0).Counts
	first := e.Predict("s", "b", "washer", rooms, samples, now, live)
	if first.Rows[0].Training != 100 || rooms[0] != "b" {
		t.Fatal("model was not fitted or changed caller's scope")
	}
	var wg sync.WaitGroup
	for i := range 12 {
		wg.Go(func() {
			later := now.Add(time.Minute)
			if i%2 == 0 {
				updated := start(later, 2, 4, 0).Counts
				got := e.Predict("s", "b", "washer", []string{"a", "b"}, nil, later, updated)
				if got.Rows[0].MeanIdle == nil || *got.Rows[0].MeanIdle <= *first.Rows[0].MeanIdle || got.At != later.Unix() {
					t.Error("updated live input did not use the same fit")
				}
			} else if e.Predict("s", "b", "washer", []string{"a"}, nil, later, live).Rows[0].MeanIdle != nil {
				t.Error("scope leaked into another prediction")
			}
		})
	}
	wg.Wait()
	if e.Predict("s", "b", "washer", rooms, nil, now.Add(10*time.Minute), live).Rows[0].MeanIdle != nil {
		t.Error("model not invalidated at next boundary")
	}
}

func BenchmarkFullWindow(b *testing.B) {
	samples := make([]history.Sample, 28*day)
	for i := range samples {
		samples[i] = start(now.Add(-time.Duration(i)*time.Minute), i%5, 1, 2)
	}
	b.Run("fit", func(b *testing.B) {
		for b.Loop() {
			predict(samples, now, samples[0].Counts)
		}
	})
	b.Run("reuse", func(b *testing.B) {
		var e Engine
		e.Predict("s", "b", "all", nil, samples, now, samples[0].Counts)
		for b.Loop() {
			e.Predict("s", "b", "all", nil, samples, now, samples[0].Counts)
		}
	})
}
