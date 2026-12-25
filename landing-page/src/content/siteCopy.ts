export interface SiteMeta {
  readonly name: string
  readonly version: string
  readonly tagline: string
  readonly description: string
  readonly license: string
}

export interface SiteLinks {
  readonly siteUrl: string
  readonly harloUrl: string
  readonly repoUrl: string
  readonly releaseUrl: string
  readonly releasesUrl: string
  readonly issuesUrl: string
  readonly liveDemoUrl: string
  readonly docsUrl: string
  readonly discussionsUrl: string
  readonly contributingUrl: string
  readonly licenseUrl: string
}

export interface NavItem {
  readonly label: string
  readonly href: string
}

export interface ActionLink {
  readonly label: string
  readonly href: string
  readonly external: boolean
}

export interface NavCopy {
  readonly items: readonly NavItem[]
  readonly primaryCta: ActionLink
  readonly secondaryCta: ActionLink
}

export interface HeroAnnouncement {
  readonly badge: string
  readonly text: string
  readonly href: string
}

export type McpClientId = 'claude-code' | 'claude-desktop' | 'cursor' | 'codex'
export type McpHubTarget = 'demo' | 'self-hosted'

export interface McpClientSnippet {
  readonly id: McpClientId
  readonly label: string
  readonly fileHint: string
  readonly language: 'shell' | 'json'
  readonly demoCode: string
  readonly selfHostedCode: string
}

export interface HeroMcpQuickConnect {
  readonly promptLabel: string
  readonly demoTargetLabel: string
  readonly demoTargetBadge: string
  readonly selfHostedTargetLabel: string
  readonly demoNote: string
  readonly selfHostedNote: string
  readonly clients: readonly McpClientSnippet[]
}

export interface TrustStripItem {
  readonly label: string
  readonly detail: string
}

export interface DemoFrameCopy {
  readonly urlLabel: string
  readonly statusLabel: string
  readonly gifSrc: string
  readonly gifAlt: string
  readonly caption: string
}

export interface HeroCopy {
  readonly announcement: HeroAnnouncement
  readonly headline: string
  readonly headlineAccent: string
  readonly subheadline: string
  readonly primaryCta: ActionLink
  readonly secondaryCta: ActionLink
  readonly tertiaryCta: ActionLink
  readonly ctaHint: string
  readonly mcpQuickConnect: HeroMcpQuickConnect
  readonly trustStrip: readonly TrustStripItem[]
  readonly demoFrame: DemoFrameCopy
}

export interface MetricStat {
  readonly value: string
  readonly label: string
  readonly detail: string
}

export interface SpecRow {
  readonly specification: string
  readonly value: string
  readonly notes: string
}

export interface SpecsCopy {
  readonly id: string
  readonly eyebrow: string
  readonly title: string
  readonly subtitle: string
  readonly updatedLabel: string
  readonly columns: readonly [string, string, string]
  readonly rows: readonly SpecRow[]
}

export interface SecurityCardCopy {
  readonly id: string
  readonly title: string
  readonly description: string
  readonly guarantees: readonly string[]
  readonly manifestPath: string
  readonly clusterRoleYaml: string
}

export type SampleEventStatus = 'unreachable' | 'degraded' | 'healthy'

export interface SampleTimelineEvent {
  readonly cluster: string
  readonly status: SampleEventStatus
  readonly statusLabel: string
  readonly summary: string
  readonly timestampLabel: string
}

export interface OfflineHistoryCardCopy {
  readonly title: string
  readonly description: string
  readonly sampleEvents: readonly SampleTimelineEvent[]
}

export type PolicySeverity = 'low' | 'medium' | 'high' | 'critical'
export type PolicyScope = 'fleet' | 'cluster' | 'namespace' | 'workload'
export type PolicyStatus = 'pass' | 'fail' | 'unknown' | 'stale'

export interface PolicyCheckItem {
  readonly id: string
  readonly label: string
  readonly severity: PolicySeverity
  readonly scope: PolicyScope
}

export interface PolicyCardCopy {
  readonly title: string
  readonly description: string
  readonly statuses: readonly PolicyStatus[]
  readonly checks: readonly PolicyCheckItem[]
}

export interface AlertsLogsCardCopy {
  readonly title: string
  readonly description: string
  readonly highlights: readonly string[]
}

export interface SharingCardCopy {
  readonly badge: string
  readonly title: string
  readonly description: string
  readonly highlights: readonly string[]
  readonly artifactFilename: string
  readonly artifactMeta: string
  readonly artifactCluster: string
  readonly artifactFinding: string
  readonly artifactNodes: string
  readonly artifactDeepLink: string
  readonly seatBadge: string
}

export interface FeaturesCopy {
  readonly id: string
  readonly eyebrow: string
  readonly title: string
  readonly subtitle: string
  readonly securityCard: SecurityCardCopy
  readonly offlineHistoryCard: OfflineHistoryCardCopy
  readonly policyCard: PolicyCardCopy
  readonly alertsLogsCard: AlertsLogsCardCopy
  readonly sharingCard: SharingCardCopy
}

export interface McpToolItem {
  readonly name: string
  readonly category: string
  readonly summary: string
}

export interface McpGuidedPrompt {
  readonly name: string
  readonly badge: string
  readonly summary: string
  readonly copyText: string
}

export interface McpHighlight {
  readonly label: string
  readonly detail: string
}

export interface McpCopy {
  readonly id: string
  readonly eyebrow: string
  readonly title: string
  readonly subtitle: string
  readonly highlights: readonly McpHighlight[]
  readonly guidedPrompts: readonly McpGuidedPrompt[]
  readonly tools: readonly McpToolItem[]
  readonly samplePrompts: readonly string[]
}

export interface ArchitecturePillar {
  readonly index: string
  readonly title: string
  readonly description: string
}

export interface ArchitectureCopy {
  readonly id: string
  readonly eyebrow: string
  readonly title: string
  readonly subtitle: string
  readonly pillars: readonly ArchitecturePillar[]
  readonly topologyCaption: string
}

export interface ComparisonRow {
  readonly capability: string
  readonly values: readonly [string, string, string, string, string, string]
}

export interface QuickCommand {
  readonly label: string
  readonly command: string
}

export interface ComparisonCopy {
  readonly id: string
  readonly eyebrow: string
  readonly title: string
  readonly subtitle: string
  readonly footnote: string
  readonly quickDeploy: QuickCommand
  readonly columns: readonly [string, string, string, string, string, string, string]
  readonly rows: readonly ComparisonRow[]
}

export type QuickstartTabId = 'live' | 'docker' | 'brew' | 'helm'

export interface QuickstartStep {
  readonly label: string
  readonly command: string
  readonly note?: string
}

export interface QuickstartTab {
  readonly id: QuickstartTabId
  readonly label: string
  readonly badge: string
  readonly title: string
  readonly description: string
  readonly steps: readonly QuickstartStep[]
}

export interface QuickstartCopy {
  readonly id: string
  readonly eyebrow: string
  readonly title: string
  readonly subtitle: string
  readonly tabs: readonly QuickstartTab[]
}

export interface TradeoffItem {
  readonly scenario: string
  readonly recommendation: string
  readonly reason: string
}

export interface TradeoffsCopy {
  readonly eyebrow: string
  readonly title: string
  readonly subtitle: string
  readonly items: readonly TradeoffItem[]
}

export interface FaqItem {
  readonly id: string
  readonly question: string
  readonly answer: string
}

export interface FaqCopy {
  readonly id: string
  readonly eyebrow: string
  readonly title: string
  readonly subtitle: string
  readonly items: readonly FaqItem[]
}

export interface CtaBannerCopy {
  readonly headline: string
  readonly description: string
  readonly primaryCta: ActionLink
  readonly secondaryCta: ActionLink
  readonly tertiaryCta: ActionLink
  readonly trustFootnote: string
}

export interface FooterLink {
  readonly label: string
  readonly href: string
  readonly external: boolean
}

export interface FooterColumn {
  readonly title: string
  readonly links: readonly FooterLink[]
}

export interface FooterCopy {
  readonly tagline: string
  readonly copyright: string
  readonly columns: readonly FooterColumn[]
}

export interface SiteCopy {
  readonly meta: SiteMeta
  readonly links: SiteLinks
  readonly nav: NavCopy
  readonly hero: HeroCopy
  readonly metrics: readonly MetricStat[]
  readonly specs: SpecsCopy
  readonly features: FeaturesCopy
  readonly mcp: McpCopy
  readonly architecture: ArchitectureCopy
  readonly comparison: ComparisonCopy
  readonly quickstart: QuickstartCopy
  readonly tradeoffs: TradeoffsCopy
  readonly faq: FaqCopy
  readonly cta: CtaBannerCopy
  readonly footer: FooterCopy
}

// Bumped automatically by release-please (see release-please-config.json extra-files).
const version = '0.6.1' // x-release-please-version
const releaseTag = `v${version}`

const siteUrl = 'https://kfleet.harlo.dev'
const harloUrl = 'https://harlo.dev'
const repoUrl = 'https://github.com/1solomonwakhungu/kfleet'
const releaseUrl = `${repoUrl}/releases/tag/${releaseTag}`
const liveDemoUrl = 'https://kfleet.sullylab.de'
const docsBaseUrl = `${repoUrl}/blob/main/docs`

export const siteCopy: SiteCopy = {
  meta: {
    name: 'kfleet',
    version: releaseTag,
    tagline: 'Multi-cluster Kubernetes visibility. Zero kubeconfigs.',
    description:
      'A 16 MB single binary Kubernetes control plane, multi-cluster Kubernetes dashboard, and read-only Kubernetes MCP server — built as a lightweight Rancher alternative with zero kubeconfig storage and 3-rule read-only agents.',
    license: 'Apache License 2.0',
  },

  links: {
    siteUrl,
    harloUrl,
    repoUrl,
    releaseUrl,
    releasesUrl: `${repoUrl}/releases`,
    issuesUrl: `${repoUrl}/issues`,
    liveDemoUrl,
    docsUrl: `${docsBaseUrl}/README.md`,
    discussionsUrl: `${repoUrl}/discussions`,
    contributingUrl: `${repoUrl}/blob/main/CONTRIBUTING.md`,
    licenseUrl: `${repoUrl}/blob/main/LICENSE`,
  },

  nav: {
    items: [
      { label: 'Specs', href: '#specs' },
      { label: 'Features', href: '#features' },
      { label: 'MCP', href: '#mcp' },
      { label: 'Architecture', href: '#architecture' },
      { label: 'Compare', href: '#compare' },
      { label: 'Quickstart', href: '#quickstart' },
      { label: 'FAQ', href: '#faq' },
    ],
    primaryCta: {
      label: 'Try Live Demo',
      href: liveDemoUrl,
      external: true,
    },
    secondaryCta: {
      label: 'GitHub',
      href: repoUrl,
      external: true,
    },
  },

  hero: {
    announcement: {
      badge: releaseTag,
      text: '13-tool read-only MCP server, guided triage prompts & shareable snapshots',
      href: releaseUrl,
    },
    headline: 'Multi-cluster Kubernetes visibility.',
    headlineAccent: 'Zero kubeconfigs.',
    subheadline:
      'A 16 MB Go + SQLite control plane with outbound 3-rule read-only agents, live reverse-WebSocket pod logs, cross-cluster drift checks, and a 13-tool MCP server — free forever with unlimited read-only viewers.',
    primaryCta: {
      label: 'Try Live Demo Fleet',
      href: liveDemoUrl,
      external: true,
    },
    secondaryCta: {
      label: 'Quickstart',
      href: '#quickstart',
      external: false,
    },
    tertiaryCta: {
      label: 'Star on GitHub',
      href: repoUrl,
      external: true,
    },
    ctaHint: 'Zero install · 3 synthetic clusters · no login required',
    mcpQuickConnect: {
      promptLabel: 'or connect MCP directly with:',
      demoTargetLabel: 'Try Instant Demo Hub',
      demoTargetBadge: 'Zero credentials',
      selfHostedTargetLabel: 'Your Own Hub',
      demoNote:
        `Connects to the read-only synthetic demo at ${liveDemoUrl} with zero credentials. No local CLI yet? Replace kfleet mcp with docker run --rm -i -e KFLEET_HUB_URL=${liveDemoUrl} ghcr.io/1solomonwakhungu/kfleet/hub:${releaseTag} mcp.`,
      selfHostedNote:
        'Connects as a dedicated read_only hub user — zero kubeconfigs on developer laptops.',
      clients: [
        {
          id: 'claude-code',
          label: 'Claude Code',
          fileHint: 'Terminal',
          language: 'shell',
          demoCode: `claude mcp add kfleet-demo -e KFLEET_HUB_URL=${liveDemoUrl} -- kfleet mcp`,
          selfHostedCode: `claude mcp add kfleet \\
  -e KFLEET_HUB_URL=https://kfleet.example.com \\
  -e KFLEET_HUB_USERNAME=mcp-reader \\
  -e KFLEET_HUB_PASSWORD=replace-with-read-only-password \\
  -- kfleet mcp`,
        },
        {
          id: 'claude-desktop',
          label: 'Claude Desktop',
          fileHint: 'claude_desktop_config.json',
          language: 'json',
          demoCode: `{
  "mcpServers": {
    "kfleet-demo": {
      "command": "kfleet",
      "args": ["mcp"],
      "env": {
        "KFLEET_HUB_URL": "${liveDemoUrl}"
      }
    }
  }
}`,
          selfHostedCode: `{
  "mcpServers": {
    "kfleet": {
      "command": "kfleet",
      "args": ["mcp"],
      "env": {
        "KFLEET_HUB_URL": "https://kfleet.example.com",
        "KFLEET_HUB_USERNAME": "mcp-reader",
        "KFLEET_HUB_PASSWORD": "replace-with-read-only-password"
      }
    }
  }
}`,
        },
        {
          id: 'cursor',
          label: 'Cursor',
          fileHint: '.cursor/mcp.json',
          language: 'json',
          demoCode: `{
  "mcpServers": {
    "kfleet-demo": {
      "command": "kfleet",
      "args": ["mcp"],
      "env": {
        "KFLEET_HUB_URL": "${liveDemoUrl}"
      }
    }
  }
}`,
          selfHostedCode: `{
  "mcpServers": {
    "kfleet": {
      "command": "kfleet",
      "args": ["mcp"],
      "env": {
        "KFLEET_HUB_URL": "https://kfleet.example.com",
        "KFLEET_HUB_USERNAME": "mcp-reader",
        "KFLEET_HUB_PASSWORD": "replace-with-read-only-password"
      }
    }
  }
}`,
        },
        {
          id: 'codex',
          label: 'Codex',
          fileHint: 'Terminal',
          language: 'shell',
          demoCode: `codex mcp add kfleet-demo --env KFLEET_HUB_URL=${liveDemoUrl} -- kfleet mcp`,
          selfHostedCode: `codex mcp add kfleet \\
  --env KFLEET_HUB_URL=https://kfleet.example.com \\
  --env KFLEET_HUB_USERNAME=mcp-reader \\
  --env KFLEET_HUB_PASSWORD=replace-with-read-only-password \\
  -- kfleet mcp`,
        },
      ],
    },
    trustStrip: [
      {
        label: '100% Read-Only (3-Rule RBAC)',
        detail: 'List inventory + pods/log only',
      },
      {
        label: 'Zero Central Kubeconfigs',
        detail: 'Outbound-only cluster agents',
      },
      {
        label: 'No Secrets or ConfigMaps Access',
        detail: 'Not granted in ClusterRole',
      },
      {
        label: 'Free Forever · Unlimited Read-Only Viewers',
        detail: 'Zero per-seat tax for devs, QA & EMs',
      },
    ],
    demoFrame: {
      urlLabel: 'kfleet.sullylab.de',
      statusLabel: 'Read-only synthetic demo · HTTP 405 on writes · No login',
      gifSrc: '/demo.gif',
      gifAlt:
        'Tour of the kfleet web UI showing three synthetic clusters (demo-us-central, demo-eu-west, demo-edge-lab), cluster detail view, live pod logs, policy and drift results, and alert history',
      caption:
        'Running live with three synthetic clusters (demo-us-central, demo-eu-west, demo-edge-lab). No real cluster data or credentials.',
    },
  },

  metrics: [
    {
      value: '16 MB',
      label: 'Static Go binary',
      detail: 'CGO_ENABLED=0, embedded UI & SQLite WAL',
    },
    {
      value: '< 20 MB',
      label: 'Idle hub memory',
      detail: '3 clusters loaded, zero CRDs or operators',
    },
    {
      value: '3 rules',
      label: 'Agent ClusterRole',
      detail: 'Read-only inventory + pods/log, no Secrets',
    },
    {
      value: '13 tools',
      label: 'Built-in MCP server',
      detail: 'Read-only annotated tools, guided prompts & deep UI links',
    },
  ],

  specs: {
    id: 'specs',
    eyebrow: 'Specifications & pricing · Updated 2026',
    title: 'Verified specs for a lightweight Rancher alternative',
    subtitle:
      'kfleet is a multi-cluster Kubernetes dashboard, single binary Kubernetes control plane, and read-only Kubernetes MCP server with a zero kubeconfig hub architecture.',
    updatedLabel: `Updated 2026 · ${releaseTag} · Verified against source manifests and Helm charts`,
    columns: ['Specification', 'kfleet', 'Verified details'],
    rows: [
      {
        specification: 'Pricing & license',
        value: '$0 / Free / Open Source (Apache 2.0)',
        notes: 'Full feature set under Apache License 2.0 — no paid tiers, no per-cluster or per-seat fees.',
      },
      {
        specification: 'Single-binary footprint',
        value: '16 MB Go binary + SQLite (WAL)',
        notes: 'Static CGO_ENABLED=0 binary with embedded React UI; under 20 MB idle RAM (3 clusters); zero CRDs, operators, or external DBs.',
      },
      {
        specification: 'Network & firewall posture',
        value: 'Zero inbound firewall ports',
        notes: 'Outbound-only agents initiate HTTPS (15s heartbeats, 30s snapshots) and reverse WebSocket connections from NAT or edge clusters.',
      },
      {
        specification: 'Hub cluster credentials',
        value: 'Zero kubeconfigs on the hub',
        notes: 'Zero kubeconfig architecture — no stored kubeconfigs, certificates, or cluster tokens; hub Helm chart sets automountServiceAccountToken: false.',
      },
      {
        specification: 'Agent RBAC scope',
        value: '3 read-only RBAC rules',
        notes: 'list pods/services/nodes/events/namespaces, list apps/deployments, and get pods/log. No Secrets, no ConfigMaps, zero write verbs.',
      },
      {
        specification: 'Built-in Kubernetes MCP server',
        value: '13 read-only MCP tools (stdio)',
        notes: 'Ships in kfleet mcp and hub mcp for Claude Desktop, Claude Code, Cursor, and Codex using a read_only hub account.',
      },
      {
        specification: 'Logs, drift & offline history',
        value: 'Reverse-WebSocket SSE logs + 7 drift checks',
        notes: 'Live and previous=true pod logs (512-line buffer), 90-day SQLite operational timeline, HMAC-SHA256 webhooks, Prometheus /metrics.',
      },
      {
        specification: 'Default Helm requests',
        value: 'Hub: 100m / 128Mi · Agent: 50m / 64Mi',
        notes: 'Single-replica hub Deployment with 1Gi PVC for SQLite; one lightweight agent Deployment per observed cluster.',
      },
      {
        specification: 'Release & live demo',
        value: `${releaseTag} · Updated 2026`,
        notes: 'Hosted read-only demo at kfleet.sullylab.de (HTTP 405 on writes, no login) · local Docker demo · Homebrew + kind stack.',
      },
    ],
  },

  features: {
    id: 'features',
    eyebrow: 'Capabilities',
    title: 'Built for fleet clarity, not cluster sprawl',
    subtitle:
      'Everything an engineer or AI assistant needs to inspect cluster health, trace drift, and read pod logs — without widening write or secret blast radius.',
    securityCard: {
      id: 'security',
      title: 'Zero central kubeconfigs. 3-rule read-only agent RBAC.',
      description:
        'The hub never stores kubeconfigs, service account tokens, or cluster certificates. Approved agents dial out over HTTPS and WebSocket using a minimal ClusterRole that cannot read Secrets, ConfigMaps, or mutate workloads — so you can invite unlimited read-only viewers with zero billing risk and zero blast radius.',
      guarantees: [
        'No Secrets access',
        'No ConfigMaps access',
        'No write verbs',
        'Outbound-only agent',
        'Unlimited read-only viewers',
      ],
      manifestPath: 'charts/kfleet-agent/templates/clusterrole.yaml',
      clusterRoleYaml: `rules:
  - apiGroups: [""]
    resources: ["pods", "services", "nodes", "events", "namespaces"]
    verbs: ["list"]
  - apiGroups: ["apps"]
    resources: ["deployments"]
    verbs: ["list"]
  - apiGroups: [""]
    resources: ["pods/log"]
    verbs: ["get"]`,
    },
    offlineHistoryCard: {
      title: 'Remembers when clusters go dark',
      description:
        'Live-pull tools go blind the second a cluster API server drops offline. kfleet keeps each cluster’s last snapshot plus a 90-day append-only SQLite timeline of registrations, disconnects, reconnects, and version changes.',
      sampleEvents: [
        {
          cluster: 'demo-edge-lab',
          status: 'unreachable',
          statusLabel: 'Unreachable',
          summary: 'Last snapshot preserved (22m ago)',
          timestampLabel: '22m ago',
        },
        {
          cluster: 'demo-eu-west',
          status: 'degraded',
          statusLabel: 'Degraded',
          summary: 'ledger-api-6f75-demo CrashLoopBackOff (7 restarts)',
          timestampLabel: '4m ago',
        },
        {
          cluster: 'demo-us-central',
          status: 'healthy',
          statusLabel: 'Healthy',
          summary: 'v1.31.4 · 3 nodes ready',
          timestampLabel: '12s ago',
        },
      ],
    },
    policyCard: {
      title: '7 built-in policy & drift checks',
      description:
        'Continuously evaluates version skew, required labels, workload drift, and pod security baselines — reporting pass, fail, unknown, or stale without auto-mutating anything.',
      statuses: ['pass', 'fail', 'unknown', 'stale'],
      checks: [
        {
          id: 'kubernetes-version-consistency',
          label: 'Kubernetes version consistency',
          severity: 'high',
          scope: 'fleet',
        },
        {
          id: 'required-cluster-labels',
          label: 'Required cluster labels',
          severity: 'medium',
          scope: 'cluster',
        },
        {
          id: 'namespace-consistency',
          label: 'Namespace consistency',
          severity: 'medium',
          scope: 'namespace',
        },
        {
          id: 'workload-configuration-consistency',
          label: 'Workload config consistency',
          severity: 'high',
          scope: 'workload',
        },
        {
          id: 'workload-availability',
          label: 'Workload availability',
          severity: 'high',
          scope: 'workload',
        },
        {
          id: 'pod-security-baseline',
          label: 'Pod security baseline',
          severity: 'critical',
          scope: 'workload',
        },
        {
          id: 'namespace-pod-security',
          label: 'Namespace pod security',
          severity: 'high',
          scope: 'namespace',
        },
      ],
    },
    alertsLogsCard: {
      title: 'Reverse-WebSocket pod logs & signed alerts',
      description:
        'Stream live or previous container logs over SSE through the agent’s outbound WebSocket — even from NAT/edge clusters — and route HMAC-SHA256-signed health webhooks with durable retries.',
      highlights: [
        '512-line backpressure buffer',
        'previous=true crashloop logs',
        'HMAC-SHA256 signed webhooks',
        'Prometheus /metrics',
      ],
    },
    sharingCard: {
      badge: 'Team sharing loop',
      title: 'Shareable incident briefs & zero-install HTML snapshots',
      description:
        'Turn solo debugging into instant team visibility. Export a self-contained HTML cluster snapshot anyone can open offline in a browser, or share deep UI links and Markdown incident briefs straight into Slack, Linear, or PRs. Unlimited read-only viewers — zero per-seat tax for app devs, QA, and engineering managers.',
      highlights: [
        'Self-contained offline HTML snapshots',
        'One-click Markdown incident briefs',
        'Deep UI links from every MCP diagnostic',
        'Unlimited read-only viewers ($0/seat)',
      ],
      artifactFilename: 'kfleet-demo-eu-west-snapshot.html',
      artifactMeta: 'Self-contained · zero install · read-only',
      artifactCluster: 'demo-eu-west · Degraded (v1.30.8)',
      artifactFinding: 'ledger-api-6f75-demo · CrashLoopBackOff (7 restarts)',
      artifactNodes: '1 of 2 nodes not ready · demo-bravo-worker-1',
      artifactDeepLink: `${liveDemoUrl}/clusters/demo-cluster-bravo`,
      seatBadge: 'Unlimited read-only viewers · zero per-seat tax',
    },
  },

  mcp: {
    id: 'mcp',
    eyebrow: 'Model Context Protocol',
    title: 'Give AI clients fleet visibility without kubeconfig sprawl',
    subtitle:
      'Ship 13 read-only Kubernetes diagnostic tools, guided MCP prompts, and deep UI links inside kfleet mcp (Homebrew) and hub mcp (Releases / Docker). Every tool carries readOnlyHint annotations, so clients that honor them can skip approval prompts — or try it right now with zero credentials against the hosted demo.',
    highlights: [
      {
        label: '13 read-only tools',
        detail: 'Clusters, pods, deployments, services, logs, policy drift & alerts',
      },
      {
        label: 'Read-only annotations',
        detail: 'MCP readOnlyHint=true & destructiveHint=false annotations on every tool',
      },
      {
        label: 'Deep UI links',
        detail: 'Every diagnostic response links straight to the cluster or pod view for teammates',
      },
    ],
    guidedPrompts: [
      {
        name: 'triage_fleet',
        badge: 'Guided MCP prompt',
        summary:
          'Walks clusters, unhealthy deployments, crashlooping pods, active alerts, and policy drift into a prioritized fleet triage report with deep UI links.',
        copyText:
          'Run triage_fleet across my kfleet clusters and summarize unhealthy workloads, active alerts, and policy drift with UI links.',
      },
      {
        name: 'investigate_cluster',
        badge: 'Guided MCP prompt',
        summary:
          'Drills into a single cluster’s nodes, deployments, crashlooping pods, previous container logs, Warning events, and policy findings with root-cause hypotheses.',
        copyText:
          'Run investigate_cluster for demo-eu-west and trace why workloads are degraded using events, deployments, and previous container logs.',
      },
      {
        name: 'share_incident_brief',
        badge: 'Guided MCP prompt',
        summary:
          'Compiles cluster status, previous crashloop logs, warning events, and deep UI links into a ready-to-paste Markdown incident brief for Slack or Linear.',
        copyText:
          'Use share_incident_brief for demo-eu-west to produce a concise Markdown incident brief with root-cause logs and UI links I can share with my team.',
      },
    ],
    tools: [
      {
        name: 'list_clusters',
        category: 'Fleet',
        summary: 'Every cluster with health, Kubernetes version, node count, pod count, and deep UI link.',
      },
      {
        name: 'get_cluster_status',
        category: 'Cluster',
        summary: 'Latest full status snapshot and node details for a single cluster.',
      },
      {
        name: 'list_namespaces',
        category: 'Inventory',
        summary: 'Namespaces in a cluster’s latest snapshot.',
      },
      {
        name: 'get_pods',
        category: 'Inventory',
        summary: 'Pods in a cluster with phase, restarts, and deep links, optionally filtered by namespace.',
      },
      {
        name: 'get_deployments',
        category: 'Workloads',
        summary: 'Deployments with desired, ready, and available replica counts to spot stalled rollouts.',
      },
      {
        name: 'get_services',
        category: 'Networking',
        summary: 'Cluster services with type, ClusterIP, external IPs, and exposed ports.',
      },
      {
        name: 'get_events',
        category: 'Events',
        summary: 'Kubernetes events from the latest snapshot (filterable by namespace and Normal/Warning).',
      },
      {
        name: 'get_recent_events',
        category: 'Timeline',
        summary:
          'Durable operational timeline of registrations, disconnects, reconnects, and version changes.',
      },
      {
        name: 'get_policy_results',
        category: 'Policy & Drift',
        summary:
          'Cross-cluster policy & drift check evaluations (pass, fail, unknown, stale) with severity and scope.',
      },
      {
        name: 'get_alerts',
        category: 'Alerts',
        summary:
          'Active and recent fleet health alerts with firing state, severity, and webhook delivery details.',
      },
      {
        name: 'find_crashloop_pods',
        category: 'Diagnostics',
        summary:
          'Pods in CrashLoopBackOff or with >= 5 container restarts across one cluster or the whole fleet.',
      },
      {
        name: 'get_pod_logs',
        category: 'Logs',
        summary:
          'Recent container log lines including previous=true for crashlooping containers (default 100 lines, max 1000, capped at 256 KiB).',
      },
      {
        name: 'diagnose_cluster',
        category: 'Diagnostics',
        summary:
          'Composite report combining cluster status, unhealthy deployments, crashloops, Warning events, policy drift, and deep UI links.',
      },
    ],
    samplePrompts: [
      'Run triage_fleet across the demo clusters and list the top issues with UI links.',
      'Find crashlooping pods across the fleet and show me the previous container logs from the worst one.',
      'Check policy drift, stalled deployments, and active alerts on demo-eu-west.',
      'Draft a share_incident_brief for demo-eu-west that I can paste into Slack for app engineers.',
    ],
  },

  architecture: {
    id: 'architecture',
    eyebrow: 'Architecture',
    title: 'One 16 MB boundary between your fleet and every client',
    subtitle:
      'No management cluster, no CRDs, no cert-manager, and no inbound firewall rules to your cluster API servers.',
    pillars: [
      {
        index: '01',
        title: 'The hub is the boundary',
        description:
          'One static Go binary serves the embedded React UI, REST API, WebSocket API, SSE log relay, policy engine, signed alert worker, Prometheus /metrics, and MCP clients behind role-based auth (admin, operator, read_only) and an append-only audit log.',
      },
      {
        index: '02',
        title: 'Agents stay minimal & outbound',
        description:
          'One lightweight Deployment per cluster (50m CPU / 64Mi RAM default requests) registers with a shared token, waits for operator or admin approval, then initiates outbound HTTPS heartbeats (15s), snapshots (30s), and a reverse WebSocket channel for logs.',
      },
      {
        index: '03',
        title: 'Operational history survives outages',
        description:
          'SQLite in WAL mode persists each cluster’s latest snapshot alongside a 90-day operational timeline that survives disconnects and cluster deletion, marking a cluster unreachable 90 to 120 seconds after its last heartbeat.',
      },
    ],
    topologyCaption:
      'One 16 MB Go hub + SQLite. One 3-rule read-only outbound agent per cluster.',
  },

  comparison: {
    id: 'compare',
    eyebrow: 'Comparison',
    title: 'How kfleet compares to Rancher, Lens, k9s, Argo CD, and Headlamp',
    subtitle:
      'Read-only multi-cluster visibility and safe MCP diagnostics in a single Go + SQLite binary — without cluster-admin agents, heavy management planes, or kubeconfig sprawl.',
    footnote:
      'Choose Rancher or Argo CD when you need cluster lifecycle provisioning or GitOps mutations. Open an issue on GitHub if any cell is out of date.',
    quickDeploy: {
      label: 'Local 3-cluster deploy (Homebrew + kind)',
      command: 'brew install --cask 1solomonwakhungu/tap/kfleet && kfleet quickstart',
    },
    columns: [
      'Capability',
      'kfleet',
      'Rancher',
      'Lens / Freelens',
      'k9s',
      'Argo CD',
      'Headlamp',
    ],
    rows: [
      {
        capability: 'Primary role',
        values: [
          'Read-only multi-cluster dashboard & MCP diagnostics',
          'Full cluster lifecycle & multi-cluster management',
          'Desktop Kubernetes IDE',
          'Terminal UI for interactive cluster ops',
          'GitOps continuous delivery & sync',
          'Extensible Kubernetes web & desktop UI',
        ],
      },
      {
        capability: 'RAM & binary footprint',
        values: [
          '16 MB Go binary + SQLite (under 20 MB idle RAM in demo mode)',
          'Dedicated K8s management cluster',
          'Electron desktop app',
          'Local Go CLI binary',
          'Multi-component K8s stack',
          'Lightweight Go backend + web/desktop UI',
        ],
      },
      {
        capability: 'Multi-cluster zero-kubeconfig model',
        values: [
          'Yes — zero kubeconfigs; outbound agents over HTTPS/WS',
          'Central proxy + downstream cluster-admin agent',
          'No — per-user local kubeconfigs (paid Lens can connect through an outbound agent)',
          'No — per-user local kubeconfig contexts',
          'No — stores cluster credentials in control plane',
          'Per-user kubeconfigs or in-cluster SA',
        ],
      },
      {
        capability: 'Security & RBAC posture',
        values: [
          'Strict read-only (3 RBAC rules, no Secrets, zero writes)',
          'Full read/write (cluster-admin agent)',
          'Inherits user kubeconfig RBAC (read/write)',
          'Inherits user kubeconfig RBAC (read/write)',
          'Write/sync RBAC to reconcile manifests',
          'Inherits user RBAC (read/write)',
        ],
      },
      {
        capability: 'Built-in MCP server',
        values: [
          'Yes — 13 read-only MCP tools (Claude, Cursor, Codex)',
          'Liz + MCP (Rancher Prime)',
          'Prism + MCP (commercial Lens) / None (Freelens)',
          'None built in',
          'External / community MCP servers',
          'None built in (AI Assistant plugin is an MCP client)',
        ],
      },
      {
        capability: 'Offline history & drift checks',
        values: [
          'Last snapshot + 90-day SQLite timeline + 7 drift checks',
          'Last cluster status + Fleet drift detection for GitOps apps',
          'None (live-pull only)',
          'None (live-pull only)',
          'Git-to-cluster sync drift for managed apps',
          'None (live-pull only)',
        ],
      },
      {
        capability: 'Pricing & license',
        values: [
          '$0 / Free / Open Source (Apache 2.0)',
          'Apache 2.0 core / Prime enterprise add-ons',
          'Proprietary free/paid (Lens) / MIT (Freelens)',
          '$0 / Apache 2.0',
          '$0 / Apache 2.0 (CNCF)',
          '$0 / Apache 2.0 (CNCF)',
        ],
      },
      {
        capability: 'Quickstart / deploy',
        values: [
          'docker run demo or brew + kfleet quickstart',
          'Helm on a management cluster (cert-manager for default certs)',
          'Desktop installer + kubeconfig import',
          'brew install k9s + existing kubeconfig',
          'kubectl apply / Helm + Git repo & App CRDs',
          'Desktop app or Helm chart',
        ],
      },
    ],
  },

  quickstart: {
    id: 'quickstart',
    eyebrow: 'Quickstart',
    title: 'Try it now',
    subtitle:
      'Explore the hosted demo immediately, spin up a local Docker container with no Kubernetes, launch three kind clusters via Homebrew, or deploy with Helm.',
    tabs: [
      {
        id: 'live',
        label: 'Live demo',
        badge: 'Hosted',
        title: 'Explore the hosted synthetic fleet',
        description:
          'Open the read-only demo in your browser or connect your MCP client right now — zero logins, zero kubeconfigs, HTTP 405 on all writes.',
        steps: [
          {
            label: 'Open the web UI',
            command: 'https://kfleet.sullylab.de',
            note: 'Three synthetic clusters (demo-us-central, demo-eu-west, demo-edge-lab) with live log simulation, policy drift, and timeline history.',
          },
          {
            label: 'Connect an MCP client (no credentials)',
            command: 'KFLEET_HUB_URL=https://kfleet.sullylab.de kfleet mcp',
            note: 'Or register it directly in Claude Code with: claude mcp add kfleet-demo -e KFLEET_HUB_URL=https://kfleet.sullylab.de -- kfleet mcp',
          },
        ],
      },
      {
        id: 'docker',
        label: 'Docker',
        badge: '10s',
        title: 'Run locally with no Kubernetes required',
        description:
          'Starts the embedded React UI and REST API against an in-memory SQLite database seeded with three synthetic clusters.',
        steps: [
          {
            label: `Launch hub ${releaseTag} in demo mode`,
            command:
              `docker run --rm -p 8080:8080 \\\n  -e KFLEET_DEMO_MODE=true \\\n  ghcr.io/1solomonwakhungu/kfleet/hub:${releaseTag}`,
            note: 'Then open http://localhost:8080 in your browser.',
          },
        ],
      },
      {
        id: 'brew',
        label: 'Homebrew + kind',
        badge: '3 clusters',
        title: 'Boot three real local kind clusters',
        description:
          'Installs the kfleet CLI (quickstart + read-only MCP server) with kind, kubectl, and helm, then deploys the released hub and three agents locally.',
        steps: [
          {
            label: 'Install the Homebrew cask',
            command: 'brew install --cask 1solomonwakhungu/tap/kfleet',
          },
          {
            label: 'Create three kind clusters and start the stack',
            command: 'kfleet quickstart',
            note: 'Prints your local hub URL and generated admin credentials. Run kfleet cleanup to remove what it created.',
          },
          {
            label: 'Start the read-only stdio MCP server',
            command: 'kfleet mcp',
          },
        ],
      },
      {
        id: 'helm',
        label: 'Helm',
        badge: 'Prod',
        title: 'Deploy hub + outbound agents via OCI Helm charts',
        description:
          'Install the hub once with SQLite persistence enabled, then deploy the 3-rule read-only agent into every cluster you want to observe.',
        steps: [
          {
            label: '1. Install kfleet-hub (once)',
            command: `export KFLEET_REGISTRATION_TOKEN="$(openssl rand -hex 32)"
export KFLEET_ADMIN_PASSWORD="$(openssl rand -base64 24)"

helm upgrade --install kfleet-hub \\
  oci://ghcr.io/1solomonwakhungu/charts/kfleet-hub \\
  --version ${version} \\
  --namespace kfleet-system \\
  --create-namespace \\
  --set registration.token="$KFLEET_REGISTRATION_TOKEN" \\
  --set-string auth.bootstrapAdmin.username=admin \\
  --set-string auth.bootstrapAdmin.email=admin@example.com \\
  --set-string auth.bootstrapAdmin.password="$KFLEET_ADMIN_PASSWORD" \\
  --set persistence.enabled=true \\
  --set persistence.size=1Gi`,
          },
          {
            label: '2. Install kfleet-agent in each cluster',
            command: `helm upgrade --install kfleet-agent \\
  oci://ghcr.io/1solomonwakhungu/charts/kfleet-agent \\
  --version ${version} \\
  --kube-context my-cluster \\
  --namespace kfleet-system \\
  --create-namespace \\
  --set hub.url=https://kfleet.example.com \\
  --set hub.token="$KFLEET_REGISTRATION_TOKEN" \\
  --set cluster.name=my-cluster`,
            note: 'Sign in to the hub UI and approve the pending agent on the Agents page.',
          },
        ],
      },
    ],
  },

  tradeoffs: {
    eyebrow: 'Honest scope',
    title: 'When to pick something else',
    subtitle:
      'kfleet is intentionally narrow and read-only. Pick Rancher, Argo CD, or an interactive client when you need mutations or active-active HA.',
    items: [
      {
        scenario: 'Full cluster lifecycle, provisioning, or day-2 mutations',
        recommendation: 'Use Rancher, Cluster API, or OCM.',
        reason:
          'Rancher manages node pools, RBAC sync, and cluster mutations with a downstream cluster-admin agent. kfleet never writes to Kubernetes clusters.',
      },
      {
        scenario: 'GitOps continuous delivery and automated reconciliation',
        recommendation: 'Use Argo CD or Flux.',
        reason:
          'Argo CD reconciles manifests from Git into clusters. kfleet detects 7 read-only drift and policy conditions without auto-mutating workloads.',
      },
      {
        scenario: 'Interactive debugging (exec, port-forward, editing YAML)',
        recommendation: 'Use k9s, Lens / Freelens, Headlamp, or kubectl.',
        reason:
          'kfleet focuses on zero-kubeconfig fleet visibility, drift checks, and pod log inspection rather than interactive cluster mutation.',
      },
      {
        scenario: 'Multi-replica active-active HA or broad CRD platforms',
        recommendation: 'Use a clustered management plane backed by external storage.',
        reason:
          'The kfleet hub runs as a single replica on SQLite, so a hub outage interrupts visibility, never your workloads. It collects 6 core resource types plus pods/log to keep RBAC at 3 read-only rules.',
      },
    ],
  },

  faq: {
    id: 'faq',
    eyebrow: 'FAQ',
    title: 'Engineering questions, answered directly',
    subtitle:
      'Security boundaries, incumbent trade-offs, storage design, NAT log streaming, and MCP setup.',
    items: [
      {
        id: 'why-no-kubeconfigs',
        question: 'Why does kfleet never store kubeconfigs?',
        answer:
          'Every cluster runs an outbound-only agent that initiates HTTPS and WebSocket connections to the hub after operator or admin approval. Because the hub never dials into Kubernetes API servers, it holds zero kubeconfigs, service account tokens, or cluster certificates — and private or edge clusters never need inbound firewall ports.',
      },
      {
        id: 'can-it-mutate-or-read-secrets',
        question: 'Can kfleet or an AI client modify my clusters or read Secrets?',
        answer:
          'No. The agent ClusterRole grants exactly 3 read-only RBAC rules: list on pods, services, nodes, events, namespaces, and deployments, plus get on pods/log. It cannot read Secrets or ConfigMaps and has no write verbs. MCP clients only talk to the hub through 13 read-only tools as a read_only user (or anonymously against demo mode).',
      },
      {
        id: 'compare-rancher-lens-k9s-argocd',
        question: 'How does kfleet compare to Rancher, Lens, k9s, Argo CD, and Headlamp?',
        answer:
          'kfleet is a 16 MB single binary Kubernetes control plane built strictly for read-only multi-cluster visibility and MCP diagnostics with zero stored kubeconfigs. Choose Rancher when you need full cluster lifecycle provisioning and day-2 mutations, Argo CD when you need GitOps deployment reconciliation, and k9s, Lens / Freelens, or Headlamp when you need interactive exec, port-forwarding, or live YAML edits.',
      },
      {
        id: 'mcp-claude-cursor-codex',
        question: 'Can I use kfleet as a read-only Kubernetes MCP server with Claude, Cursor, and Codex?',
        answer:
          'Yes. Both the kfleet CLI (kfleet mcp via Homebrew) and the hub binary (hub mcp from GitHub Releases or Docker) include a built-in stdio MCP server exposing 13 read-only tools, including list_clusters, get_pods, get_deployments, get_pod_logs, get_policy_results, get_alerts, and diagnose_cluster, plus 3 guided prompts and 2 resources. AI clients authenticate to the hub as a read_only user — never with a kubeconfig.',
      },
      {
        id: 'why-sqlite',
        question: 'Why SQLite instead of Postgres or a management cluster?',
        answer:
          'Shipping a single static Go binary (CGO_ENABLED=0) with SQLite in WAL mode eliminates management clusters, CRDs, operators, and external database maintenance while idling under 20 MB of memory. One file stores latest snapshots, a 90-day append-only operational timeline, alert state, and the audit log.',
      },
      {
        id: 'how-pod-logs-work',
        question: 'How does live pod log streaming work for private or NAT clusters?',
        answer:
          'Each approved agent keeps an outbound WebSocket connection open to the hub. When a browser or MCP client requests container logs (including previous=true for crashlooping containers), the hub sends the log request down that reverse channel and streams lines back over Server-Sent Events with a 512-line per-stream backpressure buffer.',
      },
      {
        id: 'how-to-test-mcp',
        question: 'How do I test kfleet and its MCP server?',
        answer:
          `Open the hosted read-only demo at https://kfleet.sullylab.de or connect MCP with zero credentials using KFLEET_HUB_URL=https://kfleet.sullylab.de kfleet mcp. Locally, run the 10-second Docker demo (docker run --rm -p 8080:8080 -e KFLEET_DEMO_MODE=true ghcr.io/1solomonwakhungu/kfleet/hub:${releaseTag}) or create three real local kind clusters with brew install --cask 1solomonwakhungu/tap/kfleet && kfleet quickstart.`,
      },
      {
        id: 'license-and-production',
        question: 'What does kfleet cost, what license is it under, and how is it deployed in production?',
        answer:
          'kfleet is $0, free, and open source under the Apache License 2.0 with no enterprise paywalls or per-cluster fees. In production, install the hub once via the kfleet-hub OCI Helm chart (or run the static binary/container on a VM) with SQLite persistence enabled, then deploy kfleet-agent in each cluster using existing Kubernetes Secrets and custom CA bundles as needed.',
      },
    ],
  },

  cta: {
    headline: 'See a demo fleet right now. Share with your whole team for $0.',
    description:
      'Explore the hosted 3-cluster synthetic fleet with zero install, connect Claude Code, Cursor, Claude Desktop, or Codex to the instant demo MCP hub, or install it with Helm.',
    primaryCta: {
      label: 'Try Live Demo Fleet',
      href: liveDemoUrl,
      external: true,
    },
    secondaryCta: {
      label: 'Quickstart',
      href: '#quickstart',
      external: false,
    },
    tertiaryCta: {
      label: 'Star on GitHub',
      href: repoUrl,
      external: true,
    },
    trustFootnote:
      '100% read-only (3-rule RBAC) · Zero central kubeconfigs · Apache 2.0 · Unlimited read-only viewers',
  },

  footer: {
    tagline:
      'Read-only multi-cluster Kubernetes visibility & MCP diagnostics in a single 16 MB Go + SQLite binary.',
    copyright: 'kfleet · Apache License 2.0 · Updated 2026',
    columns: [
      {
        title: 'Product',
        links: [
          { label: 'Live demo', href: liveDemoUrl, external: true },
          { label: 'Specs & pricing', href: '#specs', external: false },
          { label: 'Features', href: '#features', external: false },
          { label: 'MCP server', href: '#mcp', external: false },
          { label: 'Compare', href: '#compare', external: false },
          { label: 'Quickstart', href: '#quickstart', external: false },
          { label: `Release ${releaseTag}`, href: releaseUrl, external: true },
        ],
      },
      {
        title: 'Documentation',
        links: [
          { label: 'Docs index', href: `${docsBaseUrl}/README.md`, external: true },
          { label: 'Operations runbook', href: `${docsBaseUrl}/operations.md`, external: true },
          { label: 'Pod log streaming', href: `${docsBaseUrl}/pod-logs.md`, external: true },
          { label: 'Policy & drift', href: `${docsBaseUrl}/policy-drift.md`, external: true },
          { label: 'Fleet health alerts', href: `${docsBaseUrl}/alerts.md`, external: true },
          { label: 'REST API', href: `${docsBaseUrl}/api.md`, external: true },
        ],
      },
      {
        title: 'Project',
        links: [
          { label: 'GitHub', href: repoUrl, external: true },
          { label: 'Harlo', href: harloUrl, external: true },
          { label: 'Discussions', href: `${repoUrl}/discussions`, external: true },
          { label: 'Issues', href: `${repoUrl}/issues`, external: true },
          { label: 'Contributing', href: `${repoUrl}/blob/main/CONTRIBUTING.md`, external: true },
          { label: 'Apache 2.0 License', href: `${repoUrl}/blob/main/LICENSE`, external: true },
        ],
      },
    ],
  },
}
