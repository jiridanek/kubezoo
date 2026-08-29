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
	"testing"

	"github.com/stretchr/testify/assert"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
)

func TestOAuthClientTransformer_Forward(t *testing.T) {
	transformer := NewOAuthClientTransformer()
	tenantID := "test-tenant-123"

	tests := []struct {
		name           string
		inputName      string
		expectedName   string
		redirectURIs   []string
		expectedURIs   []string
	}{
		{
			name:         "transform internal service URIs",
			inputName:    "dashboard-oauth",
			expectedName: "test-tenant-123-dashboard-oauth",
			redirectURIs: []string{
				"https://odh-dashboard-tenant.svc.cluster.local/oauth2/callback",
				"https://my-app.svc/oauth/callback",
			},
			expectedURIs: []string{
				"https://test-tenant-123-odh-dashboard-tenant.svc.cluster.local/oauth2/callback",
				"https://test-tenant-123-my-app.svc/oauth/callback",
			},
		},
		{
			name:         "preserve external URIs",
			inputName:    "external-oauth",
			expectedName: "test-tenant-123-external-oauth",
			redirectURIs: []string{
				"https://example.com/oauth/callback",
				"https://myapp.example.org/callback",
			},
			expectedURIs: []string{
				"https://example.com/oauth/callback",
				"https://myapp.example.org/callback",
			},
		},
		{
			name:         "mixed URIs",
			inputName:    "mixed-oauth",
			expectedName: "test-tenant-123-mixed-oauth",
			redirectURIs: []string{
				"https://internal-app.svc.cluster.local/callback",
				"https://external.com/callback",
			},
			expectedURIs: []string{
				"https://test-tenant-123-internal-app.svc.cluster.local/callback",
				"https://external.com/callback",
			},
		},
		{
			name:         "empty redirect URIs",
			inputName:    "no-uri-oauth",
			expectedName: "test-tenant-123-no-uri-oauth",
			redirectURIs: nil,
			expectedURIs: nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			obj := createOAuthClient(tt.inputName, tt.redirectURIs)

			result, err := transformer.Forward(obj, tenantID)
			assert.NoError(t, err)

			u, ok := result.(*unstructured.Unstructured)
			assert.True(t, ok)

			// Check name transformation
			assert.Equal(t, tt.expectedName, u.GetName())

			// Check tenant label
			labels := u.GetLabels()
			assert.NotNil(t, labels)
			assert.Equal(t, tenantID, labels["kubezoo.io/tenant"])

			// Check redirect URI transformation
			actualURIs, exists, err := unstructured.NestedStringSlice(u.Object, "redirectURIs")
			assert.NoError(t, err)
			if tt.expectedURIs != nil {
				assert.True(t, exists)
				assert.Equal(t, tt.expectedURIs, actualURIs)
			} else {
				assert.False(t, exists)
			}
		})
	}
}

func TestOAuthClientTransformer_Backward(t *testing.T) {
	transformer := NewOAuthClientTransformer()
	tenantID := "test-tenant-123"

	tests := []struct {
		name           string
		inputName      string
		expectedName   string
		redirectURIs   []string
		expectedURIs   []string
	}{
		{
			name:         "restore tenant URIs",
			inputName:    "test-tenant-123-dashboard-oauth",
			expectedName: "dashboard-oauth",
			redirectURIs: []string{
				"https://test-tenant-123-odh-dashboard-tenant.svc.cluster.local/oauth2/callback",
			},
			expectedURIs: []string{
				"https://odh-dashboard-tenant.svc.cluster.local/oauth2/callback",
			},
		},
		{
			name:         "preserve external URIs",
			inputName:    "test-tenant-123-external-oauth",
			expectedName: "external-oauth",
			redirectURIs: []string{
				"https://example.com/oauth/callback",
			},
			expectedURIs: []string{
				"https://example.com/oauth/callback",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			obj := createOAuthClient(tt.inputName, tt.redirectURIs)

			result, err := transformer.Backward(obj, tenantID)
			assert.NoError(t, err)

			u, ok := result.(*unstructured.Unstructured)
			assert.True(t, ok)

			// Check name restoration
			assert.Equal(t, tt.expectedName, u.GetName())

			// Check redirect URI restoration
			actualURIs, exists, err := unstructured.NestedStringSlice(u.Object, "redirectURIs")
			assert.NoError(t, err)
			assert.True(t, exists)
			assert.Equal(t, tt.expectedURIs, actualURIs)
		})
	}
}

func createOAuthClient(name string, redirectURIs []string) runtime.Object {
	obj := &unstructured.Unstructured{
		Object: map[string]interface{}{
			"apiVersion": "oauth.openshift.io/v1",
			"kind":       "OAuthClient",
			"metadata": map[string]interface{}{
				"name": name,
			},
		},
	}

	if len(redirectURIs) > 0 {
		// Convert []string to []interface{} for unstructured
		uris := make([]interface{}, len(redirectURIs))
		for i, uri := range redirectURIs {
			uris[i] = uri
		}
		obj.Object["redirectURIs"] = uris
	}

	return obj
}
