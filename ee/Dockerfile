# The Enterprise Edition services (Elastic License 2.0), one image each.
# Build from the repository root, naming the service:
#   docker build -f ee/Dockerfile --build-arg SERVICE=analytics -t tanvo-analytics .
# SERVICE is analytics, assistant, cloud, mcp or pipeline.
ARG GO=docker.io/library/golang:1.27.2
ARG BASE=gcr.io/distroless/static-debian12:nonroot

FROM ${GO} AS build
ARG SERVICE
WORKDIR /src
COPY libs/proto libs/proto
COPY ee ee
# Each module's go.mod replaces its in-repository dependencies, so the
# build needs no go.work.
RUN --mount=type=cache,target=/root/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    test -n "${SERVICE}" && cd "ee/${SERVICE}" \
 && GOWORK=off CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/service "./cmd/tanvo-${SERVICE}"

FROM ${BASE}
COPY --from=build /out/service /usr/local/bin/service
ENTRYPOINT ["/usr/local/bin/service"]
