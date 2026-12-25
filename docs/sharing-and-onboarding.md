# Onboarding and sharing workflows

kfleet is built so platform engineers, SREs, and application teams can evaluate the control plane quickly, verify its read-only cluster boundary up front, and share incident context across the web UI and AI clients without distributing kubeconfigs.

## Try kfleet without installing a cluster

- **Hosted browser demo (zero install):** Open [https://kfleet.sullylab.de](https://kfleet.sullylab.de) to explore three synthetic clusters (`demo-us-central`, `demo-eu-west`, `demo-edge-lab`) with degraded workloads, policy/drift findings, alerts, and synthetic pod logs. No login is required, and all write HTTP methods return `405 Method Not Allowed`. See [Public read-only demo](public-demo.md) for the full runtime boundary.
- **10-second demo MCP tryout:** With just the `kfleet` CLI (no cluster or agent installation required), generate a zero-credential MCP configuration pointed at the public demo hub:

```bash
kfleet mcp-config --client claude-code --demo
kfleet mcp-config --client codex --demo
kfleet mcp-config --client codex --demo --format toml
kfleet mcp-config --client cursor --demo
kfleet mcp-config --client claude-desktop --demo
```

- **Local multi-cluster stack:** Run `kfleet quickstart` to create local `kind` clusters, deploy the hub and agents via Helm, and start a port-forward. When ready, `kfleet mcp-config` automatically detects the recorded quickstart hub port.

## Connecting AI clients with `kfleet mcp-config`

`kfleet mcp-config` writes clean, copy-ready output to `stdout` and concise setup hints to `stderr`:

| Client | Default format | Supported formats |
| --- | --- | --- |
| `claude-desktop` | `json` (`mcpServers`) | `json` |
| `cursor` | `json` (`mcpServers`) | `json` |
| `claude-code` | `command` (`claude mcp add ...`) | `command`, `json` |
| `codex` | `command` (`codex mcp add ...`) | `command`, `toml` (`~/.codex/config.toml`) |

Key flags:

- `--demo`: points at `https://kfleet.sullylab.de` using server name `kfleet-demo` with no credentials.
- `--hub-url URL`: targets a specific hub (embedded `user:pass@` URL credentials are rejected; pass credentials via `KFLEET_HUB_USERNAME` and `KFLEET_HUB_PASSWORD`).
- `--tenant ID`: exports `KFLEET_TENANT_ID` for tenant-scoped queries.
- `--format`: overrides the output format (`json`, `command`, or `toml`).

## Read-only cluster RBAC posture

- **Zero central kubeconfigs:** The hub never stores kubeconfigs, service account tokens, or cluster certificates. Agents connect outbound to the hub over HTTPS and WebSocket.
- **3-rule read-only `ClusterRole`:** Each agent only requests `list` on `pods`, `services`, `nodes`, `events`, `namespaces`, and `deployments`, plus `get` on `pods/log`. It cannot read `Secrets` or `ConfigMaps` and holds no write verbs.
- **Read-only MCP access:** All 13 MCP tools carry read-only tool annotations, and teams can provision dedicated `read_only` hub users at `/admin/users` for AI clients and unlimited read-only viewers. See [Hub authentication and authorization](authentication.md).

## Web UI onboarding and triage

- **Zero-cluster quickstart onboarding:** A fresh hub with no registered agents displays guided setup steps instead of an empty table.
- **Fleet Triage (Needs Attention):** Highlights degraded or unreachable clusters, firing alerts, and failing high-severity policy checks at the top of the fleet view.
- **Plain-English diagnostics:** Surfaces clear explanations alongside Kubernetes pod phases, container restart reasons, and Warning events, paired with `previous`, `tailLines`, and `sinceSeconds` pod log controls.

## Sharing incident context across UI and MCP

- **1-click Markdown incident brief:** Copy a formatted incident summary directly from the web UI or generate one from an AI client with the `share_incident_brief` MCP prompt.
- **Self-contained read-only HTML snapshot:** Export a standalone HTML snapshot of cluster state that teammates can open offline or attach to incident tickets without needing hub access.
- **Deep links between UI and MCP:** MCP tool responses include deep links directly to the relevant cluster, namespace, pod, or log view in the web UI, while the cluster detail view provides a 1-click "Copy MCP Prompt for AI" action (referencing `diagnose_cluster` and `get_pod_logs`) alongside the server's built-in MCP prompts (`triage_fleet`, `investigate_cluster`, `share_incident_brief`).
