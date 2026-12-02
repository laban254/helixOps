// Package prometheus provides a client for executing PromQL queries to fetch Time-Series metrics.
package prometheus

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// Client implements HTTP interaction with the Prometheus API for instant and range queries.
type Client struct {
	baseURL string
	client  *http.Client
	timeout time.Duration
}

// NewClient creates a new Prometheus client
func NewClient(baseURL string, timeout time.Duration) *Client {
	return &Client{
		baseURL: baseURL,
		client: &http.Client{
			Timeout: timeout,
		},
		timeout: timeout,
	}
}

// QueryResult represents a Prometheus query result
type QueryResult struct {
	Status string `json:"status"`
	Data   struct {
		ResultType string `json:"resultType"`
		Result     []struct {
			Metric map[string]string `json:"metric"`
			Value  []interface{}     `json:"value"`
		} `json:"result"`
	} `json:"data"`
}

// Query executes an instant query at the current time and returns the first value.
func (c *Client) Query(ctx context.Context, query string) (float64, error) {
	return c.QueryAt(ctx, query, time.Time{})
}

// QueryAt executes an instant query evaluated at ts (zero means "now") and returns
// the first value. NaN/Inf results (e.g. 0/0 error rates) are reported as 0.
func (c *Client) QueryAt(ctx context.Context, query string, ts time.Time) (float64, error) {
	params := url.Values{
		"query": []string{query},
	}
	if !ts.IsZero() {
		params.Set("time", strconv.FormatInt(ts.Unix(), 10))
	}

	resp, err := c.doRequest(ctx, "/api/v1/query", params)
	if err != nil {
		return 0, err
	}

	var result QueryResult
	if err := json.Unmarshal(resp, &result); err != nil {
		return 0, fmt.Errorf("failed to parse response: %w", err)
	}

	if result.Status != "success" {
		return 0, fmt.Errorf("query failed: %s", result.Status)
	}

	if len(result.Data.Result) == 0 {
		return 0, nil
	}

	// Get the first value
	if len(result.Data.Result[0].Value) < 2 {
		return 0, nil
	}

	value, ok := result.Data.Result[0].Value[1].(string)
	if !ok {
		return 0, fmt.Errorf("invalid value type")
	}

	f, err := strconv.ParseFloat(value, 64)
	if err != nil {
		return 0, fmt.Errorf("failed to parse value: %w", err)
	}
	if math.IsNaN(f) || math.IsInf(f, 0) {
		return 0, nil
	}

	return f, nil
}

// QueryRange executes a range query
func (c *Client) QueryRange(ctx context.Context, query string, start, end time.Time, step string) (*QueryResult, error) {
	params := url.Values{
		"query": []string{query},
		"start": []string{start.Format(time.RFC3339)},
		"end":   []string{end.Format(time.RFC3339)},
		"step":  []string{step},
	}

	resp, err := c.doRequest(ctx, "/api/v1/query_range", params)
	if err != nil {
		return nil, err
	}

	var result QueryResult
	if err := json.Unmarshal(resp, &result); err != nil {
		return nil, fmt.Errorf("failed to parse response: %w", err)
	}

	if result.Status != "success" {
		return nil, fmt.Errorf("query failed: %s", result.Status)
	}

	return &result, nil
}

// doRequest makes an HTTP request to Prometheus
func (c *Client) doRequest(ctx context.Context, path string, params url.Values) ([]byte, error) {
	u, err := url.Parse(c.baseURL)
	if err != nil {
		return nil, fmt.Errorf("invalid base URL: %w", err)
	}

	u.Path = path
	u.RawQuery = params.Encode()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}

	resp, err := c.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("unexpected status code: %d", resp.StatusCode)
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read response: %w", err)
	}

	return body, nil
}

// escapeLabelValue escapes a value for use inside a single-quoted PromQL label matcher.
func escapeLabelValue(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, `'`, `\'`)
	s = strings.ReplaceAll(s, "\n", `\n`)
	return s
}

// QueryLatencyP99 returns the p99 latency in milliseconds for a service, evaluated at
// `end` over a 5-minute rate window. start is unused (kept for API stability).
func (c *Client) QueryLatencyP99(ctx context.Context, serviceName string, start, end time.Time) (float64, error) {
	return c.latencyP99At(ctx, serviceName, end)
}

func (c *Client) latencyP99At(ctx context.Context, serviceName string, at time.Time) (float64, error) {
	query := fmt.Sprintf(
		"histogram_quantile(0.99, sum(rate(http_request_duration_seconds_bucket{service='%s'}[5m])) by (le))",
		escapeLabelValue(serviceName),
	)
	seconds, err := c.QueryAt(ctx, query, at)
	if err != nil {
		return 0, err
	}
	return seconds * 1000, nil // histogram is in seconds; report milliseconds
}

// QueryErrorRate returns the 5xx error ratio (0-1) for a service, evaluated at `end`.
func (c *Client) QueryErrorRate(ctx context.Context, serviceName string, start, end time.Time) (float64, error) {
	return c.errorRateAt(ctx, serviceName, end)
}

func (c *Client) errorRateAt(ctx context.Context, serviceName string, at time.Time) (float64, error) {
	svc := escapeLabelValue(serviceName)
	query := fmt.Sprintf(
		"sum(rate(http_requests_total{service='%s',status=~'5..'}[5m])) / sum(rate(http_requests_total{service='%s'}[5m]))",
		svc, svc,
	)
	return c.QueryAt(ctx, query, at)
}

// QueryRPS returns requests per second for a service, evaluated at `end`.
func (c *Client) QueryRPS(ctx context.Context, serviceName string, start, end time.Time) (float64, error) {
	query := fmt.Sprintf(
		"sum(rate(http_requests_total{service='%s'}[5m]))",
		escapeLabelValue(serviceName),
	)
	return c.QueryAt(ctx, query, end)
}

// QueryBaseline returns latency p99 (ms) and error ratio for a service at an earlier
// point in time, for comparison with the incident values.
func (c *Client) QueryBaseline(ctx context.Context, serviceName string, at time.Time) (latencyMs, errorRate float64, err error) {
	latencyMs, err = c.latencyP99At(ctx, serviceName, at)
	if err != nil {
		return 0, 0, err
	}
	errorRate, err = c.errorRateAt(ctx, serviceName, at)
	if err != nil {
		return 0, 0, err
	}
	return latencyMs, errorRate, nil
}

// Health checks the Prometheus instance by hitting well-known endpoints.
func (c *Client) Health(ctx context.Context) error {
	base := strings.TrimSuffix(c.baseURL, "/")
	endpoints := []string{"/-/ready", "/-/healthy", "/-/status"}
	for _, ep := range endpoints {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+ep, nil)
		if err != nil {
			continue
		}
		resp, err := c.client.Do(req)
		if err != nil {
			continue
		}
		resp.Body.Close()
		if resp.StatusCode == http.StatusOK {
			return nil
		}
	}
	return fmt.Errorf("prometheus unreachable at %s", c.baseURL)
}
