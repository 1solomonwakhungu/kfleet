import { fireEvent, render, screen, waitFor, within } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

import { usePodLogs } from '../../hooks/usePodLogs'
import type { PodInfo } from '../../types/resources'
import { LogsTab } from './LogsTab'

vi.mock('../../hooks/usePodLogs', () => ({ usePodLogs: vi.fn() }))

const pods: PodInfo[] = [
  {
    name: 'api-7d9f',
    namespace: 'default',
    phase: 'Running',
    nodeName: 'node-1',
    restartCount: 0,
    ready: true,
    startTime: new Date().toISOString(),
  },
  {
    name: 'ingress-controller',
    namespace: 'kube-system',
    phase: 'Running',
    nodeName: 'node-2',
    restartCount: 1,
    ready: true,
    startTime: new Date().toISOString(),
  },
  {
    name: 'metrics-agent',
    namespace: 'kube-system',
    phase: 'Running',
    nodeName: 'node-1',
    restartCount: 0,
    ready: false,
    startTime: new Date().toISOString(),
  },
]

function openCombobox(label: string) {
  fireEvent.focus(screen.getByRole('combobox', { name: label }))
  return screen.getByRole('listbox', { name: label })
}

describe('LogsTab namespace and pod selectors', () => {
  const onSelectPod = vi.fn()
  const clear = vi.fn()

  beforeEach(() => {
    vi.mocked(usePodLogs).mockReset()
    vi.mocked(usePodLogs).mockReturnValue({
      lines: [],
      status: 'idle',
      error: null,
      clear,
      retry: vi.fn(),
    })
    onSelectPod.mockReset()
    clear.mockReset()
  })

  it('shows a searchable namespace dropdown with all namespaces', () => {
    render(<LogsTab clusterId="c1" pods={pods} selectedPod={undefined} onSelectPod={onSelectPod} />)
    const list = openCombobox('Namespace for log stream')
    expect(within(list).getByText('All namespaces')).toBeTruthy()
    expect(within(list).getByText('default')).toBeTruthy()
    expect(within(list).getByText('kube-system')).toBeTruthy()
  })

  it('filters pod options when a namespace is chosen', () => {
    render(<LogsTab clusterId="c1" pods={pods} selectedPod={undefined} onSelectPod={onSelectPod} />)
    fireEvent.focus(screen.getByRole('combobox', { name: 'Namespace for log stream' }))
    fireEvent.click(within(screen.getByRole('listbox', { name: 'Namespace for log stream' })).getByText('kube-system'))

    const list = openCombobox('Pod for log stream')
    expect(within(list).getByText('kube-system/ingress-controller')).toBeTruthy()
    expect(within(list).queryByText('default/api-7d9f')).toBeNull()
  })

  it('supports type-to-search in the pod dropdown', () => {
    render(<LogsTab clusterId="c1" pods={pods} selectedPod={undefined} onSelectPod={onSelectPod} />)
    const input = screen.getByRole('combobox', { name: 'Pod for log stream' })
    fireEvent.focus(input)
    fireEvent.change(input, { target: { value: 'ingress' } })
    const list = screen.getByRole('listbox', { name: 'Pod for log stream' })
    expect(within(list).getByText('kube-system/ingress-controller')).toBeTruthy()
    expect(within(list).queryByText('default/api-7d9f')).toBeNull()
  })

  it('supports type-to-search in the namespace dropdown', () => {
    render(<LogsTab clusterId="c1" pods={pods} selectedPod={undefined} onSelectPod={onSelectPod} />)
    const input = screen.getByRole('combobox', { name: 'Namespace for log stream' })
    fireEvent.focus(input)
    fireEvent.change(input, { target: { value: 'kube' } })
    const list = screen.getByRole('listbox', { name: 'Namespace for log stream' })
    expect(within(list).getByText('kube-system')).toBeTruthy()
    expect(within(list).queryByText('default')).toBeNull()
  })

  it('selecting a pod reports it to the parent and adopts its namespace', () => {
    render(<LogsTab clusterId="c1" pods={pods} selectedPod={undefined} onSelectPod={onSelectPod} />)
    const podInput = screen.getByRole('combobox', { name: 'Pod for log stream' })
    fireEvent.focus(podInput)
    fireEvent.click(within(screen.getByRole('listbox', { name: 'Pod for log stream' })).getByText('default/api-7d9f'))
    expect(onSelectPod).toHaveBeenCalledWith(pods[0])
  })

  it('selects options with keyboard navigation', () => {
    render(<LogsTab clusterId="c1" pods={pods} selectedPod={undefined} onSelectPod={onSelectPod} />)
    const input = screen.getByRole('combobox', { name: 'Pod for log stream' })
    fireEvent.focus(input)
    fireEvent.keyDown(input, { key: 'ArrowDown' })
    fireEvent.keyDown(input, { key: 'Enter' })
    expect(onSelectPod).toHaveBeenCalledWith(pods[1])
  })

  it('closes the list on Escape and on blur', () => {
    render(<LogsTab clusterId="c1" pods={pods} selectedPod={undefined} onSelectPod={onSelectPod} />)
    const input = screen.getByRole('combobox', { name: 'Pod for log stream' })
    fireEvent.focus(input)
    expect(screen.getByRole('listbox', { name: 'Pod for log stream' })).toBeTruthy()
    fireEvent.keyDown(input, { key: 'Escape' })
    expect(screen.queryByRole('listbox', { name: 'Pod for log stream' })).toBeNull()

    fireEvent.focus(input)
    fireEvent.blur(input)
    expect(screen.queryByRole('listbox', { name: 'Pod for log stream' })).toBeNull()
  })

  it('keeps the typed query when clicking inside the open input', () => {
    render(<LogsTab clusterId="c1" pods={pods} selectedPod={undefined} onSelectPod={onSelectPod} />)
    const input = screen.getByRole('combobox', { name: 'Pod for log stream' })
    fireEvent.focus(input)
    fireEvent.change(input, { target: { value: 'ingress' } })
    fireEvent.click(input)
    const list = screen.getByRole('listbox', { name: 'Pod for log stream' })
    expect(within(list).getByText('kube-system/ingress-controller')).toBeTruthy()
    expect(within(list).queryByText('default/api-7d9f')).toBeNull()
  })

  it('exposes the highlighted option via aria-activedescendant', () => {
    render(<LogsTab clusterId="c1" pods={pods} selectedPod={undefined} onSelectPod={onSelectPod} />)
    const input = screen.getByRole('combobox', { name: 'Pod for log stream' }) as HTMLInputElement
    fireEvent.focus(input)
    fireEvent.keyDown(input, { key: 'ArrowDown' })
    const list = screen.getByRole('listbox', { name: 'Pod for log stream' })
    const activeOption = within(list).getByRole('option', { name: 'kube-system/ingress-controller' })
    expect(input.getAttribute('aria-activedescendant')).toBe(activeOption.id)
  })
})

describe('LogsTab stream options and export actions', () => {
  const onSelectPod = vi.fn()
  const clear = vi.fn()
  const writeText = vi.fn().mockResolvedValue(undefined)

  beforeEach(() => {
    vi.mocked(usePodLogs).mockReset()
    vi.mocked(usePodLogs).mockReturnValue({
      lines: ['2026-07-19T12:00:00Z INFO starting server', '2026-07-19T12:00:01Z ERROR crash detected'],
      status: 'streaming',
      error: null,
      clear,
      retry: vi.fn(),
    })
    onSelectPod.mockReset()
    clear.mockReset()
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

  it('passes previous, tailLines, and sinceSeconds to usePodLogs when changed', () => {
    render(<LogsTab clusterId="c1" pods={pods} selectedPod={pods[0]} onSelectPod={onSelectPod} />)

    expect(usePodLogs).toHaveBeenLastCalledWith({
      clusterId: 'c1',
      namespace: 'default',
      pod: 'api-7d9f',
      follow: true,
      previous: false,
      tailLines: 200,
      sinceSeconds: undefined,
    })

    fireEvent.click(screen.getByRole('button', { name: 'Previous container' }))
    expect(clear).toHaveBeenCalledTimes(1)
    expect(usePodLogs).toHaveBeenLastCalledWith({
      clusterId: 'c1',
      namespace: 'default',
      pod: 'api-7d9f',
      follow: false,
      previous: true,
      tailLines: 200,
      sinceSeconds: undefined,
    })

    fireEvent.change(screen.getByLabelText('Tail lines'), { target: { value: '500' } })
    expect(usePodLogs).toHaveBeenLastCalledWith({
      clusterId: 'c1',
      namespace: 'default',
      pod: 'api-7d9f',
      follow: false,
      previous: true,
      tailLines: 500,
      sinceSeconds: undefined,
    })

    fireEvent.change(screen.getByLabelText('Since'), { target: { value: '900' } })
    expect(usePodLogs).toHaveBeenLastCalledWith({
      clusterId: 'c1',
      namespace: 'default',
      pod: 'api-7d9f',
      follow: false,
      previous: true,
      tailLines: 500,
      sinceSeconds: 900,
    })
  })

  it('copies visible log lines to the clipboard and downloads a .log file', async () => {
    const createObjectURL = vi.fn().mockReturnValue('blob:logs')
    const revokeObjectURL = vi.fn()
    vi.stubGlobal('URL', { ...URL, createObjectURL, revokeObjectURL })
    const clickSpy = vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(() => {})

    render(<LogsTab clusterId="c1" pods={pods} selectedPod={pods[0]} onSelectPod={onSelectPod} />)

    fireEvent.click(screen.getByRole('button', { name: 'Copy logs' }))
    await waitFor(() => expect(writeText).toHaveBeenCalledTimes(1))
    expect(writeText).toHaveBeenCalledWith(
      '2026-07-19T12:00:00Z INFO starting server\n2026-07-19T12:00:01Z ERROR crash detected',
    )
    expect(await screen.findByRole('button', { name: 'Copied' })).toBeTruthy()

    fireEvent.click(screen.getByRole('button', { name: 'Download logs' }))
    expect(createObjectURL).toHaveBeenCalledTimes(1)
    expect(clickSpy).toHaveBeenCalledTimes(1)
    expect(revokeObjectURL).not.toHaveBeenCalled()
    await waitFor(() => expect(revokeObjectURL).toHaveBeenCalledWith('blob:logs'), { timeout: 2000 })
  })

  it('surfaces brief copy failure feedback when clipboard write rejects', async () => {
    writeText.mockRejectedValueOnce(new Error('clipboard denied'))
    render(<LogsTab clusterId="c1" pods={pods} selectedPod={pods[0]} onSelectPod={onSelectPod} />)

    fireEvent.click(screen.getByRole('button', { name: 'Copy logs' }))
    expect(await screen.findByRole('button', { name: 'Copy failed' })).toBeTruthy()
  })
})
