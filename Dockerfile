FROM golang:1.23 AS builder
WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -o /adapter ./cmd/adapter

FROM ubuntu:24.04
RUN apt-get update && \
    apt-get install -y --no-install-recommends ca-certificates curl && \
    rm -rf /var/lib/apt/lists/*

# Install Node.js LTS for CLI agents that require it
RUN curl -fsSL https://deb.nodesource.com/setup_22.x | bash - && \
    apt-get install -y nodejs && \
    rm -rf /var/lib/apt/lists/*

# Install CLI agents (uncomment as needed or build separate images per backend)
# RUN npm install -g @anthropic-ai/claude-code
# RUN npm install -g @openai/codex

COPY --from=builder /adapter /usr/local/bin/adapter
EXPOSE 8080
ENTRYPOINT ["adapter"]
