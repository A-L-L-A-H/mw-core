# Stage 1: Build static Go 1.27 DoodleBook binary (embedded ui/dist + SQLite WAL)
FROM golang:1.27-alpine AS builder
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY doodlebook.go ./
COPY apps ./apps
COPY hooks ./hooks
COPY migrations ./migrations
COPY ui/embed.go ./ui/embed.go
COPY ui/dist ./ui/dist
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/doodlebook ./apps/server/cmd/doodlebook

# Stage 2: Minimal non-root runtime
FROM alpine:3.21
RUN apk add --no-cache ca-certificates tzdata git wget && adduser -D -H -u 10001 doodlebook
WORKDIR /app
COPY --from=builder /out/doodlebook /usr/local/bin/doodlebook
RUN mkdir -p /pb_data && chown -R doodlebook:doodlebook /pb_data
USER 10001:10001
ENV DOODLEBOOK_SSH_ADDR=0.0.0.0:2222 \
    OIDC_AUDIENCE=mw-identity
EXPOSE 8090 2222
HEALTHCHECK --interval=30s --timeout=3s --start-period=10s --retries=3 CMD wget -qO- http://127.0.0.1:8090/healthz || exit 1
ENTRYPOINT ["/usr/local/bin/doodlebook", "serve", "--http=0.0.0.0:8090", "--dir=/pb_data"]
