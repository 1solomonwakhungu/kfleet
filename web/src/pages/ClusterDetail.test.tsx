import { act, fireEvent, render, screen, waitFor } from '@testing-library/react'
import { MemoryRouter, Route, Routes, useLocation } from 'react-router-dom'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

import ClusterDetail from './ClusterDetail'
import { AuthProvider } from '../auth/AuthContext'
import { DETAIL_REFRESH_INTERVAL_MS } from '../hooks/useClusterDetail'
import { api, ApiError } from '../lib/api'
import type { ClusterStatus } from '../types/cluster'
import type { PodInfo } from '../types/resources'

const status: ClusterStatus = {
  cluster: {
    id: 'cluster-a',
    name: 'Cluster A',
    health: 'healthy',
    nodeCount: 1,
    podCount: 2,
    k8sVersion: '1.31',
    agentVersion: '0.1',
    lastHeartbeat: '2026-07-19T12:00:00Z',
    registeredAt: '2026-07-19T11:00:00Z',
    labels: {},
  },
  nodes: [],
}

const pods: PodInfo[] = [
  {
    name: 'api-7d9f',
    namespace: 'payments',
    phase: 'Running',
    nodeName: 'node-1',
    restartCount: 0,
    ready: true,
    startTime: '2026-07-19T10:00:00Z',
  },
  {
    name: 'worker-1',
    namespace: 'default',
    phase: 'Running',
    nodeName: 'node-2',
    restartCount: 1,
    ready: false,
    startTime: '2026-07-19T09:00:00Z',
  },
]

let latestSearch = ''

function SearchProbe() {
  const location = useLocation()
  latestSearch = location.search
  return null
}

function renderDetail(id = 'cluster-a', search = '') {
  latestSearch = ''
  return render(
    <MemoryRouter initialEntries={[`/clusters/${id}${search}`]}>
      <AuthProvider>
        <Routes>
          <Route path="/clusters/:id" element={<ClusterDetail />} />
        </Routes>
        <SearchProbe />
      </AuthProvider>
    </MemoryRouter>,
  )
}

// The log viewer opens an EventSource as soon as a pod is selected; jsdom has
// no EventSource, so tests stub it with an inert stand-in.
class StubEventSource {
  static CONNECTING = 0
  static OPEN = 1
  static CLOSED = 2
  readyState = StubEventSource.CONNECTING
  onopen: (() => void) | null = null
  onmessage: ((event: MessageEvent) => void) | null = null
  onerror: (() => void) | null = null
  close(): void {}
  addEventListener(): void {}
  removeEventListener(): void {}
}

function searchParam(name: string): string | null {
  return new URLSearchParams(latestSearch).get(name)
}

describe('ClusterDetail error states', () => {
  beforeEach(() => {
    vi.stubGlobal('fetch', vi.fn().mockResolvedValue(new Response(JSON.stringify({
      id: 'admin-1',
      username: 'admin',
      email: 'admin@example.com',
      role: 'admin',
      disabled: false,
      createdAt: '2026-07-23T00:00:00Z',
      updatedAt: '2026-07-23T00:00:00Z',
    }), {
      status: 200,
      headers: { 'Content-Type': 'application/json' },
    })))
    vi.spyOn(api, 'getClusterStatus').mockResolvedValue(status)
    vi.spyOn(api, 'getPods').mockResolvedValue([])
    vi.spyOn(api, 'getServices').mockResolvedValue([])
    vi.spyOn(api, 'getDeployments').mockResolvedValue([])
    vi.spyOn(api, 'getEvents').mockResolvedValue([])
    vi.spyOn(api, 'getNamespaces').mockResolvedValue([])
  })

  afterEach(() => {
    vi.unstubAllGlobals()
    vi.restoreAllMocks()
    document.title = 'kfleet'
  })

  it('shows "Cluster not found" without the retry banner when the cluster does not exist', async () => {
    vi.mocked(api.getClusterStatus).mockRejectedValue(new ApiError(404, 'cluster not found'))

    renderDetail('gone')

    expect(await screen.findByRole('heading', { name: 'Cluster not found' })).toBeTruthy()
    expect(screen.queryByRole('button', { name: 'Retry' })).toBeNull()
    // useDocumentTitle writes the title in a passive effect, which can flush
    // after findByRole has already seen the heading commit to the DOM.
    await waitFor(() => expect(document.title).toBe('Cluster not found · kfleet'))
    expect(screen.getByRole('link', { name: 'Back to clusters' }).getAttribute('href')).toBe('/')
    expect(screen.queryByRole('button', { name: 'Remove cluster' })).toBeNull()
  })

  it('keeps the retry banner and overview-unavailable state for other failures', async () => {
    vi.mocked(api.getClusterStatus).mockRejectedValue(new ApiError(503, 'hub unavailable'))

    renderDetail()

    expect(await screen.findByRole('heading', { name: 'Cluster overview unavailable' })).toBeTruthy()
    expect(screen.getByRole('button', { name: 'Retry' })).toBeTruthy()
    expect(document.title).toBe('Loading · kfleet')
  })
})

describe('ClusterDetail deep links', () => {
  beforeEach(() => {
    vi.stubGlobal('fetch', vi.fn().mockResolvedValue(new Response(JSON.stringify({
      id: 'admin-1',
      username: 'admin',
      email: 'admin@example.com',
      role: 'admin',
      disabled: false,
      createdAt: '2026-07-23T00:00:00Z',
      updatedAt: '2026-07-23T00:00:00Z',
    }), {
      status: 200,
      headers: { 'Content-Type': 'application/json' },
    })))
    vi.stubGlobal('EventSource', StubEventSource as unknown as typeof EventSource)
    vi.spyOn(api, 'getClusterStatus').mockResolvedValue(status)
    vi.spyOn(api, 'getPods').mockResolvedValue(pods)
    vi.spyOn(api, 'getServices').mockResolvedValue([])
    vi.spyOn(api, 'getDeployments').mockResolvedValue([])
    vi.spyOn(api, 'getEvents').mockResolvedValue([])
    vi.spyOn(api, 'getNamespaces').mockResolvedValue([])
  })

  afterEach(() => {
    vi.unstubAllGlobals()
    vi.restoreAllMocks()
    document.title = 'kfleet'
  })

  it('opens directly on the deep-linked logs tab', async () => {
    renderDetail('cluster-a', '?tab=logs')

    await waitFor(() =>
      expect(screen.getByRole('link', { name: 'Logs' }).getAttribute('aria-current')).toBe('page'),
    )
    expect(screen.getByRole('region', { name: 'Pod log viewer' })).toBeTruthy()
    expect(screen.getByRole('link', { name: /^Pods/ }).getAttribute('aria-current')).toBeNull()
  })

  it('deep links into a namespace filter and fetches its resources', async () => {
    renderDetail('cluster-a', '?namespace=payments')

    await waitFor(() =>
      expect(api.getPods).toHaveBeenCalledWith('cluster-a', 'payments', expect.any(AbortSignal)),
    )
    const namespaceSelect = screen.getByLabelText('Namespace') as HTMLSelectElement
    expect(namespaceSelect.value).toBe('payments')
    expect(screen.getByRole('link', { name: /^Pods/ }).getAttribute('aria-current')).toBe('page')
  })

  it('deep links into logs with a selected pod', async () => {
    renderDetail('cluster-a', '?tab=logs&pod=api-7d9f')

    const podSelect = (await screen.findByLabelText('Pod for log stream')) as HTMLSelectElement
    await waitFor(() => expect(podSelect.value).toBe('payments/api-7d9f'))
  })

  it('names the pod when a log link points to one that is gone', async () => {
    renderDetail('cluster-a', '?tab=logs&pod=payments%2Fapi-old')

    expect(await screen.findByText(/payments\/api-old is not in the latest snapshot/)).toBeTruthy()
  })

  it('says a cluster that never reported has no heartbeat', async () => {
    vi.mocked(api.getClusterStatus).mockResolvedValue({
      ...status,
      cluster: { ...status.cluster, lastHeartbeat: '0001-01-01T00:00:00Z' },
    })
    renderDetail('cluster-a')

    const label = await screen.findByText('Last heartbeat')
    expect(label.closest('div')?.parentElement?.textContent).not.toMatch(/Dec 31|Jan 1/)
  })

  it('keeps the log view open when its pod disappears in a refresh', async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true })
    try {
      renderDetail('cluster-a', '?tab=logs&pod=payments%2Fapi-7d9f')
      await waitFor(() => expect(api.getPods).toHaveBeenCalledTimes(1))
      await waitFor(() => expect(screen.queryByText(/Choose a pod above/)).toBeNull())

      vi.mocked(api.getPods).mockResolvedValue([pods[1]])
      await act(async () => vi.advanceTimersByTimeAsync(DETAIL_REFRESH_INTERVAL_MS))

      expect(api.getPods).toHaveBeenCalledTimes(2)
      expect(screen.queryByText(/Choose a pod above/)).toBeNull()
    } finally {
      vi.useRealTimers()
    }
  })

  it('resolves a deep-linked pod by namespace when pod names collide', async () => {
    vi.spyOn(api, 'getPods').mockResolvedValue([
      { ...pods[0], namespace: 'payments' },
      { ...pods[0], namespace: 'kube-system' },
    ])
    renderDetail('cluster-a', '?tab=logs&pod=kube-system/api-7d9f')

    const podInput = (await screen.findByRole('combobox', { name: 'Pod for log stream' })) as HTMLInputElement
    await waitFor(() => expect(podInput.value).toBe('kube-system/api-7d9f'))
    const namespaceInput = screen.getByRole('combobox', { name: 'Namespace for log stream' }) as HTMLInputElement
    expect(namespaceInput.value).toBe('kube-system')
    expect(screen.getByRole('log', { name: 'Logs for kube-system/api-7d9f' })).toBeTruthy()
  })

  it('carries tab and pod params when opening logs from the pods tab', async () => {
    renderDetail('cluster-a', '?namespace=payments')

    fireEvent.click(
      await screen.findByRole('button', { name: 'View logs for pod api-7d9f in namespace payments' }),
    )

    await waitFor(() => expect(searchParam('tab')).toBe('logs'))
    expect(searchParam('pod')).toBe('payments/api-7d9f')
    expect(searchParam('namespace')).toBe('payments')
  })

  it('updates the URL on tab switches without a full navigation', async () => {
    renderDetail('cluster-a', '?namespace=payments')

    await waitFor(() => expect(api.getClusterStatus).toHaveBeenCalledTimes(1))
    fireEvent.click(screen.getByRole('link', { name: /^Services/ }))

    await waitFor(() => expect(searchParam('tab')).toBe('services'))
    expect(searchParam('namespace')).toBe('payments')
    expect(api.getClusterStatus).toHaveBeenCalledTimes(1)

    fireEvent.click(screen.getByRole('link', { name: /^Pods/ }))
    await waitFor(() => expect(latestSearch).toBe('?namespace=payments'))
    expect(api.getClusterStatus).toHaveBeenCalledTimes(1)
  })

  it('clears the pod param when leaving the logs tab', async () => {
    renderDetail('cluster-a', '?tab=logs&pod=api-7d9f')

    const podSelect = (await screen.findByLabelText('Pod for log stream')) as HTMLSelectElement
    await waitFor(() => expect(podSelect.value).toBe('payments/api-7d9f'))

    fireEvent.click(screen.getByRole('link', { name: /^Pods/ }))

    await waitFor(() => expect(latestSearch).toBe(''))
    expect(searchParam('pod')).toBeNull()
  })

  it('syncs the search filter query parameter q with the URL', async () => {
    renderDetail('cluster-a', '?q=api-7d9f')

    const filterInput = (await screen.findByRole('searchbox', { name: 'Filter resources' })) as HTMLInputElement
    expect(filterInput.value).toBe('api-7d9f')
    expect(await screen.findByText('api-7d9f')).toBeTruthy()
    expect(screen.queryByText('worker-1')).toBeNull()

    fireEvent.change(filterInput, { target: { value: 'worker' } })
    await waitFor(() => expect(searchParam('q')).toBe('worker'))
  })

  it('renders ShareIncidentMenu actions for brief, HTML snapshot, deep link, and MCP prompt', async () => {
    const writeText = vi.fn().mockResolvedValue(undefined)
    Object.defineProperty(navigator, 'clipboard', {
      configurable: true,
      value: { writeText },
    })
    const createObjectURL = vi.fn().mockReturnValue('blob:snapshot')
    const revokeObjectURL = vi.fn()
    vi.stubGlobal('URL', { ...URL, createObjectURL, revokeObjectURL })
    const clickSpy = vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(() => {})

    renderDetail('cluster-a', '?namespace=payments')
    await screen.findByRole('heading', { name: 'Cluster A' })

    // Copy Incident Brief (Markdown)
    fireEvent.click(screen.getByRole('button', { name: 'Share incident' }))
    fireEvent.click(await screen.findByText('Copy Incident Brief (Markdown)'))
    await waitFor(() => expect(writeText).toHaveBeenCalledTimes(1))
    expect(writeText.mock.calls[0][0]).toContain('## Incident Brief: Cluster A')

    // Download Read-Only HTML Snapshot (delayed revokeObjectURL for Safari/Firefox reliability)
    fireEvent.click(screen.getByRole('button', { name: 'Share incident' }))
    fireEvent.click(await screen.findByText('Download Read-Only HTML Snapshot'))
    await waitFor(() => expect(createObjectURL).toHaveBeenCalledTimes(1))
    expect(clickSpy).toHaveBeenCalledTimes(1)
    expect(revokeObjectURL).not.toHaveBeenCalled()
    await waitFor(() => expect(revokeObjectURL).toHaveBeenCalledWith('blob:snapshot'), { timeout: 2000 })

    // Copy Deep Link
    fireEvent.click(screen.getByRole('button', { name: 'Share incident' }))
    fireEvent.click(await screen.findByText('Copy Deep Link'))
    await waitFor(() => expect(writeText).toHaveBeenCalledTimes(2))

    // Copy MCP Prompt for AI
    fireEvent.click(screen.getByRole('button', { name: 'Share incident' }))
    fireEvent.click(await screen.findByText('Copy MCP Prompt for AI'))
    await waitFor(() => expect(writeText).toHaveBeenCalledTimes(3))
    expect(writeText.mock.calls[2][0]).toContain('diagnose_cluster')
    expect(writeText.mock.calls[2][0]).toContain('cluster-a')
  })

  it('displays plain-English diagnostics when issues exist and jumps straight to logs', async () => {
    vi.mocked(api.getClusterStatus).mockResolvedValue({
      ...status,
      cluster: { ...status.cluster, health: 'degraded' },
    })
    vi.mocked(api.getPods).mockResolvedValue([
      {
        name: 'checkout-0',
        namespace: 'payments',
        phase: 'Running',
        nodeName: 'node-1',
        restartCount: 5,
        ready: false,
        startTime: '2026-07-19T09:00:00Z',
      },
    ])
    vi.mocked(api.getEvents).mockResolvedValue([
      {
        clusterId: 'cluster-a',
        namespace: 'payments',
        reason: 'OOMKilled',
        message: 'Container checkout exceeded memory limit',
        type: 'Warning',
        count: 3,
        lastTimestamp: '2026-07-19T11:59:00Z',
      },
    ])

    renderDetail('cluster-a')

    expect(await screen.findByRole('heading', { name: 'Plain-English diagnostics' })).toBeTruthy()
    expect(screen.getByText(/Container ran out of memory/)).toBeTruthy()

    fireEvent.click(screen.getByRole('button', { name: 'Inspect logs' }))
    await waitFor(() => expect(searchParam('tab')).toBe('logs'))
    expect(searchParam('pod')).toBe('payments/checkout-0')
  })
})
