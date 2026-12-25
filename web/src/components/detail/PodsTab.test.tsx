import { render, screen } from '@testing-library/react'
import { describe, expect, it } from 'vitest'

import { PodsTab } from './PodsTab'

describe('PodsTab', () => {
  it('shows no age for a pod that has not started', () => {
    // Go encodes a missing start time as the year 1.
    const pod = { name: 'search', namespace: 'shop', phase: 'Pending', nodeName: '', restartCount: 0, ready: false, startTime: '0001-01-01T00:00:00Z' }
    render(<PodsTab pods={[pod]} loading={false} error={null} search="" />)
    expect(screen.getByRole('row', { name: /search/ }).textContent).not.toMatch(/\d+d/)
  })
})
