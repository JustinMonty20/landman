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

func TestSpatialestBrowserLaunch(t *testing.T) {
	executable, err := filepath.Abs("testdata/browser-arguments.sh")
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"DATABASE_URL", "AWS_SECRET_ACCESS_KEY", "HTTP_PROXY", "TEST_UNKNOWN_BROWSER_ENV"} {
		t.Setenv(key, "worker-only-sentinel")
	}
	for _, disabled := range []bool{false, true} {
		name := "sandbox-enabled"
		if disabled {
			name = "sandbox-disabled"
		}
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			t.Setenv("TMPDIR", dir)
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			_, _, err := (SpatialestReader{Executable: executable, PageURL: "http://127.0.0.1/fixture", DisableSandbox: disabled}).Read(ctx, fixturePID)
			if err == nil {
				t.Fatal("fake browser succeeded")
			}
			receipt, err := os.ReadFile(filepath.Join(dir, "browser-arguments"))
			if err != nil {
				t.Fatal(err)
			}
			flags := "\n" + string(receipt)
			for _, line := range strings.Split(string(receipt), "\n") {
				if strings.HasPrefix(line, "inherited ") {
					t.Error(line)
				}
			}
			entries, err := os.ReadDir(dir)
			if err != nil {
				t.Fatal(err)
			}
			if len(entries) != 1 || entries[0].Name() != "browser-arguments" {
				t.Errorf("browser profile not removed after failed startup: %v", entries)
			}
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
