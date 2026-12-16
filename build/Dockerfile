# syntax=docker/dockerfile:1

## Build
FROM --platform=$BUILDPLATFORM golang:1.27-alpine AS builder

RUN apk add --no-cache git

# The distroless runtime executes as UID/GID 65532. Prepare its writable home in the
# build stage because the final image has no shell to create it.
RUN mkdir -p /runtime/omnistrate && \
    chown 65532:65532 /runtime/omnistrate

WORKDIR /go/src/ctl

ARG TARGETOS
ARG TARGETARCH
ARG GOPROXY
ARG GOSUMDB
ARG GIT_COMMIT
ARG GIT_VERSION

ENV CGO_ENABLED=0 \
    GOOS=${TARGETOS} \
    GOARCH=${TARGETARCH} \
    GOPROXY=${GOPROXY} \
    GOSUMDB=${GOSUMDB} \
    GIT_COMMIT=${GIT_COMMIT} \
    GIT_VERSION=${GIT_VERSION}

# Download modules first to maximize layer cache reuse across source changes.
COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod,sharing=locked \
    go mod download

# Bring in the rest of the source via bind mount to avoid an extra COPY layer
# and rely on BuildKit cache mounts for the module and build caches.
RUN --mount=type=bind,source=.,target=/go/src/ctl,rw \
    --mount=type=cache,target=/go/pkg/mod,sharing=locked \
    --mount=type=cache,target=/root/.cache/go-build,id=gobuild-${TARGETOS}-${TARGETARCH} \
    BUILD_INFO_PKG=github.com/omnistrate-oss/omnistrate-ctl/internal/config && \
    BUILD_TIMESTAMP=$(date -u +'%Y-%m-%dT%H:%M:%SZ') && \
    go build -mod=mod -trimpath \
      -ldflags "-s -w \
        -X ${BUILD_INFO_PKG}.CommitID=${GIT_COMMIT} \
        -X ${BUILD_INFO_PKG}.Timestamp=${BUILD_TIMESTAMP} \
        -X ${BUILD_INFO_PKG}.Version=${GIT_VERSION}" \
      -o /out/omnistrate-ctl \
      github.com/omnistrate-oss/omnistrate-ctl

## Deploy
# Distroless has no shell, busybox or package manager, so OS package CVEs (such as the
# busybox ones that kept failing the Grype scan on alpine) do not apply. It ships the CA
# certificates the CLI needs for HTTPS.
FROM gcr.io/distroless/static-debian13 AS app

COPY --from=builder --chown=65532:65532 /runtime/omnistrate /omnistrate
COPY --from=builder /out/omnistrate-ctl /usr/local/bin/omnistrate-ctl

# The CLI keeps its config in $HOME/.omnistrate, so mounting /omnistrate persists logins.
ENV HOME=/omnistrate \
    SSL_CERT_FILE=/etc/ssl/certs/ca-certificates.crt

USER 65532:65532
WORKDIR /omnistrate
ENTRYPOINT [ "/usr/local/bin/omnistrate-ctl" ]
