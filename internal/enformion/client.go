package enformion

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"unicode/utf8"
)

// Client makes one POST per explicit search. It never follows redirects or pages.
type Client struct {
	config Config
	http   *http.Client
}

// NewClient accepts a standard HTTP client for transport configuration. Its timeout
// and redirect policy are copied and replaced, so later changes to that client do
// not change these safeguards. A nil client uses the default transport.
func NewClient(config Config, transport *http.Client) (*Client, error) {
	if config.BaseURL == "" {
		config.BaseURL = defaultBaseURL
	}
	if config.Timeout == 0 {
		config.Timeout = defaultTimeout
	}
	if config.MaxResponseBytes == 0 {
		config.MaxResponseBytes = defaultMaxResponseBytes
	}
	if err := config.validate(); err != nil {
		return nil, err
	}
	if config.APName == "" {
		return nil, ErrDisabled
	}
	client := http.Client{}
	if transport != nil {
		client = *transport
	}
	client.Timeout = config.Timeout
	client.Jar = nil
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return &Client{config: config, http: &client}, nil
}

// SearchPerson returns bounded, validated, opaque provider JSON. The response is
// not normalized until the actual provider response envelope is verified.
func (c *Client) SearchPerson(ctx context.Context, request PersonSearchRequest) (json.RawMessage, error) {
	if !request.hasSearch() {
		return nil, errors.New("empty Enformion person search")
	}
	return c.search(ctx, "/PersonSearch", "Person", request)
}

// SearchBusiness returns bounded, validated, opaque provider JSON. The response is
// not normalized until the actual provider response envelope is verified.
func (c *Client) SearchBusiness(ctx context.Context, request BusinessSearchRequest) (json.RawMessage, error) {
	if !request.hasSearch() {
		return nil, errors.New("empty Enformion business search")
	}
	return c.search(ctx, "/BusinessV2Search", "BusinessV2", request)
}

// StatusError reports only an HTTP status, not a provider body.
type StatusError struct{ StatusCode int }

func (e *StatusError) Error() string { return fmt.Sprintf("Enformion returned HTTP %d", e.StatusCode) }

// transportError keeps errors.Is and errors.As available without exposing url.Error's URL.
type transportError struct{ cause error }

func (e *transportError) Error() string { return "Enformion transport failed" }
func (e *transportError) Unwrap() error { return e.cause }

func (c *Client) search(ctx context.Context, path, searchType string, data any) (json.RawMessage, error) {
	body, err := json.Marshal(data)
	if err != nil {
		return nil, errors.New("invalid Enformion request")
	}
	ctx, cancel := context.WithTimeout(ctx, c.config.Timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.config.BaseURL+path, bytes.NewReader(body))
	if err != nil {
		return nil, errors.New("invalid Enformion request URL")
	}
	// A search is billable. Do not let net/http replay its body on HTTP/2 errors.
	req.GetBody = nil
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("galaxy-ap-name", c.config.APName)
	req.Header.Set("galaxy-ap-password", c.config.APPassword)
	req.Header.Set("galaxy-search-type", searchType)
	if c.config.ClientSessionID != "" {
		req.Header.Set("galaxy-client-session-id", c.config.ClientSessionID)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		// net/http wraps transport failures in url.Error, whose Error includes the URL.
		var urlErr *url.Error
		if errors.As(err, &urlErr) {
			err = urlErr.Err
		}
		return nil, &transportError{cause: err}
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, &StatusError{resp.StatusCode}
	}
	result, err := io.ReadAll(io.LimitReader(resp.Body, c.config.MaxResponseBytes+1))
	if err != nil {
		return nil, &transportError{cause: err}
	}
	if int64(len(result)) > c.config.MaxResponseBytes {
		return nil, errors.New("enformion response exceeds limit")
	}
	if len(bytes.TrimSpace(result)) == 0 || !utf8.Valid(result) || !json.Valid(result) {
		return nil, errors.New("invalid Enformion JSON response")
	}
	return json.RawMessage(result), nil
}
