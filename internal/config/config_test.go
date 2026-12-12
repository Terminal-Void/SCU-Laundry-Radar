package config

import "testing"

func TestSCUDirectory(t *testing.T) {
	schools, err := Load("../../configs/schools")
	if err != nil {
		t.Fatal(err)
	}
	for _, school := range schools {
		if school.ID != "scu" {
			continue
		}
		sources, err := school.Sources()
		if err != nil || len(sources) != 57 || len(school.Campuses) != 3 {
			t.Fatalf("SCU sources: %d, %v", len(sources), err)
		}
		for _, src := range sources {
			if src.Provider != "haile" {
				t.Fatalf("unexpected source: %+v", src)
			}
		}
		var areas, multi int
		for _, c := range school.Campuses {
			if len(c.Buildings) != (map[string]int{"jiangan": 27, "wangjiang": 8, "huaxi": 16})[c.ID] {
				t.Fatalf("%s buildings: %d", c.ID, len(c.Buildings))
			}
			for _, b := range c.Buildings {
				areas += len(b.Rooms)
				if len(b.Rooms) > 1 {
					multi++
				}
			}
		}
		if areas != 105 || multi != 11 {
			t.Fatalf("got %d areas, %d buildings with multiple areas", areas, multi)
		}
		first := school.Campuses[0].Buildings[0].Rooms[0]
		if first.ID != "ja-xiyuan-1-f1" || first.Sources[0].Point != "20585" || first.Sources[0].Group != "1" {
			t.Fatalf("default room changed: %+v", first)
		}
		return
	}
	t.Fatal("missing scu")
}

func TestSourceLabelUsesOperatorsNotAdapters(t *testing.T) {
	bindings := []Binding{{Provider: "haile", Point: "p"}, {Provider: "haile", Point: "q"}}
	b := Building{Rooms: []Room{{Sources: bindings}}}
	s := School{Campuses: []Campus{{Buildings: []Building{b}}}}
	check := func(want string, demo bool) {
		t.Helper()
		if label, isDemo := s.SourceLabel(); label != want || demo != isDemo {
			t.Errorf("label=%q demo=%t; want %q %t", label, isDemo, want, demo)
		}
	}
	check("海乐生活", false)
	bindings[1].Operator = "Blue"
	check("", false)
	bindings[0].Operator = "Blue"
	check("Blue", false)
	bindings[0].Provider = "mock"
	check("", true)
}

func TestSharedPoint(t *testing.T) {
	schools, err := Load("../../configs/demo")
	if err != nil {
		t.Fatal(err)
	}
	s := schools[0]
	sources, err := s.Sources()
	if err != nil || len(sources) != 4 {
		t.Fatalf("sources: %+v; %v", sources, err)
	}
	rooms := s.Campuses[0].Buildings[0].Rooms
	for _, group := range []string{"1", ""} {
		rooms[1].Sources[0].Group = group
		if _, err := s.Sources(); err == nil {
			t.Fatalf("accepted overlapping selector %q", group)
		}
	}
}
