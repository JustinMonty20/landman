package parcelowner_test

import (
	"testing"

	"github.com/JustinMonty20/landman/internal/models"
	"github.com/JustinMonty20/landman/internal/parcelowner"
)

func ptr(s string) *string { return &s }
func TestEstateHeirsCurrentNames(t *testing.T) {
	cases := []struct {
		name, first, second string
		status              parcelowner.NameStatus
		term                string
		line                int
	}{
		{"estate of mixed punctuation", "Jane, Estate--of... Doe", "", "matched", "ESTATE OF", 1},
		{"heir on second", "ACME INC.", "Doe heirs", "matched", "HEIRS", 2},
		{"longest on first", "Doe heir and Estate OF Jane", "ESTATE OF Sam", "matched", "ESTATE OF", 1},
		{"first line wins", "Heir", "Estate OF Jane", "matched", "HEIR", 1},
		{"real estate excluded", "Acme Real Estate LLC", "", "not_detected", "", 0},
		{"real estate with independent term", "Real Estate / Jane Estate", "", "matched", "ESTATE", 1},
		{"real estate with heir", "Real Estate and HEIR", "", "matched", "HEIR", 1},
		{"substrings", "ESTATES HEIRLOOM", "", "not_detected", "", 0},
		{"decomposed substring", "ESTATE\u0301S", "", "not_detected", "", 0},
		{"composed substring", "ESTATÉS", "", "not_detected", "", 0},
		{"not verified abbreviations", "EST. TTEE ET AL", "", "not_detected", "", 0},
		{"trust alone", "Doe Family Trust", "", "not_detected", "", 0},
		{"ordinary", "Jane Doe", "", "not_detected", "", 0},
		{"blank", "  ", "", "unknown", "", 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := parcelowner.Classify(models.ParcelOwner{CurrentName1: ptr(tc.first), CurrentName2: ptr(tc.second)}, models.ParcelAddress{})
			if got.EstateHeirsNameIndicator != tc.status {
				t.Fatalf("status: %+v", got)
			}
			if tc.term == "" {
				if got.EstateHeirsMatchedTerm != nil || got.EstateHeirsOwnerLine != nil {
					t.Fatalf("unexpected evidence: %+v", got)
				}
			} else if got.EstateHeirsMatchedTerm == nil || *got.EstateHeirsMatchedTerm != tc.term || got.EstateHeirsOwnerLine == nil || *got.EstateHeirsOwnerLine != tc.line {
				t.Fatalf("evidence: %+v", got)
			}
			if tc.name == "heir on second" && (got.CorporateNameIndicator != parcelowner.NameMatched || got.EntityNameIndicator != parcelowner.NameMatched) {
				t.Fatalf("corporate suffix lost: %+v", got)
			}
		})
	}
}

func TestClassify(t *testing.T) {
	cases := []struct {
		name, state, owner1, owner2 string
		mailing                     parcelowner.MailingStatus
		entity, corp                parcelowner.NameStatus
		suffix                      string
		line                        int
	}{
		{"SC LLC", "SC", "ACME LLC", "", "yes", "matched", "not_detected", "LLC", 1},
		{"trim NC", " nc ", "PERSON", "", "no", "not_detected", "not_detected", "", 0},
		{"blank", "", "", "", "unknown", "unknown", "unknown", "", 0},
		{"garbage", "XX", "TRUST", "", "unknown", "not_detected", "not_detected", "", 0},
		{"DC punctuation", "DC", "ACME L.L.C.", "", "yes", "matched", "not_detected", "LLC", 1},
		{"territory corporation", "PR", "ACME INC.", "", "yes", "matched", "matched", "INC", 1},
		{"military", "AE", "ACME CORPORATION", "", "unknown", "matched", "matched", "CORPORATION", 1},
		{"foreign", "ON", "ACME CORP", "", "unknown", "matched", "matched", "CORP", 1},
		{"company", "NC", "ACME COMPANY", "", "no", "not_detected", "not_detected", "", 0},
		{"co", "NC", "ACME CO", "", "no", "not_detected", "not_detected", "", 0},
		{"substring", "NC", "LINCOLN", "", "no", "not_detected", "not_detected", "", 0},
		{"split", "NC", "ACME", "LLC", "no", "not_detected", "not_detected", "", 0},
		{"corporation wins", "NC", "ACME LLC", "OTHER CORP", "no", "matched", "matched", "CORP", 2},
		{"LP", "NC", "ACME LP", "", "no", "matched", "not_detected", "LP", 1},
		{"trust", "NC", "TRUST", "", "no", "not_detected", "not_detected", "", 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := parcelowner.Classify(models.ParcelOwner{CurrentName1: ptr(tc.owner1), CurrentName2: ptr(tc.owner2)}, models.ParcelAddress{State: ptr(tc.state)})
			if got.OutOfStateMailing != tc.mailing || got.EntityNameIndicator != tc.entity || got.CorporateNameIndicator != tc.corp {
				t.Fatalf("statuses: %+v", got)
			}
			if tc.suffix == "" {
				if got.MatchedSuffix != nil || got.MatchedOwnerLine != nil {
					t.Fatalf("unexpected match evidence: %+v", got)
				}
			} else if got.MatchedSuffix == nil || *got.MatchedSuffix != tc.suffix || got.MatchedOwnerLine == nil || *got.MatchedOwnerLine != tc.line {
				t.Fatalf("evidence: %+v", got)
			}
			if tc.mailing == "unknown" && got.MailingState != nil {
				t.Fatalf("unknown state evidence: %+v", got)
			}
			if got.CorporateNameIndicator == "matched" && got.EntityNameIndicator != "matched" {
				t.Fatalf("corporate without entity: %+v", got)
			}
		})
	}
}
