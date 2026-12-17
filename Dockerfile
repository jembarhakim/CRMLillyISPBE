FROM golang:1.22-alpine AS build

WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY cmd ./cmd
COPY internal ./internal
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/myapp ./cmd/myapp \
    && CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/worker ./cmd/worker

FROM alpine:3.22

RUN apk --no-cache add ca-certificates \
    && addgroup -S app \
    && adduser -S -G app app \
    && mkdir -p /app/uploads /app/public/uploads \
    && chown -R app:app /app

WORKDIR /app
COPY --from=build --chown=app:app /out/myapp ./myapp
COPY --from=build --chown=app:app /out/worker ./worker
COPY --chown=app:app public/ ./public/

USER app

EXPOSE 3001
HEALTHCHECK --interval=5s --timeout=3s --start-period=15s --retries=3 \
    CMD wget -qO- http://127.0.0.1:3001/api/health >/dev/null 2>&1 || exit 1
CMD ["./myapp"]
