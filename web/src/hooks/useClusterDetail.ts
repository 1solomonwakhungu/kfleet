import { useCallback, useEffect, useState, type Dispatch, type SetStateAction } from 'react';
import { useSearchParams } from 'react-router-dom';
import { api, ApiError } from '@/lib/api';
import type { Cluster, ClusterNode } from '@/types/cluster';
import type { PodInfo, ServiceInfo, DeploymentInfo, EventInfo } from '@/types/resources';

// Agents send a full snapshot every 30 seconds by default.
export const DETAIL_REFRESH_INTERVAL_MS = 10_000;

interface ResourceState<T> {
  data: T;
  loading: boolean;
  error: string | null;
}

function idle<T>(initial: T): ResourceState<T> {
  return { data: initial, loading: true, error: null };
}

function isAbortError(error: unknown): boolean {
  return error instanceof DOMException
    ? error.name === 'AbortError'
    : error instanceof Error && error.name === 'AbortError';
}

function errorMessage(error: unknown): string {
  if (error instanceof ApiError || error instanceof Error) return error.message;
  return 'Request failed';
}

export function useClusterDetail(clusterId: string | undefined) {
  const [searchParams, setSearchParams] = useSearchParams();
  const namespaceParam = searchParams.get('namespace');
  const namespace = namespaceParam ?? undefined;
  const setNamespace = useCallback(
    (next: string | undefined) => {
      const params = new URLSearchParams(searchParams);
      if (next) {
        params.set('namespace', next);
      } else {
        params.delete('namespace');
      }
      setSearchParams(params, { replace: true });
    },
    [searchParams, setSearchParams],
  );
  const [cluster, setCluster] = useState<Cluster | null>(null);
  const [nodes, setNodes] = useState<ClusterNode[]>([]);
  const [pods, setPods] = useState<ResourceState<PodInfo[]>>(idle([]));
  const [services, setServices] = useState<ResourceState<ServiceInfo[]>>(idle([]));
  const [deployments, setDeployments] = useState<ResourceState<DeploymentInfo[]>>(idle([]));
  const [events, setEvents] = useState<ResourceState<EventInfo[]>>(idle([]));
  const [namespaces, setNamespaces] = useState<string[]>([]);
  const [statusError, setStatusError] = useState<string | null>(null);
  const [statusNotFound, setStatusNotFound] = useState(false);
  const [loading, setLoading] = useState(true);

  const load = useCallback(
    // A background refresh leaves the current data on screen until the new
    // data arrives, so the page does not flash its loading state.
    async (signal: AbortSignal, background: boolean) => {
      if (!clusterId) {
        setLoading(false);
        return;
      }
      if (!background) {
        setLoading(true);
        setStatusError(null);
        setStatusNotFound(false);
      }
      let refreshError: string | null = null;

      try {
        const status = await api.getClusterStatus(clusterId, signal);
        if (signal.aborted) return;
        setCluster(status.cluster);
        setNodes(status.nodes);
        setStatusNotFound(false);
      } catch (err) {
        if (signal.aborted) return;
        if (!isAbortError(err)) {
          refreshError = errorMessage(err);
          setStatusError(refreshError);
          const notFound = err instanceof ApiError && err.status === 404;
          setStatusNotFound(notFound);
          if (notFound) {
            setCluster(null);
            setNodes([]);
          }
        }
      } finally {
        if (!signal.aborted) setLoading(false);
      }

      if (signal.aborted) return;

      async function fetchResource<T>(
        fn: (id: string, ns: string | undefined, signal: AbortSignal) => Promise<T>,
        set: Dispatch<SetStateAction<ResourceState<T>>>,
        fallback: T,
      ) {
        if (!background) set({ data: fallback, loading: true, error: null });
        try {
          const data = await fn(clusterId as string, namespace, signal);
          if (signal.aborted) return;
          set({ data, loading: false, error: null });
        } catch (err) {
          if (signal.aborted) return;
          const error = isAbortError(err) ? null : errorMessage(err);
          // A failed refresh keeps the table and is reported above it.
          if (background) refreshError ??= error;
          set((current) =>
            background && !current.error ? current : { data: fallback, loading: false, error },
          );
        }
      }

      await Promise.allSettled([
        fetchResource(api.getPods, setPods, []),
        fetchResource(api.getServices, setServices, []),
        fetchResource(api.getDeployments, setDeployments, []),
        fetchResource(api.getEvents, setEvents, []),
      ]);

      if (signal.aborted) return;
      setStatusError(refreshError);
      try {
        const ns = await api.getNamespaces(clusterId, signal);
        if (!signal.aborted) setNamespaces(ns);
      } catch {
        // Endpoint may not exist yet; namespaces are derived from pods below instead.
      }
    },
    [clusterId, namespace],
  );

  useEffect(() => {
    const controller = new AbortController();
    let timer: number | undefined;
    // Each refresh is scheduled after the previous one finishes, so a slow hub
    // never has more than one in flight.
    const run = async (background: boolean) => {
      await load(controller.signal, background);
      if (!controller.signal.aborted) {
        timer = window.setTimeout(() => void run(true), DETAIL_REFRESH_INTERVAL_MS);
      }
    };
    void run(false);
    return () => {
      controller.abort();
      window.clearTimeout(timer);
    };
  }, [load]);

  const derivedNamespaces =
    namespaces.length > 0 ? namespaces : Array.from(new Set(pods.data.map((p) => p.namespace))).sort();

  return {
    cluster,
    nodes,
    pods,
    services,
    deployments,
    events,
    namespaces: derivedNamespaces,
    namespace,
    setNamespace,
    loading,
    statusError,
    statusNotFound,
  };
}
