package parcelrecords

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/chromedp/cdproto/fetch"
	"github.com/chromedp/cdproto/network"
	"github.com/chromedp/chromedp"
)

var ErrDenied = errors.New("source access denied or challenge shown")

// navigate starts a fresh browser profile. It never calls the recordcard endpoint directly.
func (r SpatialestReader) navigate(parent context.Context, pid string) (body []byte, resultErr error) {
	if !parcelNumberPattern.MatchString(pid) {
		return nil, errors.New("unsafe county parcel number")
	}
	if r.Executable == "" {
		return nil, errors.New("browser executable is not configured")
	}
	page := r.PageURL
	if page == "" {
		page = "https://property.spatialest.com/nc/union#/property/" + pid
	}
	parsed, e := url.Parse(page)
	if e != nil {
		return nil, errors.New("invalid browser page")
	}
	expected := strings.TrimSuffix(parsed.Path, "/") + "/api/v1/recordcard/" + pid
	if r.PageURL != "" {
		expected = "/api/v1/recordcard/" + pid
	}
	profile, e := os.MkdirTemp("", "landman-spatialest-")
	if e != nil {
		return nil, e
	}
	defer func() {
		for i := 0; i < 20; i++ {
			err := os.RemoveAll(profile)
			_, statErr := os.Stat(profile)
			if err == nil && os.IsNotExist(statErr) {
				return
			}
			time.Sleep(100 * time.Millisecond)
		}
		resultErr = errors.Join(resultErr, errors.New("temporary browser profile cleanup failed"))
	}()
	ctx, cancel := context.WithTimeout(parent, 45*time.Second)
	defer cancel()
	// Keep Chromium's web security and site-isolation settings. The library's
	// automation defaults disable protections that this reader does not need to remove.
	opts := []chromedp.ExecAllocatorOption{
		chromedp.ExecPath(r.Executable), chromedp.UserDataDir(profile),
		chromedp.Headless, chromedp.NoFirstRun, chromedp.NoDefaultBrowserCheck,
		chromedp.Flag("disable-background-networking", true),
		chromedp.Flag("disable-dev-shm-usage", true),
		chromedp.Flag("disable-extensions", true), chromedp.Flag("disable-sync", true),
		chromedp.Flag("no-sandbox", r.DisableSandbox),
	}
	alloc, stopAlloc := chromedp.NewExecAllocator(ctx, opts...)
	defer stopAlloc()
	browserParent, cancelBrowser := context.WithCancel(alloc)
	browser, stopBrowser := chromedp.NewContext(browserParent)
	var paused sync.WaitGroup
	var pauseMu sync.Mutex
	closing := false
	defer func() {
		pauseMu.Lock()
		closing = true
		pauseMu.Unlock()
		started := chromedp.FromContext(browser).Browser != nil
		if started {
			_ = chromedp.Cancel(browser)
		}
		cancelBrowser()
		// The library's wait function blocks if the executable could not start.
		// The allocator still waits for any process that did start.
		if started {
			stopBrowser()
		}
		paused.Wait()
	}()
	type response struct {
		id     network.RequestID
		status int
		size   int64
	}
	received := make(chan response, 8)
	finished := make(chan network.RequestID, 8)
	denied := make(chan struct{}, 1)
	requestLimit := make(chan struct{}, 1)
	var requests atomic.Int64
	var sourceDenied atomic.Bool
	var pending sync.Map
	chromedp.ListenTarget(browser, func(v any) {
		switch x := v.(type) {
		case *fetch.EventRequestPaused:
			withinBudget := requests.Add(1) <= 80
			allowed := withinBudget && !sourceDenied.Load()
			if !withinBudget {
				select {
				case requestLimit <- struct{}{}:
				default:
				}
			}
			pauseMu.Lock()
			if closing {
				pauseMu.Unlock()
				return
			}
			paused.Add(1)
			pauseMu.Unlock()
			go func() {
				defer paused.Done()
				var action chromedp.Action = fetch.ContinueRequest(x.RequestID)
				if !allowed {
					action = fetch.FailRequest(x.RequestID, network.ErrorReasonBlockedByClient)
				}
				// CDP event listeners cannot issue commands synchronously on their reader loop.
				_ = chromedp.Run(browser, action)
			}()
		case *network.EventResponseReceived:
			status := int(x.Response.Status)
			if status == 401 || status == 403 || status == 429 {
				sourceDenied.Store(true)
				select {
				case denied <- struct{}{}:
				default:
					{
					}
				}
			}
			kind := string(x.Type)
			if kind != "Document" && kind != "XHR" && kind != "Fetch" {
				return
			}
			path, e := url.Parse(x.Response.URL)
			if e != nil {
				return
			}
			if (kind == "XHR" || kind == "Fetch") && strings.HasSuffix(path.Path, expected) && path.Host == parsed.Host {
				pending.Store(x.RequestID, true)
				select {
				case received <- response{x.RequestID, status, int64(x.Response.EncodedDataLength)}:
				default:
					{
					}
				}
			}
		case *network.EventLoadingFinished:
			if _, ok := pending.LoadAndDelete(x.RequestID); ok {
				select {
				case finished <- x.RequestID:
				default:
					{
					}
				}
			}
		case *network.EventLoadingFailed:
			if _, ok := pending.LoadAndDelete(x.RequestID); ok {
				select {
				case denied <- struct{}{}:
				default:
					{
					}
				}
			}
		}
	})
	startup := time.AfterFunc(12*time.Second, cancelBrowser)
	e = chromedp.Run(browser, network.Enable().WithMaxResourceBufferSize(2<<20+1).WithMaxTotalBufferSize(8<<20), fetch.Enable().WithPatterns([]*fetch.RequestPattern{{URLPattern: "*", RequestStage: fetch.RequestStageRequest}}))
	startup.Stop()
	if e != nil {
		return nil, fmt.Errorf("browser startup failed: %w", e)
	}
	if e = chromedp.Run(browser, chromedp.Navigate(page)); e != nil {
		return nil, fmt.Errorf("browser navigation failed: %w", e)
	}
	var metadata response
	var gotResponse, gotFinish bool
	finishedIDs := map[network.RequestID]bool{}
	timer := time.NewTimer(24 * time.Second)
	defer timer.Stop()
	tick := time.NewTicker(200 * time.Millisecond)
	defer tick.Stop()
	for !gotResponse || !gotFinish {
		select {
		case <-denied:
			return nil, ErrDenied
		case <-requestLimit:
			return nil, errors.New("browser request safety budget exceeded")
		default:
		}
		select {
		case m := <-received:
			metadata = m
			gotResponse = true
			gotFinish = finishedIDs[m.id]
			if m.status == 401 || m.status == 403 || m.status == 429 {
				return nil, ErrDenied
			}
			if m.status != 200 || m.size > 2<<20 {
				return nil, errors.New("record response status or size invalid")
			}
		case id := <-finished:
			finishedIDs[id] = true
			if gotResponse && metadata.id == id {
				gotFinish = true
			}
		case <-tick.C:
			var challenge bool
			_ = chromedp.Run(browser, chromedp.Evaluate(`(()=>/captcha|verify (that )?you are human|access denied|checking your browser|unusual traffic|too many requests|cloudflare challenge/i.test(document.body?.innerText||''))()`, &challenge))
			if challenge {
				return nil, ErrDenied
			}
		case <-timer.C:
			return nil, errors.New("record response timed out")
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	var raw []byte
	e = chromedp.Run(browser, chromedp.ActionFunc(func(c context.Context) error {
		var err error
		raw, err = network.GetResponseBody(metadata.id).Do(c)
		return err
	}))
	if e != nil {
		return nil, fmt.Errorf("record response body unavailable: %w", e)
	}
	if len(raw) <= 2<<20 && sourceChallenge(string(raw)) {
		return nil, ErrDenied
	}
	if len(raw) == 0 || len(raw) > 2<<20 || !json.Valid(raw) {
		return nil, errors.New("record response is not bounded JSON")
	}
	var challenge bool
	if e = chromedp.Run(browser, chromedp.Evaluate(`(()=>/captcha challenge|verify (that )?you are human|access denied|checking your browser|unusual traffic|too many requests|cloudflare challenge/i.test(document.body?.innerText||''))()`, &challenge)); e == nil && challenge {
		return nil, ErrDenied
	}
	// Browser startup and page completion are bounded by the outer context. No image or sketch downloads are requested by this reader.
	return raw, nil
}

func sourceChallenge(text string) bool {
	text = strings.ToLower(text)
	for _, phrase := range []string{"captcha challenge", "access denied", "verify you are human", "verify that you are human", "checking your browser", "unusual traffic", "too many requests", "cloudflare challenge"} {
		if strings.Contains(text, phrase) {
			return true
		}
	}
	return false
}
