import { Navigate, Outlet, Route, Routes, useLocation } from 'react-router-dom'
import { Spinner } from '@primer/react'

import { useAuth } from './auth/AuthContext'
import { ApplicationShell } from './components/layout/ApplicationShell'
import ClusterDetail from './pages/ClusterDetail'
import { Dashboard } from './pages/Dashboard'
import { Login } from './pages/Login'
import PendingAgents from './pages/PendingAgents'
import Alerts from './pages/Alerts'
import PolicyDashboard from './pages/PolicyDashboard'
import Users from './pages/Users'
import AuditLog from './pages/AuditLog'
import NotFound from './pages/NotFound'
import styles from './App.module.css'

export function App() {
  return (
    <Routes>
      <Route path="login" element={<Login />} />
      <Route element={<RequireAuthentication />}>
        <Route element={<ApplicationShell />}>
          <Route index element={<Dashboard />} />
          <Route path="clusters/:id" element={<ClusterDetail />} />
          <Route path="agents" element={<PendingAgents />} />
          <Route path="alerts" element={<Alerts />} />
          <Route path="policies" element={<PolicyDashboard />} />
          <Route path="admin/users" element={<Users />} />
          <Route path="admin/audit" element={<AuditLog />} />
          <Route path="*" element={<NotFound />} />
        </Route>
      </Route>
    </Routes>
  )
}

function RequireAuthentication() {
  const { user, loading } = useAuth()
  const location = useLocation()

  if (loading) {
    return (
      <main className={styles.sessionLoading}>
        <div className={styles.sessionLoadingInner} role="status" aria-live="polite">
          <Spinner size="small" />
          <span>Checking session…</span>
        </div>
      </main>
    )
  }
  if (!user) {
    return <Navigate to="/login" state={{ from: location.pathname + location.search }} replace />
  }
  return <Outlet />
}
