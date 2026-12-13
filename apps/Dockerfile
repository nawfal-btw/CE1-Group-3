FROM node:24.11.1-bookworm-slim AS frontend
WORKDIR /frontend
COPY desktop/frontend/package.json desktop/frontend/package-lock.json ./
RUN npm ci --no-audit --no-fund
COPY desktop/frontend/index.html desktop/frontend/vite.config.js ./
COPY desktop/frontend/src ./src
RUN npm run build

FROM golang:1.26.8-trixie AS build
WORKDIR /src

COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod \
    go mod download

COPY . .

RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 go build \
      -trimpath \
      -ldflags="-s -w" \
      -o /out/api ./cmd/api

FROM gcr.io/distroless/static-debian13:nonroot
WORKDIR /app

COPY --from=build /out/api ./api
COPY --from=frontend /frontend/dist ./frontend
# COPY sql/migrations ./sql/migrations

EXPOSE 4000
ENTRYPOINT ["/app/api"]
