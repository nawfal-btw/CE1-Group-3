FROM fedora:44 AS build

RUN dnf install -y \
    golang \
    gcc \
    gcc-c++ \
    make \
    pkgconf-pkg-config \
    gtk3-devel \
    webkit2gtk4.1-devel \
    nodejs \
    npm \
    git \
    && dnf clean all

ENV PATH="/root/go/bin:${PATH}"

RUN go install github.com/wailsapp/wails/v2/cmd/wails@v2.10.2

WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY . .

RUN wails build -platform linux/amd64 -tags webkit2_41

FROM scratch AS binary
COPY --from=build /src/build/bin/emergency-coordination /emergency-coordination
