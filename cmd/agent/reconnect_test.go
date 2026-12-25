package main

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/1solomonwakhungu/kfleet/internal/agent/collector"
	"github.com/1solomonwakhungu/kfleet/internal/agent/config"
	"github.com/1solomonwakhungu/kfleet/internal/agent/hubcontact"
	"github.com/1solomonwakhungu/kfleet/internal/agent/registrar"
)

// After one missed heartbeat the agent registered again. That needs the
// registration token, so an approved agent was locked out when the token had
// changed, for example by the helm upgrade that restarted the hub.
func TestAgentRegistersAgainOnlyWhenItsTokenIsRejected(t *testing.T) {
	apiServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"gitVersion":"v1.33.1","items":[]}`)
	}))
	defer apiServer.Close()
	var registrations, heartbeats, reports, status atomic.Int32
	status.Store(http.StatusOK)
	hub := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/register"):
			registrations.Add(1)
			status.Store(http.StatusOK)
			_, _ = io.WriteString(w, `{"clusterId":"edge","token":"agent-token"}`)
		case strings.HasSuffix(r.URL.Path, "/heartbeat"):
			heartbeats.Add(1)
			w.WriteHeader(int(status.Load()))
		case strings.HasSuffix(r.URL.Path, "/status"):
			reports.Add(1)
		}
	}))
	defer hub.Close()

	kubeconfig := filepath.Join(t.TempDir(), "kubeconfig")
	if err := os.WriteFile(kubeconfig, []byte(`apiVersion: v1
kind: Config
clusters: [{name: c, cluster: {server: "`+apiServer.URL+`"}}]
contexts: [{name: c, context: {cluster: c}}]
current-context: c
`), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg := &config.Config{HubURL: hub.URL, HubToken: "registration", ClusterName: "edge", Kubeconfig: kubeconfig, ReportInterval: time.Hour}
	clusterCollector, err := collector.New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	contact := hubcontact.NewTracker(time.Minute)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		run(ctx, cfg, 10*time.Millisecond, clusterCollector, registrar.New(cfg, nil, contact), contact, slog.New(slog.NewTextHandler(io.Discard, nil)))
	}()
	defer func() {
		cancel()
		<-done
	}()
	wait := func(what string, condition func() bool) {
		t.Helper()
		for deadline := time.Now().Add(15 * time.Second); !condition(); time.Sleep(5 * time.Millisecond) {
			if time.Now().After(deadline) {
				t.Fatalf("timed out waiting for %s", what)
			}
		}
	}

	wait("the first heartbeat", func() bool { return heartbeats.Load() > 0 })
	status.Store(http.StatusServiceUnavailable)
	missed := heartbeats.Load()
	wait("more heartbeats while the hub is unavailable", func() bool { return heartbeats.Load() > missed+5 })
	if count := registrations.Load(); count != 1 {
		t.Fatalf("registered %d times while the hub was unavailable, want only the first time", count)
	}

	reported := reports.Load()
	status.Store(http.StatusOK)
	wait("a report as soon as the hub is back", func() bool { return reports.Load() > reported })
	if count := registrations.Load(); count != 1 {
		t.Fatalf("registered %d times after the hub came back, want only the first time", count)
	}

	status.Store(http.StatusUnauthorized)
	wait("a new registration after the hub rejected the token", func() bool { return registrations.Load() == 2 })
}
