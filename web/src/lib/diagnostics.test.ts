import { describe, expect, it } from 'vitest'

import { diagnoseCluster, explainK8sSignal, summarizeClusterHealth } from './diagnostics'
import type { Cluster, ClusterNode } from '@/types/cluster'
import type { EventInfo, PodInfo } from '@/types/resources'

const baseCluster: Cluster = {
  id: 'prod-eu-1',
  name: 'Prod EU 1',
  health: 'healthy',
  nodeCount: 3,
  podCount: 24,
  k8sVersion: '1.31.2',
  agentVersion: '0.3.0',
  lastHeartbeat: '2026-07-19T12:00:00Z',
  registeredAt: '2026-07-01T10:00:00Z',
  labels: { env: 'prod' },
}

describe('explainK8sSignal', () => {
  it.each([
    ['CrashLoopBackOff', 'CrashLoopBackOff', 'critical'],
    ['OOMKilled', 'OOMKilled', 'critical'],
    ['ImagePullBackOff', 'ImagePullBackOff', 'critical'],
    ['ErrImagePull', 'ErrImagePull', 'critical'],
    ['FailedScheduling', 'Pending', 'warning'],
    ['Pending', 'Pending', 'warning'],
    ['NodeNotReady', 'NotReady', 'critical'],
    ['Unhealthy readiness probe failed', 'Unhealthy', 'warning'],
    ['Failed', 'Failed', 'critical'],
  ])('explains %s in plain English', (signal, expectedCode, expectedSeverity) => {
    const result = explainK8sSignal(signal)
    expect(result).not.toBeNull()
    expect(result?.code).toBe(expectedCode)
    expect(result?.severity).toBe(expectedSeverity)
    expect(result?.summary.length).toBeGreaterThan(20)
    expect(result?.nextStep.length).toBeGreaterThan(15)
  })

  it('returns null for unrecognized or empty signals', () => {
    expect(explainK8sSignal('')).toBeNull()
    expect(explainK8sSignal('Scheduled successfully')).toBeNull()
  })
})

describe('summarizeClusterHealth', () => {
  it('produces plain-English summaries for every cluster health state', () => {
    expect(summarizeClusterHealth({ ...baseCluster, health: 'unreachable' })).toMatch(/heartbeat lost.*cannot read the cluster/i)
    expect(summarizeClusterHealth({ ...baseCluster, health: 'degraded' })).toMatch(/need attention/i)
    expect(summarizeClusterHealth({ ...baseCluster, health: 'unknown' })).toMatch(/waiting for/i)
    expect(summarizeClusterHealth({ ...baseCluster, health: 'healthy' })).toMatch(/reporting normally/i)
  })
})

describe('diagnoseCluster', () => {
  it('returns an empty list when the cluster, nodes, pods, and events are healthy', () => {
    const nodes: ClusterNode[] = [
      {
        name: 'node-1',
        status: 'Ready',
        roles: ['worker'],
        version: 'v1.31.2',
        cpuCapacity: '4',
        memoryCapacity: '16Gi',
        ready: true,
      },
    ]
    const pods: PodInfo[] = [
      {
        name: 'web-1',
        namespace: 'app',
        phase: 'Running',
        nodeName: 'node-1',
        restartCount: 0,
        ready: true,
        startTime: '2026-07-19T10:00:00Z',
      },
    ]
    const events: EventInfo[] = [
      {
        clusterId: 'prod-eu-1',
        namespace: 'app',
        reason: 'Pulled',
        message: 'Successfully pulled image',
        type: 'Normal',
        count: 1,
        lastTimestamp: '2026-07-19T11:55:00Z',
      },
    ]

    expect(diagnoseCluster({ cluster: baseCluster, nodes, pods, events })).toEqual([])
  })

  it('diagnoses unreachable clusters, NotReady nodes, warning events, and unhealthy pods sorted by severity', () => {
    const nodes: ClusterNode[] = [
      {
        name: 'node-bad-1',
        status: 'NotReady',
        roles: ['worker'],
        version: 'v1.31.2',
        cpuCapacity: '4',
        memoryCapacity: '16Gi',
        ready: false,
      },
    ]
    const pods: PodInfo[] = [
      {
        name: 'checkout-api',
        namespace: 'payments',
        phase: 'Running',
        nodeName: 'node-bad-1',
        restartCount: 7,
        ready: false,
        startTime: '2026-07-19T09:00:00Z',
      },
      {
        name: 'batch-job',
        namespace: 'payments',
        phase: 'Pending',
        nodeName: '',
        restartCount: 0,
        ready: false,
        startTime: '2026-07-19T11:50:00Z',
      },
      {
        name: 'report-gen',
        namespace: 'analytics',
        phase: 'Failed',
        nodeName: 'node-bad-1',
        restartCount: 1,
        ready: false,
        startTime: '2026-07-19T11:00:00Z',
      },
      {
        name: 'search-api',
        namespace: 'store',
        phase: 'Running',
        nodeName: 'node-1',
        restartCount: 0,
        ready: false,
        startTime: '2026-07-19T11:45:00Z',
      },
    ]
    const events: EventInfo[] = [
      {
        clusterId: 'prod-eu-1',
        namespace: 'payments',
        reason: 'OOMKilled',
        message: 'Container checkout-api was OOMKilled',
        type: 'Warning',
        count: 4,
        lastTimestamp: '2026-07-19T11:59:00Z',
      },
      {
        clusterId: 'prod-eu-1',
        namespace: 'payments',
        reason: 'ImagePullBackOff',
        message: 'Back-off pulling image private/img:missing',
        type: 'Warning',
        count: 2,
        lastTimestamp: '2026-07-19T11:58:00Z',
      },
    ]

    const findings = diagnoseCluster({
      cluster: { ...baseCluster, health: 'unreachable' },
      nodes,
      pods,
      events,
    })

    const codes = findings.map((finding) => finding.code)
    expect(codes).toContain('Unreachable')
    expect(codes).toContain('NotReady')
    expect(codes).toContain('OOMKilled')
    expect(codes).toContain('ImagePullBackOff')
    expect(codes).toContain('Failed')
    expect(codes).toContain('Pending')
    expect(codes).toContain('Unready')

    // All critical findings come before warning findings.
    const firstWarning = findings.findIndex((finding) => finding.severity === 'warning')
    const lastCritical = findings.map((finding) => finding.severity).lastIndexOf('critical')
    expect(firstWarning).toBeGreaterThan(lastCritical)
  })
})
