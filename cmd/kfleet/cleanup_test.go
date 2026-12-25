package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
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
	made       map[string]int
	dockerDown bool
	// failAt makes the commands that contain this text fail.
	failAt string
	// meanwhile runs while the command that contains its key runs.
	meanwhile map[string]func()
	// interrupt cancels the command that contains this text, half way.
	interruptAt string
	interrupt   context.CancelFunc
}

// create makes a cluster, like kind does for quickstart or for the user.
func (m *machine) create(cluster string) error {
	if slices.Contains(m.clusters, cluster) {
		return errors.New("node(s) already exist for a cluster with the name " + cluster)
	}
	if m.made == nil {
		m.made = map[string]int{}
	}
	m.made[cluster]++
	m.clusters = append(m.clusters, cluster)
	return nil
}

func (m *machine) remove(cluster string) {
	m.clusters = slices.DeleteFunc(m.clusters, func(existing string) bool { return existing == cluster })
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
	for text, action := range m.meanwhile {
		if strings.Contains(command, text) {
			delete(m.meanwhile, text)
			action()
		}
	}
	if m.failAt != "" && strings.Contains(command, m.failAt) {
		return nil, errors.New("failed on purpose")
	}
	if cluster, ok := strings.CutPrefix(command, "kind create cluster --name "); ok {
		if err := m.create(cluster); err != nil {
			return nil, err
		}
	}
	if m.interruptAt != "" && strings.Contains(command, m.interruptAt) {
		m.interrupt()
		return nil, errors.New("signal: interrupt")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if cluster, ok := strings.CutPrefix(command, "kind delete cluster --name "); ok {
		m.remove(cluster)
	}
	if node, ok := strings.CutPrefix(command, "docker inspect --format {{.Id}} "); ok {
		cluster := strings.TrimSuffix(node, "-control-plane")
		if !slices.Contains(m.clusters, cluster) {
			return nil, errors.New("no such object: " + node)
		}
		return fmt.Appendf(nil, "%s-container-%d\n", cluster, m.made[cluster]), nil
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
// quickstart failed on it without a hint.
func TestQuickstartRunsAgainAfterAnInterruptedClusterCreation(t *testing.T) {
	m := &machine{interruptAt: "kind create cluster --name kfleet-2"}
	a, port := quickstartApp(t, m, healthyHub("kfleet-1", "kfleet-2"))
	ctx, cancel := context.WithCancel(context.Background())
	m.interrupt = cancel
	const command = "kind delete cluster --name kfleet-2"
	if err := a.run(ctx, quickstartArgs(2, port)); err == nil || !strings.Contains(err.Error(), command) {
		t.Fatalf("error = %v, want it to mention %q", err, command)
	}
	m.interruptAt = ""
	if err := a.run(context.Background(), quickstartArgs(2, port)); err == nil || !strings.Contains(err.Error(), command) {
		t.Fatalf("second error = %v, want it to mention %q", err, command)
	}

	m.remove("kfleet-2")
	mustRun(t, a, quickstartArgs(2, port)...)
	mustRun(t, a, "cleanup")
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

func mustRun(t *testing.T, a app, args ...string) {
	t.Helper()
	if err := a.run(context.Background(), args); err != nil {
		t.Fatalf("kfleet %s: %v", strings.Join(args, " "), err)
	}
}

// Cleanup said that it uninstalled kfleet when Helm had failed, and forgot the
// cluster.
func TestCleanupRemembersAFailedUninstall(t *testing.T) {
	m := &machine{clusters: []string{"kfleet-1"}}
	a, port := quickstartApp(t, m, healthyHub("kfleet-1", "kfleet-2"))
	mustRun(t, a, quickstartArgs(2, port)...)

	m.failAt = "helm uninstall kfleet-agent"
	if err := a.run(context.Background(), []string{"cleanup"}); err == nil {
		t.Error("cleanup reported success after a failed uninstall")
	}
	m.failAt, m.runs = "", nil
	mustRun(t, a, "cleanup")
	if commands := strings.Join(m.runs, "\n"); !strings.Contains(commands, "helm uninstall kfleet-agent --kube-context kind-kfleet-1") {
		t.Errorf("the second cleanup forgot kfleet-1:\n%s", commands)
	}
	if !slices.Equal(m.clusters, []string{"kfleet-1"}) {
		t.Errorf("clusters left = %v, want only kfleet-1", m.clusters)
	}
}

func TestCleanupOfSomeClustersRemembersAnInstallation(t *testing.T) {
	m := &machine{clusters: []string{"kfleet-2"}}
	a, port := quickstartApp(t, m, healthyHub("kfleet-1", "kfleet-2"))
	mustRun(t, a, quickstartArgs(2, port)...)
	mustRun(t, a, "cleanup", "--clusters", "1")
	m.runs = nil
	mustRun(t, a, "cleanup")
	if commands := strings.Join(m.runs, "\n"); !strings.Contains(commands, "helm uninstall kfleet-agent --kube-context kind-kfleet-2") {
		t.Errorf("kfleet is still installed on kfleet-2:\n%s", commands)
	}
}

// Quickstart remembered its clusters by name only, so cleanup deleted a cluster
// that the user made later with the same name.
func TestCleanupKeepsAClusterMadeLaterWithTheSameName(t *testing.T) {
	recreate := func(m *machine, cluster string) {
		m.remove(cluster)
		_ = m.create(cluster)
	}
	for name, steps := range map[string]func(t *testing.T, a app, m *machine, port int){
		"after quickstart": func(t *testing.T, a app, m *machine, port int) {
			mustRun(t, a, quickstartArgs(2, port)...)
			recreate(m, "kfleet-2")
		},
		"before another quickstart": func(t *testing.T, a app, m *machine, port int) {
			mustRun(t, a, quickstartArgs(2, port)...)
			recreate(m, "kfleet-2")
			mustRun(t, a, quickstartArgs(2, port)...)
		},
		"after a failed creation": func(t *testing.T, a app, m *machine, port int) {
			m.failAt = "kind create cluster --name kfleet-2"
			if err := a.run(context.Background(), quickstartArgs(2, port)); err == nil {
				t.Fatal("quickstart reported success")
			}
			m.failAt = ""
			recreate(m, "kfleet-2")
		},
		"after an interrupted creation": func(t *testing.T, a app, m *machine, port int) {
			ctx, cancel := context.WithCancel(context.Background())
			m.interruptAt, m.interrupt = "kind create cluster --name kfleet-2", cancel
			if err := a.run(ctx, quickstartArgs(2, port)); err == nil {
				t.Fatal("quickstart reported success")
			}
			m.interruptAt = ""
			recreate(m, "kfleet-2")
		},
		"after an unfinished cleanup": func(t *testing.T, a app, m *machine, port int) {
			mustRun(t, a, quickstartArgs(3, port)...)
			m.failAt = "kind delete cluster --name kfleet-3"
			if err := a.run(context.Background(), []string{"cleanup"}); err == nil {
				t.Fatal("cleanup reported success")
			}
			m.failAt = ""
			recreate(m, "kfleet-2")
		},
	} {
		t.Run(name, func(t *testing.T) {
			m := &machine{}
			a, port := quickstartApp(t, m, healthyHub("kfleet-1", "kfleet-2", "kfleet-3"))
			steps(t, a, m, port)
			mustRun(t, a, "cleanup")
			if !slices.Equal(m.clusters, []string{"kfleet-2"}) {
				t.Fatalf("clusters left = %v, want only the user's kfleet-2", m.clusters)
			}
		})
	}
}

// Creating a cluster takes a while. When the next one appeared in that time,
// kind refused to create it and quickstart deleted it as unfinished.
func TestQuickstartKeepsAClusterMadeMeanwhile(t *testing.T) {
	for _, during := range []string{"kind create cluster --name kfleet-1", "kind create cluster --name kfleet-2"} {
		m := &machine{}
		m.meanwhile = map[string]func(){during: func() { _ = m.create("kfleet-2") }}
		a, port := quickstartApp(t, m, healthyHub("kfleet-1", "kfleet-2"))
		_ = a.run(context.Background(), quickstartArgs(2, port))
		mustRun(t, a, "cleanup")
		if !slices.Equal(m.clusters, []string{"kfleet-2"}) {
			t.Errorf("%s: clusters left = %v, want only the user's kfleet-2", during, m.clusters)
		}
	}
}

func TestCleanupDoesNotTouchAClusterQuickstartDidNotReach(t *testing.T) {
	m := &machine{clusters: []string{"kfleet-2"}, failAt: "kind create cluster --name kfleet-1"}
	a, port := quickstartApp(t, m, healthyHub())
	if err := a.run(context.Background(), quickstartArgs(2, port)); err == nil {
		t.Fatal("quickstart reported success")
	}
	mustRun(t, a, "cleanup")
	if commands := strings.Join(m.runs, "\n"); strings.Contains(commands, "helm uninstall") {
		t.Errorf("cleanup uninstalled kfleet from a cluster that quickstart never used:\n%s", commands)
	}
}

// When quickstart is killed while kind creates a cluster, nothing tells its
// half-made cluster from one that the user made since.
func TestUnfinishedClusterIsLeftToTheUser(t *testing.T) {
	m := &machine{failAt: "kind delete cluster"}
	a, port := quickstartApp(t, m, healthyHub("kfleet-1"))
	ctx, cancel := context.WithCancel(context.Background())
	m.interruptAt, m.interrupt = "kind create cluster --name kfleet-1", cancel
	if err := a.run(ctx, quickstartArgs(1, port)); err == nil {
		t.Fatal("quickstart reported success")
	}
	m.failAt, m.interruptAt = "", ""

	const command = "kind delete cluster --name kfleet-1"
	if err := a.run(context.Background(), quickstartArgs(1, port)); err == nil || !strings.Contains(err.Error(), command) {
		t.Errorf("quickstart error = %v, want it to mention %q", err, command)
	}
	stdout := &bytes.Buffer{}
	a.stdout = stdout
	mustRun(t, a, "cleanup")
	if !slices.Equal(m.clusters, []string{"kfleet-1"}) || !strings.Contains(stdout.String(), command) {
		t.Errorf("clusters left = %v, output = %q, want kfleet-1 kept and %q", m.clusters, stdout, command)
	}
}

// kind cannot remove a cluster it failed to create when Docker has stopped.
// Quickstart forgot that cluster, and every later quickstart and cleanup failed.
func TestQuickstartRemembersAClusterWhenDockerStops(t *testing.T) {
	m := &machine{}
	m.meanwhile = map[string]func(){"kind create cluster --name kfleet-1": func() {
		_ = m.create("kfleet-1")
		m.dockerDown = true
	}}
	a, port := quickstartApp(t, m, healthyHub("kfleet-1"))
	if err := a.run(context.Background(), quickstartArgs(1, port)); err == nil {
		t.Fatal("quickstart reported success")
	}
	m.dockerDown = false

	const command = "kind delete cluster --name kfleet-1"
	if err := a.run(context.Background(), quickstartArgs(1, port)); err == nil || !strings.Contains(err.Error(), command) {
		t.Errorf("quickstart error = %v, want it to mention %q", err, command)
	}
	stdout := &bytes.Buffer{}
	a.stdout = stdout
	mustRun(t, a, "cleanup")
	if !strings.Contains(stdout.String(), command) {
		t.Errorf("cleanup output = %q, want it to mention %q", stdout, command)
	}
}

// The user can also replace a cluster while cleanup deletes another one.
func TestCleanupChecksAClusterRightBeforeItDeletesIt(t *testing.T) {
	m := &machine{}
	a, port := quickstartApp(t, m, healthyHub("kfleet-1", "kfleet-2"))
	mustRun(t, a, quickstartArgs(2, port)...)
	m.meanwhile = map[string]func(){"kind delete cluster --name kfleet-1": func() {
		m.remove("kfleet-2")
		_ = m.create("kfleet-2")
	}}
	mustRun(t, a, "cleanup")
	if !slices.Equal(m.clusters, []string{"kfleet-2"}) {
		t.Fatalf("clusters left = %v, want the user's kfleet-2", m.clusters)
	}
}

// kind pulls an image before it creates containers. After Ctrl-C in that time, a
// cluster with the same name is the user's.
func TestInterruptedQuickstartDeletesNothing(t *testing.T) {
	m := &machine{}
	a, port := quickstartApp(t, m, healthyHub("kfleet-1"))
	ctx, cancel := context.WithCancel(context.Background())
	m.meanwhile = map[string]func(){"kind create cluster --name kfleet-1": func() {
		_ = m.create("kfleet-1")
		cancel()
	}}
	const command = "kind delete cluster --name kfleet-1"
	if err := a.run(ctx, quickstartArgs(1, port)); err == nil || !strings.Contains(err.Error(), command) {
		t.Errorf("quickstart error = %v, want it to mention %q", err, command)
	}
	mustRun(t, a, "cleanup")
	if !slices.Equal(m.clusters, []string{"kfleet-1"}) {
		t.Fatalf("clusters left = %v, want the user's kfleet-1", m.clusters)
	}
}

func TestCleanupNamesAClusterItCannotFind(t *testing.T) {
	m := &machine{}
	a, port := quickstartApp(t, m, healthyHub("kfleet-1"))
	mustRun(t, a, quickstartArgs(1, port)...)
	m.remove("kfleet-1")
	stdout := &bytes.Buffer{}
	a.stdout = stdout
	mustRun(t, a, "cleanup")
	if !strings.Contains(stdout.String(), "kfleet-1") {
		t.Errorf("output = %q, want it to mention kfleet-1", stdout)
	}
}

func TestCleanupDoesNotHideAnUnreadableState(t *testing.T) {
	a, _, _ := newTestApp(t, &machine{clusters: []string{"kfleet-1"}})
	if err := os.WriteFile(a.statePath, []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"cleanup"}, quickstartArgs(1, 8080)} {
		if err := a.run(context.Background(), args); err == nil || !strings.Contains(err.Error(), a.statePath) {
			t.Errorf("%s: error = %v, want it to name %s", args[0], err, a.statePath)
		}
	}
}
