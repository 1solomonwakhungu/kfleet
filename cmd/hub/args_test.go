package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Anything but "mcp" used to be ignored, so asking the hub for its version
// started a server and created a database in the current directory.
func TestArgumentsDoNotStartTheServer(t *testing.T) {
	binary := filepath.Join(t.TempDir(), "hub")
	if output, err := exec.Command("go", "build", "-o", binary, ".").CombinedOutput(); err != nil {
		t.Fatalf("build hub: %v\n%s", err, output)
	}

	for _, test := range []struct {
		argument   string
		wantOutput string
		wantCode   int
	}{
		{argument: "--help", wantOutput: "Usage:"},
		{argument: "-h", wantOutput: "Usage:"},
		{argument: "help", wantOutput: "Usage:"},
		{argument: "--version", wantOutput: "kfleet hub dev"},
		{argument: "version", wantOutput: "kfleet hub dev"},
		{argument: "bogus", wantOutput: `unknown argument "bogus"`, wantCode: 2},
	} {
		t.Run(test.argument, func(t *testing.T) {
			t.Parallel()
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			directory := t.TempDir()
			command := exec.CommandContext(ctx, binary, test.argument)
			command.Dir = directory
			command.Env = append(os.Environ(), "KFLEET_LISTEN_ADDR=127.0.0.1:0")
			output, _ := command.CombinedOutput()
			if ctx.Err() != nil {
				t.Fatalf("hub kept running:\n%s", output)
			}
			if code := command.ProcessState.ExitCode(); code != test.wantCode {
				t.Errorf("exit code = %d, want %d", code, test.wantCode)
			}
			if !strings.Contains(string(output), test.wantOutput) {
				t.Errorf("output = %q, want it to contain %q", output, test.wantOutput)
			}
			entries, err := os.ReadDir(directory)
			if err != nil {
				t.Fatal(err)
			}
			if len(entries) != 0 {
				t.Errorf("hub created %s", entries[0].Name())
			}
		})
	}
}
