// Browser navigation preserves the backend's POST/Origin and OIDC redirect contract.
export default function LoginPage({ message }) {
  return (
    <main className="page narrow">
      <h1>Incident Dispatch</h1>
      <p className="muted">Dispatcher login</p>
      {message && <p role="alert" className="notification error">{message}</p>}
      <form method="post" action="/auth/login">
        <button type="submit" className="primary">Log in with Keycloak</button>
      </form>
    </main>
  )
}
