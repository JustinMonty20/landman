package parcelrecords

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestDiscoveryVisibleChallengeStopsBeforeFollowingLinks(t *testing.T) {
	for _, stage := range []string{"/", "/search/quick"} {
		for _, message := range []string{`<p>Verify that <strong>you are human</strong></p>`, `<p>Verify   that\n <em>you are</em>   human</p>`} {
			t.Run(stage+message, func(t *testing.T) {
				requests := 0
				srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					requests++
					w.Header().Set("Content-Type", "text/html")
					if r.URL.Path == stage {
						fmt.Fprint(w, strings.ReplaceAll(message, `\n`, "\n"))
						return
					}
					if r.URL.Path == "/" {
						fmt.Fprint(w, `<form id="search-form" action="/search/quick"></form>`)
						return
					}
					t.Errorf("followed challenge: %s", r.URL.Path)
				}))
				defer srv.Close()
				_, _, _, e := (DevnetReader{BaseURL: srv.URL}).Discover(context.Background(), fixturePID)
				if !errors.Is(e, ErrDenied) || requests != map[string]int{"/": 1, "/search/quick": 2}[stage] {
					t.Fatalf("challenge %s: error=%v requests=%d", stage, e, requests)
				}
			})
		}
	}
}
func TestDiscoveryIgnoresHiddenScriptChallenge(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		switch r.URL.Path {
		case "/":
			fmt.Fprint(w, `<script>const label='verify that you are human'</script><form id="search-form" action="/search/quick"></form>`)
		case "/search/quick":
			fmt.Fprint(w, `<a href="/search/ViewQuickSearchResult?property_key=00012345&property_type=Parcel&year=2025&row=1">Parcel</a>`)
		case "/search/ViewQuickSearchResult":
			http.Redirect(w, r, "/parcel/view/00012345/2025", http.StatusFound)
		case "/parcel/view/00012345/2025":
			fmt.Fprint(w, devFixture(t))
		default:
			t.Errorf("unexpected route %s", r.URL.Path)
		}
	}))
	defer srv.Close()
	_, year, years, e := (DevnetReader{BaseURL: srv.URL}).Discover(context.Background(), fixturePID)
	if e != nil || year != 2025 || len(years) != 2 {
		t.Fatalf("ordinary discovery failed: %d %v %v", year, years, e)
	}
}
func TestYearPageVisibleChallenge(t *testing.T) {
	raw := []byte(`<style>.test{content:'access denied'}</style><script>let text='access denied'</script><p>Checking <strong>your browser</strong></p>`)
	_, _, e := parseYearPage(raw, fixturePID, 2025)
	if !errors.Is(e, ErrDenied) {
		t.Fatalf("year page challenge: %v", e)
	}
}
