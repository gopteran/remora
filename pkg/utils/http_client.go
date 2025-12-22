package utils

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"time"

	apperrors "github.com/gopteran/remora/pkg/errors"
)

// HTTPClientConfig contains configuration for the HTTP client
type HTTPClientConfig struct {
	Timeout      time.Duration
	MaxRetries   int
	UserAgent    string
	Headers      map[string]string
	APIKey       string
	APIKeyHeader string // e.g., "x-api-key"
}

// DefaultHTTPClientConfig returns sensible defaults
func DefaultHTTPClientConfig() HTTPClientConfig {
	return HTTPClientConfig{
		Timeout:    30 * time.Second,
		MaxRetries: 3,
		UserAgent:  "Remora/1.0",
		Headers:    make(map[string]string),
	}
}

// HTTPClient wraps http.Client with retry logic and error handling
type HTTPClient struct {
	client *http.Client
	config HTTPClientConfig
}

// NewHTTPClient creates a new HTTP client with the given config
func NewHTTPClient(config HTTPClientConfig) *HTTPClient {
	client := &http.Client{
		Timeout: config.Timeout,
	}
	return &HTTPClient{
		client: client,
		config: config,
	}
}

// Request performs an HTTP request with retry logic
func (hc *HTTPClient) Request(ctx context.Context, method, url string, body io.Reader) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, method, url, body)
	if err != nil {
		return nil, apperrors.Wrap(err, "failed to create request")
	}

	// Set default headers
	req.Header.Set("User-Agent", hc.config.UserAgent)
	req.Header.Set("Accept", "application/json")

	// Add custom headers
	for key, value := range hc.config.Headers {
		req.Header.Set(key, value)
	}

	// Add API key if configured
	if hc.config.APIKey != "" && hc.config.APIKeyHeader != "" {
		req.Header.Set(hc.config.APIKeyHeader, hc.config.APIKey)
	}

	var lastErr error

	// Retry logic
	for attempt := 0; attempt <= hc.config.MaxRetries; attempt++ {
		resp, err := hc.client.Do(req)
		if err == nil {
			return resp, nil
		}

		lastErr = err
		if attempt < hc.config.MaxRetries {
			// Exponential backoff
			backoff := time.Duration(1<<uint(attempt)) * time.Second
			select {
			case <-time.After(backoff):
				// Continue to next attempt
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		}
	}

	return nil, apperrors.Wrap(lastErr, "request failed after retries")
}

// Get performs a GET request
func (hc *HTTPClient) Get(ctx context.Context, url string) (*http.Response, error) {
	return hc.Request(ctx, http.MethodGet, url, nil)
}

// Post performs a POST request
func (hc *HTTPClient) Post(ctx context.Context, url string, body io.Reader) (*http.Response, error) {
	return hc.Request(ctx, http.MethodPost, url, body)
}

// ReadAndClose reads the entire response body and closes it
func (hc *HTTPClient) ReadAndClose(resp *http.Response) ([]byte, error) {
	if resp == nil {
		return nil, fmt.Errorf("response is nil")
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		body, _ := io.ReadAll(resp.Body)
		return nil, apperrors.New(
			"HTTP_ERROR",
			fmt.Sprintf("request failed with status %d", resp.StatusCode),
			fmt.Errorf("response: %s", string(body)),
		)
	}

	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, apperrors.Wrap(err, "failed to read response body")
	}

	return data, nil
}

// Close closes the HTTP client
func (hc *HTTPClient) Close() error {
	hc.client.CloseIdleConnections()
	return nil
}
