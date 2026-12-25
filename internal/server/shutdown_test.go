package server

import (
	"bufio"
	"context"
	"io"
	"log/slog"
	"net"
	"net/http"
	"path/filepath"
	"testing"
	"time"

	"github.com/1solomonwakhungu/kfleet/internal/config"
	"github.com/1solomonwakhungu/kfleet/internal/demo"
	"github.com/1solomonwakhungu/kfleet/internal/store"
	"github.com/1solomonwakhungu/kfleet/pkg/types"
)

// A followed log stream never ends on its own, so shutdown has to end it.
// Waiting for it instead ran into the shutdown timeout and left the database
// unclosed.
func TestShutdownEndsOpenLogStreams(t *testing.T) {
	t.Run("demo", func(t *testing.T) {
		st, err := demo.Open(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		srv, baseURL, stop := startServer(t, &config.Config{DemoMode: true}, st)
		clusters, err := srv.store.ListClusters(context.Background())
		if err != nil || len(clusters) == 0 {
			t.Fatalf("ListClusters() = %d clusters, error %v", len(clusters), err)
		}
		followLogs(t, baseURL, clusters[0].ID, "")
		stop()
	})

	t.Run("agent", func(t *testing.T) {
		st, err := store.Open(filepath.Join(t.TempDir(), "kfleet.db"))
		if err != nil {
			t.Fatal(err)
		}
		srv, baseURL, stop := startServer(t, &config.Config{RegistrationToken: testRegistrationToken}, st)
		const clusterID = "cluster-under-test"
		if err := st.CreateCluster(context.Background(), types.Cluster{ID: clusterID, Name: "production", RegisteredAt: time.Now().UTC()}); err != nil {
			t.Fatal(err)
		}
		srv.logs.register(newAgentLogConn(clusterID))
		followLogs(t, baseURL, clusterID, sessionCookieFor(t, st, types.RoleAdmin))
		stop()
	})
}

// startServer runs Start on a free port. The returned stop function cancels it
// and fails the test unless it shuts down cleanly and promptly.
func startServer(t *testing.T, cfg *config.Config, st store.Store) (*Server, string, func()) {
	t.Helper()
	t.Cleanup(func() { _ = st.Close() })
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	cfg.ListenAddr = listener.Addr().String()
	_ = listener.Close()

	srv := New(cfg, slog.New(slog.NewTextHandler(io.Discard, nil)), st)
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	done := make(chan error, 1)
	go func() { done <- srv.Start(ctx) }()

	baseURL := "http://" + cfg.ListenAddr
	deadline := time.Now().Add(5 * time.Second)
	for {
		response, err := http.Get(baseURL + "/healthz")
		if err == nil {
			_ = response.Body.Close()
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("server never became reachable: %v", err)
		}
		time.Sleep(10 * time.Millisecond)
	}

	return srv, baseURL, func() {
		t.Helper()
		started := time.Now()
		cancel()
		select {
		case err := <-done:
			if err != nil {
				t.Fatalf("Start() error = %v after %s, want a clean shutdown", err, time.Since(started).Round(time.Millisecond))
			}
		case <-time.After(2 * shutdownTimeout):
			t.Fatal("Start() did not return")
		}
	}
}

func followLogs(t *testing.T, baseURL, clusterID string, sessionCookie string) {
	t.Helper()
	request, err := http.NewRequest(http.MethodGet, baseURL+"/api/v1/clusters/"+clusterID+"/pods/default/web/logs?follow=true", nil)
	if err != nil {
		t.Fatal(err)
	}
	if sessionCookie != "" {
		request.AddCookie(&http.Cookie{Name: sessionCookieName, Value: sessionCookie})
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = response.Body.Close() })
	if response.StatusCode != http.StatusOK {
		t.Fatalf("log stream status = %d, want %d", response.StatusCode, http.StatusOK)
	}
	// Keep reading so the stream stays open the way a browser tab does.
	go func() {
		scanner := bufio.NewScanner(response.Body)
		for scanner.Scan() {
		}
	}()
}
