import { useState } from 'react'
import LoginPage from './pages/LoginPage.jsx'
import DashboardPage from './pages/DashboardPage.jsx'
import NewIncidentPage from './pages/NewIncidentPage.jsx'
import IncidentPage from './pages/IncidentPage.jsx'

// App decides which page is visible and holds the state shared between pages.
// The pages never change the screen themselves: they call the functions App gives them.
export default function App() {
  const [page, setPage] = useState('login') // 'login' | 'dashboard' | 'new-incident' | 'incident'
  const [notification, setNotification] = useState(null)
  const [incidentId, setIncidentId] = useState(null) // the incident shown on the 'incident' page
  const [recentIncidents, setRecentIncidents] = useState([]) // created in this session, newest first

  function openIncident(id) {
    setNotification(null)
    setIncidentId(id)
    setPage('incident')
  }

  function handleIncidentCreated(incident) {
    setRecentIncidents((current) => [incident, ...current])
    // Go straight to the new incident so the dispatcher can request resources for it.
    openIncident(incident.id)
  }

  if (page === 'login') {
    return <LoginPage onLogin={() => setPage('dashboard')} />
  }

  if (page === 'new-incident') {
    return <NewIncidentPage onCreated={handleIncidentCreated} onCancel={() => setPage('dashboard')} />
  }

  if (page === 'incident') {
    return <IncidentPage incidentId={incidentId} onBack={() => setPage('dashboard')} />
  }

  return (
    <DashboardPage
      notification={notification}
      onDismissNotification={() => setNotification(null)}
      onNewIncident={() => {
        setNotification(null)
        setPage('new-incident')
      }}
      onOpenIncident={openIncident}
      recentIncidents={recentIncidents}
    />
  )
}
