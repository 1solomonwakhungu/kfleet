package main

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

// machine keeps track of the kind clusters that the commands create and delete.
type machine struct {
	fakeRunner
	clusters   []string
	dockerDown bool
	// interrupt cancels the command that contains this text, half way.
	interruptAt string
	interrupt   context.CancelFunc
}

func (m *machine) Run(ctx context.Context, name string, args ...string) error {
	_, err := m.Output(ctx, name, args...)
	return err
}

func (m *machine) Output(ctx context.Context, name string, args ...string) ([]byte, error) {
	command := strings.Join(append([]string{name}, args...), " ")
	m.runs = append(m.runs, command)
	if m.dockerDown && (name == "docker" || name == "kind") {
		return nil, errors.New("cannot connect to the Docker daemon")
	}
	if cluster, ok := strings.CutPrefix(command, "kind create cluster --name "); ok {
		m.clusters = append(m.clusters, cluster)
	}
	if m.interruptAt != "" && strings.Contains(command, m.interruptAt) {
		m.interrupt()
		return nil, errors.New("signal: interrupt")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if cluster, ok := strings.CutPrefix(command, "kind delete cluster --name "); ok {
		m.clusters = slices.DeleteFunc(m.clusters, func(existing string) bool { return existing == cluster })
	}
	switch {
	case command == "kind get clusters":
		return []byte(strings.Join(m.clusters, "\n") + "\n"), nil
	case strings.HasPrefix(command, "docker network"):
		return []byte("172.18.0.1\n"), nil
	case strings.HasPrefix(command, "helm status"):
		return nil, errors.New("release: not found")
	}
	return nil, nil
}

func quickstartArgs(clusters, port int) []string {
	return []string{"quickstart", "--version", "1.2.3", "--clusters", strconv.Itoa(clusters), "--port", strconv.Itoa(port)}
}

func healthyHub(clusters ...string) *quickstartHub {
	return &quickstartHub{clusters: clusters, approved: map[string]bool{}}
}

// Cleanup deleted any kind cluster called kfleet-1 to kfleet-3, also when no
// quickstart had ever run.
func TestCleanupWithoutQuickstartDeletesNothing(t *testing.T) {
	m := &machine{clusters: []string{"kfleet-1", "other"}}
	a, stdout, _ := newTestApp(t, m)
	if err := a.run(context.Background(), []string{"cleanup"}); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(m.clusters, []string{"kfleet-1", "other"}) {
		t.Fatalf("clusters left = %v, want both", m.clusters)
	}
	if output := stdout.String(); !strings.Contains(output, "kind delete cluster --name kfleet-1") {
		t.Errorf("output = %q, want it to say how to delete kfleet-1", output)
	}
}

func TestCleanupKeepsAClusterQuickstartDidNotCreate(t *testing.T) {
	m := &machine{clusters: []string{"kfleet-1"}}
	a, port := quickstartApp(t, m, healthyHub("kfleet-1", "kfleet-2"))
	if err := a.run(context.Background(), quickstartArgs(2, port)); err != nil {
		t.Fatal(err)
	}
	// Running it again must not turn the user's cluster into one of ours.
	if err := a.run(context.Background(), quickstartArgs(2, port)); err != nil {
		t.Fatal(err)
	}
	if err := a.run(context.Background(), []string{"cleanup"}); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(m.clusters, []string{"kfleet-1"}) {
		t.Fatalf("clusters left = %v, want only kfleet-1", m.clusters)
	}
	if commands := strings.Join(m.runs, "\n"); !strings.Contains(commands, "helm uninstall kfleet-hub --kube-context kind-kfleet-1") {
		t.Errorf("kfleet was not uninstalled from kfleet-1:\n%s", commands)
	}
}

func TestCleanupOfSomeClustersRemembersTheRest(t *testing.T) {
	m := &machine{}
	a, port := quickstartApp(t, m, healthyHub("kfleet-1", "kfleet-2"))
	if err := a.run(context.Background(), quickstartArgs(2, port)); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"cleanup", "--clusters", "1"}, {"cleanup"}} {
		if err := a.run(context.Background(), args); err != nil {
			t.Fatal(err)
		}
	}
	if len(m.clusters) != 0 {
		t.Fatalf("clusters left = %v, want none", m.clusters)
	}
}

// Cleanup said "Cleanup complete." and forgot the clusters, which were still
// there when Docker came back.
func TestCleanupFailsWhenDockerIsUnreachable(t *testing.T) {
	m := &machine{}
	a, port := quickstartApp(t, m, healthyHub("kfleet-1"))
	if err := a.run(context.Background(), quickstartArgs(1, port)); err != nil {
		t.Fatal(err)
	}
	m.dockerDown = true
	if err := a.run(context.Background(), []string{"cleanup"}); err == nil {
		t.Error("cleanup reported success without Docker")
	}
	m.dockerDown = false
	if err := a.run(context.Background(), []string{"cleanup"}); err != nil {
		t.Fatal(err)
	}
	if len(m.clusters) != 0 {
		t.Fatalf("clusters left = %v, want none", m.clusters)
	}
	if _, err := os.Stat(a.statePath); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("state file still exists after cleanup: %v", err)
	}
}

// Ctrl-C while kind created a cluster left half a cluster, and every later
// quickstart failed on it.
func TestQuickstartRunsAgainAfterAnInterruptedClusterCreation(t *testing.T) {
	m := &machine{interruptAt: "kind create cluster --name kfleet-2"}
	a, port := quickstartApp(t, m, healthyHub("kfleet-1", "kfleet-2"))
	ctx, cancel := context.WithCancel(context.Background())
	m.interrupt = cancel
	if err := a.run(ctx, quickstartArgs(2, port)); err == nil {
		t.Fatal("interrupted quickstart reported success")
	}
	if !slices.Equal(m.clusters, []string{"kfleet-1"}) {
		t.Fatalf("clusters left = %v, want only the finished kfleet-1", m.clusters)
	}

	m.interruptAt = ""
	if err := a.run(context.Background(), quickstartArgs(2, port)); err != nil {
		t.Fatal(err)
	}
	if err := a.run(context.Background(), []string{"cleanup"}); err != nil {
		t.Fatal(err)
	}
	if len(m.clusters) != 0 {
		t.Fatalf("clusters left = %v, want none", m.clusters)
	}
}

func TestFailedQuickstartPointsToCleanup(t *testing.T) {
	m := &machine{interruptAt: "helm upgrade --install kfleet-hub", interrupt: func() {}}
	a, port := quickstartApp(t, m, healthyHub())
	err := a.run(context.Background(), quickstartArgs(1, port))
	if err == nil || !strings.Contains(err.Error(), "kfleet cleanup") {
		t.Fatalf("error = %v, want it to mention kfleet cleanup", err)
	}
	if err := a.run(context.Background(), []string{"cleanup"}); err != nil {
		t.Fatal(err)
	}
	if len(m.clusters) != 0 {
		t.Fatalf("clusters left = %v, want none", m.clusters)
	}
}

// Helm marks an interrupted install as failed, which a rerun can repair, but
// only if it gets the chance: when killed it leaves the release locked.
func TestInterruptedCommandCanFinishUp(t *testing.T) {
	started, finished := filepath.Join(t.TempDir(), "started"), filepath.Join(t.TempDir(), "finished")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() {
		for ctx.Err() == nil {
			if _, err := os.Stat(started); err == nil {
				cancel()
			}
			time.Sleep(10 * time.Millisecond)
		}
	}()
	runner := execRunner{stdout: io.Discard, stderr: io.Discard}
	script := `trap 'touch "$2"; exit 1' INT; touch "$1"; for i in 1 2 3 4 5 6 7 8 9 10; do sleep 0.2; done`
	if err := runner.Run(ctx, "sh", "-c", script, "sh", started, finished); err == nil {
		t.Error("interrupted command reported success")
	}
	if _, err := os.Stat(finished); err != nil {
		t.Errorf("the command was killed before it could finish up: %v", err)
	}
}

// With the port taken, quickstart spent two minutes and then blamed Helm, and
// the agents sent their registration token to the other program.
func TestQuickstartRefusesAPortInUse(t *testing.T) {
	for _, address := range []string{"127.0.0.1:0", "[::1]:0"} {
		listener, err := net.Listen("tcp", address)
		if err != nil {
			t.Skipf("listen on %s: %v", address, err)
		}
		defer func() { _ = listener.Close() }()
		port := listener.Addr().(*net.TCPAddr).Port

		m := &machine{}
		a, _, _ := newTestApp(t, m)
		a.portInUse = portInUse
		a.http = &http.Client{Timeout: 10 * time.Millisecond}
		err = a.run(context.Background(), quickstartArgs(1, port))
		if err == nil || !strings.Contains(err.Error(), "--port") {
			t.Errorf("%s: error = %v, want it to mention --port", address, err)
		}
		if len(m.clusters) != 0 {
			t.Errorf("%s: created %v before it noticed the port", address, m.clusters)
		}
	}
}

func TestQuickstartRunsAgainOnItsOwnPort(t *testing.T) {
	m := &machine{}
	a, port := quickstartApp(t, m, healthyHub("kfleet-1"))
	for range 2 {
		if err := a.run(context.Background(), quickstartArgs(1, port)); err != nil {
			t.Fatal(err)
		}
		a.portInUse = portInUse
	}
}

func TestStatusDoesNotCallAnotherProgramKfleet(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, "my other app")
	}))
	defer server.Close()
	a, stdout, _ := newTestApp(t, &fakeRunner{})
	if err := a.writeState(state{Clusters: 1, Port: server.Listener.Addr().(*net.TCPAddr).Port}); err != nil {
		t.Fatal(err)
	}
	if err := a.run(context.Background(), []string{"status"}); err != nil {
		t.Fatal(err)
	}
	if output := stdout.String(); strings.Contains(output, "is ready") {
		t.Fatalf("output = %q", output)
	}
}
