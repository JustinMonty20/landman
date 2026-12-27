package vacancy

import (
	"math"

	unionconnector "github.com/JustinMonty20/landman/internal/connector/union"
)

// ValueRow retains the appraisal category, year and numeric building value
// separately from parcel GIS facts. Nil value is missing, not zero.
type ValueRow struct {
	Year     int
	Category string
	Building *float64
}

// SelectBuildingValue only accepts the generation-wide reported AV year.
// Identical repeated rows are one observation; competing or missing values
// never become a zero-value conclusion.
func SelectBuildingValue(rows []ValueRow, reportedYear int) (*bool, bool) {
	if reportedYear <= 0 {
		return nil, true
	}
	var selected *float64
	seen := false
	for _, row := range rows {
		if row.Year != reportedYear || row.Category != unionconnector.AssessmentCategoryAppraisal {
			continue
		}
		if row.Building == nil || *row.Building < 0 || math.IsNaN(*row.Building) || math.IsInf(*row.Building, 0) {
			return nil, true
		}
		if seen && *row.Building != *selected {
			return nil, true
		}
		selected, seen = row.Building, true
	}
	if !seen {
		return nil, true
	}
	positive := *selected > 0
	return &positive, false
}
