package server

import (
	"context"
	"testing"
	"time"

	"github.com/1solomonwakhungu/kfleet/pkg/types"
)

// After an outage of its own, the hub marked every cluster unreachable and
// alerted before the agents had time to reach it again.
func TestRestartedHubWaitsForItsAgents(t *testing.T) {
	const interval = 100 * time.Millisecond
	_, srv, st := newAgentTestServer(t, interval)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := st.CreateCluster(ctx, types.Cluster{
		ID: "edge", Name: "edge", Health: types.HealthHealthy,
		RegisteredAt: time.Now().UTC(), LastHeartbeat: time.Now().UTC().Add(-time.Hour),
	}); err != nil {
		t.Fatal(err)
	}

	started := time.Now()
	go srv.monitorStaleClusters(ctx)
	for {
		cluster, err := st.GetCluster(ctx, "edge")
		if err != nil {
			t.Fatal(err)
		}
		if cluster.Health == types.HealthUnreachable {
			break
		}
		if time.Since(started) > 15*time.Second {
			t.Fatal("a cluster that stays silent was never marked unreachable")
		}
		time.Sleep(5 * time.Millisecond)
	}
	if waited := time.Since(started); waited < 3*interval {
		t.Fatalf("marked unreachable %s after the hub started, want at least three heartbeat intervals", waited)
	}
}
