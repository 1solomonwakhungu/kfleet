import { describe, expect, it } from 'vitest'

import {
  buildFleetMarkdownBrief,
  buildMarkdownIncidentBrief,
  buildMcpDiagnosticPrompt,
  buildSelfContainedHtmlSnapshot,
  escapeHtml,
  redactSensitiveText,
  sanitizeUrl,
} from './incidentBrief'
import type { Alert } from '@/types/alert'
import type { Cluster, ClusterNode } from '@/types/cluster'
import type { PolicyResult } from '@/types/policy'
import type { EventInfo, PodInfo } from '@/types/resources'

const cluster: Cluster = {
  id: 'prod-us-1',
  name: 'Prod US 1',
  health: 'degraded',
  nodeCount: 2,
  podCount: 10,
  k8sVersion: '1.31.4',
  agentVersion: '0.3.0',
  lastHeartbeat: '2026-07-19T12:00:00Z',
  registeredAt: '2026-07-01T10:00:00Z',
  labels: { env: 'prod' },
}

const nodes: ClusterNode[] = [
  {
    name: 'node-1',
    status: 'Ready',
    roles: ['worker'],
    version: 'v1.31.4',
    cpuCapacity: '4',
    memoryCapacity: '16Gi',
    ready: true,
  },
  {
    name: 'node-2',
    status: 'NotReady',
    roles: ['worker'],
    version: 'v1.31.4',
    cpuCapacity: '4',
    memoryCapacity: '16Gi',
    ready: false,
  },
]

const pods: PodInfo[] = [
  {
    name: 'payments-api-abc',
    namespace: 'payments',
    phase: 'Running',
    nodeName: 'node-2',
    restartCount: 6,
    ready: false,
    startTime: '2026-07-19T11:00:00Z',
  },
]

const events: EventInfo[] = [
  {
    clusterId: 'prod-us-1',
    namespace: 'payments',
    reason: 'BackOff',
    message: 'Back-off restarting failed container with Authorization: Bearer super-secret-token-123',
    type: 'Warning',
    count: 5,
    lastTimestamp: '2026-07-19T11:59:00Z',
  },
]

describe('redactSensitiveText', () => {
  it('redacts Bearer tokens, JWTs, API keys, passwords, and PEM blocks', () => {
    const jwt = 'eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9.eyJzdWIiOiIxMjM0NTY3ODkwIn0.signature123456'
    const input = [
      'Authorization: Bearer my-secret-bearer-token',
      `jwt=${jwt}`,
      'ghp_1234567890abcdefghijklmnop',
      'sk-proj-1234567890abcdefghijklmnop',
      'AKIAIOSFODNN7EXAMPLE',
      'kfleet_live_secret_token_987654',
      'password=supersecretvalue',
      'api_key: "abc-123-secret"',
      '-----BEGIN RSA PRIVATE KEY-----\nMIIEowIBAAKCAQE\n-----END RSA PRIVATE KEY-----',
    ].join('\n')

    const redacted = redactSensitiveText(input)
    expect(redacted).not.toContain('my-secret-bearer-token')
    expect(redacted).not.toContain(jwt)
    expect(redacted).not.toContain('ghp_1234567890abcdefghijklmnop')
    expect(redacted).not.toContain('sk-proj-1234567890abcdefghijklmnop')
    expect(redacted).not.toContain('AKIAIOSFODNN7EXAMPLE')
    expect(redacted).not.toContain('kfleet_live_secret_token_987654')
    expect(redacted).not.toContain('supersecretvalue')
    expect(redacted).not.toContain('abc-123-secret')
    expect(redacted).not.toContain('MIIEowIBAAKCAQE')
    expect(redacted).toContain('[REDACTED]')
    expect(redacted).toContain('[REDACTED_PRIVATE_KEY]')
  })

  it('redacts prefixed env vars, underscored tokens, and JSON secret fields while preserving benign K8s messages', () => {
    const secretsInput = [
      'DB_PASSWORD=hunter2',
      'AWS_SECRET_ACCESS_KEY=wJalrXUtnFEMI/K7MDENG/bPxRfiCYEXAMPLEKEY',
      'access_token=abc123',
      'refresh_token: xyz789',
      '{"password":"hunter2"}',
    ].join('\n')

    const redacted = redactSensitiveText(secretsInput)
    expect(redacted).not.toContain('hunter2')
    expect(redacted).not.toContain('wJalrXUtnFEMI/K7MDENG/bPxRfiCYEXAMPLEKEY')
    expect(redacted).not.toContain('abc123')
    expect(redacted).not.toContain('xyz789')
    expect(redacted).toContain('DB_PASSWORD=[REDACTED]')
    expect(redacted).toContain('AWS_SECRET_ACCESS_KEY=[REDACTED]')
    expect(redacted).toContain('access_token=[REDACTED]')
    expect(redacted).toContain('refresh_token: [REDACTED]')
    expect(redacted).toContain('{"password":[REDACTED]}')

    const benignMessage = 'MountVolume.SetUp failed for volume "creds": secret "db-creds" not found'
    expect(redactSensitiveText(benignMessage)).toBe(benignMessage)
  })
})

describe('escapeHtml and sanitizeUrl', () => {
  it('escapes HTML special characters completely', () => {
    expect(escapeHtml(`<script>alert("xss" & '1' + \`2\`)</script>`)).toBe(
      '&lt;script&gt;alert(&quot;xss&quot; &amp; &#39;1&#39; + &#96;2&#96;)&lt;/script&gt;',
    )
  })

  it('allows only http, https, and relative single-slash URLs', () => {
    expect(sanitizeUrl('https://kfleet.example.com/clusters/prod-us-1?tab=events')).toBe(
      'https://kfleet.example.com/clusters/prod-us-1?tab=events',
    )
    expect(sanitizeUrl('/clusters/prod-us-1?tab=logs')).toBe('/clusters/prod-us-1?tab=logs')
    expect(sanitizeUrl('javascript:alert(1)')).toBeNull()
    expect(sanitizeUrl('data:text/html,<script>alert(1)</script>')).toBeNull()
    expect(sanitizeUrl('//evil.example.com/phish')).toBeNull()
  })
})

describe('buildMarkdownIncidentBrief', () => {
  it('generates a Slack-ready brief with findings, unhealthy resources, redacted events, and attribution', () => {
    const brief = buildMarkdownIncidentBrief({
      cluster,
      nodes,
      pods,
      events,
      namespace: 'payments',
      url: 'https://hub.example.com/clusters/prod-us-1?tab=events&namespace=payments',
      generatedAt: '2026-07-19T12:01:00Z',
    })

    expect(brief).toContain('## Incident Brief: Prod US 1 (DEGRADED)')
    expect(brief).toContain('Kubernetes:** 1.31.4')
    expect(brief).toContain('Namespace filter:** `payments`')
    expect(brief).toContain('### Plain-English Findings')
    expect(brief).toContain('CrashLoopBackOff')
    expect(brief).toContain('### Unhealthy Nodes (1)')
    expect(brief).toContain('`node-2`')
    expect(brief).toContain('### Unhealthy / Restarting Pods (1)')
    expect(brief).toContain('`payments/payments-api-abc`')
    expect(brief).toContain('### Recent Warning Events (1)')
    expect(brief).not.toContain('super-secret-token-123')
    expect(brief).toContain('Bearer [REDACTED]')
    expect(brief).toContain('https://hub.example.com/clusters/prod-us-1?tab=events&namespace=payments')
    expect(brief).toContain('_Diagnosed with kfleet (read-only)_')
  })

  it('allows opting out of the attribution footer', () => {
    const brief = buildMarkdownIncidentBrief({
      cluster,
      includeAttribution: false,
    })
    expect(brief).not.toContain('_Diagnosed with kfleet (read-only)_')
  })
})

describe('buildFleetMarkdownBrief', () => {
  it('summarizes affected clusters, firing alerts, and critical/high policy failures', () => {
    const alerts: Alert[] = [
      {
        id: 'alert-1',
        ruleId: 'cluster-degraded',
        ruleName: 'Cluster degraded',
        clusterId: 'prod-us-1',
        clusterName: 'Prod US 1',
        dedupeKey: 'k1',
        health: 'degraded',
        severity: 'critical',
        summary: 'Cluster has not-ready nodes',
        status: 'firing',
        triggeredAt: '2026-07-19T11:55:00Z',
        updatedAt: '2026-07-19T11:55:00Z',
        deliveryStatus: 'delivered',
        deliveryAttempts: 1,
      },
    ]
    const policies: PolicyResult[] = [
      {
        policyId: 'p1',
        policyName: 'No privileged pods',
        category: 'security',
        severity: 'high',
        scope: 'cluster',
        status: 'fail',
        subject: { clusterId: 'prod-us-1', clusterName: 'Prod US 1' },
        message: 'Found privileged container',
        evaluatedAt: '2026-07-19T12:00:00Z',
      },
    ]

    const brief = buildFleetMarkdownBrief({
      clusters: [cluster, { ...cluster, id: 'prod-eu-1', name: 'Prod EU 1', health: 'healthy' }],
      alerts,
      failingPolicies: policies,
    })

    expect(brief).toContain('NEEDS ATTENTION')
    expect(brief).toContain('Prod US 1')
    expect(brief).toContain('Cluster has not-ready nodes')
    expect(brief).toContain('No privileged pods')
    expect(brief).toContain('_Diagnosed with kfleet (read-only)_')
  })

  it('produces an ALL CLEAR brief when everything is healthy', () => {
    const brief = buildFleetMarkdownBrief({
      clusters: [{ ...cluster, health: 'healthy' }],
    })
    expect(brief).toContain('ALL CLEAR')
    expect(brief).toContain('All clusters are reporting healthy')
  })
})

describe('buildSelfContainedHtmlSnapshot', () => {
  it('renders a zero-script self-contained HTML report with strict XSS escaping and floating attribution', () => {
    const xssPayload = `<script>alert("pwn")</script><img src=x onerror=alert(1)>`
    const html = buildSelfContainedHtmlSnapshot({
      cluster: { ...cluster, name: `Prod ${xssPayload}` },
      nodes: [{ ...nodes[1], name: `node-${xssPayload}` }],
      pods: [{ ...pods[0], name: `pod-${xssPayload}` }],
      events: [{ ...events[0], message: `${xssPayload} Bearer secret-xyz-999` }],
      url: 'javascript:alert(1)',
      generatedAt: '2026-07-19T12:01:00Z',
    })

    expect(html).toContain('<!doctype html>')
    expect(html).toContain(
      `<meta http-equiv="Content-Security-Policy" content="default-src 'none'; style-src 'unsafe-inline'" />`,
    )
    expect(html).not.toContain('<script>')
    expect(html).not.toContain('javascript:alert(1)')
    expect(html).not.toContain('secret-xyz-999')
    expect(html).toContain('&lt;script&gt;alert(&quot;pwn&quot;)&lt;/script&gt;')
    expect(html).toContain('Diagnosed with kfleet')
    expect(html).toContain('https://github.com/1solomonwakhungu/kfleet')
    expect(html).toContain('kfleet-pill')
  })

  it('links the header button to the live hub URL and omits the floating badge when includeAttribution is false', () => {
    const liveUrl = 'https://hub.example.com/clusters/prod-us-1?tab=events'
    const withAttribution = buildSelfContainedHtmlSnapshot({
      cluster,
      url: liveUrl,
    })
    expect(withAttribution).toContain(`href="${liveUrl}"`)
    expect(withAttribution).toContain('href="https://github.com/1solomonwakhungu/kfleet"')

    const withoutAttribution = buildSelfContainedHtmlSnapshot({
      cluster,
      url: liveUrl,
      includeAttribution: false,
    })
    expect(withoutAttribution).toContain(`href="${liveUrl}"`)
    expect(withoutAttribution).not.toContain('Diagnosed with kfleet')
  })
})

describe('buildMcpDiagnosticPrompt', () => {
  it('references cluster, namespace, pod, and kfleet MCP diagnostic tools', () => {
    const prompt = buildMcpDiagnosticPrompt({
      cluster,
      namespace: 'payments',
      pod: 'payments-api-abc',
    })

    expect(prompt).toContain('Prod US 1')
    expect(prompt).toContain('prod-us-1')
    expect(prompt).toContain('payments')
    expect(prompt).toContain('payments-api-abc')
    expect(prompt).toContain('diagnose_cluster')
    expect(prompt).toContain('get_pod_logs')
    expect(prompt).toContain('previous: true')
  })
})
