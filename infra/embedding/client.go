package embedding

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"

	"github.com/webitel/webitel-go-kit/infra/transport/egress"
	"github.com/webitel/webitel-go-kit/infra/transport/httpclient"
)

// maxErrorBody bounds how much of a non-2xx response body is retained.
const maxErrorBody = 2 << 10

// APIError describes a non-2xx response from a provider.
type APIError struct {
	StatusCode int
	Body       string
}

func (e *APIError) Error() string {
	return fmt.Sprintf("embedding: provider returned status %d: %s", e.StatusCode, e.Body)
}

// NewHTTPClient builds the client of the providers; an address set by a tenant
// must pass policy.
func NewHTTPClient(policy egress.Policy, proxy httpclient.ProxyConfig) (*httpclient.Client, error) {
	return httpclient.New(httpclient.Config{},
		httpclient.WithEgressPolicy(policy),
		httpclient.WithProxy(proxy),
		// POST is not retried by default.
		httpclient.WithRetry(httpclient.RetryPolicy{Methods: []string{http.MethodPost}}),
		httpclient.WithSensitiveHeaders(azureKeyHeader, geminiKeyHeader),
	)
}

// doJSON marshals reqBody, performs the request, and decodes a 2xx response
// into respOut. A non-2xx response yields an *APIError.
func doJSON(
	ctx context.Context, client *httpclient.Client, method, url string, headers map[string]string, reqBody, respOut any,
) error {
	payload, err := json.Marshal(reqBody)
	if err != nil {
		return fmt.Errorf("embedding: marshal request: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, method, url, bytes.NewReader(payload))
	if err != nil {
		return fmt.Errorf("embedding: build request: %w", err)
	}

	req.Header.Set("Content-Type", "application/json")

	for k, v := range headers {
		req.Header.Set(k, v)
	}

	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("embedding: request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		snippet, _ := io.ReadAll(io.LimitReader(resp.Body, maxErrorBody))

		return &APIError{StatusCode: resp.StatusCode, Body: string(snippet)}
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return fmt.Errorf("embedding: read response: %w", err)
	}

	if err := json.Unmarshal(body, respOut); err != nil {
		return fmt.Errorf("embedding: decode response: %w", err)
	}

	return nil
}
