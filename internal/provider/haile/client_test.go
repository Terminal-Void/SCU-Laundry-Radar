package haile

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"laundry/internal/domain"
)

func TestFilteredPages(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var q pageRequest
		if err := json.NewDecoder(r.Body).Decode(&q); err != nil || r.Method != http.MethodPost || q.Point != 20585 || q.PageSize != 100 {
			t.Errorf("invalid request: %+v, %v", q, err)
			return
		}
		switch q.Category {
		case "00":
			fmt.Fprintf(w, `{"code":0,"data":{"total":2,"items":[{"id":%d,"floorCode":"1","name":"西园1舍1层%d号","state":1}]}}`, q.Page, q.Page)
		case "01":
			fmt.Fprint(w, `{"code":0,"data":{"total":1,"items":[{"id":3,"floorCode":"1","name":"西园1舍1层21号","state":2,"finishTime":null}]}}`)
		case "02":
			fmt.Fprint(w, `{"code":0,"data":{"total":1,"items":[{"id":4,"floorCode":"1","name":"西园1舍1层12号","state":1}]}}`)
		default:
			t.Errorf("unfiltered or unsupported category %q", q.Category)
		}
	}))
	defer server.Close()
	p := New()
	p.url = server.URL
	items, err := p.Fetch(t.Context(), "20585")
	if err != nil || len(items) != 4 {
		t.Fatalf("got %+v, %v", items, err)
	}
	if items[0].Kind != domain.Washer || items[0].Name != "01 号" || items[1].Name != "02 号" || items[2].Kind != domain.ShoeWasher || items[2].EstimatedEnd != nil || items[3].Kind != domain.Dryer {
		t.Fatalf("wrong mapping: %+v", items)
	}
}

func TestRejectIncompleteSnapshot(t *testing.T) {
	for name, body := range map[string]string{
		"failed category": `{"code":1,"data":{"total":0,"items":[]}}`,
		"missing total":   `{"code":0,"data":{"items":[]}}`,
		"missing page":    `{"code":0,"data":{"total":1,"items":[]}}`,
		"duplicate id":    `{"code":0,"data":{"total":1,"items":[{"id":1,"name":"1号"}]}}`,
		"dispenser":       `{"code":0,"data":{"total":1,"items":[{"id":2,"name":"西园1舍1层1号投放器"}]}}`,
		"wrong category":  `{"code":0,"data":{"total":1,"items":[{"id":2,"name":"1号","categoryCode":"09"}]}}`,
		"bad json":        `{`,
	} {
		t.Run(name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var q pageRequest
				if err := json.NewDecoder(r.Body).Decode(&q); err != nil {
					t.Error(err)
					return
				}
				if q.Category == "00" {
					fmt.Fprint(w, `{"code":0,"data":{"total":1,"items":[{"id":1,"name":"1号"}]}}`)
					return
				}
				fmt.Fprint(w, body)
			}))
			defer server.Close()
			p := New()
			p.url = server.URL
			if items, err := p.Fetch(t.Context(), "20585"); err == nil || items != nil {
				t.Fatalf("published partial data: %v", items)
			}
		})
	}
}
