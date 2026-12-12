package haile

import (
	"encoding/json"
	"testing"

	"laundry/internal/domain"
)

func TestFloorLabels(t *testing.T) {
	items := []domain.Observation{
		{Group: "12", Name: "西园5舍1层12号"},
		{Group: "1", Name: "西园5舍1层 08号洗鞋机"},
		{Group: "1", Name: "西园5舍1层9号女生专用"},
		{Group: "1", Name: "东园2舍2单元1层2号"},
	}
	labelDevices(items)
	if items[0].Name != "12 号" || items[0].Group != "12" || items[1].Name != "08 号" || items[2].Name != "09 号女生专用" || items[3].Name != "2单元 02 号" {
		t.Fatalf("bad labels: %+v", items)
	}
	items = []domain.Observation{{Name: "东园1舍1层01号"}, {Name: "东园1舍3层01号"}}
	labelDevices(items)
	if items[0].Name != "1 楼 01 号" || items[1].Name != "3 楼 01 号" {
		t.Fatalf("ambiguous labels: %+v", items)
	}
}

func TestObservation(t *testing.T) {
	var d Device
	err := json.Unmarshal([]byte(`{"id":9007199254740993,"state":2,"name":"02号烘干机","floorCode":"2","enableReserve":true,"reserveState":1,"finishTime":"2026-12-12 19:45:00"}`), &d)
	if err != nil {
		t.Fatal(err)
	}
	m, err := d.Observation()
	if err != nil || m.ExternalID != "9007199254740993" || m.Kind != domain.Dryer || m.Group != "2" || m.Operation != domain.Running || m.Reservation != domain.Open || m.EstimatedEnd == nil || m.EstimatedEnd.UTC().Hour() != 11 {
		t.Fatalf("mapped: %+v, %v", m, err)
	}
	d.ReserveState = nil
	d.FinishTime = "wrong"
	m, _ = d.Observation()
	if m.Reservation != domain.Unspecified || m.EstimatedEnd != nil {
		t.Fatalf("missing values: %+v", m)
	}
	d.State = 99
	m, _ = d.Observation()
	if m.Operation != domain.Unknown {
		t.Fatalf("unknown state: %+v", m)
	}
	if _, err := (Device{}).Observation(); err == nil {
		t.Error("accepted device with no ID")
	}
}

func TestLocationBeforeShorteningLabel(t *testing.T) {
	for _, test := range []struct{ name, floor, want string }{
		{"东园7舍3层08号", "1", "3"},
		{"东园5舍19层1号", "", "19"},
		{"东园2舍2单元1层3号", "1", "u2:f1"},
		{"东园7舍6层4号波轮机", "1", "unconfirmed"},
		{"01号", "4", "4"},
	} {
		m, err := (Device{ID: "1", Name: test.name, Floor: test.floor}).Observation()
		if err != nil || m.Group != test.want {
			t.Errorf("%s: got group %q, want %q (%v)", test.name, m.Group, test.want, err)
		}
	}
}
