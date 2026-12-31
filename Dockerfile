# The Rubrel image (ADR 0083). Two targets, because a React theme needs Node and the other themes do not:
#
#   docker build --target rubrel       -t rubrel .          templ, Markdown and headless themes (no Node)
#   docker build --target rubrel-react -t rubrel:react .    the same, with Node 26 for a React theme
#
# Both run as a non-root user (65532) on a distroless base: no shell, no package manager, no curl. They
# write nowhere but /data (uploads in progress, and the media files when there is no bucket) and /tmp (the
# React renderer's private copy of its bundle), so the root file system can be read-only:
#
#   docker run --read-only --tmpfs /tmp --cap-drop ALL --security-opt no-new-privileges -v rubrel-data:/data ...
#
# The base images are pinned by digest: update them with the tags they came from (checked 2026-12-15).

ARG GO_IMAGE=golang:1.27-alpine@sha256:116c17d8c68fa18fe4d06e6701246279c4640780f2b45d91282fa33b3bc8e3b1
ARG NODE_IMAGE=node:26-alpine@sha256:86e5f875d14818ce8131f24a3e8936c20694140045b8f03b645e60534852424e
ARG STATIC_IMAGE=gcr.io/distroless/static-debian13:nonroot@sha256:8ce6dd87e9823c5b48dcfb2c8604714ccb351ce59607327bcc4957448da279b5
ARG NODEJS_IMAGE=gcr.io/distroless/nodejs26-debian13:nonroot@sha256:98f3e55809fbef854a14bbcfc7a83e70906ff818643b60ff1c997a1c9ff49ac9

# The admin app and the demo theme's server bundle.
FROM ${NODE_IMAGE} AS front
WORKDIR /src/admin
COPY admin/package.json admin/package-lock.json ./
RUN npm ci --no-audit --no-fund
COPY admin/ ./
# The admin reads the JSON schemas, help catalog and test data of the Go side, the theme's sources and the
# types of the view.
COPY core/ /src/core/
COPY api/ /src/api/
COPY testdata/ /src/testdata/
COPY themes/ /src/themes/
COPY design/ /src/design/
COPY sdk/ /src/sdk/
RUN npm run build && npm run build:server

# One static binary with the admin inside (ADR 0046).
FROM ${GO_IMAGE} AS build
ARG VERSION=dev
ENV CGO_ENABLED=0 GOFLAGS=-trimpath
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
COPY --from=front /src/admin/dist/ core/adminui/dist/
RUN go build -ldflags="-s -w -X github.com/rubrel/rubrel/core/version.version=${VERSION}" -o /out/rubrel ./cmd/rubrel
# The one folder the server writes to; a distroless image has no shell to make it.
RUN mkdir /out/data

FROM ${STATIC_IMAGE} AS rubrel
LABEL org.opencontainers.image.title="Rubrel" \
      org.opencontainers.image.description="Rubrel, an open-source CMS: the server, its admin and API" \
      org.opencontainers.image.source="https://github.com/Rubrel/rubrel" \
      org.opencontainers.image.licenses="MIT"
COPY --from=build /out/rubrel /app/rubrel
COPY --from=build --chown=65532:65532 /out/data /data
COPY --from=front /src/themes/demo /themes/demo
# Listening on every interface of the container; publish the port on the host as you wish. The drain delay
# is the time a load balancer needs to see /ready turn to 503 once the container is told to stop.
ENV RUBREL_HTTP_ADDR=0.0.0.0:8080 \
    RUBREL_MEDIA_DIR=/data \
    RUBREL_DRAIN_DELAY=5s \
    RUBREL_LOG_FORMAT=json
EXPOSE 8080
VOLUME /data
USER 65532:65532
# Liveness only (/health): a database that is down must not get the container restarted in a loop.
HEALTHCHECK --interval=15s --timeout=5s --start-period=30s --retries=3 CMD ["/app/rubrel", "health"]
ENTRYPOINT ["/app/rubrel"]
CMD ["serve"]

# The same, on the Node image of distroless: Node 26 is what the React renderer is built for.
FROM ${NODEJS_IMAGE} AS rubrel-react
LABEL org.opencontainers.image.title="Rubrel (React themes)" \
      org.opencontainers.image.description="Rubrel with Node 26 for themes rendered with React" \
      org.opencontainers.image.source="https://github.com/Rubrel/rubrel" \
      org.opencontainers.image.licenses="MIT"
COPY --from=build /out/rubrel /app/rubrel
COPY --from=build --chown=65532:65532 /out/data /data
COPY --from=front /src/themes/demo /themes/demo
ENV RUBREL_HTTP_ADDR=0.0.0.0:8080 \
    RUBREL_MEDIA_DIR=/data \
    RUBREL_DRAIN_DELAY=5s \
    RUBREL_LOG_FORMAT=json \
    RUBREL_NODE=/nodejs/bin/node
EXPOSE 8080
VOLUME /data
USER 65532:65532
HEALTHCHECK --interval=15s --timeout=5s --start-period=30s --retries=3 CMD ["/app/rubrel", "health"]
ENTRYPOINT ["/app/rubrel"]
CMD ["serve"]
