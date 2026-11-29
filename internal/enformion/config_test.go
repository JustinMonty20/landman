package enformion_test

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/JustinMonty20/landman/internal/enformion"
)

func TestLoadConfig(t *testing.T) {
	getenv := func(k string) string { return "" }
	c, err := enformion.LoadConfig(getenv)
	if err != nil || c.BaseURL != "https://devapi.enformion.com" || c.Timeout != 10*time.Second || c.MaxResponseBytes != 1<<20 {
		t.Errorf("defaults = %+v, %v", c, err)
	}
	if _, err := enformion.NewClient(c, nil); !errors.Is(err, enformion.ErrDisabled) {
		t.Errorf("missing credentials = %v", err)
	}
	tests := []struct {
		name   string
		values map[string]string
		ok     bool
	}{
		{"configured", map[string]string{"ENFORMION_AP_NAME": "synthetic-name", "ENFORMION_AP_PASSWORD": "synthetic-password", "ENFORMION_TIMEOUT": "5s", "ENFORMION_MAX_RESPONSE_BYTES": "2048", "ENFORMION_CLIENT_SESSION_ID": "synthetic-session"}, true},
		{"partial name", map[string]string{"ENFORMION_AP_NAME": "synthetic-name"}, false},
		{"partial password", map[string]string{"ENFORMION_AP_PASSWORD": "synthetic-password"}, false},
		{"placeholder name", map[string]string{"ENFORMION_AP_NAME": "<ap-name>", "ENFORMION_AP_PASSWORD": "synthetic-password"}, false},
		{"placeholder password", map[string]string{"ENFORMION_AP_NAME": "synthetic-name", "ENFORMION_AP_PASSWORD": "changeme"}, false},
		{"angle placeholder password", map[string]string{"ENFORMION_AP_NAME": "synthetic-name", "ENFORMION_AP_PASSWORD": "<your-ap-password>"}, false},
		{"dummy credentials", map[string]string{"ENFORMION_AP_NAME": "dummy", "ENFORMION_AP_PASSWORD": "dummy"}, false},
		{"interior angle password", map[string]string{"ENFORMION_AP_NAME": "synthetic-name", "ENFORMION_AP_PASSWORD": "synthetic<a>b"}, true},
		{"interior angle name", map[string]string{"ENFORMION_AP_NAME": "synthetic<a>b", "ENFORMION_AP_PASSWORD": "synthetic-password"}, true},
		{"newline header", map[string]string{"ENFORMION_AP_NAME": "synthetic-name\nAuthorization: bearer secret", "ENFORMION_AP_PASSWORD": "synthetic-password"}, false},
		{"newline session", map[string]string{"ENFORMION_CLIENT_SESSION_ID": "a\nb"}, false},
		{"bad duration", map[string]string{"ENFORMION_TIMEOUT": "forever"}, false},
		{"negative duration", map[string]string{"ENFORMION_TIMEOUT": "-1s"}, false},
		{"bad cap", map[string]string{"ENFORMION_MAX_RESPONSE_BYTES": "none"}, false},
		{"negative cap", map[string]string{"ENFORMION_MAX_RESPONSE_BYTES": "-1"}, false},
		{"oversized cap", map[string]string{"ENFORMION_MAX_RESPONSE_BYTES": "999999999"}, false},
		{"external HTTP", map[string]string{"ENFORMION_BASE_URL": "http://example.test"}, false},
		{"embedded auth", map[string]string{"ENFORMION_BASE_URL": "https://name:secret@example.test"}, false},
		{"embedded query", map[string]string{"ENFORMION_BASE_URL": "https://example.test?secret=1"}, false},
		{"embedded fragment", map[string]string{"ENFORMION_BASE_URL": "https://example.test#secret"}, false},
		{"embedded path", map[string]string{"ENFORMION_BASE_URL": "https://example.test/extra"}, false},
		{"fake loopback", map[string]string{"ENFORMION_BASE_URL": "http://localhost.evil.test"}, false},
		{"loopback", map[string]string{"ENFORMION_BASE_URL": "http://[::1]:3000", "ENFORMION_AP_NAME": "synthetic-name", "ENFORMION_AP_PASSWORD": "synthetic-password"}, true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			cfg, err := enformion.LoadConfig(func(k string) string { return tc.values[k] })
			if tc.ok && err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if !tc.ok && err == nil {
				t.Errorf("accepted invalid config: %+v", cfg)
			}
			if err != nil && (strings.Contains(err.Error(), "synthetic-password") || strings.Contains(err.Error(), "secret")) {
				t.Errorf("secret in error: %v", err)
			}
			if tc.name == "configured" && (cfg.Timeout != 5*time.Second || cfg.MaxResponseBytes != 2048 || cfg.ClientSessionID != "synthetic-session") {
				t.Errorf("configuration = %+v", cfg)
			}
		})
	}
}

func TestInjectedClientPolicies(t *testing.T) {
	var gotCookie bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotCookie = r.Header.Get("Cookie") != ""
		w.Write([]byte(`{}`))
	}))
	defer server.Close()
	cfg := config(server.URL)
	httpClient := server.Client()
	httpClient.Jar = syntheticJar{}
	client, err := enformion.NewClient(cfg, httpClient)
	if err != nil {
		t.Fatal(err)
	}
	_, err = client.SearchPerson(t.Context(), enformion.PersonSearchRequest{LastName: "Example"})
	if err != nil || gotCookie {
		t.Errorf("injected client leaked cookies or search failed: %v, %v", gotCookie, err)
	}
}

type syntheticJar struct{}

func (syntheticJar) SetCookies(_ *url.URL, _ []*http.Cookie) {}
func (syntheticJar) Cookies(_ *url.URL) []*http.Cookie {
	return []*http.Cookie{{Name: "secret", Value: "cookie"}}
}
