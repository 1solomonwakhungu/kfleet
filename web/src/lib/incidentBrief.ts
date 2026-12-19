import type { Alert } from '@/types/alert'
import type { Cluster, ClusterNode } from '@/types/cluster'
import type { PolicyResult } from '@/types/policy'
import type { EventInfo, PodInfo } from '@/types/resources'
import { diagnoseCluster, summarizeClusterHealth, type DiagnosticFinding } from './diagnostics'

export interface IncidentBriefInput {
  cluster: Cluster
  nodes?: ClusterNode[]
  pods?: PodInfo[]
  events?: EventInfo[]
  findings?: DiagnosticFinding[]
  url?: string
  namespace?: string
  generatedAt?: string
  includeAttribution?: boolean
}

export interface FleetBriefInput {
  clusters: Cluster[]
  alerts?: Alert[]
  failingPolicies?: PolicyResult[]
  url?: string
  generatedAt?: string
  includeAttribution?: boolean
}

export interface McpPromptInput {
  cluster: Cluster
  namespace?: string
  pod?: string
  findings?: DiagnosticFinding[]
}

const SENSITIVE_PATTERNS: Array<{ pattern: RegExp; replacement: string }> = [
  // PEM private keys
  {
    pattern: /-----BEGIN [A-Z0-9 ]*PRIVATE KEY-----[\s\S]*?-----END [A-Z0-9 ]*PRIVATE KEY-----/g,
    replacement: '[REDACTED_PRIVATE_KEY]',
  },
  // Authorization: Bearer <token> or standalone Bearer <token>
  {
    pattern: /(\bAuthorization\s*:\s*Bearer\s+)[^\s"'`]+/gi,
    replacement: '$1[REDACTED]',
  },
  {
    pattern: /(\bBearer\s+)[A-Za-z0-9\-._~+/]+=*/g,
    replacement: '$1[REDACTED]',
  },
  // JWTs (header.payload.signature)
  {
    pattern: /\beyJ[A-Za-z0-9_-]{8,}\.[A-Za-z0-9_-]{8,}\.[A-Za-z0-9_-]{8,}\b/g,
    replacement: '[REDACTED_JWT]',
  },
  // Well-known secret/token prefixes (GitHub, OpenAI/Stripe, AWS, Slack, kfleet)
  {
    pattern: /\b(?:ghp|gho|ghu|ghs|ghr)_[A-Za-z0-9]{16,}\b/g,
    replacement: '[REDACTED_TOKEN]',
  },
  {
    pattern: /\bgithub_pat_[A-Za-z0-9_]{20,}\b/g,
    replacement: '[REDACTED_TOKEN]',
  },
  {
    pattern: /\bsk-[A-Za-z0-9_-]{16,}\b/g,
    replacement: '[REDACTED_KEY]',
  },
  {
    pattern: /\bAKIA[0-9A-Z]{16}\b/g,
    replacement: '[REDACTED_AWS_KEY]',
  },
  {
    pattern: /\bxox[baprs]-[A-Za-z0-9-]{10,}\b/g,
    replacement: '[REDACTED_TOKEN]',
  },
  {
    pattern: /\bkfleet_[A-Za-z0-9_-]{12,}\b/g,
    replacement: '[REDACTED_TOKEN]',
  },
  // Generic key=value, key: value, and JSON "key":"value" secrets
  {
    pattern:
      /(\b(?:[A-Za-z0-9]+[_-])*(?:password|passwd|secret|token|api[_-]?key|access[_-]?key|client[_-]?secret)["']?\s*[:=]\s*)(?:"[^"]*"|'[^']*'|[^\s,;&"'}\]]+)/gi,
    replacement: '$1[REDACTED]',
  },
]

export function redactSensitiveText(input: string): string {
  let output = input
  for (const { pattern, replacement } of SENSITIVE_PATTERNS) {
    output = output.replace(pattern, replacement)
  }
  return output
}

export function escapeHtml(value: string): string {
  return value
    .replace(/&/g, '&amp;')
    .replace(/</g, '&lt;')
    .replace(/>/g, '&gt;')
    .replace(/"/g, '&quot;')
    .replace(/'/g, '&#39;')
    .replace(/`/g, '&#96;')
}

export function sanitizeUrl(raw?: string): string | null {
  if (!raw) return null
  const trimmed = raw.trim()
  if (!trimmed) return null
  if (trimmed.startsWith('/') && !trimmed.startsWith('//')) {
    return trimmed
  }
  try {
    const parsed = new URL(trimmed)
    if (parsed.protocol === 'http:' || parsed.protocol === 'https:') {
      return parsed.toString()
    }
  } catch {
    return null
  }
  return null
}

function isNodeUnhealthy(node: ClusterNode): boolean {
  if (typeof node.ready === 'boolean') return !node.ready
  return Boolean(node.status) && node.status.trim().toLowerCase() !== 'ready'
}

function isPodUnhealthy(pod: PodInfo): boolean {
  const phase = pod.phase.toLowerCase()
  return phase === 'failed' || phase === 'pending' || !pod.ready || pod.restartCount >= 3
}

function formatTimestamp(iso?: string): string {
  if (!iso) return 'Unavailable'
  const date = new Date(iso)
  return Number.isNaN(date.getTime()) ? iso : date.toISOString()
}

export function buildMarkdownIncidentBrief(input: IncidentBriefInput): string {
  const {
    cluster,
    nodes = [],
    pods = [],
    events = [],
    url,
    namespace,
    generatedAt = new Date().toISOString(),
    includeAttribution = true,
  } = input
  const findings = input.findings ?? diagnoseCluster({ cluster, nodes, pods, events })
  const unhealthyNodes = nodes.filter(isNodeUnhealthy)
  const unhealthyPods = pods
    .filter(isPodUnhealthy)
    .sort((a, b) => b.restartCount - a.restartCount || a.name.localeCompare(b.name))
    .slice(0, 10)
  const warningEvents = events
    .filter((event) => event.type.toLowerCase() === 'warning')
    .sort((a, b) => Date.parse(b.lastTimestamp) - Date.parse(a.lastTimestamp))
    .slice(0, 8)

  const lines: string[] = [
    `## Incident Brief: ${redactSensitiveText(cluster.name)} (${cluster.health.toUpperCase()})`,
    '',
    `- **Cluster ID:** \`${redactSensitiveText(cluster.id)}\``,
    `- **Health:** ${cluster.health} — ${summarizeClusterHealth(cluster)}`,
    `- **Kubernetes:** ${cluster.k8sVersion ? redactSensitiveText(cluster.k8sVersion) : 'unknown'}`,
    `- **Capacity:** ${cluster.nodeCount} nodes · ${cluster.podCount} pods`,
    `- **Last heartbeat:** ${formatTimestamp(cluster.lastHeartbeat)}`,
  ]

  if (namespace) {
    lines.push(`- **Namespace filter:** \`${redactSensitiveText(namespace)}\``)
  }
  lines.push(`- **Captured at:** ${formatTimestamp(generatedAt)}`)

  const safeUrl = sanitizeUrl(url)
  if (safeUrl) {
    lines.push(`- **Live view:** ${redactSensitiveText(safeUrl)}`)
  }

  lines.push('', '### Plain-English Findings')
  if (findings.length === 0) {
    lines.push('- No active issues detected in the current cluster snapshot.')
  } else {
    for (const finding of findings) {
      lines.push(
        `- **[${finding.severity.toUpperCase()} · ${finding.code}] ${redactSensitiveText(finding.title)}** — ${redactSensitiveText(finding.summary)} _Next step:_ ${redactSensitiveText(finding.nextStep)}`,
      )
    }
  }

  if (unhealthyNodes.length > 0) {
    lines.push('', `### Unhealthy Nodes (${unhealthyNodes.length})`)
    for (const node of unhealthyNodes.slice(0, 10)) {
      lines.push(`- \`${redactSensitiveText(node.name)}\` — status: ${redactSensitiveText(node.status || 'NotReady')}`)
    }
  }

  if (unhealthyPods.length > 0) {
    lines.push('', `### Unhealthy / Restarting Pods (${unhealthyPods.length})`)
    for (const pod of unhealthyPods) {
      lines.push(
        `- \`${redactSensitiveText(pod.namespace)}/${redactSensitiveText(pod.name)}\` — phase: ${redactSensitiveText(pod.phase || 'Unknown')}, ready: ${pod.ready ? 'yes' : 'no'}, restarts: ${pod.restartCount}`,
      )
    }
  }

  if (warningEvents.length > 0) {
    lines.push('', `### Recent Warning Events (${warningEvents.length})`)
    for (const event of warningEvents) {
      const countSuffix = event.count > 1 ? ` (x${event.count})` : ''
      lines.push(
        `- **${redactSensitiveText(event.reason || 'Warning')}**${countSuffix} in \`${redactSensitiveText(event.namespace || 'default')}\`: ${redactSensitiveText(event.message || 'No message')}`,
      )
    }
  }

  if (includeAttribution) {
    lines.push('', '_Diagnosed with kfleet (read-only)_')
  }

  return lines.join('\n')
}

export function buildFleetMarkdownBrief(input: FleetBriefInput): string {
  const {
    clusters,
    alerts = [],
    failingPolicies = [],
    url,
    generatedAt = new Date().toISOString(),
    includeAttribution = true,
  } = input

  const unhealthyClusters = clusters.filter((cluster) => cluster.health !== 'healthy')
  const firingAlerts = alerts.filter((alert) => alert.status === 'firing')
  const highPolicies = failingPolicies.filter(
    (policy) => policy.status === 'fail' && (policy.severity === 'critical' || policy.severity === 'high'),
  )
  const healthyCount = clusters.length - unhealthyClusters.length

  const lines: string[] = [
    `## Fleet Triage Brief (${unhealthyClusters.length === 0 && firingAlerts.length === 0 && highPolicies.length === 0 ? 'ALL CLEAR' : 'NEEDS ATTENTION'})`,
    '',
    `- **Clusters:** ${clusters.length} total (${healthyCount} healthy, ${unhealthyClusters.length} needing attention)`,
    `- **Firing alerts:** ${firingAlerts.length}`,
    `- **Critical/High failing policies:** ${highPolicies.length}`,
    `- **Captured at:** ${formatTimestamp(generatedAt)}`,
  ]

  const safeUrl = sanitizeUrl(url)
  if (safeUrl) {
    lines.push(`- **Hub dashboard:** ${redactSensitiveText(safeUrl)}`)
  }

  if (unhealthyClusters.length > 0) {
    lines.push('', '### Affected Clusters')
    for (const cluster of unhealthyClusters) {
      lines.push(
        `- **${redactSensitiveText(cluster.name)}** (${cluster.health.toUpperCase()}): ${summarizeClusterHealth(cluster)}`,
      )
    }
  }

  if (firingAlerts.length > 0) {
    lines.push('', '### Firing Alerts')
    for (const alert of firingAlerts.slice(0, 8)) {
      lines.push(
        `- **[${alert.severity.toUpperCase()}] ${redactSensitiveText(alert.clusterName || alert.clusterId)}:** ${redactSensitiveText(alert.summary)}`,
      )
    }
  }

  if (highPolicies.length > 0) {
    lines.push('', '### Critical & High Policy Failures')
    for (const policy of highPolicies.slice(0, 8)) {
      const target = policy.subject.clusterName || policy.subject.clusterId || 'fleet'
      lines.push(
        `- **[${policy.severity.toUpperCase()}] ${redactSensitiveText(policy.policyName)}** (${redactSensitiveText(target)}): ${redactSensitiveText(policy.message)}`,
      )
    }
  }

  if (unhealthyClusters.length === 0 && firingAlerts.length === 0 && highPolicies.length === 0) {
    lines.push('', 'All clusters are reporting healthy with zero firing alerts and zero critical/high policy failures.')
  }

  if (includeAttribution) {
    lines.push('', '_Diagnosed with kfleet (read-only)_')
  }

  return lines.join('\n')
}

export function buildMcpDiagnosticPrompt(input: McpPromptInput): string {
  const { cluster, namespace, pod, findings = [] } = input
  const lines: string[] = [
    `Use the kfleet MCP tools to diagnose Kubernetes cluster "${redactSensitiveText(cluster.name)}" (id: ${redactSensitiveText(cluster.id)}, current health: ${cluster.health}).`,
  ]

  if (namespace) {
    lines.push(`Focus on namespace "${redactSensitiveText(namespace)}".`)
  }
  if (pod) {
    lines.push(`Specifically inspect pod "${redactSensitiveText(pod)}".`)
  }

  if (findings.length > 0) {
    lines.push(
      `Observed signals: ${findings
        .slice(0, 3)
        .map((finding) => `[${finding.code}] ${redactSensitiveText(finding.title)}`)
        .join('; ')}.`,
    )
  }

  lines.push(
    '',
    'Steps:',
    `1. Run \`diagnose_cluster\` for cluster \`${redactSensitiveText(cluster.id)}\` to gather unhealthy pods, nodes, and warning events.`,
    pod
      ? `2. Call \`get_pod_logs\` for pod \`${redactSensitiveText(pod)}\`${namespace ? ` in namespace \`${redactSensitiveText(namespace)}\`` : ''} (try \`previous: true\` if it restarted).`
      : '2. For any restarting or failing pod, call `get_pod_logs` (with `previous: true` for CrashLoopBackOff/OOMKilled pods).',
    '3. Explain the root cause in plain English for both SREs and app engineers, and propose the safest next remediation step (read-only diagnosis only).',
  )

  return lines.join('\n')
}

function badgeClass(healthOrSeverity: string): string {
  switch (healthOrSeverity.toLowerCase()) {
    case 'healthy':
    case 'ready':
      return 'badge-success'
    case 'unreachable':
    case 'critical':
    case 'failed':
      return 'badge-danger'
    case 'degraded':
    case 'warning':
    case 'pending':
      return 'badge-warning'
    default:
      return 'badge-neutral'
  }
}

export function buildSelfContainedHtmlSnapshot(input: IncidentBriefInput): string {
  const {
    cluster,
    nodes = [],
    pods = [],
    events = [],
    url,
    namespace,
    generatedAt = new Date().toISOString(),
    includeAttribution = true,
  } = input
  const findings = input.findings ?? diagnoseCluster({ cluster, nodes, pods, events })
  const readyNodes = nodes.filter((node) => !isNodeUnhealthy(node)).length
  const unhealthyNodes = nodes.filter(isNodeUnhealthy)
  const unhealthyPods = pods
    .filter(isPodUnhealthy)
    .sort((a, b) => b.restartCount - a.restartCount || a.name.localeCompare(b.name))
    .slice(0, 25)
  const warningEvents = events
    .filter((event) => event.type.toLowerCase() === 'warning')
    .sort((a, b) => Date.parse(b.lastTimestamp) - Date.parse(a.lastTimestamp))
    .slice(0, 20)

  const safeClusterName = escapeHtml(redactSensitiveText(cluster.name))
  const safeClusterId = escapeHtml(redactSensitiveText(cluster.id))
  const safeHealthUpper = escapeHtml(cluster.health.toUpperCase())
  const safeK8s = escapeHtml(redactSensitiveText(cluster.k8sVersion || 'Unknown'))
  const safeHeartbeat = escapeHtml(formatTimestamp(cluster.lastHeartbeat))
  const safeCaptured = escapeHtml(formatTimestamp(generatedAt))
  const safeNamespace = namespace ? escapeHtml(redactSensitiveText(namespace)) : null
  const safeUrl = sanitizeUrl(url)
  const safeUrlHtml = safeUrl ? escapeHtml(safeUrl) : null

  const findingsHtml =
    findings.length === 0
      ? '<p class="empty">No active issues detected in this cluster snapshot.</p>'
      : `<ul class="findings">${findings
          .map(
            (finding) => `
        <li class="finding">
          <div class="finding-head">
            <span class="badge ${badgeClass(finding.severity)}">${escapeHtml(finding.severity.toUpperCase())}</span>
            <span class="badge badge-code">${escapeHtml(finding.code)}</span>
            <strong>${escapeHtml(redactSensitiveText(finding.title))}</strong>
          </div>
          <p class="finding-summary">${escapeHtml(redactSensitiveText(finding.summary))}</p>
          <p class="finding-next"><strong>Next step:</strong> ${escapeHtml(redactSensitiveText(finding.nextStep))}</p>
        </li>`,
          )
          .join('')}</ul>`

  const nodesHtml =
    nodes.length === 0
      ? '<p class="empty">No node details were included in this snapshot.</p>'
      : `<div class="table-wrap"><table>
          <thead><tr><th>Node</th><th>Status</th><th>Version</th><th>CPU</th><th>Memory</th></tr></thead>
          <tbody>${nodes
            .slice(0, 30)
            .map((node) => {
              const ready = !isNodeUnhealthy(node)
              return `<tr>
                <td class="mono">${escapeHtml(redactSensitiveText(node.name))}</td>
                <td><span class="badge ${ready ? 'badge-success' : 'badge-danger'}">${escapeHtml(
                  redactSensitiveText(node.status || (ready ? 'Ready' : 'NotReady')),
                )}</span></td>
                <td class="mono">${escapeHtml(redactSensitiveText(node.version || '—'))}</td>
                <td class="mono">${escapeHtml(redactSensitiveText(node.cpuCapacity || '—'))}</td>
                <td class="mono">${escapeHtml(redactSensitiveText(node.memoryCapacity || '—'))}</td>
              </tr>`
            })
            .join('')}</tbody>
        </table></div>`

  const podsSectionRows = (unhealthyPods.length > 0 ? unhealthyPods : pods.slice(0, 15))
  const podsHeading =
    unhealthyPods.length > 0
      ? `Unhealthy &amp; Restarting Pods (${unhealthyPods.length})`
      : `Pods Snapshot (${podsSectionRows.length} of ${pods.length})`
  const podsHtml =
    podsSectionRows.length === 0
      ? '<p class="empty">No pods were reported in this snapshot.</p>'
      : `<div class="table-wrap"><table>
          <thead><tr><th>Pod</th><th>Namespace</th><th>Phase</th><th>Ready</th><th>Restarts</th><th>Node</th></tr></thead>
          <tbody>${podsSectionRows
            .map(
              (pod) => `<tr>
                <td class="mono">${escapeHtml(redactSensitiveText(pod.name))}</td>
                <td class="mono">${escapeHtml(redactSensitiveText(pod.namespace))}</td>
                <td><span class="badge ${badgeClass(pod.phase)}">${escapeHtml(redactSensitiveText(pod.phase || 'Unknown'))}</span></td>
                <td>${pod.ready ? 'Ready' : 'Not ready'}</td>
                <td class="mono">${pod.restartCount}</td>
                <td class="mono">${escapeHtml(redactSensitiveText(pod.nodeName || 'Unscheduled'))}</td>
              </tr>`,
            )
            .join('')}</tbody>
        </table></div>`

  const eventsHtml =
    warningEvents.length === 0
      ? '<p class="empty">No recent Warning events reported.</p>'
      : `<ul class="events">${warningEvents
          .map(
            (event) => `
        <li class="event">
          <div class="event-head">
            <span class="badge badge-warning">${escapeHtml(redactSensitiveText(event.reason || 'Warning'))}</span>
            <span class="mono muted">namespace/${escapeHtml(redactSensitiveText(event.namespace || 'default'))}</span>
            ${event.count > 1 ? `<span class="mono muted">×${event.count}</span>` : ''}
            <span class="mono muted event-time">${escapeHtml(formatTimestamp(event.lastTimestamp))}</span>
          </div>
          <p class="event-msg">${escapeHtml(redactSensitiveText(event.message || 'No message provided.'))}</p>
        </li>`,
          )
          .join('')}</ul>`

  return `<!doctype html>
<html lang="en">
<head>
  <meta charset="utf-8" />
  <meta http-equiv="Content-Security-Policy" content="default-src 'none'; style-src 'unsafe-inline'" />
  <meta name="viewport" content="width=device-width, initial-scale=1" />
  <title>kfleet Snapshot · ${safeClusterName}</title>
  <style>
    :root {
      color-scheme: light dark;
      --bg: #f6f8fa;
      --surface: #ffffff;
      --surface-muted: #f6f8fa;
      --fg: #1f2328;
      --fg-muted: #59636e;
      --border: #d1d9e0;
      --accent: #0969da;
      --success-bg: #dafbe1;
      --success-fg: #116329;
      --warning-bg: #fff8c5;
      --warning-fg: #7d4e00;
      --danger-bg: #ffebe9;
      --danger-fg: #a40e26;
      --neutral-bg: #eaeef2;
      --neutral-fg: #59636e;
    }
    @media (prefers-color-scheme: dark) {
      :root {
        --bg: #0d1117;
        --surface: #161b22;
        --surface-muted: #1c2128;
        --fg: #e6edf3;
        --fg-muted: #9198a1;
        --border: #30363d;
        --accent: #58a6ff;
        --success-bg: rgba(46, 160, 67, 0.2);
        --success-fg: #56d364;
        --warning-bg: rgba(187, 128, 9, 0.25);
        --warning-fg: #e3b341;
        --danger-bg: rgba(248, 81, 73, 0.22);
        --danger-fg: #ff7b72;
        --neutral-bg: rgba(110, 118, 129, 0.25);
        --neutral-fg: #9198a1;
      }
    }
    * { box-sizing: border-box; }
    body {
      margin: 0;
      font-family: -apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, Helvetica, Arial, sans-serif;
      font-size: 14px;
      line-height: 1.5;
      background: var(--bg);
      color: var(--fg);
      padding: 24px 16px 80px;
    }
    .container { max-width: 1040px; margin: 0 auto; display: flex; flex-direction: column; gap: 20px; }
    .card {
      background: var(--surface);
      border: 1px solid var(--border);
      border-radius: 8px;
      padding: 20px;
    }
    .header { display: flex; flex-wrap: wrap; justify-content: space-between; gap: 16px; align-items: flex-start; }
    h1 { margin: 8px 0 4px; font-size: 24px; line-height: 1.25; }
    h2 { margin: 0 0 12px; font-size: 16px; }
    .meta { color: var(--fg-muted); font-size: 12px; display: flex; flex-wrap: wrap; gap: 12px; margin-top: 8px; }
    .mono { font-family: ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, monospace; font-size: 12px; }
    .muted { color: var(--fg-muted); }
    .badges { display: flex; flex-wrap: wrap; gap: 6px; align-items: center; }
    .badge {
      display: inline-block;
      padding: 2px 8px;
      border-radius: 999px;
      font-size: 11px;
      font-weight: 600;
      letter-spacing: 0.01em;
    }
    .badge-success { background: var(--success-bg); color: var(--success-fg); }
    .badge-warning { background: var(--warning-bg); color: var(--warning-fg); }
    .badge-danger { background: var(--danger-bg); color: var(--danger-fg); }
    .badge-neutral { background: var(--neutral-bg); color: var(--neutral-fg); }
    .badge-code { background: var(--surface-muted); color: var(--fg); border: 1px solid var(--border); font-family: ui-monospace, monospace; }
    .link-btn {
      display: inline-block;
      padding: 6px 12px;
      border-radius: 6px;
      border: 1px solid var(--border);
      background: var(--surface-muted);
      color: var(--accent);
      font-weight: 600;
      font-size: 13px;
      text-decoration: none;
    }
    .stats { display: grid; grid-template-columns: repeat(auto-fit, minmax(150px, 1fr)); gap: 12px; }
    .stat { background: var(--surface-muted); border: 1px solid var(--border); border-radius: 6px; padding: 12px; }
    .stat-label { font-size: 12px; color: var(--fg-muted); }
    .stat-value { font-size: 20px; font-weight: 600; margin-top: 4px; }
    .findings, .events { list-style: none; padding: 0; margin: 0; display: flex; flex-direction: column; gap: 12px; }
    .finding, .event { border: 1px solid var(--border); border-radius: 6px; padding: 12px; background: var(--surface-muted); }
    .finding-head, .event-head { display: flex; flex-wrap: wrap; gap: 8px; align-items: center; }
    .event-time { margin-left: auto; }
    .finding-summary, .finding-next, .event-msg { margin: 6px 0 0; }
    .finding-next { font-size: 13px; color: var(--fg-muted); }
    .table-wrap { overflow-x: auto; }
    table { width: 100%; border-collapse: collapse; text-align: left; }
    th, td { padding: 8px 10px; border-bottom: 1px solid var(--border); }
    th { font-size: 12px; color: var(--fg-muted); background: var(--surface-muted); }
    .empty { margin: 0; color: var(--fg-muted); }
    .kfleet-pill {
      position: fixed;
      right: 16px;
      bottom: 16px;
      z-index: 50;
      display: inline-flex;
      align-items: center;
      gap: 6px;
      padding: 7px 12px;
      border-radius: 999px;
      background: var(--surface);
      border: 1px solid var(--border);
      color: var(--fg);
      font-size: 12px;
      font-weight: 600;
      text-decoration: none;
      box-shadow: 0 4px 14px rgba(0, 0, 0, 0.12);
    }
    .kfleet-pill-dot {
      width: 8px;
      height: 8px;
      border-radius: 999px;
      background: var(--accent);
    }
    @media print {
      body { padding: 0; background: #fff; }
      .kfleet-pill, .link-btn { display: none; }
    }
  </style>
</head>
<body>
  <main class="container">
    <header class="card header">
      <div>
        <div class="badges">
          <span class="badge ${badgeClass(cluster.health)}">${safeHealthUpper}</span>
          <span class="badge badge-neutral">Read-Only Snapshot</span>
          <span class="badge badge-code">Kubernetes ${safeK8s}</span>
          ${safeNamespace ? `<span class="badge badge-code">ns/${safeNamespace}</span>` : ''}
        </div>
        <h1>${safeClusterName}</h1>
        <p class="muted" style="margin:0">${escapeHtml(summarizeClusterHealth(cluster))}</p>
        <div class="meta">
          <span class="mono">Cluster ID: ${safeClusterId}</span>
          <span>Last heartbeat: ${safeHeartbeat}</span>
          <span>Captured: ${safeCaptured}</span>
        </div>
      </div>
      ${
        safeUrlHtml
          ? `<a class="link-btn" href="${safeUrlHtml}" target="_blank" rel="noopener noreferrer">Open live view in kfleet ↗</a>`
          : ''
      }
    </header>

    <section class="stats" aria-label="Snapshot summary">
      <div class="stat">
        <div class="stat-label">Nodes Ready</div>
        <div class="stat-value">${nodes.length > 0 ? `${readyNodes}/${nodes.length}` : cluster.nodeCount}</div>
      </div>
      <div class="stat">
        <div class="stat-label">Reported Pods</div>
        <div class="stat-value">${cluster.podCount}</div>
      </div>
      <div class="stat">
        <div class="stat-label">Diagnostic Findings</div>
        <div class="stat-value">${findings.length}</div>
      </div>
      <div class="stat">
        <div class="stat-label">Warning Events</div>
        <div class="stat-value">${warningEvents.length}</div>
      </div>
    </section>

    <section class="card">
      <h2>Plain-English Diagnostic Findings</h2>
      ${findingsHtml}
    </section>

    ${
      unhealthyNodes.length > 0 || nodes.length > 0
        ? `<section class="card">
      <h2>Nodes (${nodes.length}${unhealthyNodes.length > 0 ? ` · ${unhealthyNodes.length} NotReady` : ''})</h2>
      ${nodesHtml}
    </section>`
        : ''
    }

    <section class="card">
      <h2>${podsHeading}</h2>
      ${podsHtml}
    </section>

    <section class="card">
      <h2>Recent Warning Events (${warningEvents.length})</h2>
      ${eventsHtml}
    </section>
  </main>

  ${
    includeAttribution
      ? `<a class="kfleet-pill" href="https://github.com/1solomonwakhungu/kfleet" target="_blank" rel="noopener noreferrer">
    <span class="kfleet-pill-dot" aria-hidden="true"></span>
    Diagnosed with kfleet
  </a>`
      : ''
  }
</body>
</html>`
}
