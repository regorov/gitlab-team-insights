FROM golang:1.22 AS base
WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download

FROM base AS builder
COPY . .
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o /bin/server ./cmd/api

FROM base AS dev
RUN go install github.com/cosmtrek/air@v1.49.0
COPY . .
CMD ["air", "-c", "air.toml"]

FROM debian:bookworm-slim AS runtime
RUN useradd -m app
WORKDIR /home/app
COPY --from=builder /bin/server /usr/local/bin/server
EXPOSE 8080
USER app
ENV HTTP_ADDR=:8080
ENTRYPOINT ["/usr/local/bin/server"]
