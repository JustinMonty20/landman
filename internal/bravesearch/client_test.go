package bravesearch_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/JustinMonty20/landman/internal/bravesearch"
)

func config(base string) bravesearch.Config {
	return bravesearch.Config{BaseURL: base, APIKey: "synthetic.test-key:123"}
}
func TestWireAndDisplayBoundaries(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.Method != "GET" || r.URL.Path != "/res/v1/web/search" || r.URL.Query().Get("q") != `ABC & Sons, LLC? "contact"` || r.URL.Query().Get("country") != "us" || r.URL.Query().Get("count") != "10" || r.URL.Query().Get("spellcheck") != "false" || len(r.URL.Query()) != 4 || r.Header.Get("X-Subscription-Token") != "synthetic.test-key:123" || r.Header.Get("Accept") != "application/json" {
			t.Errorf("wrong request method, path, parameters or headers")
		}
		fmt.Fprint(w, `{"query":{"original":"synthetic","more_results_available":true},"web":{"results":[{"title":"<strong>Example</strong> &amp; Co","url":"https://example.test/path?a=1","description":"<strong>Example</strong> &amp; Co"},{"title":"Bad","url":"javascript:alert(1)","description":"bad"},{"title":"Secret","url":"https://name:pass@example.test/","description":"bad"}]}}`)
	}))
	defer server.Close()
	client, err := bravesearch.NewClient(config(server.URL), server.Client())
	if err != nil {
		t.Fatal(err)
	}
	got, err := client.Search(context.Background(), `ABC & Sons, LLC? "contact"`)
	if err != nil || !got.MoreResultsAvailable || len(got.Results) != 1 || got.Results[0].Title != "Example & Co" || got.Results[0].URL != "https://example.test/path?a=1" || got.Results[0].Description != "Example & Co" || calls.Load() != 1 {
		t.Fatalf("response %+v, err %v, calls %d", got, err, calls.Load())
	}
}
func TestResultLimitAndExcerpt(t *testing.T) {
	long := strings.Repeat("Detailed evidence. ", 120)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"query":{"more_results_available":true},"web":{"results":[`)
		for i := 0; i < 14; i++ {
			if i > 0 {
				fmt.Fprint(w, ",")
			}
			fmt.Fprintf(w, `{"title":"Evidence %d","url":"https://example.test/%d","description":%q}`, i, i, long)
		}
		fmt.Fprint(w, `]}}`)
	}))
	defer server.Close()
	c, _ := bravesearch.NewClient(config(server.URL), nil)
	out, err := c.Search(context.Background(), "example")
	if err != nil || len(out.Results) != 10 || !out.MoreResultsAvailable || len([]rune(out.Results[0].Description)) != 2000 || out.Results[9].URL != "https://example.test/9" {
		t.Fatalf("result limit or excerpt: %+v %v", out, err)
	}
}

func TestBadQueryAndConfig(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { calls.Add(1) }))
	defer server.Close()
	c, _ := bravesearch.NewClient(config(server.URL), nil)
	for _, q := range []string{"", " ", "a", " leading", "trailing ", "line\nbreak", strings.Repeat("x", 257), string([]byte{0xff, 'a'})} {
		if _, err := c.Search(context.Background(), q); err == nil {
			t.Errorf("accepted invalid query")
		}
	}
	if calls.Load() != 0 {
		t.Fatal("invalid query reached provider")
	}
	if _, err := bravesearch.LoadConfig(func(string) string { return "" }); err != nil {
		t.Fatal(err)
	}
	if _, err := bravesearch.NewClient(bravesearch.Config{}, nil); !errors.Is(err, bravesearch.ErrDisabled) {
		t.Fatal(err)
	}
	for _, key := range []string{"<key>", "placeholder", "synthetic\nkey", " synthetic", strings.Repeat("x", 513)} {
		cfg := config(server.URL)
		cfg.APIKey = key
		if _, err := bravesearch.NewClient(cfg, nil); err == nil || strings.Contains(err.Error(), key) {
			t.Errorf("unsafe accepted key")
		}
	}
	for _, base := range []string{"http://example.test", "https://user:pass@example.test", "https://example.test/path", "https://bad_host", "https://example.test?secret=1"} {
		cfg := config(base)
		if _, err := bravesearch.NewClient(cfg, nil); err == nil || strings.Contains(err.Error(), base) {
			t.Errorf("unsafe accepted base")
		}
	}
	alias, err := bravesearch.LoadConfig(func(k string) string {
		if k == "BRAVE_API_KEY" {
			return "test.key-with:punc"
		}
		return ""
	})
	if err != nil || alias.APIKey != "test.key-with:punc" {
		t.Fatalf("alias config: %v", err)
	}
	cfg := config(server.URL)
	cfg.Timeout = 9 * time.Second
	if _, err := bravesearch.NewClient(cfg, nil); err == nil {
		t.Fatal("accepted long timeout")
	}
	cfg = config(server.URL)
	cfg.MaxResponseBytes = 1<<20 + 1
	if _, err := bravesearch.NewClient(cfg, nil); err == nil {
		t.Fatal("accepted oversized limit")
	}
}
func TestProviderErrorsAndUnknownEnvelope(t *testing.T) {
	for _, tc := range []struct {
		code int
		body string
	}{
		{401, "secret provider text"}, {429, "secret provider text"}, {500, "secret provider text"},
		{200, ""}, {200, "{}"}, {200, `{"query":{"more_results_available":false},"web":{}}`}, {200, `{"query":{"more_results_available":false},"web":{"results":null}}`}, {200, `{"query":{"more_results_available":"no"},"web":{"results":[]}}`}, {200, `{"query":{"more_results_available":false},"web":{"results":[]`}, {200, string([]byte{0xff})},
	} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(tc.code); fmt.Fprint(w, tc.body) }))
		c, _ := bravesearch.NewClient(config(server.URL), nil)
		out, err := c.Search(context.Background(), "example")
		if err == nil || strings.Contains(err.Error(), tc.body) && tc.body != "" || strings.Contains(err.Error(), server.URL) || len(out.Results) > 0 {
			t.Errorf("unsafe or confident response: %v %+v", err, out)
		}
		server.Close()
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, strings.Repeat("x", 100)) }))
	defer server.Close()
	cfg := config(server.URL)
	cfg.MaxResponseBytes = 32
	c, _ := bravesearch.NewClient(cfg, nil)
	if _, err := c.Search(context.Background(), "example"); err == nil || !strings.Contains(err.Error(), "exceeds limit") {
		t.Fatal(err)
	}
}
func TestRedirectCancelAndThrottle(t *testing.T) {
	var second atomic.Int32
	target := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { second.Add(1) }))
	defer target.Close()
	first := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, target.URL, http.StatusTemporaryRedirect)
	}))
	defer first.Close()
	c, _ := bravesearch.NewClient(config(first.URL), first.Client())
	_, err := c.Search(context.Background(), "example")
	var status *bravesearch.StatusError
	if !errors.As(err, &status) || status.StatusCode != http.StatusTemporaryRedirect || second.Load() != 0 {
		t.Fatalf("redirect forwarded: %v", err)
	}
	if _, err := c.Search(context.Background(), "example"); !errors.Is(err, bravesearch.ErrBusy) {
		t.Fatalf("unthrottled %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	c, _ = bravesearch.NewClient(config(target.URL), nil)
	if _, err := c.Search(ctx, "example"); !errors.Is(err, context.Canceled) || second.Load() != 0 {
		t.Fatalf("cancel %v", err)
	}
	slow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { time.Sleep(80 * time.Millisecond); fmt.Fprint(w, `{}`) }))
	defer slow.Close()
	cfg := config(slow.URL)
	cfg.Timeout = 10 * time.Millisecond
	c, _ = bravesearch.NewClient(cfg, nil)
	if _, err := c.Search(context.Background(), "example"); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("deadline %v", err)
	}
}
