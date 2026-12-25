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
	"github.com/1solomonwakhungu/kfleet/internal/agent/reporter"
)

type agentLoop struct {
	apiServerDown atomic.Bool
	heartbeats    atomic.Int32
	reports       atomic.Int32
}

// startAgentLoop runs the agent's loop against a stand-in hub and a stand-in
// Kubernetes API server.
func startAgentLoop(t *testing.T, approved, apiServerDown bool, reportInterval time.Duration) *agentLoop {
	t.Helper()
	loop := &agentLoop{}
	loop.apiServerDown.Store(apiServerDown)
	apiServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if loop.apiServerDown.Load() {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/version" {
			_, _ = io.WriteString(w, `{"gitVersion":"v1.33.1"}`)
			return
		}
		_, _ = io.WriteString(w, `{"items":[]}`)
	}))
	t.Cleanup(apiServer.Close)
	hub := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/register"):
			if !approved {
				w.WriteHeader(http.StatusAccepted)
			}
			_, _ = io.WriteString(w, `{"clusterId":"edge","token":"agent-token"}`)
		case strings.HasSuffix(r.URL.Path, "/heartbeat"):
			loop.heartbeats.Add(1)
			_, _ = io.WriteString(w, `{}`)
		case strings.HasSuffix(r.URL.Path, "/status"):
			loop.reports.Add(1)
			_, _ = io.WriteString(w, `{}`)
		}
	}))
	t.Cleanup(hub.Close)

	kubeconfig := filepath.Join(t.TempDir(), "kubeconfig")
	if err := os.WriteFile(kubeconfig, []byte(`apiVersion: v1
kind: Config
clusters: [{name: c, cluster: {server: "`+apiServer.URL+`"}}]
contexts: [{name: c, context: {cluster: c}}]
current-context: c
`), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg := &config.Config{HubURL: hub.URL, HubToken: "registration", ClusterName: "edge", Kubeconfig: kubeconfig}
	clusterCollector, err := collector.New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	contact := hubcontact.NewTracker(time.Minute)
	agentRegistrar := registrar.New(cfg, nil, contact)
	ctx, cancel := context.WithCancel(context.Background())
	if _, err := agentRegistrar.Register(ctx, ""); err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		logger := slog.New(slog.NewTextHandler(io.Discard, nil))
		runAgentLoop(ctx, 10*time.Millisecond, reportInterval, clusterCollector, reporter.New(cfg, contact), agentRegistrar, logger)
	}()
	t.Cleanup(func() {
		cancel()
		<-done
	})
	return loop
}

func waitUntil(t *testing.T, what string, condition func() bool) {
	t.Helper()
	for deadline := time.Now().Add(15 * time.Second); !condition(); time.Sleep(5 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting until %s", what)
		}
	}
}

// Heartbeats kept a cluster "healthy" and "Live" on the hub, with no alert,
// for as long as its API server was down.
func TestAgentStopsVouchingForAClusterItCannotRead(t *testing.T) {
	t.Parallel()
	// Faster reports run into client-go's rate limit, which pauses heartbeats too.
	loop := startAgentLoop(t, true, false, 300*time.Millisecond)
	waitUntil(t, "the cluster is reported and heartbeats follow", func() bool {
		return loop.reports.Load() > 0 && loop.heartbeats.Load() > 0
	})

	loop.apiServerDown.Store(true)
	waitUntil(t, "heartbeats stop", func() bool {
		before := loop.heartbeats.Load()
		time.Sleep(600 * time.Millisecond)
		return loop.heartbeats.Load() == before
	})

	heartbeats := loop.heartbeats.Load()
	loop.apiServerDown.Store(false)
	waitUntil(t, "heartbeats resume", func() bool { return loop.heartbeats.Load() > heartbeats })
}

func TestAgentReportsAsSoonAsTheClusterIsReadable(t *testing.T) {
	t.Parallel()
	loop := startAgentLoop(t, true, true, time.Hour)
	time.Sleep(300 * time.Millisecond)
	if heartbeats := loop.heartbeats.Load(); heartbeats != 0 {
		t.Fatalf("sent %d heartbeats for a cluster it could not read", heartbeats)
	}
	loop.apiServerDown.Store(false)
	waitUntil(t, "the cluster is reported before the next report interval", func() bool { return loop.reports.Load() > 0 })
}

// A pending agent learns from its heartbeats that it was approved.
func TestPendingAgentKeepsAskingForApproval(t *testing.T) {
	t.Parallel()
	loop := startAgentLoop(t, false, true, time.Hour)
	waitUntil(t, "heartbeats arrive", func() bool { return loop.heartbeats.Load() >= 3 })
}
