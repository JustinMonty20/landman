package vacancy

import "math"

type Signal string

const (
	Supports Signal = "supports"
	Opposes  Signal = "opposes"
	Unused   Signal = "unused"
)

type Vote struct {
	Signal Signal `json:"signal"`
	Reason string `json:"reason"`
}

// Evidence holds independent parcel, appraisal, and footprint observations.
// Source adapters resolve identity and attest freshness before supplying votes.
type Evidence struct {
	Parcel     ParcelEvidence
	Assessment AssessmentEvidence
	Structure  StructureEvidence
}

type ParcelEvidence struct {
	YearBuilt      *int
	Sqft           *float64
	Current        bool
	IdentitySafe   bool
	ZerosConfirmed bool
}

type AssessmentEvidence struct {
	BuildingValue *float64
	Available     bool
	IdentitySafe  bool
	Ambiguous     bool
}

type StructureEvidence struct {
	Footprint        *bool
	IdentitySafe     bool
	Uncertain        bool
	Incomplete       bool
	CoverageVerified bool
}

type Result struct {
	Tier        Tier   `json:"tier"`
	Reason      string `json:"reason"`
	RuleVersion int    `json:"rule_version"`
	Parcel      Vote   `json:"parcel"`
	Assessment  Vote   `json:"assessment"`
	Structure   Vote   `json:"structure"`
}

// Assess interprets source observations and counts at most one vote per category.
func Assess(e Evidence) Result {
	parcel := parcelVote(e.Parcel)
	assessment := assessmentVote(e.Assessment)
	structure := structureVote(e.Structure)
	tier, reason := classify(parcel, assessment, structure)
	return Result{Tier: tier, Reason: reason, RuleVersion: RuleVersion, Parcel: parcel, Assessment: assessment, Structure: structure}
}

func parcelVote(e ParcelEvidence) Vote {
	switch {
	case !e.IdentitySafe:
		return Vote{Unused, "parcel_identity_ambiguous"}
	case !e.Current:
		return Vote{Unused, "parcel_observation_unavailable"}
	case e.YearBuilt != nil && *e.YearBuilt > 0 || finite(e.Sqft) && *e.Sqft > 0:
		return Vote{Opposes, "positive_year_built_or_sqft"}
	case e.YearBuilt != nil && *e.YearBuilt == 0 && finite(e.Sqft) && *e.Sqft == 0 && e.ZerosConfirmed:
		return Vote{Supports, "zero_year_built_and_sqft"}
	default:
		return Vote{Unused, "parcel_building_fields_missing_or_ambiguous"}
	}
}

func assessmentVote(e AssessmentEvidence) Vote {
	switch {
	case !e.Available:
		return Vote{Unused, "assessment_source_unavailable"}
	case !e.IdentitySafe:
		return Vote{Unused, "parcel_identity_ambiguous"}
	case e.Ambiguous:
		return Vote{Unused, "reported_av_values_ambiguous"}
	case !finite(e.BuildingValue) || *e.BuildingValue < 0:
		return Vote{Unused, "usable_reported_av_value_missing"}
	case *e.BuildingValue > 0:
		return Vote{Opposes, "positive_reported_av_building_value"}
	default:
		return Vote{Supports, "zero_reported_av_building_value"}
	}
}

func structureVote(e StructureEvidence) Vote {
	switch {
	case !e.IdentitySafe:
		return Vote{Unused, "parcel_identity_ambiguous"}
	case e.Footprint == nil:
		return Vote{Unused, "structure_source_or_parcel_boundary_unavailable"}
	case e.Uncertain || e.Incomplete:
		return Vote{Unused, "footprint_evidence_ambiguous"}
	case *e.Footprint:
		return Vote{Opposes, "overlapping_footprint"}
	case !e.CoverageVerified:
		return Vote{Unused, "structure_coverage_unverified"}
	default:
		return Vote{Supports, "no_overlapping_footprint"}
	}
}

func finite(v *float64) bool {
	return v != nil && !math.IsNaN(*v) && !math.IsInf(*v, 0)
}

func classify(parcel, assessment, structure Vote) (Tier, string) {
	var support, oppose int
	for _, vote := range [...]Vote{parcel, assessment, structure} {
		switch vote.Signal {
		case Supports:
			support++
		case Opposes:
			oppose++
		}
	}
	switch {
	case support >= 2 && oppose == 0:
		return High, "multiple_supporting_categories_without_opposition"
	case oppose >= 1 && (support == 0 || oppose >= 2):
		return Low, "building_evidence_outweighs_vacancy_evidence"
	case support == 0 && oppose == 0:
		return Unknown, "no_usable_building_evidence"
	case oppose == 0:
		return Medium, "one_supporting_category_without_opposition"
	default:
		return Medium, "supporting_and_opposing_categories"
	}
}
