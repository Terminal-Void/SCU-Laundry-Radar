package store

import (
	"database/sql"
	"path/filepath"
	"testing"
	"time"

	"laundry/internal/config"
	"laundry/internal/domain"
	"laundry/internal/history"
)

func TestMixedOperatorsAndPartialCoverage(t *testing.T) {
	ctx := t.Context()
	building := config.Building{ID: "b", Name: "B", Rooms: []config.Room{
		{ID: "a", Name: "A", Sources: []config.Binding{
			{Provider: "first", Point: "1", Operator: "Blue"},
			{Provider: "second", Point: "1", Operator: "Red"},
		}},
		{ID: "b", Name: "B", Sources: []config.Binding{{Provider: "second", Point: "2"}}},
	}}
	schools := []config.School{{ID: "s", Name: "S", Campuses: []config.Campus{{ID: "c", Name: "C", Buildings: []config.Building{building}}}}}
	db, err := Open(":memory:", schools)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	at := time.Now().Truncate(time.Hour)
	const step = 10 * time.Minute
	first := domain.Source{School: "s", Provider: "first", Point: "1"}
	second := domain.Source{School: "s", Provider: "second", Point: "1"}
	third := domain.Source{School: "s", Provider: "second", Point: "2"}
	for _, src := range []domain.Source{first, second, third} {
		m := domain.Observation{ExternalID: "1", Name: "01", Kind: domain.Washer, Operation: domain.Idle, Reservation: domain.Open}
		if src == second {
			m.Kind, m.Operation = domain.Dryer, domain.Running
		}
		if err := db.Replace(ctx, src, []domain.Observation{m}, at); err != nil {
			t.Fatal(err)
		}
	}
	rooms, err := db.Rooms(ctx, "s", "b", at, time.Hour)
	if err != nil || len(rooms) != 2 || len(rooms[0].Machines) != 2 {
		t.Fatalf("mixed rooms: %+v %v", rooms, err)
	}
	x, y := rooms[0].Machines[0], rooms[0].Machines[1]
	if x.ID == y.ID || x.Operator != "Blue" || y.Operator != "Red" {
		t.Fatalf("identities: %+v, %+v", x, y)
	}
	if err := db.RecordCurrent(ctx, "s", "b", at, step, time.Hour); err != nil {
		t.Fatal(err)
	}
	if err := db.MarkFailed(ctx, first); err != nil {
		t.Fatal(err)
	}
	if err := db.RecordCurrent(ctx, "s", "b", at.Add(step), step, time.Hour); err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		kind           string
		rooms          []string
		n, idle, total int
	}{
		{"all", nil, 1, 2, 3},
		{"all", []string{"a"}, 1, 1, 2},
		{"all", []string{"b"}, 2, 1, 1},
		{"washer", []string{"a", "b"}, 1, 2, 2},
		{"dryer", []string{"b", "a"}, 1, 0, 1},
		{"dryer", []string{"b"}, 0, 0, 0},
	} {
		live := history.Selected(rooms, tt.rooms, tt.kind, at)
		if live.Idle != tt.idle || live.Total != tt.total {
			t.Errorf("%+v: live counts %+v", tt, live)
		}
		samples, err := db.History(ctx, "s", "b", tt.kind, at, tt.rooms...)
		if err != nil || len(samples) != tt.n || tt.n > 0 && (samples[0].Idle != tt.idle || samples[0].Total != tt.total) {
			t.Errorf("%+v: got %+v %v", tt, samples, err)
		}
	}
	rooms[0].Incomplete = true
	if history.Selected(rooms, nil, "washer", at).Total != 0 || history.Selected(rooms, []string{"b"}, "washer", at).Total != 1 {
		t.Fatal("incomplete rooms must suppress only affected scopes")
	}
}

func TestV2TotalsRemainBuildingOnly(t *testing.T) {
	path := filepath.Join(t.TempDir(), "legacy.db")
	old, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := old.Exec(initialSQL + historySQL + `PRAGMA user_version=2;
		INSERT INTO history_samples VALUES ('scu','ja-1',1200,1210,'washer',3,7);`); err != nil {
		t.Fatal(err)
	}
	old.Close()
	schools, err := config.Load("../../configs/demo")
	if err != nil {
		t.Fatal(err)
	}
	db, err := Open(path, schools)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	at := time.Unix(1200, 0)
	counts := history.AreaCounts{"ja-1-f1": {domain.Washer: {Idle: 1, Total: 2}}, "ja-1-f3": {domain.Washer: {Idle: 1, Total: 1}}}
	if err := db.RecordCounts(t.Context(), "scu", "ja-1", at.Add(10*time.Minute), 10*time.Minute, counts); err != nil {
		t.Fatal(err)
	}
	whole, err := db.History(t.Context(), "scu", "ja-1", "all", at)
	if err != nil || len(whole) != 2 || whole[0].Total != 7 || whole[1].Total != 3 {
		t.Fatalf("whole: %+v %v", whole, err)
	}
	var estimates int
	if err := db.db.QueryRow(`SELECT count(ending_10m)+count(ending_30m)+count(ending_unknown) FROM history_samples`).Scan(&estimates); err != nil || estimates != 0 {
		t.Fatalf("legacy and synthetic samples should have no estimates: %d %v", estimates, err)
	}
	area, err := db.History(t.Context(), "scu", "ja-1", "all", at, "ja-1-f1")
	if err != nil || len(area) != 1 || area[0].Total != 2 {
		t.Fatalf("area: %+v %v", area, err)
	}
	counts["ja-1-f1"][domain.Washer] = history.Counts{Idle: 1, Total: 2, Endings: &history.Endings{Within30: 1}}
	at = at.Add(20 * time.Minute)
	if err := db.RecordCounts(t.Context(), "scu", "ja-1", at, time.Minute, counts); err != nil {
		t.Fatal(err)
	}
	whole, err = db.History(t.Context(), "scu", "ja-1", "all", at)
	if err != nil || len(whole) != 1 || whole[0].Endings != nil {
		t.Fatalf("partial ending coverage was treated as complete: %+v, %v", whole, err)
	}
}
