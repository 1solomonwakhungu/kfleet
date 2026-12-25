import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react'
import { BrowserRouter, Navigate, Outlet, Route, Routes, useLocation } from 'react-router-dom'
import { afterEach, describe, expect, it, vi } from 'vitest'

import { AuthProvider, useAuth } from '../auth/AuthContext'
import { authApi, type AuthenticatedUser } from '../lib/authApi'
import { Login } from './Login'

const viewer: AuthenticatedUser = {
  id: 'viewer',
  username: 'viewer',
  email: 'viewer@example.com',
  role: 'read_only',
  disabled: false,
  createdAt: '2026-01-01T00:00:00Z',
  updatedAt: '2026-01-01T00:00:00Z',
}

const visited: string[] = []

function Protected() {
  const { user, loading } = useAuth()
  const location = useLocation()
  if (loading) return null
  if (!user) return <Navigate to="/login" state={{ from: location.pathname + location.search }} replace />
  return <Outlet />
}

function Page() {
  const location = useLocation()
  visited.push(location.pathname + location.search)
  return <p>signed in</p>
}

const settle = () => new Promise((resolve) => setTimeout(resolve, 50))

afterEach(() => {
  cleanup()
  visited.length = 0
  vi.restoreAllMocks()
  window.history.replaceState(null, '', '/')
})

describe('Login', () => {
  it('continues to the page that was asked for before signing in', async () => {
    vi.spyOn(authApi, 'currentUser').mockResolvedValueOnce(null).mockResolvedValue(viewer)
    vi.spyOn(authApi, 'login').mockImplementation(async () => {
      await settle()
      return viewer
    })
    window.history.replaceState(null, '', '/clusters/prod?tab=pods')
    render(
      <BrowserRouter>
        <AuthProvider>
          <Routes>
            <Route path="login" element={<Login />} />
            <Route element={<Protected />}>
              <Route path="*" element={<Page />} />
            </Route>
          </Routes>
        </AuthProvider>
      </BrowserRouter>,
    )
    fireEvent.change(await screen.findByLabelText(/username/i), { target: { value: 'viewer' } })
    fireEvent.change(screen.getByLabelText(/password/i), { target: { value: 'long-enough-password' } })
    fireEvent.click(screen.getByRole('button', { name: /sign in/i }))

    await waitFor(() => expect(screen.getByText('signed in')).toBeTruthy())
    await settle()
    expect(visited.at(-1)).toBe('/clusters/prod?tab=pods')
    expect(window.location.pathname + window.location.search).toBe('/clusters/prod?tab=pods')
  })
})
