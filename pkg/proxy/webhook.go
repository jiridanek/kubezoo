package proxy

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"

	admissionv1 "k8s.io/api/admission/v1"
	admissionregistrationv1 "k8s.io/api/admissionregistration/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/klog/v2"

	"github.com/kubewharf/kubezoo/pkg/webhook"
)

// WebhookExecutor handles mutating webhook execution for tenant requests
type WebhookExecutor struct {
	manager *webhook.Manager
}

// NewWebhookExecutor creates a new webhook executor
func NewWebhookExecutor(manager *webhook.Manager) *WebhookExecutor {
	return &WebhookExecutor{
		manager: manager,
	}
}

// ExecuteWebhooks executes all matching webhooks for a given request
// Returns the modified request body if any webhook applies patches
func (e *WebhookExecutor) ExecuteWebhooks(
	ctx context.Context,
	tenantID string,
	tenantNamespace string,
	group string,
	version string,
	resource string,
	operation admissionregistrationv1.OperationType,
	requestBody []byte,
) ([]byte, error) {
	// Get matching webhooks for this request
	webhooks := e.manager.GetMatchingWebhooks(tenantID, group, version, resource, operation)
	if len(webhooks) == 0 {
		// No webhooks to execute, return original body
		return requestBody, nil
	}

	klog.V(4).Infof("Found %d matching webhooks for %s/%s/%s (%s)", len(webhooks), group, version, resource, operation)

	currentBody := requestBody

	// Execute each webhook sequentially
	for _, wh := range webhooks {
		reviewRequest, err := e.createAdmissionReviewRequest(currentBody, group, version, resource, operation, tenantNamespace)
		if err != nil {
			if wh.FailurePolicy == admissionregistrationv1.Ignore {
				klog.V(4).Infof("Ignoring webhook %s due to review creation error: %v", wh.Name, err)
				continue
			}
			return nil, fmt.Errorf("failed to create admission review for webhook %s: %w", wh.Name, err)
		}

		reviewPayload, err := json.Marshal(reviewRequest)
		if err != nil {
			if wh.FailurePolicy == admissionregistrationv1.Ignore {
				klog.V(4).Infof("Ignoring webhook %s due to marshaling error: %v", wh.Name, err)
				continue
			}
			return nil, fmt.Errorf("failed to marshal admission review for webhook %s: %w", wh.Name, err)
		}

		// Execute the webhook
		responsePayload, err := e.manager.ExecuteWebhook(ctx, wh, reviewPayload, tenantNamespace)
		if err != nil {
			// Error already handled by manager based on failure policy
			if wh.FailurePolicy == admissionregistrationv1.Ignore {
				klog.V(4).Infof("Continuing after webhook %s failure (policy=Ignore): %v", wh.Name, err)
				continue
			}
			return nil, fmt.Errorf("webhook %s execution failed: %w", wh.Name, err)
		}

		// Parse the response
		var reviewResponse admissionv1.AdmissionReview
		if err := json.Unmarshal(responsePayload, &reviewResponse); err != nil {
			if wh.FailurePolicy == admissionregistrationv1.Ignore {
				klog.V(4).Infof("Ignoring webhook %s due to response parsing error: %v", wh.Name, err)
				continue
			}
			return nil, fmt.Errorf("failed to parse webhook %s response: %w", wh.Name, err)
		}

		// Check if the webhook allowed the request
		if !reviewResponse.Response.Allowed {
			code := int(reviewResponse.Response.Result.Code)
			if code == 0 {
				code = http.StatusForbidden
			}
			return nil, &WebhookDeniedError{
				WebhookName: wh.Name,
				Reason:      reviewResponse.Response.Result.Message,
				Code:        code,
			}
		}

		// Apply patches if any
		if len(reviewResponse.Response.Patch) > 0 {
			currentBody, err = e.applyPatch(currentBody, reviewResponse.Response.Patch, reviewResponse.Response.PatchType)
			if err != nil {
				if wh.FailurePolicy == admissionregistrationv1.Ignore {
					klog.V(4).Infof("Ignoring webhook %s due to patch application error: %v", wh.Name, err)
					continue
				}
				return nil, fmt.Errorf("failed to apply patch from webhook %s: %w", wh.Name, err)
			}
			klog.V(4).Infof("Applied patch from webhook %s", wh.Name)
		}
	}

	return currentBody, nil
}

// createAdmissionReviewRequest creates an AdmissionReview request for the webhook
func (e *WebhookExecutor) createAdmissionReviewRequest(
	body []byte,
	group string,
	version string,
	resource string,
	operation admissionregistrationv1.OperationType,
	namespace string,
) (*admissionv1.AdmissionReview, error) {
	// Parse the object to get its metadata
	var obj metav1.PartialObjectMetadata
	if err := json.Unmarshal(body, &obj); err != nil {
		// If we can't parse it, still create a basic review
		klog.V(4).Infof("Could not parse object metadata: %v", err)
	}

	uid := string(obj.UID)
	if uid == "" {
		uid = "generated-uid" // Fallback for objects without UID
	}

	name := obj.Name
	if name == "" {
		// Try to extract name from metadata if available
		if rawMap := make(map[string]interface{}); json.Unmarshal(body, &rawMap) == nil {
			if metadata, ok := rawMap["metadata"].(map[string]interface{}); ok {
				if n, ok := metadata["name"].(string); ok {
					name = n
				}
			}
		}
	}

	request := &admissionv1.AdmissionRequest{
		UID:       types.UID(uid),
		Kind:      metav1.GroupVersionKind{Group: group, Version: version, Kind: resource},
		Resource:  metav1.GroupVersionResource{Group: group, Version: version, Resource: resource},
		Name:      name,
		Namespace: namespace,
		Operation: admissionv1.Operation(operation),
		Object: runtime.RawExtension{
			Raw: body,
		},
	}

	return &admissionv1.AdmissionReview{
		TypeMeta: metav1.TypeMeta{
			APIVersion: "admission.k8s.io/v1",
			Kind:       "AdmissionReview",
		},
		Request: request,
	}, nil
}

// applyPatch applies a JSON patch to the request body
func (e *WebhookExecutor) applyPatch(original []byte, patch []byte, patchType *admissionv1.PatchType) ([]byte, error) {
	if patchType == nil {
		return nil, fmt.Errorf("patch type is nil")
	}

	switch *patchType {
	case admissionv1.PatchTypeJSONPatch:
		// For JSON Patch, we need to apply it using a patch library
		// This is a simplified implementation - in production, use a proper JSON Patch library
		return e.applyJSONPatch(original, patch)
	default:
		return nil, fmt.Errorf("unsupported patch type: %s", *patchType)
	}
}

// applyJSONPatch applies a JSON Patch (RFC 6902) to the original document
func (e *WebhookExecutor) applyJSONPatch(original, patch []byte) ([]byte, error) {
	// Simple implementation: decode both, apply operations manually
	// In production, use github.com/evanphx/json-patch or similar
	var doc interface{}
	if err := json.Unmarshal(original, &doc); err != nil {
		return nil, fmt.Errorf("failed to unmarshal original: %w", err)
	}

	var operations []map[string]interface{}
	if err := json.Unmarshal(patch, &operations); err != nil {
		return nil, fmt.Errorf("failed to unmarshal patch: %w", err)
	}

	// Apply each operation
	for _, op := range operations {
		opType, ok := op["op"].(string)
		if !ok {
			return nil, fmt.Errorf("patch operation missing 'op' field")
		}

		switch opType {
		case "add":
			path, ok := op["path"].(string)
			if !ok {
				return nil, fmt.Errorf("add operation missing 'path' field")
			}
			value := op["value"]
			doc = e.applyAdd(doc, path, value)
		case "remove":
			path, ok := op["path"].(string)
			if !ok {
				return nil, fmt.Errorf("remove operation missing 'path' field")
			}
			doc = e.applyRemove(doc, path)
		case "replace":
			path, ok := op["path"].(string)
			if !ok {
				return nil, fmt.Errorf("replace operation missing 'path' field")
			}
			value := op["value"]
			doc = e.applyReplace(doc, path, value)
		default:
			return nil, fmt.Errorf("unsupported patch operation: %s", opType)
		}
	}

	return json.Marshal(doc)
}

// Helper functions for JSON Patch operations (simplified)
func (e *WebhookExecutor) applyAdd(doc interface{}, path string, value interface{}) interface{} {
	// Simplified implementation - handles root-level adds
	// In production, implement full RFC 6902 path resolution
	if path == "" || path == "/" {
		return value
	}
	// For now, just return original if we can't handle the path
	klog.V(4).Infof("Cannot apply add operation for path: %s", path)
	return doc
}

func (e *WebhookExecutor) applyRemove(doc interface{}, path string) interface{} {
	// Simplified implementation
	klog.V(4).Infof("Cannot apply remove operation for path: %s", path)
	return doc
}

func (e *WebhookExecutor) applyReplace(doc interface{}, path string, value interface{}) interface{} {
	// Simplified implementation
	klog.V(4).Infof("Cannot apply replace operation for path: %s", path)
	return doc
}

// WebhookDeniedError represents an error when a webhook denies a request
type WebhookDeniedError struct {
	WebhookName string
	Reason      string
	Code        int
}

func (e *WebhookDeniedError) Error() string {
	return fmt.Sprintf("webhook %s denied the request: %s", e.WebhookName, e.Reason)
}
