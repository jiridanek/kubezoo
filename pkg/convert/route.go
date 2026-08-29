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
	"github.com/kubewharf/kubezoo/pkg/util"
	"github.com/pkg/errors"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
)

// RouteTransformer handles OpenShift Route resources
type RouteTransformer struct {
}

var _ ObjectTransformer = &RouteTransformer{}

// NewRouteTransformer creates a new RouteTransformer
func NewRouteTransformer() *RouteTransformer {
	return &RouteTransformer{}
}

// Forward transforms tenant Route to upstream Route
func (t *RouteTransformer) Forward(obj runtime.Object, tenantID string) (runtime.Object, error) {
	u, ok := obj.(*unstructured.Unstructured)
	if !ok {
		return nil, errors.Errorf("fail to assert the runtime object to unstructured for Route")
	}

	// Handle spec.to field (service reference)
	spec, exists, err := unstructured.NestedMap(u.Object, "spec")
	if err != nil {
		return nil, errors.Wrap(err, "failed to get spec from Route")
	}
	if !exists {
		return u, nil
	}

	// Transform service reference in spec.to
	if toObj, exists := spec["to"]; exists {
		toMap, ok := toObj.(map[string]interface{})
		if ok {
			kind, _, _ := unstructured.NestedString(toMap, "kind")
			if kind == "Service" {
				name, exists, _ := unstructured.NestedString(toMap, "name")
				if exists && name != "" {
					prefixed := util.AddTenantIDPrefix(tenantID, name)
					toMap["name"] = prefixed
					unstructured.SetNestedField(spec, toMap, "to")
				}
			}
		}
	}

	// Transform alternative backends if they exist
	if altBackends, exists := spec["alternateBackends"]; exists {
		if backends, ok := altBackends.([]interface{}); ok {
			for i, backend := range backends {
				if backendMap, ok := backend.(map[string]interface{}); ok {
					kind, _, _ := unstructured.NestedString(backendMap, "kind")
					if kind == "Service" {
						name, exists, _ := unstructured.NestedString(backendMap, "name")
						if exists && name != "" {
							prefixed := util.AddTenantIDPrefix(tenantID, name)
							backendMap["name"] = prefixed
							backends[i] = backendMap
						}
					}
				}
			}
			unstructured.SetNestedField(spec, backends, "alternateBackends")
		}
	}

	u.Object["spec"] = spec

	return u, nil
}

// Backward transforms upstream Route to tenant Route
func (t *RouteTransformer) Backward(obj runtime.Object, tenantID string) (runtime.Object, error) {
	u, ok := obj.(*unstructured.Unstructured)
	if !ok {
		return nil, errors.Errorf("fail to assert the runtime object to unstructured for Route")
	}

	// Handle spec.to field (service reference)
	spec, exists, err := unstructured.NestedMap(u.Object, "spec")
	if err != nil {
		return nil, errors.Wrap(err, "failed to get spec from Route")
	}
	if !exists {
		return u, nil
	}

	// Transform service reference in spec.to
	if toObj, exists := spec["to"]; exists {
		toMap, ok := toObj.(map[string]interface{})
		if ok {
			kind, _, _ := unstructured.NestedString(toMap, "kind")
			if kind == "Service" {
				name, exists, _ := unstructured.NestedString(toMap, "name")
				if exists && name != "" {
					trimmed := util.TrimTenantIDPrefix(tenantID, name)
					toMap["name"] = trimmed
					spec["to"] = toMap
				}
			}
		}
	}

	// Transform alternative backends if they exist
	if altBackends, exists := spec["alternateBackends"]; exists {
		if backends, ok := altBackends.([]interface{}); ok {
			for i, backend := range backends {
				if backendMap, ok := backend.(map[string]interface{}); ok {
					kind, _, _ := unstructured.NestedString(backendMap, "kind")
					if kind == "Service" {
						name, exists, _ := unstructured.NestedString(backendMap, "name")
						if exists && name != "" {
							trimmed := util.TrimTenantIDPrefix(tenantID, name)
							backendMap["name"] = trimmed
							backends[i] = backendMap
						}
					}
				}
			}
			spec["alternateBackends"] = backends
		}
	}

	u.Object["spec"] = spec

	return u, nil
}
