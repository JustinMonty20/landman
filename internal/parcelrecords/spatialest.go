package parcelrecords

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Money preserves absent, empty, invalid and zero as distinct source states.
type Money struct {
	State string `json:"state"`
	Cents int64  `json:"cents,omitempty"`
	Raw   string `json:"raw,omitempty"`
}

var moneyPattern = regexp.MustCompile(`^(?:\$?(?:0|[1-9][0-9]*)(?:\.[0-9]{1,2})?|\$?[1-9][0-9]{0,2}(?:,[0-9]{3})+(?:\.[0-9]{1,2})?)$`)

func parseMoney(raw json.RawMessage) Money {
	if len(raw) == 0 || bytes.Equal(raw, []byte("null")) {
		return Money{State: "missing"}
	}
	var s string
	if raw[0] == '"' {
		if json.Unmarshal(raw, &s) != nil {
			return Money{State: "invalid", Raw: string(raw)}
		}
	} else {
		s = string(raw)
	}
	if s == "" {
		return Money{State: "empty"}
	}
	if !moneyPattern.MatchString(s) {
		return Money{State: "invalid", Raw: s}
	}
	normalized := strings.ReplaceAll(strings.TrimPrefix(s, "$"), ",", "")
	p := strings.SplitN(normalized, ".", 2)
	whole, e := strconv.ParseInt(p[0], 10, 64)
	if e != nil || whole > (1<<63-1)/100 {
		return Money{State: "invalid", Raw: s}
	}
	cents := whole * 100
	if len(p) == 2 {
		fraction := p[1]
		if len(fraction) == 1 {
			fraction += "0"
		}
		n, _ := strconv.ParseInt(fraction, 10, 64)
		if cents > int64(^uint64(0)>>1)-n {
			return Money{State: "invalid", Raw: s}
		}
		cents += n
	}
	return Money{State: "value", Cents: cents}
}

type SpatialIdentity struct {
	PID         string          `json:"PID"`
	Street      string          `json:"PHYSSTRADD"`
	Name        string          `json:"NAME1"`
	FullAddress string          `json:"full_address"`
	City        string          `json:"CITY"`
	State       string          `json:"STATE"`
	ZIP         string          `json:"ZIPCODE"`
	OwnerNames  string          `json:"ownernames"`
	FMVTotal    json.RawMessage `json:"-"`
}
type SpatialClass struct {
	PID          string `json:"PID"`
	Class        string `json:"PropClassDesc"`
	Neighborhood string `json:"NBHDNUM"`
	Township     string `json:"TWSHP_DESC"`
	District     string `json:"TAX_DISTRI"`
	Legal        string `json:"LEGDESC_1"`
}
type SpatialLand struct {
	Use              string `json:"property_use"`
	Acres            string `json:"acres"`
	Description      string `json:"land_desc"`
	NeighborhoodName string `json:"NBHDNAME"`
}
type SpatialStructure struct {
	YearBuilt    int     `json:"YEARBLT"`
	GrossArea    string  `json:"AREA_GROSS"`
	Stories      *string `json:"STORIES"`
	Basement     string  `json:"BSMT_YN"`
	Bedrooms     int     `json:"XBEDRM"`
	PoolCount    string  `json:"POOL_COUNT"`
	Baths        int     `json:"XBATHS"`
	Heat         string  `json:"HEAT"`
	HalfBaths    int     `json:"XHBATHS"`
	Fireplace    string  `json:"FIREPL"`
	Outbuilding  string  `json:"OUTBLDG_YN"`
	ParcelNumber string  `json:"parcel_number"`
	Use          string  `json:"PROPERTY_USE"`
	Sequence     int     `json:"structure_seq"`
	ID           int     `json:"STRUCTURE_ID"`
}
type SpatialSale struct {
	Row struct {
		Document int             `json:"document_number"`
		Book     string          `json:"book"`
		Page     string          `json:"page"`
		Type     string          `json:"sale_type"`
		Date     string          `json:"date_of_sale"`
		Order    string          `json:"order_0"`
		RawPrice json.RawMessage `json:"gross_selling_price,omitempty"`
	} `json:"row"`
	Subdata struct {
		Grantor string `json:"grantor"`
		Grantee string `json:"grantee"`
	} `json:"subdata"`
	Price Money `json:"price"`
}
type SpatialAssessment struct {
	Date       string          `json:"assess_date"`
	Order      string          `json:"order_0"`
	ParcelYear int             `json:"parcel_year"`
	OrderIndex int             `json:"order_1"`
	Reason     string          `json:"change_reason"`
	RawTotal   json.RawMessage `json:"TotalAssessed,omitempty"`
	Total      Money           `json:"total"`
}
type SpatialFacts struct {
	Identity    SpatialIdentity     `json:"identity"`
	Class       SpatialClass        `json:"classification"`
	Values      map[string]Money    `json:"values"`
	Land        []SpatialLand       `json:"land"`
	Structures  []SpatialStructure  `json:"structures"`
	Sales       []SpatialSale       `json:"sales"`
	Assessments []SpatialAssessment `json:"assessments"`
}

func decodeStrict(raw json.RawMessage, dst any) error {
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if e := d.Decode(dst); e != nil {
		return e
	}
	var rest any
	if d.Decode(&rest) == nil {
		return errors.New("trailing JSON")
	}
	return nil
}
func parseSpatial(raw []byte, pid string) (SpatialFacts, error) {
	var out SpatialFacts
	if len(raw) == 0 || len(raw) > 2<<20 {
		return out, errors.New("source response size invalid")
	}
	var root struct {
		ID           string `json:"id"`
		Neighborhood int    `json:"nbhd"`
		Context      string `json:"ctx"`
		County       string `json:"cty"`
		Active       bool   `json:"active"`
		ImageID      string `json:"imageid"`
		SketchID     string `json:"sketchid"`
		Parcel       struct {
			Header       json.RawMessage       `json:"header"`
			Bounds       json.RawMessage       `json:"bounds"`
			MapIcon      json.RawMessage       `json:"mapicon"`
			SelectedIcon json.RawMessage       `json:"mapiconselected"`
			Sections     [][][]json.RawMessage `json:"sections"`
		} `json:"parcel"`
		HasFavorited bool `json:"hasFavorited"`
	}
	if e := decodeStrict(raw, &root); e != nil {
		return out, fmt.Errorf("spatialest schema: %w", e)
	}
	// FMV_TOTAL is present in the header and is validated against the value group.
	var header struct {
		SpatialIdentity
		FMVTotal json.RawMessage `json:"FMV_TOTAL"`
	}
	if e := decodeStrict(root.Parcel.Header, &header); e != nil {
		return out, fmt.Errorf("spatialest header schema: %w", e)
	}
	out.Identity = header.SpatialIdentity
	if root.ID != pid || out.Identity.PID != pid || out.Identity.Street == "" || out.Identity.OwnerNames == "" {
		return out, errors.New("spatialest parcel identity incomplete or different")
	}
	groups := root.Parcel.Sections
	if len(groups) != 7 {
		return out, errors.New("spatialest section count changed")
	}
	counts := []int{2, 1, 1, 1, 1, 1, 1}
	for i, g := range groups {
		if len(g) != counts[i] {
			return out, fmt.Errorf("spatialest group %d changed", i)
		}
	}
	single := func(i, j int) (json.RawMessage, error) {
		if len(groups[i][j]) != 1 {
			return nil, fmt.Errorf("spatialest group %d missing single row", i)
		}
		return groups[i][j][0], nil
	}
	class, e := single(0, 0)
	if e != nil {
		return out, e
	}
	if e = decodeStrict(class, &out.Class); e != nil {
		return out, e
	}
	if out.Class.PID != pid {
		return out, errors.New("spatialest class parcel differs")
	}
	values, e := single(0, 1)
	if e != nil {
		return out, e
	}
	var v struct {
		Building    json.RawMessage `json:"ASD_BLDG"`
		Land        json.RawMessage `json:"ASD_Land"`
		Total       json.RawMessage `json:"ASD_TOTAL"`
		Improvement json.RawMessage `json:"FMV_IMPRV"`
		MarketLand  json.RawMessage `json:"FMV_LAND"`
		MarketTotal json.RawMessage `json:"FMV_TOTAL"`
	}
	if e = decodeStrict(values, &v); e != nil {
		return out, e
	}
	out.Values = map[string]Money{"assessed_building": parseMoney(v.Building), "assessed_land": parseMoney(v.Land), "assessed_total": parseMoney(v.Total), "market_improvement": parseMoney(v.Improvement), "market_land": parseMoney(v.MarketLand), "market_total": parseMoney(v.MarketTotal), "header_market_total": parseMoney(header.FMVTotal)}
	if out.Values["market_total"] != out.Values["header_market_total"] || out.Values["market_total"].State != "value" {
		return out, errors.New("spatialest market total incomplete or inconsistent")
	}
	for _, r := range groups[1][0] {
		var x SpatialLand
		if e = decodeStrict(r, &x); e != nil {
			return out, e
		}
		out.Land = append(out.Land, x)
	}
	for _, r := range groups[2][0] {
		var x SpatialStructure
		if e = decodeStrict(r, &x); e != nil {
			return out, e
		}
		if x.ParcelNumber != pid {
			return out, errors.New("spatialest structure parcel differs")
		}
		out.Structures = append(out.Structures, x)
	}
	for _, r := range groups[3][0] {
		var x SpatialSale
		if e = decodeStrict(r, &x); e != nil {
			return out, e
		}
		if _, e = time.Parse("01/02/2006", x.Row.Date); e != nil {
			return out, errors.New("spatialest sale date invalid")
		}
		x.Price = parseMoney(x.Row.RawPrice)
		x.Row.RawPrice = nil
		out.Sales = append(out.Sales, x)
	}
	for _, r := range groups[4][0] {
		var x SpatialAssessment
		if e = decodeStrict(r, &x); e != nil {
			return out, e
		}
		if x.ParcelYear < 1800 || x.ParcelYear > 2200 {
			return out, errors.New("spatialest assessment year invalid")
		}
		if _, e = time.Parse("01/02/2006", x.Date); e != nil {
			return out, errors.New("spatialest assessment date invalid")
		}
		x.Total = parseMoney(x.RawTotal)
		x.RawTotal = nil
		out.Assessments = append(out.Assessments, x)
	}
	if len(groups[5][0]) != 0 {
		return out, errors.New("spatialest unmodeled section populated")
	}
	marker, e := single(6, 0)
	if e != nil {
		return out, e
	}
	var m struct {
		PID string `json:"PID"`
	}
	if e = decodeStrict(marker, &m); e != nil {
		return out, e
	}
	if m.PID != pid {
		return out, errors.New("spatialest section marker differs")
	}
	// Canonical source rows retain duplicates without treating array position as an identity.
	sort.SliceStable(out.Land, func(i, j int) bool { return canonicalRow(out.Land[i]) < canonicalRow(out.Land[j]) })
	sort.SliceStable(out.Sales, func(i, j int) bool { return canonicalRow(out.Sales[i]) < canonicalRow(out.Sales[j]) })
	sort.SliceStable(out.Assessments, func(i, j int) bool { return canonicalRow(out.Assessments[i]) < canonicalRow(out.Assessments[j]) })
	sort.SliceStable(out.Structures, func(i, j int) bool { return canonicalRow(out.Structures[i]) < canonicalRow(out.Structures[j]) })
	return out, nil
}

// SpatialestReader collects one normally navigated public page. The browser owns all page requests.
type SpatialestReader struct {
	Executable string
	PageURL    string
	// DisableSandbox accepts the documented Fargate security trade-off. The default keeps protection enabled.
	DisableSandbox bool
}

func (r SpatialestReader) Read(ctx context.Context, pid string) ([]byte, SpatialFacts, error) {
	raw, e := r.navigate(ctx, pid)
	if e != nil {
		return nil, SpatialFacts{}, e
	}
	facts, e := parseSpatial(raw, pid)
	return raw, facts, e
}

func canonicalRow(v any) string { encoded, _ := json.Marshal(v); return string(encoded) }
