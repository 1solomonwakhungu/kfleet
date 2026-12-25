package hack

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// The cleanup script uninstalled kfleet from the current kubectl context, such
// as a production cluster, when a kfleet-N context did not exist.
func TestCleanupOnlyTouchesKindClusters(t *testing.T) {
	dir := t.TempDir()
	log := filepath.Join(dir, "commands.log")
	for _, name := range []string{"kind", "kubectl", "helm"} {
		stub := "#!/bin/sh\necho \"" + name + " $*\" >> '" + log + "'\n[ " + name + " != kubectl ]\n"
		if err := os.WriteFile(filepath.Join(dir, name), []byte(stub), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	script, err := os.ReadFile("cleanup.sh")
	if err != nil {
		t.Fatal(err)
	}
	// Keep away from the files of a real quickstart.
	command := exec.Command("bash", "-c", strings.ReplaceAll(string(script), "/tmp/", dir+"/"))
	command.Env = append(os.Environ(), "PATH="+dir+string(os.PathListSeparator)+os.Getenv("PATH"), "KFLEET_CLUSTERS=2")
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("cleanup.sh: %v\n%s", err, output)
	}
	commands, err := os.ReadFile(log)
	if err != nil {
		t.Fatal(err)
	}
	if want := "kind delete cluster --name kfleet-1\nkind delete cluster --name kfleet-2\n"; string(commands) != want {
		t.Errorf("commands = %q, want %q", commands, want)
	}
}
