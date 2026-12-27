package vacancy_test

import (
	"testing"

	"github.com/JustinMonty20/landman/internal/vacancy"
)

func ref[T any](value T) *T { return &value }

func TestAssessIndependentEvidence(t *testing.T) {
	parcel := map[vacancy.Signal]vacancy.ParcelEvidence{
		vacancy.Supports: {YearBuilt: ref(0), Sqft: ref(0.0), Current: true, IdentitySafe: true, ZerosConfirmed: true},
		vacancy.Opposes:  {YearBuilt: ref(1998), Current: true, IdentitySafe: true},
	}
	assessment := map[vacancy.Signal]vacancy.AssessmentEvidence{
		vacancy.Supports: {BuildingValue: ref(0.0), Available: true, IdentitySafe: true},
		vacancy.Opposes:  {BuildingValue: ref(1800.0), Available: true, IdentitySafe: true},
	}
	structure := map[vacancy.Signal]vacancy.StructureEvidence{
		vacancy.Supports: {Footprint: ref(false), IdentitySafe: true, CoverageVerified: true},
		vacancy.Opposes:  {Footprint: ref(true), IdentitySafe: true},
	}
	const (
		yes     = vacancy.Supports
		no      = vacancy.Opposes
		missing = vacancy.Unused
	)
	for _, test := range []struct {
		parcel, assessment, structure vacancy.Signal
		want                          vacancy.Tier
	}{
		{missing, missing, missing, vacancy.Unknown},
		{yes, missing, missing, vacancy.Medium},
		{missing, no, missing, vacancy.Low},
		{yes, yes, missing, vacancy.High},
		{missing, yes, yes, vacancy.High},
		{yes, missing, yes, vacancy.High},
		{yes, yes, yes, vacancy.High},
		{yes, no, missing, vacancy.Medium},
		{yes, yes, no, vacancy.Medium},
		{no, yes, no, vacancy.Low},
		{no, no, missing, vacancy.Low},
		{no, no, no, vacancy.Low},
	} {
		got := vacancy.Assess(vacancy.Evidence{Parcel: parcel[test.parcel], Assessment: assessment[test.assessment], Structure: structure[test.structure]})
		if got.Tier != test.want || got.RuleVersion != vacancy.RuleVersion || got.Reason == "" {
			t.Errorf("%s/%s/%s: got %+v, want %s", test.parcel, test.assessment, test.structure, got, test.want)
		}
		if got.Parcel.Signal != test.parcel || got.Assessment.Signal != test.assessment || got.Structure.Signal != test.structure ||
			got.Parcel.Reason == "" || got.Assessment.Reason == "" || got.Structure.Reason == "" {
			t.Errorf("lost source signals or reasons: %+v", got)
		}
	}
}

func TestAssessUnavailableEvidence(t *testing.T) {
	got := vacancy.Assess(vacancy.Evidence{
		Parcel:     vacancy.ParcelEvidence{YearBuilt: ref(0), Sqft: ref(0.0), Current: true, IdentitySafe: true},
		Assessment: vacancy.AssessmentEvidence{BuildingValue: ref(0.0), Available: true, IdentitySafe: true, Ambiguous: true},
		Structure:  vacancy.StructureEvidence{Footprint: ref(true), IdentitySafe: true, Uncertain: true},
	})
	if got.Tier != vacancy.Unknown || got.Parcel.Signal != vacancy.Unused || got.Assessment.Signal != vacancy.Unused || got.Structure.Signal != vacancy.Unused {
		t.Fatalf("ambiguous observations supplied votes: %+v", got)
	}
	got = vacancy.Assess(vacancy.Evidence{
		Parcel:     vacancy.ParcelEvidence{YearBuilt: ref(0), Current: true, IdentitySafe: true},
		Assessment: vacancy.AssessmentEvidence{BuildingValue: ref(-1.0), Available: true, IdentitySafe: true},
		Structure:  vacancy.StructureEvidence{Footprint: ref(false), IdentitySafe: true, Incomplete: true},
	})
	if got.Tier != vacancy.Unknown {
		t.Fatalf("incomplete or invalid observations supplied votes: %+v", got)
	}
}

func TestAssessUsesSameRuleForDifferentCountyInputs(t *testing.T) {
	for _, parcel := range []vacancy.ParcelEvidence{
		// One county reports a construction date but no finished area.
		{YearBuilt: ref(2001), Current: true, IdentitySafe: true},
		// Another reports finished area but does not collect construction dates.
		{Sqft: ref(725.0), Current: true, IdentitySafe: true},
	} {
		got := vacancy.Assess(vacancy.Evidence{Parcel: parcel})
		if got.Tier != vacancy.Low || got.Parcel.Signal != vacancy.Opposes || got.Assessment.Signal != vacancy.Unused || got.Structure.Signal != vacancy.Unused {
			t.Fatalf("same rule should apply with just one building field reported: %+v", got)
		}
	}
}
