package enformion_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/JustinMonty20/landman/internal/enformion"
)

func config(url string) enformion.Config {
	return enformion.Config{BaseURL: url, APName: "synthetic-name-secret", APPassword: "synthetic-password-secret", ClientSessionID: "synthetic-session-secret"}
}
func integer(n int) *int { return &n }

func TestWireRequests(t *testing.T) {
	person := enformion.PersonSearchRequest{
		FirstName: "Ada", MiddleName: "M", LastName: "Example", Akas: []enformion.Name{{FirstName: "A", LastName: "Example"}},
		Dob: "2000-01-01", Age: integer(0), AgeRangeMinAge: integer(0), AgeRangeMaxAge: integer(70), AgeRange: "0-70",
		Addresses: []enformion.Address{{AddressLine1: "PO Box 3", AddressLine2: "Unit 4", County: "Union"}},
		Email:     "synthetic@example.test", Phone: "5550100", Relatives: []enformion.Name{{FirstName: "Bob"}},
		TahoeIds: []string{"id-a"}, FirstNameCharOffset: integer(0), LastNameCharOffset: integer(1),
		DobFormat: "yyyy-MM-dd", MaxAddressYears: integer(0), MaxPhoneYears: integer(2),
		Page: integer(0), ResultsPerPage: integer(2), Includes: []string{"explicit-include"}, FilterOptions: []string{"explicit-filter"},
	}
	business := enformion.BusinessSearchRequest{BusinessName: "Sample LLC", FirstName: "Pat", MiddleName: "Q", LastName: "Example", CreditorName: "Synthetic", AddressLine1: "PO Box 3", AddressLine2: "Unit 4", County: "Union", PoseidonID: "p-id", TahoeID: "t-id", TaxID: "tax-id", BusinessType: "type", Page: integer(0), ResultsPerPage: integer(2)}
	tests := []struct {
		name, path, kind, want string
		call                   func(*enformion.Client) (json.RawMessage, error)
	}{
		{"person", "/PersonSearch", "Person", `{"FirstName":"Ada","MiddleName":"M","LastName":"Example","Akas":[{"FirstName":"A","LastName":"Example"}],"Dob":"2000-01-01","Age":0,"AgeRangeMinAge":0,"AgeRangeMaxAge":70,"AgeRange":"0-70","Addresses":[{"AddressLine1":"PO Box 3","AddressLine2":"Unit 4","County":"Union"}],"Email":"synthetic@example.test","Phone":"5550100","Relatives":[{"FirstName":"Bob"}],"TahoeIds":["id-a"],"FirstNameCharOffset":0,"LastNameCharOffset":1,"DobFormat":"yyyy-MM-dd","MaxAddressYears":0,"MaxPhoneYears":2,"Page":0,"ResultsPerPage":2,"Includes":["explicit-include"],"FilterOptions":["explicit-filter"]}`, func(c *enformion.Client) (json.RawMessage, error) {
			return c.SearchPerson(context.Background(), person)
		}},
		{"business", "/BusinessV2Search", "BusinessV2", `{"businessName":"Sample LLC","firstName":"Pat","middleName":"Q","lastName":"Example","creditorName":"Synthetic","addressLine1":"PO Box 3","addressLine2":"Unit 4","county":"Union","poseidonId":"p-id","tahoeId":"t-id","taxId":"tax-id","businessType":"type","page":0,"resultsPerPage":2}`, func(c *enformion.Client) (json.RawMessage, error) {
			return c.SearchBusiness(context.Background(), business)
		}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var count atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				count.Add(1)
				if r.Method != http.MethodPost || r.URL.Path != tc.path || r.URL.RawQuery != "" {
					t.Errorf("request = %s %s", r.Method, r.URL)
				}
				for header, value := range map[string]string{"Content-Type": "application/json", "Accept": "application/json", "galaxy-ap-name": "synthetic-name-secret", "galaxy-ap-password": "synthetic-password-secret", "galaxy-client-session-id": "synthetic-session-secret", "galaxy-search-type": tc.kind} {
					if got := r.Header.Get(header); got != value {
						t.Errorf("%s = %q", header, got)
					}
				}
				if r.Header.Get("Authorization") != "" || r.Header.Get("galaxy-client-type") != "" || r.Header.Get("Idempotency-Key") != "" {
					t.Error("unexpected auth, client-type, or idempotency header")
				}
				body, _ := io.ReadAll(r.Body)
				var got, want any
				if err := json.Unmarshal(body, &got); err != nil {
					t.Error(err)
				}
				if err := json.Unmarshal([]byte(tc.want), &want); err != nil {
					t.Fatal(err)
				}
				if !reflect.DeepEqual(got, want) {
					t.Errorf("wire JSON = %s; want %s", body, tc.want)
				}
				fmt.Fprint(w, `{"unknownEnvelope":{"unknownField":12}}`)
			}))
			defer server.Close()
			client, err := enformion.NewClient(config(server.URL), server.Client())
			if err != nil {
				t.Fatal(err)
			}
			out, err := tc.call(client)
			if err != nil || string(out) != `{"unknownEnvelope":{"unknownField":12}}` {
				t.Errorf("response = %s, %v", out, err)
			}
			if count.Load() != 1 {
				t.Errorf("requests = %d", count.Load())
			}
		})
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestSearchBodyCannotBeReplayed(t *testing.T) {
	var count int
	transport := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		count++
		if r.GetBody != nil {
			t.Error("search body can be replayed by transport")
		}
		body, err := io.ReadAll(r.Body)
		if err != nil || string(body) != `{"LastName":"Example"}` {
			t.Errorf("request body = %s, %v", body, err)
		}
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(`{}`)), Header: make(http.Header)}, nil
	})
	c, err := enformion.NewClient(config("https://example.test"), &http.Client{Transport: transport})
	if err != nil {
		t.Fatal(err)
	}
	out, err := c.SearchPerson(context.Background(), enformion.PersonSearchRequest{LastName: "Example"})
	if err != nil || string(out) != `{}` || count != 1 {
		t.Errorf("search = %s, %v; attempts = %d", out, err, count)
	}
}

func TestResponseUTF8(t *testing.T) {
	for _, tc := range []struct {
		name  string
		body  []byte
		valid bool
	}{
		{"invalid", []byte{'"', 0xff, '"'}, false},
		{"unicode", []byte(`{"name":"José ☃"}`), true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write(tc.body) }))
			defer server.Close()
			c, err := enformion.NewClient(config(server.URL), nil)
			if err != nil {
				t.Fatal(err)
			}
			out, err := c.SearchPerson(context.Background(), enformion.PersonSearchRequest{LastName: "Example"})
			if tc.valid {
				if err != nil || string(out) != string(tc.body) {
					t.Errorf("response = %q, %v; want original bytes %q", out, err, tc.body)
				}
			} else if err == nil || out != nil {
				t.Errorf("invalid UTF-8 response = %q, %v", out, err)
			}
		})
	}
}

func TestRejectEmptySearch(t *testing.T) {
	var count atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { count.Add(1) }))
	defer server.Close()
	c, err := enformion.NewClient(config(server.URL), nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, request := range []enformion.PersonSearchRequest{{}, {Page: integer(1), Includes: []string{"anything"}}, {Addresses: []enformion.Address{{}}}} {
		if _, err := c.SearchPerson(context.Background(), request); err == nil {
			t.Error("empty person search accepted")
		}
	}
	if _, err := c.SearchBusiness(context.Background(), enformion.BusinessSearchRequest{ResultsPerPage: integer(2)}); err == nil {
		t.Error("empty business search accepted")
	}
	if count.Load() != 0 {
		t.Errorf("requests = %d", count.Load())
	}
}

func TestStatusAndInvalidResponses(t *testing.T) {
	for _, code := range []int{401, 403, 429, 500} {
		t.Run(fmt.Sprint(code), func(t *testing.T) {
			var count atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				count.Add(1)
				w.WriteHeader(code)
				fmt.Fprint(w, "synthetic-password-secret private source record")
			}))
			defer server.Close()
			c, _ := enformion.NewClient(config(server.URL), nil)
			_, err := c.SearchBusiness(context.Background(), enformion.BusinessSearchRequest{BusinessName: "Sample LLC"})
			var status *enformion.StatusError
			if !errors.As(err, &status) || status.StatusCode != code {
				t.Errorf("status error = %v", err)
			}
			if err == nil || strings.Contains(err.Error(), "synthetic") || strings.Contains(err.Error(), server.URL) {
				t.Errorf("unsafe error = %v", err)
			}
			if count.Load() != 1 {
				t.Errorf("requests = %d", count.Load())
			}
		})
	}
	for _, body := range []string{"", " ", "not JSON", `{"broken":`, strings.Repeat("x", 90)} {
		t.Run(fmt.Sprintf("body-%d-%s", len(body), body[:min(len(body), 4)]), func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, body) }))
			defer server.Close()
			cfg := config(server.URL)
			cfg.MaxResponseBytes = 32
			c, _ := enformion.NewClient(cfg, nil)
			if result, err := c.SearchPerson(context.Background(), enformion.PersonSearchRequest{LastName: "Example"}); err == nil || result != nil || strings.Contains(err.Error(), body) && strings.TrimSpace(body) != "" {
				t.Errorf("invalid response = %s, %v", result, err)
			}
		})
	}
}

func TestResponseCap(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, `{"data":"`+strings.Repeat("x", 100)+`"}`) }))
	defer server.Close()
	cfg := config(server.URL)
	cfg.MaxResponseBytes = 32
	c, err := enformion.NewClient(cfg, nil)
	if err != nil {
		t.Fatal(err)
	}
	result, err := c.SearchPerson(context.Background(), enformion.PersonSearchRequest{LastName: "Example"})
	if result != nil || err == nil || !strings.Contains(err.Error(), "exceeds limit") {
		t.Errorf("oversized valid JSON = %s, %v", result, err)
	}
}

func TestRedirectNeverRepeats(t *testing.T) {
	for _, crossHost := range []bool{false, true} {
		t.Run(fmt.Sprint(crossHost), func(t *testing.T) {
			var first, second atomic.Int32
			destination := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { second.Add(1) }))
			defer destination.Close()
			var server *httptest.Server
			server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				first.Add(1)
				target := server.URL
				if crossHost {
					target = destination.URL
				}
				http.Redirect(w, r, target+"/PersonSearch", http.StatusTemporaryRedirect)
			}))
			defer server.Close()
			c, _ := enformion.NewClient(config(server.URL), destination.Client())
			_, err := c.SearchPerson(context.Background(), enformion.PersonSearchRequest{LastName: "Example"})
			var status *enformion.StatusError
			if !errors.As(err, &status) || status.StatusCode != 307 || first.Load() != 1 || second.Load() != 0 {
				t.Errorf("redirect = %v; attempts = %d, %d", err, first.Load(), second.Load())
			}
		})
	}
}

func TestCancellationAndTimeout(t *testing.T) {
	var count atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		count.Add(1)
		time.Sleep(100 * time.Millisecond)
		fmt.Fprint(w, `{}`)
	}))
	defer server.Close()
	cfg := config(server.URL)
	cfg.Timeout = 20 * time.Millisecond
	client := server.Client()
	client.Timeout = time.Hour
	c, err := enformion.NewClient(cfg, client)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err = c.SearchPerson(ctx, enformion.PersonSearchRequest{LastName: "Example"})
	if !errors.Is(err, context.Canceled) || count.Load() != 0 {
		t.Errorf("canceled = %v, requests = %d", err, count.Load())
	}
	_, err = c.SearchPerson(context.Background(), enformion.PersonSearchRequest{LastName: "Example"})
	if !errors.Is(err, context.DeadlineExceeded) || count.Load() != 1 {
		t.Errorf("timeout = %v, requests = %d", err, count.Load())
	}
}

func TestNoTransportErrorLeak(t *testing.T) {
	c, err := enformion.NewClient(config("http://127.0.0.1:1"), &http.Client{Transport: failingTransport{}})
	if err != nil {
		t.Fatal(err)
	}
	_, err = c.SearchPerson(context.Background(), enformion.PersonSearchRequest{LastName: "Example"})
	if err == nil || strings.Contains(err.Error(), "synthetic-password-secret") || strings.Contains(err.Error(), "127.0.0.1") || !errors.Is(err, errTransport) {
		t.Errorf("unsafe transport error = %v", err)
	}
}

var errTransport = errors.New("synthetic-password-secret")

type failingTransport struct{}

func (failingTransport) RoundTrip(*http.Request) (*http.Response, error) { return nil, errTransport }
