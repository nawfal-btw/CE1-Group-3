#!/usr/bin/env bash
# Starts everything needed to work on the desktop UI, on macOS or Linux:
#   1. the backend (PostgreSQL, Keycloak, API) with Docker Compose,
#   2. the desktop app in development mode (`wails dev`): the window reloads when you edit
#      frontend/src.
#
# Usage, from anywhere:  ./apps/desktop/run-dev.sh
# Log in with dispatcher / responder / calltaker / siteadmin, password "password".
# Stop the app with Ctrl+C. Stop the backend with: (cd apps && docker compose stop)
set -euo pipefail

desktop_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
apps_dir="$(dirname "$desktop_dir")"
wails_version="v2.10.2"

fail() { echo "error: $*" >&2; exit 1; }

# --- Tools -------------------------------------------------------------------------------
command -v docker >/dev/null || fail "Docker is not installed (https://www.docker.com/products/docker-desktop)."
docker info >/dev/null 2>&1 || fail "Docker is installed but not running. Open Docker Desktop and try again."
command -v go >/dev/null || fail "Go is not installed (https://go.dev/dl/)."
command -v npm >/dev/null || fail "Node.js/npm is not installed (https://nodejs.org)."

# `go install` puts wails in $(go env GOPATH)/bin, which is often not in PATH.
wails="$(command -v wails || true)"
if [ -z "$wails" ]; then
  wails="$(go env GOPATH)/bin/wails"
  if [ ! -x "$wails" ]; then
    echo "Installing the Wails CLI $wails_version..."
    go install "github.com/wailsapp/wails/v2/cmd/wails@$wails_version"
  fi
fi

# --- Backend -----------------------------------------------------------------------------
echo "Starting the backend (PostgreSQL, Keycloak, API)..."
(cd "$apps_dir" && docker compose up -d --build)

echo -n "Waiting for the API on http://localhost:4000"
for _ in $(seq 1 90); do
  # 401 = the API is up and asks for a token, which is the expected answer without logging in.
  code="$(curl -s -o /dev/null -w '%{http_code}' http://localhost:4000/api/v1/me || true)"
  if [ "$code" = "401" ] || [ "$code" = "200" ]; then echo " ready."; break; fi
  echo -n "."; sleep 2
done
[ "${code:-}" = "401" ] || [ "${code:-}" = "200" ] || fail "the API did not start. See: (cd apps && docker compose logs api)"

# --- Desktop app -------------------------------------------------------------------------
# node_modules is installed for THIS machine (macOS and Linux need different binaries).
# If an old copy from another machine is there, `vite` will not run: reinstall it cleanly.
cd "$desktop_dir"
if ! (cd frontend && npx --no-install vite --version >/dev/null 2>&1); then
  echo "Installing frontend dependencies for this machine..."
  rm -rf frontend/node_modules
  (cd frontend && npm install --no-audit --no-fund)
fi

echo "Starting the desktop app (wails dev)..."
exec "$wails" dev
