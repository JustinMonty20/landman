package parcelrecords

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

const fixturePID = "00012345"

func spatialFixture(t *testing.T) []byte {
	t.Helper()
	b, e := os.ReadFile("testdata/spatialest.json")
	if e != nil {
		t.Fatal(e)
	}
	return b
}
func devFixture(t *testing.T) string {
	t.Helper()
	b, e := os.ReadFile("testdata/devnet.html")
	if e != nil {
		t.Fatal(e)
	}
	return string(b)
}
func TestSpatialFactsAndSchema(t *testing.T) {
	raw := spatialFixture(t)
	facts, e := parseSpatial(raw, fixturePID)
	if e != nil {
		t.Fatal(e)
	}
	if facts.Identity.PID != fixturePID || facts.Values["assessed_total"].Cents != 9000000 || len(facts.Sales) != 1 || len(facts.Structures) != 1 || facts.Assessments[0].ParcelYear != 2025 {
		t.Fatalf("lost facts: %+v", facts)
	}
	var root map[string]any
	for name, mutate := range map[string]func(map[string]any){
		"wrong identity": func(m map[string]any) { m["id"] = "999" },
		"unknown field":  func(m map[string]any) { m["unhandled_value"] = "new" },
		"unknown group": func(m map[string]any) {
			p := m["parcel"].(map[string]any)
			p["sections"] = append(p["sections"].([]any), []any{})
		},
	} {
		t.Run(name, func(t *testing.T) {
			root = nil
			if e := json.Unmarshal(raw, &root); e != nil {
				t.Fatal(e)
			}
			mutate(root)
			b, _ := json.Marshal(root)
			if _, e := parseSpatial(b, fixturePID); e == nil {
				t.Fatal("accepted incomplete schema")
			}
		})
	}
	root = nil
	if e := json.Unmarshal(raw, &root); e != nil {
		t.Fatal(e)
	}
	sections := root["parcel"].(map[string]any)["sections"].([]any)
	sales := sections[3].([]any)[0].([]any)
	sections[3].([]any)[0] = append(sales, sales[0])
	b, _ := json.Marshal(root)
	facts, e = parseSpatial(b, fixturePID)
	if e != nil || len(facts.Sales) != 2 {
		t.Fatalf("lost duplicate %+v %v", facts.Sales, e)
	}
	if parseMoney([]byte(`"0"`)).Cents != 0 || parseMoney([]byte(`"0"`)).State != "value" || parseMoney(nil).State != "missing" || parseMoney([]byte(`""`)).State != "empty" || parseMoney([]byte(`"xx"`)).State != "invalid" || parseMoney([]byte(`"92233720368547758.99"`)).State != "invalid" {
		t.Fatal("money missing/zero/invalid conflated")
	}
}
func TestDevnetPaymentHeadersAndOptionalMoney(t *testing.T) {
	page := devFixture(t)
	for name, header := range map[string]string{
		"duplicate":   "<th>Total Due</th><th>Total Due</th>",
		"missing":     "<th>Total Due</th><th></th>",
		"unsupported": "<th>Total Due</th><th>Estimated Paid</th>",
	} {
		t.Run(name, func(t *testing.T) {
			bad := strings.Replace(page, "<th>Total Due</th><th>Total Paid</th>", header, 1)
			if _, _, e := parseYearPage([]byte(bad), fixturePID, 2025); e == nil {
				t.Fatal("ambiguous payment headers accepted")
			}
		})
	}
	swapped := strings.Replace(page, "<th>Total Due</th><th>Total Paid</th>", "<th>Total Paid</th><th>Total Due</th>", 1)
	facts, _, e := parseYearPage([]byte(swapped), fixturePID, 2025)
	if e != nil || facts.PaymentHistory[1].Due.Cents != 0 || facts.PaymentHistory[1].Paid.Cents != 100000 {
		t.Fatalf("header mapping: %+v %v", facts.PaymentHistory, e)
	}
	missing := strings.Replace(page, `<div><div class="inner-label">Total Tax</div><div>$1,000</div></div>`, "", 1)
	blank := strings.Replace(page, `<div><div class="inner-label">Total Tax</div><div>$1,000</div></div>`, `<div><div class="inner-label">Total Tax</div><div></div></div>`, 1)
	var absent, explicit DevYearFacts
	for input, state := range map[string]string{missing: "missing", blank: "empty", page: "value"} {
		facts, _, e := parseYearPage([]byte(input), fixturePID, 2025)
		if e != nil || facts.TotalTax.State != state {
			t.Fatalf("optional Total Tax: %+v %v; want %s", facts.TotalTax, e, state)
		}
		if state == "missing" {
			absent = facts
		}
		if state == "empty" {
			explicit = facts
		}
	}
	old, _ := json.Marshal(absent)
	newValue, _ := json.Marshal(explicit)
	diff, e := changedFields(old, newValue)
	if e != nil || string(diff["total_tax.state"][0]) != `"missing"` || string(diff["total_tax.state"][1]) != `"empty"` {
		t.Fatalf("missing-to-empty transition not visible: %v %+v", e, diff["total_tax.state"])
	}
}
func TestDevnetPages(t *testing.T) {
	page := devFixture(t)
	facts, years, e := parseYearPage([]byte(page), fixturePID, 2025)
	if e != nil {
		t.Fatal(e)
	}
	if len(years) != 2 || years[0] != 2024 || years[1] != 2025 || len(facts.PaymentHistory) != 2 || facts.Assessed.Cents != 9000000 || len(facts.Structures) != 1 || len(facts.Structures[0].Attributes) != 2 {
		t.Fatalf("facts %+v years %v", facts, years)
	}
	for name, body := range map[string]string{"different parcel": strings.Replace(page, ">00012345</div>", ">999</div>", 1), "different year": strings.Replace(page, "<span>2025</span>", "<span>2024</span>", 1), "foreign year menu": strings.Replace(page, "/parcel/view/00012345/2024", "/parcel/view/999/2024", 1), "duplicate bill": strings.Replace(page, "</table></div>\n<div id=\"Assessments1\"", "<tr><td>2025</td><td>$1</td><td>$1</td><td>$0</td><td></td></tr></table></div>\n<div id=\"Assessments1\"", 1), "challenge": "<html>captcha challenge</html>"} {
		t.Run(name, func(t *testing.T) {
			_, _, e := parseYearPage([]byte(body), fixturePID, 2025)
			if e == nil {
				t.Fatal("accepted bad source")
			}
			if name == "challenge" && !errors.Is(e, ErrDenied) {
				t.Fatal(e)
			}
		})
	}
}
func TestDevnetDiscoveryRoutesAndLimits(t *testing.T) {
	var count atomic.Int32
	fixture := devFixture(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		count.Add(1)
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		switch r.URL.Path {
		case "/":
			fmt.Fprint(w, `<form id="search-form" action="/search/quick"></form>`)
		case "/search/quick":
			if r.URL.Query().Get("q") != fixturePID {
				t.Error("unsafe query")
			}
			fmt.Fprint(w, `<a href="/search/ViewQuickSearchResult?property_key=00012345&property_type=Parcel&year=2025&row=1">Exact parcel</a>`)
		case "/search/ViewQuickSearchResult":
			http.Redirect(w, r, "/parcel/view/00012345/2025", http.StatusFound)
		case "/parcel/view/00012345/2025":
			fmt.Fprint(w, fixture)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	reader := DevnetReader{BaseURL: srv.URL}
	body, year, years, e := reader.Discover(context.Background(), fixturePID)
	if e != nil || len(body) == 0 || year != 2025 || len(years) != 2 || count.Load() != 4 {
		t.Fatalf("discovery %v %d %v requests=%d", e, year, years, count.Load())
	}
	_, facts, e := reader.ReadYear(context.Background(), fixturePID, 2025)
	if e != nil || facts.PID != fixturePID {
		t.Fatalf("year %+v %v", facts, e)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, _, _, e = reader.Discover(ctx, fixturePID); !errors.Is(e, context.Canceled) {
		t.Fatalf("cancellation %v", e)
	}
	for _, pid := range []string{"../x", "a/b", ""} {
		if _, _, _, e = reader.Discover(context.Background(), pid); e == nil {
			t.Fatal("unsafe PID accepted")
		}
	}
}
func TestSpatialBrowserLocalJS(t *testing.T) {
	exe := os.Getenv("TEST_CHROMIUM")
	if exe == "" {
		t.Skip("set TEST_CHROMIUM to installed non-root Chromium for browser test")
	}
	fixture := spatialFixture(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/fixture":
			w.Header().Set("Content-Type", "text/html")
			fmt.Fprint(w, `<script>fetch('/api/v1/recordcard/00012345').then(x=>x.json()).then(x=>document.body.textContent=x.id)</script>`)
		case "/api/v1/recordcard/00012345":
			w.Header().Set("Content-Type", "text/html")
			w.Write(fixture)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	raw, facts, e := (SpatialestReader{Executable: exe, PageURL: srv.URL + "/fixture"}).Read(ctx, fixturePID)
	if e != nil || len(raw) == 0 || facts.Identity.PID != fixturePID {
		t.Fatalf("browser fixture %v %+v", e, facts.Identity)
	}
}

func TestDevnetRequestBudgetAndHost(t *testing.T) {
	page := devFixture(t)
	var requests atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		w.Header().Set("Content-Type", "text/html")
		fmt.Fprint(w, page)
	}))
	defer srv.Close()
	reader := DevnetReader{BaseURL: srv.URL, budget: &atomic.Int32{}}
	for i := 0; i < maxDevnetRequests; i++ {
		if _, _, e := reader.ReadYear(context.Background(), fixturePID, 2025); e != nil {
			t.Fatal(e)
		}
	}
	if _, _, e := reader.ReadYear(context.Background(), fixturePID, 2025); e == nil {
		t.Fatal("request budget not enforced")
	}
	if requests.Load() != maxDevnetRequests {
		t.Fatalf("over budget HTTP calls %d", requests.Load())
	}
	foreign := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, srv.URL+"/parcel/view/00012345/2025", http.StatusFound)
	}))
	defer foreign.Close()
	if _, _, e := (DevnetReader{BaseURL: foreign.URL}).ReadYear(context.Background(), fixturePID, 2025); e == nil {
		t.Fatal("cross-host redirect accepted")
	}
}

func TestSpatialNormalizationIgnoresPageOrderAndFavoriteFlag(t *testing.T) {
	raw := spatialFixture(t)
	var source map[string]any
	if e := json.Unmarshal(raw, &source); e != nil {
		t.Fatal(e)
	}
	sections := source["parcel"].(map[string]any)["sections"].([]any)
	sale := sections[3].([]any)[0].([]any)[0].(map[string]any)
	var second map[string]any
	copied, _ := json.Marshal(sale)
	json.Unmarshal(copied, &second)
	second["row"].(map[string]any)["document_number"] = float64(5)
	sections[3].([]any)[0] = []any{sale, second}
	first, _ := json.Marshal(source)
	firstFacts, e := parseSpatial(first, fixturePID)
	if e != nil {
		t.Fatal(e)
	}
	sections[3].([]any)[0] = []any{second, sale}
	source["hasFavorited"] = true
	reversed, _ := json.Marshal(source)
	secondFacts, e := parseSpatial(reversed, fixturePID)
	if e != nil {
		t.Fatal(e)
	}
	left, _ := json.Marshal(firstFacts)
	right, _ := json.Marshal(secondFacts)
	if string(left) != string(right) {
		t.Fatal("page order or source viewer flag created a false fact change")
	}
}
