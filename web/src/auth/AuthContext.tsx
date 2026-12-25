import {
  createContext,
  useCallback,
  useContext,
  useEffect,
  useMemo,
  useState,
  type ReactNode,
} from 'react'

import { authApi, type AuthenticatedUser } from '../lib/authApi'

interface AuthState {
  user: AuthenticatedUser | null
  loading: boolean
  login: (username: string, password: string) => Promise<void>
  logout: () => Promise<void>
}

const SESSION_NOT_KEPT =
  'Your password is correct, but the browser did not keep the session cookie. Open the hub over HTTPS, or set KFLEET_SESSION_COOKIE_INSECURE=true on a hub you only use over a trusted network.'

const AuthContext = createContext<AuthState | null>(null)

export function AuthProvider({ children }: { children: ReactNode }) {
  const [user, setUser] = useState<AuthenticatedUser | null>(null)
  const [loading, setLoading] = useState(true)

  useEffect(() => {
    const controller = new AbortController()
    void authApi
      .currentUser(controller.signal)
      .then(setUser)
      .catch(() => setUser(null))
      .finally(() => {
        if (!controller.signal.aborted) setLoading(false)
      })
    return () => controller.abort()
  }, [])

  useEffect(() => {
    const clearUser = () => setUser(null)
    window.addEventListener('kfleet:authentication-required', clearUser)
    return () => window.removeEventListener('kfleet:authentication-required', clearUser)
  }, [])

  const login = useCallback(async (username: string, password: string) => {
    await authApi.login(username, password)
    // The hub's session cookie is Secure by default. A browser drops it on a
    // plain HTTP page, so check that the session works before leaving the form.
    const signedIn = await authApi.currentUser()
    if (!signedIn) throw new Error(SESSION_NOT_KEPT)
    setUser(signedIn)
  }, [])

  const logout = useCallback(async () => {
    try {
      await authApi.logout()
    } finally {
      setUser(null)
    }
  }, [])

  const value = useMemo(() => ({ user, loading, login, logout }), [user, loading, login, logout])
  return <AuthContext.Provider value={value}>{children}</AuthContext.Provider>
}

export function useAuth(): AuthState {
  const auth = useContext(AuthContext)
  if (!auth) throw new Error('useAuth must be used inside AuthProvider')
  return auth
}
