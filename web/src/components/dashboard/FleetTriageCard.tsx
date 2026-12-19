import { useCallback, useEffect, useMemo, useRef, useState } from 'react'
import { Link as RouterLink } from 'react-router-dom'
import { Button, Heading, Label, Link, Text } from '@primer/react'
import { AlertIcon, CheckCircleIcon, CheckIcon, CopyIcon, ShieldIcon } from '@primer/octicons-react'

import { HealthLabel } from '../HealthLabel'
import { summarizeClusterHealth } from '../../lib/diagnostics'
import { buildFleetMarkdownBrief } from '../../lib/incidentBrief'
import type { Alert } from '../../types/alert'
import type { Cluster, ClusterHealth } from '../../types/cluster'
import type { PolicyResult } from '../../types/policy'
import layout from '../../styles/layout.module.css'
import styles from './FleetTriageCard.module.css'

interface FleetTriageCardProps {
  clusters: Cluster[]
  alerts: Alert[]
  failingPolicies: PolicyResult[]
}

const UNHEALTHY_ORDER: Record<ClusterHealth, number> = {
  unreachable: 0,
  degraded: 1,
  unknown: 2,
  healthy: 3,
}

export function FleetTriageCard({ clusters, alerts, failingPolicies }: FleetTriageCardProps) {
  const [copyState, setCopyState] = useState<'idle' | 'copied' | 'failed'>('idle')
  const copyTimerRef = useRef<number | null>(null)

  useEffect(() => {
    return () => {
      if (copyTimerRef.current !== null) window.clearTimeout(copyTimerRef.current)
    }
  }, [])

  const unhealthyClusters = useMemo(
    () =>
      clusters
        .filter((cluster) => cluster.health !== 'healthy')
        .sort((left, right) => UNHEALTHY_ORDER[left.health] - UNHEALTHY_ORDER[right.health] || left.name.localeCompare(right.name)),
    [clusters],
  )

  const firingAlerts = useMemo(() => alerts.filter((alert) => alert.status === 'firing'), [alerts])

  const highPolicies = useMemo(
    () =>
      failingPolicies
        .filter((policy) => policy.status === 'fail' && (policy.severity === 'critical' || policy.severity === 'high'))
        .sort((left, right) => (left.severity === 'critical' ? 0 : 1) - (right.severity === 'critical' ? 0 : 1)),
    [failingPolicies],
  )

  const copyBrief = useCallback(async () => {
    const markdown = buildFleetMarkdownBrief({
      clusters,
      alerts: firingAlerts,
      failingPolicies: highPolicies,
      url: typeof window !== 'undefined' ? window.location.href : undefined,
    })
    try {
      await navigator.clipboard.writeText(markdown)
      setCopyState('copied')
    } catch {
      setCopyState('failed')
    }
    if (copyTimerRef.current !== null) window.clearTimeout(copyTimerRef.current)
    copyTimerRef.current = window.setTimeout(() => setCopyState('idle'), 2500)
  }, [clusters, firingAlerts, highPolicies])

  if (clusters.length === 0) return null

  const totalSignals = unhealthyClusters.length + firingAlerts.length + highPolicies.length
  const hasCritical =
    unhealthyClusters.some((cluster) => cluster.health === 'unreachable') ||
    firingAlerts.some((alert) => alert.severity === 'critical') ||
    highPolicies.some((policy) => policy.severity === 'critical')

  if (totalSignals === 0) {
    return (
      <section className={styles.allClear} aria-label="Fleet triage status">
        <div className={styles.allClearMain}>
          <CheckCircleIcon size={16} className={styles.iconSuccess} />
          <Text weight="semibold">All clear — fleet is healthy</Text>
          <Text size="small" className={layout.muted}>
            {clusters.length} {clusters.length === 1 ? 'cluster' : 'clusters'} reporting · 0 firing alerts · 0 critical/high policy failures
          </Text>
        </div>
        <Button
          size="small"
          leadingVisual={copyState === 'copied' ? CheckIcon : copyState === 'failed' ? AlertIcon : CopyIcon}
          onClick={() => void copyBrief()}
        >
          {copyState === 'copied' ? 'Copied brief' : copyState === 'failed' ? 'Copy failed' : 'Copy Fleet Brief'}
        </Button>
      </section>
    )
  }

  return (
    <section
      className={`${styles.card} ${hasCritical ? styles.cardDanger : styles.cardAttention}`}
      aria-labelledby="fleet-triage-heading"
    >
      <div className={`${styles.header} ${hasCritical ? styles.headerDanger : styles.headerAttention}`}>
        <div className={styles.headerMain}>
          <Heading as="h2" variant="small" id="fleet-triage-heading" className={styles.title}>
            <AlertIcon size={16} className={hasCritical ? styles.iconDanger : styles.iconAttention} />
            Needs attention
          </Heading>
          {unhealthyClusters.length > 0 && (
            <Label variant={unhealthyClusters.some((c) => c.health === 'unreachable') ? 'danger' : 'attention'}>
              {unhealthyClusters.length} {unhealthyClusters.length === 1 ? 'cluster' : 'clusters'}
            </Label>
          )}
          {firingAlerts.length > 0 && (
            <Label variant="danger">
              {firingAlerts.length} firing {firingAlerts.length === 1 ? 'alert' : 'alerts'}
            </Label>
          )}
          {highPolicies.length > 0 && (
            <Label variant="attention">
              {highPolicies.length} critical/high {highPolicies.length === 1 ? 'policy failure' : 'policy failures'}
            </Label>
          )}
        </div>
        <div className={styles.headerActions}>
          <Button
            size="small"
            leadingVisual={copyState === 'copied' ? CheckIcon : copyState === 'failed' ? AlertIcon : CopyIcon}
            onClick={() => void copyBrief()}
          >
            {copyState === 'copied' ? 'Copied brief' : copyState === 'failed' ? 'Copy failed' : 'Copy Fleet Brief'}
          </Button>
        </div>
      </div>

      <ul className={styles.list}>
        {unhealthyClusters.slice(0, 4).map((cluster) => (
          <li key={`cluster-${cluster.id}`} className={styles.row}>
            <div className={styles.rowMain}>
              <div className={styles.rowTitle}>
                <HealthLabel health={cluster.health} />
                <Text weight="semibold">{cluster.name}</Text>
              </div>
              <Text className={styles.rowSummary}>{summarizeClusterHealth(cluster)}</Text>
            </div>
            <div className={styles.rowLinks}>
              <Link as={RouterLink} to={`/clusters/${encodeURIComponent(cluster.id)}?tab=events`}>
                Inspect events
              </Link>
              <Link as={RouterLink} to={`/clusters/${encodeURIComponent(cluster.id)}`}>
                Open cluster
              </Link>
            </div>
          </li>
        ))}

        {firingAlerts.slice(0, 3).map((alert) => (
          <li key={`alert-${alert.id}`} className={styles.row}>
            <div className={styles.rowMain}>
              <div className={styles.rowTitle}>
                <Label variant={alert.severity === 'critical' ? 'danger' : 'attention'}>
                  Alert · {alert.severity}
                </Label>
                <Text weight="semibold">{alert.clusterName || alert.clusterId}</Text>
              </div>
              <Text className={styles.rowSummary}>{alert.summary}</Text>
            </div>
            <div className={styles.rowLinks}>
              <Link as={RouterLink} to={`/clusters/${encodeURIComponent(alert.clusterId)}?tab=events`}>
                Cluster events
              </Link>
              <Link as={RouterLink} to="/alerts">
                View alerts
              </Link>
            </div>
          </li>
        ))}

        {highPolicies.slice(0, 3).map((policy, index) => (
          <li key={`policy-${policy.policyId}-${policy.subject.clusterId ?? index}`} className={styles.row}>
            <div className={styles.rowMain}>
              <div className={styles.rowTitle}>
                <Label variant={policy.severity === 'critical' ? 'danger' : 'attention'}>
                  <ShieldIcon size={12} /> Policy · {policy.severity}
                </Label>
                <Text weight="semibold">{policy.policyName}</Text>
                {policy.subject.clusterName && (
                  <Text size="small" className={layout.muted}>
                    on {policy.subject.clusterName}
                  </Text>
                )}
              </div>
              <Text className={styles.rowSummary}>{policy.message}</Text>
            </div>
            <div className={styles.rowLinks}>
              {policy.subject.clusterId && (
                <Link as={RouterLink} to={`/clusters/${encodeURIComponent(policy.subject.clusterId)}?tab=events`}>
                  Cluster events
                </Link>
              )}
              <Link as={RouterLink} to="/policies">
                View policies
              </Link>
            </div>
          </li>
        ))}
      </ul>

      <div className={styles.footer}>
        <span>Read-only fleet triage · jump straight to the affected cluster or policy view</span>
        <div className={styles.footerLinks}>
          <Link as={RouterLink} to="/alerts">
            All alerts
          </Link>
          <Link as={RouterLink} to="/policies">
            Policy &amp; drift
          </Link>
        </div>
      </div>
    </section>
  )
}
