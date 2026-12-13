# Emergency Coordination

This repository is a Go workspace containing the API module (`apps`) and Fyne desktop client (`apps/desktop`).

Start the backend services with:

```sh
cd apps
docker compose up --build
```

Build the desktop executable using Docker, without host GUI development headers:

```sh
cd apps/desktop
docker build --output type=local,dest=dist .
./dist/emergency-ui
```

See `apps/README.md` for the local backend services and `apps/desktop/README.md` for the desktop client.
