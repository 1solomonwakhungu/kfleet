import { render, screen } from '@testing-library/react'
import { describe, expect, it } from 'vitest'

import type { EventInfo } from '../../types/resources'
import { EventsTab } from './EventsTab'

const failedScheduling: EventInfo = {
  clusterId: 'cluster-a',
  namespace: 'shop',
  reason: 'FailedScheduling',
  message: '0/1 nodes are available: 1 Insufficient memory.',
  type: 'Warning',
  involvedObject: 'Pod/search-74d4f74b87-kr9d4',
  count: 2,
  lastTimestamp: '2026-07-19T12:00:00Z',
}

describe('EventsTab', () => {
  it('names the object of an event and finds it by that name', () => {
    render(<EventsTab events={[failedScheduling]} loading={false} error={null} search="search-74d4" />)
    expect(screen.getByText('FailedScheduling')).toBeTruthy()
    expect(screen.getByText(/Pod\/search-74d4f74b87-kr9d4/)).toBeTruthy()
  })

  it('shows events from an agent that does not name the object', () => {
    render(<EventsTab events={[{ ...failedScheduling, involvedObject: '' }]} loading={false} error={null} search="" />)
    expect(screen.getByText('FailedScheduling')).toBeTruthy()
  })
})
