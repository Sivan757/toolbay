# syntax=docker/dockerfile:1

FROM --platform=$BUILDPLATFORM node:22-alpine AS web-builder
WORKDIR /src

COPY web/package.json web/package-lock.json* ./web/
RUN cd web && npm ci

COPY web ./web
RUN mkdir -p internal/webui/dist && cd web && npm run build

COPY cli ./cli
COPY skills/toolbay/SKILL.md ./skills/toolbay/SKILL.md
RUN mkdir -p cli/skills/toolbay internal/skills \
    && cp skills/toolbay/SKILL.md cli/skills/toolbay/SKILL.md \
    && cp skills/toolbay/SKILL.md internal/skills/SKILL.md \
    && TARBALL_NAME="$(cd cli && npm pack --silent --pack-destination /tmp)" \
    && cp "/tmp/${TARBALL_NAME}" internal/skills/toolbay-cli.tgz \
    && rm -f "/tmp/${TARBALL_NAME}"

FROM --platform=$BUILDPLATFORM golang:1.26-alpine AS go-builder
WORKDIR /src

ARG TARGETOS
ARG TARGETARCH
ARG VERSION=dev

ENV GOTOOLCHAIN=auto \
    CGO_ENABLED=0

COPY go.mod go.sum ./
RUN go mod download

COPY . .
COPY --from=web-builder /src/internal/webui/dist ./internal/webui/dist
COPY --from=web-builder /src/internal/skills/SKILL.md ./internal/skills/SKILL.md
COPY --from=web-builder /src/internal/skills/toolbay-cli.tgz ./internal/skills/toolbay-cli.tgz

RUN GOOS="${TARGETOS:-linux}" GOARCH="${TARGETARCH:-amd64}" \
    go build -trimpath -ldflags="-s -w -X github.com/Sivan757/toolbay/internal/config.AppVersion=${VERSION}" \
    -o /out/toolbay ./cmd/toolbay

FROM alpine:3.21

RUN apk add --no-cache ca-certificates tzdata wget \
    && mkdir -p /pb_data \
    && chmod 0755 /pb_data

WORKDIR /app
COPY --from=go-builder /out/toolbay /app/toolbay
RUN ln -sf /app/toolbay /usr/local/bin/toolbay

ENV TOOLBAY_PORT=6080 \
    TOOLBAY_SANDBOX_PORT=6081 \
    TOOLBAY_DATA_DIR=/pb_data

EXPOSE 6080 6081

VOLUME ["/pb_data"]

HEALTHCHECK --interval=15s --timeout=5s --start-period=10s --retries=3 \
    CMD wget -qO- "http://127.0.0.1:${TOOLBAY_PORT:-6080}/api/toolbay/health" >/dev/null || exit 1

ENTRYPOINT ["/app/toolbay"]
