package main

import (
	"context"
	"errors"
	"flag"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"laundry/internal/api"
	"laundry/internal/collector"
	"laundry/internal/config"
	"laundry/internal/provider/haile"
	"laundry/internal/provider/mock"
	"laundry/internal/store"
)

func main() {
	if err := run(); err != nil {
		slog.Error("laundry stopped", "error", err)
		os.Exit(1)
	}
}

func run() error {
	addr := flag.String("addr", "127.0.0.1:8080", "HTTP listen address")
	path := flag.String("db", "data/radar.db", "SQLite file")
	dir := flag.String("schools", "configs/schools", "school YAML directory")
	web := flag.String("web", "web/dist", "built frontend directory (empty for API only)")
	interval := flag.Duration("sample-interval", collector.MinInterval, "background sampling per building (1m to 1h; 0 disables)")
	demoHistory := flag.Bool("demo-history", false, "seed an offline mock history preview (memory only)")
	flag.Parse()
	if *interval != 0 && (*interval < collector.MinInterval || *interval > time.Hour) {
		return errors.New("sample-interval must be 0 or between 1m and 1h")
	}
	schools, err := config.Load(*dir)
	if err != nil {
		return err
	}
	if *demoHistory {
		if err := checkDemo(*path, schools); err != nil {
			return err
		}
	}
	c, err := collector.New(schools, map[string]collector.Provider{"mock": mock.Provider{}, "haile": haile.New()})
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(*path), 0750); err != nil {
		return err
	}
	listener, err := net.Listen("tcp", *addr)
	if err != nil {
		return err
	}
	defer listener.Close()
	db, err := store.Open(*path, schools)
	if err != nil {
		return err
	}
	defer db.Close()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if *demoHistory {
		if err := seedDemo(ctx, db, c, schools); err != nil {
			return err
		}
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		c.RunSampler(ctx, db, *interval)
	}()
	defer func() {
		stop()
		<-done
	}()
	srv := &http.Server{Addr: *addr, Handler: api.New(db, schools, c, *web), ReadHeaderTimeout: 5 * time.Second, WriteTimeout: 15 * time.Second, IdleTimeout: 60 * time.Second}
	result := make(chan error, 1)
	go func() { result <- srv.Serve(listener) }()
	slog.Info("laundry server", "addr", *addr, "schools", *dir, "sampleInterval", *interval)
	select {
	case err := <-result:
		if !errors.Is(err, http.ErrServerClosed) {
			return err
		}
		return nil
	case <-ctx.Done():
		shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		return srv.Shutdown(shutdown)
	}
}
