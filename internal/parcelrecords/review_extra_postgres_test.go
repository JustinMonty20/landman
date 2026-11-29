//go:build postgres

package parcelrecords

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
)

func TestIndependentMissingDevnetValue(t *testing.T) {
	page := devFixture(t)
	empty := strings.Replace(page, "<div>$1,000</div>", "<div></div>", 1)
	absent := strings.Replace(page, `<div><div class="inner-label">Total Tax</div><div>$1,000</div></div>`, "", 1)
	a, _, e := parseYearPage([]byte(empty), fixturePID, 2025)
	if e != nil {
		t.Fatal(e)
	}
	b, _, e := parseYearPage([]byte(absent), fixturePID, 2025)
	if e != nil {
		t.Fatal(e)
	}
	if reflect.DeepEqual(a.TotalTax, b.TotalTax) {
		t.Fatalf("missing and explicitly blank Total Tax are identical: %+v", b.TotalTax)
	}
}
func TestChallengePausesFutureScheduledAndManualChecks(t *testing.T) {
	for _, stage := range []string{"/", "/search/quick"} {
		t.Run(stage, func(t *testing.T) {
			s, a, _, p := recordsFixture(t)
			var count int
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				count++
				w.Header().Set("Content-Type", "text/html")
				if r.URL.Path == stage {
					fmt.Fprint(w, `<p>Verify you are human</p>`)
				} else {
					fmt.Fprint(w, `<form id="search-form" action="/search/quick"></form>`)
				}
			}))
			defer srv.Close()
			s.Devnet = DevnetReader{BaseURL: srv.URL}
			ctx := context.Background()
			for i := 0; i < 2; i++ {
				if _, e := s.Request(ctx, a, p); e != nil {
					t.Fatal(e)
				}
				c, e := s.claim(ctx)
				if e != nil {
					t.Fatal(e)
				}
				if e = s.attempt(ctx, c, "spatialest", nil, "failed", "fixture", fmt.Errorf("browser unavailable")); e != nil {
					t.Fatal(e)
				}
				if e = s.process(ctx, c); e != nil {
					t.Fatal(e)
				}
				out, e := s.Read(ctx, a, p, 0)
				if e != nil {
					t.Fatal(e)
				}
				if !out.Settings.DevnetPaused || out.Operation.Status != "partial" {
					t.Fatalf("challenge not paused: %+v", out)
				}
				if i == 0 {
					var denied int
					if e = s.DB.QueryRow(ctx, `SELECT count(*) FROM user_parcel_record_attempts WHERE operation_id=$1 AND source='devnet' AND status='denied'`, c.id).Scan(&denied); e != nil || denied != 1 {
						t.Fatalf("denial attempt and pause not committed together: %d %v", denied, e)
					}
				}
			}
			want := 1
			if stage == "/search/quick" {
				want = 2
			}
			if count != want {
				t.Fatalf("challenge stage %s received %d requests; expected %d before and zero after denial", stage, count, want)
			}
		})
	}
}

func TestPaymentHistoryDisagreementIncomplete(t *testing.T) {
	s, a, _, p := recordsFixture(t)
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
			fmt.Fprint(w, strings.Replace(strings.Replace(page, "<span>2025</span>", "<span>2024</span>", 1), "<td>$800</td><td>$800</td>", "<td>$800</td><td>$700</td>", 1))
		default:
			t.Errorf("unexpected request: %s", r.URL.Path)
		}
	}))
	defer srv.Close()
	s.Devnet = DevnetReader{BaseURL: srv.URL}
	ctx := context.Background()
	if _, e := s.Request(ctx, a, p); e != nil {
		t.Fatal(e)
	}
	c, e := s.claim(ctx)
	if e != nil {
		t.Fatal(e)
	}
	if e = s.attempt(ctx, c, "spatialest", nil, "failed", "fixture", fmt.Errorf("browser unavailable")); e != nil {
		t.Fatal(e)
	}
	if e = s.process(ctx, c); e != nil {
		t.Fatal(e)
	}
	out, e := s.Read(ctx, a, p, 0)
	if e != nil {
		t.Fatal(e)
	}
	if out.Operation.Status != "partial" || out.Settings.DevnetLastSuccess != nil {
		t.Fatalf("conflicting history marked all-years success: %+v", out)
	}
	var verified, history bool
	for _, x := range out.Snapshots {
		if x.Source == "devnet_history" {
			history = true
		}
		if x.Source == "devnet" && x.Year != nil && *x.Year == 2025 {
			verified = true
		}
	}
	if !verified || !history {
		t.Fatalf("lost valid first year or shared history: %+v", out.Snapshots)
	}
}

func TestReclaimedSuccessAttemptWithoutSnapshotIsIncomplete(t *testing.T) {
	s, a, _, p := recordsFixture(t)
	s.Devnet = DevnetReader{BaseURL: reviewSite(t, false)}
	ctx := context.Background()
	if _, e := s.Request(ctx, a, p); e != nil {
		t.Fatal(e)
	}
	c, e := s.claim(ctx)
	if e != nil {
		t.Fatal(e)
	}
	if e = s.attempt(ctx, c, "spatialest", nil, "failed", "fixture", fmt.Errorf("browser unavailable")); e != nil {
		t.Fatal(e)
	}
	year := 2024
	if e = s.attempt(ctx, c, "devnet", &year, "success", "published", nil); e != nil {
		t.Fatal(e)
	}
	if _, e = s.DB.Exec(ctx, `UPDATE user_parcel_record_operations SET lease_until=now()-interval '1 second' WHERE id=$1`, c.id); e != nil {
		t.Fatal(e)
	}
	if e = s.ProcessPending(ctx); e != nil {
		t.Fatal(e)
	}
	out, e := s.Read(ctx, a, p, 0)
	if e != nil {
		t.Fatal(e)
	}
	if out.Operation.Status != "partial" || out.Settings.DevnetLastSuccess != nil {
		t.Fatalf("missing persisted year snapshot marked complete: %+v", out)
	}
}
func TestReclaimedDiscoveryCannotForgetUnfetchedYear(t *testing.T) {
	s, a, _, p := recordsFixture(t)
	ctx := context.Background()
	page := devFixture(t)
	var requests int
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
			fmt.Fprint(w, strings.Replace(page, `<a href="/parcel/view/00012345/2024">2024</a>`, "", 1))
		default:
			requests++
			t.Errorf("unexpected linked year fetch: %s", r.URL.Path)
		}
	}))
	defer srv.Close()
	s.Devnet = DevnetReader{BaseURL: srv.URL}
	if _, e := s.Request(ctx, a, p); e != nil {
		t.Fatal(e)
	}
	c, e := s.claim(ctx)
	if e != nil {
		t.Fatal(e)
	}
	if e = s.attempt(ctx, c, "spatialest", nil, "failed", "fixture", fmt.Errorf("browser unavailable")); e != nil {
		t.Fatal(e)
	}
	// The first claim recorded a two-year menu and crashed before publishing 2024.
	if e = s.rememberDevnetYears(ctx, c, []int{2024, 2025}); e != nil {
		t.Fatal(e)
	}
	if _, e = s.DB.Exec(ctx, `UPDATE user_parcel_record_operations SET lease_until=now()-interval '1 second' WHERE id=$1`, c.id); e != nil {
		t.Fatal(e)
	}
	if e = s.ProcessPending(ctx); e != nil {
		t.Fatal(e)
	}
	out, e := s.Read(ctx, a, p, 0)
	if e != nil {
		t.Fatal(e)
	}
	if requests != 0 || out.Operation.Status != "partial" || out.Settings.DevnetLastSuccess != nil {
		t.Fatalf("recovered scan forgot original menu: requests=%d status=%+v last=%v", requests, out.Operation, out.Settings.DevnetLastSuccess)
	}
	var missing int
	if e = s.DB.QueryRow(ctx, `SELECT count(*) FROM user_parcel_record_attempts WHERE operation_id=$1 AND source='devnet' AND source_year=2024 AND stage='discovered'`, c.id).Scan(&missing); e != nil || missing != 1 {
		t.Fatalf("lost verified 2024 after crash: %d %v", missing, e)
	}
}
func TestIndependentLinkedYearConsistency(t *testing.T) {
	s, a, _, p := recordsFixture(t)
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
			fmt.Fprint(w, strings.Replace(page, "<span>2025</span>", `<span>2024</span><a href="/parcel/view/00012345/2023">2023</a>`, 1))
		default:
			t.Errorf("unexpected source request: %s", r.URL.Path)
		}
	}))
	defer srv.Close()
	s.Devnet = DevnetReader{BaseURL: srv.URL}
	ctx := context.Background()
	if _, e := s.Request(ctx, a, p); e != nil {
		t.Fatal(e)
	}
	c, e := s.claim(ctx)
	if e != nil {
		t.Fatal(e)
	}
	if e = s.attempt(ctx, c, "spatialest", nil, "failed", "fixture", fmt.Errorf("browser unavailable")); e != nil {
		t.Fatal(e)
	}
	if e = s.process(ctx, c); e != nil {
		t.Fatal(e)
	}
	out, e := s.Read(ctx, a, p, 0)
	if e != nil {
		t.Fatal(e)
	}
	if out.Operation.Status != "partial" || out.Settings.DevnetLastSuccess != nil {
		t.Fatalf("menu inconsistency marked complete: %+v", out)
	}
	found := false
	for _, snap := range out.Snapshots {
		if snap.Source == "devnet" && snap.Year != nil && *snap.Year == 2025 {
			found = true
		}
	}
	if !found {
		t.Fatal("lost validated discovery year on menu inconsistency")
	}
}
