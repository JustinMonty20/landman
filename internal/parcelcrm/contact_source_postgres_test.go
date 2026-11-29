//go:build postgres

package parcelcrm

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"testing"
)

func TestContactSourceEntityOwner(t *testing.T) {
	c, user, _, parcel, calls := contactFixture(t, http.HandlerFunc(func(http.ResponseWriter, *http.Request) { t.Error("metadata read called provider") }))
	read := func() ContactSource {
		t.Helper()
		response := contactsHTTP(c, user, parcel, "GET", nil)
		if response.Code != http.StatusOK {
			t.Fatalf("read contacts: %d %s", response.Code, response.Body.String())
		}
		var body struct {
			Source ContactSource `json:"source"`
		}
		if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		return body.Source
	}
	absent := read()
	identity, err := json.Marshal([]any{absent.Owner1, absent.Owner2, absent.Mailing})
	if err != nil {
		t.Fatal(err)
	}
	hash := sha256.Sum256(identity)
	if absent.Fingerprint != hex.EncodeToString(hash[:]) {
		t.Fatal("person source fingerprint changed without an owner or mailing change")
	}
	if absent.EntityOwner {
		t.Fatal("missing owner label selected business actions")
	}
	for _, status := range []string{"matched", "not_detected", "unknown"} {
		t.Run(status, func(t *testing.T) {
			_, err := c.DB.Exec(t.Context(), `INSERT INTO parcel_owner_labels(parcel_id,out_of_state_mailing,entity_name_indicator,corporate_name_indicator,matched_suffix,matched_owner_line,classified_at)
VALUES($1,'unknown',$2,CASE WHEN $2='unknown' THEN 'unknown' ELSE 'not_detected' END,CASE WHEN $2='matched' THEN 'LLC' END,CASE WHEN $2='matched' THEN 1 END,now())
ON CONFLICT(parcel_id) DO UPDATE SET entity_name_indicator=EXCLUDED.entity_name_indicator,corporate_name_indicator=EXCLUDED.corporate_name_indicator,matched_suffix=EXCLUDED.matched_suffix,matched_owner_line=EXCLUDED.matched_owner_line`, parcel, status)
			if err != nil {
				t.Fatal(err)
			}
			source := read()
			if source.EntityOwner != (status == "matched") {
				t.Fatalf("entity_owner=%v for %s", source.EntityOwner, status)
			}
			if (source.Fingerprint != absent.Fingerprint) != source.EntityOwner {
				t.Fatal("source fingerprint does not follow the action path")
			}
		})
	}
	if calls.Load() != 0 {
		t.Fatal("metadata reads called provider")
	}
}
