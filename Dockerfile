FROM golang:1.26.6-bookworm AS builder

WORKDIR /build

COPY go.mod go.sum ./
RUN go mod download

COPY . .

ARG VERSION=dev
ARG COMMIT=unknown

RUN CGO_ENABLED=0 go build \
    -ldflags "-s -w -X main.version=${VERSION} -X main.commit=${COMMIT}" \
    -o /tinkit ./cmd/tinkit

# Design doc sections 3 and 10: the image *is* the initialized state. The
# runtime stage used to install ca-certificates and git and nothing else, so on
# an image advertised as ready to use, every tool-backed stage of
# `docker run ... scan` reported not_applicable.
#
# TINKIT_HOME puts the binaries and the lockfile describing them in one prepared
# directory outside any repository, which is what lets a mounted /repo that has
# never seen `tinkit init` still be verified against section 9's version check
# rather than silently skipping it. `tinkit init` exits non-zero if any download
# fails, so this stage is self-verifying.
FROM debian:bookworm-slim AS tools

RUN apt-get update \
    && apt-get install -y --no-install-recommends ca-certificates git \
    && rm -rf /var/lib/apt/lists/*

ENV TINKIT_HOME=/opt/tinkit

COPY --from=builder /tinkit /usr/local/bin/tinkit

RUN mkdir -p /seed && tinkit init --yes /seed

# Debian rather than Alpine: checkov ships as a PyInstaller bundle and the rest
# of the toolkit is dynamically linked against glibc. On musl they either fail
# to load or fail in ways that surface as adapter errors mid-scan.
FROM debian:bookworm-slim

RUN apt-get update \
    && apt-get install -y --no-install-recommends ca-certificates git \
    && rm -rf /var/lib/apt/lists/*

ENV TINKIT_HOME=/opt/tinkit

COPY --from=builder /tinkit /usr/local/bin/tinkit
COPY --from=tools /opt/tinkit /opt/tinkit

WORKDIR /repo

ENTRYPOINT ["tinkit"]
CMD ["--help"]
