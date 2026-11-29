//go:build postgres

package parcelrecords

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/JustinMonty20/landman/internal/jobs"
	"github.com/jackc/pgx/v5/pgxpool"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func recordsFixture(t *testing.T) (Service, string, string, string) {
	t.Helper()
	dsn := os.Getenv("RECORDS_TEST_DATABASE_URL")
	if dsn == "" {
		t.Fatal("RECORDS_TEST_DATABASE_URL required")
	}
	db, e := pgxpool.New(context.Background(), dsn)
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(db.Close)
	var dbname string
	if e = db.QueryRow(context.Background(), "select current_database()").Scan(&dbname); e != nil || !strings.HasPrefix(dbname, "landman_records_test_") {
		t.Fatal("refusing non-disposable DB")
	}
	runner, e := jobs.NewRunner(db)
	if e != nil {
		t.Fatal(e)
	}
	ctx := context.Background()
	stamp := fmt.Sprint(time.Now().UnixNano())
	var a, b, p string
	for i, ptr := range []*string{&a, &b} {
		e = db.QueryRow(ctx, `INSERT INTO app_users(google_subject,email,display_name) VALUES($1,$2,'Fixture') RETURNING id::text`, stamp+fmt.Sprint(i), stamp+fmt.Sprint(i)+"@example.test").Scan(ptr)
		if e != nil {
			t.Fatal(e)
		}
		var st string
		e = db.QueryRow(ctx, `INSERT INTO user_lead_states(user_id,name,position) VALUES($1,'Fixture',0) RETURNING id::text`, *ptr).Scan(&st)
		if e != nil {
			t.Fatal(e)
		}
		_ = st
	}
	e = db.QueryRow(ctx, `INSERT INTO parcels(county_id,county_code,source_name,source_parcel_id,parcel_number) VALUES('union','union','union_county_gis',$1,$2) RETURNING id::text`, stamp, fixturePID).Scan(&p)
	if e != nil {
		t.Fatal(e)
	}
	for _, u := range []string{a, b} {
		_, e = db.Exec(ctx, `INSERT INTO user_parcels(user_id,parcel_id,state_id) SELECT $1,$2,id FROM user_lead_states WHERE user_id=$1`, u, p)
		if e != nil {
			t.Fatal(e)
		}
	}
	t.Cleanup(func() {
		db.Exec(ctx, `DELETE FROM app_users WHERE id IN ($1,$2)`, a, b)
		db.Exec(ctx, `DELETE FROM parcels WHERE id=$1`, p)
	})
	return Service{DB: db, Runner: runner}, a, b, p
}
func TestQueueSettingsIsolationAndRemoval(t *testing.T) {
	s, a, b, p := recordsFixture(t)
	ctx := context.Background()
	if _, e := s.Request(ctx, "00000000-0000-4000-8000-000000000000", p); !errors.Is(e, ErrNotFavorite) {
		t.Fatalf("foreign user request %v", e)
	}
	if _, e := s.Read(ctx, b, p, 0); e != nil {
		t.Fatal(e)
	}
	first, e := s.Request(ctx, a, p)
	if e != nil {
		t.Fatal(e)
	}
	const attempts = 8
	var wg sync.WaitGroup
	for i := 0; i < attempts; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			op, e := s.Request(ctx, a, p)
			if e != nil || op.ID != first.ID {
				t.Errorf("coalesce %+v %v", op, e)
			}
		}()
	}
	wg.Wait()
	var count int
	if e = s.DB.QueryRow(ctx, `SELECT count(*) FROM user_parcel_record_operations WHERE user_id=$1 AND parcel_id=$2`, a, p).Scan(&count); e != nil || count != 1 {
		t.Fatalf("queue count %d %v", count, e)
	}
	_, e = s.SetSettings(ctx, a, p, Settings{Enabled: true, IntervalMinutes: func() *int { n := 1440; return &n }(), Revision: 1})
	if e != nil {
		t.Fatal(e)
	}
	if _, e = s.SetSettings(ctx, a, p, Settings{Enabled: true, IntervalMinutes: func() *int { n := 1440; return &n }(), Revision: 1}); !errors.Is(e, ErrConflict) {
		t.Fatalf("stale revision %v", e)
	}
	if _, e = s.SetSettings(ctx, b, p, Settings{Revision: 1}); e != nil {
		t.Fatal(e)
	}
	if _, e = s.SetSettings(ctx, a, p, Settings{Enabled: true, IntervalMinutes: func() *int { n := 1; return &n }(), Revision: 2}); e == nil {
		t.Fatal("unsafe schedule accepted")
	}
	if _, e = s.DB.Exec(ctx, `UPDATE user_parcel_record_settings SET next_due_at=now()-interval '60 days' WHERE user_id=$1 AND parcel_id=$2`, a, p); e != nil {
		t.Fatal(e)
	}
	if e = s.EnqueueDue(ctx); e != nil {
		t.Fatal(e)
	}
	if e = s.EnqueueDue(ctx); e != nil {
		t.Fatal(e)
	}
	var due time.Time
	if e = s.DB.QueryRow(ctx, `SELECT next_due_at FROM user_parcel_record_settings WHERE user_id=$1 AND parcel_id=$2`, a, p).Scan(&due); e != nil || due.Before(time.Now()) {
		t.Fatalf("missed interval catchup %v %v", due, e)
	}
	c, e := s.claim(ctx)
	if e != nil || c.user != a {
		t.Fatalf("expected account claim %+v %v", c, e)
	}
	if _, e = s.DB.Exec(ctx, `UPDATE user_parcels SET favorite=false,revision=revision+1 WHERE user_id=$1 AND parcel_id=$2`, a, p); e != nil {
		t.Fatal(e)
	}
	if e = s.publish(ctx, c, "spatialest", nil, spatialFixture(t), SpatialFacts{}, ""); e == nil {
		t.Fatal("stale favorite published")
	}
	if _, e = s.Read(ctx, a, p, 0); !errors.Is(e, ErrNotFavorite) {
		t.Fatalf("unfavorited read %v", e)
	}
}
func TestPublicationVersionsAndPrivacy(t *testing.T) {
	s, a, b, p := recordsFixture(t)
	ctx := context.Background()
	raw := spatialFixture(t)
	facts, e := parseSpatial(raw, fixturePID)
	if e != nil {
		t.Fatal(e)
	}
	_, e = s.Request(ctx, a, p)
	if e != nil {
		t.Fatal(e)
	}
	c, e := s.claim(ctx)
	if e != nil {
		t.Fatal(e)
	}
	if e = s.publish(ctx, c, "spatialest", nil, raw, facts, ""); e != nil {
		t.Fatal(e)
	}
	if e = s.publish(ctx, c, "spatialest", nil, raw, facts, ""); e != nil {
		t.Fatal(e)
	}
	out, e := s.Read(ctx, a, p, 0)
	if e != nil || len(out.Snapshots) != 1 || out.UnreviewedChanges != 0 {
		t.Fatalf("baseline/unchanged generated a change %v %+v", e, out)
	}
	if other, e := s.Read(ctx, b, p, 0); e != nil || len(other.Snapshots) != 0 {
		t.Fatal("cross account leak", e)
	}
	facts.Identity.Street = "2 Fixture Lane"
	if e = s.publish(ctx, c, "spatialest", nil, raw, facts, ""); e != nil {
		t.Fatal(e)
	}
	out, e = s.Read(ctx, a, p, 0)
	if e != nil || len(out.Snapshots) != 2 || out.UnreviewedChanges != 1 || len(out.Changes) != 1 || out.Changes[0].Field != "identity.PHYSSTRADD" || string(out.Changes[0].Old) != `"1 Fixture Lane"` || string(out.Changes[0].New) != `"2 Fixture Lane"` {
		t.Fatalf("changed version or field difference %v %+v", e, out)
	}
	if _, e = s.Acknowledge(ctx, b, p, out.LatestChangeID, 1); !errors.Is(e, ErrInvalidSettings) {
		t.Fatalf("other account acknowledged foreign change %v", e)
	}
	if _, e = s.Acknowledge(ctx, a, p, out.LatestChangeID, 1); e != nil {
		t.Fatal(e)
	}
	if _, e = s.Acknowledge(ctx, a, p, out.LatestChangeID, 1); !errors.Is(e, ErrConflict) {
		t.Fatalf("stale acknowledgement %v", e)
	}
	facts.Identity.Street = "3 Fixture Lane"
	if e = s.publish(ctx, c, "spatialest", nil, raw, facts, ""); e != nil {
		t.Fatal(e)
	}
	out, e = s.Read(ctx, a, p, 0)
	if e != nil || out.UnreviewedChanges != 1 || len(out.Changes) != 2 {
		t.Fatalf("later change hidden by earlier review %+v %v", out, e)
	}
	var retained []byte
	if e = s.DB.QueryRow(ctx, `SELECT evidence FROM user_parcel_record_snapshots WHERE id=$1`, out.Snapshots[0].ID).Scan(&retained); e != nil || string(retained) != string(raw) {
		t.Fatalf("retained evidence %v", e)
	}
	if _, e = s.DB.Exec(ctx, `DELETE FROM user_parcels WHERE user_id=$1 AND parcel_id=$2`, a, p); e != nil {
		t.Fatal(e)
	}
	var count int
	if e = s.DB.QueryRow(ctx, `SELECT count(*) FROM user_parcel_record_snapshots WHERE user_id=$1`, a).Scan(&count); e != nil || count != 0 {
		t.Fatalf("cascade %d %v", count, e)
	}
	if e = s.DB.QueryRow(ctx, `SELECT count(*) FROM user_parcel_record_changes WHERE user_id=$1`, a).Scan(&count); e != nil || count != 0 {
		t.Fatalf("private changes survived tracking deletion %d %v", count, e)
	}
	if e = s.publish(ctx, c, "spatialest", nil, raw, facts, ""); e == nil {
		t.Fatal("deleted owner published")
	}
}
func TestFullQueueAgainstLocalSources(t *testing.T) {
	exe := os.Getenv("TEST_CHROMIUM")
	if exe == "" {
		t.Skip("TEST_CHROMIUM required for full local browser integration")
	}
	s, a, _, p := recordsFixture(t)
	ctx := context.Background()
	spatial := spatialFixture(t)
	page := devFixture(t)
	var deniedYear atomic.Bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/fixture":
			w.Header().Set("Content-Type", "text/html")
			fmt.Fprint(w, `<script>fetch('/api/v1/recordcard/00012345').then(x=>x.json()).then(x=>document.body.textContent=x.id)</script>`)
		case "/api/v1/recordcard/00012345":
			w.Header().Set("Content-Type", "text/html")
			w.Write(spatial)
		case "/":
			w.Header().Set("Content-Type", "text/html")
			fmt.Fprint(w, `<form id="search-form" action="/search/quick"></form>`)
		case "/search/quick":
			w.Header().Set("Content-Type", "text/html")
			fmt.Fprint(w, `<a href="/search/ViewQuickSearchResult?property_key=00012345&property_type=Parcel&year=2025&row=1">Parcel</a>`)
		case "/search/ViewQuickSearchResult":
			http.Redirect(w, r, "/parcel/view/00012345/2025", http.StatusFound)
		case "/parcel/view/00012345/2025":
			w.Header().Set("Content-Type", "text/html")
			fmt.Fprint(w, page)
		case "/parcel/view/00012345/2024":
			if deniedYear.Load() {
				http.Error(w, "access denied", http.StatusForbidden)
				return
			}
			w.Header().Set("Content-Type", "text/html")
			fmt.Fprint(w, strings.Replace(page, "<span>2025</span>", "<span>2024</span>", 1))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	s.Spatialest = SpatialestReader{Executable: exe, PageURL: srv.URL + "/fixture"}
	s.Devnet = DevnetReader{BaseURL: srv.URL}
	op, e := s.Request(ctx, a, p)
	if e != nil {
		t.Fatal(e)
	}
	if e = s.ProcessPending(ctx); e != nil {
		t.Fatal(e)
	}
	out, e := s.Read(ctx, a, p, 0)
	if e != nil || out.Operation.Status != "complete" || len(out.Snapshots) != 4 {
		t.Fatalf("operation %+v snapshots %d error %v", out.Operation, len(out.Snapshots), e)
	}
	history := 0
	for _, x := range out.Snapshots {
		if x.Source == "devnet_history" {
			history++
			var h []DevPayment
			if e = json.Unmarshal(x.Facts, &h); e != nil || len(h) != 2 {
				t.Fatalf("history %v %v", h, e)
			}
		}
	}
	if history != 1 {
		t.Fatalf("history versions %d", history)
	}
	if op.ID != out.Operation.ID {
		t.Fatal("operation mismatch")
	}
	op, e = s.Request(ctx, a, p)
	if e != nil {
		t.Fatal(e)
	}
	if e = s.ProcessPending(ctx); e != nil {
		t.Fatal(e)
	}
	out, e = s.Read(ctx, a, p, 0)
	if e != nil || out.Operation.Status != "complete" || len(out.Snapshots) != 4 {
		t.Fatalf("unchanged refresh created versions %v %+v", e, out.Operation)
	}
	previousSuccess := out.Settings.DevnetLastSuccess
	if previousSuccess == nil {
		t.Fatal("all-year success missing")
	}
	deniedYear.Store(true)
	if _, e = s.Request(ctx, a, p); e != nil {
		t.Fatal(e)
	}
	if e = s.ProcessPending(ctx); e != nil {
		t.Fatal(e)
	}
	out, e = s.Read(ctx, a, p, 0)
	if e != nil || out.Operation.Status != "partial" || len(out.Snapshots) != 4 || !out.Settings.DevnetPaused || out.Settings.SpatialestLastSuccess == nil || out.Settings.DevnetLastSuccess == nil || !out.Settings.DevnetLastSuccess.Equal(*previousSuccess) {
		t.Fatalf("partial lost prior success %+v %v", out.Settings, e)
	}
	foundDenial := false
	for _, attempt := range out.Attempts {
		if attempt.Source == "devnet" && attempt.Year != nil && *attempt.Year == 2024 && attempt.Status == "denied" {
			foundDenial = true
		}
	}
	if !foundDenial {
		t.Fatalf("denied year not explicit %+v", out.Attempts)
	}
}

func TestLeaseExpiryFencesOldPublisher(t *testing.T) {
	s, a, _, p := recordsFixture(t)
	ctx := context.Background()
	raw := spatialFixture(t)
	facts, e := parseSpatial(raw, fixturePID)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = s.Request(ctx, a, p); e != nil {
		t.Fatal(e)
	}
	old, e := s.claim(ctx)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = s.DB.Exec(ctx, `UPDATE user_parcel_record_operations SET lease_until=now()-interval '1 second' WHERE id=$1`, old.id); e != nil {
		t.Fatal(e)
	}
	newest, e := s.claim(ctx)
	if e != nil || newest.id != old.id || newest.token == old.token {
		t.Fatalf("claim recovery %+v %v", newest, e)
	}
	if e = s.publish(ctx, old, "spatialest", nil, raw, facts, ""); e == nil {
		t.Fatal("expired publisher committed")
	}
	s.attempt(ctx, old, "spatialest", nil, "failed", "stale", errors.New("stale"))
	if e = s.publish(ctx, newest, "spatialest", nil, raw, facts, ""); e != nil {
		t.Fatal(e)
	}
	out, e := s.Read(ctx, a, p, 0)
	if e != nil || len(out.Snapshots) != 1 || len(out.Attempts) != 1 || out.Attempts[0].Status != "success" {
		t.Fatalf("stale attempt affected active operation %+v %v", out, e)
	}
}
func TestSourceWideJobExcludesOverlapBeforeWork(t *testing.T) {
	s, _, _, _ := recordsFixture(t)
	ctx := context.Background()
	entered := make(chan struct{})
	release := make(chan struct{})
	done := make(chan error, 1)
	go func() {
		done <- s.runSource(ctx, claim{id: "fixture-1"}, "spatialest", func(context.Context) error { close(entered); <-release; return nil })
	}()
	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		t.Fatal("first worker did not enter source")
	}
	called := false
	e := s.runSource(ctx, claim{id: "fixture-2"}, "spatialest", func(context.Context) error { called = true; return nil })
	if !errors.Is(e, errSourceBusy) || called {
		t.Fatalf("source overlap entered work %v called=%v", e, called)
	}
	// Different sources have independent source IDs, without weakening the Spatialest lock.
	if e = s.runSource(ctx, claim{id: "fixture-3"}, "devnet", func(context.Context) error { return nil }); e != nil {
		t.Fatal(e)
	}
	close(release)
	if e = <-done; e != nil {
		t.Fatal(e)
	}
}

func TestChecksListPagesOnlyOwningFavorites(t *testing.T) {
	s, a, b, p := recordsFixture(t)
	ctx := context.Background()
	var state string
	if e := s.DB.QueryRow(ctx, `SELECT state_id::text FROM user_parcels WHERE user_id=$1 AND parcel_id=$2`, a, p).Scan(&state); e != nil {
		t.Fatal(e)
	}
	daily := 1440
	for _, user := range []string{a, b} {
		if _, e := s.SetSettings(ctx, user, p, Settings{Enabled: true, IntervalMinutes: &daily, Revision: 1}); e != nil {
			t.Fatal(e)
		}
	}
	ids := []string{}
	t.Cleanup(func() {
		for _, id := range ids {
			s.DB.Exec(ctx, `DELETE FROM parcels WHERE id=$1`, id)
		}
	})
	for i := 0; i < 63; i++ {
		var id string
		stamp := fmt.Sprintf("checks-%d-%d", time.Now().UnixNano(), i)
		if e := s.DB.QueryRow(ctx, `INSERT INTO parcels(county_id,county_code,source_name,source_parcel_id,parcel_number) VALUES('union','union','union_county_gis',$1,$2) RETURNING id::text`, stamp, fmt.Sprintf("%08d", i)).Scan(&id); e != nil {
			t.Fatal(e)
		}
		ids = append(ids, id)
		if _, e := s.DB.Exec(ctx, `INSERT INTO user_parcels(user_id,parcel_id,state_id) VALUES($1,$2,$3)`, a, id, state); e != nil {
			t.Fatal(e)
		}
		if i%3 == 0 {
			if _, e := s.SetSettings(ctx, a, id, Settings{Enabled: true, IntervalMinutes: &daily, Revision: 1}); e != nil {
				t.Fatal(e)
			}
		}
	}
	// A queued manual request is not a schedule.
	if _, e := s.Request(ctx, a, ids[1]); e != nil {
		t.Fatal(e)
	}
	if _, e := s.SetSettings(ctx, a, ids[2], Settings{Enabled: true, IntervalMinutes: &daily, Revision: 1}); e != nil {
		t.Fatal(e)
	}
	if _, e := s.SetSettings(ctx, a, ids[2], Settings{Enabled: false, Revision: 2}); e != nil {
		t.Fatal(e)
	}
	if _, e := s.DB.Exec(ctx, `UPDATE user_parcel_record_settings SET devnet_paused=true WHERE user_id=$1 AND parcel_id=$2`, a, p); e != nil {
		t.Fatal(e)
	}
	if _, e := s.DB.Exec(ctx, `UPDATE user_parcels SET excluded=true,exclusion_reason='fixture' WHERE user_id=$1 AND parcel_id=$2`, a, p); e != nil {
		t.Fatal(e)
	}
	first, e := s.ListChecks(ctx, a, "")
	if e != nil || len(first.Items) != 20 || first.Next == "" {
		t.Fatalf("first check page %+v %v", first, e)
	}
	second, e := s.ListChecks(ctx, a, first.Next)
	if e != nil || len(second.Items) != 2 || second.Next != "" {
		t.Fatalf("second check page %+v %v", second, e)
	}
	seen := map[string]bool{}
	for _, card := range append(first.Items, second.Items...) {
		if seen[card.ParcelID] || !card.Enabled || card.Revision < 2 || card.IntervalMinutes == nil || *card.IntervalMinutes != daily {
			t.Fatalf("duplicate, off or invalid schedule %+v", card)
		}
		if card.ParcelID == p && (!card.Excluded || !card.DevnetPaused) {
			t.Fatalf("waiting schedule lost status %+v", card)
		}
		seen[card.ParcelID] = true
	}
	if len(seen) != 22 || !seen[p] {
		t.Fatalf("missing enabled schedules: %d, fixture: %v", len(seen), seen[p])
	}
	other, e := s.ListChecks(ctx, b, "")
	if e != nil || len(other.Items) != 1 || other.Items[0].ParcelID != p {
		t.Fatalf("cross account list %+v %v", other, e)
	}
	if _, e := s.SetSettings(ctx, a, p, Settings{Enabled: false, Revision: 2}); e != nil {
		t.Fatal(e)
	}
	page, e := s.ListChecks(ctx, a, "")
	if e != nil {
		t.Fatal(e)
	}
	for _, card := range page.Items {
		if card.ParcelID == p {
			t.Fatal("disabled schedule still listed")
		}
	}
	if other, e = s.ListChecks(ctx, b, ""); e != nil || len(other.Items) != 1 {
		t.Fatalf("other account schedule affected %+v %v", other, e)
	}
	if saved, e := s.Read(ctx, a, p, 0); e != nil || saved.Settings.Revision != 3 {
		t.Fatalf("disabled settings not preserved %+v %v", saved.Settings, e)
	}
}

func TestTurningOffInvalidatesQueuedScheduledCheck(t *testing.T) {
	s, a, _, p := recordsFixture(t)
	ctx := context.Background()
	daily := 1440
	on, e := s.SetSettings(ctx, a, p, Settings{Enabled: true, IntervalMinutes: &daily, Revision: 1})
	if e != nil {
		t.Fatal(e)
	}
	if _, e = s.DB.Exec(ctx, `UPDATE user_parcel_record_settings SET next_due_at=now()-interval '30 days' WHERE user_id=$1 AND parcel_id=$2`, a, p); e != nil {
		t.Fatal(e)
	}
	if e = s.EnqueueDue(ctx); e != nil {
		t.Fatal(e)
	}
	off, e := s.SetSettings(ctx, a, p, Settings{Enabled: false, Revision: on.Revision})
	if e != nil {
		t.Fatal(e)
	}
	var status string
	if e = s.DB.QueryRow(ctx, `SELECT status FROM user_parcel_record_operations WHERE user_id=$1 AND parcel_id=$2`, a, p).Scan(&status); e != nil || status != "stale" {
		t.Fatalf("queued scheduled check survived off %s %v", status, e)
	}
	if _, e = s.SetSettings(ctx, a, p, Settings{Enabled: true, IntervalMinutes: &daily, Revision: off.Revision}); e != nil {
		t.Fatal(e)
	}
	if e = s.EnqueueDue(ctx); e != nil {
		t.Fatal(e)
	}
	var count int
	if e = s.DB.QueryRow(ctx, `SELECT count(*) FROM user_parcel_record_operations WHERE user_id=$1 AND parcel_id=$2 AND status='queued'`, a, p).Scan(&count); e != nil || count != 0 {
		t.Fatalf("re-enabled schedule caught up missed intervals %d %v", count, e)
	}
}

func TestAccountDeletionCascadesPrivateEvidence(t *testing.T) {
	s, a, _, p := recordsFixture(t)
	ctx := context.Background()
	if _, e := s.Request(ctx, a, p); e != nil {
		t.Fatal(e)
	}
	c, e := s.claim(ctx)
	if e != nil {
		t.Fatal(e)
	}
	raw := spatialFixture(t)
	facts, e := parseSpatial(raw, fixturePID)
	if e != nil {
		t.Fatal(e)
	}
	if e = s.publish(ctx, c, "spatialest", nil, raw, facts, ""); e != nil {
		t.Fatal(e)
	}
	if _, e = s.DB.Exec(ctx, `DELETE FROM app_users WHERE id=$1`, a); e != nil {
		t.Fatal(e)
	}
	for _, table := range []string{"user_parcel_record_snapshots", "user_parcel_record_settings", "user_parcel_record_operations", "user_parcel_record_attempts", "user_parcel_record_changes"} {
		var n int
		if e = s.DB.QueryRow(ctx, `SELECT count(*) FROM `+table+` WHERE user_id=$1`, a).Scan(&n); e != nil || n != 0 {
			t.Fatalf("private table %s survived account deletion count=%d error=%v", table, n, e)
		}
	}
}

func TestSnapshotAndChangePagesAreBounded(t *testing.T) {
	s, a, _, p := recordsFixture(t)
	ctx := context.Background()
	raw := spatialFixture(t)
	facts, e := parseSpatial(raw, fixturePID)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = s.Request(ctx, a, p); e != nil {
		t.Fatal(e)
	}
	c, e := s.claim(ctx)
	if e != nil {
		t.Fatal(e)
	}
	for i := 0; i < 8; i++ {
		facts.Identity.Street = fmt.Sprintf("%d Fixture Lane", i)
		if e = s.publish(ctx, c, "spatialest", nil, raw, facts, ""); e != nil {
			t.Fatal(e)
		}
	}
	first, e := s.Read(ctx, a, p, 0)
	if e != nil || len(first.Snapshots) != 5 || first.NextSnapshot == 0 || len(first.Changes) != 5 || first.NextChange == 0 || first.UnreviewedChanges != 7 {
		t.Fatalf("first page %+v %v", first, e)
	}
	second, e := s.Read(ctx, a, p, first.NextSnapshot, first.NextChange)
	if e != nil || len(second.Snapshots) != 3 || second.NextSnapshot != 0 || len(second.Changes) != 2 || second.NextChange != 0 {
		t.Fatalf("second page snapshots=%d changes=%d e=%v", len(second.Snapshots), len(second.Changes), e)
	}
	if first.Changes[len(first.Changes)-1].ID <= second.Changes[0].ID {
		t.Fatal("change cursor duplicated or reordered")
	}
}

func TestBusySourceKeepsAcceptedOperationQueued(t *testing.T) {
	s, a, _, p := recordsFixture(t)
	ctx := context.Background()
	if _, e := s.Request(ctx, a, p); e != nil {
		t.Fatal(e)
	}
	if _, e := s.DB.Exec(ctx, `UPDATE user_parcel_record_settings SET devnet_paused=true WHERE user_id=$1 AND parcel_id=$2`, a, p); e != nil {
		t.Fatal(e)
	}
	entered := make(chan struct{})
	release := make(chan struct{})
	done := make(chan error, 1)
	go func() {
		done <- s.runSource(ctx, claim{id: "separate-account"}, "spatialest", func(context.Context) error { close(entered); <-release; return nil })
	}()
	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		t.Fatal("source lock never acquired")
	}
	if e := s.ProcessPending(ctx); e != nil {
		t.Fatal(e)
	}
	out, e := s.Read(ctx, a, p, 0)
	if e != nil || out.Operation.Status != "queued" || len(out.Snapshots) != 0 {
		t.Fatalf("overlap falsely completed %+v %v", out.Operation, e)
	}
	close(release)
	if e = <-done; e != nil {
		t.Fatal(e)
	}
}
