# The tanvo server, with Typst and the Noto CJK fonts that the invoice,
# credit note and receipt PDFs need. Build from the repository root:
#   docker build -f apps/server/Dockerfile -t tanvo .
ARG GO=docker.io/library/golang:1.27.2
ARG BASE=docker.io/library/debian:trixie-slim

FROM ${GO} AS build
WORKDIR /src
COPY libs libs
COPY providers providers
COPY apps/server apps/server
# The module's go.mod replaces every in-repository dependency, so the build
# needs no go.work.
RUN --mount=type=cache,target=/root/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    cd apps/server && GOWORK=off CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/tanvo ./cmd/tanvo

FROM ${BASE} AS typst
ARG TYPST=0.15.1
ARG TARGETARCH
RUN apt-get update && apt-get install -y --no-install-recommends ca-certificates curl xz-utils \
 && case "${TARGETARCH:-amd64}" in amd64) arch=x86_64 ;; arm64) arch=aarch64 ;; *) echo "unsupported architecture ${TARGETARCH}" >&2; exit 1 ;; esac \
 && curl -fsSL "https://github.com/typst/typst/releases/download/v${TYPST}/typst-${arch}-unknown-linux-musl.tar.xz" \
  | tar -xJ --strip-components=1 -C /usr/local/bin "typst-${arch}-unknown-linux-musl/typst" \
 && typst --version

FROM ${BASE}
RUN apt-get update && apt-get install -y --no-install-recommends ca-certificates tzdata fonts-noto-cjk \
 && rm -rf /var/lib/apt/lists/*
COPY --from=typst /usr/local/bin/typst /usr/local/bin/typst
COPY --from=build /out/tanvo /usr/local/bin/tanvo
# The directory of the local blob backend, owned by the server's user so
# that a volume mounted there starts writable (deploy/compose).
RUN mkdir -p /var/lib/tanvo/blobs && chown -R 65532:65532 /var/lib/tanvo
USER 65532:65532
EXPOSE 8080
ENTRYPOINT ["tanvo"]
CMD ["serve"]
