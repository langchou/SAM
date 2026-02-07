package alert

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jonty/sam/internal/domain"
)

func TestWebhookNotifier_Type(t *testing.T) {
	wn := NewWebhookNotifier(testLogger())
	assert.Equal(t, "webhook", wn.Type())
}

func TestWebhookNotifier_SendSuccess(t *testing.T) {
	var receivedBody Notification
	var receivedEventHeader string

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		receivedEventHeader = r.Header.Get("X-SAM-Event")
		assert.Equal(t, "application/json", r.Header.Get("Content-Type"))
		err := json.NewDecoder(r.Body).Decode(&receivedBody)
		assert.NoError(t, err)
		w.WriteHeader(http.StatusOK)
	}))
	defer ts.Close()

	wn := NewWebhookNotifier(testLogger())

	notification := Notification{
		ServiceID: "svc-1",
		RuleName:  "Test Rule",
		Status:    "firing",
		Message:   "Alert triggered",
		Timestamp: time.Now(),
	}

	ctx := WithWebhookURL(context.Background(), ts.URL)
	err := wn.Send(ctx, notification)
	require.NoError(t, err)

	assert.Equal(t, "svc-1", receivedBody.ServiceID)
	assert.Equal(t, "Test Rule", receivedBody.RuleName)
	assert.Equal(t, "firing", receivedBody.Status)
	assert.Equal(t, "firing", receivedEventHeader)
}

func TestWebhookNotifier_SendRetries(t *testing.T) {
	var attempts int32

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		count := atomic.AddInt32(&attempts, 1)
		if count < 3 {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer ts.Close()

	wn := NewWebhookNotifier(testLogger())
	// Override retry delays for faster tests by using a short-lived client.
	wn.client = &http.Client{Timeout: 5 * time.Second}

	notification := Notification{
		ServiceID: "svc-retry",
		RuleName:  "Retry Rule",
		Status:    "firing",
		Message:   "Will retry",
		Timestamp: time.Now(),
	}

	ctx := WithWebhookURL(context.Background(), ts.URL)
	err := wn.Send(ctx, notification)
	require.NoError(t, err)
	assert.Equal(t, int32(3), atomic.LoadInt32(&attempts))
}

func TestWebhookNotifier_SendAllRetriesFail(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer ts.Close()

	wn := NewWebhookNotifier(testLogger())

	notification := Notification{
		ServiceID: "svc-fail",
		RuleName:  "Fail Rule",
		Status:    "firing",
		Message:   "Will fail",
		Timestamp: time.Now(),
	}

	ctx := WithWebhookURL(context.Background(), ts.URL)
	err := wn.Send(ctx, notification)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "webhook send failed after 3 attempts")
}

func TestWebhookNotifier_SendMissingURL(t *testing.T) {
	wn := NewWebhookNotifier(testLogger())

	notification := Notification{
		ServiceID: "svc-1",
		RuleName:  "Test",
		Status:    "firing",
		Message:   "No URL",
		Timestamp: time.Now(),
	}

	err := wn.Send(context.Background(), notification)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "webhook URL not found")
}

func TestNotifierRegistry_Register(t *testing.T) {
	nr := NewNotifierRegistry(testLogger())
	wn := NewWebhookNotifier(testLogger())
	nr.Register(wn)

	nr.mu.RLock()
	_, exists := nr.notifiers["webhook"]
	nr.mu.RUnlock()
	assert.True(t, exists)
}

func TestNotifierRegistry_Notify(t *testing.T) {
	var received atomic.Int32

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		received.Add(1)
		w.WriteHeader(http.StatusOK)
	}))
	defer ts.Close()

	nr := NewNotifierRegistry(testLogger())
	nr.Register(NewWebhookNotifier(testLogger()))

	rule := &domain.AlertRule{
		ID:        "rule-notify",
		ServiceID: "svc-1",
		Name:      "Notify Test",
		NotifyChannels: []domain.NotifyChannel{
			{Type: "webhook", URL: ts.URL},
		},
	}

	notification := Notification{
		ServiceID: "svc-1",
		RuleName:  "Notify Test",
		Status:    "firing",
		Message:   "Alert!",
		Timestamp: time.Now(),
	}

	nr.Notify(context.Background(), rule, notification)

	// Wait for async notification delivery.
	time.Sleep(200 * time.Millisecond)
	assert.Equal(t, int32(1), received.Load())
}

func TestNotifierRegistry_NotifyUnknownType(t *testing.T) {
	nr := NewNotifierRegistry(testLogger())

	rule := &domain.AlertRule{
		ID:        "rule-unknown",
		ServiceID: "svc-1",
		Name:      "Unknown Type",
		NotifyChannels: []domain.NotifyChannel{
			{Type: "slack", Channel: "#alerts"},
		},
	}

	notification := Notification{
		ServiceID: "svc-1",
		RuleName:  "Unknown Type",
		Status:    "firing",
		Message:   "Alert!",
		Timestamp: time.Now(),
	}

	// Should not panic, just log a warning.
	nr.Notify(context.Background(), rule, notification)
}

func TestWithWebhookURL(t *testing.T) {
	ctx := WithWebhookURL(context.Background(), "https://example.com/webhook")
	url, ok := ctx.Value(webhookURLKey).(string)
	require.True(t, ok)
	assert.Equal(t, "https://example.com/webhook", url)
}
