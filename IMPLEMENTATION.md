# Tekton GCP Logs Retriever - Implementation Specification

## Project Overview

Build a Go HTTP service that implements the Tekton Dashboard External Logs API, fetching logs from Google Cloud Logging instead of Kubernetes pod logs.

### Purpose

When Tekton Dashboard is configured with `--external-logs`, it makes fallback requests to an external service when pod logs are unavailable (e.g., pods deleted after completion). This service retrieves those logs from Google Cloud Logging.

## Technical Requirements

### API Contract

**Endpoint:** `GET /logs/:namespace/:pod/:container`

**Query Parameters (optional):**
- `startTime`: ISO 8601 timestamp (e.g., `2025-11-19T10:30:45.123Z`)
- `completionTime`: ISO 8601 timestamp

**Expected Response:**
- Content-Type: `text/plain; charset=utf-8`
- Body: Plain text with newline-separated log entries
- Status: 200 OK on success, 500 on error

**Enhanced Log Format (optional but recommended):**
```
<timestamp> ::<level>::<message>
```

Where:
- `timestamp`: ISO 8601 format
- `level`: one of `debug`, `info`, `warning`, `error`, `notice`, `trace`
- `message`: log content

**Example Response:**
```
2025-11-19T10:30:45.123Z ::info::Starting task execution
2025-11-19T10:30:46.456Z ::debug::Processing item 1
2025-11-19T10:30:47.789Z ::warning::Retry attempt 2
2025-11-19T10:30:48.012Z ::error::Connection failed
```

### Google Cloud Logging Integration

**Standard GKE Log Structure:**
```
resource.type="k8s_container"
resource.labels.namespace_name="<namespace>"
resource.labels.pod_name="<pod>"
resource.labels.container_name="<container>"
```

**Required IAM Permissions:**
- `logging.logEntries.list`
- `logging.logs.list`
- Or predefined role: `roles/logging.viewer`

### Authentication

Support multiple authentication methods:
1. **Service Account Key** (via `GOOGLE_APPLICATION_CREDENTIALS`)
2. **Application Default Credentials** (for local development)
3. **GKE Workload Identity** (for in-cluster deployment)

## Project Structure

```
tekton-gcp-logs-retriever/
├── main.go                 # Entry point, HTTP server setup
├── handler.go              # HTTP handlers for logs endpoint
├── gcplogging.go          # Google Cloud Logging client and queries
├── formatter.go           # Log entry formatting logic
├── go.mod                 # Go module dependencies
├── go.sum                 # Dependency checksums
├── Dockerfile             # Container image definition
├── README.md              # User documentation
├── .gitignore             # Git ignore rules
└── k8s/
    ├── deployment.yaml    # Kubernetes deployment manifest
    └── service.yaml       # Kubernetes service manifest
```

## Implementation Details

### main.go

**Responsibilities:**
- Parse environment variables
- Initialize Google Cloud Logging client
- Set up HTTP router with gorilla/mux
- Register route handlers
- Start HTTP server

**Environment Variables:**
- `GCP_PROJECT_ID` (required): Google Cloud project ID
- `PORT` (optional, default: 8080): HTTP server port
- `GOOGLE_APPLICATION_CREDENTIALS` (optional): Path to service account JSON
- `LOG_LEVEL` (optional, default: info): Application logging level

**Routes:**
- `GET /logs/{namespace}/{pod}/{container}` → logs handler
- `GET /health` → health check (returns 200 OK)
- `GET /ready` → readiness check (returns 200 OK)

**Error Handling:**
- Log startup errors to stderr
- Exit with non-zero code on fatal errors
- Graceful shutdown on SIGTERM/SIGINT

### handler.go

**LogsHandler struct:**
```go
type LogsHandler struct {
    projectID string
    client    *logadmin.Client
    logger    *log.Logger
}
```

**GetLogs method:**
1. Extract URL path parameters: namespace, pod, container
2. Extract query parameters: startTime, completionTime
3. Validate input (non-empty namespace, pod, container)
4. Build Google Cloud Logging filter
5. Query logs via gcplogging module
6. Set Content-Type header to `text/plain; charset=utf-8`
7. Write logs line-by-line to response
8. Handle errors with appropriate HTTP status codes

**Response Behavior:**
- If no logs found: return 200 with message "No logs found for the specified criteria\n"
- On query error: return 500 with error message
- On success: stream logs in chronological order (oldest first)

### gcplogging.go

**Functions:**

**buildLogFilter(namespace, pod, container, startTime, completionTime string) string**
- Build GCP Logging filter string
- Include resource type and labels for k8s_container
- Add timestamp filters if startTime/completionTime provided
- Parse ISO 8601 timestamps using `time.Parse(time.RFC3339, ...)`
- Return multi-line filter string

**queryLogs(ctx context.Context, client *logadmin.Client, filter string) ([]*logging.Entry, error)**
- Create log entry iterator with filter
- Use `logadmin.NewestFirst()` for efficiency (reverse later)
- Iterate through entries until `iterator.Done`
- Collect all entries into slice
- Reverse slice for chronological order (oldest first)
- Return entries or error
- Consider adding max entry limit (e.g., 10,000) for safety

**Note:** The filter syntax must match Google Cloud Logging filter language. Time filters use `timestamp>=` and `timestamp<=` operators.

### formatter.go

**Functions:**

**formatLogEntry(entry *logging.Entry) string**
- Extract timestamp: `entry.Timestamp.Format(time.RFC3339)`
- Map severity: `severityToLevel(entry.Severity)`
- Extract message from payload (handle string and structured types)
- Format as: `timestamp ::level::message`
- If no severity, format as: `timestamp message`

**severityToLevel(severity logging.Severity) string**
- Map GCP severities to Tekton Dashboard levels:
  - `logging.Debug` → "debug"
  - `logging.Info`, `logging.Notice` → "info"
  - `logging.Warning` → "warning"
  - `logging.Error`, `logging.Critical`, `logging.Alert`, `logging.Emergency` → "error"
  - Default → "" (no level prefix)

**extractMessage(payload interface{}) string**
- Handle `string` type: return as-is
- Handle structured payloads: convert to JSON or formatted string
- Handle special fields like `jsonPayload.message`, `textPayload`
- Fallback: `fmt.Sprintf("%v", payload)`

## Dependencies

**go.mod:**
```go
module github.com/jimdaga/tekton-gcp-logs-retriever

go 1.21

require (
    cloud.google.com/go/logging v1.9.0
    github.com/gorilla/mux v1.8.1
    google.golang.org/api v0.162.0
)
```

**Key libraries:**
- `cloud.google.com/go/logging` - Google Cloud Logging SDK
- `github.com/gorilla/mux` - HTTP router with path variables
- `google.golang.org/api/iterator` - Iterator utilities

## Configuration

### Local Development

```bash
export GCP_PROJECT_ID="your-project-id"
export GOOGLE_APPLICATION_CREDENTIALS="./service-account.json"
export PORT="8080"
go run *.go
```

### Docker Build

```dockerfile
FROM golang:1.21 as builder
WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -o /tekton-gcp-logs-retriever

FROM gcr.io/distroless/base-debian12
COPY --from=builder /tekton-gcp-logs-retriever /
EXPOSE 8080
ENTRYPOINT ["/tekton-gcp-logs-retriever"]
```

### Kubernetes Deployment

**deployment.yaml:**
- Use Workload Identity annotation for GKE
- Set `GCP_PROJECT_ID` environment variable
- Configure resource limits (e.g., 256Mi memory, 200m CPU)
- Add liveness and readiness probes pointing to `/health` and `/ready`
- Use minimal security context (non-root user)

**service.yaml:**
- Type: ClusterIP (internal service)
- Port: 8080
- Selector matches deployment labels

**Workload Identity Setup:**
```yaml
serviceAccountName: tekton-logs-reader
annotations:
  iam.gke.io/gcp-service-account: tekton-logs-reader@PROJECT_ID.iam.gserviceaccount.com
```

## Testing

### Unit Tests

Create `handler_test.go`, `formatter_test.go`:
- Test URL parameter extraction
- Test filter building with various time combinations
- Test log formatting with different severities
- Test error handling

### Integration Test

Create `integration_test.go`:
- Test end-to-end log retrieval (requires GCP credentials)
- Mock Google Cloud Logging client for offline tests
- Test various query scenarios

### Manual Testing

```bash
# Start service
go run *.go

# Test basic request
curl "http://localhost:8080/logs/default/my-pod-abc123/step-build"

# Test with time range
curl "http://localhost:8080/logs/default/my-pod-abc123/step-build?startTime=2025-11-19T10:00:00Z&completionTime=2025-11-19T11:00:00Z"

# Test health endpoint
curl "http://localhost:8080/health"
```

## Security Considerations

1. **Input Validation:**
   - Validate namespace, pod, container are non-empty
   - Sanitize inputs to prevent log injection attacks
   - Limit query result size to prevent memory exhaustion

2. **Authentication:**
   - Never log service account credentials
   - Use Workload Identity in production
   - Rotate service account keys regularly

3. **Authorization:**
   - Ensure service account has minimal required permissions
   - Consider adding API key or mTLS for endpoint protection

4. **Rate Limiting:**
   - Consider adding rate limiting for production use
   - Prevent abuse of Google Cloud Logging API

## Tekton Dashboard Integration

Configure Tekton Dashboard to use this service:

```bash
kubectl set env deployment/tekton-dashboard \
  -n tekton-pipelines \
  --external-logs=http://tekton-gcp-logs-retriever:8080/logs
```

Or in the deployment manifest:
```yaml
args:
  - --external-logs=http://tekton-gcp-logs-retriever:8080/logs
```

## Error Handling Requirements

**HTTP Error Responses:**
- 400 Bad Request: Invalid parameters (missing namespace, pod, or container)
- 500 Internal Server Error: GCP API errors, query failures
- 503 Service Unavailable: GCP Logging client not initialized

**Logging:**
- Log all requests with namespace/pod/container
- Log errors with full context
- Use structured logging (JSON format) for production

**Graceful Degradation:**
- Return helpful error messages in plain text
- Don't expose internal implementation details in errors
- Include request ID in logs for debugging

## Performance Optimization

**Recommendations:**
1. Add caching layer for recently queried logs (e.g., 5-minute TTL)
2. Implement streaming response for large log sets
3. Set reasonable limits on log entry count (e.g., 10,000 max)
4. Use connection pooling for GCP Logging client
5. Add request timeout (e.g., 30 seconds)

## Monitoring and Observability

**Metrics to Track:**
- Request count by namespace
- Request duration histogram
- Error rate by status code
- GCP API call count and latency
- Cache hit/miss ratio (if implemented)

**Health Checks:**
- `/health` - Always returns 200 if server is running
- `/ready` - Returns 200 if GCP Logging client is initialized

**Logging Best Practices:**
- Log request start/completion with duration
- Log GCP filter queries for debugging
- Log cache hits/misses (if applicable)
- Use log levels appropriately (debug, info, warn, error)

## README.md Content Requirements

The README should include:
1. Project description and purpose
2. Quick start guide
3. Configuration options
4. Authentication setup instructions
5. Deployment to Kubernetes
6. Tekton Dashboard integration steps
7. Troubleshooting guide
8. Contributing guidelines
9. License information

## Additional Features (Optional)

Consider implementing these enhancements:
1. **Metrics endpoint** (`/metrics`) for Prometheus scraping
2. **Request tracing** with OpenTelemetry
3. **Log streaming** with Server-Sent Events (SSE)
4. **Multiple project support** via query parameter
5. **Custom log format** configuration via environment variable
6. **Log aggregation** across multiple containers
7. **Compression** for large log responses

## Implementation Checklist

- [ ] Create project directory structure
- [ ] Initialize Go module
- [ ] Implement main.go with HTTP server
- [ ] Implement handler.go with request handling
- [ ] Implement gcplogging.go with GCP integration
- [ ] Implement formatter.go with log formatting
- [ ] Add unit tests
- [ ] Add integration tests
- [ ] Create Dockerfile
- [ ] Create Kubernetes manifests
- [ ] Write README.md
- [ ] Add .gitignore
- [ ] Test locally with real GCP project
- [ ] Test in Kubernetes cluster
- [ ] Verify Tekton Dashboard integration
- [ ] Document deployment process
- [ ] Set up CI/CD (optional)

## Example Filter Output

For namespace=`tekton-pipelines`, pod=`my-task-run-pod-abc123`, container=`step-build`:

```
resource.type="k8s_container"
resource.labels.namespace_name="tekton-pipelines"
resource.labels.pod_name="my-task-run-pod-abc123"
resource.labels.container_name="step-build"
timestamp>="2025-11-19T10:00:00Z"
timestamp<="2025-11-19T11:00:00Z"
```

## References

- [Tekton Dashboard External Logs Documentation](https://github.com/tektoncd/dashboard/blob/main/docs/logs.md)
- [Google Cloud Logging Go SDK](https://cloud.google.com/logging/docs/reference/libraries#client-libraries-install-go)
- [Google Cloud Logging Filter Syntax](https://cloud.google.com/logging/docs/view/logging-query-language)
- [GKE Workload Identity](https://cloud.google.com/kubernetes-engine/docs/how-to/workload-identity)

## Success Criteria

The implementation is successful when:
1. Service starts without errors with valid GCP credentials
2. `/health` and `/ready` endpoints return 200 OK
3. Logs endpoint returns plain text logs from Google Cloud Logging
4. Logs are formatted with timestamps and severity levels
5. Time range filtering works correctly
6. Tekton Dashboard can successfully fetch logs via this service
7. Service handles errors gracefully with appropriate HTTP status codes
8. Docker image builds and runs successfully
9. Service deploys to Kubernetes and integrates with Tekton Dashboard
10. All unit and integration tests pass
