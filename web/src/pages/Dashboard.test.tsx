import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import { MemoryRouter } from 'react-router-dom'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

import { Dashboard } from './Dashboard'
import { AuthProvider } from '../auth/AuthContext'
import { api } from '../lib/api'
import type { Alert } from '../types/alert'
import type { Cluster } from '../types/cluster'
import type { PolicyResultsResponse } from '../types/policy'

const healthyCluster: Cluster = {
  id: 'prod-eu',
  name: 'Prod EU',
  health: 'healthy',
  nodeCount: 3,
  podCount: 30,
  k8sVersion: '1.31.2',
  agentVersion: '0.3.0',
  lastHeartbeat: '2026-07-19T12:00:00Z',
  registeredAt: '2026-07-01T10:00:00Z',
  labels: { env: 'prod' },
}

const degradedCluster: Cluster = {
  id: 'prod-us',
  name: 'Prod US',
  health: 'degraded',
  nodeCount: 4,
  podCount: 42,
  k8sVersion: '1.31.2',
  agentVersion: '0.3.0',
  lastHeartbeat: '2026-07-19T11:59:00Z',
  registeredAt: '2026-07-01T10:00:00Z',
  labels: { env: 'prod' },
}

const firingAlert: Alert = {
  id: 'alert-1',
  ruleId: 'cluster-degraded',
  ruleName: 'Cluster degraded',
  clusterId: 'prod-us',
  clusterName: 'Prod US',
  dedupeKey: 'k-1',
  health: 'degraded',
  severity: 'critical',
  summary: 'Prod US has 2 CrashLoopBackOff pods',
  status: 'firing',
  triggeredAt: '2026-07-19T11:58:00Z',
  updatedAt: '2026-07-19T11:58:00Z',
  deliveryStatus: 'delivered',
  deliveryAttempts: 1,
}

const failingPolicyResponse: PolicyResultsResponse = {
  results: [
    {
      policyId: 'k8s-skew',
      policyName: 'Kubernetes version drift',
      category: 'lifecycle',
      severity: 'high',
      scope: 'cluster',
      status: 'fail',
      subject: { clusterId: 'prod-us', clusterName: 'Prod US' },
      message: 'Cluster is running an outdated minor release',
      evaluatedAt: '2026-07-19T12:00:00Z',
    },
  ],
  summary: {
    total: 1,
    byStatus: { pass: 0, fail: 1, stale: 0, unknown: 0 },
    bySeverity: { critical: 0, high: 1, medium: 0, low: 0 },
    clusterCount: 2,
    evaluatedAt: '2026-07-19T12:00:00Z',
  },
}

function mockFetchForDashboard(clusters: Cluster[], role: 'admin' | 'operator' | 'read_only' = 'admin') {
  vi.stubGlobal(
    'fetch',
    vi.fn().mockImplementation((input: RequestInfo | URL) => {
      const url = typeof input === 'string' ? input : input instanceof URL ? input.toString() : input.url
      if (url.endsWith('/api/v1/auth/me')) {
        return Promise.resolve(
          new Response(
            JSON.stringify({
              id: 'user-1',
              username: role,
              email: `${role}@example.com`,
              role,
              disabled: false,
              createdAt: '2026-07-01T00:00:00Z',
              updatedAt: '2026-07-01T00:00:00Z',
            }),
            { status: 200, headers: { 'Content-Type': 'application/json' } },
          ),
        )
      }
      if (url.endsWith('/api/v1/clusters')) {
        return Promise.resolve(
          new Response(JSON.stringify({ clusters }), {
            status: 200,
            headers: { 'Content-Type': 'application/json' },
          }),
        )
      }
      return Promise.resolve(new Response('{}', { status: 200, headers: { 'Content-Type': 'application/json' } }))
    }),
  )
}

function renderDashboard() {
  return render(
    <MemoryRouter>
      <AuthProvider>
        <Dashboard />
      </AuthProvider>
    </MemoryRouter>,
  )
}

describe('Dashboard fleet triage and onboarding', () => {
  const writeText = vi.fn().mockResolvedValue(undefined)

  beforeEach(() => {
    writeText.mockClear()
    Object.defineProperty(navigator, 'clipboard', {
      configurable: true,
      value: { writeText },
    })
  })

  afterEach(() => {
    vi.unstubAllGlobals()
    vi.restoreAllMocks()
  })

  it('renders the Needs Attention triage card with direct links and Copy Fleet Brief action', async () => {
    mockFetchForDashboard([healthyCluster, degradedCluster])
    vi.spyOn(api, 'listAlerts').mockResolvedValue([firingAlert])
    vi.spyOn(api, 'getPolicyResults').mockResolvedValue(failingPolicyResponse)

    renderDashboard()

    expect(await screen.findByRole('heading', { name: 'Needs attention' })).toBeTruthy()
    expect(await screen.findByText(/Prod US has 2 CrashLoopBackOff pods/)).toBeTruthy()
    expect(await screen.findByText(/Kubernetes version drift/)).toBeTruthy()

    const inspectEventsLink = screen.getByRole('link', { name: 'Inspect events' })
    expect(inspectEventsLink.getAttribute('href')).toBe('/clusters/prod-us?tab=events')
    expect(screen.getByRole('link', { name: 'View alerts' }).getAttribute('href')).toBe('/alerts')
    expect(screen.getByRole('link', { name: 'View policies' }).getAttribute('href')).toBe('/policies')

    fireEvent.click(screen.getByRole('button', { name: 'Copy Fleet Brief' }))
    await waitFor(() => expect(writeText).toHaveBeenCalledTimes(1))
    expect(writeText.mock.calls[0][0]).toContain('NEEDS ATTENTION')
    expect(writeText.mock.calls[0][0]).toContain('Prod US')
    expect(await screen.findByRole('button', { name: 'Copied brief' })).toBeTruthy()
  })

  it('renders a compact all-clear summary when all clusters are healthy and no issues exist', async () => {
    mockFetchForDashboard([healthyCluster])
    vi.spyOn(api, 'listAlerts').mockResolvedValue([])
    vi.spyOn(api, 'getPolicyResults').mockResolvedValue({
      results: [],
      summary: {
        total: 0,
        byStatus: { pass: 0, fail: 0, stale: 0, unknown: 0 },
        bySeverity: { critical: 0, high: 0, medium: 0, low: 0 },
        clusterCount: 1,
        evaluatedAt: '2026-07-19T12:00:00Z',
      },
    })

    renderDashboard()

    expect(await screen.findByText(/All clear — fleet is healthy/)).toBeTruthy()
    expect(screen.queryByRole('heading', { name: 'Needs attention' })).toBeNull()
    expect(screen.getByRole('button', { name: 'Copy Fleet Brief' })).toBeTruthy()
  })

  it('degrades gracefully without breaking Dashboard when alerts and policies requests fail', async () => {
    mockFetchForDashboard([healthyCluster])
    vi.spyOn(api, 'listAlerts').mockRejectedValue(new Error('alerts unavailable'))
    vi.spyOn(api, 'getPolicyResults').mockRejectedValue(new Error('policies unavailable'))

    renderDashboard()

    expect(await screen.findByText('Prod EU')).toBeTruthy()
    expect(screen.getByText(/All clear — fleet is healthy/)).toBeTruthy()
  })

  it('shows no fleet totals when the first load fails', async () => {
    vi.stubGlobal('fetch', vi.fn().mockRejectedValue(new Error('Failed to fetch')))
    renderDashboard()

    expect(await screen.findByText(/did not return a cluster snapshot/)).toBeTruthy()
    expect(screen.queryByText('None need attention')).toBeNull()
  })

  it('renders the zero-cluster onboarding panel with read-only trust strip, snippets, and links', async () => {
    mockFetchForDashboard([], 'operator')
    vi.spyOn(api, 'listAlerts').mockResolvedValue([])
    vi.spyOn(api, 'getPolicyResults').mockResolvedValue({
      results: [],
      summary: {
        total: 0,
        byStatus: { pass: 0, fail: 0, stale: 0, unknown: 0 },
        bySeverity: { critical: 0, high: 0, medium: 0, low: 0 },
        clusterCount: 0,
        evaluatedAt: '2026-07-19T12:00:00Z',
      },
    })

    renderDashboard()

    expect(
      await screen.findByRole('heading', { name: 'Connect your first Kubernetes cluster in 60 seconds' }),
    ).toBeTruthy()
    expect(screen.getByText('3-Rule Read-Only RBAC')).toBeTruthy()
    expect(screen.getByText('Zero Central Kubeconfigs')).toBeTruthy()
    expect(screen.getByText('Zero Secrets Access')).toBeTruthy()
    expect(screen.getByText('Unlimited Read-Only Viewers')).toBeTruthy()
    expect(screen.getByText('kfleet quickstart')).toBeTruthy()

    // Switch to Helm install snippet and verify exact OCI chart URI and Helm values flags.
    fireEvent.click(screen.getByRole('button', { name: 'Helm install' }))
    expect(screen.getByText(/oci:\/\/ghcr\.io\/1solomonwakhungu\/charts\/kfleet-agent/)).toBeTruthy()
    fireEvent.click(screen.getByRole('button', { name: 'Copy command' }))
    await waitFor(() => expect(writeText).toHaveBeenCalledTimes(1))
    const helmCmd = writeText.mock.calls[0][0] as string
    expect(helmCmd).toContain('helm install kfleet-agent oci://ghcr.io/1solomonwakhungu/charts/kfleet-agent')
    expect(helmCmd).toContain('--set hub.url=')
    expect(helmCmd).toContain('--set hub.token=')
    expect(helmCmd).toContain('--set cluster.name=')

    // Operator gets direct /agents link and hosted live demo link.
    expect(screen.getByRole('link', { name: /Manage agents/ }).getAttribute('href')).toBe('/agents')
    expect(screen.getByRole('link', { name: /Open hosted live demo/ }).getAttribute('href')).toBe(
      'https://kfleet.sullylab.de',
    )
  })

  it('hides the /agents management link in onboarding for read_only viewers', async () => {
    mockFetchForDashboard([], 'read_only')
    renderDashboard()

    expect(
      await screen.findByRole('heading', { name: 'Connect your first Kubernetes cluster in 60 seconds' }),
    ).toBeTruthy()
    expect(screen.queryByRole('link', { name: /Manage agents/ })).toBeNull()
    expect(screen.getByRole('link', { name: /Open hosted live demo/ }).getAttribute('href')).toBe(
      'https://kfleet.sullylab.de',
    )
  })

  it('surfaces brief copy failure feedback when clipboard write rejects on FleetTriageCard', async () => {
    writeText.mockRejectedValueOnce(new Error('clipboard blocked'))
    mockFetchForDashboard([healthyCluster])
    vi.spyOn(api, 'listAlerts').mockResolvedValue([])
    vi.spyOn(api, 'getPolicyResults').mockResolvedValue({
      results: [],
      summary: {
        total: 0,
        byStatus: { pass: 0, fail: 0, stale: 0, unknown: 0 },
        bySeverity: { critical: 0, high: 0, medium: 0, low: 0 },
        clusterCount: 1,
        evaluatedAt: '2026-07-19T12:00:00Z',
      },
    })

    renderDashboard()

    const copyButton = await screen.findByRole('button', { name: 'Copy Fleet Brief' })
    fireEvent.click(copyButton)
    expect(await screen.findByRole('button', { name: 'Copy failed' })).toBeTruthy()
  })
})
