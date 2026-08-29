package webhook

import (
	"context"
	"testing"

	admissionregistrationv1 "k8s.io/api/admissionregistration/v1"
)

func TestAddWebhook(t *testing.T) {
	mgr := NewManager()

	config := &WebhookConfig{
		TenantID:    "tenant-a",
		Name:        "test-webhook",
		ServiceName: "webhook-service",
		ServicePort: 443,
	}

	err := mgr.AddWebhook(config)
	if err != nil {
		t.Fatalf("Failed to add webhook: %v", err)
	}

	webhooks := mgr.GetWebhooksForTenant("tenant-a")
	if len(webhooks) != 1 {
		t.Fatalf("Expected 1 webhook, got %d", len(webhooks))
	}

	if webhooks[0].Name != "test-webhook" {
		t.Errorf("Expected webhook name 'test-webhook', got '%s'", webhooks[0].Name)
	}
}

func TestAddWebhookValidation(t *testing.T) {
	mgr := NewManager()

	// Test nil config
	err := mgr.AddWebhook(nil)
	if err == nil {
		t.Error("Expected error for nil config")
	}

	// Test empty tenantID
	err = mgr.AddWebhook(&WebhookConfig{Name: "test"})
	if err == nil {
		t.Error("Expected error for empty tenantID")
	}

	// Test empty name
	err = mgr.AddWebhook(&WebhookConfig{TenantID: "tenant-a"})
	if err == nil {
		t.Error("Expected error for empty name")
	}
}

func TestRemoveWebhook(t *testing.T) {
	mgr := NewManager()

	config1 := &WebhookConfig{
		TenantID:    "tenant-a",
		Name:        "webhook-1",
		ServiceName: "service-1",
	}
	config2 := &WebhookConfig{
		TenantID:    "tenant-a",
		Name:        "webhook-2",
		ServiceName: "service-2",
	}

	mgr.AddWebhook(config1)
	mgr.AddWebhook(config2)

	// Remove one webhook
	err := mgr.RemoveWebhook("tenant-a", "webhook-1")
	if err != nil {
		t.Fatalf("Failed to remove webhook: %v", err)
	}

	webhooks := mgr.GetWebhooksForTenant("tenant-a")
	if len(webhooks) != 1 {
		t.Fatalf("Expected 1 webhook after removal, got %d", len(webhooks))
	}
	if webhooks[0].Name != "webhook-2" {
		t.Errorf("Expected webhook-2, got %s", webhooks[0].Name)
	}

	// Remove last webhook
	err = mgr.RemoveWebhook("tenant-a", "webhook-2")
	if err != nil {
		t.Fatalf("Failed to remove last webhook: %v", err)
	}

	webhooks = mgr.GetWebhooksForTenant("tenant-a")
	if webhooks != nil {
		t.Errorf("Expected nil webhooks after removing all, got %v", webhooks)
	}
}

func TestRemoveWebhookErrors(t *testing.T) {
	mgr := NewManager()

	// Test non-existent tenant
	err := mgr.RemoveWebhook("non-existent", "webhook")
	if err == nil {
		t.Error("Expected error for non-existent tenant")
	}

	// Add a webhook and try to remove non-existent one
	mgr.AddWebhook(&WebhookConfig{
		TenantID: "tenant-a",
		Name:     "webhook-1",
	})
	err = mgr.RemoveWebhook("tenant-a", "non-existent")
	if err == nil {
		t.Error("Expected error for non-existent webhook")
	}
}

func TestGetMatchingWebhooks(t *testing.T) {
	mgr := NewManager()

	rules := []admissionregistrationv1.RuleWithOperations{
		{
			Operations: []admissionregistrationv1.OperationType{
				admissionregistrationv1.Create,
				admissionregistrationv1.Update,
			},
			Rule: admissionregistrationv1.Rule{
				APIGroups:   []string{""},
				APIVersions: []string{"v1"},
				Resources:   []string{"pods"},
			},
		},
	}

	mgr.AddWebhook(&WebhookConfig{
		TenantID:    "tenant-a",
		Name:        "pod-webhook",
		ServiceName: "webhook-svc",
		Rules:       rules,
	})

	// Test matching
	matching := mgr.GetMatchingWebhooks("tenant-a", "", "v1", "pods", admissionregistrationv1.Create)
	if len(matching) != 1 {
		t.Fatalf("Expected 1 matching webhook, got %d", len(matching))
	}

	// Test non-matching operation
	matching = mgr.GetMatchingWebhooks("tenant-a", "", "v1", "pods", admissionregistrationv1.Delete)
	if len(matching) != 0 {
		t.Fatalf("Expected 0 matching webhooks for delete, got %d", len(matching))
	}

	// Test non-matching resource
	matching = mgr.GetMatchingWebhooks("tenant-a", "", "v1", "services", admissionregistrationv1.Create)
	if len(matching) != 0 {
		t.Fatalf("Expected 0 matching webhooks for services, got %d", len(matching))
	}
}

func TestMatchesRule(t *testing.T) {
	mgr := NewManager()

	rules := []admissionregistrationv1.RuleWithOperations{
		{
			Operations: []admissionregistrationv1.OperationType{
				admissionregistrationv1.Create,
			},
			Rule: admissionregistrationv1.Rule{
				APIGroups:   []string{"apps"},
				APIVersions: []string{"v1"},
				Resources:   []string{"deployments"},
			},
		},
		{
			Operations: []admissionregistrationv1.OperationType{
				admissionregistrationv1.Update,
			},
			Rule: admissionregistrationv1.Rule{
				APIGroups:   []string{""},
				APIVersions: []string{"v1"},
				Resources:   []string{"pods"},
			},
		},
	}

	// Test specific rule match
	if !mgr.matchesRule(rules, "apps", "v1", "deployments", admissionregistrationv1.Create) {
		t.Error("Expected match for specific rule")
	}

	// Test no match for different operation
	if mgr.matchesRule(rules, "apps", "v1", "deployments", admissionregistrationv1.Delete) {
		t.Error("Did not expect match for delete operation on first rule")
	}

	// Test no match for different resource
	if mgr.matchesRule(rules, "apps", "v1", "services", admissionregistrationv1.Create) {
		t.Error("Did not expect match for services")
	}
}

func TestResolveWebhookURL(t *testing.T) {
	mgr := NewManager()

	config := &WebhookConfig{
		ServiceName: "webhook-svc",
		ServicePort: 8443,
		Path:        "/validate",
	}

	url, err := mgr.ResolveWebhookURL(config, "tenant-a-ns")
	if err != nil {
		t.Fatalf("Failed to resolve URL: %v", err)
	}

	expected := "https://webhook-svc.tenant-a-ns.svc.cluster.local:8443/validate"
	if url.String() != expected {
		t.Errorf("Expected URL %s, got %s", expected, url.String())
	}

	// Test default path
	config.Path = ""
	url, err = mgr.ResolveWebhookURL(config, "tenant-a-ns")
	if err != nil {
		t.Fatalf("Failed to resolve URL with default path: %v", err)
	}
	if url.Path != "/" {
		t.Errorf("Expected default path '/', got %s", url.Path)
	}
}

func TestListWebhookConfigs(t *testing.T) {
	mgr := NewManager()

	mgr.AddWebhook(&WebhookConfig{
		TenantID: "tenant-a",
		Name:     "webhook-1",
	})
	mgr.AddWebhook(&WebhookConfig{
		TenantID: "tenant-b",
		Name:     "webhook-2",
	})

	allConfigs := mgr.ListWebhookConfigs()

	if len(allConfigs) != 2 {
		t.Fatalf("Expected 2 tenants, got %d", len(allConfigs))
	}

	if len(allConfigs["tenant-a"]) != 1 {
		t.Errorf("Expected 1 webhook for tenant-a, got %d", len(allConfigs["tenant-a"]))
	}

	if len(allConfigs["tenant-b"]) != 1 {
		t.Errorf("Expected 1 webhook for tenant-b, got %d", len(allConfigs["tenant-b"]))
	}
}

func TestClear(t *testing.T) {
	mgr := NewManager()

	mgr.AddWebhook(&WebhookConfig{
		TenantID: "tenant-a",
		Name:     "webhook-1",
	})
	mgr.AddWebhook(&WebhookConfig{
		TenantID: "tenant-b",
		Name:     "webhook-2",
	})

	mgr.Clear()

	allConfigs := mgr.ListWebhookConfigs()
	if len(allConfigs) != 0 {
		t.Errorf("Expected 0 webhooks after clear, got %d", len(allConfigs))
	}
}

func TestExecuteWebhook(t *testing.T) {
	mgr := NewManager()

	ctx := context.Background()
	config := &WebhookConfig{
		ServiceName:   "test-svc",
		ServicePort:   443,
		FailurePolicy: admissionregistrationv1.Ignore,
	}

	// This test will fail to connect (no real service), but should be ignored
	payload := []byte(`{"apiVersion":"admission.k8s.io/v1","kind":"AdmissionReview"}`)
	result, err := mgr.ExecuteWebhook(ctx, config, payload, "tenant-ns")
	if err != nil {
		// Expected to fail since there's no real service
		t.Logf("Webhook execution failed as expected (no real service): %v", err)
	} else {
		// If it didn't fail, result should be the original payload (ignored failure)
		if string(result) != string(payload) {
			t.Error("Expected original payload on ignore failure")
		}
	}
}
