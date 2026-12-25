import { useCallback, useEffect, useRef, useState } from 'react'
import { Link as RouterLink } from 'react-router-dom'
import { Button, Heading, Label, Link, Text } from '@primer/react'
import {
  CheckIcon,
  CopyIcon,
  LinkExternalIcon,
  ShieldCheckIcon,
  SyncIcon,
  TerminalIcon,
} from '@primer/octicons-react'

import { useAuth } from '../../auth/AuthContext'
import layout from '../../styles/layout.module.css'
import styles from './EmptyFleetOnboarding.module.css'

interface EmptyFleetOnboardingProps {
  onRefresh: () => void
}

type SnippetMode = 'quickstart' | 'helm'

const TRUST_PILLARS = [
  '3-Rule Read-Only RBAC',
  'Zero Central Kubeconfigs',
  'Zero Secrets Access',
  'Unlimited Read-Only Viewers',
] as const

const SNIPPETS: Record<SnippetMode, { label: string; command: string; caption: string }> = {
  quickstart: {
    label: 'Quickstart CLI',
    command: 'kfleet quickstart',
    caption: 'Creates three local kind clusters with a hub and agents of their own, to try kfleet out. To connect an existing cluster to this hub, use Helm.',
  },
  helm: {
    label: 'Helm install',
    command: [
      'helm install kfleet-agent oci://ghcr.io/1solomonwakhungu/charts/kfleet-agent \\',
      '  --namespace kfleet-system --create-namespace \\',
      '  --set hub.url=<your-hub-url> \\',
      '  --set hub.token=<registration-token> \\',
      '  --set cluster.name=prod-us-east',
    ].join('\n'),
    caption: 'Installs the outbound-only agent using a minimal 3-rule read-only ClusterRole (no Secrets access).',
  },
}

const LIVE_DEMO_URL = 'https://kfleet.sullylab.de'

export function EmptyFleetOnboarding({ onRefresh }: EmptyFleetOnboardingProps) {
  const { user } = useAuth()
  const canManageAgents = user?.role === 'admin' || user?.role === 'operator'
  const [mode, setMode] = useState<SnippetMode>('quickstart')
  const [copied, setCopied] = useState(false)
  const [copyFailed, setCopyFailed] = useState(false)
  const timerRef = useRef<number | null>(null)

  useEffect(() => {
    return () => {
      if (timerRef.current !== null) window.clearTimeout(timerRef.current)
    }
  }, [])

  const activeSnippet = SNIPPETS[mode]

  const copyCommand = useCallback(async () => {
    try {
      await navigator.clipboard.writeText(activeSnippet.command)
      setCopied(true)
      setCopyFailed(false)
      if (timerRef.current !== null) window.clearTimeout(timerRef.current)
      timerRef.current = window.setTimeout(() => setCopied(false), 2500)
    } catch {
      setCopied(false)
      setCopyFailed(true)
    }
  }, [activeSnippet.command])

  return (
    <section className={styles.panel} aria-labelledby="empty-fleet-onboarding-heading">
      <div className={styles.hero}>
        <div className={styles.eyebrow}>
          <Label variant="success">
            <ShieldCheckIcon size={12} /> Read-only by design
          </Label>
          <Label variant="accent">No clusters connected yet</Label>
        </div>
        <Heading as="h3" variant="medium" id="empty-fleet-onboarding-heading">
          Connect your first Kubernetes cluster in 60 seconds
        </Heading>
        <Text className={styles.subtitle}>
          Install the lightweight outbound kfleet agent to get instant multi-cluster triage, plain-English pod
          diagnostics, live log streaming, and shareable incident snapshots—without handing over kubeconfigs or write
          access.
        </Text>
      </div>

      <ul className={styles.trustStrip} aria-label="Read-only security guarantees">
        {TRUST_PILLARS.map((pillar, index) => (
          <li key={pillar} className={styles.trustItem}>
            <ShieldCheckIcon size={14} className={styles.trustIcon} />
            <span>{pillar}</span>
            {index < TRUST_PILLARS.length - 1 && (
              <span className={styles.trustSeparator} aria-hidden="true">
                ·
              </span>
            )}
          </li>
        ))}
      </ul>

      <div className={styles.body}>
        <div className={styles.snippetSection}>
          <div className={styles.snippetHeader}>
            <Text weight="semibold">
              <TerminalIcon size={16} /> Connect an agent
            </Text>
            <div className={styles.modeToggle} role="group" aria-label="Install method">
              <Button
                size="small"
                variant={mode === 'quickstart' ? 'primary' : 'default'}
                aria-pressed={mode === 'quickstart'}
                onClick={() => {
                  setMode('quickstart')
                  setCopied(false)
                }}
              >
                {SNIPPETS.quickstart.label}
              </Button>
              <Button
                size="small"
                variant={mode === 'helm' ? 'primary' : 'default'}
                aria-pressed={mode === 'helm'}
                onClick={() => {
                  setMode('helm')
                  setCopied(false)
                }}
              >
                {SNIPPETS.helm.label}
              </Button>
            </div>
          </div>

          <pre className={styles.codeBlock}>
            <code>{activeSnippet.command}</code>
          </pre>

          <Text size="small" className={layout.muted}>
            {activeSnippet.caption}
          </Text>

          <div className={styles.codeActions}>
            <Button variant="primary" leadingVisual={copied ? CheckIcon : CopyIcon} onClick={() => void copyCommand()}>
              {copied ? 'Copied command' : copyFailed ? 'Copy failed' : 'Copy command'}
            </Button>
            <Button leadingVisual={SyncIcon} onClick={onRefresh}>
              Check again
            </Button>
          </div>
        </div>

        <aside className={styles.aside} aria-label="Explore or manage agents">
          <Text weight="semibold">Want to see a live fleet right now?</Text>
          <Text size="small" className={layout.muted}>
            Inspect a real multi-cluster workspace with synthetic clusters, alerts, policies, and live log streams in
            the hosted read-only sandbox—no account required.
          </Text>
          <div className={styles.asideActions}>
            <Link
              href={LIVE_DEMO_URL}
              target="_blank"
              rel="noopener noreferrer"
              className={styles.externalLink}
            >
              Open hosted live demo (kfleet.sullylab.de)
              <LinkExternalIcon size={14} />
            </Link>
            {canManageAgents && (
              <Button as={RouterLink} to="/agents">
                Manage agents &amp; registration tokens
              </Button>
            )}
          </div>
        </aside>
      </div>
    </section>
  )
}
