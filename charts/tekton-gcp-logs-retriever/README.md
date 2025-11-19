# Tekton GCP Logs Retriever Helm Chart

This Helm chart deploys the Tekton GCP Logs Retriever service to Kubernetes.

## Prerequisites

- Kubernetes 1.19+
- Helm 3.0+
- GCP project with Cloud Logging API enabled
- (Optional) GKE cluster with Workload Identity enabled
- (Optional) [Config Connector](https://cloud.google.com/config-connector/docs/overview) installed for automated GCP resource provisioning

## Installation Options

This chart supports two deployment approaches:

1. **Manual GCP Setup** (default): You manually create the GCP service account and configure IAM
2. **Config Connector** (automated): Chart automatically creates all required GCP resources

## Installing the Chart

### 1. Update Values

Edit `values.yaml` or create your own values file:

```yaml
gcp:
  projectId: "your-gcp-project-id"
  workloadIdentity:
    enabled: true
    serviceAccountEmail: "tekton-logs-reader@your-gcp-project-id.iam.gserviceaccount.com"

image:
  repository: gcr.io/your-gcp-project-id/tekton-gcp-logs-retriever
  tag: "latest"
```

### 2. Install the Chart

```bash
# Using default values.yaml
helm install tekton-logs-retriever ./charts/tekton-gcp-logs-retriever -n tekton-pipelines

# Using custom values
helm install tekton-logs-retriever ./charts/tekton-gcp-logs-retriever \
  -n tekton-pipelines \
  --set gcp.projectId=your-project-id \
  --set gcp.workloadIdentity.serviceAccountEmail=tekton-logs-reader@your-project-id.iam.gserviceaccount.com \
  --set image.repository=gcr.io/your-project-id/tekton-gcp-logs-retriever

# Or with a custom values file
helm install tekton-logs-retriever ./charts/tekton-gcp-logs-retriever \
  -n tekton-pipelines \
  -f my-values.yaml
```

### 3. Configure Workload Identity (GKE)

```bash
gcloud iam service-accounts add-iam-policy-binding \
  tekton-logs-reader@YOUR_PROJECT_ID.iam.gserviceaccount.com \
  --role roles/iam.workloadIdentityUser \
  --member "serviceAccount:YOUR_PROJECT_ID.svc.id.goog[tekton-pipelines/tekton-logs-reader]"
```

### 4. Configure Tekton Dashboard

```bash
kubectl set env deployment/tekton-dashboard \
  -n tekton-pipelines \
  --external-logs=http://tekton-logs-retriever-tekton-gcp-logs-retriever.tekton-pipelines.svc.cluster.local:8080/logs
```

## Using Config Connector (Automated GCP Setup)

[Config Connector](https://cloud.google.com/config-connector/docs/overview) allows you to manage GCP resources as Kubernetes custom resources. When enabled, this chart automatically creates:

- GCP IAM Service Account
- IAM role bindings (logging.viewer)
- Workload Identity binding between K8s and GCP service accounts

### Prerequisites

1. **Config Connector installed** in your cluster:

```bash
# Check if Config Connector is installed
kubectl get crds | grep cnrm

# You should see CRDs like:
# iamserviceaccounts.iam.cnrm.cloud.google.com
# iampolicymembers.iam.cnrm.cloud.google.com
# iampolicies.iam.cnrm.cloud.google.com
```

2. **Config Connector namespace configured** with proper annotations:

```bash
# Verify your namespace has the Config Connector annotation
kubectl get namespace tekton-pipelines -o yaml | grep cnrm.cloud.google.com/project-id

# If not present, add it:
kubectl annotate namespace tekton-pipelines \
  cnrm.cloud.google.com/project-id=YOUR_PROJECT_ID
```

### Installation with Config Connector

Create a custom values file with Config Connector enabled:

```yaml
# values-config-connector.yaml
gcp:
  projectId: "my-gcp-project"
  workloadIdentity:
    enabled: true
    serviceAccountEmail: "tekton-logs-reader@my-gcp-project.iam.gserviceaccount.com"
  configConnector:
    enabled: true
    serviceAccountName: "tekton-logs-reader"
    serviceAccountDisplayName: "Tekton Logs Reader"
    iamRoles:
      - "roles/logging.viewer"

image:
  repository: gcr.io/my-gcp-project/tekton-gcp-logs-retriever
  tag: "latest"
```

Install the chart:

```bash
helm install tekton-logs-retriever ./charts/tekton-gcp-logs-retriever \
  -n tekton-pipelines \
  -f values-config-connector.yaml
```

### What Gets Created

When `gcp.configConnector.enabled: true`, the chart creates:

1. **IAMServiceAccount** (`config-connector-serviceaccount.yaml`):
   - Creates the GCP service account in your project
   - Name: Value from `gcp.configConnector.serviceAccountName`

2. **IAMPolicyMember** (`config-connector-iam-policy.yaml`):
   - Grants IAM roles to the service account
   - Roles: Values from `gcp.configConnector.iamRoles` array
   - Default: `roles/logging.viewer`

3. **IAMPolicy** (`config-connector-workload-identity.yaml`):
   - Binds the GCP service account to the Kubernetes service account
   - Only created when both `configConnector.enabled` and `workloadIdentity.enabled` are true
   - Grants `roles/iam.workloadIdentityUser` permission

### Verification

Check that Config Connector resources were created:

```bash
# Check IAM Service Account
kubectl get iamserviceaccount -n tekton-pipelines

# Check IAM Policy Member (role bindings)
kubectl get iampolicymember -n tekton-pipelines

# Check Workload Identity binding
kubectl get iampolicy -n tekton-pipelines

# View detailed status of any resource
kubectl describe iamserviceaccount tekton-logs-reader -n tekton-pipelines
```

Verify the GCP service account was created:

```bash
gcloud iam service-accounts list --project=YOUR_PROJECT_ID | grep tekton-logs-reader
```

Check IAM permissions:

```bash
gcloud projects get-iam-policy YOUR_PROJECT_ID \
  --flatten="bindings[].members" \
  --filter="bindings.members:serviceAccount:tekton-logs-reader@YOUR_PROJECT_ID.iam.gserviceaccount.com"
```

### Troubleshooting Config Connector

**Resources not being created:**

```bash
# Check Config Connector controller logs
kubectl logs -n cnrm-system -l cnrm.cloud.google.com/component=cnrm-controller-manager

# Check if namespace has correct annotation
kubectl get namespace tekton-pipelines -o jsonpath='{.metadata.annotations}'
```

**Permission denied errors:**

Ensure the Config Connector service account has sufficient permissions:

```bash
# The Config Connector SA needs these roles:
# - roles/iam.serviceAccountAdmin
# - roles/iam.securityAdmin
# - roles/resourcemanager.projectIamAdmin
```

**Workload Identity not working:**

Verify the binding was created correctly:

```bash
gcloud iam service-accounts get-iam-policy \
  tekton-logs-reader@YOUR_PROJECT_ID.iam.gserviceaccount.com
```

You should see a binding for `serviceAccount:YOUR_PROJECT_ID.svc.id.goog[tekton-pipelines/tekton-logs-reader]`.

### Disabling Config Connector

To switch from Config Connector to manual setup:

1. Set `gcp.configConnector.enabled: false` in values.yaml
2. Upgrade the Helm release
3. Manually delete the Config Connector resources if desired:

```bash
kubectl delete iampolicy,iampolicymember,iamserviceaccount \
  -n tekton-pipelines \
  -l app.kubernetes.io/name=tekton-gcp-logs-retriever
```

**Note:** Deleting Config Connector resources will also delete the GCP service account. Ensure you have backups or alternative authentication configured before deleting.

## Uninstalling the Chart

```bash
helm uninstall tekton-logs-retriever -n tekton-pipelines
```

## Configuration

The following table lists the configurable parameters and their default values.

| Parameter | Description | Default |
|-----------|-------------|---------|
| `replicaCount` | Number of replicas | `2` |
| `image.repository` | Image repository | `gcr.io/YOUR_PROJECT_ID/tekton-gcp-logs-retriever` |
| `image.tag` | Image tag | `latest` |
| `image.pullPolicy` | Image pull policy | `Always` |
| `gcp.projectId` | GCP project ID | `YOUR_PROJECT_ID` |
| `gcp.workloadIdentity.enabled` | Enable Workload Identity | `true` |
| `gcp.workloadIdentity.serviceAccountEmail` | GCP service account email | `tekton-logs-reader@YOUR_PROJECT_ID.iam.gserviceaccount.com` |
| `gcp.configConnector.enabled` | Enable Config Connector automated provisioning | `false` |
| `gcp.configConnector.serviceAccountName` | GCP service account name for Config Connector | `tekton-logs-reader` |
| `gcp.configConnector.serviceAccountDisplayName` | GCP service account display name | `Tekton Logs Reader` |
| `gcp.configConnector.iamRoles` | IAM roles to grant to the service account | `["roles/logging.viewer"]` |
| `serviceAccount.create` | Create service account | `true` |
| `serviceAccount.name` | Service account name | `tekton-logs-reader` |
| `config.port` | HTTP server port | `8080` |
| `config.logLevel` | Log level | `info` |
| `config.cacheTTL` | Cache TTL in minutes | `10` |
| `config.maxLogEntries` | Max log entries per request | `1000` |
| `service.type` | Service type | `ClusterIP` |
| `service.port` | Service port | `8080` |
| `resources.limits.cpu` | CPU limit | `200m` |
| `resources.limits.memory` | Memory limit | `256Mi` |
| `resources.requests.cpu` | CPU request | `100m` |
| `resources.requests.memory` | Memory request | `128Mi` |
| `autoscaling.enabled` | Enable HPA | `false` |
| `autoscaling.minReplicas` | Minimum replicas | `2` |
| `autoscaling.maxReplicas` | Maximum replicas | `10` |
| `autoscaling.targetCPUUtilizationPercentage` | Target CPU % | `80` |
| `autoscaling.targetMemoryUtilizationPercentage` | Target Memory % | `80` |

## Examples

### Example 1: Minimal Installation

```bash
helm install tekton-logs-retriever ./charts/tekton-gcp-logs-retriever \
  -n tekton-pipelines \
  --set gcp.projectId=my-project \
  --set image.repository=gcr.io/my-project/tekton-gcp-logs-retriever
```

### Example 2: With Autoscaling

```yaml
# values-autoscaling.yaml
autoscaling:
  enabled: true
  minReplicas: 2
  maxReplicas: 10
  targetCPUUtilizationPercentage: 70
```

```bash
helm install tekton-logs-retriever ./charts/tekton-gcp-logs-retriever \
  -n tekton-pipelines \
  -f values-autoscaling.yaml
```

### Example 3: High Resource Limits

```yaml
# values-high-resources.yaml
replicaCount: 3

resources:
  limits:
    cpu: 500m
    memory: 512Mi
  requests:
    cpu: 250m
    memory: 256Mi
```

```bash
helm install tekton-logs-retriever ./charts/tekton-gcp-logs-retriever \
  -n tekton-pipelines \
  -f values-high-resources.yaml
```

## Upgrading

```bash
helm upgrade tekton-logs-retriever ./charts/tekton-gcp-logs-retriever \
  -n tekton-pipelines \
  --set image.tag=v1.1.0
```

## Troubleshooting

### Check Pod Status

```bash
kubectl get pods -n tekton-pipelines -l app.kubernetes.io/name=tekton-gcp-logs-retriever
```

### View Logs

```bash
kubectl logs -n tekton-pipelines -l app.kubernetes.io/name=tekton-gcp-logs-retriever
```

### Test Service

```bash
kubectl run -it --rm debug --image=curlimages/curl --restart=Never -- \
  curl http://tekton-logs-retriever-tekton-gcp-logs-retriever.tekton-pipelines.svc.cluster.local:8080/health
```

### Verify Workload Identity

```bash
kubectl describe sa tekton-logs-reader -n tekton-pipelines
```

## Support

For issues and questions, visit: https://github.com/jimdaga/tekton-gcp-logs-retriever
