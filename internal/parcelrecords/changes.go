package parcelrecords

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Change is a private difference between two normalized observations, not a county fact.
type Change struct {
	ID      int64           `json:"id"`
	Source  string          `json:"source"`
	Year    *int            `json:"year"`
	Field   string          `json:"field"`
	Old     json.RawMessage `json:"old"`
	New     json.RawMessage `json:"new"`
	Changed time.Time       `json:"changed_at"`
}

func flattenValue(prefix string, value any, fields map[string]json.RawMessage) error {
	if record, ok := value.(map[string]any); ok {
		for key, child := range record {
			if e := flattenValue(prefix+"."+key, child, fields); e != nil {
				return e
			}
		}
		return nil
	}
	// A source row group is compared as a unit. Parsed row ordering is canonicalized by each source reader.
	encoded, e := json.Marshal(value)
	if e != nil {
		return e
	}
	field := strings.TrimPrefix(prefix, ".")
	if field == "" {
		field = "payment_history"
	}
	fields[field] = encoded
	return nil
}
func changedFields(previous, current []byte) (map[string][2]json.RawMessage, error) {
	decode := func(raw []byte) (map[string]json.RawMessage, error) {
		d := json.NewDecoder(bytes.NewReader(raw))
		d.UseNumber()
		var value any
		if e := d.Decode(&value); e != nil {
			return nil, e
		}
		fields := map[string]json.RawMessage{}
		if e := flattenValue("", value, fields); e != nil {
			return nil, e
		}
		return fields, nil
	}
	before, e := decode(previous)
	if e != nil {
		return nil, e
	}
	after, e := decode(current)
	if e != nil {
		return nil, e
	}
	keys := map[string]bool{}
	for key := range before {
		keys[key] = true
	}
	for key := range after {
		keys[key] = true
	}
	diff := map[string][2]json.RawMessage{}
	for key := range keys {
		old, ok := before[key]
		if !ok {
			old = json.RawMessage("null")
		}
		newest, ok := after[key]
		if !ok {
			newest = json.RawMessage("null")
		}
		if !bytes.Equal(old, newest) {
			diff[key] = [2]json.RawMessage{old, newest}
		}
	}
	return diff, nil
}
func (s Service) changesPage(ctx context.Context, user, parcel string, before int64, out *ReadResult) error {
	out.Changes = []Change{}
	var reviewed int64
	e := s.DB.QueryRow(ctx, `SELECT reviewed_change_id FROM user_parcel_record_settings WHERE user_id=$1 AND parcel_id=$2`, user, parcel).Scan(&reviewed)
	if e != nil && !errors.Is(e, pgx.ErrNoRows) {
		return e
	}
	out.Settings.ReviewedChangeID = reviewed
	e = s.DB.QueryRow(ctx, `SELECT COALESCE(max(id),0),count(*) FILTER(WHERE id>$3)::int FROM user_parcel_record_changes WHERE user_id=$1 AND parcel_id=$2`, user, parcel, reviewed).Scan(&out.LatestChangeID, &out.UnreviewedChanges)
	if e != nil {
		return e
	}
	rows, e := s.DB.Query(ctx, `SELECT id,source,source_year,field,old_value,new_value,changed_at FROM user_parcel_record_changes WHERE user_id=$1 AND parcel_id=$2 AND ($3::bigint=0 OR id<$3) ORDER BY id DESC LIMIT 6`, user, parcel, before)
	if e != nil {
		return e
	}
	defer rows.Close()
	for rows.Next() {
		var c Change
		if e = rows.Scan(&c.ID, &c.Source, &c.Year, &c.Field, &c.Old, &c.New, &c.Changed); e != nil {
			return e
		}
		if len(out.Changes) == 5 {
			out.NextChange = out.Changes[len(out.Changes)-1].ID
			break
		}
		out.Changes = append(out.Changes, c)
	}
	return rows.Err()
}

// Acknowledge marks only changes through an explicitly observed ID. A later change remains unreviewed.
func (s Service) Acknowledge(ctx context.Context, user, parcel string, through, revision int64) (int64, error) {
	if through <= 0 || revision <= 0 {
		return 0, ErrInvalidSettings
	}
	tx, e := s.DB.Begin(ctx)
	if e != nil {
		return 0, e
	}
	defer tx.Rollback(ctx)
	var active bool
	e = tx.QueryRow(ctx, `SELECT favorite FROM user_parcels WHERE user_id=$1 AND parcel_id=$2 FOR UPDATE`, user, parcel).Scan(&active)
	if errors.Is(e, pgx.ErrNoRows) {
		return 0, ErrNotFavorite
	}
	if e != nil {
		return 0, e
	}
	if !active {
		return 0, ErrNotFavorite
	}
	var latest int64
	e = tx.QueryRow(ctx, `SELECT COALESCE(max(id),0) FROM user_parcel_record_changes WHERE user_id=$1 AND parcel_id=$2`, user, parcel).Scan(&latest)
	if e != nil {
		return 0, e
	}
	if through > latest {
		return 0, ErrInvalidSettings
	}
	var out int64
	e = tx.QueryRow(ctx, `UPDATE user_parcel_record_settings SET reviewed_change_id=GREATEST(reviewed_change_id,$3),revision=revision+1 WHERE user_id=$1 AND parcel_id=$2 AND revision=$4 RETURNING reviewed_change_id`, user, parcel, through, revision).Scan(&out)
	if errors.Is(e, pgx.ErrNoRows) {
		return 0, ErrConflict
	}
	if e != nil {
		return 0, e
	}
	return out, tx.Commit(ctx)
}
func writeChanges(ctx context.Context, tx pgx.Tx, c claim, source string, year *int, snapshotID int64, previous, current []byte) error {
	changes, e := changedFields(previous, current)
	if e != nil {
		return e
	}
	keys := make([]string, 0, len(changes))
	for key := range changes {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	if len(keys) > 128 {
		return errors.New("source changed more than private field limit (" + strconv.Itoa(len(keys)) + ")")
	}
	for _, field := range keys {
		pair := changes[field]
		_, e = tx.Exec(ctx, `INSERT INTO user_parcel_record_changes(user_id,parcel_id,snapshot_id,source,source_year,field,old_value,new_value) VALUES($1,$2,$3,$4,$5,$6,$7,$8)`, c.user, c.parcel, snapshotID, source, year, field, pair[0], pair[1])
		if e != nil {
			return e
		}
	}
	return nil
}
