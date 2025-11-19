# Tekton GCP Logs Retriever

A Go HTTP service that implements the Tekton Dashboard External Logs API, fetching logs from Google Cloud Logging instead of Kubernetes pod logs.

## Overview

When Tekton Dashboard is configured with `--external-logs`, it makes fallback requests to an external service when pod logs are unavailable (e.g., pods deleted after completion). This service retrieves those logs from Google Cloud Logging, providing a seamless log viewing experience in Tekton Dashboard.

## Features

- Implements Tekton Dashboard External Logs API
- Fetches logs from Google Cloud Logging (GCP)
- Supports time-based filtering
- Plain text log output (one line per entry)
- Health and readiness probes
- Graceful shutdown
- Production-ready with Docker and Kubernetes manifests
- Supports multiple GCP authentication methods

## Prerequisites

- Go 1.24 or later
- Google Cloud Platform project with Cloud Logging API enabled
- GCP credentials with `logging.viewer` role or equivalent permissions
- Kubernetes cluster (for deployment)
- Tekton Pipelines installed in the cluster

## Quick Start

### Local Development

1. Set up environment variables:

```bash
export GCP_PROJECT_ID="your-project-id"
export GOOGLE_APPLICATION_CREDENTIALS="./service-account.json"
export PORT="8080"
```

2. Run the service:

```bash
go run ./cmd/server
```

3. Test the service:

```bash
# Health check
curl http://localhost:8080/health

# Readiness check
curl http://localhost:8080/ready

# Fetch logs
curl "http://localhost:8080/logs/default/my-pod-abc123/step-build"

# Fetch logs with time range
curl "http://localhost:8080/logs/default/my-pod-abc123/step-build?startTime=2025-11-19T10:00:00Z&completionTime=2025-11-19T11:00:00Z"
```

## Configuration

### Environment Variables

| Variable | Required | Default | Description |
|----------|----------|---------|-------------|
| `GCP_PROJECT_ID` | Yes | - | Google Cloud project ID |
| `PORT` | No | `8080` | HTTP server port |
| `GOOGLE_APPLICATION_CREDENTIALS` | No | - | Path to service account JSON file |
| `LOG_LEVEL` | No | `info` | Application logging level |

### Authentication Methods

The service supports multiple authentication methods in order of precedence:

1. **Service Account Key File**: Set `GOOGLE_APPLICATION_CREDENTIALS` environment variable
2. **Application Default Credentials**: For local development with `gcloud auth application-default login`
3. **GKE Workload Identity**: For in-cluster deployment (recommended for production)

## API Endpoints

### GET /logs/:namespace/:pod/:container
### GET /:namespace/:pod/:container

Retrieves logs for a specific container in a pod.

**Note**: Both routes are supported for Tekton Dashboard compatibility. The `/logs/` prefix is recommended but optional.

**Path Parameters:**
- `namespace`: Kubernetes namespace
- `pod`: Pod name (supports full or partial pod names)
- `container`: Container name

**Query Parameters (optional):**
- `startTime`: ISO 8601 timestamp (e.g., `2025-11-19T10:30:45.123Z`)
- `completionTime`: ISO 8601 timestamp

**Response:**
- Content-Type: `text/plain; charset=utf-8`
- Status: 200 OK on success, 400 for bad request, 500 for server errors

**Log Format:**
```
<timestamp> <message>
```

Logs are returned as plain text with ISO 8601 timestamps, one line per log entry, in chronological order (oldest first).

**Example Response:**
```
2025-11-19T10:30:45.123Z Starting task execution
2025-11-19T10:30:46.456Z Processing item 1
2025-11-19T10:30:47.789Z Retry attempt 2
2025-11-19T10:30:48.012Z Connection failed
```

### GET /health

Health check endpoint that always returns 200 OK if the server is running.

### GET /ready

Readiness check endpoint that returns 200 OK if the GCP Logging client is initialized.

## GCP Setup

**Note**: If you're using the Helm chart with Config Connector enabled (`gcp.configConnector.enabled=true`), these steps are automated and can be skipped. See the Helm deployment section above.

### 1. Enable Cloud Logging API

```bash
gcloud services enable logging.googleapis.com --project=YOUR_PROJECT_ID
```

### 2. Create Service Account

```bash
gcloud iam service-accounts create tekton-logs-reader \
  --description="Service account for Tekton logs retriever" \
  --display-name="Tekton Logs Reader" \
  --project=YOUR_PROJECT_ID
```

### 3. Grant Permissions

```bash
gcloud projects add-iam-policy-binding YOUR_PROJECT_ID \
  --member="serviceAccount:tekton-logs-reader@YOUR_PROJECT_ID.iam.gserviceaccount.com" \
  --role="roles/logging.viewer"
```

### 4. Create Service Account Key (for local development)

```bash
gcloud iam service-accounts keys create service-account.json \
  --iam-account=tekton-logs-reader@YOUR_PROJECT_ID.iam.gserviceaccount.com
```

## Docker Build

Build the Docker image:

```bash
docker build -t gcr.io/YOUR_PROJECT_ID/tekton-gcp-logs-retriever:latest .
```

Push to Google Container Registry:

```bash
docker push gcr.io/YOUR_PROJECT_ID/tekton-gcp-logs-retriever:latest
```

Or use Cloud Build:

```bash
gcloud builds submit --tag gcr.io/YOUR_PROJECT_ID/tekton-gcp-logs-retriever:latest
```

## Kubernetes Deployment

### Option 1: Helm Chart (Recommended)

The easiest way to deploy is using the provided Helm chart:

```bash
# Install with Helm
helm install tekton-logs-retriever ./charts/tekton-gcp-logs-retriever \
  -n tekton-pipelines \
  --set gcp.projectId=YOUR_PROJECT_ID \
  --set gcp.workloadIdentity.serviceAccountEmail=tekton-logs-reader@YOUR_PROJECT_ID.iam.gserviceaccount.com \
  --set image.repository=gcr.io/YOUR_PROJECT_ID/tekton-gcp-logs-retriever

# Or create a custom values file
cat > my-values.yaml <<EOF
gcp:
  projectId: "YOUR_PROJECT_ID"
  workloadIdentity:
    enabled: true
    serviceAccountEmail: "tekton-logs-reader@YOUR_PROJECT_ID.iam.gserviceaccount.com"

image:
  repository: gcr.io/YOUR_PROJECT_ID/tekton-gcp-logs-retriever
  tag: "latest"
EOF

helm install tekton-logs-retriever ./charts/tekton-gcp-logs-retriever \
  -n tekton-pipelines \
  -f my-values.yaml
```

**Automated GCP Setup with Config Connector (Optional)**

If you have [Config Connector](https://cloud.google.com/config-connector/docs/overview) installed in your cluster, the Helm chart can automatically create and configure the GCP service account:

```bash
# Enable Config Connector to automate GCP resource provisioning
helm install tekton-logs-retriever ./charts/tekton-gcp-logs-retriever \
  -n tekton-pipelines \
  --set gcp.projectId=YOUR_PROJECT_ID \
  --set gcp.configConnector.enabled=true \
  --set image.repository=gcr.io/YOUR_PROJECT_ID/tekton-gcp-logs-retriever
```

This automatically creates:
- GCP IAM service account
- IAM role bindings (logging.viewer)
- Workload Identity binding

With Config Connector enabled, you can skip the manual GCP setup steps below.

See [charts/tekton-gcp-logs-retriever/README.md](charts/tekton-gcp-logs-retriever/README.md) for full Helm chart documentation.

### Option 2: Manual Deployment with kubectl

### 1. Set Up Workload Identity (GKE)

Bind the Kubernetes service account to the GCP service account:

```bash
gcloud iam service-accounts add-iam-policy-binding \
  tekton-logs-reader@YOUR_PROJECT_ID.iam.gserviceaccount.com \
  --role roles/iam.workloadIdentityUser \
  --member "serviceAccount:YOUR_PROJECT_ID.svc.id.goog[tekton-pipelines/tekton-logs-reader]"
```

### 2. Update Kubernetes Manifests

Edit [deployments/kubernetes/deployment.yaml](deployments/kubernetes/deployment.yaml) and replace `PROJECT_ID` with your actual GCP project ID.

### 3. Deploy to Kubernetes

```bash
kubectl apply -f deployments/kubernetes/deployment.yaml
kubectl apply -f deployments/kubernetes/service.yaml
```

### 4. Verify Deployment

```bash
kubectl get pods -n tekton-pipelines -l app=tekton-gcp-logs-retriever
kubectl logs -n tekton-pipelines -l app=tekton-gcp-logs-retriever
```

## Tekton Dashboard Integration

Configure Tekton Dashboard to use this service as the external logs provider:

### Option 1: Update Deployment

```bash
kubectl set env deployment/tekton-dashboard \
  -n tekton-pipelines \
  --external-logs=http://tekton-gcp-logs-retriever:8080/logs
```

### Option 2: Modify Deployment Manifest

Add the following argument to the Tekton Dashboard deployment:

```yaml
spec:
  template:
    spec:
      containers:
      - name: tekton-dashboard
        args:
        - --external-logs=http://tekton-gcp-logs-retriever:8080/logs
```

Then apply the changes:

```bash
kubectl apply -f your-tekton-dashboard-deployment.yaml
```

### Verify Integration

1. Open Tekton Dashboard in your browser
2. Navigate to a completed PipelineRun or TaskRun
3. Click on a step to view logs
4. If the pod has been deleted, the dashboard will fetch logs from this service

## Troubleshooting

### Logs Not Appearing

**Problem**: Service returns "No logs found for the specified criteria"

**Solutions**:
- Verify the pod name, namespace, and container name are correct
- Check that logs exist in Google Cloud Logging for the specified resource
- Ensure the time range (if provided) includes the pod's runtime
- Verify GCP service account has `logging.viewer` permissions

### Authentication Errors

**Problem**: "Failed to create GCP Logging client" error

**Solutions**:
- Verify `GCP_PROJECT_ID` environment variable is set correctly
- For local development, ensure `GOOGLE_APPLICATION_CREDENTIALS` points to a valid service account key
- For GKE, verify Workload Identity is configured correctly
- Check that the service account has the required permissions

### Rate Limit Errors

**Problem**: "Quota exceeded for quota metric 'Read requests'" error

**Solutions**:
- The service has built-in caching (5-minute TTL) and automatic retry with exponential backoff
- Wait a few seconds and retry - cached results will be returned instantly
- For persistent issues:
  - Request a quota increase: [GCP Quota Increase](https://cloud.google.com/docs/quotas/help/request_increase)
  - Increase cache TTL in `internal/gcplog/client.go` (modify `cacheTTL` constant)
  - Reduce query frequency from Tekton Dashboard
- Check current quota usage in GCP Console → IAM & Admin → Quotas

### Service Not Ready

**Problem**: `/ready` endpoint returns 503

**Solutions**:
- Check logs for GCP Logging client initialization errors
- Verify network connectivity to Google Cloud APIs
- Ensure credentials are valid and not expired

## Development

### Project Structure

This project follows the [golang-standards/project-layout](https://github.com/golang-standards/project-layout):

```
tekton-gcp-logs-retriever/
├── cmd/
│   └── server/
│       └── main.go              # Application entry point
├── internal/
│   ├── formatter/
│   │   └── formatter.go         # Log entry formatting logic
│   ├── gcplog/
│   │   └── client.go            # GCP Logging client wrapper
│   └── handlers/
│       └── logs.go              # HTTP handlers
├── deployments/
│   └── kubernetes/
│       ├── deployment.yaml      # Kubernetes deployment manifest
│       └── service.yaml         # Kubernetes service manifest
├── go.mod                       # Go module dependencies
├── go.sum                       # Dependency checksums
├── Dockerfile                   # Container image definition
├── README.md                    # User documentation
└── .gitignore                   # Git ignore rules
```

### Building from Source

```bash
# Clone the repository
git clone https://github.com/jimdaga/tekton-gcp-logs-retriever.git
cd tekton-gcp-logs-retriever

# Download dependencies
go mod download

# Build
go build -o tekton-gcp-logs-retriever ./cmd/server

# Run
./tekton-gcp-logs-retriever
```

### Running Tests

```bash
# Run all tests
go test ./...

# Run tests with coverage
go test -cover ./...

# Run tests with verbose output
go test -v ./...
```

## Security Considerations

1. **Credentials**: Never commit service account keys to version control
2. **Authentication**: Use Workload Identity in production, not service account keys
3. **Permissions**: Grant minimal required permissions (`logging.viewer`)
4. **Network**: Deploy service in the same cluster as Tekton Dashboard
5. **Rate Limiting**: Monitor API usage to avoid quota exhaustion

## Performance Optimization

### Built-in Features

- **In-memory caching**: 10-minute TTL reduces GCP API calls for repeated queries
- **Automatic retry**: Exponential backoff (3s, 7s, 15s) for rate limit errors
- **Maximum 1,000 log entries** per request (optimized to minimize API calls while covering typical Tekton logs)
- **30-second timeout** on log queries
- **Readiness and liveness probes** for health monitoring
- **Resource limits** configured in Kubernetes deployment

### GCP Logging Quotas

The service is optimized to work within GCP's default quotas:
- **Read requests**: 60 per minute per project (default)
- **Caching**: Reduces repeated queries by up to 95%
- **Retry logic**: Handles temporary rate limit errors automatically
- **Batch optimization**: Fetches logs efficiently to minimize API calls

### Managing Rate Limits

If you hit rate limits:
1. **Wait and retry**: Subsequent requests within 10 minutes are served from cache instantly
2. **Request quota increase**: [GCP Quota Increase](https://cloud.google.com/docs/quotas/help/request_increase)
3. **Adjust limits**: Modify constants in `internal/gcplog/client.go`:
   - `cacheTTL`: Increase cache duration (default: 10 minutes)
   - `maxLogEntries`: Reduce max entries per request (default: 1,000)
4. **Monitor usage**: Check GCP Console → IAM & Admin → Quotas

**Note**: Most Tekton task logs are under 1,000 lines. If you regularly exceed this, increase `maxLogEntries` or filter by time range.

## Contributing

Contributions are welcome! Please follow these guidelines:

1. Fork the repository
2. Create a feature branch
3. Make your changes
4. Add tests for new functionality
5. Ensure all tests pass
6. Submit a pull request

## License

MIT License - see LICENSE file for details

## References

- [Tekton Dashboard External Logs Documentation](https://github.com/tektoncd/dashboard/blob/main/docs/logs.md)
- [Google Cloud Logging Go SDK](https://cloud.google.com/logging/docs/reference/libraries#client-libraries-install-go)
- [Google Cloud Logging Filter Syntax](https://cloud.google.com/logging/docs/view/logging-query-language)
- [GKE Workload Identity](https://cloud.google.com/kubernetes-engine/docs/how-to/workload-identity)

## Support

For issues and questions:
- GitHub Issues: [https://github.com/jimdaga/tekton-gcp-logs-retriever/issues](https://github.com/jimdaga/tekton-gcp-logs-retriever/issues)
- Tekton Slack: [https://tektoncd.slack.com](https://tektoncd.slack.com)
