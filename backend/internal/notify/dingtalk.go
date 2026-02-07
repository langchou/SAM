// Package notify provides notification channel implementations for the alert system.
package notify

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/jonty/sam/internal/alert"
)

// DingTalkNotifier sends notifications to DingTalk (钉钉) via robot webhook.
type DingTalkNotifier struct {
	client     *http.Client
	logger     *slog.Logger
	maxRetries int
}

// NewDingTalkNotifier creates a new DingTalk notifier.
func NewDingTalkNotifier(logger *slog.Logger) *DingTalkNotifier {
	return &DingTalkNotifier{
		client: &http.Client{
			Timeout: 10 * time.Second,
		},
		logger:     logger,
		maxRetries: 3,
	}
}

// Type returns "dingtalk".
func (d *DingTalkNotifier) Type() string {
	return "dingtalk"
}

// dingtalkMessage is the DingTalk robot webhook message format.
type dingtalkMessage struct {
	MsgType  string           `json:"msgtype"`
	Markdown dingtalkMarkdown `json:"markdown"`
}

type dingtalkMarkdown struct {
	Title string `json:"title"`
	Text  string `json:"text"`
}

// dingtalkSign computes the HMAC-SHA256 signature for DingTalk webhook.
// Algorithm: sign = base64(hmac_sha256(secret, timestamp + "\n" + secret))
func dingtalkSign(timestamp int64, secret string) string {
	stringToSign := fmt.Sprintf("%d\n%s", timestamp, secret)
	h := hmac.New(sha256.New, []byte(secret))
	h.Write([]byte(stringToSign))
	return base64.StdEncoding.EncodeToString(h.Sum(nil))
}

// Send posts the notification to DingTalk via robot webhook.
func (d *DingTalkNotifier) Send(ctx context.Context, notification alert.Notification) error {
	webhookURL, ok := alert.ChannelURLFromContext(ctx)
	if !ok {
		return fmt.Errorf("dingtalk webhook URL not found in context")
	}

	// If a secret is configured, append timestamp & sign to the URL.
	if secret, hasSecret := alert.ChannelSecretFromContext(ctx); hasSecret {
		ts := time.Now().UnixMilli()
		sign := dingtalkSign(ts, secret)
		sep := "&"
		if !urlHasQuery(webhookURL) {
			sep = "?"
		}
		webhookURL = fmt.Sprintf("%s%stimestamp=%s&sign=%s", webhookURL, sep,
			strconv.FormatInt(ts, 10), url.QueryEscape(sign))
	}

	title := fmt.Sprintf("SAM Alert: %s", notification.Status)
	emoji := "⚠️"
	if notification.Status == "resolved" {
		emoji = "✅"
	}

	text := fmt.Sprintf("### %s %s\n\n"+
		"**Rule:** %s\n\n"+
		"**Service:** %s\n\n"+
		"**Message:** %s\n\n"+
		"**Time:** %s",
		emoji, title,
		notification.RuleName,
		notification.ServiceID,
		notification.Message,
		notification.Timestamp.Format(time.RFC3339),
	)

	msg := dingtalkMessage{
		MsgType: "markdown",
		Markdown: dingtalkMarkdown{
			Title: title,
			Text:  text,
		},
	}

	return d.sendWithRetry(ctx, webhookURL, msg)
}

func (d *DingTalkNotifier) sendWithRetry(ctx context.Context, url string, msg any) error {
	payload, err := json.Marshal(msg)
	if err != nil {
		return fmt.Errorf("marshaling dingtalk message: %w", err)
	}

	var lastErr error
	for attempt := 0; attempt < d.maxRetries; attempt++ {
		if attempt > 0 {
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

		resp, err := d.client.Do(req)
		if err != nil {
			lastErr = fmt.Errorf("attempt %d: %w", attempt+1, err)
			d.logger.Warn("dingtalk send failed, retrying",
				"attempt", attempt+1,
				"error", err,
			)
			continue
		}
		resp.Body.Close()

		if resp.StatusCode >= 200 && resp.StatusCode < 300 {
			return nil
		}

		lastErr = fmt.Errorf("attempt %d: unexpected status code %d", attempt+1, resp.StatusCode)
		d.logger.Warn("dingtalk returned non-2xx status, retrying",
			"attempt", attempt+1,
			"status_code", resp.StatusCode,
		)
	}

	return fmt.Errorf("dingtalk send failed after %d attempts: %w", d.maxRetries, lastErr)
}

// urlHasQuery checks if a URL already has query parameters.
func urlHasQuery(rawURL string) bool {
	u, err := url.Parse(rawURL)
	if err != nil {
		return false
	}
	return u.RawQuery != ""
}
