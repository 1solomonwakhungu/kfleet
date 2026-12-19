import { render, screen, waitFor } from '@testing-library/react'
import { MemoryRouter, Route, Routes } from 'react-router-dom'
import { afterEach, describe, expect, it, vi } from 'vitest'

import { api } from '../../lib/api'
import { ApplicationShell } from './ApplicationShell'

vi.mock('../../auth/AuthContext', () => ({
  useAuth: () => ({
    user: { username: 'public-demo', role: 'read_only' },
    logout: vi.fn(),
  }),
}))

afterEach(() => {
  vi.restoreAllMocks()
})

describe('ApplicationShell public demo state', () => {
  it('shows the synthetic read-only notice and removes mutation navigation', async () => {
    vi.spyOn(api, 'getRuntimeInfo').mockResolvedValue({
      version: '0.3.0',
      demoMode: true,
      readOnly: true,
      syntheticData: true,
      dataPolicy: 'Synthetic sample data only.',
    })

    render(
      <MemoryRouter>
        <Routes>
          <Route element={<ApplicationShell />}>
            <Route index element={<main>Demo dashboard</main>} />
          </Route>
        </Routes>
      </MemoryRouter>,
    )

    await waitFor(() => {
      expect(screen.getByLabelText('Public demo safety notice')).toBeTruthy()
    })
    expect(screen.getByText(/Mutating API requests are disabled/)).toBeTruthy()
    expect(screen.getByText('v0.3.0')).toBeTruthy()
    expect(screen.getByText(/Read-Only Demo/)).toBeTruthy()
    expect(screen.queryByRole('link', { name: /Agents/ })).toBeNull()
    expect(screen.getByRole('link', { name: 'Fleet' })).toBeTruthy()
    expect(screen.queryByRole('button', { name: 'Sign out' })).toBeNull()
  })

  it('labels standard non-demo hubs accurately as Read-Only Agents', async () => {
    vi.spyOn(api, 'getRuntimeInfo').mockResolvedValue({
      version: '0.4.0',
      demoMode: false,
      readOnly: false,
      syntheticData: false,
      dataPolicy: 'Standard tenant data.',
    })

    render(
      <MemoryRouter>
        <Routes>
          <Route element={<ApplicationShell />}>
            <Route index element={<main>Standard dashboard</main>} />
          </Route>
        </Routes>
      </MemoryRouter>,
    )

    await waitFor(() => {
      expect(screen.getByText('v0.4.0')).toBeTruthy()
    })
    expect(screen.getByText(/Read-Only Agents/)).toBeTruthy()
    expect(screen.queryByText(/Read-Only Demo/)).toBeNull()
  })
})
