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
	"github.com/kubewharf/kubezoo/pkg/common"
	"github.com/kubewharf/kubezoo/pkg/util"
	"github.com/pkg/errors"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
)

// SecurityContextConstraintsTransformer handles OpenShift SecurityContextConstraints resources
type SecurityContextConstraintsTransformer struct {
}

var _ ObjectTransformer = &SecurityContextConstraintsTransformer{}

// NewSecurityContextConstraintsTransformer creates a new SecurityContextConstraintsTransformer
func NewSecurityContextConstraintsTransformer() *SecurityContextConstraintsTransformer {
	return &SecurityContextConstraintsTransformer{}
}

// Forward transforms tenant SCC to upstream SCC
func (t *SecurityContextConstraintsTransformer) Forward(obj runtime.Object, tenantID string) (runtime.Object, error) {
	u, ok := obj.(*unstructured.Unstructured)
	if !ok {
		return nil, errors.Errorf("fail to assert the runtime object to unstructured for SecurityContextConstraints")
	}

	// SCCs are cluster-scoped, so we need to prefix the name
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

	return u, nil
}

// Backward transforms upstream SCC to tenant SCC
func (t *SecurityContextConstraintsTransformer) Backward(obj runtime.Object, tenantID string) (runtime.Object, error) {
	u, ok := obj.(*unstructured.Unstructured)
	if !ok {
		return nil, errors.Errorf("fail to assert the runtime object to unstructured for SecurityContextConstraints")
	}

	// Remove tenant ID prefix from name
	name := u.GetName()
	if name != "" {
		trimmed := util.TrimTenantIDPrefix(tenantID, name)
		u.SetName(trimmed)
	}

	return u, nil
}
