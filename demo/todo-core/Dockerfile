# ---- Build stage ----
FROM golang:1.26-alpine AS builder

WORKDIR /src

# Download modules first so this layer is cached until go.mod/go.sum change.
COPY go.mod go.sum ./
RUN go mod download

COPY . .

# Static binary (no cgo); SQL migrations are embedded via go:embed.
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 \
    go build -trimpath -ldflags="-s -w" -o /out/todo-core ./cmd/server

# ---- Runtime stage ----
# distroless/static: no shell or package manager, non-root user (uid 65532).
FROM gcr.io/distroless/static-debian12:nonroot

COPY --from=builder /out/todo-core /todo-core

EXPOSE 8080
USER nonroot:nonroot

ENTRYPOINT ["/todo-core"]
