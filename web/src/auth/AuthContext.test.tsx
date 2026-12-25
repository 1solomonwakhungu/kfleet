import { act, renderHook, waitFor } from '@testing-library/react'
import { afterEach, describe, expect, it, vi } from 'vitest'

import { authApi, type AuthenticatedUser } from '../lib/authApi'
import { AuthProvider, useAuth } from './AuthContext'

const admin: AuthenticatedUser = {
  id: 'admin-1',
  username: 'admin',
  email: 'admin@example.com',
  role: 'admin',
  disabled: false,
  createdAt: '2026-07-23T00:00:00Z',
  updatedAt: '2026-07-23T00:00:00Z',
}

async function renderAuth() {
  const rendered = renderHook(() => useAuth(), { wrapper: AuthProvider })
  await waitFor(() => expect(rendered.result.current.loading).toBe(false))
  return rendered
}

describe('AuthProvider login', () => {
  afterEach(() => vi.restoreAllMocks())

  it('explains a session cookie that the browser did not keep', async () => {
    vi.spyOn(authApi, 'currentUser').mockResolvedValue(null)
    vi.spyOn(authApi, 'login').mockResolvedValue(admin)
    const { result } = await renderAuth()

    await expect(act(() => result.current.login('admin', 'correct'))).rejects.toThrow(/HTTPS.*KFLEET_SESSION_COOKIE_INSECURE/)
    expect(result.current.user).toBeNull()
  })

  it('signs in when the session works', async () => {
    vi.spyOn(authApi, 'currentUser').mockResolvedValueOnce(null).mockResolvedValue(admin)
    vi.spyOn(authApi, 'login').mockResolvedValue(admin)
    const { result } = await renderAuth()

    await act(() => result.current.login('admin', 'correct'))
    expect(result.current.user).toEqual(admin)
  })
})
