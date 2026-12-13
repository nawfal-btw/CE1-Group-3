import { useState } from 'react'
import { setDevUser } from './api/http.js'
import { getMe } from './api/users.js'
import LoginPage from './pages/LoginPage.jsx'
import DashboardPage from './pages/DashboardPage.jsx'
import NewIncidentPage from './pages/NewIncidentPage.jsx'
import IncidentPage from './pages/IncidentPage.jsx'

// App decides which page is visible and holds the state shared between pages.
// The pages never change the screen themselves: they call the functions App gives them.
export default function App() {
  const [user, setUser] = useState(null) // from GET /api/v1/me: { id, name, agencyId, agencyName, roles }
  const [loginError, setLoginError] = useState('')
  const [page, setPage] = useState('dashboard') // 'dashboard' | 'new-incident' | 'incident'
  const [incidentId, setIncidentId] = useState(null) // the incident shown on the 'incident' page
  const [recentIncidents, setRecentIncidents] = useState([]) // created in this session, newest first

  async function handleLogin(userId) {
    setDevUser(userId)
    try {
      setUser(await getMe())
      setLoginError('')
      setPage('dashboard')
    } catch (err) {
      setDevUser(null)
      // e.g. "unknown user" if db/seed.sql has not been loaded into the database.
      setLoginError(err.message)
    }
  }

  function handleLogout() {
    setDevUser(null)
    setUser(null)
  }

  function openIncident(id) {
    setIncidentId(id)
    setPage('incident')
  }

  function handleIncidentCreated(incident) {
    setRecentIncidents((current) => [incident, ...current])
    // Go straight to the new incident so the dispatcher can request resources for it.
    openIncident(incident.id)
  }

  if (!user) {
    return <LoginPage onLogin={handleLogin} error={loginError} />
  }

  let content
  if (page === 'new-incident') {
    content = <NewIncidentPage onCreated={handleIncidentCreated} onCancel={() => setPage('dashboard')} />
  } else if (page === 'incident') {
    content = <IncidentPage user={user} incidentId={incidentId} onBack={() => setPage('dashboard')} />
  } else {
    content = (
      <DashboardPage
        user={user}
        onNewIncident={() => setPage('new-incident')}
        onOpenIncident={openIncident}
        recentIncidents={recentIncidents}
      />
    )
  }

  return (
    <>
      <header className="topbar">
        <span>
          <strong>{user.name}</strong> · {user.roles.join(', ')} · {user.agencyName}
        </span>
        <button type="button" className="link" onClick={handleLogout}>
          Log out
        </button>
      </header>
      {content}
    </>
  )
}
