//go:build postgres

package parcelrecords

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
)

func reviewSite(t *testing.T, denyOlder bool) string {
	page := devFixture(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		switch r.URL.Path {
		case "/":
			fmt.Fprint(w, `<form id="search-form" action="/search/quick"></form>`)
		case "/search/quick":
			fmt.Fprint(w, `<a href="/search/ViewQuickSearchResult?property_key=00012345&property_type=Parcel&year=2025&row=1">Parcel</a>`)
		case "/search/ViewQuickSearchResult":
			http.Redirect(w, r, "/parcel/view/00012345/2025", http.StatusFound)
		case "/parcel/view/00012345/2025":
			fmt.Fprint(w, page)
		case "/parcel/view/00012345/2024":
			if denyOlder {
				http.Error(w, "access denied", http.StatusForbidden)
			} else {
				fmt.Fprint(w, strings.Replace(page, "<span>2025</span>", "<span>2024</span>", 1))
			}
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	return srv.URL
}

func TestIndependentBrowserRequestBudget(t *testing.T) {
	var count atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		count.Add(1)
		if r.URL.Path == "/fixture" {
			w.Header().Set("Content-Type", "text/html")
			for i := 0; i < 96; i++ {
				fmt.Fprintf(w, `<img src="/asset?id=%d">`, i)
			}
		} else {
			w.WriteHeader(204)
		}
	}))
	defer srv.Close()
	exe := os.Getenv("TEST_CHROMIUM")
	if exe == "" {
		t.Fatal("TEST_CHROMIUM required for request admission test")
	}
	_, _, e := (SpatialestReader{Executable: exe, PageURL: srv.URL + "/fixture"}).Read(context.Background(), fixturePID)
	if e == nil {
		t.Fatal("browser accepted request budget overflow")
	}
	if count.Load() > 80 {
		t.Fatalf("sent %d requests to local server despite 80-request ceiling; final error=%v", count.Load(), e)
	}
}

func TestIndependentInitialYear(t *testing.T) {
	s, a, _, p := recordsFixture(t)
	ctx := context.Background()
	s.Devnet = DevnetReader{BaseURL: reviewSite(t, true)}
	if _, e := s.Request(ctx, a, p); e != nil {
		t.Fatal(e)
	}
	c, e := s.claim(ctx)
	if e != nil {
		t.Fatal(e)
	}
	if e = s.attempt(ctx, c, "spatialest", nil, "failed", "fixture", errors.New("no browser")); e != nil {
		t.Fatal(e)
	}
	if e = s.process(ctx, c); e != nil {
		t.Fatal(e)
	}
	r, e := s.Read(ctx, a, p, 0)
	if e != nil {
		t.Fatal(e)
	}
	for _, x := range r.Snapshots {
		if x.Source == "devnet" && *x.Year == 2025 {
			return
		}
	}
	t.Fatalf("successfully received 2025 was not published: %d snapshots; attempts=%+v", len(r.Snapshots), r.Attempts)
}
func TestIndependentRecoveredCompleteness(t *testing.T) {
	s, a, _, p := recordsFixture(t)
	ctx := context.Background()
	s.Devnet = DevnetReader{BaseURL: reviewSite(t, false)}
	if _, e := s.Request(ctx, a, p); e != nil {
		t.Fatal(e)
	}
	c, e := s.claim(ctx)
	if e != nil {
		t.Fatal(e)
	}
	y := 2024
	if e = s.attempt(ctx, c, "spatialest", nil, "failed", "fixture", errors.New("no browser")); e != nil {
		t.Fatal(e)
	}
	if e = s.attempt(ctx, c, "devnet", &y, "failed", "year", errors.New("failed")); e != nil {
		t.Fatal(e)
	}
	if _, e = s.DB.Exec(ctx, `UPDATE user_parcel_record_operations SET lease_until=now()-interval '1 second' WHERE id=$1`, c.id); e != nil {
		t.Fatal(e)
	}
	if e = s.ProcessPending(ctx); e != nil {
		t.Fatal(e)
	}
	r, e := s.Read(ctx, a, p, 0)
	if e != nil {
		t.Fatal(e)
	}
	if r.Settings.DevnetLastSuccess != nil {
		t.Fatalf("last all-year success advanced to %v despite persisted failed 2024 and no 2024 snapshot", r.Settings.DevnetLastSuccess)
	}
}
func TestIndependentChallengeDiscovery(t *testing.T) {
	for _, stage := range []string{"/", "/search/quick"} {
		t.Run(stage, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "text/html")
				if r.URL.Path == stage {
					fmt.Fprint(w, `<p>Verify you are human</p>`)
				} else {
					fmt.Fprint(w, `<form id="search-form" action="/search/quick"></form>`)
				}
			}))
			defer srv.Close()
			_, _, _, e := (DevnetReader{BaseURL: srv.URL}).Discover(context.Background(), fixturePID)
			if !errors.Is(e, ErrDenied) {
				t.Fatalf("not a pausing denial: %v", e)
			}
		})
	}
}
func TestIndependentDevnetHeaderDrift(t *testing.T) {
	page := strings.Replace(devFixture(t), "<th>Total Due</th><th>Total Paid</th>", "<th>Total Paid</th><th>Total Due</th>", 1)
	f, _, e := parseYearPage([]byte(page), fixturePID, 2025)
	if e == nil && f.PaymentHistory[1].Paid.Cents != 100000 {
		t.Fatalf("paid $1000 (under Total Paid) was published as due; parsed paid=%d cents, due=%d", f.PaymentHistory[1].Paid.Cents, f.PaymentHistory[1].Due.Cents)
	}
}
func TestIndependentPaymentHistoryDiff(t *testing.T) {
	fields, e := changedFields([]byte(`[{"year":2025,"paid":{"state":"value","cents":100}}]`), []byte(`[{"year":2025,"paid":{"state":"value","cents":200}}]`))
	if e != nil {
		t.Fatal(e)
	}
	if _, ok := fields[""]; ok {
		t.Fatalf("updated payment history yields empty field name; UI displays fallback for old and new values")
	}
}
