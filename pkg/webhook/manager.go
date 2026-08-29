package webhook

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sync"
	"time"

	admissionregistrationv1 "k8s.io/api/admissionregistration/v1"
	"k8s.io/klog/v2"
)

// WebhookConfig represents a tenant-specific mutating webhook configuration
type WebhookConfig struct {
	TenantID       string
	Name           string
	Namespace      string
	ServiceName    string
	ServicePort    int32
	Path           string
	CABundle       []byte
	Rules          []admissionregistrationv1.RuleWithOperations
	FailurePolicy  admissionregistrationv1.FailurePolicyType
	SideEffects    *admissionregistrationv1.SideEffectClass
	TimeoutSeconds *int32
}

// Manager manages tenant-specific webhook configurations
type Manager struct {
	webhooks map[string][]*WebhookConfig // tenantID -> webhooks
	mu       sync.RWMutex
}

// NewManager creates a new webhook manager
func NewManager() *Manager {
	return &Manager{
		webhooks: make(map[string][]*WebhookConfig),
	}
}

// AddWebhook adds a webhook configuration for a tenant
func (m *Manager) AddWebhook(config *WebhookConfig) error {
	if config == nil {
		return fmt.Errorf("webhook config cannot be nil")
	}
	if config.TenantID == "" {
		return fmt.Errorf("tenantID cannot be empty")
	}
	if config.Name == "" {
		return fmt.Errorf("webhook name cannot be empty")
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	m.webhooks[config.TenantID] = append(m.webhooks[config.TenantID], config)
	klog.V(4).Infof("Added webhook %s for tenant %s", config.Name, config.TenantID)
	return nil
}

// RemoveWebhook removes a webhook configuration by name and tenant
func (m *Manager) RemoveWebhook(tenantID, name string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	webhooks, exists := m.webhooks[tenantID]
	if !exists {
		return fmt.Errorf("no webhooks found for tenant %s", tenantID)
	}

	found := false
	newWebhooks := make([]*WebhookConfig, 0, len(webhooks))
	for _, wh := range webhooks {
		if wh.Name == name {
			found = true
			continue
		}
		newWebhooks = append(newWebhooks, wh)
	}

	if !found {
		return fmt.Errorf("webhook %s not found for tenant %s", name, tenantID)
	}

	if len(newWebhooks) == 0 {
		delete(m.webhooks, tenantID)
	} else {
		m.webhooks[tenantID] = newWebhooks
	}

	klog.V(4).Infof("Removed webhook %s for tenant %s", name, tenantID)
	return nil
}

// GetWebhooksForTenant returns all webhooks for a specific tenant
func (m *Manager) GetWebhooksForTenant(tenantID string) []*WebhookConfig {
	m.mu.RLock()
	defer m.mu.RUnlock()

	webhooks, exists := m.webhooks[tenantID]
	if !exists {
		return nil
	}

	// Return a copy to prevent external modification
	result := make([]*WebhookConfig, len(webhooks))
	copy(result, webhooks)
	return result
}

// GetMatchingWebhooks returns webhooks that match the given resource attributes
func (m *Manager) GetMatchingWebhooks(tenantID string, group, version, resource string, operation admissionregistrationv1.OperationType) []*WebhookConfig {
	webhooks := m.GetWebhooksForTenant(tenantID)
	var matching []*WebhookConfig

	for _, wh := range webhooks {
		if m.matchesRule(wh.Rules, group, version, resource, operation) {
			matching = append(matching, wh)
		}
	}

	return matching
}

// matchesRule checks if any rule in the webhook matches the given resource
func (m *Manager) matchesRule(rules []admissionregistrationv1.RuleWithOperations, group, version, resource string, operation admissionregistrationv1.OperationType) bool {
	for _, rule := range rules {
		// Check operations
		opMatch := false
		for _, op := range rule.Operations {
			if op == operation || op == admissionregistrationv1.OperationAll {
				opMatch = true
				break
			}
		}
		if !opMatch {
			continue
		}

		// Check API groups
		apiMatch := false
		for _, g := range rule.APIGroups {
			if g == "*" || g == group {
				apiMatch = true
				break
			}
		}
		if !apiMatch {
			continue
		}

		// Check API versions
		versionMatch := false
		for _, v := range rule.APIVersions {
			if v == "*" || v == version {
				versionMatch = true
				break
			}
		}
		if !versionMatch {
			continue
		}

		// Check resources
		resourceMatch := false
		for _, r := range rule.Resources {
			if r == "*" || r == resource || r == resource+"/*" {
				resourceMatch = true
				break
			}
		}
		if !resourceMatch {
			continue
		}

		return true
	}

	return false
}

// ResolveWebhookURL resolves the webhook service URL
func (m *Manager) ResolveWebhookURL(config *WebhookConfig, tenantNamespace string) (*url.URL, error) {
	if config.ServiceName == "" {
		return nil, fmt.Errorf("service name is required")
	}

	// Construct service FQDN
	// For tenant isolation, we use the tenant's virtual namespace
	ns := tenantNamespace
	if config.Namespace != "" {
		ns = config.Namespace
	}

	serviceFQDN := fmt.Sprintf("%s.%s.svc.cluster.local", config.ServiceName, ns)
	path := config.Path
	if path == "" {
		path = "/"
	}

	urlStr := fmt.Sprintf("https://%s:%d%s", serviceFQDN, config.ServicePort, path)
	return url.Parse(urlStr)
}

// ExecuteWebhook executes a webhook against the given review payload
func (m *Manager) ExecuteWebhook(ctx context.Context, config *WebhookConfig, reviewPayload []byte, tenantNamespace string) ([]byte, error) {
	webhookURL, err := m.ResolveWebhookURL(config, tenantNamespace)
	if err != nil {
		return nil, fmt.Errorf("failed to resolve webhook URL: %w", err)
	}

	timeout := 5 * time.Second
	if config.TimeoutSeconds != nil && *config.TimeoutSeconds > 0 {
		timeout = time.Duration(*config.TimeoutSeconds) * time.Second
	}

	// Create HTTP client with TLS config
	// Note: In production, you'd configure TLS with the CA bundle
	client := &http.Client{
		Timeout: timeout,
	}

	// Execute webhook
	req, err := http.NewRequestWithContext(ctx, "POST", webhookURL.String(), bytes.NewReader(reviewPayload))
	if err != nil {
		return nil, fmt.Errorf("failed to create webhook request: %w", err)
	}

	req.Header.Set("Content-Type", "application/json")

	resp, err := client.Do(req)
	if err != nil {
		if config.FailurePolicy == admissionregistrationv1.Ignore {
			klog.V(4).Infof("Ignoring webhook failure for %s: %v", config.Name, err)
			return reviewPayload, nil
		}
		return nil, fmt.Errorf("webhook execution failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		if config.FailurePolicy == admissionregistrationv1.Ignore {
			klog.V(4).Infof("Ignoring webhook non-200 response for %s: %d", config.Name, resp.StatusCode)
			return reviewPayload, nil
		}
		return nil, fmt.Errorf("webhook returned non-200 status: %d", resp.StatusCode)
	}

	responseBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read webhook response: %w", err)
	}

	return responseBody, nil
}

// ListWebhookConfigs lists all webhook configurations (for debugging/admin)
func (m *Manager) ListWebhookConfigs() map[string][]*WebhookConfig {
	m.mu.RLock()
	defer m.mu.RUnlock()

	result := make(map[string][]*WebhookConfig)
	for k, v := range m.webhooks {
		configs := make([]*WebhookConfig, len(v))
		copy(configs, v)
		result[k] = configs
	}
	return result
}

// Clear clears all webhook configurations
func (m *Manager) Clear() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.webhooks = make(map[string][]*WebhookConfig)
}
