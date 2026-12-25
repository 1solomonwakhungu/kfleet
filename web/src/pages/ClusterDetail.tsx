import { useCallback, useEffect, useMemo, useRef } from 'react'
import { Link, useParams, useSearchParams } from 'react-router-dom'
import { Breadcrumbs, Button, Flash, Heading, UnderlineNav } from '@primer/react'
import { Blankslate } from '@primer/react/experimental'
import { AlertIcon, SyncIcon } from '@primer/octicons-react'

import { ClusterOverview, ClusterOverviewSkeleton } from '../components/cluster-overview/ClusterOverview'
import { DiagnosticsCallout } from '../components/detail/DiagnosticsCallout'
import { NamespaceSelector } from '../components/detail/NamespaceSelector'
import { SearchFilter } from '../components/detail/SearchFilter'
import { ShareIncidentMenu } from '../components/detail/ShareIncidentMenu'
import { PodsTab } from '../components/detail/PodsTab'
import { ServicesTab } from '../components/detail/ServicesTab'
import { DeploymentsTab } from '../components/detail/DeploymentsTab'
import { EventsTab } from '../components/detail/EventsTab'
import { LogsTab } from '../components/detail/LogsTab'
import { OperationalTimeline } from '../components/detail/OperationalTimeline'
import { RemoveClusterCard } from '../components/admin/RemoveClusterCard'
import { useClusterDetail } from '../hooks/useClusterDetail'
import { useDocumentTitle } from '../hooks/useDocumentTitle'
import { diagnoseCluster } from '../lib/diagnostics'
import type { PodInfo } from '../types/resources'
import layout from '../styles/layout.module.css'
import styles from './ClusterDetail.module.css'

type TabKey = 'pods' | 'services' | 'deployments' | 'events' | 'logs' | 'timeline'

const TAB_KEYS: TabKey[] = ['pods', 'services', 'deployments', 'events', 'logs', 'timeline']

export default function ClusterDetail() {
  const { id } = useParams<{ id: string }>()
  const detail = useClusterDetail(id)
  useDocumentTitle(
    detail.cluster
      ? `${detail.cluster.name} · kfleet`
      : detail.statusNotFound
        ? 'Cluster not found · kfleet'
        : 'Loading · kfleet',
  )
  const [searchParams, setSearchParams] = useSearchParams()

  const tabParam = searchParams.get('tab')
  const tab: TabKey = tabParam && (TAB_KEYS as string[]).includes(tabParam) ? (tabParam as TabKey) : 'pods'
  const podParam = searchParams.get('pod') ?? undefined
  const search = searchParams.get('q') ?? ''

  // The active tab, namespace filter, search query, and logs pod live in the
  // URL so cluster views can be shared and refreshed. Only non-default values
  // are written: the pods tab, all namespaces, empty search, and no pod leave
  // the query empty.
  const updateParams = useCallback(
    (mutate: (params: URLSearchParams) => void) => {
      const params = new URLSearchParams(searchParams)
      mutate(params)
      setSearchParams(params, { replace: true })
    },
    [searchParams, setSearchParams],
  )

  const setSearch = useCallback(
    (next: string) => {
      updateParams((params) => {
        if (next.trim()) {
          params.set('q', next)
        } else {
          params.delete('q')
        }
      })
    },
    [updateParams],
  )

  const selectTab = useCallback(
    (next: TabKey) => {
      updateParams((params) => {
        if (next === 'pods') {
          params.delete('tab')
        } else {
          params.set('tab', next)
        }
        if (tab === 'logs' && next !== 'logs') {
          params.delete('pod')
        }
      })
    },
    [tab, updateParams],
  )

  const openLogs = useCallback(
    (pod: PodInfo) => {
      updateParams((params) => {
        params.set('tab', 'logs')
        params.set('pod', `${pod.namespace}/${pod.name}`)
      })
    },
    [updateParams],
  )

  const selectLogsPod = useCallback(
    (pod: PodInfo | undefined) => {
      updateParams((params) => {
        if (pod) {
          params.set('pod', `${pod.namespace}/${pod.name}`)
        } else {
          params.delete('pod')
        }
      })
    },
    [updateParams],
  )

  const listedLogsPod = useMemo(() => {
    if (!podParam) return undefined
    // The pod param encodes "namespace/name" so duplicate pod names across
    // namespaces resolve to the pod actually selected. Plain names (older
    // links) fall back to the global namespace filter, then to first match.
    const separator = podParam.indexOf('/')
    if (separator >= 0) {
      const namespace = podParam.slice(0, separator)
      const name = podParam.slice(separator + 1)
      return detail.pods.data.find((pod) => pod.namespace === namespace && pod.name === name)
    }
    const named = detail.pods.data.filter((pod) => pod.name === podParam)
    return named.find((pod) => pod.namespace === detail.namespace) ?? named[0]
  }, [podParam, detail.pods.data, detail.namespace])

  // Pods come and go between refreshes. Keep showing the log lines of the pod
  // the user opened even after it drops out of the list.
  const openedLogsPod = useRef<{ param: string; pod: PodInfo } | null>(null)
  useEffect(() => {
    if (podParam && listedLogsPod) openedLogsPod.current = { param: podParam, pod: listedLogsPod }
  }, [podParam, listedLogsPod])
  const logsPod =
    listedLogsPod ?? (openedLogsPod.current?.param === podParam ? openedLogsPod.current?.pod : undefined)

  const namespaceFilteredPods = useMemo(
    () => (detail.namespace ? detail.pods.data.filter((p) => p.namespace === detail.namespace) : detail.pods.data),
    [detail.pods.data, detail.namespace],
  )
  const namespaceFilteredServices = useMemo(
    () =>
      detail.namespace ? detail.services.data.filter((s) => s.namespace === detail.namespace) : detail.services.data,
    [detail.services.data, detail.namespace],
  )
  const namespaceFilteredDeployments = useMemo(
    () =>
      detail.namespace
        ? detail.deployments.data.filter((d) => d.namespace === detail.namespace)
        : detail.deployments.data,
    [detail.deployments.data, detail.namespace],
  )

  const findings = useMemo(
    () =>
      diagnoseCluster({
        cluster: detail.cluster,
        nodes: detail.nodes,
        pods: detail.pods.data,
        events: detail.events.data,
      }),
    [detail.cluster, detail.nodes, detail.pods.data, detail.events.data],
  )

  if (!id) {
    return (
      <main className={layout.page}>
        <div className={layout.box}>
          <Blankslate>
            <Blankslate.Visual>
              <AlertIcon size={24} />
            </Blankslate.Visual>
            <Blankslate.Heading as="h1">No cluster selected</Blankslate.Heading>
            <Blankslate.Description>
              Choose a cluster from the fleet to view its resources and status.
            </Blankslate.Description>
            <Blankslate.PrimaryAction href="/">Back to clusters</Blankslate.PrimaryAction>
          </Blankslate>
        </div>
      </main>
    )
  }

  const showResourceFilters = tab !== 'logs' && tab !== 'timeline'

  return (
    <main className={layout.page}>
      <div className={styles.topBar}>
        <Breadcrumbs>
          <Breadcrumbs.Item as={Link} to="/">
            Clusters
          </Breadcrumbs.Item>
          <Breadcrumbs.Item selected>
            {detail.cluster?.name ??
              (detail.loading ? 'Loading…' : detail.statusNotFound ? 'Cluster not found' : 'Cluster detail')}
          </Breadcrumbs.Item>
        </Breadcrumbs>

        {detail.cluster && (
          <ShareIncidentMenu
            cluster={detail.cluster}
            nodes={detail.nodes}
            pods={detail.pods.data}
            events={detail.events.data}
            findings={findings}
            namespace={detail.namespace}
            selectedPod={logsPod}
          />
        )}
      </div>

      {detail.statusError && !detail.statusNotFound && (
        <Flash variant="danger" className={styles.flash}>
          <div className={styles.flashBody}>
            <AlertIcon size={16} />
            <div>
              <strong>Cluster status could not be loaded</strong>
              <p className={styles.flashDetail}>{detail.statusError}</p>
            </div>
            <Button leadingVisual={SyncIcon} onClick={() => window.location.reload()}>
              Retry
            </Button>
          </div>
        </Flash>
      )}

      <section className={styles.overview} aria-live={detail.cluster ? 'off' : 'polite'}>
        {detail.cluster ? (
          <ClusterOverview cluster={detail.cluster} nodes={detail.nodes} />
        ) : detail.loading ? (
          <ClusterOverviewSkeleton />
        ) : (
          <div className={layout.box}>
            <Blankslate>
              <Blankslate.Visual>
                <AlertIcon size={24} />
              </Blankslate.Visual>
              {detail.statusNotFound ? (
                <>
                  <Blankslate.Heading as="h1">Cluster not found</Blankslate.Heading>
                  <Blankslate.Description>
                    No cluster with this id is registered on the hub. It may have been removed or renamed.
                  </Blankslate.Description>
                  <Button as={Link} to="/" variant="primary">
                    Back to clusters
                  </Button>
                </>
              ) : (
                <>
                  <Blankslate.Heading as="h1">Cluster overview unavailable</Blankslate.Heading>
                  <Blankslate.Description>
                    No cluster status was returned. Resource tabs remain available below when their data can be loaded.
                  </Blankslate.Description>
                </>
              )}
            </Blankslate>
          </div>
        )}
      </section>

      {detail.cluster && findings.length > 0 && (
        <DiagnosticsCallout
          findings={findings}
          pods={detail.pods.data}
          onSelectTab={selectTab}
          onOpenPodLogs={openLogs}
        />
      )}

      <section className={styles.resources}>
        <Heading as="h2" variant="small" className={styles.resourcesHeading}>
          Cluster resources
        </Heading>

        <div className={styles.tabsRow}>
          <div className={styles.tabs}>
            <UnderlineNav aria-label="Cluster resources">
              <UnderlineNav.Item
                aria-current={tab === 'pods' ? 'page' : undefined}
                counter={tabCounter(detail.pods.data.length, detail.pods.loading, detail.pods.error)}
                onSelect={selectNavTab(() => selectTab('pods'))}
              >
                Pods
              </UnderlineNav.Item>
              <UnderlineNav.Item
                aria-current={tab === 'services' ? 'page' : undefined}
                counter={tabCounter(detail.services.data.length, detail.services.loading, detail.services.error)}
                onSelect={selectNavTab(() => selectTab('services'))}
              >
                Services
              </UnderlineNav.Item>
              <UnderlineNav.Item
                aria-current={tab === 'deployments' ? 'page' : undefined}
                counter={tabCounter(detail.deployments.data.length, detail.deployments.loading, detail.deployments.error)}
                onSelect={selectNavTab(() => selectTab('deployments'))}
              >
                Deployments
              </UnderlineNav.Item>
              <UnderlineNav.Item
                aria-current={tab === 'events' ? 'page' : undefined}
                counter={tabCounter(detail.events.data.length, detail.events.loading, detail.events.error)}
                onSelect={selectNavTab(() => selectTab('events'))}
              >
                Events
              </UnderlineNav.Item>
              <UnderlineNav.Item
                aria-current={tab === 'logs' ? 'page' : undefined}
                onSelect={selectNavTab(() => selectTab('logs'))}
              >
                Logs
              </UnderlineNav.Item>
              <UnderlineNav.Item
                aria-current={tab === 'timeline' ? 'page' : undefined}
                onSelect={selectNavTab(() => selectTab('timeline'))}
              >
                Timeline
              </UnderlineNav.Item>
            </UnderlineNav>
          </div>

          {showResourceFilters && (
            <div className={styles.filters} aria-label="Resource filters">
              <NamespaceSelector
                namespaces={detail.namespaces}
                value={detail.namespace}
                onChange={detail.setNamespace}
              />
              <SearchFilter value={search} onChange={setSearch} />
            </div>
          )}
        </div>

        <div className={styles.tabPanel}>
          {tab === 'pods' && (
            <PodsTab
              pods={namespaceFilteredPods}
              loading={detail.pods.loading}
              error={detail.pods.error}
              search={search}
              onSelectPod={openLogs}
            />
          )}
          {tab === 'services' && (
            <ServicesTab
              services={namespaceFilteredServices}
              loading={detail.services.loading}
              error={detail.services.error}
              search={search}
            />
          )}
          {tab === 'deployments' && (
            <DeploymentsTab
              deployments={namespaceFilteredDeployments}
              loading={detail.deployments.loading}
              error={detail.deployments.error}
              search={search}
            />
          )}
          {tab === 'events' && (
            <EventsTab
              events={detail.events.data}
              loading={detail.events.loading}
              error={detail.events.error}
              search={search}
            />
          )}
          {tab === 'logs' && (
            <LogsTab
              clusterId={id}
              pods={detail.pods.data}
              selectedPod={logsPod}
              missingPod={podParam && !logsPod && !detail.pods.loading && !detail.pods.error ? podParam : undefined}
              onSelectPod={selectLogsPod}
            />
          )}
          {tab === 'timeline' && <OperationalTimeline clusterId={id} />}
        </div>
      </section>

      {!detail.statusNotFound && (
        <section className={styles.danger}>
          <RemoveClusterCard clusterId={id} clusterName={detail.cluster?.name ?? id} />
        </section>
      )}
    </main>
  )
}

function tabCounter(count: number, loading: boolean, error: string | null): number | undefined {
  return loading || error ? undefined : count
}

function selectNavTab(activate: () => void) {
  return (event: React.MouseEvent<HTMLAnchorElement> | React.KeyboardEvent<HTMLAnchorElement>) => {
    event.preventDefault()
    activate()
  }
}
