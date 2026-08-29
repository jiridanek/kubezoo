/*
Copyright 2024 The KubeZoo Authors.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package convert

import (
	"strings"

	"github.com/kubewharf/kubezoo/pkg/common"
	"github.com/kubewharf/kubezoo/pkg/util"
	"github.com/pkg/errors"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
)

// OAuthClientTransformer handles OpenShift OAuthClient resources
type OAuthClientTransformer struct {
}

var _ ObjectTransformer = &OAuthClientTransformer{}

// NewOAuthClientTransformer creates a new OAuthClientTransformer
func NewOAuthClientTransformer() *OAuthClientTransformer {
	return &OAuthClientTransformer{}
}

// Forward transforms tenant OAuthClient to upstream OAuthClient
func (t *OAuthClientTransformer) Forward(obj runtime.Object, tenantID string) (runtime.Object, error) {
	u, ok := obj.(*unstructured.Unstructured)
	if !ok {
		return nil, errors.Errorf("fail to assert the runtime object to unstructured for OAuthClient")
	}

	// OAuthClients are cluster-scoped, so we need to prefix the name
	name := u.GetName()
	if name != "" {
		prefixed := util.AddTenantIDPrefix(tenantID, name)
		u.SetName(prefixed)
	}

	// Add tenant label for tracking
	labels := u.GetLabels()
	if labels == nil {
		labels = make(map[string]string)
	}
	labels[common.TenantNamespaceLabelKey] = tenantID
	u.SetLabels(labels)

	// Transform redirectURIs to include tenant-specific routing
	// This ensures OAuth callbacks are routed back to the correct tenant
	redirectURIs, exists, err := unstructured.NestedStringSlice(u.Object, "redirectURIs")
	if err != nil {
		return nil, errors.Wrap(err, "failed to get redirectURIs from OAuthClient")
	}
	if exists && len(redirectURIs) > 0 {
		// Prefix redirect URIs with tenant identifier to ensure proper routing
		// The proxy layer will handle stripping the prefix when routing back to tenant
		for i, uri := range redirectURIs {
			// Only transform URIs that appear to be internal cluster URLs
			// External URIs (e.g., public-facing apps) should remain unchanged
			if strings.Contains(uri, ".svc.cluster.local") || strings.Contains(uri, ".svc") {
				// Add tenant prefix to the subdomain
				redirectURIs[i] = injectTenantIDIntoURI(uri, tenantID)
			}
		}
		if err := unstructured.SetNestedStringSlice(u.Object, redirectURIs, "redirectURIs"); err != nil {
			return nil, errors.Wrap(err, "failed to set redirectURIs in OAuthClient")
		}
	}

	return u, nil
}

// Backward transforms upstream OAuthClient to tenant OAuthClient
func (t *OAuthClientTransformer) Backward(obj runtime.Object, tenantID string) (runtime.Object, error) {
	u, ok := obj.(*unstructured.Unstructured)
	if !ok {
		return nil, errors.Errorf("fail to assert the runtime object to unstructured for OAuthClient")
	}

	// Remove tenant ID prefix from name
	name := u.GetName()
	if name != "" {
		trimmed := util.TrimTenantIDPrefix(tenantID, name)
		u.SetName(trimmed)
	}

	// Transform redirectURIs back to tenant format
	redirectURIs, exists, err := unstructured.NestedStringSlice(u.Object, "redirectURIs")
	if err != nil {
		return nil, errors.Wrap(err, "failed to get redirectURIs from OAuthClient")
	}
	if exists && len(redirectURIs) > 0 {
		for i, uri := range redirectURIs {
			// Remove tenant prefix from internal cluster URLs
			if strings.Contains(uri, tenantID) {
				redirectURIs[i] = removeTenantIDFromURI(uri, tenantID)
			}
		}
		if err := unstructured.SetNestedStringSlice(u.Object, redirectURIs, "redirectURIs"); err != nil {
			return nil, errors.Wrap(err, "failed to set redirectURIs in OAuthClient")
		}
	}

	return u, nil
}

// injectTenantIDIntoURI adds tenant ID to the URI subdomain
func injectTenantIDIntoURI(uri, tenantID string) string {
	// Example: https://dashboard-tenant.svc.cluster.local -> https://dashboard-tenant-<tenantID>.svc.cluster.local
	// This is a simplified implementation; production code should use proper URL parsing
	if strings.Contains(uri, "://") {
		parts := strings.SplitN(uri, "://", 2)
		if len(parts) == 2 {
			scheme := parts[0]
			hostAndPath := parts[1]
			
			// Split host and path
			hostPathParts := strings.SplitN(hostAndPath, "/", 2)
			host := hostPathParts[0]
			path := ""
			if len(hostPathParts) > 1 {
				path = "/" + hostPathParts[1]
			}
			
			// Inject tenant ID into host if not already present
			if !strings.Contains(host, tenantID) {
				host = tenantID + "-" + host
			}
			
			if path != "" {
				return scheme + "://" + host + path
			}
			return scheme + "://" + host
		}
	}
	return uri
}

// removeTenantIDFromURI removes tenant ID from the URI subdomain
func removeTenantIDFromURI(uri, tenantID string) string {
	// Example: https://<tenantID>-dashboard-tenant.svc.cluster.local -> https://dashboard-tenant.svc.cluster.local
	prefix := tenantID + "-"
	if strings.Contains(uri, prefix) {
		// Simple replacement - production code should be more careful
		return strings.Replace(uri, prefix, "", 1)
	}
	return uri
}
