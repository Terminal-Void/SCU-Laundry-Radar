package api

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"laundry/internal/collector"
	"laundry/internal/config"
	"laundry/internal/history"
	"laundry/internal/store"
)

func respond(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(body); err != nil {
		slog.Warn("writing response", "error", err)
	}
}

func New(db *store.Store, schools []config.School, c *collector.Collector, webDir string) http.Handler {
	mux := http.NewServeMux()
	type publicSchool struct {
		config.School
		Demo   bool   `json:"demo"`
		Source string `json:"source,omitempty"`
	}
	var catalog []publicSchool
	for _, sc := range schools {
		school := publicSchool{School: sc}
		school.Source, school.Demo = sc.SourceLabel()
		catalog = append(catalog, school)
	}
	mux.HandleFunc("GET /api/v1/schools", func(w http.ResponseWriter, r *http.Request) {
		respond(w, http.StatusOK, catalog)
	})
	mux.HandleFunc("GET /api/v1/schools/{school}/buildings/{building}/rooms", func(w http.ResponseWriter, r *http.Request) {
		school, building := r.PathValue("school"), r.PathValue("building")
		// A closed tab should not cancel a shared point fetch for other readers.
		ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 8*time.Second)
		defer cancel()
		if err := c.Refresh(ctx, db, school, building); err != nil {
			respond(w, 503, map[string]string{"error": "unavailable"})
			return
		}
		now := time.Now()
		rooms, err := db.Rooms(r.Context(), school, building, now, collector.MaxAge)
		if errors.Is(err, sql.ErrNoRows) {
			respond(w, 404, map[string]string{"error": "building_not_found"})
			return
		}
		if err != nil {
			slog.Error("reading rooms", "error", err)
			respond(w, 503, map[string]string{"error": "unavailable"})
			return
		}
		respond(w, 200, map[string]any{"rooms": rooms, "serverTime": now.Unix(), "maxAge": int(collector.MaxAge.Seconds())})
	})
	mux.HandleFunc("GET /api/v1/schools/{school}/buildings/{building}/history", func(w http.ResponseWriter, r *http.Request) {
		query := r.URL.Query()
		kind := query.Get("kind")
		if kind == "" {
			kind = history.All
		}
		if !history.ValidKind(kind) {
			respond(w, 400, map[string]string{"error": "invalid_kind"})
			return
		}
		now := time.Now()
		samples, err := db.History(r.Context(), r.PathValue("school"), r.PathValue("building"), kind, now.Add(-history.Window), query["room"]...)
		if errors.Is(err, store.ErrInvalidScope) {
			respond(w, 400, map[string]string{"error": "invalid_scope"})
			return
		}
		if errors.Is(err, sql.ErrNoRows) {
			respond(w, 404, map[string]string{"error": "building_not_found"})
			return
		}
		if err != nil {
			slog.Error("reading history", "error", err)
			respond(w, 503, map[string]string{"error": "unavailable"})
			return
		}
		respond(w, 200, history.Aggregate(samples, now))
	})
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) { respond(w, 200, map[string]string{"status": "ok"}) })
	mux.HandleFunc("GET /api/", http.NotFound)
	if webDir != "" {
		mux.Handle("GET /", http.FileServer(http.Dir(webDir)))
	}
	return mux
}
