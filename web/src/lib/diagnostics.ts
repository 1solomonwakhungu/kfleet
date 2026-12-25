import type { Cluster, ClusterNode } from '@/types/cluster'
import type { EventInfo, PodInfo } from '@/types/resources'

export type DiagnosticSeverity = 'critical' | 'warning' | 'info'

export interface DiagnosticFinding {
  id: string
  code: string
  severity: DiagnosticSeverity
  title: string
  summary: string
  nextStep: string
  resource?: string
  namespace?: string
  pod?: string
  tab?: 'pods' | 'events' | 'logs'
}

export interface K8sSignalExplanation {
  code: string
  severity: DiagnosticSeverity
  title: string
  summary: string
  nextStep: string
}

const SEVERITY_RANK: Record<DiagnosticSeverity, number> = {
  critical: 0,
  warning: 1,
  info: 2,
}

const SIGNAL_DEFINITIONS: Array<{ pattern: RegExp; explanation: K8sSignalExplanation }> = [
  {
    pattern: /\bCrashLoopBackOff\b|\bBackOff\b/i,
    explanation: {
      code: 'CrashLoopBackOff',
      severity: 'critical',
      title: 'Container is crashing repeatedly',
      summary:
        'The application starts, exits with an error, and Kubernetes is waiting longer between each restart attempt.',
      nextStep:
        'Open the Logs tab and enable Previous to inspect the crash stack trace or missing config from the last terminated run.',
    },
  },
  {
    pattern: /\bOOMKilled\b|out of memory/i,
    explanation: {
      code: 'OOMKilled',
      severity: 'critical',
      title: 'Container ran out of memory',
      summary:
        'The container exceeded its memory limit, so the Linux kernel terminated the process to protect the node.',
      nextStep:
        'Check memory usage before the crash, look for leaks, or raise the container memory limit in the deployment spec.',
    },
  },
  {
    pattern: /\bImagePullBackOff\b/i,
    explanation: {
      code: 'ImagePullBackOff',
      severity: 'critical',
      title: 'Container image cannot be downloaded',
      summary:
        'Kubernetes tried pulling the container image and failed repeatedly, usually due to a bad tag, missing registry credentials, or registry outage.',
      nextStep:
        'Verify the image name and tag in the deployment and confirm imagePullSecrets are valid for this namespace.',
    },
  },
  {
    pattern: /\bErrImagePull\b|Failed to pull image/i,
    explanation: {
      code: 'ErrImagePull',
      severity: 'critical',
      title: 'Image pull failed',
      summary:
        'The node could not fetch the container image from the registry (invalid image tag, private registry auth error, or network block).',
      nextStep:
        'Check the Events tab for the exact registry error and verify the image tag and pull credentials.',
    },
  },
  {
    pattern: /\bFailedScheduling\b/i,
    explanation: {
      code: 'Pending',
      severity: 'warning',
      title: 'Pod cannot be scheduled onto a node',
      summary:
        'No cluster node currently satisfies this pod’s CPU, memory, affinity, taint, or persistent volume requirements.',
      nextStep:
        'Check node capacity and the Events tab to see whether the cluster needs more capacity or adjusted pod requests.',
    },
  },
  {
    pattern: /\bPending\b/i,
    explanation: {
      code: 'Pending',
      severity: 'warning',
      title: 'Pod is waiting to start',
      summary:
        'Kubernetes accepted the pod, but it is still waiting for a node assignment, image pull, or volume attachment.',
      nextStep:
        'Inspect the Events tab for scheduling or storage warnings if the pod stays pending for more than a minute.',
    },
  },
  {
    pattern: /\bUnhealthy\b|probe failed/i,
    explanation: {
      code: 'Unhealthy',
      severity: 'warning',
      title: 'Health check probe is failing',
      summary:
        'The container is running, but its liveness or readiness check failed—traffic may be routed away or Kubernetes may restart it.',
      nextStep:
        'Inspect pod logs and verify the application health endpoint, startup time, and downstream dependencies.',
    },
  },
  {
    pattern: /\bNotReady\b|NodeNotReady/i,
    explanation: {
      code: 'NotReady',
      severity: 'critical',
      title: 'Cluster node is not ready',
      summary:
        'One or more worker nodes stopped reporting healthy status (possible kubelet crash, network partition, or disk/memory pressure).',
      nextStep:
        'Check cloud/VM health and node conditions; workloads on a NotReady node may be evicted or unreachable.',
    },
  },
  {
    pattern: /\bFailed\b/i,
    explanation: {
      code: 'Failed',
      severity: 'critical',
      title: 'Pod terminated with an error',
      summary:
        'At least one container exited with a non-zero status code and the pod is no longer running.',
      nextStep:
        'Check the Logs tab (including Previous logs) and recent Warning events to see why the process exited.',
    },
  },
]

export function explainK8sSignal(signal: string): K8sSignalExplanation | null {
  const trimmed = signal.trim()
  if (!trimmed) return null
  for (const entry of SIGNAL_DEFINITIONS) {
    if (entry.pattern.test(trimmed)) {
      return entry.explanation
    }
  }
  return null
}

export function summarizeClusterHealth(cluster: Cluster): string {
  switch (cluster.health) {
    case 'unreachable':
      return 'Agent heartbeat lost — cluster may be offline or partitioned, or the kfleet agent is stopped or cannot read the cluster. The agent log says which.'
    case 'degraded':
      return 'Cluster is reachable, but unhealthy nodes, restarting pods, or warning events need attention.'
    case 'unknown':
      return 'Cluster health has not been reported yet — waiting for the agent snapshot.'
    case 'healthy':
      return 'Cluster agent is reporting normally with healthy node and workload status.'
  }
}

export interface DiagnoseClusterInput {
  cluster?: Cluster | null
  nodes?: ClusterNode[]
  pods?: PodInfo[]
  events?: EventInfo[]
}

const HIGH_RESTART_THRESHOLD = 3

function isNodeNotReady(node: ClusterNode): boolean {
  if (typeof node.ready === 'boolean') return !node.ready
  return Boolean(node.status) && node.status.trim().toLowerCase() !== 'ready'
}

export function diagnoseCluster({
  cluster,
  nodes = [],
  pods = [],
  events = [],
}: DiagnoseClusterInput): DiagnosticFinding[] {
  const findings: DiagnosticFinding[] = []
  const seen = new Set<string>()

  const push = (finding: DiagnosticFinding) => {
    if (seen.has(finding.id)) return
    seen.add(finding.id)
    findings.push(finding)
  }

  if (cluster?.health === 'unreachable') {
    push({
      id: 'cluster:unreachable',
      code: 'Unreachable',
      severity: 'critical',
      title: 'Cluster agent is unreachable',
      summary:
        'The hub stopped receiving heartbeats from this cluster’s agent. Running workloads may still be serving traffic, or the cluster network/agent is down.',
      nextStep:
        'Verify the kfleet-agent pod is running in this cluster and has outbound connectivity to the hub.',
      resource: cluster.name,
      tab: 'events',
    })
  } else if (cluster?.health === 'degraded') {
    push({
      id: 'cluster:degraded',
      code: 'Degraded',
      severity: 'warning',
      title: 'Cluster health is degraded',
      summary:
        'The cluster is reporting, but one or more nodes, pods, or critical workloads are in an unhealthy state.',
      nextStep:
        'Review the failing workloads below and inspect recent Warning events or pod logs.',
      resource: cluster.name,
      tab: 'events',
    })
  }

  const notReadyNodes = nodes.filter(isNodeNotReady)
  if (notReadyNodes.length > 0) {
    const names = notReadyNodes.slice(0, 3).map((node) => node.name).join(', ')
    const extra = notReadyNodes.length > 3 ? ` (+${notReadyNodes.length - 3} more)` : ''
    push({
      id: 'nodes:not-ready',
      code: 'NotReady',
      severity: 'critical',
      title: `${notReadyNodes.length} ${notReadyNodes.length === 1 ? 'node is' : 'nodes are'} NotReady`,
      summary: `${names}${extra} cannot reliably run workloads right now due to kubelet, network, or resource pressure issues.`,
      nextStep:
        'Inspect node health and recent cluster events to see whether workloads are being evicted or stuck.',
      resource: names,
      tab: 'events',
    })
  }

  // Analyze warning events first because they often carry specific reasons like
  // CrashLoopBackOff, OOMKilled, ImagePullBackOff, ErrImagePull, FailedScheduling.
  const warningEvents = events.filter((event) => event.type.toLowerCase() === 'warning')
  const matchedEventCodes = new Set<string>()
  for (const event of warningEvents) {
    const explanation = explainK8sSignal(`${event.reason} ${event.message}`)
    if (!explanation) continue
    const key = `event:${explanation.code}:${event.namespace}`
    if (seen.has(key)) continue
    matchedEventCodes.add(explanation.code)
    push({
      id: key,
      code: explanation.code,
      severity: explanation.severity,
      title: `${explanation.title}${event.namespace ? ` in ${event.namespace}` : ''}`,
      summary: explanation.summary,
      nextStep: explanation.nextStep,
      resource: event.namespace ? `namespace/${event.namespace}` : undefined,
      namespace: event.namespace || undefined,
      tab: explanation.code === 'CrashLoopBackOff' || explanation.code === 'OOMKilled' ? 'logs' : 'events',
    })
  }

  // Analyze pod phases, readiness, and restart counts.
  const failedPods = pods.filter((pod) => pod.phase.toLowerCase() === 'failed')
  if (failedPods.length > 0) {
    const sample = failedPods[0]
    push({
      id: 'pods:failed',
      code: 'Failed',
      severity: 'critical',
      title: `${failedPods.length} ${failedPods.length === 1 ? 'pod has' : 'pods have'} failed`,
      summary: `${sample.namespace}/${sample.name}${failedPods.length > 1 ? ` and ${failedPods.length - 1} more` : ''} exited with an error and is no longer running.`,
      nextStep:
        'Open the Logs tab for the failed pod (and toggle Previous if it restarted) to read the exit error.',
      resource: `${sample.namespace}/${sample.name}`,
      namespace: sample.namespace,
      pod: sample.name,
      tab: 'logs',
    })
  }

  const highRestartPods = pods
    .filter((pod) => pod.restartCount >= HIGH_RESTART_THRESHOLD)
    .sort((a, b) => b.restartCount - a.restartCount)
  if (highRestartPods.length > 0) {
    const top = highRestartPods[0]
    const inferredCode = matchedEventCodes.has('OOMKilled') ? 'OOMKilled' : 'CrashLoopBackOff'
    push({
      id: 'pods:high-restarts',
      code: top.ready ? 'HighRestarts' : inferredCode,
      severity: top.ready ? 'warning' : 'critical',
      title: `${highRestartPods.length} ${highRestartPods.length === 1 ? 'pod is' : 'pods are'} restarting repeatedly`,
      summary: `${top.namespace}/${top.name} has restarted ${top.restartCount} times${highRestartPods.length > 1 ? ` (${highRestartPods.length} pods affected)` : ''}. Repeated restarts usually mean an unhandled crash, OOM kill, or failing liveness probe.`,
      nextStep:
        'Open Logs for this pod and turn on Previous to see output from the container right before it crashed.',
      resource: `${top.namespace}/${top.name}`,
      namespace: top.namespace,
      pod: top.name,
      tab: 'logs',
    })
  }

  const pendingPods = pods.filter((pod) => pod.phase.toLowerCase() === 'pending')
  if (pendingPods.length > 0) {
    const sample = pendingPods[0]
    push({
      id: 'pods:pending',
      code: 'Pending',
      severity: 'warning',
      title: `${pendingPods.length} ${pendingPods.length === 1 ? 'pod is' : 'pods are'} stuck Pending`,
      summary: `${sample.namespace}/${sample.name}${pendingPods.length > 1 ? ` and ${pendingPods.length - 1} more` : ''} cannot start yet—usually due to insufficient node CPU/memory, unbound storage, or image pull errors.`,
      nextStep: 'Open the Events tab to read the exact scheduling or image pull message from Kubernetes.',
      resource: `${sample.namespace}/${sample.name}`,
      namespace: sample.namespace,
      pod: sample.name,
      tab: 'events',
    })
  }

  const unreadyRunningPods = pods.filter(
    (pod) => pod.phase.toLowerCase() === 'running' && !pod.ready && pod.restartCount < HIGH_RESTART_THRESHOLD,
  )
  if (unreadyRunningPods.length > 0) {
    const sample = unreadyRunningPods[0]
    push({
      id: 'pods:unready',
      code: 'Unready',
      severity: 'warning',
      title: `${unreadyRunningPods.length} running ${unreadyRunningPods.length === 1 ? 'pod is' : 'pods are'} not ready`,
      summary: `${sample.namespace}/${sample.name}${unreadyRunningPods.length > 1 ? ` and ${unreadyRunningPods.length - 1} more` : ''} is running, but its readiness probe is failing—Kubernetes is holding traffic back from it.`,
      nextStep: 'Inspect the pod’s Logs and Events to see why its readiness check is not passing.',
      resource: `${sample.namespace}/${sample.name}`,
      namespace: sample.namespace,
      pod: sample.name,
      tab: 'logs',
    })
  }

  return findings.sort((left, right) => SEVERITY_RANK[left.severity] - SEVERITY_RANK[right.severity])
}
