package parcelrecords

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestBrowserRequestAdmissionSuccessAndRedirectBurst(t *testing.T) {
	exe := os.Getenv("TEST_CHROMIUM")
	if exe == "" {
		t.Skip("TEST_CHROMIUM required")
	}
	body := spatialFixture(t)
	for _, burst := range []bool{false, true} {
		var received atomic.Int32
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			received.Add(1)
			switch r.URL.Path {
			case "/fixture":
				w.Header().Set("Content-Type", "text/html")
				fmt.Fprint(w, `<script>fetch('/api/v1/recordcard/00012345').then(x=>x.json()).then(x=>document.body.textContent=x.id)</script>`)
				if burst {
					for i := 0; i < 96; i++ {
						fmt.Fprintf(w, `<img src="/image?id=%d">`, i)
					}
				}
			case "/api/v1/recordcard/00012345":
				w.Header().Set("Content-Type", "application/json")
				w.Write(body)
			case "/image":
				http.Redirect(w, r, "/asset", http.StatusFound)
			case "/asset":
				w.WriteHeader(http.StatusNoContent)
			default:
				http.NotFound(w, r)
			}
		}))
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		_, facts, e := (SpatialestReader{Executable: exe, PageURL: srv.URL + "/fixture"}).Read(ctx, fixturePID)
		cancel()
		srv.Close()
		if received.Load() > 80 {
			t.Fatalf("burst=%v: %d requests dispatched beyond ceiling", burst, received.Load())
		}
		if !burst && (e != nil || facts.Identity.PID != fixturePID) {
			t.Fatalf("normal request blocked: %v %+v", e, facts)
		}
		if burst && e == nil {
			t.Fatal("redirect burst accepted despite budget overflow")
		}
	}
}
func TestBrowserSubsidiaryDenialBlocksLaterRequests(t *testing.T) {
	exe := os.Getenv("TEST_CHROMIUM")
	if exe == "" {
		t.Skip("TEST_CHROMIUM required for local browser test")
	}
	var after atomic.Int32
	fixture := spatialFixture(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/fixture":
			w.Header().Set("Content-Type", "text/html")
			fmt.Fprint(w, `<img src="/blocked-image"><script>window.addEventListener('load',()=>setTimeout(()=>fetch('/api/v1/recordcard/00012345'),50))</script>`)
		case "/blocked-image":
			http.Error(w, "access denied", http.StatusForbidden)
		case "/api/v1/recordcard/00012345":
			after.Add(1)
			w.Write(fixture)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	_, _, e := (SpatialestReader{Executable: exe, PageURL: srv.URL + "/fixture"}).Read(context.Background(), fixturePID)
	if !errors.Is(e, ErrDenied) || after.Load() != 0 {
		t.Fatalf("denied subsidiary continued requests: %v; after=%d", e, after.Load())
	}
}
func TestBrowserFailureAndProfileCleanup(t *testing.T) {
	exe := os.Getenv("TEST_CHROMIUM")
	if exe == "" {
		t.Skip("set TEST_CHROMIUM to local Chromium")
	}
	valid := spatialFixture(t)
	cases := []struct {
		name       string
		status     int
		body       []byte
		wantDenied bool
		cancel     bool
	}{
		{"denied", 403, []byte("access denied"), true, false},
		{"malformed", 200, []byte("<html>not JSON</html>"), false, false},
		{"challenge", 200, []byte("<html>verify you are human</html>"), true, false},
		{"oversized", 200, []byte(strings.Repeat("x", 2<<20+1)), false, false},
		{"wrong parcel", 200, []byte(strings.Replace(string(valid), `"00012345"`, `"999"`, 1)), false, false},
		{"cancellation", 200, valid, false, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			before, _ := filepath.Glob(filepath.Join(os.TempDir(), "landman-spatialest-*"))
			seen := map[string]bool{}
			for _, p := range before {
				seen[p] = true
			}
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/fixture":
					w.Header().Set("Content-Type", "text/html")
					fmt.Fprint(w, `<script>fetch('/api/v1/recordcard/00012345').then(x=>x.text()).then(x=>document.body.textContent=x)</script>`)
				case "/api/v1/recordcard/00012345":
					if tc.cancel {
						<-r.Context().Done()
						return
					}
					w.Header().Set("Content-Type", "text/html")
					w.WriteHeader(tc.status)
					w.Write(tc.body)
				default:
					http.NotFound(w, r)
				}
			}))
			defer srv.Close()
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			if tc.cancel {
				ctx, cancel = context.WithTimeout(context.Background(), 250*time.Millisecond)
				defer cancel()
			}
			_, _, e := (SpatialestReader{Executable: exe, PageURL: srv.URL + "/fixture"}).Read(ctx, fixturePID)
			if e == nil {
				t.Fatal("accepted invalid response")
			}
			if tc.wantDenied && !errors.Is(e, ErrDenied) {
				t.Fatalf("denial %v", e)
			}
			after, _ := filepath.Glob(filepath.Join(os.TempDir(), "landman-spatialest-*"))
			for _, p := range after {
				if !seen[p] {
					t.Fatalf("browser profile leaked: %s", p)
				}
			}
		})
	}
}
