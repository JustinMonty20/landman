// Package bravesearch runs one explicit, transient Brave Web Search request.
package bravesearch

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"
)

const defaultBaseURL = "https://api.search.brave.com"
const defaultTimeout = 8 * time.Second
const defaultMaxResponseBytes int64 = 1 << 20

var ErrDisabled = errors.New("brave search is disabled")
var ErrBusy = errors.New("brave search is busy; try again later")

// Config holds server-only settings. An empty API key disables searches.
type Config struct {
	BaseURL          string
	APIKey           string
	Timeout          time.Duration
	MaxResponseBytes int64
}

func LoadConfig(getenv func(string) string) (Config, error) {
	c := Config{BaseURL: getenv("BRAVE_SEARCH_BASE_URL"), APIKey: getenv("BRAVE_SEARCH_API_KEY"), Timeout: defaultTimeout, MaxResponseBytes: defaultMaxResponseBytes}
	if c.APIKey == "" {
		c.APIKey = getenv("BRAVE_API_KEY")
	}
	if c.BaseURL == "" {
		c.BaseURL = defaultBaseURL
	}
	return c, c.validate()
}

func (c Config) validate() error {
	if c.Timeout <= 0 || c.Timeout > defaultTimeout || c.MaxResponseBytes <= 0 || c.MaxResponseBytes > defaultMaxResponseBytes {
		return errors.New("invalid Brave search limits")
	}
	if c.APIKey != "" {
		if len(c.APIKey) > 512 || strings.TrimSpace(c.APIKey) != c.APIKey || strings.IndexFunc(c.APIKey, unicode.IsControl) >= 0 || placeholder(c.APIKey) {
			return errors.New("invalid BRAVE_SEARCH_API_KEY")
		}
	}
	u, err := url.Parse(c.BaseURL)
	if err != nil || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || u.Path != "" || u.Opaque != "" || u.RawFragment != "" || !validHost(u.Hostname()) {
		return errors.New("invalid BRAVE_SEARCH_BASE_URL")
	}
	ip := net.ParseIP(u.Hostname())
	loopback := (ip != nil && ip.IsLoopback()) || strings.EqualFold(u.Hostname(), "localhost")
	if u.Scheme != "https" && !(u.Scheme == "http" && loopback) {
		return errors.New("brave search requires HTTPS except on loopback")
	}
	return nil
}

func placeholder(s string) bool {
	s = strings.ToLower(s)
	switch s {
	case "dummy", "placeholder", "changeme", "your-api-key", "your-api-key-here", "your-brave-api-key", "your_brave_search_api_key", "brave_search_api_key", "your-key", "test":
		return true
	}
	return strings.HasPrefix(s, "<") && strings.HasSuffix(s, ">")
}

func validHost(host string) bool {
	if net.ParseIP(host) != nil {
		return true
	}
	if len(host) > 253 {
		return false
	}
	for _, part := range strings.Split(host, ".") {
		if len(part) == 0 || len(part) > 63 || part[0] == '-' || part[len(part)-1] == '-' {
			return false
		}
		for _, r := range part {
			if !((r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-') {
				return false
			}
		}
	}
	return true
}

// Result is display-only source evidence, never a verified contact.
type Result struct {
	Title       string `json:"title"`
	URL         string `json:"url"`
	Description string `json:"description"`
}
type Response struct {
	Results              []Result `json:"results"`
	MoreResultsAvailable bool     `json:"more_results_available"`
}

// Client bounds requests and does not retain search results.
type Client struct {
	config Config
	http   *http.Client
	slots  chan struct{}
	mu     sync.Mutex
	next   time.Time
}

// NewClient copies the supplied HTTP client and disables redirects, cookies, and default-transport replay.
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
	if config.APIKey == "" {
		return nil, ErrDisabled
	}
	client := http.Client{}
	if transport != nil {
		client = *transport
	}
	if client.Transport == nil {
		client.Transport = http.DefaultTransport
	}
	if original, ok := client.Transport.(*http.Transport); ok {
		t := original.Clone()
		t.DisableKeepAlives = true
		t.ForceAttemptHTTP2 = false
		protocols := new(http.Protocols)
		protocols.SetHTTP1(true)
		t.Protocols = protocols
		t.TLSNextProto = nil
		if t.TLSClientConfig == nil {
			t.TLSClientConfig = &tls.Config{}
		}
		t.TLSClientConfig.NextProtos = []string{"http/1.1"}
		client.Transport = t
	}
	client.Timeout = config.Timeout
	client.Jar = nil
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return &Client{config: config, http: &client, slots: make(chan struct{}, 2)}, nil
}

// StatusError never contains provider text or request data.
type StatusError struct{ StatusCode int }

func (e *StatusError) Error() string {
	return fmt.Sprintf("Brave search returned HTTP %d", e.StatusCode)
}

type transportError struct{ cause error }

func (e *transportError) Error() string { return "Brave search transport failed" }
func (e *transportError) Unwrap() error { return e.cause }

// ValidQuery applies the same boundary to API requests and direct client callers.
func ValidQuery(q string) bool {
	return len(q) >= 2 && len(q) <= 256 && strings.TrimSpace(q) == q && strings.IndexFunc(q, unicode.IsControl) < 0 && utf8.ValidString(q)
}

var tags = regexp.MustCompile(`<[^>]*>`)

func plain(s string, limit int) string {
	s = tags.ReplaceAllString(html.UnescapeString(s), "")
	s = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, s)
	r := []rune(strings.TrimSpace(s))
	if len(r) > limit {
		r = r[:limit]
	}
	return string(r)
}
func safeURL(raw string) string {
	if len(raw) > 2048 || strings.IndexFunc(raw, unicode.IsControl) >= 0 {
		return ""
	}
	u, err := url.Parse(raw)
	if err != nil || u.User != nil || u.Opaque != "" || u.Hostname() == "" || !validHost(u.Hostname()) || (u.Scheme != "http" && u.Scheme != "https") {
		return ""
	}
	link := u.String()
	if len(link) > 2048 {
		return ""
	}
	return link
}

// Search makes exactly one request, without automatic pagination or application retries.
func (c *Client) Search(ctx context.Context, query string) (Response, error) {
	if !ValidQuery(query) {
		return Response{}, errors.New("invalid Brave search query")
	}
	if err := ctx.Err(); err != nil {
		return Response{}, &transportError{err}
	}
	select {
	case c.slots <- struct{}{}:
		defer func() { <-c.slots }()
	default:
		return Response{}, ErrBusy
	}
	c.mu.Lock()
	if time.Now().Before(c.next) {
		c.mu.Unlock()
		return Response{}, ErrBusy
	}
	c.next = time.Now().Add(time.Second)
	c.mu.Unlock()
	values := url.Values{"q": {query}, "country": {"us"}, "count": {"10"}, "spellcheck": {"false"}}
	ctx, cancel := context.WithTimeout(ctx, c.config.Timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.config.BaseURL+"/res/v1/web/search?"+values.Encode(), nil)
	if err != nil {
		return Response{}, errors.New("invalid Brave search request")
	}
	req.Close = true // Keep the GET off reused connections, where net/http can replay a failed request.
	req.Header.Set("X-Subscription-Token", c.config.APIKey)
	req.Header.Set("Accept", "application/json")
	resp, err := c.http.Do(req)
	if err != nil {
		var urlErr *url.Error
		if errors.As(err, &urlErr) {
			err = urlErr.Err
		}
		return Response{}, &transportError{err}
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return Response{}, &StatusError{resp.StatusCode}
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, c.config.MaxResponseBytes+1))
	if err != nil {
		return Response{}, &transportError{err}
	}
	if int64(len(body)) > c.config.MaxResponseBytes {
		return Response{}, errors.New("brave search response exceeds limit")
	}
	if !utf8.Valid(body) {
		return Response{}, errors.New("invalid Brave search response")
	}
	var wire struct {
		Query *struct {
			More *bool `json:"more_results_available"`
		} `json:"query"`
		Web *struct {
			Results []struct {
				Title       string `json:"title"`
				URL         string `json:"url"`
				Description string `json:"description"`
			} `json:"results"`
		} `json:"web"`
	}
	if json.Unmarshal(body, &wire) != nil || wire.Query == nil || wire.Query.More == nil || wire.Web == nil || wire.Web.Results == nil {
		return Response{}, errors.New("invalid Brave search response")
	}
	out := Response{Results: make([]Result, 0, 10), MoreResultsAvailable: *wire.Query.More}
	for _, item := range wire.Web.Results {
		if len(out.Results) == 10 {
			break
		}
		link := safeURL(item.URL)
		title := plain(item.Title, 256)
		if link == "" || title == "" {
			continue
		}
		out.Results = append(out.Results, Result{Title: title, URL: link, Description: plain(item.Description, 2000)})
	}
	return out, nil
}
