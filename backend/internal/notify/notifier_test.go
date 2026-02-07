package notify

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"log/slog"

	"github.com/jonty/sam/internal/alert"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func testNotification() alert.Notification {
	return alert.Notification{
		ServiceID: "svc-123",
		RuleName:  "High Latency",
		Status:    "firing",
		Message:   "Latency exceeded 500ms threshold",
		Timestamp: time.Date(2025, 1, 15, 10, 30, 0, 0, time.UTC),
	}
}

func TestDingTalkNotifier_Type(t *testing.T) {
	n := NewDingTalkNotifier(slog.Default())
	assert.Equal(t, "dingtalk", n.Type())
}

func TestDingTalkNotifier_Send(t *testing.T) {
	var receivedBody dingtalkMessage

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodPost, r.Method)
		assert.Equal(t, "application/json", r.Header.Get("Content-Type"))

		err := json.NewDecoder(r.Body).Decode(&receivedBody)
		require.NoError(t, err)

		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	n := NewDingTalkNotifier(slog.Default())
	ctx := alert.WithChannelURL(context.Background(), srv.URL)

	err := n.Send(ctx, testNotification())
	require.NoError(t, err)

	assert.Equal(t, "markdown", receivedBody.MsgType)
	assert.Contains(t, receivedBody.Markdown.Title, "firing")
	assert.Contains(t, receivedBody.Markdown.Text, "High Latency")
	assert.Contains(t, receivedBody.Markdown.Text, "svc-123")
}

func TestDingTalkNotifier_SendResolved(t *testing.T) {
	var receivedBody dingtalkMessage

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		err := json.NewDecoder(r.Body).Decode(&receivedBody)
		require.NoError(t, err)
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	n := NewDingTalkNotifier(slog.Default())
	ctx := alert.WithChannelURL(context.Background(), srv.URL)

	notif := testNotification()
	notif.Status = "resolved"

	err := n.Send(ctx, notif)
	require.NoError(t, err)

	assert.Contains(t, receivedBody.Markdown.Title, "resolved")
}

func TestDingTalkNotifier_NoURL(t *testing.T) {
	n := NewDingTalkNotifier(slog.Default())
	err := n.Send(context.Background(), testNotification())
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "URL not found")
}

func TestDingTalkNotifier_ServerError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()

	n := NewDingTalkNotifier(slog.Default())
	n.maxRetries = 1
	ctx := alert.WithChannelURL(context.Background(), srv.URL)

	err := n.Send(ctx, testNotification())
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "failed after")
}

func TestFeishuNotifier_Type(t *testing.T) {
	n := NewFeishuNotifier(slog.Default())
	assert.Equal(t, "feishu", n.Type())
}

func TestFeishuNotifier_Send(t *testing.T) {
	var receivedBody feishuMessage

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodPost, r.Method)
		assert.Equal(t, "application/json", r.Header.Get("Content-Type"))

		err := json.NewDecoder(r.Body).Decode(&receivedBody)
		require.NoError(t, err)

		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	n := NewFeishuNotifier(slog.Default())
	ctx := alert.WithChannelURL(context.Background(), srv.URL)

	err := n.Send(ctx, testNotification())
	require.NoError(t, err)

	assert.Equal(t, "interactive", receivedBody.MsgType)
	assert.Equal(t, "red", receivedBody.Card.Header.Template)
	assert.Contains(t, receivedBody.Card.Header.Title.Content, "firing")
	require.Len(t, receivedBody.Card.Elements, 1)
	assert.Contains(t, receivedBody.Card.Elements[0].Text.Content, "High Latency")
	assert.Contains(t, receivedBody.Card.Elements[0].Text.Content, "svc-123")
}

func TestFeishuNotifier_SendResolved(t *testing.T) {
	var receivedBody feishuMessage

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		err := json.NewDecoder(r.Body).Decode(&receivedBody)
		require.NoError(t, err)
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	n := NewFeishuNotifier(slog.Default())
	ctx := alert.WithChannelURL(context.Background(), srv.URL)

	notif := testNotification()
	notif.Status = "resolved"

	err := n.Send(ctx, notif)
	require.NoError(t, err)

	assert.Equal(t, "green", receivedBody.Card.Header.Template)
	assert.Contains(t, receivedBody.Card.Header.Title.Content, "resolved")
}

func TestFeishuNotifier_NoURL(t *testing.T) {
	n := NewFeishuNotifier(slog.Default())
	err := n.Send(context.Background(), testNotification())
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "URL not found")
}

func TestFeishuNotifier_ServerError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()

	n := NewFeishuNotifier(slog.Default())
	n.maxRetries = 1
	ctx := alert.WithChannelURL(context.Background(), srv.URL)

	err := n.Send(ctx, testNotification())
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "failed after")
}

// Verify both notifiers implement the alert.Notifier interface.
var (
	_ alert.Notifier = (*DingTalkNotifier)(nil)
	_ alert.Notifier = (*FeishuNotifier)(nil)
)

func TestDingTalkNotifier_SendWithSign(t *testing.T) {
	var requestURL string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requestURL = r.URL.String()
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	n := NewDingTalkNotifier(slog.Default())
	ctx := alert.WithChannelURL(context.Background(), srv.URL+"?access_token=test123")
	ctx = alert.WithChannelSecret(ctx, "my-dingtalk-secret")

	err := n.Send(ctx, testNotification())
	require.NoError(t, err)

	// URL should have timestamp and sign appended.
	assert.Contains(t, requestURL, "access_token=test123")
	assert.Contains(t, requestURL, "timestamp=")
	assert.Contains(t, requestURL, "sign=")
}

func TestDingTalkNotifier_SendWithoutSign(t *testing.T) {
	var requestURL string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requestURL = r.URL.String()
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	n := NewDingTalkNotifier(slog.Default())
	ctx := alert.WithChannelURL(context.Background(), srv.URL+"?access_token=test123")
	// No secret set.

	err := n.Send(ctx, testNotification())
	require.NoError(t, err)

	// URL should NOT have sign params.
	assert.NotContains(t, requestURL, "timestamp=")
	assert.NotContains(t, requestURL, "sign=")
}

func TestDingTalkSign(t *testing.T) {
	// Verify the sign function produces a non-empty base64 string.
	sign := dingtalkSign(1234567890000, "test-secret")
	assert.NotEmpty(t, sign)
	// Should be valid base64.
	assert.NotContains(t, sign, " ")
}

func TestFeishuNotifier_SendWithSign(t *testing.T) {
	var receivedBody feishuMessage

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		err := json.NewDecoder(r.Body).Decode(&receivedBody)
		require.NoError(t, err)
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	n := NewFeishuNotifier(slog.Default())
	ctx := alert.WithChannelURL(context.Background(), srv.URL)
	ctx = alert.WithChannelSecret(ctx, "my-feishu-secret")

	err := n.Send(ctx, testNotification())
	require.NoError(t, err)

	// Body should have timestamp and sign fields.
	assert.NotEmpty(t, receivedBody.Timestamp)
	assert.NotEmpty(t, receivedBody.Sign)
	assert.Equal(t, "interactive", receivedBody.MsgType)
}

func TestFeishuNotifier_SendWithoutSign(t *testing.T) {
	var receivedBody feishuMessage

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		err := json.NewDecoder(r.Body).Decode(&receivedBody)
		require.NoError(t, err)
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	n := NewFeishuNotifier(slog.Default())
	ctx := alert.WithChannelURL(context.Background(), srv.URL)
	// No secret set.

	err := n.Send(ctx, testNotification())
	require.NoError(t, err)

	// Body should NOT have timestamp/sign.
	assert.Empty(t, receivedBody.Timestamp)
	assert.Empty(t, receivedBody.Sign)
}

func TestFeishuSign(t *testing.T) {
	sign := feishuSign(1234567890, "test-secret")
	assert.NotEmpty(t, sign)
	assert.NotContains(t, sign, " ")
}
