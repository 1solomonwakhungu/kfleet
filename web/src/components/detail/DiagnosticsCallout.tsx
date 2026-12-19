import { Button, Heading, Label, Text } from '@primer/react'
import { AlertIcon, BellIcon, FileIcon, StackIcon } from '@primer/octicons-react'

import type { DiagnosticFinding, DiagnosticSeverity } from '../../lib/diagnostics'
import type { PodInfo } from '../../types/resources'
import styles from './DiagnosticsCallout.module.css'

interface DiagnosticsCalloutProps {
  findings: DiagnosticFinding[]
  pods: PodInfo[]
  onSelectTab: (tab: 'pods' | 'events' | 'logs') => void
  onOpenPodLogs: (pod: PodInfo) => void
}

const SEVERITY_VARIANT: Record<DiagnosticSeverity, 'danger' | 'attention' | 'accent'> = {
  critical: 'danger',
  warning: 'attention',
  info: 'accent',
}

export function DiagnosticsCallout({
  findings,
  pods,
  onSelectTab,
  onOpenPodLogs,
}: DiagnosticsCalloutProps) {
  if (findings.length === 0) return null

  const hasCritical = findings.some((finding) => finding.severity === 'critical')

  return (
    <section
      className={`${styles.card} ${hasCritical ? styles.cardDanger : styles.cardAttention}`}
      aria-labelledby="plain-english-diagnostics-heading"
    >
      <div className={`${styles.header} ${hasCritical ? styles.headerDanger : styles.headerAttention}`}>
        <div className={styles.headerMain}>
          <Heading as="h2" variant="small" id="plain-english-diagnostics-heading" className={styles.title}>
            <AlertIcon size={16} className={hasCritical ? styles.iconDanger : styles.iconAttention} />
            Plain-English diagnostics
          </Heading>
          <Label variant={hasCritical ? 'danger' : 'attention'}>
            {findings.length} {findings.length === 1 ? 'finding' : 'findings'}
          </Label>
        </div>
        <Text className={styles.caption}>
          Kubernetes signals explained without kubectl
        </Text>
      </div>

      <ul className={styles.list}>
        {findings.slice(0, 5).map((finding) => {
          const matchedPod =
            finding.pod && finding.namespace
              ? pods.find((pod) => pod.namespace === finding.namespace && pod.name === finding.pod)
              : undefined

          return (
            <li key={finding.id} className={styles.item}>
              <div className={styles.itemBody}>
                <div className={styles.itemHead}>
                  <Label variant={SEVERITY_VARIANT[finding.severity]}>{finding.code}</Label>
                  <Text weight="semibold">{finding.title}</Text>
                </div>
                <p className={styles.summary}>{finding.summary}</p>
                <p className={styles.nextStep}>
                  <strong>Next step:</strong> {finding.nextStep}
                </p>
              </div>

              <div className={styles.action}>
                {matchedPod && finding.tab === 'logs' ? (
                  <Button size="small" leadingVisual={FileIcon} onClick={() => onOpenPodLogs(matchedPod)}>
                    Inspect logs
                  </Button>
                ) : finding.tab === 'events' ? (
                  <Button size="small" leadingVisual={BellIcon} onClick={() => onSelectTab('events')}>
                    View events
                  </Button>
                ) : finding.tab === 'pods' ? (
                  <Button size="small" leadingVisual={StackIcon} onClick={() => onSelectTab('pods')}>
                    View pods
                  </Button>
                ) : null}
              </div>
            </li>
          )
        })}
      </ul>
    </section>
  )
}
