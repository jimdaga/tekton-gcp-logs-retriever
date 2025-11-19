# Build stage
FROM golang:1.24 as builder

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
FROM alpine:latest

# Add CA certificates for HTTPS requests to GCP
RUN apk --no-cache add ca-certificates

# Create non-root user
RUN addgroup -g 65532 -S nonroot && adduser -u 65532 -S nonroot -G nonroot

# Copy binary from builder
COPY --from=builder /tekton-gcp-logs-retriever /

# Expose port
EXPOSE 8080

# Run as non-root user
USER nonroot:nonroot

# Set entrypoint
ENTRYPOINT ["/tekton-gcp-logs-retriever"]
