// Development login: choose who you are. The IDs match the users in db/seed.sql and
// devUsers in internal/transport/http/dev_auth.go.
// TODO(auth team): replace with the real Keycloak login.
const DEV_USERS = [
  { id: 'd0000000-0000-0000-0000-000000000001', label: 'Log in as Dispatcher', hint: 'Dana · Aalborg Dispatch Centre' },
  { id: 'e0000000-0000-0000-0000-000000000001', label: 'Log in as Operator', hint: 'Oliver · Region Nord EMS' },
]

export default function LoginPage({ onLogin, error }) {
  return (
    <main className="page narrow">
      <h1>Incident Dispatch</h1>
      <p className="muted">Development login</p>

      {error && (
        <div className="notification error" role="alert">
          {error}
        </div>
      )}

      <div className="login-buttons">
        {DEV_USERS.map((user) => (
          <button key={user.id} type="button" className="primary" onClick={() => onLogin(user.id)}>
            {user.label}
            <span className="button-hint">{user.hint}</span>
          </button>
        ))}
      </div>
    </main>
  )
}
