# Build a glibc-linked Fyne binary for a normal Linux desktop without installing
# compiler headers on the host.
FROM golang:1.26-bookworm AS build

ARG GO_BUILD_PARALLELISM=2

RUN apt-get update && apt-get install --yes --no-install-recommends \
    build-essential \
    pkg-config \
    libgl1-mesa-dev \
    libx11-dev \
    libxcursor-dev \
    libxinerama-dev \
    libxrandr-dev \
    libxi-dev \
    libxxf86vm-dev \
    && rm -rf /var/lib/apt/lists/*

WORKDIR /src
COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod \
    go mod download
COPY . .
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    go build -p="${GO_BUILD_PARALLELISM}" -trimpath -ldflags="-s -w" -o /emergency-ui .

# Export the executable with `docker build --output`; it runs directly on the host.
FROM scratch AS binary
COPY --from=build /emergency-ui /emergency-ui
