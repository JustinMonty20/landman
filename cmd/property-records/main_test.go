package main

import (
	"context"
	"errors"
	"flag"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestConfig(t *testing.T) {
	browser := filepath.Join(t.TempDir(), "browser")
	if err := os.WriteFile(browser, []byte("#!/bin/sh\nexit 1\n"), 0700); err != nil {
		t.Fatal(err)
	}
	valid := map[string]string{"DATABASE_URL": "postgres://disposable", "PROPERTY_RECORDS_CHROMIUM": browser}
	for _, tc := range []struct {
		name string
		args []string
		env  map[string]string
		want string
	}{
		{"defaults", nil, valid, ""},
		{"bounded", []string{"--max-operations=3", "--timeout=1m"}, valid, ""},
		{"empty", nil, nil, "DATABASE_URL"},
		{"sandbox-invalid", nil, map[string]string{"PROPERTY_RECORDS_DISABLE_SANDBOX": "invalid"}, "DISABLE_SANDBOX"},
		{"sandbox-off", nil, map[string]string{"DATABASE_URL": valid["DATABASE_URL"], "PROPERTY_RECORDS_CHROMIUM": browser, "PROPERTY_RECORDS_DISABLE_SANDBOX": "true"}, ""},
		{"browser", nil, map[string]string{"DATABASE_URL": "postgres://disposable"}, "CHROMIUM"},
		{"zero", []string{"--max-operations=0"}, valid, "max-operations"},
		{"large", []string{"--max-operations=101"}, valid, "max-operations"},
		{"negative-time", []string{"--timeout=-1s"}, valid, "timeout"},
		{"large-time", []string{"--timeout=13h"}, valid, "timeout"},
		{"arguments", []string{"unexpected"}, valid, "unexpected"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, err := loadConfig(tc.args, func(k string) string { return tc.env[k] }, io.Discard)
			if tc.want != "" {
				if err == nil || !strings.Contains(err.Error(), tc.want) {
					t.Fatalf("got %v, want %s", err, tc.want)
				}
				return
			}
			if c.disableSandbox != (tc.name == "sandbox-off") {
				t.Fatalf("sandbox config: %+v", c)
			}
			if err != nil || c.database != valid["DATABASE_URL"] || c.browser != browser {
				t.Fatalf("config=%+v err=%v", c, err)
			}
		})
	}
	if _, err := loadConfig([]string{"--help"}, func(string) string { t.Fatal("help read environment"); return "" }, io.Discard); !errors.Is(err, flag.ErrHelp) {
		t.Fatalf("help: %v", err)
	}
}

func TestRunRejectsDatabaseConfigurationWithoutCredentials(t *testing.T) {
	const secret = "secret-value"
	err := run(context.Background(), config{database: "postgres://user:" + secret + "@host/db?port=invalid", timeout: time.Second})
	if err == nil || strings.Contains(err.Error(), secret) {
		t.Fatalf("database error: %v", err)
	}
}
