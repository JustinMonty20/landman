package enformion

import "strings"

// Name and Address use the PersonSearch field names.
type Name struct {
	FirstName  string `json:"FirstName,omitempty"`
	MiddleName string `json:"MiddleName,omitempty"`
	LastName   string `json:"LastName,omitempty"`
}

type Address struct {
	AddressLine1 string `json:"AddressLine1,omitempty"`
	AddressLine2 string `json:"AddressLine2,omitempty"`
	County       string `json:"County,omitempty"`
}

// PersonSearchRequest is the provider's request shape, not a normalized contact.
// Use the owner's mailing address for parcel-owner searches, not the parcel situs.
type PersonSearchRequest struct {
	FirstName           string    `json:"FirstName,omitempty"`
	MiddleName          string    `json:"MiddleName,omitempty"`
	LastName            string    `json:"LastName,omitempty"`
	Akas                []Name    `json:"Akas,omitempty"`
	Dob                 string    `json:"Dob,omitempty"`
	Age                 *int      `json:"Age,omitempty"`
	AgeRangeMinAge      *int      `json:"AgeRangeMinAge,omitempty"`
	AgeRangeMaxAge      *int      `json:"AgeRangeMaxAge,omitempty"`
	AgeRange            string    `json:"AgeRange,omitempty"`
	Addresses           []Address `json:"Addresses,omitempty"`
	Email               string    `json:"Email,omitempty"`
	Phone               string    `json:"Phone,omitempty"`
	Relatives           []Name    `json:"Relatives,omitempty"`
	TahoeIds            []string  `json:"TahoeIds,omitempty"`
	FirstNameCharOffset *int      `json:"FirstNameCharOffset,omitempty"`
	LastNameCharOffset  *int      `json:"LastNameCharOffset,omitempty"`
	DobFormat           string    `json:"DobFormat,omitempty"`
	MaxAddressYears     *int      `json:"MaxAddressYears,omitempty"`
	MaxPhoneYears       *int      `json:"MaxPhoneYears,omitempty"`
	Page                *int      `json:"Page,omitempty"`
	ResultsPerPage      *int      `json:"ResultsPerPage,omitempty"`
	Includes            []string  `json:"Includes,omitempty"`
	FilterOptions       []string  `json:"FilterOptions,omitempty"`
}

// BusinessSearchRequest uses the distinct BusinessV2Search lowercase wire fields.
type BusinessSearchRequest struct {
	BusinessName   string `json:"businessName,omitempty"`
	FirstName      string `json:"firstName,omitempty"`
	MiddleName     string `json:"middleName,omitempty"`
	LastName       string `json:"lastName,omitempty"`
	CreditorName   string `json:"creditorName,omitempty"`
	AddressLine1   string `json:"addressLine1,omitempty"`
	AddressLine2   string `json:"addressLine2,omitempty"`
	County         string `json:"county,omitempty"`
	PoseidonID     string `json:"poseidonId,omitempty"`
	TahoeID        string `json:"tahoeId,omitempty"`
	TaxID          string `json:"taxId,omitempty"`
	BusinessType   string `json:"businessType,omitempty"`
	Page           *int   `json:"page,omitempty"`
	ResultsPerPage *int   `json:"resultsPerPage,omitempty"`
}

func (r PersonSearchRequest) hasSearch() bool {
	if strings.TrimSpace(r.FirstName+r.MiddleName+r.LastName+r.Dob+r.AgeRange+r.Email+r.Phone) != "" || r.Age != nil || r.AgeRangeMinAge != nil || r.AgeRangeMaxAge != nil {
		return true
	}
	for _, n := range append(append([]Name(nil), r.Akas...), r.Relatives...) {
		if strings.TrimSpace(n.FirstName+n.MiddleName+n.LastName) != "" {
			return true
		}
	}
	for _, a := range r.Addresses {
		if strings.TrimSpace(a.AddressLine1+a.AddressLine2+a.County) != "" {
			return true
		}
	}
	for _, id := range r.TahoeIds {
		if strings.TrimSpace(id) != "" {
			return true
		}
	}
	return false
}

func (r BusinessSearchRequest) hasSearch() bool {
	return strings.TrimSpace(r.BusinessName+r.FirstName+r.MiddleName+r.LastName+r.CreditorName+r.AddressLine1+r.AddressLine2+r.County+r.PoseidonID+r.TahoeID+r.TaxID+r.BusinessType) != ""
}
