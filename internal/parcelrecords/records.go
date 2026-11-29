// Package parcelrecords owns private website observations for a tracked favorite.
package parcelrecords

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"sync/atomic"
	"time"

	"github.com/JustinMonty20/landman/internal/jobs"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Service struct {
	DB         *pgxpool.Pool
	Runner     *jobs.Runner
	Spatialest SpatialestReader
	Devnet     DevnetReader
}
type Settings struct {
	Enabled               bool       `json:"enabled"`
	IntervalMinutes       *int       `json:"interval_minutes"`
	NextDue               *time.Time `json:"next_due"`
	Revision              int64      `json:"revision"`
	SpatialestPaused      bool       `json:"spatialest_paused"`
	DevnetPaused          bool       `json:"devnet_paused"`
	SpatialestLastSuccess *time.Time `json:"spatialest_last_success_at"`
	DevnetLastSuccess     *time.Time `json:"devnet_last_success_at"`
	ReviewedChangeID      int64      `json:"reviewed_change_id"`
}
type Operation struct {
	ID      string    `json:"id"`
	Status  string    `json:"status"`
	Trigger string    `json:"trigger"`
	Created time.Time `json:"created_at"`
}
type Attempt struct {
	Source    string    `json:"source"`
	Year      *int      `json:"year"`
	Status    string    `json:"status"`
	Stage     string    `json:"stage"`
	Error     string    `json:"error"`
	Attempted time.Time `json:"attempted_at"`
}
type Snapshot struct {
	ID         int64           `json:"id"`
	Source     string          `json:"source"`
	Year       *int            `json:"year"`
	Observed   time.Time       `json:"observed_at"`
	SourceDate string          `json:"source_date"`
	Facts      json.RawMessage `json:"facts"`
}
type ReadResult struct {
	Settings          Settings   `json:"settings"`
	Operation         *Operation `json:"operation"`
	Attempts          []Attempt  `json:"attempts"`
	Snapshots         []Snapshot `json:"snapshots"`
	NextSnapshot      int64      `json:"next_snapshot,omitempty"`
	Changes           []Change   `json:"changes"`
	NextChange        int64      `json:"next_change,omitempty"`
	LatestChangeID    int64      `json:"latest_change_id"`
	UnreviewedChanges int        `json:"unreviewed_changes"`
}

var ErrNotFavorite = errors.New("active Union County favorite not found")
var ErrConflict = errors.New("settings revision changed")
var ErrInvalidSettings = errors.New("choose an interval between 1 and 90 days")

func (s Service) favorite(ctx context.Context, user, parcel string) (string, int64, error) {
	var pid string
	var revision int64
	e := s.DB.QueryRow(ctx, `SELECT p.parcel_number,u.revision FROM user_parcels u JOIN parcels p ON p.id=u.parcel_id WHERE u.user_id=$1 AND u.parcel_id=$2 AND u.favorite AND p.county_id='union' AND p.source_name='union_county_gis'`, user, parcel).Scan(&pid, &revision)
	if errors.Is(e, pgx.ErrNoRows) {
		return "", 0, ErrNotFavorite
	}
	if e != nil {
		return "", 0, e
	}
	if !parcelNumberPattern.MatchString(pid) {
		return "", 0, errors.New("favorite lacks safe county parcel number")
	}
	return pid, revision, nil
}

// Request coalesces an active operation. It never starts network collection.
func (s Service) Request(ctx context.Context, user, parcel string) (Operation, error) {
	var op Operation
	tx, e := s.DB.Begin(ctx)
	if e != nil {
		return op, e
	}
	defer tx.Rollback(ctx)
	var pid string
	var rev int64
	e = tx.QueryRow(ctx, `SELECT p.parcel_number,u.revision FROM user_parcels u JOIN parcels p ON p.id=u.parcel_id WHERE u.user_id=$1 AND u.parcel_id=$2 AND u.favorite AND p.county_id='union' AND p.source_name='union_county_gis' FOR UPDATE OF u`, user, parcel).Scan(&pid, &rev)
	if errors.Is(e, pgx.ErrNoRows) {
		return op, ErrNotFavorite
	}
	if e != nil {
		return op, e
	}
	if !parcelNumberPattern.MatchString(pid) {
		return op, errors.New("favorite lacks safe county parcel number")
	}
	_, e = tx.Exec(ctx, `INSERT INTO user_parcel_record_settings(user_id,parcel_id) VALUES($1,$2) ON CONFLICT DO NOTHING`, user, parcel)
	if e != nil {
		return op, e
	}
	e = tx.QueryRow(ctx, `INSERT INTO user_parcel_record_operations(user_id,parcel_id,favorite_revision,trigger) VALUES($1,$2,$3,'manual') ON CONFLICT (user_id,parcel_id) WHERE status IN ('queued','running') DO UPDATE SET id=user_parcel_record_operations.id RETURNING id::text,status,trigger,created_at`, user, parcel, rev).Scan(&op.ID, &op.Status, &op.Trigger, &op.Created)
	if e != nil {
		return op, e
	}
	return op, tx.Commit(ctx)
}
func (s Service) SetSettings(ctx context.Context, user, parcel string, want Settings) (Settings, error) {
	_, _, e := s.favorite(ctx, user, parcel)
	if e != nil {
		return Settings{}, e
	}
	if want.Enabled && (want.IntervalMinutes == nil || *want.IntervalMinutes < 1440 || *want.IntervalMinutes > 129600) {
		return Settings{}, ErrInvalidSettings
	}
	if !want.Enabled {
		want.IntervalMinutes = nil
	}
	tx, e := s.DB.Begin(ctx)
	if e != nil {
		return Settings{}, e
	}
	defer tx.Rollback(ctx)
	// The favorite row serializes removal, settings changes and worker publication.
	var favorite bool
	e = tx.QueryRow(ctx, `SELECT favorite FROM user_parcels WHERE user_id=$1 AND parcel_id=$2 FOR UPDATE`, user, parcel).Scan(&favorite)
	if e != nil {
		return Settings{}, e
	}
	if !favorite {
		return Settings{}, ErrNotFavorite
	}
	_, e = tx.Exec(ctx, `INSERT INTO user_parcel_record_settings(user_id,parcel_id) VALUES($1,$2) ON CONFLICT DO NOTHING`, user, parcel)
	if e != nil {
		return Settings{}, e
	}
	var next *time.Time
	if want.Enabled {
		t := time.Now().UTC().Add(time.Duration(*want.IntervalMinutes) * time.Minute)
		next = &t
	}
	var out Settings
	e = tx.QueryRow(ctx, `UPDATE user_parcel_record_settings SET enabled=$3,interval_minutes=$4,next_due_at=$5,revision=revision+1,spatialest_paused=CASE WHEN $6 THEN false ELSE spatialest_paused END,devnet_paused=CASE WHEN $7 THEN false ELSE devnet_paused END WHERE user_id=$1 AND parcel_id=$2 AND revision=$8 RETURNING enabled,interval_minutes,next_due_at,revision,spatialest_paused,devnet_paused`, user, parcel, want.Enabled, want.IntervalMinutes, next, want.SpatialestPaused, want.DevnetPaused, want.Revision).Scan(&out.Enabled, &out.IntervalMinutes, &out.NextDue, &out.Revision, &out.SpatialestPaused, &out.DevnetPaused)
	if errors.Is(e, pgx.ErrNoRows) {
		return Settings{}, ErrConflict
	}
	if e != nil {
		return Settings{}, e
	}
	if !want.Enabled {
		_, e = tx.Exec(ctx, `UPDATE user_parcel_record_operations SET status='stale',finished_at=now() WHERE user_id=$1 AND parcel_id=$2 AND trigger='schedule' AND status='queued'`, user, parcel)
		if e != nil {
			return Settings{}, e
		}
	}
	return out, tx.Commit(ctx)
}

// Read is database-only and bounds snapshots to one page. A cursor is a snapshot ID.
func (s Service) Read(ctx context.Context, user, parcel string, before int64, changeBefore ...int64) (ReadResult, error) {
	var out ReadResult
	out.Attempts = []Attempt{}
	out.Snapshots = []Snapshot{}
	if _, _, e := s.favorite(ctx, user, parcel); e != nil {
		return out, e
	}
	e := s.DB.QueryRow(ctx, `SELECT enabled,interval_minutes,next_due_at,revision,spatialest_paused,devnet_paused,spatialest_last_success_at,devnet_last_success_at FROM user_parcel_record_settings WHERE user_id=$1 AND parcel_id=$2`, user, parcel).Scan(&out.Settings.Enabled, &out.Settings.IntervalMinutes, &out.Settings.NextDue, &out.Settings.Revision, &out.Settings.SpatialestPaused, &out.Settings.DevnetPaused, &out.Settings.SpatialestLastSuccess, &out.Settings.DevnetLastSuccess)
	if errors.Is(e, pgx.ErrNoRows) {
		out.Settings.Revision = 1
	} else if e != nil {
		return out, e
	}
	var op Operation
	e = s.DB.QueryRow(ctx, `SELECT id::text,status,trigger,created_at FROM user_parcel_record_operations WHERE user_id=$1 AND parcel_id=$2 ORDER BY created_at DESC LIMIT 1`, user, parcel).Scan(&op.ID, &op.Status, &op.Trigger, &op.Created)
	if e == nil {
		out.Operation = &op
	} else if !errors.Is(e, pgx.ErrNoRows) {
		return out, e
	}
	ar, e := s.DB.Query(ctx, `SELECT a.source,a.source_year,a.status,a.stage,a.safe_error,a.attempted_at FROM user_parcel_record_attempts a JOIN user_parcel_record_operations o ON o.id=a.operation_id WHERE o.user_id=$1 AND o.parcel_id=$2 AND o.id=(SELECT id FROM user_parcel_record_operations WHERE user_id=$1 AND parcel_id=$2 ORDER BY created_at DESC LIMIT 1) ORDER BY a.id DESC LIMIT 32`, user, parcel)
	if e != nil {
		return out, e
	}
	for ar.Next() {
		var a Attempt
		if e = ar.Scan(&a.Source, &a.Year, &a.Status, &a.Stage, &a.Error, &a.Attempted); e != nil {
			break
		}
		out.Attempts = append(out.Attempts, a)
	}
	if e == nil {
		e = ar.Err()
	}
	ar.Close()
	if e != nil {
		return out, e
	}
	rows, e := s.DB.Query(ctx, `SELECT id,source,source_year,observed_at,source_date,facts FROM user_parcel_record_snapshots WHERE user_id=$1 AND parcel_id=$2 AND ($3::bigint=0 OR id<$3) ORDER BY id DESC LIMIT 6`, user, parcel, before)
	if e != nil {
		return out, e
	}
	for rows.Next() {
		var x Snapshot
		if e = rows.Scan(&x.ID, &x.Source, &x.Year, &x.Observed, &x.SourceDate, &x.Facts); e != nil {
			break
		}
		if len(out.Snapshots) < 5 {
			out.Snapshots = append(out.Snapshots, x)
		} else {
			out.NextSnapshot = out.Snapshots[len(out.Snapshots)-1].ID
		}
	}
	if e == nil {
		e = rows.Err()
	}
	rows.Close()
	if e != nil {
		return out, e
	}
	cursor := int64(0)
	if len(changeBefore) > 0 {
		cursor = changeBefore[0]
	}
	e = s.changesPage(ctx, user, parcel, cursor, &out)
	return out, e
}
func (s Service) EnqueueDue(ctx context.Context) error {
	tx, e := s.DB.Begin(ctx)
	if e != nil {
		return e
	}
	defer tx.Rollback(ctx)
	rows, e := tx.Query(ctx, `SELECT s.user_id::text,s.parcel_id::text,u.revision,s.interval_minutes FROM user_parcel_record_settings s JOIN user_parcels u ON u.user_id=s.user_id AND u.parcel_id=s.parcel_id WHERE s.enabled AND s.next_due_at<=now() AND u.favorite AND NOT u.excluded AND NOT (s.spatialest_paused AND s.devnet_paused) ORDER BY s.next_due_at LIMIT 5 FOR UPDATE OF s SKIP LOCKED`)
	if e != nil {
		return e
	}
	type due struct {
		user, parcel string
		revision     int64
		interval     int
	}
	var dueItems []due
	for rows.Next() {
		var d due
		if e = rows.Scan(&d.user, &d.parcel, &d.revision, &d.interval); e != nil {
			break
		}
		dueItems = append(dueItems, d)
	}
	if e == nil {
		e = rows.Err()
	}
	rows.Close()
	if e != nil {
		return e
	}
	for _, d := range dueItems {
		_, e = tx.Exec(ctx, `INSERT INTO user_parcel_record_operations(user_id,parcel_id,favorite_revision,trigger) VALUES($1,$2,$3,'schedule') ON CONFLICT (user_id,parcel_id) WHERE status IN ('queued','running') DO NOTHING`, d.user, d.parcel, d.revision)
		if e != nil {
			return e
		}
		_, e = tx.Exec(ctx, `UPDATE user_parcel_record_settings SET next_due_at=now()+make_interval(mins=>$3) WHERE user_id=$1 AND parcel_id=$2`, d.user, d.parcel, d.interval)
		if e != nil {
			return e
		}
	}
	return tx.Commit(ctx)
}

type claim struct {
	id, user, parcel, pid, token string
	rev, leaseVersion            int64
}

func (s Service) claim(ctx context.Context) (claim, error) {
	var c claim
	e := s.DB.QueryRow(ctx, `WITH candidate AS (SELECT id FROM user_parcel_record_operations WHERE status='queued' OR (status='running' AND lease_until<now()) ORDER BY created_at LIMIT 1 FOR UPDATE SKIP LOCKED) UPDATE user_parcel_record_operations o SET status='running',lease_token=gen_random_uuid(),lease_version=lease_version+1,lease_until=now()+interval '5 minutes' FROM candidate WHERE o.id=candidate.id RETURNING o.id::text,o.user_id::text,o.parcel_id::text,o.favorite_revision,o.lease_token::text,o.lease_version`).Scan(&c.id, &c.user, &c.parcel, &c.rev, &c.token, &c.leaseVersion)
	if e != nil {
		return c, e
	}
	c.pid, _, e = s.favorite(ctx, c.user, c.parcel)
	if errors.Is(e, ErrNotFavorite) {
		_, _ = s.DB.Exec(ctx, `UPDATE user_parcel_record_operations SET status='stale',finished_at=now() WHERE id=$1 AND lease_token=$2`, c.id, c.token)
		return c, pgx.ErrNoRows
	}
	if e == nil {
		var revision int64
		e = s.DB.QueryRow(ctx, `SELECT revision FROM user_parcels WHERE user_id=$1 AND parcel_id=$2`, c.user, c.parcel).Scan(&revision)
		if e == nil && revision != c.rev {
			_, _ = s.DB.Exec(ctx, `UPDATE user_parcel_record_operations SET status='stale',finished_at=now() WHERE id=$1 AND lease_token=$2`, c.id, c.token)
			return c, pgx.ErrNoRows
		}
	}
	return c, e
}
func (s Service) publish(ctx context.Context, c claim, source string, year *int, raw []byte, facts any, sourceDate string) error {
	if len(raw) == 0 || len(raw) > 2<<20 {
		return errors.New("evidence exceeds private database limit")
	}
	encoded, e := json.Marshal(facts)
	if e != nil {
		return e
	}
	fingerprint := sha256.Sum256(encoded)
	evidence := sha256.Sum256(raw)
	tx, e := s.DB.Begin(ctx)
	if e != nil {
		return e
	}
	defer tx.Rollback(ctx)
	var active bool
	var rev int64
	e = tx.QueryRow(ctx, `SELECT favorite,revision FROM user_parcels WHERE user_id=$1 AND parcel_id=$2 FOR UPDATE`, c.user, c.parcel).Scan(&active, &rev)
	if e != nil {
		return e
	}
	var valid bool
	e = tx.QueryRow(ctx, `SELECT status='running' AND lease_token=$2 AND lease_until>now() FROM user_parcel_record_operations WHERE id=$1 FOR UPDATE`, c.id, c.token).Scan(&valid)
	if e != nil {
		return e
	}
	if !active || rev != c.rev || !valid {
		return errors.New("favorite or operation changed during collection")
	}
	var previous, previousFacts []byte
	e = tx.QueryRow(ctx, `SELECT fingerprint,facts FROM user_parcel_record_snapshots WHERE user_id=$1 AND parcel_id=$2 AND source=$3 AND source_year IS NOT DISTINCT FROM $4 ORDER BY id DESC LIMIT 1`, c.user, c.parcel, source, year).Scan(&previous, &previousFacts)
	if e != nil && !errors.Is(e, pgx.ErrNoRows) {
		return e
	}
	if !bytes.Equal(previous, fingerprint[:]) {
		var id int64
		e = tx.QueryRow(ctx, `INSERT INTO user_parcel_record_snapshots(user_id,parcel_id,source,source_year,source_date,parser_version,fingerprint,facts,evidence,evidence_sha256) VALUES($1,$2,$3,$4,$5,1,$6,$7,$8,$9) RETURNING id`, c.user, c.parcel, source, year, sourceDate, fingerprint[:], encoded, raw, evidence[:]).Scan(&id)
		if e != nil {
			return e
		}
		if len(previousFacts) > 0 {
			if e = writeChanges(ctx, tx, c, source, year, id, previousFacts, encoded); e != nil {
				return e
			}
		}
	}
	if source == "spatialest" {
		_, e = tx.Exec(ctx, `UPDATE user_parcel_record_settings SET spatialest_last_success_at=now() WHERE user_id=$1 AND parcel_id=$2`, c.user, c.parcel)
		if e != nil {
			return e
		}
	}
	if source != "devnet_history" {
		_, e = tx.Exec(ctx, `INSERT INTO user_parcel_record_attempts(operation_id,user_id,parcel_id,source,source_year,claim_version,status,stage) VALUES($1,$2,$3,$4,$5,$6,'success','published') ON CONFLICT (operation_id,source,source_year) DO UPDATE SET claim_version=$6,status='success',stage='published',safe_error=''`, c.id, c.user, c.parcel, source, year, c.leaseVersion)
		if e != nil {
			return e
		}
	}
	return tx.Commit(ctx)
}
func (s Service) attempt(ctx context.Context, c claim, source string, year *int, status, stage string, e error) error {
	tx, err := s.DB.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin record attempt: %w", err)
	}
	defer tx.Rollback(ctx)
	safe := ""
	if e != nil {
		safe = status + " at " + stage
	}
	_, err = tx.Exec(ctx, `INSERT INTO user_parcel_record_attempts(operation_id,user_id,parcel_id,source,source_year,claim_version,status,stage,safe_error) SELECT $1,$2,$3,$4,$5,$10,$6,$7,$8 WHERE EXISTS (SELECT 1 FROM user_parcel_record_operations WHERE id=$1 AND lease_token=$9 AND status='running' AND lease_until>now() FOR UPDATE) ON CONFLICT (operation_id,source,source_year) DO UPDATE SET claim_version=$10,status=$6,stage=$7,safe_error=$8,attempted_at=now()`, c.id, c.user, c.parcel, source, year, status, stage, safe, c.token, c.leaseVersion)
	if err != nil {
		return fmt.Errorf("record source attempt: %w", err)
	}
	if status == "success" && source == "devnet" && year == nil {
		return errors.New("all-year success requires verified year set")
	}
	if errors.Is(e, ErrDenied) {
		col := "spatialest_paused"
		if source == "devnet" {
			col = "devnet_paused"
		}
		tag, updateErr := tx.Exec(ctx, `UPDATE user_parcel_record_settings SET `+col+`=true WHERE user_id=$1 AND parcel_id=$2 AND EXISTS (SELECT 1 FROM user_parcel_record_operations WHERE id=$3 AND lease_token=$4 AND status='running' AND lease_until>now())`, c.user, c.parcel, c.id, c.token)
		if updateErr != nil {
			return fmt.Errorf("pause denied source: %w", updateErr)
		}
		if tag.RowsAffected() != 1 {
			return errors.New("denied source pause not persisted under current lease")
		}
	}
	return tx.Commit(ctx)
}

// rememberDevnetYears records the bounded discovery set before linked-year work.
// A reclaimed operation cannot silently forget a verified year if the source menu changes.
func (s Service) rememberDevnetYears(ctx context.Context, c claim, years []int) error {
	tx, e := s.DB.Begin(ctx)
	if e != nil {
		return e
	}
	defer tx.Rollback(ctx)
	var active bool
	e = tx.QueryRow(ctx, `SELECT status='running' AND lease_token=$2 AND lease_until>now() FROM user_parcel_record_operations WHERE id=$1 FOR UPDATE`, c.id, c.token).Scan(&active)
	if e != nil {
		return e
	}
	if !active {
		return errors.New("DevNet discovery lease lost")
	}
	for _, year := range years {
		_, e = tx.Exec(ctx, `INSERT INTO user_parcel_record_attempts(operation_id,user_id,parcel_id,source,source_year,claim_version,status,stage) VALUES($1,$2,$3,'devnet',$4,$5,'incomplete','discovered') ON CONFLICT (operation_id,source,source_year) DO NOTHING`, c.id, c.user, c.parcel, year, c.leaseVersion)
		if e != nil {
			return fmt.Errorf("record verified DevNet year: %w", e)
		}
	}
	return tx.Commit(ctx)
}
func (s Service) completed(ctx context.Context, c claim, source string, year *int) (bool, error) {
	var found bool
	e := s.DB.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM user_parcel_record_attempts WHERE operation_id=$1 AND source=$2 AND source_year IS NOT DISTINCT FROM $3 AND (status IN ('success','failed','denied') OR (status='incomplete' AND stage<>'discovered')))`, c.id, source, year).Scan(&found)
	return found, e
}

// rememberOperationHistory fixes the shared history for this operation across lease claims.
// A previous successful year can also provide the proof for work saved before this field existed.
func (s Service) rememberOperationHistory(ctx context.Context, c claim, history []DevPayment) error {
	encoded, e := json.Marshal(history)
	if e != nil {
		return e
	}
	fingerprint := sha256.Sum256(encoded)
	tx, e := s.DB.Begin(ctx)
	if e != nil {
		return e
	}
	defer tx.Rollback(ctx)
	var saved []byte
	var active bool
	e = tx.QueryRow(ctx, `SELECT devnet_history_fingerprint,status='running' AND lease_token=$2 AND lease_until>now() FROM user_parcel_record_operations WHERE id=$1 FOR UPDATE`, c.id, c.token).Scan(&saved, &active)
	if e != nil {
		return e
	}
	if !active {
		return errors.New("DevNet history lease lost")
	}
	if len(saved) != 0 && !bytes.Equal(saved, fingerprint[:]) {
		return errors.New("DevNet payment histories disagree across claims")
	}
	if len(saved) == 0 {
		rows, e := tx.Query(ctx, `SELECT a.source_year, (SELECT evidence FROM user_parcel_record_snapshots x WHERE x.user_id=$2 AND x.parcel_id=$3 AND x.source='devnet' AND x.source_year=a.source_year ORDER BY x.id DESC LIMIT 1) FROM user_parcel_record_attempts a WHERE a.operation_id=$1 AND a.source='devnet' AND a.source_year IS NOT NULL AND a.status='success'`, c.id, c.user, c.parcel)
		if e != nil {
			return e
		}
		for rows.Next() {
			var year int
			var raw []byte
			if e = rows.Scan(&year, &raw); e != nil {
				break
			}
			var previous DevYearFacts
			previous, _, e = parseYearPage(raw, c.pid, year)
			if e != nil {
				break
			}
			if !samePaymentHistory(previous.PaymentHistory, history) {
				e = errors.New("DevNet payment histories disagree across claims")
				break
			}
		}
		if e == nil {
			e = rows.Err()
		}
		rows.Close()
		if e != nil {
			return e
		}
		_, e = tx.Exec(ctx, `UPDATE user_parcel_record_operations SET devnet_history_fingerprint=$2 WHERE id=$1`, c.id, fingerprint[:])
		if e != nil {
			return e
		}
	}
	return tx.Commit(ctx)
}
func samePaymentHistory(a, b []DevPayment) bool {
	left, e := json.Marshal(a)
	if e != nil {
		return false
	}
	right, e := json.Marshal(b)
	return e == nil && bytes.Equal(left, right)
}
func (s Service) completeDevnet(ctx context.Context, c claim, years []int) error {
	tx, e := s.DB.Begin(ctx)
	if e != nil {
		return e
	}
	defer tx.Rollback(ctx)
	var active bool
	e = tx.QueryRow(ctx, `SELECT status='running' AND lease_token=$2 AND lease_until>now() FROM user_parcel_record_operations WHERE id=$1 FOR UPDATE`, c.id, c.token).Scan(&active)
	if e != nil {
		return e
	}
	if !active {
		return errors.New("DevNet operation lease lost")
	}
	var successful, failures int
	e = tx.QueryRow(ctx, `SELECT count(*) FILTER (WHERE status='success' AND source_year=ANY($2::int[]) AND EXISTS (SELECT 1 FROM user_parcel_record_snapshots x WHERE x.user_id=$3 AND x.parcel_id=$4 AND x.source='devnet' AND x.source_year=a.source_year)),count(*) FILTER (WHERE status<>'success' OR source_year<>ALL($2::int[]) OR NOT EXISTS (SELECT 1 FROM user_parcel_record_snapshots x WHERE x.user_id=$3 AND x.parcel_id=$4 AND x.source='devnet' AND x.source_year=a.source_year)) FROM user_parcel_record_attempts a WHERE operation_id=$1 AND source='devnet' AND source_year IS NOT NULL`, c.id, years, c.user, c.parcel).Scan(&successful, &failures)
	if e != nil {
		return e
	}
	if successful != len(years) || failures != 0 {
		return errors.New("verified DevNet years have failed or missing publications")
	}
	_, e = tx.Exec(ctx, `INSERT INTO user_parcel_record_attempts(operation_id,user_id,parcel_id,source,claim_version,status,stage) VALUES($1,$2,$3,'devnet',$4,'success','all-years') ON CONFLICT (operation_id,source,source_year) DO UPDATE SET claim_version=$4,status='success',stage='all-years',safe_error=''`, c.id, c.user, c.parcel, c.leaseVersion)
	if e != nil {
		return e
	}
	tag, e := tx.Exec(ctx, `UPDATE user_parcel_record_settings SET devnet_last_success_at=now() WHERE user_id=$1 AND parcel_id=$2`, c.user, c.parcel)
	if e != nil {
		return e
	}
	if tag.RowsAffected() != 1 {
		return errors.New("DevNet settings missing")
	}
	return tx.Commit(ctx)
}
func (s Service) runSource(ctx context.Context, c claim, source string, work func(context.Context) error) error {
	if s.Runner == nil {
		return errors.New("source job runner not configured")
	}
	jobID := "union.private.records." + source
	outcome, _, e := s.Runner.Run(ctx, jobs.Definition{ID: jobID, Run: func(ctx context.Context) (jobs.Result, error) {
		id, _ := jobs.AttemptID(ctx)
		log.Printf("private records: job=%s attempt=%s operation=%s source=%s stage=start", jobID, id, c.id, source)
		runErr := work(ctx)
		if runErr != nil {
			log.Printf("private records: job=%s attempt=%s operation=%s source=%s stage=failed status=%s", jobID, id, c.id, source, statusFor(runErr))
			return jobs.Result{}, fmt.Errorf("private source %s incomplete: %w", source, runErr)
		}
		log.Printf("private records: job=%s attempt=%s operation=%s source=%s stage=complete", jobID, id, c.id, source)
		return jobs.Result{Processed: 1}, nil
	}})
	if outcome == jobs.OutcomeSkippedOverlap {
		return errSourceBusy
	}
	return e
}

var errSourceBusy = errors.New("source busy")

func (s Service) process(ctx context.Context, c claim) error {
	var spatialPaused, devPaused bool
	if e := s.DB.QueryRow(ctx, `SELECT spatialest_paused,devnet_paused FROM user_parcel_record_settings WHERE user_id=$1 AND parcel_id=$2`, c.user, c.parcel).Scan(&spatialPaused, &devPaused); e != nil {
		return fmt.Errorf("read source pause state: %w", e)
	}
	spatialDone, e := s.completed(ctx, c, "spatialest", nil)
	if e != nil {
		return fmt.Errorf("read spatialest attempt: %w", e)
	}
	devDone, e := s.completed(ctx, c, "devnet", nil)
	if e != nil {
		return fmt.Errorf("read DevNet attempt: %w", e)
	}
	failed, busy := false, false
	var persistenceErr error
	recordFailure := func(source string, year *int, status, stage string, cause error) error {
		recordErr := s.attempt(context.WithoutCancel(ctx), c, source, year, status, stage, cause)
		if recordErr != nil {
			persistenceErr = recordErr
		}
		return errors.Join(cause, recordErr)
	}
	if !spatialPaused && !spatialDone {
		e := s.runSource(ctx, c, "spatialest", func(ctx context.Context) error {
			sourceCtx, cancel := context.WithTimeout(ctx, 45*time.Second)
			defer cancel()
			raw, facts, e := s.Spatialest.Read(sourceCtx, c.pid)
			if e == nil {
				e = s.publish(sourceCtx, c, "spatialest", nil, raw, facts, "")
			}
			if e != nil {
				return recordFailure("spatialest", nil, statusFor(e), "collection", e)
			}
			return nil
		})
		if persistenceErr != nil {
			return fmt.Errorf("record Spatialest attempt and pause: %w", persistenceErr)
		}
		if errors.Is(e, errSourceBusy) {
			busy = true
		} else if e != nil {
			failed = true
		}
	}
	if !devPaused && !devDone {
		e := s.runSource(ctx, c, "devnet", func(ctx context.Context) error {
			sourceCtx, cancel := context.WithTimeout(ctx, 90*time.Second)
			defer cancel()
			if done, checkErr := s.completed(sourceCtx, c, "devnet", nil); checkErr != nil {
				return checkErr
			} else if done {
				return nil
			}
			reader := s.Devnet
			reader.budget = &atomic.Int32{}
			first, firstYear, years, e := reader.Discover(sourceCtx, c.pid)
			if e != nil {
				return recordFailure("devnet", nil, statusFor(e), "discovery", e)
			}
			if e = s.rememberDevnetYears(sourceCtx, c, years); e != nil {
				return recordFailure("devnet", nil, statusFor(e), "discovery", e)
			}
			initial, _, e := parseYearPage(first, c.pid, firstYear)
			if e != nil {
				return recordFailure("devnet", nil, statusFor(e), "history", e)
			}
			if e = s.rememberOperationHistory(sourceCtx, c, initial.PaymentHistory); e != nil {
				return recordFailure("devnet", nil, "incomplete", "history", e)
			}
			if e = s.publish(sourceCtx, c, "devnet_history", nil, first, initial.PaymentHistory, ""); e != nil {
				return recordFailure("devnet", nil, statusFor(e), "history", e)
			}
			// Discovery already validated this year's evidence. Retain it before another request.
			history := initial.PaymentHistory
			initial.PaymentHistory = nil
			if done, checkErr := s.completed(sourceCtx, c, "devnet", &firstYear); checkErr != nil {
				return checkErr
			} else if !done {
				if e = s.publish(sourceCtx, c, "devnet", &firstYear, first, initial, fmt.Sprint(firstYear)); e != nil {
					return recordFailure("devnet", &firstYear, statusFor(e), "year", e)
				}
			}
			reader.expectedYears = years
			anyFailed := false
			for index, year := range years {
				log.Printf("private records: operation=%s source=devnet stage=year year=%d progress=%d/%d", c.id, year, index+1, len(years))
				if sourceCtx.Err() != nil {
					anyFailed = true
					break
				}
				if done, checkErr := s.completed(sourceCtx, c, "devnet", &year); checkErr != nil {
					return checkErr
				} else if done {
					continue
				}
				var body []byte
				var facts DevYearFacts
				if year == firstYear {
					body = first
					facts, _, e = parseYearPage(body, c.pid, year)
				} else {
					select {
					case <-time.After(time.Second):
					case <-sourceCtx.Done():
						return sourceCtx.Err()
					}
					body, facts, e = reader.ReadYear(sourceCtx, c.pid, year)
				}
				if e == nil && !samePaymentHistory(history, facts.PaymentHistory) {
					e = errors.New("DevNet payment histories disagree across years")
				}
				if e == nil {
					facts.PaymentHistory = nil // The same source history is stored once, not once per year.
					e = s.publish(sourceCtx, c, "devnet", &year, body, facts, fmt.Sprint(year))
				}
				if e != nil {
					anyFailed = true
					if recordErr := s.attempt(context.WithoutCancel(ctx), c, "devnet", &year, statusFor(e), "year", e); recordErr != nil {
						persistenceErr = recordErr
						return errors.Join(e, recordErr)
					}
					if errors.Is(e, ErrDenied) {
						break
					}
				}
			}
			if anyFailed {
				e = errors.New("one or more source-linked years incomplete")
				return recordFailure("devnet", nil, "incomplete", "years", e)
			}
			if e = s.completeDevnet(context.WithoutCancel(ctx), c, years); e != nil {
				return recordFailure("devnet", nil, "incomplete", "years", e)
			}
			return nil
		})
		if persistenceErr != nil {
			return fmt.Errorf("record DevNet attempt and pause: %w", persistenceErr)
		}
		if errors.Is(e, errSourceBusy) {
			busy = true
		} else if e != nil {
			failed = true
		}
	}
	if busy {
		_, e := s.DB.Exec(context.WithoutCancel(ctx), `UPDATE user_parcel_record_operations SET status='queued',lease_token=NULL,lease_until=NULL WHERE id=$1 AND lease_token=$2 AND status='running'`, c.id, c.token)
		return e
	}
	var existingFailure bool
	if e := s.DB.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM user_parcel_record_attempts WHERE operation_id=$1 AND status<>'success')`, c.id).Scan(&existingFailure); e != nil {
		return e
	}
	if existingFailure || spatialPaused || devPaused {
		failed = true
	}
	status := "complete"
	if failed {
		status = "partial"
	}
	_, e = s.DB.Exec(context.WithoutCancel(ctx), `UPDATE user_parcel_record_operations SET status=$3,finished_at=now(),lease_token=NULL,lease_until=NULL WHERE id=$1 AND lease_token=$2 AND status='running'`, c.id, c.token, status)
	return e
}
func statusFor(e error) string {
	if errors.Is(e, ErrDenied) {
		return "denied"
	}
	if errors.Is(e, context.DeadlineExceeded) || errors.Is(e, context.Canceled) {
		return "incomplete"
	}
	return "failed"
}

// ProcessPending runs at most one claim. Accepted work remains in PostgreSQL after the HTTP response.
func (s Service) ProcessPending(ctx context.Context) error {
	c, e := s.claim(ctx)
	if errors.Is(e, pgx.ErrNoRows) {
		return nil
	}
	if e != nil {
		return e
	}
	log.Printf("private records: operation=%s stage=claimed", c.id)
	e = s.process(ctx, c)
	if e != nil {
		log.Printf("private records: operation=%s stage=process error=%v", c.id, e)
	}
	return e
}

// Run periodically scans enabled preferences, then processes one bounded operation at a time.
func (s Service) Run(ctx context.Context) {
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	for {
		if e := s.EnqueueDue(ctx); e != nil && ctx.Err() == nil {
			log.Printf("private records: stage=due-scan error=%v", e)
		}
		if e := s.ProcessPending(ctx); e != nil && ctx.Err() == nil {
			log.Printf("private records: stage=process error=%v", e)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// CheckCard is a database-only summary of an enabled property-record schedule.
type CheckCard struct {
	ParcelID          string     `json:"parcel_id"`
	ParcelNumber      string     `json:"parcel_number"`
	Address           string     `json:"address"`
	Enabled           bool       `json:"enabled"`
	Revision          int64      `json:"revision"`
	IntervalMinutes   *int       `json:"interval_minutes"`
	Excluded          bool       `json:"excluded"`
	NextDue           *time.Time `json:"next_due"`
	SpatialestPaused  bool       `json:"spatialest_paused"`
	DevnetPaused      bool       `json:"devnet_paused"`
	LatestStatus      string     `json:"latest_status"`
	LatestAt          *time.Time `json:"latest_at"`
	UnreviewedChanges int        `json:"unreviewed_changes"`
}
type CheckPage struct {
	Items []CheckCard `json:"items"`
	Next  string      `json:"next"`
}

// ListChecks pages enabled schedules for active, account-owned Union favorites.
func (s Service) ListChecks(ctx context.Context, user, cursor string) (CheckPage, error) {
	out := CheckPage{Items: []CheckCard{}}
	rows, e := s.DB.Query(ctx, `SELECT p.id::text,COALESCE(p.parcel_number,''),COALESCE(p.situs_line_1,''),s.enabled,s.revision,s.interval_minutes,u.excluded,s.next_due_at,s.spatialest_paused,COALESCE(s.devnet_paused,false),COALESCE(o.status,''),o.created_at,(SELECT count(*)::int FROM user_parcel_record_changes c WHERE c.user_id=u.user_id AND c.parcel_id=u.parcel_id AND c.id>COALESCE(s.reviewed_change_id,0))
 FROM user_parcels u JOIN parcels p ON p.id=u.parcel_id
 JOIN user_parcel_record_settings s ON s.user_id=u.user_id AND s.parcel_id=u.parcel_id AND s.enabled
 LEFT JOIN LATERAL (SELECT status,created_at FROM user_parcel_record_operations WHERE user_id=u.user_id AND parcel_id=u.parcel_id ORDER BY created_at DESC,id DESC LIMIT 1) o ON true
 WHERE u.user_id=$1 AND u.favorite AND p.county_id='union' AND p.source_name='union_county_gis' AND ($2::uuid IS NULL OR p.id>$2::uuid) ORDER BY p.id LIMIT 21`, user, func() any {
		if cursor == "" {
			return nil
		}
		return cursor
	}())
	if e != nil {
		return out, e
	}
	defer rows.Close()
	for rows.Next() {
		var card CheckCard
		if e = rows.Scan(&card.ParcelID, &card.ParcelNumber, &card.Address, &card.Enabled, &card.Revision, &card.IntervalMinutes, &card.Excluded, &card.NextDue, &card.SpatialestPaused, &card.DevnetPaused, &card.LatestStatus, &card.LatestAt, &card.UnreviewedChanges); e != nil {
			return out, e
		}
		if len(out.Items) == 20 {
			out.Next = out.Items[len(out.Items)-1].ParcelID
			break
		}
		out.Items = append(out.Items, card)
	}
	return out, rows.Err()
}
