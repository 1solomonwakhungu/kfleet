package main

import (
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

const runHubEnv = "KFLEET_TEST_RUN_HUB"

// TestMain lets tests run the real hub entry point in a child process.
func TestMain(m *testing.M) {
	if os.Getenv(runHubEnv) == "1" {
		main()
		return
	}
	os.Exit(m.Run())
}

// A request that outlasts the shutdown timeout must not stop the hub from
// closing its database. An unclosed database keeps its -wal file, which SQLite
// replays onto whatever kfleet.db is there at the next start.
func TestShutdownTimeoutStillClosesDatabase(t *testing.T) {
	directory := t.TempDir()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	address := listener.Addr().String()
	_ = listener.Close()

	hub := exec.Command(os.Args[0])
	hub.Dir = directory
	hub.Env = append(os.Environ(),
		runHubEnv+"=1",
		"KFLEET_LISTEN_ADDR="+address,
		"KFLEET_DB_PATH="+filepath.Join(directory, "kfleet.db"),
	)
	if err := hub.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = hub.Process.Kill() })

	deadline := time.Now().Add(10 * time.Second)
	for {
		response, err := http.Get("http://" + address + "/readyz")
		if err == nil {
			_ = response.Body.Close()
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("hub never became ready: %v", err)
		}
		time.Sleep(20 * time.Millisecond)
	}
	if _, err := os.Stat(filepath.Join(directory, "kfleet.db-wal")); err != nil {
		t.Fatalf("the running hub should have a -wal file: %v", err)
	}

	// A login request whose body never arrives stays in flight.
	conn, err := net.Dial("tcp", address)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	if _, err := fmt.Fprintf(conn, "POST /api/v1/auth/login HTTP/1.1\r\nHost: %s\r\nContent-Type: application/json\r\nContent-Length: 100\r\n\r\n{", address); err != nil {
		t.Fatal(err)
	}
	time.Sleep(200 * time.Millisecond)

	if err := hub.Process.Signal(syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	_ = hub.Wait()
	for _, name := range []string{"kfleet.db-wal", "kfleet.db-shm"} {
		if _, err := os.Stat(filepath.Join(directory, name)); !os.IsNotExist(err) {
			t.Errorf("%s is still there after shutdown (stat error: %v)", name, err)
		}
	}
}
