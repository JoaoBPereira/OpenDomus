// Package httpclient is the HTTP client shared by the devices and the external APIs.
package httpclient

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
)

// maxResponseBytes bounds the answers kept in memory
const maxResponseBytes = 10 << 20

// Client wraps one http.Client, so connections are reused. Timeouts come from the context.
type Client struct {
	client *http.Client
}

// New builds the client
func New() *Client {
	return &Client{client: &http.Client{}}
}

// Get is Do without body and headers
func (c *Client) Get(ctx context.Context, address string) ([]byte, int, error) {
	return c.Do(ctx, http.MethodGet, address, "", nil)
}

// Post is Do with a body
func (c *Client) Post(ctx context.Context, address string, body string, headers map[string]string) ([]byte, int, error) {
	return c.Do(ctx, http.MethodPost, address, body, headers)
}

// Do sends the request and returns the response body and status. A network failure or a status
// outside 2xx is an error; the body and status are still returned when available. The errors leave
// out the query of the url, since they are logged and it may hold API keys.
func (c *Client) Do(ctx context.Context, method string, address string, body string, headers map[string]string) ([]byte, int, error) {
	request, err := http.NewRequestWithContext(ctx, method, address, strings.NewReader(body))
	if err != nil {
		return nil, 0, withoutQuery(method, address, err)
	}
	for name, value := range headers {
		request.Header.Set(name, value)
	}

	response, err := c.client.Do(request)
	if err != nil {
		return nil, 0, withoutQuery(method, address, err)
	}
	defer response.Body.Close()

	responseBody, err := io.ReadAll(io.LimitReader(response.Body, maxResponseBytes+1))
	if err != nil {
		return nil, response.StatusCode, err
	}
	if len(responseBody) > maxResponseBytes {
		return nil, response.StatusCode, withoutQuery(method, address, errors.New("the answer is too large"))
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return responseBody, response.StatusCode, withoutQuery(method, address, fmt.Errorf("status %d", response.StatusCode))
	}
	return responseBody, response.StatusCode, nil
}

// withoutQuery describes a failed request by its method and url without the query
func withoutQuery(method string, address string, err error) error {
	var urlError *url.Error
	if errors.As(err, &urlError) {
		err = urlError.Err // the *url.Error text holds the whole url
	}
	address, _, _ = strings.Cut(address, "?")
	return fmt.Errorf("%s %s: %w", method, address, err)
}
