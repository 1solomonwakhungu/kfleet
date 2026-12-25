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

func TestChartsRefuseTextWhereASwitchIsExpected(t *testing.T) {
	charts := map[string]struct {
		required string
		switches []string
	}{
		"kfleet-hub": {
			required: "registration.token=t",
			switches: []string{"auth.sessionCookieInsecure", "ingress.enabled", "ingress.tls.enabled", "persistence.enabled", "serviceAccount.create"},
		},
		"kfleet-agent": {
			required: "hub.url=https://hub.example.com,hub.token=t,cluster.name=c",
			switches: []string{"rbac.create", "serviceAccount.create"},
		},
	}
	for chart, test := range charts {
		for _, name := range test.switches {
			args := []string{"template", chart, chart, "--set", test.required}
			output, err := helm(t, append(args, "--set-string", name+"=false")...)
			if err == nil || !strings.Contains(output, name) {
				t.Errorf("%s: %s=\"false\" switches it on without an error", chart, name)
			}
			if output, err := helm(t, append(args, "--set-string", name+"=true")...); err != nil {
				t.Errorf("%s: %s=\"true\": %s", chart, name, output)
			}
			if output, err := helm(t, append(args, "--set", name+"=false")...); err != nil {
				t.Errorf("%s: %s=false: %s", chart, name, output)
			}
		}
	}
}

func TestHubRendersWithoutTLSSettings(t *testing.T) {
	output, err := helm(t, "template", "kfleet-hub", "kfleet-hub", "--set", "registration.token=t,ingress.tls=null")
	if err != nil {
		t.Error(output)
	}
}

// Kubernetes keeps a key that disappears from stringData, so credentials that
// were moved to an existing Secret would stay in the old one.
func TestHubSecretClearsCredentialsThatMoved(t *testing.T) {
	args := []string{"template", "kfleet-hub", "kfleet-hub", "--show-only", "templates/secret.yaml", "--set"}
	output, err := helm(t, append(args, "registration.existingSecret=mine,auth.bootstrapAdmin.existingSecret=mine")...)
	if err != nil {
		t.Fatal(output)
	}
	for _, key := range []string{"registration-token", "alert-webhook-url", "bootstrap-admin-username", "bootstrap-admin-email", "bootstrap-admin-password"} {
		if !strings.Contains(output, "\n  "+key+": \"\"\n") {
			t.Errorf("an earlier %s stays in the Secret:\n%s", key, output)
		}
	}
	output, err = helm(t, append(args, "registration.token=inline-token,auth.bootstrapAdmin.password=inline-password")...)
	if err != nil || !strings.Contains(output, `registration-token: "inline-token"`) || !strings.Contains(output, `bootstrap-admin-password: "inline-password"`) {
		t.Errorf("the Secret does not hold the values that were set:\n%s", output)
	}
}

func TestHubSecretKeepsCredentialsWhenItIsTheExistingSecret(t *testing.T) {
	output, err := helm(t, "template", "kfleet-hub", "kfleet-hub", "--show-only", "templates/secret.yaml",
		"--set", "registration.existingSecret=kfleet-hub,auth.bootstrapAdmin.existingSecret=kfleet-hub")
	if err != nil {
		t.Fatal(output)
	}
	if strings.Contains(output, "registration-token") || strings.Contains(output, "bootstrap-admin") {
		t.Errorf("an upgrade would empty the credentials that the hub uses:\n%s", output)
	}
}
