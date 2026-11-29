package parcelrecords

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"golang.org/x/net/html"
)

const devnetHost = "unionnc.devnetwedge.com"
const maxDevnetYears = 24    // Safety cap, not a source rate limit. Exceeding it fails discovery rather than truncating.
const maxDevnetRequests = 32 // Includes redirects across discovery and all linked years.
var parcelNumberPattern = regexp.MustCompile(`^[0-9A-Za-z-]{1,40}$`)
var yearPath = regexp.MustCompile(`^/parcel/view/([0-9A-Za-z-]+)/([0-9]{4})$`)

type DevPayment struct {
	Year     int    `json:"year"`
	Due      Money  `json:"due"`
	Paid     Money  `json:"paid"`
	Unpaid   Money  `json:"unpaid"`
	DatePaid string `json:"date_paid"`
}
type DevAssessment struct {
	Year     int   `json:"year"`
	Land     Money `json:"land"`
	Building Money `json:"building"`
	Total    Money `json:"total"`
}
type DevAttribute struct {
	Label string `json:"label"`
	Value string `json:"value"`
}
type DevStructure struct {
	Attributes   []DevAttribute `json:"attributes"`
	Class        string         `json:"class"`
	Description  string         `json:"description"`
	FinishedArea string         `json:"finished_area"`
	YearBuilt    string         `json:"year_built"`
}
type DevYearFacts struct {
	PID              string           `json:"pid"`
	Year             int              `json:"year"`
	Class            string           `json:"class"`
	Address          string           `json:"address"`
	DeededAcres      string           `json:"deeded_acres"`
	FullMarket       Money            `json:"full_market"`
	Exemption        Money            `json:"exemption"`
	Deferred         Money            `json:"deferred"`
	Assessed         Money            `json:"assessed"`
	TaxRate          string           `json:"tax_rate"`
	TotalTax         Money            `json:"total_tax"`
	LegalDescription string           `json:"legal_description"`
	Billing          map[string]Money `json:"billing"`
	PaymentHistory   []DevPayment     `json:"payment_history"`
	Assessments      []DevAssessment  `json:"assessments"`
	Structures       []DevStructure   `json:"structures"`
}
type DevnetReader struct {
	Client        *http.Client
	BaseURL       string
	budget        *atomic.Int32
	expectedYears []int
}
type requestBudgetTransport struct {
	base  http.RoundTripper
	count *atomic.Int32
}

func (t requestBudgetTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	if t.count.Add(1) > maxDevnetRequests {
		return nil, errors.New("DevNet request safety budget exceeded")
	}
	return t.base.RoundTrip(r)
}

func nodeAttr(n *html.Node, key string) string {
	for _, a := range n.Attr {
		if a.Key == key {
			return a.Val
		}
	}
	return ""
}
func nodeText(n *html.Node) string {
	var b strings.Builder
	var walk func(*html.Node)
	walk = func(x *html.Node) {
		if x.Type == html.TextNode {
			b.WriteString(x.Data)
			b.WriteByte(' ')
		}
		for c := x.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(n)
	return strings.Join(strings.Fields(b.String()), " ")
}
func visibleChallenge(body []byte) bool {
	root, err := html.Parse(strings.NewReader(string(body)))
	if err != nil {
		return false
	}
	var text strings.Builder
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.ElementNode && (n.Data == "script" || n.Data == "style" || n.Data == "noscript") {
			return
		}
		if n.Type == html.TextNode {
			text.WriteString(n.Data)
			text.WriteByte(' ')
		}
		for child := n.FirstChild; child != nil; child = child.NextSibling {
			walk(child)
		}
	}
	walk(root)
	return sourceChallenge(strings.Join(strings.Fields(text.String()), " "))
}
func findAll(n *html.Node, match func(*html.Node) bool) []*html.Node {
	var out []*html.Node
	var walk func(*html.Node)
	walk = func(x *html.Node) {
		if match(x) {
			out = append(out, x)
		}
		for c := x.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(n)
	return out
}
func section(root *html.Node, id string) *html.Node {
	for _, n := range findAll(root, func(x *html.Node) bool { return nodeAttr(x, "id") == id }) {
		return n
	}
	return nil
}
func rows(n *html.Node) [][]string {
	if n == nil {
		return nil
	}
	var out [][]string
	for _, tr := range findAll(n, func(x *html.Node) bool { return x.Type == html.ElementNode && x.Data == "tr" }) {
		var line []string
		for c := tr.FirstChild; c != nil; c = c.NextSibling {
			if c.Type == html.ElementNode && (c.Data == "td" || c.Data == "th") {
				line = append(line, nodeText(c))
			}
		}
		if len(line) > 0 {
			out = append(out, line)
		}
	}
	return out
}
func textMoney(s string) Money {
	if strings.TrimSpace(s) == "" {
		return Money{State: "empty"}
	}
	return parseMoney([]byte(strconv.Quote(s)))
}
func parseYearPage(body []byte, pid string, year int) (DevYearFacts, []int, error) {
	var facts DevYearFacts
	if len(body) == 0 || len(body) > 512<<10 {
		return facts, nil, errors.New("DevNet response size invalid")
	}
	root, e := html.Parse(strings.NewReader(string(body)))
	if e != nil {
		return facts, nil, e
	}
	if visibleChallenge(body) {
		return facts, nil, ErrDenied
	}
	overview := section(root, "Overview2")
	if overview == nil {
		return facts, nil, errors.New("DevNet property overview missing")
	}
	labels := findAll(overview, func(n *html.Node) bool {
		return n.Type == html.ElementNode && strings.Contains(" "+nodeAttr(n, "class")+" ", " inner-label ")
	})
	detail := map[string]string{}
	known := map[string]bool{"Parcel Number": true, "Tax Year": true, "Class": true, "Physical Address": true, "Deeded Acres": true, "Full Market Value": true, "Exemption/Exclusion": true, "Deferred": true, "Assessed Value": true, "Tax Rate": true, "Total Tax": true}
	selectedYear := ""
	for _, label := range labels {
		name := nodeText(label)
		_, repeated := detail[name]
		if !known[name] || repeated {
			return facts, nil, errors.New("DevNet overview field changed or repeated")
		}
		for sibling := label.NextSibling; sibling != nil; sibling = sibling.NextSibling {
			if sibling.Type == html.ElementNode {
				detail[name] = nodeText(sibling)
				if nodeText(label) == "Tax Year" {
					for _, span := range findAll(sibling, func(n *html.Node) bool { return n.Type == html.ElementNode && n.Data == "span" }) {
						if regexp.MustCompile(`^[0-9]{4}$`).MatchString(nodeText(span)) {
							selectedYear = nodeText(span)
							break
						}
					}
				}
				break
			}
		}
	}
	facts.PID = detail["Parcel Number"]
	facts.Year, e = strconv.Atoi(selectedYear)
	if e != nil || facts.PID != pid || facts.Year != year {
		return facts, nil, errors.New("DevNet selected parcel or year differs")
	}
	facts.Class = detail["Class"]
	facts.Address = detail["Physical Address"]
	facts.DeededAcres = detail["Deeded Acres"]
	optionalMoney := func(label string) Money {
		value, present := detail[label]
		if !present {
			return Money{State: "missing"}
		}
		return textMoney(value)
	}
	facts.FullMarket = optionalMoney("Full Market Value")
	facts.Exemption = optionalMoney("Exemption/Exclusion")
	facts.Deferred = optionalMoney("Deferred")
	facts.Assessed = optionalMoney("Assessed Value")
	facts.TaxRate = detail["Tax Rate"]
	facts.TotalTax = optionalMoney("Total Tax")
	if facts.Class == "" || facts.Address == "" || facts.Assessed.State != "value" {
		return facts, nil, errors.New("DevNet required property facts missing")
	}
	if legal := section(root, "Legal1"); legal != nil {
		rr := rows(legal)
		if len(rr) > 1 {
			facts.LegalDescription = strings.Join(rr[1], " · ")
		}
	}
	facts.Billing = map[string]Money{}
	for _, r := range rows(section(root, "Billing2")) {
		if len(r) != 2 {
			return facts, nil, errors.New("DevNet billing row changed")
		}
		if r[0] == "" || r[0] == "Total" || r[0] == "Date Paid" || r[0] == "Paid By" {
			continue
		}
		if _, exists := facts.Billing[r[0]]; exists {
			return facts, nil, errors.New("DevNet duplicate billing key")
		}
		facts.Billing[r[0]] = textMoney(r[1])
	}
	history := rows(section(root, "PaymentHistory1"))
	if len(history) < 2 {
		return facts, nil, errors.New("DevNet payment history missing")
	}
	columns := map[string]int{}
	if len(history[0]) != 5 {
		return facts, nil, errors.New("DevNet payment headers changed")
	}
	for i, label := range history[0] {
		switch label {
		case "Tax Year", "Total Due", "Total Paid", "Amount Unpaid", "Date Paid":
		default:
			return facts, nil, errors.New("DevNet payment header unsupported")
		}
		if _, exists := columns[label]; exists {
			return facts, nil, errors.New("DevNet payment header repeated")
		}
		columns[label] = i
	}
	if len(columns) != 5 {
		return facts, nil, errors.New("DevNet payment header missing")
	}
	seen := map[string]bool{}
	for _, r := range history[1:] {
		if len(r) != 5 {
			return facts, nil, errors.New("DevNet ambiguous payment row")
		}
		n, e := strconv.Atoi(r[columns["Tax Year"]])
		if e != nil || n < 1800 || n > 2200 {
			return facts, nil, errors.New("DevNet payment year invalid")
		}
		key := strings.Join(r, "|")
		if seen[key] {
			return facts, nil, errors.New("DevNet duplicate bill identity")
		}
		seen[key] = true
		p := DevPayment{Year: n, Due: textMoney(r[columns["Total Due"]]), Paid: textMoney(r[columns["Total Paid"]]), Unpaid: textMoney(r[columns["Amount Unpaid"]]), DatePaid: r[columns["Date Paid"]]}
		if p.DatePaid != "" {
			if _, e := time.Parse("1/2/2006", p.DatePaid); e != nil {
				return facts, nil, errors.New("DevNet payment date invalid")
			}
		}
		facts.PaymentHistory = append(facts.PaymentHistory, p)
	}
	// A second row for the same year has no verified bill identifier. Do not aggregate it.
	byYear := map[int]bool{}
	for _, p := range facts.PaymentHistory {
		if byYear[p.Year] {
			return facts, nil, errors.New("DevNet multiple bills for one year need a bill key")
		}
		byYear[p.Year] = true
	}
	for _, r := range rows(section(root, "Assessments1")) {
		if len(r) == 4 && r[0] == "Year" {
			continue
		}
		if len(r) != 4 {
			return facts, nil, errors.New("DevNet assessment row changed")
		}
		n, e := strconv.Atoi(r[0])
		if e != nil {
			return facts, nil, errors.New("DevNet assessment year invalid")
		}
		facts.Assessments = append(facts.Assessments, DevAssessment{n, textMoney(r[1]), textMoney(r[2]), textMoney(r[3])})
	}
	for _, r := range rows(section(root, "Structures1")) {
		if len(r) == 4 && r[0] == "Property Class" {
			continue
		}
		if len(r) == 4 {
			facts.Structures = append(facts.Structures, DevStructure{Class: r[0], Description: r[1], FinishedArea: r[2], YearBuilt: r[3]})
			continue
		}
		if len(r) == 2 && len(facts.Structures) > 0 && r[0] != "" {
			i := len(facts.Structures) - 1
			facts.Structures[i].Attributes = append(facts.Structures[i].Attributes, DevAttribute{r[0], r[1]})
			continue
		}
		return facts, nil, errors.New("DevNet structure row changed")
	}
	var years []int
	linked := map[int]bool{}
	for _, n := range findAll(root, func(x *html.Node) bool { return x.Type == html.ElementNode && x.Data == "a" }) {
		href := nodeAttr(n, "href")
		m := yearPath.FindStringSubmatch(href)
		if len(m) == 0 {
			if strings.Contains(href, "/parcel/view/") {
				return facts, nil, errors.New("DevNet year link changed or has foreign origin")
			}
			continue
		}
		if m[1] != pid {
			return facts, nil, errors.New("DevNet year menu links another parcel")
		}
		num, _ := strconv.Atoi(m[2])
		if num < 1800 || num > 2200 {
			return facts, nil, errors.New("DevNet year outside supported range")
		}
		if !linked[num] {
			linked[num] = true
			years = append(years, num)
		}
	}
	if !linked[year] || len(years) == 0 || len(years) > maxDevnetYears {
		return facts, nil, errors.New("DevNet year menu missing or above safety cap")
	}
	sort.Ints(years)
	sort.Slice(facts.PaymentHistory, func(i, j int) bool { return facts.PaymentHistory[i].Year < facts.PaymentHistory[j].Year })
	sort.SliceStable(facts.Assessments, func(i, j int) bool { return canonicalRow(facts.Assessments[i]) < canonicalRow(facts.Assessments[j]) })
	for i := range facts.Structures {
		sort.SliceStable(facts.Structures[i].Attributes, func(a, b int) bool {
			return canonicalRow(facts.Structures[i].Attributes[a]) < canonicalRow(facts.Structures[i].Attributes[b])
		})
	}
	sort.SliceStable(facts.Structures, func(i, j int) bool { return canonicalRow(facts.Structures[i]) < canonicalRow(facts.Structures[j]) })
	return facts, years, nil
}
func (r DevnetReader) base() string {
	if r.BaseURL != "" {
		return strings.TrimSuffix(r.BaseURL, "/")
	}
	return "https://" + devnetHost
}
func (r DevnetReader) get(ctx context.Context, path string, allowed func(*url.URL) bool) ([]byte, *url.URL, error) {
	base, e := url.Parse(r.base())
	if e != nil || base.Scheme != "https" && r.BaseURL == "" || base.Host == "" {
		return nil, nil, errors.New("invalid DevNet base")
	}
	target, e := base.Parse(path)
	if e != nil || !allowed(target) {
		return nil, nil, errors.New("DevNet link is not a permitted parcel route")
	}
	client := r.Client
	if client == nil {
		client = &http.Client{Timeout: 12 * time.Second}
	}
	cp := *client
	if r.budget != nil {
		base := cp.Transport
		if base == nil {
			base = http.DefaultTransport
		}
		cp.Transport = requestBudgetTransport{base, r.budget}
	}
	cp.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if len(via) > 1 || !allowed(req.URL) {
			return errors.New("DevNet redirect outside parcel route")
		}
		return nil
	}
	request, e := http.NewRequestWithContext(ctx, http.MethodGet, target.String(), nil)
	if e != nil {
		return nil, nil, e
	}
	resp, e := cp.Do(request)
	if e != nil {
		if ctx.Err() != nil {
			return nil, nil, ctx.Err()
		}
		var requestErr *url.Error
		if errors.As(e, &requestErr) {
			e = requestErr.Err
		} // Keep the cause without retaining a possibly credential-bearing URL.
		return nil, nil, fmt.Errorf("DevNet request or redirect failed: %w", e)
	}
	defer resp.Body.Close()
	if resp.StatusCode == 401 || resp.StatusCode == 403 || resp.StatusCode == 429 {
		return nil, nil, ErrDenied
	}
	if resp.StatusCode != 200 || !strings.Contains(resp.Header.Get("Content-Type"), "text/html") {
		if resp.StatusCode != 200 {
			prefix, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<10))
			if sourceChallenge(string(prefix)) || visibleChallenge(prefix) {
				return nil, nil, ErrDenied
			}
		}
		return nil, nil, errors.New("DevNet response status or content type invalid")
	}
	data, e := io.ReadAll(io.LimitReader(resp.Body, 512<<10+1))
	if e != nil {
		return nil, nil, e
	}
	if len(data) > 512<<10 {
		return nil, nil, errors.New("DevNet response too large")
	}
	if visibleChallenge(data) {
		return nil, nil, ErrDenied
	}
	return data, resp.Request.URL, nil
}
func (r DevnetReader) sameHost(u *url.URL) bool {
	base, _ := url.Parse(r.base())
	return u.Scheme == base.Scheme && u.Host == base.Host && u.User == nil && u.Fragment == ""
}
func (r DevnetReader) Discover(ctx context.Context, pid string) ([]byte, int, []int, error) {
	if !parcelNumberPattern.MatchString(pid) {
		return nil, 0, nil, errors.New("unsafe county parcel number")
	}
	root, _, e := r.get(ctx, "/", func(u *url.URL) bool { return r.sameHost(u) && u.Path == "/" && u.RawQuery == "" })
	if e != nil {
		return nil, 0, nil, e
	}
	doc, e := html.Parse(strings.NewReader(string(root)))
	if e != nil {
		return nil, 0, nil, e
	}
	form := section(doc, "search-form")
	if form == nil || nodeAttr(form, "action") != "/search/quick" {
		return nil, 0, nil, errors.New("DevNet public search form changed")
	}
	searchPath := "/search/quick?q=" + url.QueryEscape(pid)
	search, _, e := r.get(ctx, searchPath, func(u *url.URL) bool {
		return r.sameHost(u) && u.Path == "/search/quick" && u.Query().Get("q") == pid && len(u.Query()) == 1
	})
	if e != nil {
		return nil, 0, nil, e
	}
	doc, e = html.Parse(strings.NewReader(string(search)))
	if e != nil {
		return nil, 0, nil, e
	}
	var matches []string
	for _, a := range findAll(doc, func(n *html.Node) bool { return n.Type == html.ElementNode && n.Data == "a" }) {
		href := nodeAttr(a, "href")
		u, e := url.Parse(href)
		if e != nil || u.Path != "/search/ViewQuickSearchResult" {
			continue
		}
		q := u.Query()
		if q.Get("property_key") == pid && q.Get("property_type") == "Parcel" && len(q) == 4 && len(q["property_key"]) == 1 && len(q["property_type"]) == 1 && len(q["year"]) == 1 && len(q["row"]) == 1 {
			if y, e := strconv.Atoi(q.Get("year")); e == nil && y >= 1800 && y <= 2200 && q.Get("row") != "" {
				matches = append(matches, href)
			}
		}
	}
	if len(matches) != 1 {
		return nil, 0, nil, fmt.Errorf("DevNet search has %d unambiguous parcel results", len(matches))
	}
	follow := func(u *url.URL) bool {
		if !r.sameHost(u) {
			return false
		}
		if u.Path == "/search/ViewQuickSearchResult" {
			return u.Query().Get("property_key") == pid && u.Query().Get("property_type") == "Parcel"
		}
		m := yearPath.FindStringSubmatch(u.Path)
		return len(m) > 0 && m[1] == pid && u.RawQuery == ""
	}
	body, final, e := r.get(ctx, matches[0], follow)
	if e != nil {
		return nil, 0, nil, e
	}
	m := yearPath.FindStringSubmatch(final.Path)
	if len(m) == 0 {
		return nil, 0, nil, errors.New("DevNet result did not open a year page")
	}
	year, _ := strconv.Atoi(m[2])
	_, years, e := parseYearPage(body, pid, year)
	return body, year, years, e
}
func sameYears(a, b []int) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
func (r DevnetReader) ReadYear(ctx context.Context, pid string, year int) ([]byte, DevYearFacts, error) {
	path := fmt.Sprintf("/parcel/view/%s/%d", pid, year)
	body, _, e := r.get(ctx, path, func(u *url.URL) bool { return r.sameHost(u) && u.Path == path && u.RawQuery == "" })
	if e != nil {
		return nil, DevYearFacts{}, e
	}
	facts, years, e := parseYearPage(body, pid, year)
	if e != nil {
		return body, facts, e
	}
	if r.expectedYears != nil && !sameYears(years, r.expectedYears) {
		return body, facts, errors.New("DevNet linked year menu differs from discovery")
	}
	return body, facts, nil
}
