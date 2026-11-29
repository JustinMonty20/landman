package parcelcrm

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/JustinMonty20/landman/internal/bravesearch"
	"github.com/JustinMonty20/landman/internal/enformion"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Contacts owns private contact search claims, saved results, and the HTTP action.
type Contacts struct {
	DB     *pgxpool.Pool
	Client *enformion.Client
	Brave  *bravesearch.Client
}
type Mailing struct {
	Line1      string `json:"line1"`
	Line2      string `json:"line2"`
	City       string `json:"city"`
	State      string `json:"state"`
	PostalCode string `json:"postal_code"`
}
type ContactSource struct {
	Owner1      string  `json:"owner_1"`
	Owner2      string  `json:"owner_2"`
	Mailing     Mailing `json:"mailing"`
	Provider    string  `json:"provider"`
	Fingerprint string  `json:"fingerprint"`
	EntityOwner bool    `json:"entity_owner"`
}
type ContactSnapshot struct {
	ContactSource
	Kind             string  `json:"kind"`
	OwnerSlot        int     `json:"owner_slot"`
	RecordedOwner    string  `json:"recorded_owner"`
	FirstName        string  `json:"first_name"`
	MiddleName       string  `json:"middle_name"`
	LastName         string  `json:"last_name"`
	SubmittedAddress Mailing `json:"submitted_address"`
	Page             int     `json:"page"`
}
type ContactLookup struct {
	ID         string                      `json:"id"`
	RequestID  string                      `json:"request_id"`
	Status     string                      `json:"status"`
	Snapshot   ContactSnapshot             `json:"snapshot"`
	ErrorCode  string                      `json:"error_code,omitempty"`
	CreatedAt  time.Time                   `json:"created_at"`
	FinishedAt *time.Time                  `json:"finished_at"`
	Candidates []enformion.PersonCandidate `json:"candidates"`
}
type contactRequest struct {
	RequestID         string `json:"request_id"`
	SourceFingerprint string `json:"source_fingerprint"`
	Kind              string `json:"kind"`
	OwnerSlot         int    `json:"owner_slot"`
	FirstName         string `json:"first_name"`
	MiddleName        string `json:"middle_name"`
	LastName          string `json:"last_name"`
	AddressLine1      string `json:"address_line1"`
	AddressLine2      string `json:"address_line2"`
	City              string `json:"city"`
	State             string `json:"state"`
	PostalCode        string `json:"postal_code"`
	Page              int    `json:"page"`
	ConfirmUncertain  bool   `json:"confirm_uncertain"`
}

var errContactSource = errors.New("owner or mailing source changed")
var errContactDisabled = errors.New("contact lookup disabled")
var errEntityOwner = errors.New("paid person search unavailable for entity owner")
var errContactPending = errors.New("lookup pending or uncertain; confirm a new request after one minute")

const businessScope = "Business contact coverage and product scope are under review; no business lookup is available"

var errContactBusiness = errors.New("business contact lookup unavailable")

func (c *Contacts) source(ctx context.Context, q interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}, user AccountID, parcel string, lock bool) (ContactSource, bool, bool, error) {
	var s ContactSource
	var favorite, excluded bool
	stmt := `SELECT coalesce(p.current_name_1,''),coalesce(p.current_name_2,''),coalesce(p.mailing_line_1,''),coalesce(p.mailing_line_2,''),coalesce(p.mailing_city,''),coalesce(p.mailing_state,''),coalesce(p.mailing_postal_code,''),up.favorite,up.excluded,coalesce(labels.entity_name_indicator='matched',false) FROM user_parcels up JOIN parcels p ON p.id=up.parcel_id LEFT JOIN parcel_owner_labels labels ON labels.parcel_id=p.id WHERE up.user_id=$1 AND up.parcel_id=$2 AND p.county_id='union' AND p.source_name='union_county_gis'`
	if lock {
		stmt += ` FOR UPDATE OF up`
	}
	err := q.QueryRow(ctx, stmt, string(user), parcel).Scan(&s.Owner1, &s.Owner2, &s.Mailing.Line1, &s.Mailing.Line2, &s.Mailing.City, &s.Mailing.State, &s.Mailing.PostalCode, &favorite, &excluded, &s.EntityOwner)
	if err != nil {
		return s, false, false, err
	}
	s.Provider = "enformion"
	fingerprint, _ := json.Marshal([]any{s.Owner1, s.Owner2, s.Mailing})
	hash := sha256.Sum256(fingerprint)
	s.Fingerprint = hex.EncodeToString(hash[:])
	return s, favorite, excluded, nil
}
func (c *Contacts) readLookup(ctx context.Context, user AccountID, parcel, id string) (ContactLookup, error) {
	var l ContactLookup
	var snapshot, contacts []byte
	// A single statement sees the status and its candidate rows in one DB snapshot.
	err := c.DB.QueryRow(ctx, `SELECT l.id::text,l.request_id::text,l.status,l.snapshot,l.error_code,l.created_at,l.finished_at,
	(SELECT coalesce(jsonb_agg(c.contact ORDER BY c.position),'[]'::jsonb) FROM user_parcel_contact_candidates c
	 WHERE c.user_id=l.user_id AND c.parcel_id=l.parcel_id AND c.lookup_id=l.id)
	FROM user_parcel_contact_lookups l WHERE l.user_id=$1 AND l.parcel_id=$2 AND l.id=$3`, string(user), parcel, id).Scan(&l.ID, &l.RequestID, &l.Status, &snapshot, &l.ErrorCode, &l.CreatedAt, &l.FinishedAt, &contacts)
	if err != nil {
		return l, err
	}
	if err = json.Unmarshal(snapshot, &l.Snapshot); err != nil {
		return l, err
	}
	l.Candidates = []enformion.PersonCandidate{}
	err = json.Unmarshal(contacts, &l.Candidates)
	return l, err
}
func (c *Contacts) history(ctx context.Context, user AccountID, parcel, cursor string) ([]ContactLookup, string, error) {
	var before int64
	if cursor != "" {
		var err error
		before, err = strconv.ParseInt(cursor, 10, 64)
		if err != nil || before <= 0 {
			return nil, "", errInvalid
		}
	}
	rows, err := c.DB.Query(ctx, `SELECT id::text,reservation_order FROM user_parcel_contact_lookups WHERE user_id=$1 AND parcel_id=$2 AND ($3::bigint=0 OR reservation_order<$3) ORDER BY reservation_order DESC LIMIT 11`, string(user), parcel, before)
	if err != nil {
		return nil, "", err
	}
	type entry struct {
		id    string
		order int64
	}
	var entries []entry
	for rows.Next() {
		var x entry
		if err = rows.Scan(&x.id, &x.order); err != nil {
			break
		}
		entries = append(entries, x)
	}
	if err == nil {
		err = rows.Err()
	}
	rows.Close()
	if err != nil {
		return nil, "", err
	}
	next := ""
	if len(entries) > 10 {
		entries = entries[:10]
		last := entries[9]
		next = strconv.FormatInt(last.order, 10)
	}
	result := make([]ContactLookup, 0, len(entries))
	for _, e := range entries {
		l, readErr := c.readLookup(ctx, user, parcel, e.id)
		if readErr != nil {
			return nil, "", readErr
		}
		result = append(result, l)
	}
	return result, next, nil
}

func validContactRequest(r contactRequest) bool {
	if !uuid(r.RequestID) || len(r.SourceFingerprint) != 64 || r.OwnerSlot < 1 || r.OwnerSlot > 2 || r.Page < 1 || r.Page > 10 {
		return false
	}
	for _, ch := range r.SourceFingerprint {
		if !strings.ContainsRune("0123456789abcdef", ch) {
			return false
		}
	}
	for _, v := range []string{r.FirstName, r.MiddleName, r.LastName, r.AddressLine1, r.AddressLine2, r.City, r.State, r.PostalCode} {
		if len(v) > 200 || strings.TrimSpace(v) != v || strings.IndexFunc(v, func(r rune) bool { return r < 0x20 || r == 0x7f }) >= 0 {
			return false
		}
	}
	if r.AddressLine1 == "" {
		return false
	}
	return r.Kind == "person" && r.LastName != "" && (r.FirstName != "" || r.MiddleName != "")
}

// claim holds the tracking row only until reservation commits. No transaction spans the paid request.
func (c *Contacts) claim(ctx context.Context, user AccountID, parcel string, r contactRequest) (string, bool, error) {
	tx, err := c.DB.Begin(ctx)
	if err != nil {
		return "", false, err
	}
	defer tx.Rollback(ctx)
	source, favorite, excluded, err := c.source(ctx, tx, user, parcel, true)
	if err != nil {
		return "", false, err
	}
	if !favorite {
		return "", false, pgx.ErrNoRows
	}
	if !uuid(r.RequestID) {
		return "", false, errInvalid
	}
	if r.Kind == "business" {
		return "", false, errContactBusiness
	}
	var replay string
	err = tx.QueryRow(ctx, `SELECT id::text FROM user_parcel_contact_lookups WHERE user_id=$1 AND parcel_id=$2 AND request_id=$3`, string(user), parcel, r.RequestID).Scan(&replay)
	if err == nil {
		return replay, false, tx.Commit(ctx)
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return "", false, err
	}
	if excluded {
		return "", false, errContactDisabled
	}
	if source.EntityOwner {
		return "", false, errEntityOwner
	}
	if c.Client == nil {
		return "", false, errContactDisabled
	}
	if !validContactRequest(r) || (r.OwnerSlot == 1 && source.Owner1 == "") || (r.OwnerSlot == 2 && source.Owner2 == "") {
		return "", false, errInvalid
	}
	if r.SourceFingerprint != source.Fingerprint {
		return "", false, errContactSource
	}
	address := Mailing{Line1: r.AddressLine1, Line2: r.AddressLine2, City: r.City, State: r.State, PostalCode: r.PostalCode}
	if address.City == "" {
		address.City = source.Mailing.City
	}
	if address.State == "" {
		address.State = source.Mailing.State
	}
	if address.PostalCode == "" {
		address.PostalCode = source.Mailing.PostalCode
	}
	if address.City == "" || address.State == "" {
		return "", false, errInvalid
	}
	var lastStatus string
	var lastOrder int64
	// The favorite row serializes reservations; transaction timestamps do not encode lock acquisition order.
	err = tx.QueryRow(ctx, `SELECT status,reservation_order FROM user_parcel_contact_lookups WHERE user_id=$1 AND parcel_id=$2 ORDER BY reservation_order DESC LIMIT 1 FOR UPDATE`, string(user), parcel).Scan(&lastStatus, &lastOrder)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return "", false, err
	}
	if lastStatus == "unknown" && !r.ConfirmUncertain {
		return "", false, errContactPending
	}
	var pending string
	var started time.Time
	err = tx.QueryRow(ctx, `SELECT id::text,created_at FROM user_parcel_contact_lookups WHERE user_id=$1 AND parcel_id=$2 AND status='pending' FOR UPDATE`, string(user), parcel).Scan(&pending, &started)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return "", false, err
	}
	if err == nil {
		if time.Since(started) < time.Minute || !r.ConfirmUncertain {
			return "", false, errContactPending
		}
		if _, err = tx.Exec(ctx, `UPDATE user_parcel_contact_lookups SET status='unknown',error_code='interrupted',finished_at=now() WHERE user_id=$1 AND parcel_id=$2 AND id=$3`, string(user), parcel, pending); err != nil {
			return "", false, err
		}
	}
	owner := source.Owner1
	if r.OwnerSlot == 2 {
		owner = source.Owner2
	}
	source.Provider = "enformion_person"
	snapshot := ContactSnapshot{ContactSource: source, Kind: r.Kind, OwnerSlot: r.OwnerSlot, RecordedOwner: owner, FirstName: r.FirstName, MiddleName: r.MiddleName, LastName: r.LastName, SubmittedAddress: address, Page: r.Page}
	raw, _ := json.Marshal(snapshot)
	var id string
	err = tx.QueryRow(ctx, `INSERT INTO user_parcel_contact_lookups(user_id,parcel_id,request_id,reservation_order,status,snapshot) VALUES($1,$2,$3,$4,'pending',$5) RETURNING id::text`, string(user), parcel, r.RequestID, lastOrder+1, raw).Scan(&id)
	if err != nil {
		return "", false, err
	}
	return id, true, tx.Commit(ctx)
}
func (c *Contacts) finish(ctx context.Context, user AccountID, parcel, id, status, code string, candidates []enformion.PersonCandidate) error {
	tx, err := c.DB.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	for i, candidate := range candidates {
		raw, marshalErr := json.Marshal(candidate)
		if marshalErr != nil {
			return marshalErr
		}
		if _, err = tx.Exec(ctx, `INSERT INTO user_parcel_contact_candidates(user_id,parcel_id,lookup_id,position,contact) VALUES($1,$2,$3,$4,$5)`, string(user), parcel, id, i, raw); err != nil {
			return err
		}
	}
	tag, err := tx.Exec(ctx, `UPDATE user_parcel_contact_lookups SET status=$4,error_code=$5,finished_at=now() WHERE user_id=$1 AND parcel_id=$2 AND id=$3 AND status='pending'`, string(user), parcel, id, status, code)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return errConflict
	}
	return tx.Commit(ctx)
}
func (c *Contacts) perform(ctx context.Context, user AccountID, parcel, id string) error {
	lookup, err := c.readLookup(ctx, user, parcel, id)
	if err != nil {
		return fmt.Errorf("contact reserved snapshot lookup=%s: %w", id, err)
	}
	snapshot := lookup.Snapshot
	n := 10
	// The provider receives only the reviewed mailing address, never the situs.
	address := snapshot.SubmittedAddress
	addressLine2 := strings.TrimSpace(strings.Join([]string{address.Line2, address.City, address.State, address.PostalCode}, " "))
	log.Printf("owner contact lookup stage=provider source=%s parcel=%s lookup=%s count=0", snapshot.Provider, parcel, id)
	raw, err := c.Client.SearchPerson(ctx, enformion.PersonSearchRequest{FirstName: snapshot.FirstName, MiddleName: snapshot.MiddleName, LastName: snapshot.LastName, Addresses: []enformion.Address{{AddressLine1: address.Line1, AddressLine2: addressLine2}}, Page: &snapshot.Page, ResultsPerPage: &n})
	fromProvider := err != nil
	var candidates []enformion.PersonCandidate
	if err == nil {
		candidates, err = enformion.DecodePersonCandidates(raw)
	}
	status, code := "success", ""
	if err != nil {
		status, code = "failed", "provider_or_format"
		var rejected *enformion.StatusError
		if ctx.Err() != nil || (fromProvider && (!errors.As(err, &rejected) || rejected.StatusCode >= 500)) {
			status, code = "unknown", "outcome_uncertain"
		}
		log.Printf("owner contact lookup stage=failed source=%s parcel=%s lookup=%s count=0 cause=%v", snapshot.Provider, parcel, id, err)
	} else if len(candidates) == 0 {
		status = "no_matches"
	}
	// A canceled browser request must not leave a finished provider call pending.
	cleanup, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if finishErr := c.finish(cleanup, user, parcel, id, status, code, candidates); finishErr != nil {
		return fmt.Errorf("contact completion parcel=%s lookup=%s: %w", parcel, id, finishErr)
	}
	log.Printf("owner contact lookup stage=finished source=%s parcel=%s lookup=%s count=%d", snapshot.Provider, parcel, id, len(candidates))
	return nil
}

// logContactStorageFailure keeps submitted values and database details out of logs.
func logContactStorageFailure(stage string, err error) {
	class := "storage"
	var pgErr *pgconn.PgError
	switch {
	case errors.Is(err, context.Canceled):
		class = "canceled"
	case errors.Is(err, context.DeadlineExceeded):
		class = "deadline"
	case errors.Is(err, pgx.ErrNoRows):
		class = "no_rows"
	case errors.As(err, &pgErr):
		class = "sqlstate"
		if len(pgErr.Code) == 5 {
			valid := true
			for _, ch := range pgErr.Code {
				if (ch < '0' || ch > '9') && (ch < 'A' || ch > 'Z') {
					valid = false
					break
				}
			}
			if valid {
				class += "_" + pgErr.Code
			}
		}
	}
	log.Printf("owner contact storage stage=%s class=%s", stage, class)
}

// decodeContactJSON validates raw bytes before JSON decoding can replace invalid UTF-8.
func decodeContactJSON(w http.ResponseWriter, r *http.Request, limit int64, value any) error {
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, limit))
	if err != nil || !utf8.Valid(raw) {
		return errInvalid
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if decoder.Decode(value) != nil {
		return errInvalid
	}
	var trailing any
	if err := decoder.Decode(&trailing); !errors.Is(err, io.EOF) {
		return errInvalid
	}
	return nil
}

// Serve is called only after auth resolves the current session and checks the Host.
func (c *Contacts) Serve(w http.ResponseWriter, r *http.Request, user AccountID, origin string) {
	parcel := strings.TrimPrefix(r.URL.Path, "/api/me/favorites/")
	parcel = strings.TrimSuffix(parcel, "/contacts")
	if !uuid(parcel) || r.URL.Path != "/api/me/favorites/"+parcel+"/contacts" {
		http.NotFound(w, r)
		return
	}
	if r.Method != http.MethodGet && r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if r.Method == http.MethodGet {
		source, favorite, excluded, err := c.source(r.Context(), c.DB, user, parcel, false)
		if errors.Is(err, pgx.ErrNoRows) || (err == nil && !favorite) {
			http.NotFound(w, r)
			return
		}
		if err != nil {
			logContactStorageFailure("source", err)
			failure(w, err)
			return
		}
		items, next, err := c.history(r.Context(), user, parcel, r.URL.Query().Get("cursor"))
		if err != nil {
			if !errors.Is(err, errInvalid) {
				logContactStorageFailure("history", err)
			}
			failure(w, err)
			return
		}
		send(w, struct {
			Enabled         bool            `json:"enabled"`
			BusinessEnabled bool            `json:"business_enabled"`
			BusinessReason  string          `json:"business_reason"`
			Source          ContactSource   `json:"source"`
			Excluded        bool            `json:"excluded"`
			Lookups         []ContactLookup `json:"lookups"`
			Next            string          `json:"next"`
		}{c.Client != nil && !excluded && !source.EntityOwner, false, businessScope, source, excluded, items, next})
		return
	}
	if r.Header.Get("Origin") != origin {
		http.Error(w, "Invalid request origin", http.StatusForbidden)
		return
	}
	if r.Header.Get("Content-Type") != "application/json" {
		http.Error(w, "Expected JSON", http.StatusUnsupportedMediaType)
		return
	}
	var req contactRequest
	if err := decodeContactJSON(w, r, 2048, &req); err != nil {
		failure(w, err)
		return
	}
	if req.Kind != "person" && req.Kind != "business" {
		failure(w, errInvalid)
		return
	}
	id, fresh, err := c.claim(r.Context(), user, parcel, req)
	if err != nil {
		switch {
		case errors.Is(err, errContactBusiness), errors.Is(err, errContactDisabled), errors.Is(err, errEntityOwner), errors.Is(err, errContactPending), errors.Is(err, errContactSource):
			http.Error(w, err.Error(), http.StatusConflict)
		default:
			if !errors.Is(err, pgx.ErrNoRows) && !errors.Is(err, errInvalid) {
				logContactStorageFailure("claim", err)
			}
			failure(w, err)
		}
		return
	}
	if fresh {
		log.Printf("owner contact lookup stage=reserved source=enformion_person parcel=%s lookup=%s count=0", parcel, id)
		if err = c.perform(r.Context(), user, parcel, id); err != nil {
			logContactStorageFailure("completion", err)
			failure(w, err)
			return
		}
	}
	lookup, err := c.readLookup(r.Context(), user, parcel, id)
	if err != nil {
		logContactStorageFailure("replay_read", err)
		failure(w, err)
		return
	}
	send(w, lookup)
}
