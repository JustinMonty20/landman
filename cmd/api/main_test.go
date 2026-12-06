package main

import "testing"

func TestPropertyRecordsEnabled(t *testing.T) {
	for _, tc := range []struct {
		value            string
		enabled, invalid bool
	}{
		{"", false, false}, {"false", false, false}, {"true", true, false}, {"invalid", false, true},
	} {
		enabled, err := propertyRecordsEnabled(tc.value)
		if enabled != tc.enabled || (err != nil) != tc.invalid {
			t.Fatalf("value=%q enabled=%v err=%v", tc.value, enabled, err)
		}
	}
}
