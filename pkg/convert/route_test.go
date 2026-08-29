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

// TestRouteTransformerForward tests the forward method of the
// RouteTransformer.
func TestRouteTransformerForward(t *testing.T) {
	cases := []struct {
		name   string
		tenant string
		in     unstructured.Unstructured
		want   unstructured.Unstructured
	}{
		{
			name:   "test forward route with service reference",
			tenant: "111111",
			in: unstructured.Unstructured{
				Object: map[string]interface{}{
					"apiVersion": "route.openshift.io/v1",
					"kind":       "Route",
					"metadata": map[string]interface{}{
						"name":      "my-route",
						"namespace": "default",
					},
					"spec": map[string]interface{}{
						"to": map[string]interface{}{
							"kind":   "Service",
							"name":   "my-service",
							"weight": 100,
						},
						"port": map[string]interface{}{
							"targetPort": "http",
						},
					},
				},
			},
			want: unstructured.Unstructured{
				Object: map[string]interface{}{
					"apiVersion": "route.openshift.io/v1",
					"kind":       "Route",
					"metadata": map[string]interface{}{
						"name":      "my-route",
						"namespace": "default",
					},
					"spec": map[string]interface{}{
						"to": map[string]interface{}{
							"kind":   "Service",
							"name":   "111111-kubezoo.io-my-service",
							"weight": 100,
						},
						"port": map[string]interface{}{
							"targetPort": "http",
						},
					},
				},
			},
		},
		{
			name:   "test forward route with alternate backends",
			tenant: "222222",
			in: unstructured.Unstructured{
				Object: map[string]interface{}{
					"apiVersion": "route.openshift.io/v1",
					"kind":       "Route",
					"metadata": map[string]interface{}{
						"name":      "my-route",
						"namespace": "default",
					},
					"spec": map[string]interface{}{
						"to": map[string]interface{}{
							"kind":   "Service",
							"name":   "primary-service",
							"weight": 90,
						},
						"alternateBackends": []interface{}{
							map[string]interface{}{
								"kind":   "Service",
								"name":   "backup-service",
								"weight": 10,
							},
						},
					},
				},
			},
			want: unstructured.Unstructured{
				Object: map[string]interface{}{
					"apiVersion": "route.openshift.io/v1",
					"kind":       "Route",
					"metadata": map[string]interface{}{
						"name":      "my-route",
						"namespace": "default",
					},
					"spec": map[string]interface{}{
						"to": map[string]interface{}{
							"kind":   "Service",
							"name":   "222222-kubezoo.io-primary-service",
							"weight": 90,
						},
						"alternateBackends": []interface{}{
							map[string]interface{}{
								"kind":   "Service",
								"name":   "222222-kubezoo.io-backup-service",
								"weight": 10,
							},
						},
					},
				},
			},
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			transformer := NewRouteTransformer()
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

// TestRouteTransformerBackward tests the backward method of the
// RouteTransformer.
func TestRouteTransformerBackward(t *testing.T) {
	cases := []struct {
		name   string
		tenant string
		in     unstructured.Unstructured
		want   unstructured.Unstructured
	}{
		{
			name:   "test backward route with service reference",
			tenant: "111111",
			in: unstructured.Unstructured{
				Object: map[string]interface{}{
					"apiVersion": "route.openshift.io/v1",
					"kind":       "Route",
					"metadata": map[string]interface{}{
						"name":      "my-route",
						"namespace": "default",
					},
					"spec": map[string]interface{}{
						"to": map[string]interface{}{
							"kind":   "Service",
							"name":   "111111-kubezoo.io-my-service",
							"weight": 100,
						},
						"port": map[string]interface{}{
							"targetPort": "http",
						},
					},
				},
			},
			want: unstructured.Unstructured{
				Object: map[string]interface{}{
					"apiVersion": "route.openshift.io/v1",
					"kind":       "Route",
					"metadata": map[string]interface{}{
						"name":      "my-route",
						"namespace": "default",
					},
					"spec": map[string]interface{}{
						"to": map[string]interface{}{
							"kind":   "Service",
							"name":   "my-service",
							"weight": 100,
						},
						"port": map[string]interface{}{
							"targetPort": "http",
						},
					},
				},
			},
		},
		{
			name:   "test backward route with alternate backends",
			tenant: "222222",
			in: unstructured.Unstructured{
				Object: map[string]interface{}{
					"apiVersion": "route.openshift.io/v1",
					"kind":       "Route",
					"metadata": map[string]interface{}{
						"name":      "my-route",
						"namespace": "default",
					},
					"spec": map[string]interface{}{
						"to": map[string]interface{}{
							"kind":   "Service",
							"name":   "222222-kubezoo.io-primary-service",
							"weight": 90,
						},
						"alternateBackends": []interface{}{
							map[string]interface{}{
								"kind":   "Service",
								"name":   "222222-kubezoo.io-backup-service",
								"weight": 10,
							},
						},
					},
				},
			},
			want: unstructured.Unstructured{
				Object: map[string]interface{}{
					"apiVersion": "route.openshift.io/v1",
					"kind":       "Route",
					"metadata": map[string]interface{}{
						"name":      "my-route",
						"namespace": "default",
					},
					"spec": map[string]interface{}{
						"to": map[string]interface{}{
							"kind":   "Service",
							"name":   "primary-service",
							"weight": 90,
						},
						"alternateBackends": []interface{}{
							map[string]interface{}{
								"kind":   "Service",
								"name":   "backup-service",
								"weight": 10,
							},
						},
					},
				},
			},
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			transformer := NewRouteTransformer()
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
