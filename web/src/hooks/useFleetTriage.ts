import { useCallback, useEffect, useRef, useState } from 'react'

import { api } from '../lib/api'
import type { Alert } from '../types/alert'
import type { PolicyResult } from '../types/policy'

export interface FleetTriageData {
  alerts: Alert[]
  failingPolicies: PolicyResult[]
  refresh: () => Promise<void>
}

export function useFleetTriage(enabled = true): FleetTriageData {
  const [alerts, setAlerts] = useState<Alert[]>([])
  const [failingPolicies, setFailingPolicies] = useState<PolicyResult[]>([])
  const controllerRef = useRef<AbortController | null>(null)

  const refresh = useCallback(async () => {
    if (!enabled) return
    controllerRef.current?.abort()
    const controller = new AbortController()
    controllerRef.current = controller

    const [alertsResult, policiesResult] = await Promise.allSettled([
      api.listAlerts('firing', controller.signal),
      api.getPolicyResults(controller.signal),
    ])

    if (controller.signal.aborted) return

    if (alertsResult.status === 'fulfilled' && Array.isArray(alertsResult.value)) {
      setAlerts(alertsResult.value.filter((alert) => alert.status === 'firing'))
    }
    if (policiesResult.status === 'fulfilled' && Array.isArray(policiesResult.value?.results)) {
      setFailingPolicies(policiesResult.value.results.filter((policy) => policy.status === 'fail'))
    }
  }, [enabled])

  useEffect(() => {
    if (!enabled) return
    void refresh()
    const interval = window.setInterval(() => void refresh(), 15_000)
    return () => {
      window.clearInterval(interval)
      controllerRef.current?.abort()
    }
  }, [enabled, refresh])

  return { alerts, failingPolicies, refresh }
}
