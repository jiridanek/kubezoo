# Testing OpenShift Operators in KubeZoo

This guide explains how to test OpenShift-specific operators and controllers in a KubeZoo multi-tenant environment. This is particularly useful for developers working on OpenShift-native projects like [ODH Notebook Controller](https://github.com/opendatahub-io/kubeflow/tree/main/components/odh-notebook-controller) and [Workbenches Operator](https://github.com/opendatahub-io/workbenches-operator).

## Overview

KubeZoo now supports OpenShift-specific resources including:
- **Projects** (`project.openshift.io/v1`) - OpenShift's namespace abstraction
- **Routes** (`route.openshift.io/v1`) - OpenShift's ingress mechanism
- **SecurityContextConstraints** (`security.openshift.io/v1`) - OpenShift's security model

This enables you to test your OpenShift controllers and operators in a multi-tenant KubeZoo environment without needing a full OpenShift cluster.

## Prerequisites

1. **KubeZoo Setup**: Follow the [Debug KubeZoo Locally](./debug-kubezoo-locally.md) guide to set up KubeZoo with an upstream Kubernetes cluster
2. **OpenShift Client Tools**: Install `oc` CLI or ensure your `kubectl` version supports OpenShift resources
3. **Your Operator**: Have your OpenShift operator/controller code ready to deploy

## Architecture

When testing OpenShift operators in KubeZoo:

```
┌─────────────────────────────────────────────────────────────┐
│                    Your OpenShift Operator                   │
│              (ODH Notebook Controller / Workbenches)         │
└─────────────────────────────────────────────────────────────┘
                              │
                              ▼
┌─────────────────────────────────────────────────────────────┐
│                      KubeZoo API Server                       │
│  ┌──────────────────────────────────────────────────────┐   │
│  │           OpenShift Resource Converters               │   │
│  │  • Project Transformer                                │   │
│  │  • Route Transformer                                  │   │
│  │  • SecurityContextConstraints Transformer            │   │
│  └──────────────────────────────────────────────────────┘   │
└─────────────────────────────────────────────────────────────┘
                              │
                              ▼
┌─────────────────────────────────────────────────────────────┐
│                  Upstream Kubernetes Cluster                 │
│         (kind, minikube, or any vanilla K8s cluster)        │
└─────────────────────────────────────────────────────────────┘
```

## Step-by-Step Guide

### 1. Set Up KubeZoo

Follow the standard setup process:

```bash
# Create kind cluster
kind create cluster
kubectl config use-context kind-kind

# Generate PKI and get parameters
bash hack/lib/gen_pki.sh gen_pki_setup_ctx_print_parameters

# Start etcd
etcd

# Start KubeZoo with printed parameters
kubezoo --allow-privileged=true \
  --apiserver-count=1 \
  --cors-allowed-origins=.* \
  --delete-collection-workers=1 \
  --etcd-prefix=/zoo \
  ... # other parameters from gen_pki script
```

### 2. Create a Tenant

```bash
# Create tenant
kubectl apply -f config/setup/sample_tenant.yaml --context zoo

# Get tenant kubeconfig
kubectl get tenant 111111 --context zoo \
  -o jsonpath='{.metadata.annotations.kubezoo\.io\/tenant\.kubeconfig\.base64}' \
  | base64 --decode > tenant.kubeconfig
```

### 3. Deploy Your OpenShift Operator

Deploy your operator in the KubeZoo environment using the tenant kubeconfig:

```bash
# Deploy operator as tenant
kubectl --kubeconfig tenant.kubeconfig apply -f operator-manifests/
```

For ODH Notebook Controller:
```bash
kubectl --kubeconfig tenant.kubeconfig apply -k components/odh-notebook-controller/config/default
```

For Workbenches Operator:
```bash
kubectl --kubeconfig tenant.kubeconfig apply -k config/default
```

### 4. Test OpenShift-Specific Resources

#### Testing Projects

Create an OpenShift Project through KubeZoo:

```yaml
# project.yaml
apiVersion: project.openshift.io/v1
kind: Project
metadata:
  name: my-notebook-project
  annotations:
    openshift.io/description: "Project for notebook testing"
    openshift.io/display-name: "My Notebook Project"
```

```bash
kubectl --kubeconfig tenant.kubeconfig apply -f project.yaml
```

**What happens:**
- KubeZoo's ProjectTransformer adds tenant labels
- The project is created in the upstream cluster with proper isolation
- Tenant can only access their own projects

#### Testing Routes

Create a Route for your application:

```yaml
# route.yaml
apiVersion: route.openshift.io/v1
kind: Route
metadata:
  name: notebook-route
spec:
  to:
    kind: Service
    name: notebook-service
    weight: 100
  port:
    targetPort: http
  tls:
    termination: edge
    insecureEdgeTerminationPolicy: Redirect
```

```bash
kubectl --kubeconfig tenant.kubeconfig apply -f route.yaml
```

**What happens:**
- RouteTransformer transforms service references with tenant prefix
- Route is isolated per tenant
- Service name mapping is handled automatically

#### Testing SecurityContextConstraints

Reference SCCs in your pod specifications:

```yaml
# pod-with-scc.yaml
apiVersion: v1
kind: Pod
metadata:
  name: privileged-pod
spec:
  containers:
  - name: test
    image: busybox
    command: ["sleep", "3600"]
  securityContext:
    runAsUser: 0
```

```bash
kubectl --kubeconfig tenant.kubeconfig apply -f pod-with-scc.yaml
```

**Note:** SCC management requires cluster-admin privileges. Tenants can reference existing SCCs but cannot create new ones unless explicitly allowed.

### 5. Verify Multi-Tenancy

Create multiple tenants and verify isolation:

```bash
# Create second tenant
kubectl apply -f config/setup/sample_tenant2.yaml --context zoo
kubectl get tenant 222222 --context zoo \
  -o jsonpath='{.metadata.annotations.kubezoo\.io\/tenant\.kubeconfig\.base64}' \
  | base64 --decode > tenant2.kubeconfig

# Deploy same resources in both tenants
kubectl --kubeconfig tenant.kubeconfig apply -f project.yaml
kubectl --kubeconfig tenant2.kubeconfig apply -f project.yaml

# Verify isolation - each tenant sees only their resources
kubectl --kubeconfig tenant.kubeconfig get projects
kubectl --kubeconfig tenant2.kubeconfig get projects

# As admin, verify both exist with different prefixes
kubectl --context kind-kind get projects -A
```

## Specific Use Cases

### ODH Notebook Controller Testing

The ODH Notebook Controller manages Jupyter notebook instances on OpenShift. To test it in KubeZoo:

1. **Deploy the controller** in a tenant namespace
2. **Create Notebook CRs** that reference OpenShift-specific features
3. **Test Route creation** for notebook access
4. **Verify Project isolation** between different users' notebooks

Example Notebook CR:
```yaml
apiVersion: kubeflow.org/v1
kind: Notebook
metadata:
  name: my-notebook
  namespace: my-project
spec:
  template:
    spec:
      containers:
      - name: notebook
        image: s2i-minimal-notebook:latest
        ports:
        - containerPort: 8888
          name: notebook-port
        resources:
          requests:
            cpu: "0.5"
            memory: 1Gi
```

The controller should:
- Create Pods successfully in the tenant's namespace
- Generate Routes for notebook access (transformed by KubeZoo)
- Respect Project boundaries

### Workbenches Operator Testing

The Workbenches Operator manages data science workbenches. Testing scenarios:

1. **Deploy operator** in tenant context
2. **Create Workbench CRs** with various configurations
3. **Test SCC integration** for privileged workbenches
4. **Verify multi-tenant isolation** of workbench instances

Example Workbench:
```yaml
apiVersion: datasciencepipelinesapplications.opendatahub.io/v1alpha1
kind: DataSciencePipelinesApplication
metadata:
  name: pipelines-definition
spec:
  apiServer:
    stripEOF: true
    dbConfigConMaxLifetimeSec: 120
    applyTektonCustomResource: true
    trackArtifacts: true
    collectMetrics: true
    injectDefaultScript: true
```

## Troubleshooting

### Common Issues

1. **OpenShift resources not recognized**
   - Ensure KubeZoo is running with OpenShift support enabled
   - Check that the API groups are registered: `kubectl api-versions | grep openshift`

2. **Route service reference errors**
   - Verify service names are correctly transformed
   - Check that services exist in the same tenant namespace

3. **Project creation failures**
   - Ensure upstream cluster allows Project creation
   - Verify tenant has proper permissions

4. **Operator reconciliation loops**
   - Check operator logs for transformation issues
   - Verify resource naming conventions match expectations

### Debugging Tips

```bash
# Watch resource transformations
kubectl --kubeconfig tenant.kubeconfig get events -w

# Check upstream resources with tenant prefix
kubectl --context kind-kind get all -n 111111-default

# Inspect KubeZoo logs for conversion errors
journalctl -u kubezoo -f  # or check your KubeZoo log output
```

## Best Practices

1. **Use consistent naming**: Follow RFC 1123 DNS label conventions for tenant IDs
2. **Test incrementally**: Start with basic resources, then add OpenShift-specific features
3. **Validate isolation**: Always verify tenant boundaries with multiple tenants
4. **Monitor performance**: Watch for conversion overhead in large-scale tests
5. **Document assumptions**: Note any OpenShift-specific behaviors that differ from vanilla K8s

## Limitations

Current OpenShift support focuses on core resources:
- ✅ Projects
- ✅ Routes  
- ✅ SecurityContextConstraints
- ❌ BuildConfigs (future work)
- ❌ ImageStreams (future work)
- ❌ DeploymentConfigs (use Deployments instead)

## Next Steps

After validating your operator works in KubeZoo:

1. **Add integration tests** to your CI pipeline using KubeZoo
2. **Document KubeZoo compatibility** in your project README
3. **Report issues** found during testing to help improve OpenShift support
4. **Consider contributing** test cases back to the KubeZoo project

## References

- [KubeZoo Design Document](./design.md)
- [OpenShift Support Proposal](./proposals/20240115-openshift-support.md)
- [ODH Notebook Controller](https://github.com/opendatahub-io/kubeflow/tree/main/components/odh-notebook-controller)
- [Workbenches Operator](https://github.com/opendatahub-io/workbenches-operator)
- [Debug KubeZoo Locally](./debug-kubezoo-locally.md)
