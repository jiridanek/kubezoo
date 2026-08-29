---
title: OpenShift Support
authors:
  - "@contributor"
reviewers:
  - "@maintainer"
creation-date: 2024-01-15
last-updated: 2024-01-15
status: implementable
see-also:
  - "/docs/design.md"
replaces:
superseded-by:
---

# OpenShift Support

## Summary

This proposal adds OpenShift support to KubeZoo by implementing special handling for OpenShift-specific resources such as Projects, Routes, and SecurityContextConstraints. This will enable KubeZoo to provide multi-tenancy capabilities for OpenShift clusters, extending its usefulness beyond vanilla Kubernetes.

## Motivation

OpenShift is a popular enterprise Kubernetes distribution that extends Kubernetes with additional features and resources. Users running OpenShift clusters would benefit from KubeZoo's multi-tenancy capabilities, but currently KubeZoo lacks support for OpenShift-specific resources. Adding this support will:

- Enable KubeZoo to work with OpenShift clusters
- Provide namespace-level isolation for OpenShift tenants using Projects
- Support OpenShift-specific networking via Routes
- Handle OpenShift security model through SecurityContextConstraints

### Goals

- Add support for OpenShift Project resources (project.openshift.io/v1)
- Add support for OpenShift Route resources (route.openshift.io/v1)
- Add support for OpenShift SecurityContextConstraints (security.openshift.io/v1)
- Ensure proper tenant isolation for OpenShift resources
- Maintain backward compatibility with vanilla Kubernetes

### Non-Goals/Future Work

- Support for all OpenShift-specific resources (focus on core resources first)
- OpenShift-specific build configurations
- OpenShift image streams and related resources
- OpenShift operator lifecycle management
- Full OpenShift cluster emulation (KubeZoo provides multi-tenancy, not complete OpenShift feature parity)

## Proposal

### User Stories

#### Story 1: Multi-tenant OpenShift Cluster

As an OpenShift cluster administrator, I want to provide isolated tenant environments using KubeZoo so that different teams can share the same OpenShift cluster while maintaining proper isolation. Each tenant should be able to:
- Create and manage their own Projects
- Deploy applications with Routes for external access
- Use SecurityContextConstraints appropriate for their workloads

#### Story 2: OpenShift Application Deployment

As an OpenShift user, I want to deploy my applications using OpenShift-native resources (Projects, Routes) through KubeZoo so that I can leverage OpenShift features while benefiting from multi-tenancy isolation.

#### Story 3: Testing OpenShift Controllers and Operators

As a developer of OpenShift controllers and operators (e.g., ODH Notebook Controller, Workbenches Operator, OpenDataHub Operator), I want to test my controllers and operators in a KubeZoo environment so that I can validate multi-tenant behavior without requiring dedicated OpenShift clusters for each test scenario. This includes:
- Deploying complex operator hierarchies that manage multiple OpenShift resources
- Testing operator reconciliation logic with tenant-isolated Projects, Routes, and SCCs
- Validating that operators correctly handle OpenShift-specific resource transformations
- Running integration tests for meta-operators that deploy entire application stacks (e.g., OpenDataHub)

#### Story 4: Meta-Operator Deployment

As a meta-operator developer (e.g., OpenDataHub Operator), I want to deploy my entire operator stack into a KubeZoo tenant so that I can test the complete deployment pipeline including:
- All dependent controllers and their custom resources
- Cross-resource dependencies and ownership chains
- Tenant-scoped access to OpenShift-specific APIs
- Proper isolation between different tenants running similar operator stacks

### Requirements

#### Functional Requirements

##### FR1: Project Resource Handling
KubeZoo MUST properly handle OpenShift Project resources, mapping tenant Projects to appropriately prefixed upstream Projects or Namespaces.

##### FR2: Route Resource Handling  
KubeZoo MUST properly handle OpenShift Route resources, ensuring tenant Routes are isolated and properly mapped to upstream resources.

##### FR3: SecurityContextConstraints Handling
KubeZoo MUST properly handle SecurityContextConstraints, allowing tenants to use appropriate security contexts while maintaining isolation.

##### FR4: Custom Resource Definition Support for Operators
KubeZoo MUST support CustomResourceDefinitions (CRDs) and their custom resources deployed by operators, ensuring proper tenant isolation for operator-managed resources.

##### FR5: Complex Resource Dependency Chains
KubeZoo MUST handle complex resource dependency chains typical of meta-operators, including proper ownership references, finalizers, and status updates across tenant boundaries.

##### FR6: Operator Service Account and RBAC Handling
KubeZoo MUST properly transform service accounts, roles, role bindings, cluster roles, and cluster role bindings created by operators to maintain tenant isolation while preserving necessary permissions.

#### Non-Functional Requirements

##### NFR1: Performance
OpenShift resource handling should not significantly impact KubeZoo performance compared to vanilla Kubernetes resources.

##### NFR2: Compatibility
The implementation must maintain compatibility with both OpenShift and vanilla Kubernetes clusters.

### Design Overview

The OpenShift support will follow the existing KubeZoo pattern for handling native Kubernetes resources:

1. **Resource Detection**: Detect OpenShift-specific resources based on their API group
2. **Conversion**: Apply appropriate transformations for tenant isolation
3. **Registration**: Register OpenShift resource converters alongside existing converters

### Design Details

#### Project Resource Handling

OpenShift Projects are similar to Kubernetes Namespaces but with additional metadata. The converter will:
- Transform tenant Project names to prefixed upstream Project/Namespace names
- Handle Project-specific metadata (annotations, labels)
- Ensure proper cleanup when tenants are removed

#### Route Resource Handling

OpenShift Routes provide external access to services. The converter will:
- Transform tenant Route names to avoid conflicts
- Handle host name generation for tenant Routes
- Ensure TLS configuration is preserved
- Map service references correctly

#### SecurityContextConstraints Handling

SCCs control pod security settings. The converter will:
- Allow tenants to reference appropriate SCCs
- Prevent tenants from accessing SCCs outside their permission level
- Handle SCC name transformations if needed

#### Custom Resource and Operator Support

Meta-operators like OpenDataHub deploy complex hierarchies of custom resources. The system will:
- Detect and register converters for operator-specific CRDs dynamically
- Transform owner references in custom resources to maintain correct ownership chains
- Handle status subresources properly across tenant boundaries
- Preserve finalizers while ensuring tenant-scoped cleanup
- Support deep nesting of owned resources (Operator → Component → Sub-component)

##### OpenDataHub Operator CRD Priority List

Based on analysis of the OpenDataHub operator repository, the following CustomResourceDefinitions must be supported in priority order:

**Tier 1 - Core Meta-Operator CRDs (Critical):**
1. `dscinitializations.dscinitialization.opendatahub.io` (v1, v2) - DSCInitialization
2. `datascienceclusters.datasciencecluster.opendatahub.io` (v1, v2) - DataScienceCluster

**Tier 2 - Infrastructure & Platform CRDs (High Priority):**
3. `hardwareprofiles.infrastructure.opendatahub.io` (v1, v1alpha1) - HardwareProfile
4. `servicemeshes.infrastructure.opendatahub.io` (v1) - ServiceMesh
5. `serverless.infrastructure.opendatahub.io` (v1) - Serverless/Serving
6. `certificates.infrastructure.opendatahub.io` (v1) - Certificate
7. `auths.services.opendatahub.io` (v1alpha1) - Auth
8. `monitorings.services.platform.opendatahub.io` (v1alpha1) - Monitoring

**Tier 3 - Component Operator CRDs (Medium Priority):**
9. `notebooks.kubeflow.org` (v1) - Notebook (from kubeflow module)
10. `inferenceservices.serving.kserve.io` (v1beta1, v1alpha1) - InferenceService
11. `trainedmodels.serving.kserve.io` (v1beta1) - TrainedModel
12. `localmodelnodes.serving.kserve.io` (v1alpha1) - LocalModelNode
13. `rayclusters.ray.io` (v1) - RayCluster (from kuberay module)
14. `workbenches.workbenches.opendatahub.io` (v1alpha1) - Workbench
15. `pipelines.datascience.opendatahub.io` (v1) - DataSciencePipeline
16. `modelregistries.modelregistry.opendatahub.io` (v1alpha1) - ModelRegistry
17. `sparkapplications.sparkoperator.k8s.io` (v1beta2) - SparkApplication
18. `trainers.training.opendatahub.io` (v1alpha1) - Trainer
19. `mlflows.mlflow.opendatahub.io` (v1alpha1) - MLflow

**Tier 4 - Cloud Manager & Advanced CRDs (Lower Priority):**
20. `awskubernetesengines.cloudmanager.opendatahub.io` (v1alpha1) - AWSKubernetesEngine
21. `azurekubernetesengines.cloudmanager.opendatahub.io` (v1alpha1) - AzureKubernetesEngine
22. `coreweavekubernetesengines.cloudmanager.opendatahub.io` (v1alpha1) - CoreWeaveKubernetesEngine
23. `aigatewayoperators.aigateway.opendatahub.io` (v1alpha1) - AIGatewayOperator
24. `trustyaiai.trustyai.opendatahub.io` (v1alpha1) - TrustyAIService

##### ODH Dashboard Resources

The ODH Dashboard component has specific resource requirements:

**Tier 1 - Critical Resources:**
1. `Odhdashboardconfigs.opendatahub.io` - Dashboard configuration CR
2. `Secrets` - OAuth client secrets, backend configuration
3. `ConfigMaps` - Feature flags, UI configuration
4. `Routes` - External access to dashboard UI and API endpoints
5. `Services` - Internal service exposure
6. `Deployments` - Dashboard backend application

**Tier 2 - High Priority Resources:**
7. `OAuthClient` (OpenShift) - OAuth integration for authentication
8. `ClusterRoles/ClusterRoleBindings` - Cluster-wide resource access
9. `Ingress` - Alternative to Routes for non-OpenShift environments

**Tier 3 - Medium Priority Resources:**
10. `HorizontalPodAutoscalers` - Auto-scaling dashboard backend
11. `PodDisruptionBudgets` - High availability during disruptions
12. `NetworkPolicies` - Network isolation testing

##### OpenShift-Specific Resources for OpenDataHub

The following OpenShift-specific resources are heavily used by OpenDataHub:

**Critical OpenShift Resources:**
- `projects.project.openshift.io` - Project (namespace alternative)
- `routes.route.openshift.io` - Route (exposes services)
- `securitycontextconstraints.security.openshift.io` - SCC (pod security)
- `oauths.config.openshift.io` - OAuth configuration
- `servicecas.operator.openshift.io` - Service CA

**Supporting OpenShift Resources:**
- `builds.build.openshift.io` - Build configurations
- `imagestreams.image.openshift.io` - Image streams
- `templates.template.openshift.io` - Templates
- `consolelinks.console.openshift.io` - Console integration
- `usergroups.user.openshift.io` - User and group management

##### Standard Kubernetes Resources

OpenDataHub operators also depend on these standard Kubernetes resources:

**Workload Resources:**
- Deployment, StatefulSet, DaemonSet, ReplicaSet
- Job, CronJob
- Pod, PodDisruptionBudget

**Networking Resources:**
- Service (ClusterIP, NodePort, LoadBalancer)
- Ingress, NetworkPolicy
- EndpointSlice

**Configuration & Storage:**
- ConfigMap, Secret
- PersistentVolumeClaim, PersistentVolume
- ServiceAccount, TokenRequest

**RBAC Resources:**
- Role, ClusterRole
- RoleBinding, ClusterRoleBinding
- SubjectAccessReview, SelfSubjectAccessReview

**Extension Resources:**
- CustomResourceDefinition
- MutatingWebhookConfiguration, ValidatingWebhookConfiguration
- APIService

**Monitoring & Observability:**
- ServiceMonitor, PodMonitor (Prometheus Operator)
- PrometheusRule
- HorizontalPodAutoscaler, VerticalPodAutoscaler

##### Implementation Strategy

**Phase 1 (Foundation):**
- Implement Tier 1 CRDs (DSCInitialization, DataScienceCluster)
- Add core OpenShift resources (Project, Route, SCC)
- Enable basic tenant isolation for meta-operator

**Phase 2 (Core Functionality):**
- Implement Tier 2 CRDs (Infrastructure & Platform)
- Add comprehensive RBAC transformation
- Support ownerReferences and finalizers across CRDs

**Phase 3 (Component Support):**
- Implement Tier 3 CRDs (Component operators)
- Add support for complex dependency chains
- Enable status subresource handling

**Phase 4 (Complete Stack):**
- Implement Tier 4 CRDs (Cloud managers, advanced features)
- Full OpenShift integration testing
- Performance optimization for large-scale deployments

#### RBAC and Service Account Transformation

Operators typically create service accounts and RBAC resources. The converter will:
- Transform service account names and references in pods and deployments
- Convert ClusterRoleBindings to namespace-scoped RoleBindings where appropriate
- Handle subject references in role bindings (ServiceAccount, User, Group)
- Preserve cluster-wide read permissions where safe and necessary
- Ensure operators can function with tenant-scoped permissions

#### Complex Dependency Chain Handling

Meta-operators create resources with complex ownership and dependency chains:
- Maintain accurate ownerReferences across transformation boundaries
- Handle cascading deletes properly through ownership chains
- Support cross-resource dependencies (e.g., Deployment referencing ConfigMap)
- Ensure status updates flow correctly from upstream resources to tenant resources
- Handle resource finalization in correct order during cleanup

#### Mutating Webhook Support

Operators often register mutating webhooks to modify resources during creation/update. KubeZoo will support tenant-specific webhooks:

**Webhook Registration:**
- Operators can register MutatingWebhookConfigurations via KubeZoo endpoint
- Webhook configurations are stored virtually per-tenant (not created in host cluster)
- Webhook names are prefixed with tenant ID for isolation

**Webhook Execution Flow:**
1. When a tenant creates/updates a resource, KubeZoo intercepts the request
2. KubeZoo queries matching webhooks for that tenant
3. For each matching webhook, KubeZoo:
   - Creates an AdmissionReview request
   - Calls the webhook service (resolving service name to tenant's namespace)
   - Applies returned patches to the request
4. Modified request is forwarded to the host cluster

**Key Considerations:**
- Webhook services must be reachable from KubeZoo controller
- CA bundles must be properly configured for TLS verification
- Timeout handling based on webhook configuration
- Failure policy enforcement (Ignore vs Fail)
- Support for JSON Patch operations

This enables operators like ODH Dashboard to register admission controllers that enforce policies or inject configuration specific to their operation.

### API

No new CRDs or API changes are required. OpenShift resources will be handled transparently through the existing conversion mechanism.

### Test Plan

- Unit tests for each OpenShift resource converter
- Integration tests verifying tenant isolation for OpenShift resources
- E2E tests with an OpenShift cluster (if available in CI)
- **Operator Testing Scenarios**:
  - Deploy single OpenShift controller (e.g., ODH Notebook Controller) in a tenant
  - Deploy operator with multiple dependent CRDs (e.g., Workbenches Operator)
  - Deploy complete meta-operator stack (e.g., OpenDataHub Operator with all components)
  - Verify multi-tenant isolation with multiple operators running in separate tenants
  - Test operator upgrade scenarios within tenants
  - Validate proper cleanup of operator-managed resources on tenant deletion
- **Performance Tests**:
  - Measure overhead of complex resource transformation chains
  - Test with large numbers of custom resources per tenant
  - Validate status update latency for deeply nested resources

## Alternatives

1. **Ignore OpenShift resources**: Simplest approach but limits KubeZoo's applicability
2. **Treat as generic resources**: Would work but wouldn't provide proper isolation for OpenShift-specific features
3. **Full OpenShift API support**: Comprehensive but overly complex for initial implementation
4. **Require dedicated OpenShift clusters per tenant**: Provides isolation but defeats the purpose of multi-tenancy and increases infrastructure costs significantly

## Additional Details

### Implementation Considerations

- OpenShift resources should be optional - KubeZoo should work without them on vanilla Kubernetes
- Detection of OpenShift cluster capabilities should be dynamic
- Fallback behavior for missing OpenShift resources
- Operator SDK compatibility must be maintained for common operator frameworks
- CRD conversion webhooks deployed by operators need tenant-aware routing
- Operator status reporting and health checks must work correctly in multi-tenant scenarios
- Resource quotas and limit ranges should be tenant-scoped
- Network policies may need special handling for OpenShift environments

### Implementation History

- [x] Initial proposal
- [x] Implement Project converter
- [x] Implement Route converter  
- [x] Implement SCC converter
- [x] Add unit tests
- [ ] Add integration tests
- [x] Documentation updates
- [ ] Add support for operator CRDs and custom resources
- [ ] Add RBAC transformation for operator service accounts
- [ ] Implement complex dependency chain handling
- [ ] Add meta-operator testing scenarios (OpenDataHub, etc.)
- [ ] Performance optimization for deep resource hierarchies
