package main

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
)

const startedByEnv = "KFLEET_TEST_START_MARKER"

// TestMain doubles as a short-lived CLI: it starts a background process the way
// quickstart starts its port-forward, and exits.
func TestMain(m *testing.M) {
	if marker := os.Getenv(startedByEnv); marker != "" {
		script := `sleep 0.5; echo "Handling connection for 8080"; echo "Handling connection for 8080" >&2; touch "$1"`
		pid, err := (execRunner{}).Start(context.Background(), "sh", "-c", script, "sh", marker)
		if err != nil {
			os.Exit(1)
		}
		group, err := syscall.Getpgid(pid)
		if err != nil {
			os.Exit(1)
		}
		fmt.Print(group)
		return
	}
	os.Exit(m.Run())
}

// kubectl port-forward prints a line per connection. When that output went
// through a pipe owned by the CLI, the first connection after quickstart exited
// killed the port-forward, so the printed URL never worked.
func TestStartedProcessOutlivesTheCommand(t *testing.T) {
	marker := filepath.Join(t.TempDir(), "still-running")
	parent := exec.Command(os.Args[0])
	parent.Env = append(os.Environ(), startedByEnv+"="+marker)
	output, err := parent.Output()
	if err != nil {
		t.Fatalf("parent failed: %v", err)
	}
	// Its own process group also protects it from Ctrl-C and from closing the
	// terminal.
	if group := string(output); group == strconv.Itoa(syscall.Getpgrp()) {
		t.Errorf("background process shares process group %s with the terminal", group)
	}

	deadline := time.Now().Add(5 * time.Second)
	for {
		if _, err := os.Stat(marker); err == nil {
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("the background process died after the command that started it exited")
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// quickstartHub answers the hub calls quickstart makes. Agents register as
// pending, and a cluster only has data once its agent is approved.
type quickstartHub struct {
	mu       sync.Mutex
	clusters []string
	approved map[string]bool
	// health is what an approved cluster reports; healthy when empty.
	health string
}

func (h *quickstartHub) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h.mu.Lock()
	defer h.mu.Unlock()
	list := func(include func(name string) bool) {
		clusters := []map[string]any{}
		for _, name := range h.clusters {
			if !include(name) {
				continue
			}
			health := "unknown"
			if h.approved[name] {
				health = cmp.Or(h.health, "healthy")
			}
			clusters = append(clusters, map[string]any{"id": "id-" + name, "name": name, "health": health})
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"clusters": clusters})
	}
	switch {
	case r.URL.Path == "/readyz":
		_, _ = w.Write([]byte("ready"))
	case r.URL.Path == "/api/v1/auth/login":
		http.SetCookie(w, &http.Cookie{Name: "session", Value: "admin", Path: "/"})
	case r.URL.Path == "/api/v1/clusters":
		list(func(string) bool { return true })
	case r.URL.Path == "/api/v1/agents/pending":
		list(func(name string) bool { return !h.approved[name] })
	case strings.HasPrefix(r.URL.Path, "/api/v1/agents/id-") && strings.HasSuffix(r.URL.Path, "/approve"):
		if r.Method != http.MethodPost || r.Header.Get("X-Kfleet-CSRF") == "" {
			http.Error(w, "CSRF validation failed", http.StatusForbidden)
			return
		}
		h.approved[strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/api/v1/agents/id-"), "/approve")] = true
	default:
		http.NotFound(w, r)
	}
}

func quickstartApp(t *testing.T, runner commandRunner, hub http.Handler) (app, int) {
	t.Helper()
	server := httptest.NewServer(hub)
	t.Cleanup(server.Close)
	address, err := url.Parse(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	port, err := strconv.Atoi(address.Port())
	if err != nil {
		t.Fatal(err)
	}
	a, _, _ := newTestApp(t, runner)
	a.http = server.Client()
	return a, port
}

// Quickstart reported "ready" while every agent still waited for approval, so
// the dashboard showed no nodes and no pods.
func TestQuickstartApprovesTheAgentsItInstalled(t *testing.T) {
	hub := &quickstartHub{clusters: []string{"kfleet-1", "kfleet-2", "someone-elses"}, approved: map[string]bool{}}
	a, port := quickstartApp(t, &fakeRunner{output: []byte("172.18.0.1\n")}, hub)

	args := []string{"quickstart", "--version", "1.2.3", "--clusters", "2", "--port", strconv.Itoa(port)}
	if err := a.run(context.Background(), args); err != nil {
		t.Fatal(err)
	}
	if !hub.approved["kfleet-1"] || !hub.approved["kfleet-2"] {
		t.Errorf("approved = %v, want both quickstart clusters", hub.approved)
	}
	if hub.approved["someone-elses"] {
		t.Error("quickstart approved an agent it did not install")
	}
}

// The hub refuses an agent that restarted, and then shows its cluster as
// unreachable. Quickstart said it was ready.
func TestQuickstartIsNotReadyWithAnUnreachableCluster(t *testing.T) {
	hub := healthyHub("kfleet-1")
	hub.health = "unreachable"
	a, port := quickstartApp(t, &machine{}, hub)
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	if err := a.run(ctx, quickstartArgs(1, port)); err == nil {
		t.Fatal("quickstart reported success")
	}
}

// installedRunner behaves like a machine that already has a quickstart.
type installedRunner struct {
	fakeRunner
	agentInstalled bool
}

func (r *installedRunner) Output(ctx context.Context, name string, args ...string) ([]byte, error) {
	_, _ = r.fakeRunner.Output(ctx, name, args...)
	switch {
	case name == "kind" && slices.Equal(args, []string{"get", "clusters"}):
		return []byte("kfleet-1\nkfleet-2\nkfleet-3\n"), nil
	case name == "docker" && args[0] == "inspect":
		return []byte("container-id\n"), nil
	case name == "docker" && args[0] == "network":
		return []byte("172.18.0.1\n"), nil
	case name == "helm" && args[0] == "status" && !r.agentInstalled:
		return nil, errors.New("release: not found")
	}
	return nil, nil
}

// Changing the port restarts the agents, which the hub then refuses with a 409.
// Quickstart waited two minutes for that and left the installation broken.
func TestQuickstartRefusesToMoveInstalledAgents(t *testing.T) {
	runner := &installedRunner{agentInstalled: true}
	hub := &quickstartHub{clusters: []string{"kfleet-1"}, approved: map[string]bool{}}
	a, port := quickstartApp(t, runner, hub)
	if err := a.writeState(state{Clusters: 1, Port: port + 1}); err != nil {
		t.Fatal(err)
	}

	err := a.run(context.Background(), []string{"quickstart", "--version", "1.2.3", "--clusters", "1", "--port", strconv.Itoa(port)})
	if err == nil || !strings.Contains(err.Error(), "kfleet cleanup") {
		t.Fatalf("error = %v, want it to say to run kfleet cleanup", err)
	}
	if commands := strings.Join(runner.runs, "\n"); strings.Contains(commands, "helm upgrade") {
		t.Fatalf("quickstart changed the installation:\n%s", commands)
	}
}

// A first run that stopped before the agents, for example because the port was
// taken, can continue on another port.
func TestQuickstartCanChangePortBeforeAgentsExist(t *testing.T) {
	hub := &quickstartHub{clusters: []string{"kfleet-1"}, approved: map[string]bool{}}
	a, port := quickstartApp(t, &installedRunner{}, hub)
	if err := a.writeState(state{Clusters: 1, Port: port + 1}); err != nil {
		t.Fatal(err)
	}
	if err := a.run(context.Background(), []string{"quickstart", "--version", "1.2.3", "--clusters", "1", "--port", strconv.Itoa(port)}); err != nil {
		t.Fatal(err)
	}
}

func TestCleanupRemembersClustersFromAnEarlierRun(t *testing.T) {
	hub := &quickstartHub{clusters: []string{"kfleet-1", "kfleet-2", "kfleet-3"}, approved: map[string]bool{}}
	runner := &installedRunner{agentInstalled: true}
	a, port := quickstartApp(t, runner, hub)
	if err := a.writeState(state{Clusters: 3, Port: port}); err != nil {
		t.Fatal(err)
	}
	if err := a.run(context.Background(), []string{"quickstart", "--version", "1.2.3", "--clusters", "2", "--port", strconv.Itoa(port)}); err != nil {
		t.Fatal(err)
	}
	if err := a.run(context.Background(), []string{"cleanup"}); err != nil {
		t.Fatal(err)
	}
	if commands := strings.Join(runner.runs, "\n"); !strings.Contains(commands, "kind delete cluster --name kfleet-3") {
		t.Fatalf("kfleet-3 was left behind:\n%s", commands)
	}
}

func TestSubcommandHelp(t *testing.T) {
	for _, command := range []string{"quickstart", "cleanup", "status", "open", "version"} {
		for _, flag := range []string{"--help", "-h"} {
			a, stdout, stderr := newTestApp(t, &fakeRunner{missing: "docker"})
			if err := a.run(context.Background(), []string{command, flag}); err != nil {
				t.Errorf("kfleet %s %s: error = %v, want help", command, flag, err)
			}
			if output := stdout.String() + stderr.String(); !strings.Contains(output, "Usage") {
				t.Errorf("kfleet %s %s: output = %q, want usage", command, flag, output)
			}
		}
	}
}
