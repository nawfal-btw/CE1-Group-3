# Emergency Coordination

The current application uses one Go API and a browser-first Svelte frontend for
dispatchers, call-takers, site administrators and vehicle responders. The verified
Keycloak/BFF backend is preserved; connecting the imported frontend is the next
increment, not completed by this source checkpoint.

See [apps/README.md](apps/README.md) for private HTTPS deployment, authentication,
database separation and frontend build instructions, and
[apps/api-contract.md](apps/api-contract.md) for API contracts.

Rasmus's authored Wails client remains in `apps/desktop` as an inactive reference.
Its separate native module is not part of the current application startup.
Obsolete React/Fyne clients and generated executables are recoverable from the preserved integration/rasmus-auth checkpoint.
