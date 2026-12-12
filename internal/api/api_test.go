package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"laundry/internal/collector"
	"laundry/internal/config"
	"laundry/internal/domain"
	"laundry/internal/forecast"
	"laundry/internal/history"
	"laundry/internal/provider/mock"
	"laundry/internal/store"
)

type fixture struct {
	calls int
	fail  bool
}

func (f *fixture) Fetch(ctx context.Context, point string) ([]domain.Observation, error) {
	f.calls++
	if f.fail {
		return nil, errors.New("unavailable")
	}
	return mock.Provider{}.Fetch(ctx, point)
}

func TestReadOnlyAPI(t *testing.T) {
	schools, err := config.Load("../../configs/demo")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := collector.New(schools, nil); err == nil {
		t.Fatal("accepted missing provider")
	}
	f := new(fixture)
	c, err := collector.New(schools, map[string]collector.Provider{"mock": f})
	if err != nil {
		t.Fatal(err)
	}
	db, err := store.Open(":memory:", schools)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	api := New(db, schools, c, "")
	request := func(method, path string, status int) string {
		t.Helper()
		r := httptest.NewRecorder()
		api.ServeHTTP(r, httptest.NewRequest(method, path, nil))
		if r.Code != status {
			t.Fatalf("%s: %d, %s", path, r.Code, r.Body)
		}
		return r.Body.String()
	}
	catalog := request("GET", "/api/v1/schools", 200)
	if !strings.Contains(catalog, `"demo":true`) || strings.Contains(catalog, "south") {
		t.Fatalf("catalog %s", catalog)
	}
	const path = "/api/v1/schools/scu/buildings/ja-1/rooms"
	const stats = "/api/v1/schools/scu/buildings/ja-1/history"
	request("GET", stats+"?kind=unknown", 400)
	request("GET", stats+"?room=ja-2-f1", 400)
	request("GET", stats+"?room=ja-1-f1&room=ja-1-f1", 400)
	request("GET", stats+"?room=", 400)
	request("GET", "/api/v1/schools/other/buildings/ja-1/history", 404)
	request("POST", stats, 405)
	request("GET", stats, 200)
	if f.calls != 0 {
		t.Fatal("history read must not call upstream")
	}
	request("POST", path, 405)
	request("GET", "/api/v1/schools/other/buildings/ja-1/rooms", 404)
	check := func(stale bool) {
		t.Helper()
		var data struct {
			Rooms []domain.Room `json:"rooms"`
		}
		if err := json.Unmarshal([]byte(request("GET", path, 200)), &data); err != nil {
			t.Fatal(err)
		}
		if len(data.Rooms) != 2 || len(data.Rooms[0].Machines) != 8 || len(data.Rooms[1].Machines) != 4 || data.Rooms[0].Machines[0].Stale != stale {
			t.Fatalf("rooms %+v", data)
		}
	}
	check(false)
	check(false)
	var report history.Report
	if err := json.Unmarshal([]byte(request("GET", stats, 200)), &report); err != nil || report.Samples != 0 {
		t.Fatal("visits changed history")
	}
	if err := db.RecordCurrent(t.Context(), "scu", "ja-1", time.Now(), 10*time.Minute, collector.MaxAge); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(request("GET", stats+"?kind=dryer", 200)), &report); err != nil || report.Samples != 1 || *report.Recent[23].MeanIdle != 1 {
		t.Fatalf("wrong dryer history: %v", err)
	}
	for query, idle := range map[string]float64{"?room=ja-1-f3": 2, "?room=ja-1-f1&room=ja-1-f3": 5, "?room=ja-1-f3&kind=dryer": 0} {
		var result struct {
			history.Report
			Prediction *forecast.Outlook
		}
		if err := json.Unmarshal([]byte(request("GET", stats+query, 200)), &result); err != nil || result.Samples != 1 || *result.Recent[23].MeanIdle != idle {
			t.Fatalf("wrong history for %s: %v", query, err)
		}
		p := result.Prediction
		if p == nil || p.Idle != int(idle) || len(p.Rows) != 2 || p.Rows[0].MeanIdle != nil || p.Rows[1].MeanIdle != nil {
			t.Fatalf("wrong cold start for %s: %+v", query, p)
		}
	}
	if f.calls != 1 {
		t.Fatalf("got %d upstream calls", f.calls)
	}
	f.fail = true
	c, err = collector.New(schools, map[string]collector.Provider{"mock": f})
	if err != nil {
		t.Fatal(err)
	}
	api = New(db, schools, c, "")
	check(true)
	check(true)
	if body := request("GET", stats, 200); strings.Contains(body, `"prediction"`) || !strings.Contains(body, `"recent"`) {
		t.Fatal("unavailable live data must suppress predictions but retain history")
	}
	if f.calls != 2 {
		t.Fatalf("failure not cached: %d calls", f.calls)
	}
}
