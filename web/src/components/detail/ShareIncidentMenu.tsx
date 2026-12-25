import { useCallback, useEffect, useRef, useState } from 'react'
import { ActionList, ActionMenu, Text } from '@primer/react'
import {
  AlertIcon,
  CheckIcon,
  CopyIcon,
  DownloadIcon,
  LinkIcon,
  ShareIcon,
  TerminalIcon,
} from '@primer/octicons-react'

import type { DiagnosticFinding } from '../../lib/diagnostics'
import {
  buildMarkdownIncidentBrief,
  buildMcpDiagnosticPrompt,
  buildSelfContainedHtmlSnapshot,
} from '../../lib/incidentBrief'
import type { Cluster, ClusterNode } from '../../types/cluster'
import type { EventInfo, PodInfo } from '../../types/resources'
import styles from './ShareIncidentMenu.module.css'

interface ShareIncidentMenuProps {
  cluster: Cluster
  nodes: ClusterNode[]
  pods: PodInfo[]
  events: EventInfo[]
  findings: DiagnosticFinding[]
  namespace?: string
  selectedPod?: PodInfo
}

function slugifyFilename(value: string): string {
  const slug = value
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, '-')
    .replace(/^-+|-+$/g, '')
  return slug || 'cluster'
}

export function ShareIncidentMenu({
  cluster,
  nodes,
  pods,
  events,
  findings,
  namespace,
  selectedPod,
}: ShareIncidentMenuProps) {
  const [feedback, setFeedback] = useState<string | null>(null)
  const [failed, setFailed] = useState(false)
  const timerRef = useRef<number | null>(null)

  useEffect(() => {
    return () => {
      if (timerRef.current !== null) window.clearTimeout(timerRef.current)
    }
  }, [])

  const announce = useCallback((message: string, isFailure = false) => {
    setFeedback(message)
    setFailed(isFailure)
    if (timerRef.current !== null) window.clearTimeout(timerRef.current)
    timerRef.current = window.setTimeout(() => setFeedback(null), 3000)
  }, [])

  const copyText = useCallback(
    async (text: string, successMessage: string) => {
      try {
        await navigator.clipboard.writeText(text)
        announce(successMessage)
      } catch {
        announce('Copying failed: the browser did not allow it', true)
      }
    },
    [announce],
  )

  const handleCopyBrief = useCallback(() => {
    const markdown = buildMarkdownIncidentBrief({
      cluster,
      nodes,
      pods,
      events,
      findings,
      namespace,
      url: typeof window !== 'undefined' ? window.location.href : undefined,
    })
    void copyText(markdown, 'Copied Markdown brief')
  }, [cluster, nodes, pods, events, findings, namespace, copyText])

  const handleDownloadHtml = useCallback(() => {
    const html = buildSelfContainedHtmlSnapshot({
      cluster,
      nodes,
      pods,
      events,
      findings,
      namespace,
      url: typeof window !== 'undefined' ? window.location.href : undefined,
    })
    const blob = new Blob([html], { type: 'text/html;charset=utf-8' })
    const objectUrl = URL.createObjectURL(blob)
    const link = document.createElement('a')
    link.href = objectUrl
    link.download = `kfleet-${slugifyFilename(cluster.name)}-snapshot.html`
    document.body.appendChild(link)
    link.click()
    link.remove()
    window.setTimeout(() => URL.revokeObjectURL(objectUrl), 1000)
    announce('Downloaded HTML snapshot')
  }, [cluster, nodes, pods, events, findings, namespace, announce])

  const handleCopyDeepLink = useCallback(() => {
    const url = typeof window !== 'undefined' ? window.location.href : ''
    void copyText(url, 'Copied deep link')
  }, [copyText])

  const handleCopyMcpPrompt = useCallback(() => {
    const prompt = buildMcpDiagnosticPrompt({
      cluster,
      namespace: selectedPod?.namespace ?? namespace,
      pod: selectedPod?.name,
      findings,
    })
    void copyText(prompt, 'Copied MCP prompt')
  }, [cluster, namespace, selectedPod, findings, copyText])

  return (
    <div className={styles.container}>
      {feedback && (
        <Text className={`${styles.feedback} ${failed ? styles.failed : ''}`} role="status" aria-live="polite">
          {failed ? <AlertIcon size={12} /> : <CheckIcon size={12} />}
          {feedback}
        </Text>
      )}
      <ActionMenu>
        <ActionMenu.Button leadingVisual={ShareIcon}>Share incident</ActionMenu.Button>
        <ActionMenu.Overlay width="medium">
          <ActionList>
            <ActionList.Item onSelect={handleCopyBrief}>
              <ActionList.LeadingVisual>
                <CopyIcon size={16} />
              </ActionList.LeadingVisual>
              Copy Incident Brief (Markdown)
              <ActionList.Description variant="block">
                Slack-ready summary with plain-English findings
              </ActionList.Description>
            </ActionList.Item>
            <ActionList.Item onSelect={handleDownloadHtml}>
              <ActionList.LeadingVisual>
                <DownloadIcon size={16} />
              </ActionList.LeadingVisual>
              Download Read-Only HTML Snapshot
              <ActionList.Description variant="block">
                Self-contained offline report for any stakeholder
              </ActionList.Description>
            </ActionList.Item>
            <ActionList.Item onSelect={handleCopyDeepLink}>
              <ActionList.LeadingVisual>
                <LinkIcon size={16} />
              </ActionList.LeadingVisual>
              Copy Deep Link
              <ActionList.Description variant="block">
                Keeps the tab, namespace, table search, and selected pod
              </ActionList.Description>
            </ActionList.Item>
            <ActionList.Divider />
            <ActionList.Item onSelect={handleCopyMcpPrompt}>
              <ActionList.LeadingVisual>
                <TerminalIcon size={16} />
              </ActionList.LeadingVisual>
              Copy MCP Prompt for AI
              <ActionList.Description variant="block">
                Ready for Claude, Cursor, or Codex with kfleet MCP
              </ActionList.Description>
            </ActionList.Item>
          </ActionList>
        </ActionMenu.Overlay>
      </ActionMenu>
    </div>
  )
}
