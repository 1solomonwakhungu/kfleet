package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"net/url"
	"strconv"
	"strings"
)

const (
	defaultDemoHubURL     = "https://kfleet.sullylab.de"
	defaultLocalHubURL    = "http://127.0.0.1:8080"
	trustNextStepHint     = `Read-only cluster access · zero central kubeconfigs · run "kfleet mcp-config --client claude-code" to connect your AI client`
	demoTrustNextStepHint = `Read-only cluster access · zero central kubeconfigs · run "kfleet mcp-config --client claude-code --demo" to try the live demo`
)

type mcpEnvVar struct {
	key   string
	value string
}

type mcpServerEntry struct {
	Command string            `json:"command"`
	Args    []string          `json:"args"`
	Env     map[string]string `json:"env"`
}

type mcpServersConfig struct {
	MCPServers map[string]mcpServerEntry `json:"mcpServers"`
}

func (a app) mcpConfig(args []string) error {
	flags := flag.NewFlagSet("mcp-config", flag.ContinueOnError)
	flags.SetOutput(a.stderr)
	flags.Usage = a.mcpConfigUsage

	clientFlag := flags.String("client", "claude-desktop", "MCP client: claude-code, claude-desktop, cursor, codex")
	hubURLFlag := flags.String("hub-url", "", "kfleet hub base URL")
	demo := flags.Bool("demo", false, "configure zero-credential connection to the public read-only demo hub")
	tenantFlag := flags.String("tenant", "", "optional KFLEET_TENANT_ID for tenant-scoped queries")
	formatFlag := flags.String("format", "", "output format: json, command, or toml (defaults per client)")

	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if flags.NArg() != 0 {
		return fmt.Errorf("unexpected arguments: %s", strings.Join(flags.Args(), " "))
	}

	client := strings.ToLower(strings.TrimSpace(*clientFlag))
	format, err := resolveMCPConfigFormat(client, strings.ToLower(strings.TrimSpace(*formatFlag)))
	if err != nil {
		return err
	}

	hubURL, err := a.resolveMCPHubURL(*hubURLFlag, *demo)
	if err != nil {
		return err
	}

	tenant := strings.TrimSpace(*tenantFlag)
	serverName := "kfleet"
	if *demo {
		serverName = "kfleet-demo"
	}

	envVars := buildMCPEnvVars(hubURL, *demo, tenant)

	switch format {
	case "json":
		envMap := make(map[string]string, len(envVars))
		for _, kv := range envVars {
			envMap[kv.key] = kv.value
		}
		cfg := mcpServersConfig{
			MCPServers: map[string]mcpServerEntry{
				serverName: {
					Command: "kfleet",
					Args:    []string{"mcp"},
					Env:     envMap,
				},
			},
		}
		encoded, marshalErr := json.MarshalIndent(cfg, "", "  ")
		if marshalErr != nil {
			return fmt.Errorf("encode MCP config: %w", marshalErr)
		}
		fmt.Fprintln(a.stdout, string(encoded))
	case "command":
		cmdLine, cmdErr := renderMCPAddCommand(client, serverName, envVars)
		if cmdErr != nil {
			return cmdErr
		}
		fmt.Fprintln(a.stdout, cmdLine)
	case "toml":
		fmt.Fprint(a.stdout, renderCodexTOML(serverName, envVars))
	}

	a.writeMCPConfigHint(client, format, hubURL, *demo)
	return nil
}

func (a app) mcpConfigUsage() {
	fmt.Fprintln(a.stdout, `Generate a ready-to-use MCP configuration or CLI command for AI clients.

Usage:
  kfleet mcp-config [--client CLIENT] [--demo] [--hub-url URL] [--tenant ID] [--format FORMAT]

Flags:
  --client   Target MCP client: claude-desktop (default), claude-code, cursor, codex
  --demo     Configure zero-credential access to the public read-only demo hub (`+defaultDemoHubURL+`)
  --hub-url  Hub base URL (defaults to demo URL with --demo, recorded quickstart hub, or `+defaultLocalHubURL+`)
  --tenant   Optional tenant ID exported as KFLEET_TENANT_ID
  --format   Output format: json, command, or toml (defaults to command for claude-code/codex, json for claude-desktop/cursor; codex supports command/toml)

Examples:
  kfleet mcp-config --client claude-code --demo
  kfleet mcp-config --client cursor --demo
  kfleet mcp-config --client codex --demo --format toml
  kfleet mcp-config --client codex --hub-url https://kfleet.example.com --tenant prod`)
}

func resolveMCPConfigFormat(client, format string) (string, error) {
	switch client {
	case "claude-desktop", "cursor":
		switch format {
		case "", "json":
			return "json", nil
		case "command":
			return "", fmt.Errorf("format %q is only supported for claude-code and codex; use --format json for %s", format, client)
		case "toml":
			return "", fmt.Errorf("format %q is only supported for codex; use --format json for %s", format, client)
		default:
			return "", fmt.Errorf("unsupported format %q; supported formats: json, command, toml", format)
		}
	case "claude-code":
		switch format {
		case "", "command":
			return "command", nil
		case "json":
			return "json", nil
		case "toml":
			return "", fmt.Errorf("format %q is only supported for codex; use --format command or --format json for claude-code", format)
		default:
			return "", fmt.Errorf("unsupported format %q; supported formats: json, command, toml", format)
		}
	case "codex":
		switch format {
		case "", "command":
			return "command", nil
		case "toml":
			return "toml", nil
		case "json":
			return "", errors.New(`format "json" is not supported for codex; Codex uses ~/.codex/config.toml — use --format command or --format toml`)
		default:
			return "", fmt.Errorf("unsupported format %q; supported formats: json, command, toml", format)
		}
	default:
		return "", fmt.Errorf("unsupported client %q; supported clients: claude-code, claude-desktop, cursor, codex", client)
	}
}

func (a app) resolveMCPHubURL(explicit string, demo bool) (string, error) {
	raw := strings.TrimSpace(explicit)
	if raw == "" {
		if demo {
			raw = defaultDemoHubURL
		} else if recorded, err := a.readState(); err == nil && recorded.Port > 0 {
			raw = fmt.Sprintf("http://127.0.0.1:%d", recorded.Port)
		} else {
			raw = defaultLocalHubURL
		}
	}

	raw = strings.TrimRight(raw, "/")
	parsed, err := url.Parse(raw)
	if err != nil {
		return "", errors.New("invalid --hub-url: must be an http:// or https:// URL")
	}
	if parsed.User != nil {
		return "", errors.New("invalid --hub-url: embedded credentials (user:pass@) are not allowed; use KFLEET_HUB_USERNAME and KFLEET_HUB_PASSWORD instead")
	}
	if (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return "", fmt.Errorf("invalid --hub-url %q: must be an http:// or https:// URL", explicit)
	}
	return raw, nil
}

func buildMCPEnvVars(hubURL string, demo bool, tenant string) []mcpEnvVar {
	vars := []mcpEnvVar{
		{key: "KFLEET_HUB_URL", value: hubURL},
	}
	if !demo {
		vars = append(vars,
			mcpEnvVar{key: "KFLEET_HUB_USERNAME", value: "mcp-reader"},
			mcpEnvVar{key: "KFLEET_HUB_PASSWORD", value: "replace-with-read-only-password"},
		)
	}
	if tenant != "" {
		vars = append(vars, mcpEnvVar{key: "KFLEET_TENANT_ID", value: tenant})
	}
	return vars
}

func renderMCPAddCommand(client, serverName string, envVars []mcpEnvVar) (string, error) {
	var parts []string
	var envFlag string
	switch client {
	case "claude-code":
		parts = []string{"claude", "mcp", "add", serverName}
		envFlag = "-e"
	case "codex":
		parts = []string{"codex", "mcp", "add", serverName}
		envFlag = "--env"
	default:
		return "", fmt.Errorf("command format is not supported for client %q", client)
	}
	for _, kv := range envVars {
		parts = append(parts, envFlag, shellQuote(kv.key+"="+kv.value))
	}
	parts = append(parts, "--", "kfleet", "mcp")
	return strings.Join(parts, " "), nil
}

func renderCodexTOML(serverName string, envVars []mcpEnvVar) string {
	var b strings.Builder
	fmt.Fprintf(&b, "[mcp_servers.%s]\n", serverName)
	b.WriteString("command = \"kfleet\"\n")
	b.WriteString("args = [\"mcp\"]\n")
	if len(envVars) > 0 {
		fmt.Fprintf(&b, "\n[mcp_servers.%s.env]\n", serverName)
		for _, kv := range envVars {
			fmt.Fprintf(&b, "%s = %s\n", kv.key, strconv.Quote(kv.value))
		}
	}
	return b.String()
}

func (a app) writeMCPConfigHint(client, format, hubURL string, demo bool) {
	switch client {
	case "claude-desktop":
		fmt.Fprintln(a.stderr, "Hint: add this to your Claude Desktop config (~/Library/Application Support/Claude/claude_desktop_config.json on macOS, ~/.config/Claude/claude_desktop_config.json on Linux).")
	case "cursor":
		fmt.Fprintln(a.stderr, "Hint: add this to your Cursor MCP config (~/.cursor/mcp.json or .cursor/mcp.json).")
	case "claude-code":
		if format == "command" {
			fmt.Fprintln(a.stderr, "Hint: run the command above to register kfleet with Claude Code.")
		} else {
			fmt.Fprintln(a.stderr, "Hint: add this to .mcp.json (project) or ~/.claude.json (user) for Claude Code.")
		}
	case "codex":
		if format == "command" {
			fmt.Fprintln(a.stderr, "Hint: run the command above to register kfleet with Codex CLI.")
		} else {
			fmt.Fprintln(a.stderr, "Hint: add this to your Codex config (~/.codex/config.toml).")
		}
	}

	if demo {
		fmt.Fprintln(a.stderr, "Demo hub: zero credentials required · read-only synthetic fleet.")
	} else {
		fmt.Fprintf(a.stderr, "Security: create a dedicated read_only user at %s/admin/users and replace the placeholder credentials.\n", hubURL)
	}
}

func isShellSafeRune(r rune) bool {
	switch {
	case r >= 'a' && r <= 'z':
		return true
	case r >= 'A' && r <= 'Z':
		return true
	case r >= '0' && r <= '9':
		return true
	case r == '_' || r == '.' || r == '/' || r == ':' || r == '@' || r == '=' || r == '-':
		return true
	default:
		return false
	}
}

func shellQuote(value string) string {
	if value == "" {
		return "''"
	}
	for _, r := range value {
		if !isShellSafeRune(r) {
			return "'" + strings.ReplaceAll(value, "'", `'\''`) + "'"
		}
	}
	return value
}
