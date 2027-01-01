# syntax=docker/dockerfile:1

FROM --platform=$BUILDPLATFORM node:24-alpine AS web
WORKDIR /web
ENV NEXT_TELEMETRY_DISABLED=1
COPY web/package.json web/package-lock.json ./
RUN npm ci --no-audit --no-fund
COPY web/ ./
RUN npm run build

FROM --platform=$BUILDPLATFORM golang:1.26-alpine AS go
WORKDIR /src
ENV CGO_ENABLED=0 GOOS=linux
COPY go.mod go.sum ./
RUN go mod download
COPY cmd cmd
COPY internal internal
ARG VERSION=1.0.0
ARG TARGETARCH
ARG TARGETVARIANT
# The server offers agents for every architecture, whatever it runs on itself.
RUN set -eu; flags="-s -w -X main.version=$VERSION"; mkdir -p /out/agent; \
    GOARCH=amd64 go build -trimpath -ldflags "$flags" -o /out/agent/nodepulse-agent-linux-amd64 ./cmd/agent; \
    GOARCH=arm64 go build -trimpath -ldflags "$flags" -o /out/agent/nodepulse-agent-linux-arm64 ./cmd/agent; \
    GOARCH=arm GOARM=7 go build -trimpath -ldflags "$flags" -o /out/agent/nodepulse-agent-linux-armv7 ./cmd/agent; \
    GOARCH=$TARGETARCH GOARM=7 go build -trimpath -ldflags "$flags" -o /out/nodepulse ./cmd/server; \
    if [ "$TARGETARCH" = arm ]; then cp /out/agent/nodepulse-agent-linux-armv7 /out/nodepulse-agent; \
    else cp "/out/agent/nodepulse-agent-linux-$TARGETARCH" /out/nodepulse-agent; fi

FROM alpine:3.22 AS agent
LABEL nodepulse.role=agent
COPY --from=go /out/nodepulse-agent /usr/local/bin/nodepulse-agent
ENTRYPOINT ["nodepulse-agent"]

FROM alpine:3.22 AS server
LABEL nodepulse.role=server
RUN adduser -D -H -u 10001 nodepulse && mkdir -p /data /run/nodepulse && chown nodepulse /data /run/nodepulse
COPY --from=go /out/nodepulse /usr/local/bin/nodepulse
COPY --from=go /out/agent /app/agent
COPY --chmod=0644 deploy/install.sh /app/agent/install.sh
COPY --from=web /web/out /app/web
ENV NODEPULSE_WEB_DIR=/app/web NODEPULSE_AGENT_DIR=/app/agent DATABASE_URL=/data/nodepulse.db
USER nodepulse
VOLUME /data
EXPOSE 8080
HEALTHCHECK --interval=15s --timeout=4s --start-period=10s --start-interval=1s CMD ["nodepulse", "-healthcheck"]
ENTRYPOINT ["nodepulse"]
