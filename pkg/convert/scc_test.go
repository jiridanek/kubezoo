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
	"reflect"
	"testing"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
)

// TestSecurityContextConstraintsTransformerForward tests the forward method of the
// SecurityContextConstraintsTransformer.
func TestSecurityContextConstraintsTransformerForward(t *testing.T) {
	cases := []struct {
		name   string
		tenant string
		in     unstructured.Unstructured
		want   unstructured.Unstructured
	}{
		{
			name:   "test forward scc",
			tenant: "111111",
			in: unstructured.Unstructured{
				Object: map[string]interface{}{
					"apiVersion": "security.openshift.io/v1",
					"kind":       "SecurityContextConstraints",
					"metadata": map[string]interface{}{
						"name": "my-scc",
					},
				},
			},
			want: unstructured.Unstructured{
				Object: map[string]interface{}{
					"apiVersion": "security.openshift.io/v1",
					"kind":       "SecurityContextConstraints",
					"metadata": map[string]interface{}{
						"name": "111111-kubezoo.io-my-scc",
						"labels": map[string]interface{}{
							"tenant.kubezoo.io/namespace": "111111",
						},
					},
				},
			},
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			transformer := NewSecurityContextConstraintsTransformer()
			got, err := transformer.Forward(&c.in, c.tenant)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if !reflect.DeepEqual(got, &c.want) {
				t.Errorf("got %+v, want %+v", got, &c.want)
			}
		})
	}
}

// TestSecurityContextConstraintsTransformerBackward tests the backward method of the
// SecurityContextConstraintsTransformer.
func TestSecurityContextConstraintsTransformerBackward(t *testing.T) {
	cases := []struct {
		name   string
		tenant string
		in     unstructured.Unstructured
		want   unstructured.Unstructured
	}{
		{
			name:   "test backward scc",
			tenant: "111111",
			in: unstructured.Unstructured{
				Object: map[string]interface{}{
					"apiVersion": "security.openshift.io/v1",
					"kind":       "SecurityContextConstraints",
					"metadata": map[string]interface{}{
						"name": "111111-kubezoo.io-my-scc",
						"labels": map[string]interface{}{
							"tenant.kubezoo.io/namespace": "111111",
						},
					},
				},
			},
			want: unstructured.Unstructured{
				Object: map[string]interface{}{
					"apiVersion": "security.openshift.io/v1",
					"kind":       "SecurityContextConstraints",
					"metadata": map[string]interface{}{
						"name": "my-scc",
						"labels": map[string]interface{}{
							"tenant.kubezoo.io/namespace": "111111",
						},
					},
				},
			},
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			transformer := NewSecurityContextConstraintsTransformer()
			got, err := transformer.Backward(&c.in, c.tenant)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if !reflect.DeepEqual(got, &c.want) {
				t.Errorf("got %+v, want %+v", got, &c.want)
			}
		})
	}
}
