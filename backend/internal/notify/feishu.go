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
	"strconv"
	"time"

	"github.com/jonty/sam/internal/alert"
)

// FeishuNotifier sends notifications to Feishu (飞书) via robot webhook.
type FeishuNotifier struct {
	client     *http.Client
	logger     *slog.Logger
	maxRetries int
}

// NewFeishuNotifier creates a new Feishu notifier.
func NewFeishuNotifier(logger *slog.Logger) *FeishuNotifier {
	return &FeishuNotifier{
		client: &http.Client{
			Timeout: 10 * time.Second,
		},
		logger:     logger,
		maxRetries: 3,
	}
}

// Type returns "feishu".
func (f *FeishuNotifier) Type() string {
	return "feishu"
}

// feishuMessage is the Feishu robot webhook interactive card format.
type feishuMessage struct {
	Timestamp string     `json:"timestamp,omitempty"`
	Sign      string     `json:"sign,omitempty"`
	MsgType   string     `json:"msg_type"`
	Card      feishuCard `json:"card"`
}

type feishuCard struct {
	Header   feishuCardHeader    `json:"header"`
	Elements []feishuCardElement `json:"elements"`
}

type feishuCardHeader struct {
	Title    feishuCardText `json:"title"`
	Template string         `json:"template"`
}

type feishuCardText struct {
	Tag     string `json:"tag"`
	Content string `json:"content"`
}

type feishuCardElement struct {
	Tag  string         `json:"tag"`
	Text feishuCardText `json:"text"`
}

// feishuSign computes the HMAC-SHA256 signature for Feishu webhook.
// Algorithm: sign = base64(hmac_sha256(secret, timestamp + "\n" + secret))
func feishuSign(timestamp int64, secret string) string {
	stringToSign := fmt.Sprintf("%d\n%s", timestamp, secret)
	h := hmac.New(sha256.New, []byte(stringToSign))
	return base64.StdEncoding.EncodeToString(h.Sum(nil))
}

// Send posts the notification to Feishu via robot webhook.
func (f *FeishuNotifier) Send(ctx context.Context, notification alert.Notification) error {
	webhookURL, ok := alert.ChannelURLFromContext(ctx)
	if !ok {
		return fmt.Errorf("feishu webhook URL not found in context")
	}

	title := fmt.Sprintf("SAM Alert: %s", notification.Status)
	template := "red"
	emoji := "⚠️"
	if notification.Status == "resolved" {
		template = "green"
		emoji = "✅"
	}

	content := fmt.Sprintf("%s **%s**\n"+
		"**Rule:** %s\n"+
		"**Service:** %s\n"+
		"**Message:** %s\n"+
		"**Time:** %s",
		emoji, notification.Status,
		notification.RuleName,
		notification.ServiceID,
		notification.Message,
		notification.Timestamp.Format(time.RFC3339),
	)

	msg := feishuMessage{
		MsgType: "interactive",
		Card: feishuCard{
			Header: feishuCardHeader{
				Title:    feishuCardText{Tag: "plain_text", Content: title},
				Template: template,
			},
			Elements: []feishuCardElement{
				{
					Tag:  "div",
					Text: feishuCardText{Tag: "lark_md", Content: content},
				},
			},
		},
	}

	// If a secret is configured, add timestamp and sign to the request body.
	if secret, hasSecret := alert.ChannelSecretFromContext(ctx); hasSecret {
		ts := time.Now().Unix()
		msg.Timestamp = strconv.FormatInt(ts, 10)
		msg.Sign = feishuSign(ts, secret)
	}

	return f.sendWithRetry(ctx, webhookURL, msg)
}

func (f *FeishuNotifier) sendWithRetry(ctx context.Context, url string, msg any) error {
	payload, err := json.Marshal(msg)
	if err != nil {
		return fmt.Errorf("marshaling feishu message: %w", err)
	}

	var lastErr error
	for attempt := 0; attempt < f.maxRetries; attempt++ {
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

		resp, err := f.client.Do(req)
		if err != nil {
			lastErr = fmt.Errorf("attempt %d: %w", attempt+1, err)
			f.logger.Warn("feishu send failed, retrying",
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
		f.logger.Warn("feishu returned non-2xx status, retrying",
			"attempt", attempt+1,
			"status_code", resp.StatusCode,
		)
	}

	return fmt.Errorf("feishu send failed after %d attempts: %w", f.maxRetries, lastErr)
}
