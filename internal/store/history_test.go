package store

import (
	"database/sql"
	"path/filepath"
	"testing"
	"time"

	"laundry/internal/config"
	"laundry/internal/domain"
	"laundry/internal/history"
	"laundry/internal/provider/mock"
)

func TestHistoryMigrationAndRestart(t *testing.T) {
	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "history.db")
	old, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := old.Exec(initialSQL + "PRAGMA user_version=1;"); err != nil {
		t.Fatal(err)
	}
	old.Close()
	schools, err := config.Load("../../configs/demo")
	if err != nil {
		t.Fatal(err)
	}
	other := schools[0]
	other.ID = "other"
	schools = append(schools, other)
	db, err := Open(path, schools)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().Truncate(10 * time.Minute)
	src := domain.Source{School: "scu", Provider: "mock", Point: "south"}
	items, _ := mock.Provider{}.Fetch(ctx, src.Point)
	items[0].Reservation = domain.Reserved
	if err := db.Replace(ctx, src, items, now); err != nil {
		t.Fatal(err)
	}
	record := func(at time.Time) {
		t.Helper()
		if err := db.RecordCurrent(ctx, "scu", "ja-1", at, 10*time.Minute, time.Minute); err != nil {
			t.Fatal(err)
		}
	}
	record(now)
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	db, err = Open(path, schools)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	items[0].Reservation = domain.Unspecified
	if err := db.Replace(ctx, src, items, now); err != nil {
		t.Fatal(err)
	}
	record(now.Add(20 * time.Second)) // duplicate slot
	record(now.Add(10 * time.Minute)) // stale
	items[0].Operation = domain.Unknown
	if err := db.Replace(ctx, src, items, now.Add(20*time.Minute)); err != nil {
		t.Fatal(err)
	}
	record(now.Add(20 * time.Minute))
	items[0].Operation = domain.Idle
	if err := db.Replace(ctx, src, items, now.Add(30*time.Minute)); err != nil {
		t.Fatal(err)
	}
	if err := db.MarkFailed(ctx, src); err != nil {
		t.Fatal(err)
	}
	record(now.Add(30 * time.Minute))
	for kind, counts := range map[string]history.Counts{
		"all": {Idle: 4, Total: 12}, "washer": {Idle: 2, Total: 7}, "dryer": {Idle: 1, Total: 3}, "shoe_washer": {Idle: 1, Total: 2},
	} {
		rows, err := db.History(ctx, "scu", "ja-1", kind, now)
		if err != nil || len(rows) != 1 || rows[0].Idle != counts.Idle || rows[0].Total != counts.Total || !rows[0].At.Equal(now) {
			t.Fatalf("%s samples: %+v %v", kind, rows, err)
		}
	}
	if rows, err := db.History(ctx, "other", "ja-1", "all", now); err != nil || len(rows) != 0 {
		t.Fatalf("other school: %+v %v", rows, err)
	}
	if err := db.PruneHistory(ctx, now.Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	if rows, err := db.History(ctx, "scu", "ja-1", "all", now); err != nil || len(rows) != 0 {
		t.Fatalf("not pruned: %+v %v", rows, err)
	}
}

func TestEndingWindowsFreezeAtObservation(t *testing.T) {
	ctx := t.Context()
	schools, err := config.Load("../../configs/demo")
	if err != nil {
		t.Fatal(err)
	}
	db, err := Open(":memory:", schools)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	at := time.Now().Truncate(time.Minute)
	items, _ := mock.Provider{}.Fetch(ctx, "south")
	src := domain.Source{School: "scu", Provider: "mock", Point: "south"}
	end := func(minutes int) *time.Time { v := at.Add(time.Duration(minutes) * time.Minute); return &v }
	items[1].EstimatedEnd = end(10)
	items[3].EstimatedEnd = end(2) // reserved
	items[4].EstimatedEnd = end(30)
	items[6].EstimatedEnd = end(0) // elapsed
	items[8].EstimatedEnd = nil
	items[10].Reservation = domain.Unspecified
	record := func(now time.Time) {
		t.Helper()
		if err := db.Replace(ctx, src, items, now); err != nil {
			t.Fatal(err)
		}
		if err := db.RecordCurrent(ctx, "scu", "ja-1", now, time.Minute, time.Minute); err != nil {
			t.Fatal(err)
		}
	}
	record(at)
	items[1].EstimatedEnd = end(35)
	items[4].EstimatedEnd = end(6)
	record(at.Add(time.Minute))
	for _, tc := range []struct {
		minute     int
		room, kind string
		want       history.Endings
	}{
		{0, "ja-1-f1", "washer", history.Endings{Within10: 1, Within30: 2}},
		{1, "ja-1-f1", "washer", history.Endings{Within10: 1, Within30: 1}},
		{0, "ja-1-f1", "dryer", history.Endings{Unknown: 1}},
		{0, "ja-1-f3", "washer", history.Endings{Unknown: 1}},
		{0, "ja-1-f3", "dryer", history.Endings{Unknown: 1}},
		{0, "", "all", history.Endings{Within10: 1, Within30: 2, Unknown: 3}},
	} {
		var rooms []string
		if tc.room != "" {
			rooms = append(rooms, tc.room)
		}
		rows, err := db.History(ctx, "scu", "ja-1", tc.kind, at, rooms...)
		if err != nil || len(rows) != 2 || rows[tc.minute].Endings == nil || *rows[tc.minute].Endings != tc.want {
			t.Fatalf("%+v: got %+v, %v", tc, rows, err)
		}
	}
}
