package alert

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"sync"
	"time"

	"github.com/jonty/sam/internal/domain"
)

// Notification represents an alert notification to be sent.
type Notification struct {
	ServiceID string             `json:"service_id"`
	RuleName  string             `json:"rule_name"`
	Status    string             `json:"status"` // "firing" or "resolved"
	Message   string             `json:"message"`
	Timestamp time.Time          `json:"timestamp"`
}

// Notifier defines the interface for sending alert notifications.
type Notifier interface {
	// Send delivers a notification to its destination.
	Send(ctx context.Context, notification Notification) error
	// Type returns the channel type this notifier handles (e.g., "webhook").
	Type() string
}

// WebhookNotifier sends notifications via HTTP POST to a configured URL.
type WebhookNotifier struct {
	client  *http.Client
	logger  *slog.Logger
	maxRetries int
}

// NewWebhookNotifier creates a new WebhookNotifier with a default timeout.
func NewWebhookNotifier(logger *slog.Logger) *WebhookNotifier {
	return &WebhookNotifier{
		client: &http.Client{
			Timeout: 10 * time.Second,
		},
		logger:     logger,
		maxRetries: 3,
	}
}

// Type returns "webhook".
func (w *WebhookNotifier) Type() string {
	return "webhook"
}

// Send posts the notification as JSON to the given URL with retry logic.
// The URL is extracted from the notification context or must be provided.
// This method is called by the NotifierRegistry which passes the URL.
func (w *WebhookNotifier) Send(ctx context.Context, notification Notification) error {
	url, ok := ctx.Value(webhookURLKey).(string)
	if !ok || url == "" {
		return fmt.Errorf("webhook URL not found in context")
	}

	payload, err := json.Marshal(notification)
	if err != nil {
		return fmt.Errorf("marshaling notification: %w", err)
	}

	var lastErr error
	for attempt := 0; attempt < w.maxRetries; attempt++ {
		if attempt > 0 {
			// Exponential backoff: 1s, 2s, 4s.
			backoff := time.Duration(1<<uint(attempt-1)) * time.Second
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(backoff):
			}
		}

		req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(payload))
		if err != nil {
			return fmt.Errorf("creating request: %w", err)
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-SAM-Event", notification.Status)

		resp, err := w.client.Do(req)
		if err != nil {
			lastErr = fmt.Errorf("attempt %d: %w", attempt+1, err)
			w.logger.Warn("webhook send failed, retrying",
				"attempt", attempt+1,
				"url", url,
				"error", err,
			)
			continue
		}
		resp.Body.Close()

		if resp.StatusCode >= 200 && resp.StatusCode < 300 {
			return nil
		}

		lastErr = fmt.Errorf("attempt %d: unexpected status code %d", attempt+1, resp.StatusCode)
		w.logger.Warn("webhook returned non-2xx status, retrying",
			"attempt", attempt+1,
			"url", url,
			"status_code", resp.StatusCode,
		)
	}

	return fmt.Errorf("webhook send failed after %d attempts: %w", w.maxRetries, lastErr)
}

// webhookURLContextKey is an unexported type for context keys.
type webhookURLContextKey string

const webhookURLKey webhookURLContextKey = "webhook_url"

// WithWebhookURL adds a webhook URL to the context.
// Deprecated: Use WithChannelURL instead.
func WithWebhookURL(ctx context.Context, url string) context.Context {
	return context.WithValue(ctx, webhookURLKey, url)
}

// channelURLKey is the context key for generic channel URLs.
type channelURLContextKey string

const channelURLKey channelURLContextKey = "channel_url"

// WithChannelURL adds a notification channel URL to the context.
func WithChannelURL(ctx context.Context, url string) context.Context {
	return context.WithValue(ctx, channelURLKey, url)
}

// ChannelURLFromContext extracts the notification channel URL from the context.
func ChannelURLFromContext(ctx context.Context) (string, bool) {
	url, ok := ctx.Value(channelURLKey).(string)
	return url, ok && url != ""
}

// channelSecretKey is the context key for channel secrets (signing keys).
type channelSecretContextKey string

const channelSecretKey channelSecretContextKey = "channel_secret"

// WithChannelSecret adds a notification channel secret to the context.
func WithChannelSecret(ctx context.Context, secret string) context.Context {
	return context.WithValue(ctx, channelSecretKey, secret)
}

// ChannelSecretFromContext extracts the notification channel secret from the context.
func ChannelSecretFromContext(ctx context.Context) (string, bool) {
	s, ok := ctx.Value(channelSecretKey).(string)
	return s, ok && s != ""
}

// NotifierRegistry dispatches notifications to matching notifiers by channel type.
type NotifierRegistry struct {
	mu        sync.RWMutex
	notifiers map[string]Notifier
	logger    *slog.Logger
}

// NewNotifierRegistry creates a new NotifierRegistry.
func NewNotifierRegistry(logger *slog.Logger) *NotifierRegistry {
	return &NotifierRegistry{
		notifiers: make(map[string]Notifier),
		logger:    logger,
	}
}

// Register adds a notifier for a given channel type.
func (nr *NotifierRegistry) Register(notifier Notifier) {
	nr.mu.Lock()
	defer nr.mu.Unlock()
	nr.notifiers[notifier.Type()] = notifier
}

// Notify sends a notification to all channels configured for the given rule.
func (nr *NotifierRegistry) Notify(ctx context.Context, rule *domain.AlertRule, notification Notification) {
	nr.mu.RLock()
	defer nr.mu.RUnlock()

	for _, ch := range rule.NotifyChannels {
		notifier, ok := nr.notifiers[ch.Type]
		if !ok {
			nr.logger.Warn("no notifier registered for channel type",
				"type", ch.Type,
				"rule_id", rule.ID,
			)
			continue
		}

		// Prepare context with channel-specific data.
		notifyCtx := ctx
		if ch.URL != "" {
			// Legacy webhook support.
			if ch.Type == "webhook" {
				notifyCtx = WithWebhookURL(notifyCtx, ch.URL)
			}
			// Generic channel URL for all notifiers.
			notifyCtx = WithChannelURL(notifyCtx, ch.URL)
		}
		if ch.Secret != "" {
			notifyCtx = WithChannelSecret(notifyCtx, ch.Secret)
		}

		go func(n Notifier, nCtx context.Context, notif Notification) {
			if err := n.Send(nCtx, notif); err != nil {
				nr.logger.Error("failed to send notification",
					"error", err,
					"type", n.Type(),
					"rule_name", notif.RuleName,
				)
			}
		}(notifier, notifyCtx, notification)
	}
}
