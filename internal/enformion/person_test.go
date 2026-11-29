package enformion

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

func TestDecodePersonCandidates(t *testing.T) {
	candidate := `{"TahoeId":"person-1","Name":{"FirstName":"Ada","LastName":"One"},"FullName":"Ada One","Akas":[{"FirstName":"A","LastName":"One"},{"FirstName":"A","LastName":"One"}],"MergedNames":[{"FirstName":"Ada","LastName":"Two"}],"Addresses":[{"FullAddress":"1 Main St","City":"Monroe","FirstReportedDate":"2020-01-01"}],"PhoneNumbers":[{"PhoneNumber":"555-0101","PhoneType":"Mobile","IsConnected":false,"LastReportedDate":"2024-01-01"}],"EmailAddresses":[{"EmailAddress":"ada@example.test"}],"Relatives":[{"FullName":"private"}],"DateOfBirth":"1900-01-01","MarketingProfile":{"income":"private"}}`
	camel := candidate
	for _, key := range []string{"TahoeId", "Name", "FullName", "Akas", "MergedNames", "Addresses", "PhoneNumbers", "EmailAddresses", "PhoneNumber", "IsConnected", "EmailAddress"} {
		camel = strings.ReplaceAll(camel, `"`+key+`"`, `"`+strings.ToLower(key[:1])+key[1:]+`"`)
	}
	for _, raw := range []string{candidate, "[" + candidate + "]", camel} {
		got, err := DecodePersonCandidates(json.RawMessage(raw))
		if err != nil || len(got) != 1 || got[0].SourceID != "person-1" || got[0].FullName != "Ada One" || len(got[0].NameVariants) != 2 || got[0].Phones[0].Connected == nil || *got[0].Phones[0].Connected || got[0].ReviewStatus != "Unreviewed" {
			t.Fatalf("candidate: %+v %v", got, err)
		}
		encoded, _ := json.Marshal(got)
		for _, private := range []string{"private", "DateOfBirth", "Relatives", "MarketingProfile", "1900-01-01"} {
			if strings.Contains(string(encoded), private) {
				t.Fatalf("retained unselected field %s", private)
			}
		}
	}
	conflict, err := DecodePersonCandidates(json.RawMessage(`{"FullName":"Ada One","Name":{"FirstName":"Ada","LastName":"Two"},"Akas":[{"FirstName":"Ada","LastName":"Two"}]}`))
	if err != nil || len(conflict) != 1 || len(conflict[0].NameVariants) != 1 || conflict[0].NameVariants[0] != "Ada Two" {
		t.Fatalf("conflicting structured name %+v %v", conflict, err)
	}
	empty, err := DecodePersonCandidates(json.RawMessage(`[]`))
	if err != nil || len(empty) != 0 {
		t.Fatalf("empty: %v %v", empty, err)
	}
	opted, err := DecodePersonCandidates(json.RawMessage(`[{"FullName":"Hidden","IsOptedOut":true},{"FullName":"Hidden 2","IsEnterpriseOptedOut":true}]`))
	if err != nil || len(opted) != 0 {
		t.Fatalf("opt outs: %v %v", opted, err)
	}
}
func TestDecodePersonRejectsUnsupported(t *testing.T) {
	cases := []string{`{"Results":[]}`, `{"Error":"not found"}`, `[null]`, `[{"TahoeId":4,"FullName":"Ada One"}]`, `{"Name":{}}`, `invalid`, `null`, `{"FullName":"A","PhoneNumbers":[{"PhoneNumber":55}]}`, `[{"FullName":"Ada"},null]`, `{"FullName":"Ada","PhoneNumbers":[null]}`, `{"FullName":"Ada","Name":null}`, `{"FullName":"Ada","Akas":{}}`, `{"FullName":"Ada","isError":true}`, `{"FullName":"` + strings.Repeat("x", 17000) + `"}`}
	for _, raw := range cases {
		if _, err := DecodePersonCandidates(json.RawMessage(raw)); !errors.Is(err, ErrUnsupportedPersonResponse) {
			t.Fatalf("accepted unsupported shape: %v", err)
		}
	}
	raw := append([]byte(`{"FullName":"Ada `), 0xff)
	raw = append(raw, []byte(`"}`)...)
	if _, err := DecodePersonCandidates(raw); !errors.Is(err, ErrUnsupportedPersonResponse) {
		t.Fatal("accepted invalid UTF8")
	}
	if _, err := DecodePersonCandidates(json.RawMessage(strings.Repeat(`{"FullName":"A"},`, 31))); !errors.Is(err, ErrUnsupportedPersonResponse) {
		t.Fatal("accepted invalid collection")
	}
	arr := make([]string, 31)
	for i := range arr {
		arr[i] = `{"FullName":"Ada"}`
	}
	if _, err := DecodePersonCandidates(json.RawMessage("[" + strings.Join(arr, ",") + "]")); !errors.Is(err, ErrUnsupportedPersonResponse) {
		t.Fatal("accepted oversized collection")
	}
}
