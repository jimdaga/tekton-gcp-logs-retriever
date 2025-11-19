# Build stage
FROM golang:1.21 as builder

WORKDIR /app

# Copy dependency files
COPY go.mod go.sum ./

# Download dependencies
RUN go mod download

# Copy source code
COPY cmd/ ./cmd/
COPY internal/ ./internal/

# Build the application
RUN CGO_ENABLED=0 GOOS=linux go build -o /tekton-gcp-logs-retriever ./cmd/server

# Runtime stage
FROM gcr.io/distroless/base-debian12

# Copy binary from builder
COPY --from=builder /tekton-gcp-logs-retriever /

# Expose port
EXPOSE 8080

# Run as non-root user
USER nonroot:nonroot

# Set entrypoint
ENTRYPOINT ["/tekton-gcp-logs-retriever"]
