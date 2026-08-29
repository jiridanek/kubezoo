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
	"github.com/pkg/errors"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
)

// ProjectTransformer handles OpenShift Project resources
type ProjectTransformer struct {
}

var _ ObjectTransformer = &ProjectTransformer{}

// NewProjectTransformer creates a new ProjectTransformer
func NewProjectTransformer() *ProjectTransformer {
	return &ProjectTransformer{}
}

// Forward transforms tenant Project to upstream Project
func (t *ProjectTransformer) Forward(obj runtime.Object, tenantID string) (runtime.Object, error) {
	u, ok := obj.(*unstructured.Unstructured)
	if !ok {
		return nil, errors.Errorf("fail to assert the runtime object to unstructured for Project")
	}

	// Add tenant label to the project
	labels := u.GetLabels()
	if labels == nil {
		labels = make(map[string]string)
	}
	
	// Set tenant label for tracking
	if v, exists := labels[common.TenantNamespaceLabelKey]; exists && v != tenantID {
		return nil, errors.Errorf("project label %s is protected by kubezoo, can not be modified", common.TenantNamespaceLabelKey)
	}
	labels[common.TenantNamespaceLabelKey] = tenantID
	u.SetLabels(labels)

	return u, nil
}

// Backward transforms upstream Project to tenant Project
func (t *ProjectTransformer) Backward(obj runtime.Object, tenantID string) (runtime.Object, error) {
	// For backward transformation, we don't need to modify the project
	// The namespace prefix handling is done by the default converter
	return obj, nil
}
