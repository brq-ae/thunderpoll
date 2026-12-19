FROM --platform=$BUILDPLATFORM node:26.15.1-alpine AS web
WORKDIR /src/web
COPY web/package.json web/package-lock.json ./
RUN npm ci --ignore-scripts
COPY web/ ./
RUN npm run build

FROM --platform=$BUILDPLATFORM golang:1.27.5-alpine AS app
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd/ cmd/
COPY internal/ internal/
COPY web/embed.go web/
COPY --from=web /src/web/dist web/dist
ARG VERSION=dev TARGETOS TARGETARCH
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath -ldflags "-s -w -X main.version=$VERSION" -o /thunderpoll ./cmd/thunderpoll

FROM scratch
COPY --from=app /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/
COPY --from=app /thunderpoll /thunderpoll
COPY LICENSE /LICENSE
ENV THUNDERPOLL_CONTAINER=1 DATA_DIR=/data
EXPOSE 12103
HEALTHCHECK --interval=30s --timeout=5s --start-period=10s CMD ["/thunderpoll", "healthcheck"]
# Starts as root only to take ownership of /data, then switches to an ordinary user.
ENTRYPOINT ["/thunderpoll"]
