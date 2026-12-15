package sync

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/Mujadid2001/wa-deal-pulse/internal/store"
)

const (
	crmHTTPTimeout  = 8 * time.Second
	signatureHeader = "X-Signature"
	maxCRMReadBytes = 1 << 20
)

// CRM posts a lead as JSON to a client CRM webhook with an HMAC signature.
type CRM struct {
	Client *http.Client
}

func (c *CRM) Send(ctx context.Context, webhookURL, secret string, lead store.Lead) error {
	if strings.TrimSpace(webhookURL) == "" {
		return nil
	}

	body, err := json.Marshal(lead)
	if err != nil {
		return fmt.Errorf("sync: encode crm payload: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, webhookURL, bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("sync: create crm request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set(signatureHeader, signPayload(secret, body))

	resp, err := c.httpClient().Do(req)
	if err != nil {
		return fmt.Errorf("sync: post crm webhook: %w", err)
	}
	defer resp.Body.Close()
	_, readErr := io.Copy(io.Discard, io.LimitReader(resp.Body, maxCRMReadBytes))

	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		return fmt.Errorf("sync: crm webhook returned status %d", resp.StatusCode)
	}
	if readErr != nil {
		return fmt.Errorf("sync: read crm response: %w", readErr)
	}
	return nil
}

func (c *CRM) httpClient() *http.Client {
	if c != nil && c.Client != nil {
		if c.Client.Timeout > 0 {
			return c.Client
		}
		client := *c.Client
		client.Timeout = crmHTTPTimeout
		return &client
	}
	return &http.Client{Timeout: crmHTTPTimeout}
}

func signPayload(secret string, body []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write(body)
	return hex.EncodeToString(mac.Sum(nil))
}
