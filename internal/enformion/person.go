package enformion

import (
	"bytes"
	"encoding/json"
	"errors"
	"strings"
	"unicode/utf8"
)

var ErrUnsupportedPersonResponse = errors.New("unsupported Enformion person response")

type PersonName struct {
	Prefix     string `json:"prefix,omitempty"`
	FirstName  string `json:"first_name,omitempty"`
	MiddleName string `json:"middle_name,omitempty"`
	LastName   string `json:"last_name,omitempty"`
	Suffix     string `json:"suffix,omitempty"`
}
type PersonAddress struct {
	FullAddress         string `json:"full_address,omitempty"`
	HouseNumber         string `json:"house_number,omitempty"`
	StreetPreDirection  string `json:"street_pre_direction,omitempty"`
	StreetName          string `json:"street_name,omitempty"`
	StreetType          string `json:"street_type,omitempty"`
	StreetPostDirection string `json:"street_post_direction,omitempty"`
	UnitType            string `json:"unit_type,omitempty"`
	Unit                string `json:"unit,omitempty"`
	City                string `json:"city,omitempty"`
	State               string `json:"state,omitempty"`
	Zip                 string `json:"zip,omitempty"`
	Zip4                string `json:"zip4,omitempty"`
	FirstReportedDate   string `json:"first_reported_date,omitempty"`
	LastReportedDate    string `json:"last_reported_date,omitempty"`
}
type PersonPhone struct {
	Number           string `json:"number"`
	Type             string `json:"type,omitempty"`
	Connected        *bool  `json:"connected,omitempty"`
	LastReportedDate string `json:"last_reported_date,omitempty"`
}
type PersonCandidate struct {
	SourceID     string          `json:"source_id,omitempty"`
	ReviewStatus string          `json:"review_status"`
	FullName     string          `json:"full_name"`
	Name         PersonName      `json:"name"`
	NameVariants []string        `json:"name_variants"`
	Addresses    []PersonAddress `json:"addresses"`
	Phones       []PersonPhone   `json:"phones"`
	Emails       []string        `json:"emails"`
}

type wireName struct {
	Prefix     string `json:"Prefix"`
	FirstName  string `json:"FirstName"`
	MiddleName string `json:"MiddleName"`
	LastName   string `json:"LastName"`
	Suffix     string `json:"Suffix"`
}

func (n wireName) display() string {
	parts := []string{}
	for _, part := range []string{n.Prefix, n.FirstName, n.MiddleName, n.LastName, n.Suffix} {
		if text := strings.TrimSpace(part); text != "" {
			parts = append(parts, text)
		}
	}
	return strings.Join(parts, " ")
}

type wireAddress struct {
	FullAddress         string `json:"FullAddress"`
	HouseNumber         string `json:"HouseNumber"`
	StreetPreDirection  string `json:"StreetPreDirection"`
	StreetName          string `json:"StreetName"`
	StreetType          string `json:"StreetType"`
	StreetPostDirection string `json:"StreetPostDirection"`
	UnitType            string `json:"UnitType"`
	Unit                string `json:"Unit"`
	City                string `json:"City"`
	State               string `json:"State"`
	Zip                 string `json:"Zip"`
	Zip4                string `json:"Zip4"`
	FirstReportedDate   string `json:"FirstReportedDate"`
	LastReportedDate    string `json:"LastReportedDate"`
}
type wirePhone struct {
	Number           string `json:"PhoneNumber"`
	Type             string `json:"PhoneType"`
	Connected        *bool  `json:"IsConnected"`
	LastReportedDate string `json:"LastReportedDate"`
}
type wireEmail struct {
	Address string `json:"EmailAddress"`
}
type wirePerson struct {
	SourceID           string        `json:"TahoeId"`
	Name               wireName      `json:"Name"`
	FullName           string        `json:"FullName"`
	Akas               []wireName    `json:"Akas"`
	MergedNames        []wireName    `json:"MergedNames"`
	Addresses          []wireAddress `json:"Addresses"`
	Phones             []wirePhone   `json:"PhoneNumbers"`
	Emails             []wireEmail   `json:"EmailAddresses"`
	OptedOut           bool          `json:"IsOptedOut"`
	EnterpriseOptedOut bool          `json:"IsEnterpriseOptedOut"`
}

// DecodePersonCandidates accepts only the observed direct candidate and array shapes.
// Unknown envelopes fail closed. It never retains unselected provider fields.
func DecodePersonCandidates(raw json.RawMessage) ([]PersonCandidate, error) {
	if !utf8.Valid(raw) || !json.Valid(raw) {
		return nil, ErrUnsupportedPersonResponse
	}
	raw = bytes.TrimSpace(raw)
	var items []json.RawMessage
	switch raw[0] {
	case '[':
		if err := json.Unmarshal(raw, &items); err != nil {
			return nil, ErrUnsupportedPersonResponse
		}
	case '{':
		items = []json.RawMessage{raw}
	default:
		return nil, ErrUnsupportedPersonResponse
	}
	if len(items) > 30 {
		return nil, ErrUnsupportedPersonResponse
	}
	out := make([]PersonCandidate, 0, len(items))
	for _, item := range items {
		if len(item) == 0 || item[0] != '{' {
			return nil, ErrUnsupportedPersonResponse
		}
		var fields map[string]json.RawMessage
		if json.Unmarshal(item, &fields) != nil {
			return nil, ErrUnsupportedPersonResponse
		}
		seen := false
		for key := range fields {
			if strings.EqualFold(key, "isError") || strings.EqualFold(key, "error") {
				return nil, ErrUnsupportedPersonResponse
			}
			if strings.EqualFold(key, "TahoeId") || strings.EqualFold(key, "Name") || strings.EqualFold(key, "FullName") {
				seen = true
			}
		}
		if !seen || !validPersonParts(fields) {
			return nil, ErrUnsupportedPersonResponse
		}
		var p wirePerson
		if json.Unmarshal(item, &p) != nil || len(p.Akas) > 30 || len(p.MergedNames) > 30 || len(p.Addresses) > 30 || len(p.Phones) > 30 || len(p.Emails) > 30 {
			return nil, ErrUnsupportedPersonResponse
		}
		full := strings.TrimSpace(p.FullName)
		if full == "" {
			full = p.Name.display()
		}
		if full == "" || len(full) > 200 || len(p.SourceID) > 120 {
			return nil, ErrUnsupportedPersonResponse
		}
		if p.OptedOut || p.EnterpriseOptedOut {
			continue
		}
		c := PersonCandidate{SourceID: p.SourceID, ReviewStatus: "Unreviewed", FullName: full, Name: PersonName{p.Name.Prefix, p.Name.FirstName, p.Name.MiddleName, p.Name.LastName, p.Name.Suffix}, NameVariants: []string{}, Addresses: []PersonAddress{}, Phones: []PersonPhone{}, Emails: []string{}}
		names := map[string]bool{full: true}
		variants := append([]wireName{p.Name}, p.Akas...)
		variants = append(variants, p.MergedNames...)
		for _, variant := range variants {
			text := variant.display()
			if len(text) > 200 {
				return nil, ErrUnsupportedPersonResponse
			}
			if text != "" && !names[text] {
				c.NameVariants = append(c.NameVariants, text)
				names[text] = true
			}
		}
		for _, a := range p.Addresses {
			v := PersonAddress{a.FullAddress, a.HouseNumber, a.StreetPreDirection, a.StreetName, a.StreetType, a.StreetPostDirection, a.UnitType, a.Unit, a.City, a.State, a.Zip, a.Zip4, a.FirstReportedDate, a.LastReportedDate}
			if len(a.FullAddress) > 500 || len(a.FirstReportedDate) > 40 || len(a.LastReportedDate) > 40 {
				return nil, ErrUnsupportedPersonResponse
			}
			c.Addresses = append(c.Addresses, v)
		}
		for _, phone := range p.Phones {
			if len(phone.Number) > 60 || len(phone.Type) > 80 || len(phone.LastReportedDate) > 40 || strings.TrimSpace(phone.Number) == "" {
				return nil, ErrUnsupportedPersonResponse
			}
			c.Phones = append(c.Phones, PersonPhone{phone.Number, phone.Type, phone.Connected, phone.LastReportedDate})
		}
		for _, email := range p.Emails {
			if len(email.Address) > 254 || strings.TrimSpace(email.Address) == "" {
				return nil, ErrUnsupportedPersonResponse
			}
			c.Emails = append(c.Emails, email.Address)
		}
		encoded, err := json.Marshal(c)
		if err != nil || len(encoded) > 16384 {
			return nil, ErrUnsupportedPersonResponse
		}
		out = append(out, c)
	}
	return out, nil
}

func validPersonParts(fields map[string]json.RawMessage) bool {
	for name, raw := range fields {
		if strings.EqualFold(name, "Name") && len(raw) > 0 && raw[0] != '{' {
			return false
		}
		array := false
		for _, key := range []string{"Akas", "MergedNames", "Addresses", "PhoneNumbers", "EmailAddresses"} {
			if strings.EqualFold(name, key) {
				array = true
				break
			}
		}
		if !array {
			continue
		}
		if len(raw) == 0 || raw[0] != '[' {
			return false
		}
		var elements []json.RawMessage
		if json.Unmarshal(raw, &elements) != nil {
			return false
		}
		for _, entry := range elements {
			if len(entry) == 0 || entry[0] != '{' {
				return false
			}
		}
	}
	return true
}
