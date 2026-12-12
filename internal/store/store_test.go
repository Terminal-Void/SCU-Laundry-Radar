package store

import (
	"path/filepath"
	"testing"
	"time"

	"laundry/internal/config"
	"laundry/internal/domain"
)

func TestAtomicReplacementAndExpiry(t *testing.T) {
	ctx := t.Context()
	schools, err := config.Load("../../configs/demo")
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "test.db")
	s, err := Open(path, schools)
	if err != nil {
		t.Fatal(err)
	}
	src := domain.Source{School: "scu", Provider: "mock", Point: "south"}
	now := time.Unix(1700000000, 0)
	first := domain.Observation{ExternalID: "a", Group: "1", Name: "1", Kind: domain.Washer, Operation: domain.Idle, Reservation: domain.Unspecified}
	second := first
	second.ExternalID = "b"
	second.Group = "3"
	valid := []domain.Observation{first, second}
	if err := s.Replace(ctx, src, valid, now); err != nil {
		t.Fatal(err)
	}
	read := func(at time.Time) domain.Machine {
		t.Helper()
		rooms, err := s.Rooms(ctx, "scu", "ja-1", at, time.Minute)
		if err != nil || len(rooms) != 2 || len(rooms[0].Machines) != 1 || len(rooms[1].Machines) != 1 {
			t.Fatalf("%+v, %v", rooms, err)
		}
		return rooms[0].Machines[0]
	}
	initial := read(now)
	if initial.Stale || !read(now.Add(time.Minute)).Stale {
		t.Fatal("wrong validity window")
	}
	for _, bad := range [][]domain.Observation{nil, {first}, {first, second, first}} {
		if err := s.Replace(ctx, src, bad, now.Add(time.Second)); err == nil {
			t.Fatalf("accepted %v", bad)
		}
		if got := read(now); got != initial {
			t.Fatalf("did not roll back: %+v", got)
		}
	}
	if err := s.MarkFailed(ctx, src); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	s, err = Open(path, schools)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if got := read(now); !got.Stale || got.ObservedAt != now.Unix() {
		t.Fatalf("failed snapshot after restart: %+v", got)
	}
	if err := s.Replace(ctx, src, valid, now.Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	if got := read(now.Add(time.Second)); got.Stale || got.ID != initial.ID {
		t.Fatalf("recovery: %+v", got)
	}
}

func TestMultipleSchoolsAndProviders(t *testing.T) {
	ctx := t.Context()
	var schools []config.School
	for _, school := range []string{"a", "b"} {
		room := config.Room{ID: "r", Name: "r", Sources: []config.Binding{{Provider: "first", Point: "1"}, {Provider: "second", Point: "1"}}}
		building := config.Building{ID: "b", Name: "b", Rooms: []config.Room{room}}
		campus := config.Campus{ID: "c", Name: "c", Buildings: []config.Building{building}}
		schools = append(schools, config.School{ID: school, Name: school, Campuses: []config.Campus{campus}})
	}
	s, err := Open(":memory:", schools)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	now := time.Now()
	for _, school := range schools {
		for _, p := range []string{"first", "second"} {
			src := domain.Source{School: school.ID, Provider: p, Point: "1"}
			m := domain.Observation{ExternalID: "1", Name: school.ID + p, Kind: domain.Washer, Operation: domain.Idle, Reservation: domain.Unspecified}
			if err := s.Replace(ctx, src, []domain.Observation{m}, now); err != nil {
				t.Fatal(err)
			}
		}
	}
	for _, sc := range schools {
		r, err := s.Rooms(ctx, sc.ID, "b", now, time.Minute)
		if err != nil || len(r) != 1 || len(r[0].Machines) != 2 || r[0].Machines[0].Name != sc.ID+"first" || r[0].Machines[1].Name != sc.ID+"second" {
			t.Fatalf("school %s: %+v, %v", sc.ID, r, err)
		}
	}
}
