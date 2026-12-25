import { useCallback, useEffect, useId, useMemo, useRef, useState } from 'react'
import { Button, FormControl, Select, Spinner, TextInput } from '@primer/react'
import {
  AlertIcon,
  BroadcastIcon,
  CheckIcon,
  CopyIcon,
  DownloadIcon,
  HistoryIcon,
  MoveToBottomIcon,
  SearchIcon,
  SyncIcon,
  TerminalIcon,
  TrashIcon,
  XIcon,
} from '@primer/octicons-react'

import { usePodLogs, type PodLogStatus } from '../../hooks/usePodLogs'
import { SearchableSelect, type SearchableSelectOption } from './SearchableSelect'
import type { PodInfo } from '../../types/resources'
import { ResourceState } from './ResourceTabState'
import resource from './resource.module.css'
import styles from './LogsTab.module.css'

const STREAM_LABELS: Record<PodLogStatus, string> = {
  idle: 'Idle',
  connecting: 'Connecting',
  streaming: 'Streaming',
  reconnecting: 'Reconnecting',
  ended: 'Stream ended',
  unavailable: 'Unavailable',
}

const STATUS_TONES: Record<PodLogStatus, string> = {
  idle: styles.toneMuted,
  connecting: styles.toneAccent,
  streaming: styles.toneSuccess,
  reconnecting: styles.toneAttention,
  ended: styles.toneMuted,
  unavailable: styles.toneDanger,
}

const TAIL_LINE_OPTIONS = [100, 200, 500, 1000] as const

const SINCE_OPTIONS = [
  { label: 'All', seconds: 0 },
  { label: '5m', seconds: 300 },
  { label: '15m', seconds: 900 },
  { label: '1h', seconds: 3600 },
  { label: '6h', seconds: 21600 },
] as const

interface LogsTabProps {
  clusterId: string
  pods: PodInfo[]
  selectedPod?: PodInfo
  /** "namespace/name" of a linked pod that the cluster no longer reports. */
  missingPod?: string
  onSelectPod: (pod: PodInfo | undefined) => void
}

export function LogsTab({ clusterId, pods, selectedPod, missingPod, onSelectPod }: LogsTabProps) {
  const [autoScroll, setAutoScroll] = useState(true)
  const [wrapLines, setWrapLines] = useState(true)
  const [previous, setPrevious] = useState(false)
  const [tailLines, setTailLines] = useState<number>(200)
  const [sinceSeconds, setSinceSeconds] = useState<number>(0)
  const [filter, setFilter] = useState('')
  const [copyState, setCopyState] = useState<'idle' | 'copied' | 'failed'>('idle')
  const [namespace, setNamespace] = useState(() => selectedPod?.namespace ?? '')
  const viewerRef = useRef<HTMLDivElement>(null)
  const copyTimerRef = useRef<number | null>(null)
  const podSelectId = useId()
  const namespaceSelectId = useId()
  const tailSelectId = useId()
  const sinceSelectId = useId()

  const { lines, status: streamStatus, error, clear, retry } = usePodLogs({
    clusterId,
    namespace: selectedPod?.namespace ?? '',
    pod: selectedPod?.name ?? '',
    follow: !previous,
    previous,
    tailLines,
    sinceSeconds: sinceSeconds > 0 ? sinceSeconds : undefined,
  })

  useEffect(() => {
    return () => {
      if (copyTimerRef.current !== null) window.clearTimeout(copyTimerRef.current)
    }
  }, [])

  useEffect(() => {
    if (!autoScroll) return
    const viewport = viewerRef.current
    if (viewport) viewport.scrollTop = viewport.scrollHeight
  }, [lines, autoScroll])

  // Adopt the selected pod's namespace when no namespace filter is chosen yet,
  // so deep links land with the namespace and pod dropdowns in sync.
  useEffect(() => {
    if (selectedPod && !namespace) setNamespace(selectedPod.namespace)
  }, [selectedPod, namespace])

  const namespaceOptions = useMemo<SearchableSelectOption[]>(() => {
    const names = Array.from(new Set(pods.map((pod) => pod.namespace).filter(Boolean))).sort((a, b) =>
      a.localeCompare(b),
    )
    return [{ value: '', label: 'All namespaces' }, ...names.map((name) => ({ value: name, label: name }))]
  }, [pods])

  const podOptions = useMemo<SearchableSelectOption[]>(
    () =>
      pods
        .filter((pod) => !namespace || pod.namespace === namespace)
        .sort((a, b) => a.name.localeCompare(b.name))
        .map((pod) => ({ value: `${pod.namespace}/${pod.name}`, label: `${pod.namespace}/${pod.name}` })),
    [pods, namespace],
  )

  const podKey = selectedPod ? `${selectedPod.namespace}/${selectedPod.name}` : ''

  const handleNamespaceChange = (next: string) => {
    setNamespace(next)
    if (selectedPod && selectedPod.namespace !== next) {
      clear()
      setFilter('')
      setAutoScroll(true)
      onSelectPod(undefined)
    }
  }

  const handlePodChange = (key: string) => {
    const pod = pods.find((candidate) => `${candidate.namespace}/${candidate.name}` === key) ?? undefined
    clear()
    setFilter('')
    setAutoScroll(true)
    if (pod && !namespace) setNamespace(pod.namespace)
    onSelectPod(pod)
  }

  const handleTogglePrevious = () => {
    clear()
    setPrevious((current) => !current)
  }

  const handleTailLinesChange = (nextValue: string) => {
    const parsed = Number(nextValue)
    if (!Number.isFinite(parsed) || parsed <= 0) return
    clear()
    setTailLines(parsed)
  }

  const handleSinceChange = (nextValue: string) => {
    const parsed = Number(nextValue)
    if (!Number.isFinite(parsed) || parsed < 0) return
    clear()
    setSinceSeconds(parsed)
  }

  const query = filter.trim().toLowerCase()
  const visibleLines = useMemo(
    () =>
      lines
        .map((line, index) => ({ line, number: index + 1 }))
        .filter(({ line }) => !query || line.toLowerCase().includes(query)),
    [lines, query],
  )

  const handleCopyLogs = useCallback(async () => {
    if (visibleLines.length === 0) return
    const text = visibleLines.map(({ line }) => line).join('\n')
    try {
      await navigator.clipboard.writeText(text)
      setCopyState('copied')
    } catch {
      setCopyState('failed')
    }
    if (copyTimerRef.current !== null) window.clearTimeout(copyTimerRef.current)
    copyTimerRef.current = window.setTimeout(() => setCopyState('idle'), 2500)
  }, [visibleLines])

  const handleDownloadLogs = useCallback(() => {
    if (visibleLines.length === 0 || !selectedPod) return
    const text = visibleLines.map(({ line }) => line).join('\n') + '\n'
    const blob = new Blob([text], { type: 'text/plain;charset=utf-8' })
    const objectUrl = URL.createObjectURL(blob)
    const suffix = previous ? '-previous' : ''
    const safeName = `${selectedPod.namespace}-${selectedPod.name}${suffix}`.replace(/[^a-zA-Z0-9._-]+/g, '-')
    const link = document.createElement('a')
    link.href = objectUrl
    link.download = `${safeName}.log`
    document.body.appendChild(link)
    link.click()
    link.remove()
    window.setTimeout(() => URL.revokeObjectURL(objectUrl), 1000)
  }, [visibleLines, selectedPod, previous])

  if (pods.length === 0 && !selectedPod) {
    return (
      <ResourceState
        kind="empty"
        title="No pods available"
        description="Logs become available after the cluster reports at least one pod."
      />
    )
  }

  const unavailable = streamStatus === 'unavailable'

  return (
    <section className={resource.panel} aria-label="Pod log viewer">
      <div className={styles.controls}>
        <FormControl id={namespaceSelectId}>
          <FormControl.Label>Namespace</FormControl.Label>
          <SearchableSelect
            id={namespaceSelectId}
            ariaLabel="Namespace for log stream"
            value={namespace}
            options={namespaceOptions}
            onChange={handleNamespaceChange}
            placeholder="All namespaces"
            emptyMessage="No matching namespace"
          />
        </FormControl>

        <FormControl id={podSelectId}>
          <FormControl.Label>Pod</FormControl.Label>
          <SearchableSelect
            id={podSelectId}
            ariaLabel="Pod for log stream"
            value={podKey}
            options={podOptions}
            onChange={handlePodChange}
            placeholder="Select a pod"
            emptyMessage={namespace ? `No pods in ${namespace}` : 'No pods available'}
          />
        </FormControl>

        <FormControl disabled={!selectedPod || lines.length === 0}>
          <FormControl.Label>Find in logs</FormControl.Label>
          <TextInput
            type="search"
            block
            value={filter}
            placeholder="Filter log output…"
            leadingVisual={SearchIcon}
            aria-keyshortcuts="Escape"
            onChange={(event) => setFilter(event.target.value)}
            onKeyDown={(event) => {
              if (event.key === 'Escape' && filter) {
                event.preventDefault()
                setFilter('')
              }
            }}
            trailingAction={
              filter ? (
                <TextInput.Action icon={XIcon} aria-label="Clear log filter" onClick={() => setFilter('')} />
              ) : undefined
            }
          />
        </FormControl>
      </div>

      <div className={styles.toolbar}>
        <div className={styles.streamOptions} aria-label="Log stream parameters">
          <Button
            variant={previous ? 'primary' : 'default'}
            aria-pressed={previous}
            leadingVisual={HistoryIcon}
            disabled={!selectedPod}
            onClick={handleTogglePrevious}
          >
            Previous container
          </Button>

          <FormControl id={tailSelectId} disabled={!selectedPod}>
            <FormControl.Label>Tail lines</FormControl.Label>
            <Select
              aria-label="Tail lines"
              value={String(tailLines)}
              onChange={(event) => handleTailLinesChange(event.target.value)}
            >
              {TAIL_LINE_OPTIONS.map((count) => (
                <Select.Option key={count} value={String(count)}>
                  {count} lines
                </Select.Option>
              ))}
            </Select>
          </FormControl>

          <FormControl id={sinceSelectId} disabled={!selectedPod}>
            <FormControl.Label>Since</FormControl.Label>
            <Select
              aria-label="Since"
              value={String(sinceSeconds)}
              onChange={(event) => handleSinceChange(event.target.value)}
            >
              {SINCE_OPTIONS.map((option) => (
                <Select.Option key={option.seconds} value={String(option.seconds)}>
                  {option.label}
                </Select.Option>
              ))}
            </Select>
          </FormControl>
        </div>

        <div className={styles.actions} aria-label="Log viewer controls">
          <Button aria-pressed={wrapLines} onClick={() => setWrapLines((current) => !current)}>
            Wrap
          </Button>
          <Button
            aria-pressed={autoScroll}
            leadingVisual={MoveToBottomIcon}
            onClick={() => setAutoScroll((current) => !current)}
          >
            Follow
          </Button>
          <Button
            leadingVisual={copyState === 'copied' ? CheckIcon : copyState === 'failed' ? AlertIcon : CopyIcon}
            disabled={visibleLines.length === 0}
            onClick={() => void handleCopyLogs()}
          >
            {copyState === 'copied' ? 'Copied' : copyState === 'failed' ? 'Copy failed' : 'Copy logs'}
          </Button>
          <Button
            leadingVisual={DownloadIcon}
            disabled={visibleLines.length === 0 || !selectedPod}
            onClick={handleDownloadLogs}
          >
            Download logs
          </Button>
          <Button leadingVisual={TrashIcon} disabled={lines.length === 0} onClick={clear}>
            Clear
          </Button>
        </div>
      </div>

      <div className={styles.statusBar}>
        <div className={`${styles.status} ${STATUS_TONES[streamStatus]}`} role="status" aria-live="polite">
          {streamStatus === 'connecting' ? (
            <Spinner size="small" />
          ) : unavailable ? (
            <AlertIcon size={12} />
          ) : streamStatus === 'streaming' ? (
            <BroadcastIcon size={12} />
          ) : (
            <TerminalIcon size={12} />
          )}
          <span>{STREAM_LABELS[streamStatus]}</span>
          {previous && <span className={resource.muted}>· previous container</span>}
          {error && <span className={resource.muted}>— {error}</span>}
          {unavailable && (
            <Button size="small" leadingVisual={SyncIcon} onClick={retry}>
              Retry
            </Button>
          )}
        </div>
        <div className={styles.counts}>
          {query && <span>{visibleLines.length} matches</span>}
          <span>{lines.length} lines</span>
        </div>
      </div>

      <div className={styles.viewer} ref={viewerRef}>
        <div
          role="log"
          aria-label={selectedPod ? `Logs for ${selectedPod.namespace}/${selectedPod.name}` : 'Pod logs'}
          aria-live="off"
          className={`${styles.log} ${wrapLines ? '' : styles.logNoWrap}`}
        >
          {!selectedPod ? (
            <LogPlaceholder
              icon={<TerminalIcon size={24} />}
              title={missingPod ? 'Pod not found' : 'Select a pod'}
              description={
                missingPod
                  ? `${missingPod} is not in the latest snapshot of this cluster. Choose another pod above.`
                  : 'Choose a pod above to open its live log stream.'
              }
            />
          ) : lines.length === 0 ? (
            <LogPlaceholder
              icon={unavailable || error ? <AlertIcon size={24} /> : <TerminalIcon size={24} />}
              title={
                unavailable
                  ? 'Log streaming is unavailable'
                  : error
                    ? 'Waiting for the log stream'
                    : streamStatus === 'ended'
                      ? 'No log output'
                      : 'No log output yet'
              }
              description={
                error ||
                (streamStatus === 'ended'
                  ? previous
                    ? 'No previous container output was returned for this pod.'
                    : 'The pod produced no output for this stream.'
                  : 'The stream is connected; new output will appear here as the pod writes it.')
              }
              action={
                unavailable ? (
                  <Button leadingVisual={SyncIcon} onClick={retry}>
                    Try again
                  </Button>
                ) : undefined
              }
            />
          ) : visibleLines.length === 0 ? (
            <LogPlaceholder
              icon={<SearchIcon size={24} />}
              title="No matching log lines"
              description={`No output contains “${filter.trim()}”.`}
            />
          ) : (
            visibleLines.map(({ line, number }) => (
              <div key={number} className={styles.line}>
                <span className={styles.lineNumber} aria-hidden="true">
                  {number}
                </span>
                <code className={styles.lineContent}>{line || ' '}</code>
              </div>
            ))
          )}
        </div>
      </div>
    </section>
  )
}

interface LogPlaceholderProps {
  icon: React.ReactNode
  title: string
  description: string
  action?: React.ReactNode
}

function LogPlaceholder({ icon, title, description, action }: LogPlaceholderProps) {
  return (
    <div className={styles.placeholder}>
      <span className={styles.placeholderIcon}>{icon}</span>
      <p className={styles.placeholderTitle}>{title}</p>
      <p className={styles.placeholderText}>{description}</p>
      {action}
    </div>
  )
}
