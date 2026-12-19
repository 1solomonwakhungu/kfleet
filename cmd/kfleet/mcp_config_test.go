package main

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

func TestMCPConfigDefaultClaudeDesktop(t *testing.T) {
	a, stdout, stderr := newTestApp(t, &fakeRunner{})
	if err := a.run(context.Background(), []string{"mcp-config"}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	var cfg mcpServersConfig
	if err := json.Unmarshal(stdout.Bytes(), &cfg); err != nil {
		t.Fatalf("stdout is not valid JSON: %v\noutput:\n%s", err, stdout.String())
	}

	entry, ok := cfg.MCPServers["kfleet"]
	if !ok {
		t.Fatalf("expected server key 'kfleet', got %+v", cfg.MCPServers)
	}
	if entry.Command != "kfleet" || len(entry.Args) != 1 || entry.Args[0] != "mcp" {
		t.Fatalf("unexpected command/args: %+v", entry)
	}
	if entry.Env["KFLEET_HUB_URL"] != defaultLocalHubURL {
		t.Fatalf("KFLEET_HUB_URL = %q, want %q", entry.Env["KFLEET_HUB_URL"], defaultLocalHubURL)
	}
	if entry.Env["KFLEET_HUB_USERNAME"] != "mcp-reader" {
		t.Fatalf("KFLEET_HUB_USERNAME = %q, want mcp-reader", entry.Env["KFLEET_HUB_USERNAME"])
	}
	if entry.Env["KFLEET_HUB_PASSWORD"] == "" {
		t.Fatalf("expected placeholder KFLEET_HUB_PASSWORD")
	}
	if _, hasTenant := entry.Env["KFLEET_TENANT_ID"]; hasTenant {
		t.Fatalf("unexpected KFLEET_TENANT_ID when --tenant not set")
	}
	if !strings.Contains(stderr.String(), "Claude Desktop") {
		t.Fatalf("expected Claude Desktop hint on stderr, got %q", stderr.String())
	}
	if !strings.Contains(stderr.String(), "read_only") {
		t.Fatalf("expected read_only security hint on stderr, got %q", stderr.String())
	}
}

func TestMCPConfigUsesRecordedQuickstartHubURL(t *testing.T) {
	a, stdout, _ := newTestApp(t, &fakeRunner{})
	if err := a.writeState(state{Clusters: 3, Port: 9090}); err != nil {
		t.Fatal(err)
	}

	if err := a.run(context.Background(), []string{"mcp-config", "--client", "cursor"}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	var cfg mcpServersConfig
	if err := json.Unmarshal(stdout.Bytes(), &cfg); err != nil {
		t.Fatalf("invalid JSON: %v", err)
	}
	if got := cfg.MCPServers["kfleet"].Env["KFLEET_HUB_URL"]; got != "http://127.0.0.1:9090" {
		t.Fatalf("KFLEET_HUB_URL = %q, want http://127.0.0.1:9090", got)
	}
}

func TestMCPConfigDemoOverridesRecordedQuickstart(t *testing.T) {
	a, stdout, stderr := newTestApp(t, &fakeRunner{})
	if err := a.writeState(state{Clusters: 3, Port: 9090}); err != nil {
		t.Fatal(err)
	}

	if err := a.run(context.Background(), []string{"mcp-config", "--client", "cursor", "--demo"}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	var cfg mcpServersConfig
	if err := json.Unmarshal(stdout.Bytes(), &cfg); err != nil {
		t.Fatalf("invalid JSON: %v", err)
	}
	entry, ok := cfg.MCPServers["kfleet-demo"]
	if !ok {
		t.Fatalf("expected server key 'kfleet-demo', got %+v", cfg.MCPServers)
	}
	if entry.Env["KFLEET_HUB_URL"] != defaultDemoHubURL {
		t.Fatalf("KFLEET_HUB_URL = %q, want %q", entry.Env["KFLEET_HUB_URL"], defaultDemoHubURL)
	}
	if _, hasUser := entry.Env["KFLEET_HUB_USERNAME"]; hasUser {
		t.Fatalf("demo config should not include KFLEET_HUB_USERNAME")
	}
	if _, hasPass := entry.Env["KFLEET_HUB_PASSWORD"]; hasPass {
		t.Fatalf("demo config should not include KFLEET_HUB_PASSWORD")
	}
	if !strings.Contains(stderr.String(), "Cursor") {
		t.Fatalf("expected Cursor hint on stderr, got %q", stderr.String())
	}
	if !strings.Contains(stderr.String(), "zero credentials") {
		t.Fatalf("expected zero credentials hint on stderr, got %q", stderr.String())
	}
}

func TestMCPConfigCommandFormats(t *testing.T) {
	tests := []struct {
		name           string
		args           []string
		wantStdout     string
		wantStderrPart string
	}{
		{
			name:           "claude-code demo default command",
			args:           []string{"mcp-config", "--client", "claude-code", "--demo"},
			wantStdout:     "claude mcp add kfleet-demo -e KFLEET_HUB_URL=https://kfleet.sullylab.de -- kfleet mcp\n",
			wantStderrPart: "Claude Code",
		},
		{
			name:           "claude-code custom hub and tenant command",
			args:           []string{"mcp-config", "--client", "claude-code", "--hub-url", "https://hub.example.com/", "--tenant", "team-platform"},
			wantStdout:     "claude mcp add kfleet -e KFLEET_HUB_URL=https://hub.example.com -e KFLEET_HUB_USERNAME=mcp-reader -e KFLEET_HUB_PASSWORD=replace-with-read-only-password -e KFLEET_TENANT_ID=team-platform -- kfleet mcp\n",
			wantStderrPart: "https://hub.example.com/admin/users",
		},
		{
			name:           "codex demo default command",
			args:           []string{"mcp-config", "--client", "codex", "--demo"},
			wantStdout:     "codex mcp add kfleet-demo --env KFLEET_HUB_URL=https://kfleet.sullylab.de -- kfleet mcp\n",
			wantStderrPart: "Codex CLI",
		},
		{
			name:           "codex custom hub and tenant command",
			args:           []string{"mcp-config", "--client", "codex", "--hub-url", "https://hub.example.com", "--tenant", "prod-eu"},
			wantStdout:     "codex mcp add kfleet --env KFLEET_HUB_URL=https://hub.example.com --env KFLEET_HUB_USERNAME=mcp-reader --env KFLEET_HUB_PASSWORD=replace-with-read-only-password --env KFLEET_TENANT_ID=prod-eu -- kfleet mcp\n",
			wantStderrPart: "Codex CLI",
		},
		{
			name:           "codex demo with tenant containing space is shell quoted",
			args:           []string{"mcp-config", "--client", "codex", "--demo", "--tenant", "team alpha"},
			wantStdout:     "codex mcp add kfleet-demo --env KFLEET_HUB_URL=https://kfleet.sullylab.de --env 'KFLEET_TENANT_ID=team alpha' -- kfleet mcp\n",
			wantStderrPart: "Codex CLI",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			a, stdout, stderr := newTestApp(t, &fakeRunner{})
			if err := a.run(context.Background(), tc.args); err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if stdout.String() != tc.wantStdout {
				t.Fatalf("stdout =\n%q\nwant:\n%q", stdout.String(), tc.wantStdout)
			}
			if !strings.Contains(stderr.String(), tc.wantStderrPart) {
				t.Fatalf("stderr = %q, want substring %q", stderr.String(), tc.wantStderrPart)
			}
		})
	}
}

func TestMCPConfigCodexTOML(t *testing.T) {
	tests := []struct {
		name           string
		args           []string
		wantStdout     string
		wantStderrPart string
	}{
		{
			name: "codex demo toml",
			args: []string{"mcp-config", "--client", "codex", "--demo", "--format", "toml"},
			wantStdout: `[mcp_servers.kfleet-demo]
command = "kfleet"
args = ["mcp"]

[mcp_servers.kfleet-demo.env]
KFLEET_HUB_URL = "https://kfleet.sullylab.de"
`,
			wantStderrPart: "~/.codex/config.toml",
		},
		{
			name: "codex custom hub and tenant toml",
			args: []string{"mcp-config", "--client", "codex", "--hub-url", "https://hub.example.com/", "--tenant", "prod-eu", "--format", "toml"},
			wantStdout: `[mcp_servers.kfleet]
command = "kfleet"
args = ["mcp"]

[mcp_servers.kfleet.env]
KFLEET_HUB_URL = "https://hub.example.com"
KFLEET_HUB_USERNAME = "mcp-reader"
KFLEET_HUB_PASSWORD = "replace-with-read-only-password"
KFLEET_TENANT_ID = "prod-eu"
`,
			wantStderrPart: "~/.codex/config.toml",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			a, stdout, stderr := newTestApp(t, &fakeRunner{})
			if err := a.run(context.Background(), tc.args); err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if stdout.String() != tc.wantStdout {
				t.Fatalf("stdout =\n%s\nwant:\n%s", stdout.String(), tc.wantStdout)
			}
			if !strings.Contains(stderr.String(), tc.wantStderrPart) {
				t.Fatalf("stderr = %q, want substring %q", stderr.String(), tc.wantStderrPart)
			}
		})
	}
}

func TestMCPConfigJSONFormatForJSONClients(t *testing.T) {
	clients := []string{"claude-desktop", "cursor", "claude-code"}
	for _, client := range clients {
		t.Run(client, func(t *testing.T) {
			a, stdout, stderr := newTestApp(t, &fakeRunner{})
			args := []string{
				"mcp-config",
				"--client", client,
				"--format", "json",
				"--hub-url", "https://kfleet.internal:8443/",
				"--tenant", "acme-prod",
			}
			if err := a.run(context.Background(), args); err != nil {
				t.Fatalf("client %s: unexpected error: %v", client, err)
			}

			var cfg mcpServersConfig
			if err := json.Unmarshal(stdout.Bytes(), &cfg); err != nil {
				t.Fatalf("client %s: invalid JSON: %v\n%s", client, err, stdout.String())
			}
			entry, ok := cfg.MCPServers["kfleet"]
			if !ok {
				t.Fatalf("client %s: missing kfleet server entry", client)
			}
			if entry.Env["KFLEET_HUB_URL"] != "https://kfleet.internal:8443" {
				t.Fatalf("KFLEET_HUB_URL = %q", entry.Env["KFLEET_HUB_URL"])
			}
			if entry.Env["KFLEET_TENANT_ID"] != "acme-prod" {
				t.Fatalf("KFLEET_TENANT_ID = %q", entry.Env["KFLEET_TENANT_ID"])
			}
			if entry.Env["KFLEET_HUB_USERNAME"] != "mcp-reader" {
				t.Fatalf("KFLEET_HUB_USERNAME = %q", entry.Env["KFLEET_HUB_USERNAME"])
			}
			if stderr.Len() == 0 {
				t.Fatalf("client %s: expected setup hint on stderr", client)
			}
		})
	}
}

func TestMCPConfigValidationErrors(t *testing.T) {
	tests := []struct {
		name    string
		args    []string
		wantErr string
	}{
		{
			name:    "invalid client",
			args:    []string{"mcp-config", "--client", "vscode"},
			wantErr: `unsupported client "vscode"`,
		},
		{
			name:    "invalid format",
			args:    []string{"mcp-config", "--format", "yaml"},
			wantErr: `unsupported format "yaml"`,
		},
		{
			name:    "command format rejected for claude-desktop",
			args:    []string{"mcp-config", "--client", "claude-desktop", "--format", "command"},
			wantErr: `format "command" is only supported for claude-code and codex`,
		},
		{
			name:    "command format rejected for cursor",
			args:    []string{"mcp-config", "--client", "cursor", "--format", "command"},
			wantErr: `format "command" is only supported for claude-code and codex`,
		},
		{
			name:    "toml format rejected for claude-desktop",
			args:    []string{"mcp-config", "--client", "claude-desktop", "--format", "toml"},
			wantErr: `format "toml" is only supported for codex`,
		},
		{
			name:    "toml format rejected for claude-code",
			args:    []string{"mcp-config", "--client", "claude-code", "--format", "toml"},
			wantErr: `format "toml" is only supported for codex`,
		},
		{
			name:    "json format rejected for codex",
			args:    []string{"mcp-config", "--client", "codex", "--format", "json"},
			wantErr: `use --format command or --format toml`,
		},
		{
			name:    "invalid hub-url scheme",
			args:    []string{"mcp-config", "--hub-url", "ftp://example.com"},
			wantErr: "invalid --hub-url",
		},
		{
			name:    "invalid hub-url missing host",
			args:    []string{"mcp-config", "--hub-url", "https://"},
			wantErr: "invalid --hub-url",
		},
		{
			name:    "hub-url with embedded user and password rejected",
			args:    []string{"mcp-config", "--hub-url", "https://admin:s3cr3t@kfleet.example.com"},
			wantErr: "embedded credentials",
		},
		{
			name:    "hub-url with embedded user rejected",
			args:    []string{"mcp-config", "--hub-url", "https://admin@kfleet.example.com"},
			wantErr: "embedded credentials",
		},
		{
			name:    "unexpected positional arg",
			args:    []string{"mcp-config", "extra"},
			wantErr: "unexpected arguments: extra",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			a, stdout, _ := newTestApp(t, &fakeRunner{})
			err := a.run(context.Background(), tc.args)
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("error = %v, want substring %q", err, tc.wantErr)
			}
			if strings.Contains(err.Error(), "s3cr3t") {
				t.Fatalf("error leaked secret password: %v", err)
			}
			if stdout.Len() != 0 {
				t.Fatalf("expected empty stdout on error, got %q", stdout.String())
			}
		})
	}
}

func TestMCPConfigHelp(t *testing.T) {
	for _, flagArg := range []string{"-h", "--help"} {
		a, stdout, _ := newTestApp(t, &fakeRunner{})
		if err := a.run(context.Background(), []string{"mcp-config", flagArg}); err != nil {
			t.Fatalf("flag %s: unexpected error: %v", flagArg, err)
		}
		out := stdout.String()
		for _, want := range []string{"kfleet mcp-config", "--client", "--demo", "--hub-url", "--tenant", "--format", "toml", defaultDemoHubURL} {
			if !strings.Contains(out, want) {
				t.Fatalf("flag %s: help %q missing %q", flagArg, out, want)
			}
		}
	}
}
