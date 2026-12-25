// Package charts tests the Helm charts by rendering them.
package charts

import (
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func helm(t *testing.T, args ...string) (string, error) {
	t.Helper()
	if _, err := exec.LookPath("helm"); err != nil {
		t.Skip("helm is not installed")
	}
	// Go caches a passing test until a file that the test itself read changes.
	for _, chart := range []string{"kfleet-hub", "kfleet-agent"} {
		err := filepath.WalkDir(chart, func(path string, entry fs.DirEntry, err error) error {
			if err == nil && !entry.IsDir() {
				_, err = os.ReadFile(path)
			}
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	command := exec.Command("helm", args...)
	command.Env = append(os.Environ(), "KUBECONFIG="+os.DevNull)
	output, err := command.CombinedOutput()
	return string(output), err
}

func TestAgentRejectsClusterLabelsThatAreNotStrings(t *testing.T) {
	args := []string{"template", "kfleet-agent", "kfleet-agent", "--set", "hub.url=https://hub.example.com,hub.token=t,cluster.name=c"}
	for _, label := range []string{"tier=1", "gpu=true"} {
		output, err := helm(t, append(args, "--set", "cluster.labels."+label)...)
		if err == nil || !strings.Contains(output, "--set-string") {
			t.Errorf("label %s: the agent would not start with it, but the chart says %q", label, output)
		}
		if output, err := helm(t, append(args, "--set-string", "cluster.labels."+label)...); err != nil {
			t.Errorf("label %s as a string: %s", label, output)
		}
	}
}

func TestHubRejectsAnUnknownBootstrapSecretValue(t *testing.T) {
	output, err := helm(t, "template", "kfleet-hub", "kfleet-hub", "--set", "registration.token=t,auth.existingSecret=my-admin")
	if err == nil || !strings.Contains(output, "auth.bootstrapAdmin.existingSecret") {
		t.Errorf("the hub would start without an account, but the chart says %q", output)
	}
}

func TestHubNotesGiveTheAgentAReachableAddress(t *testing.T) {
	args := []string{"install", "kfleet-hub", "kfleet-hub", "--dry-run=client", "--namespace", "fleet", "--set", "registration.token=t"}
	notes, err := helm(t, args...)
	if err != nil {
		t.Fatal(notes)
	}
	if !strings.Contains(notes, "--set hub.url=http://kfleet-hub.fleet.svc:8080 ") {
		t.Errorf("notes without an ingress do not use the address inside the cluster:\n%s", notes)
	}
	notes, err = helm(t, append(args, "--set", "ingress.enabled=true,ingress.tls.enabled=true,ingress.hosts[0].host=kfleet.example.com")...)
	if err != nil {
		t.Fatal(notes)
	}
	if !strings.Contains(notes, "--set hub.url=https://kfleet.example.com ") {
		t.Errorf("notes with an ingress do not use its address:\n%s", notes)
	}
}
