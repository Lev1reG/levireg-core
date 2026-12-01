# syntax=docker/dockerfile:1

# Build on the runner's native platform and cross-compile, so no QEMU emulation.
FROM --platform=$BUILDPLATFORM golang:1.26-alpine AS build
WORKDIR /src

# Dependencies get their own layer: it is reused until go.mod/go.sum change.
COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod go mod download

COPY . .
ARG TARGETOS TARGETARCH
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH \
    go build -trimpath -ldflags="-s -w" -o /out/levireg-core .

# distroless/static has CA certs (Neon needs TLS) and tzdata, no shell, runs as uid 65532.
FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/levireg-core /levireg-core
USER nonroot:nonroot
EXPOSE 8021
ENTRYPOINT ["/levireg-core"]
