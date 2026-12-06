package parcelrecords

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestBrowserStartupFailureReturns(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	started := time.Now()
	_, _, err := (SpatialestReader{Executable: filepath.Join(t.TempDir(), "missing"), PageURL: "http://127.0.0.1/fixture"}).Read(ctx, fixturePID)
	if err == nil || time.Since(started) > time.Second {
		t.Fatalf("browser startup did not fail promptly: %v", err)
	}
}

func TestBrowserSecurityOptions(t *testing.T) {
	for _, disabled := range []bool{false, true} {
		name := "sandbox-enabled"
		if disabled {
			name = "sandbox-disabled"
		}
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			argsPath := filepath.Join(dir, "arguments")
			executable := filepath.Join(dir, "browser")
			script := "#!/bin/sh\nprintf '%s\\n' \"$@\" > '" + argsPath + "'\nexit 1\n"
			if installed := os.Getenv("TEST_BROWSER_ARGUMENTS_EXECUTABLE"); installed != "" {
				executable = installed
				t.Setenv("TEST_BROWSER_ARGUMENTS_PATH", argsPath)
			} else if err := os.WriteFile(executable, []byte(script), 0700); err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			_, _, err := (SpatialestReader{Executable: executable, PageURL: "http://127.0.0.1/fixture", DisableSandbox: disabled}).Read(ctx, fixturePID)
			if err == nil {
				t.Fatal("fake browser succeeded")
			}
			arguments, err := os.ReadFile(argsPath)
			if err != nil {
				t.Fatal(err)
			}
			flags := "\n" + string(arguments)
			if strings.Contains(flags, "\n--no-sandbox\n") != disabled {
				t.Fatalf("sandbox flags: %s", flags)
			}
			for _, unsafe := range []string{"--disable-web-security", "--disable-ipc-flooding-protection", "--disable-features=site-per-process", "--single-process", "--ignore-certificate-errors"} {
				if strings.Contains(flags, unsafe) {
					t.Fatalf("unsafe browser flag: %s", unsafe)
				}
			}
		})
	}
}
