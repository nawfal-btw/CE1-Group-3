import { useCallback, useEffect, useState } from 'react'
import { getCurrentSession, logout } from './api/auth.js'
import LoginPage from './pages/LoginPage.jsx'
import DashboardPage from './pages/DashboardPage.jsx'
import NewIncidentPage from './pages/NewIncidentPage.jsx'

export default function App() {
  const [auth, setAuth] = useState({ status: 'loading' })
  const [sessionAttempt, setSessionAttempt] = useState(0)
  const [page, setPage] = useState('dashboard')
  const [notification, setNotification] = useState(null)
  const [loggingOut, setLoggingOut] = useState(false)
  const [logoutError, setLogoutError] = useState('')

  useEffect(() => {
    let active = true
    getCurrentSession()
      .then((identity) => {
        if (active) setAuth({ status: identity.roles.includes('dispatcher') ? 'authenticated' : 'denied' })
      })
      .catch((error) => {
        if (!active) return
        setAuth({ status: error.status === 401 ? 'unauthenticated' : error.status === 403 ? 'denied' : 'error', message: error.status === 401 ? undefined : error.message })
      })
    return () => { active = false }
  }, [sessionAttempt])

  const handleFailure = useCallback((error) => {
    if (error.status !== 401 && error.status !== 403) return false
    setAuth({ status: error.status === 401 ? 'unauthenticated' : 'denied', message: error.message })
    setPage('dashboard')
    setNotification(null)
    setLogoutError('')
    return true
  }, [])

  async function handleLogout() {
    if (loggingOut) return
    setLoggingOut(true)
    setLogoutError('')
    try {
      await logout()
      setAuth({ status: 'unauthenticated' })
      setPage('dashboard')
      setNotification(null)
    } catch (error) {
      // A failed revocation must not be presented as successful logout.
      if (error.status === 401) handleFailure(error)
      else setLogoutError(error.message)
    } finally {
      setLoggingOut(false)
    }
  }

  if (auth.status === 'loading') {
    return <main className="page narrow"><p role="status">Checking your session...</p></main>
  }
  if (auth.status === 'unauthenticated') {
    return <LoginPage message={auth.message} />
  }
  if (auth.status === 'error') {
    return (
      <main className="page narrow">
        <h1>Authentication unavailable</h1>
        <p role="alert">{auth.message}</p>
        <button type="button" onClick={() => { setAuth({ status: 'loading' }); setSessionAttempt((attempt) => attempt + 1) }}>Check again</button>
      </main>
    )
  }

  const logoutButton = (
    <button type="button" onClick={handleLogout} disabled={loggingOut}>
      {loggingOut ? 'Logging out...' : 'Log out'}
    </button>
  )
  if (auth.status === 'denied') {
    return (
      <main className="page narrow">
        <h1>Access denied</h1>
        <p role="alert">{auth.message || 'A dispatcher account is required to use this application.'}</p>
        {logoutError && <p role="alert" className="notification error">{logoutError}</p>}
        {logoutButton}
      </main>
    )
  }

  return (
    <>
      <div className="session-controls">
        {logoutError && <p role="alert" className="notification error">{logoutError}</p>}
        {logoutButton}
      </div>
      {page === 'new-incident' ? (
        <NewIncidentPage
          onCreated={(incident) => {
            setNotification(`Incident created (id ${incident.id})`)
            setPage('dashboard') // Remount the dashboard to fetch the latest persisted list.
          }}
          onCancel={() => setPage('dashboard')}
          onFailure={handleFailure}
        />
      ) : (
        <DashboardPage
          notification={notification}
          onDismissNotification={() => setNotification(null)}
          onNewIncident={() => { setNotification(null); setPage('new-incident') }}
          onFailure={handleFailure}
        />
      )}
    </>
  )
}
