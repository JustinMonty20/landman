//go:build postgres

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

func TestHistoryAfterReclaimStaysIncomplete(t *testing.T) {
	s, a, _, p := recordsFixture(t)
	page := devFixture(t)
	ctx := context.Background()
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
	if e = s.rememberDevnetYears(ctx, c, []int{2024, 2025}); e != nil {
		t.Fatal(e)
	}
	for _, year := range []int{2025, 2024} {
		raw := []byte(strings.Replace(page, "<span>2025</span>", fmt.Sprintf("<span>%d</span>", year), 1))
		facts, _, err := parseYearPage(raw, fixturePID, year)
		if err != nil {
			t.Fatal(err)
		}
		if year == 2025 {
			if err = s.rememberOperationHistory(ctx, c, facts.PaymentHistory); err != nil {
				t.Fatal(err)
			}
			if err = s.publish(ctx, c, "devnet_history", nil, raw, facts.PaymentHistory, ""); err != nil {
				t.Fatal(err)
			}
		}
		facts.PaymentHistory = nil
		if err = s.publish(ctx, c, "devnet", &year, raw, facts, fmt.Sprint(year)); err != nil {
			t.Fatal(err)
		}
	}
	if _, e = s.DB.Exec(ctx, `UPDATE user_parcel_record_operations SET lease_until=now()-interval '1 second' WHERE id=$1`, c.id); e != nil {
		t.Fatal(e)
	}
	changed := strings.Replace(page, "<td>$800</td><td>$800</td>", "<td>$800</td><td>$700</td>", 1)
	if changed == page {
		t.Fatal("fixture unchanged")
	}
	var olderRequests int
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
			fmt.Fprint(w, changed)
		case "/parcel/view/00012345/2024":
			olderRequests++
			fmt.Fprint(w, page)
		default:
			t.Errorf("unexpected %s", r.URL.Path)
		}
	}))
	defer srv.Close()
	s.Devnet = DevnetReader{BaseURL: srv.URL}
	if e = s.ProcessPending(ctx); e != nil {
		t.Fatal(e)
	}
	var allYears int
	if e = s.DB.QueryRow(ctx, `SELECT count(*) FROM user_parcel_record_attempts WHERE operation_id=$1 AND stage='all-years' AND status='success'`, c.id).Scan(&allYears); e != nil {
		t.Fatal(e)
	}
	if allYears != 0 || olderRequests != 0 {
		t.Fatalf("reclaimed inconsistent history certified or refetched completed year: allYears=%d olderRequests=%d", allYears, olderRequests)
	}
	out, e := s.Read(ctx, a, p, 0)
	if e != nil {
		t.Fatal(e)
	}
	if out.Operation.Status != "partial" || out.Settings.DevnetLastSuccess != nil {
		t.Fatalf("mismatch must remain partial: %+v", out.Operation)
	}
	var paid int64
	if e = s.DB.QueryRow(ctx, `SELECT (facts->0->'paid'->>'cents')::bigint FROM user_parcel_record_snapshots WHERE user_id=$1 AND parcel_id=$2 AND source='devnet_history' ORDER BY id DESC LIMIT 1`, a, p).Scan(&paid); e != nil {
		t.Fatal(e)
	}
	if paid != 80000 {
		t.Fatalf("previous successful history overwritten: paid=%d", paid)
	}
}

func TestNewOperationMaySeeChangedHistory(t *testing.T) {
	s, a, _, p := recordsFixture(t)
	ctx := context.Background()
	page := devFixture(t)
	changed := strings.Replace(page, "<td>$800</td><td>$800</td>", "<td>$800</td><td>$700</td>", 1)
	current := page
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
			fmt.Fprint(w, current)
		case "/parcel/view/00012345/2024":
			fmt.Fprint(w, strings.Replace(current, "<span>2025</span>", "<span>2024</span>", 1))
		default:
			t.Errorf("unexpected %s", r.URL.Path)
		}
	}))
	defer srv.Close()
	s.Devnet = DevnetReader{BaseURL: srv.URL}
	for _, source := range []string{page, changed} {
		current = source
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
		var allYears int
		if e = s.DB.QueryRow(ctx, `SELECT count(*) FROM user_parcel_record_attempts WHERE operation_id=$1 AND stage='all-years' AND status='success'`, c.id).Scan(&allYears); e != nil {
			t.Fatal(e)
		}
		if allYears != 1 {
			t.Fatalf("new operation must accept internally consistent changed history: %d", allYears)
		}
	}
}
