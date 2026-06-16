package putnam

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

// newTestClient returns a Client pointing at ts with pacing disabled.
func newTestClient(ts *httptest.Server) *Client {
	cfg := DefaultConfig()
	cfg.BaseURL = ts.URL
	cfg.Rate = 0
	return NewClient(cfg)
}

const fakeIndexHTML = `<!DOCTYPE html>
<html><body>
<a href="2025.pdf">2025 Problems</a>
<a href="2025s.pdf">2025 Solutions</a>
<a href="AnnouncementOfWinners2025.pdf">Winners 2025</a>
<a href="putnam2025results.html">2025 Results</a>
<a href="2024.pdf">2024 Problems</a>
<a href="2024s.pdf">2024 Solutions</a>
<a href="AnnouncementOfWinners2024.pdf">Winners 2024</a>
<a href="putnam2024results.html">2024 Results</a>
</body></html>`

func TestEditionsSendsUserAgent(t *testing.T) {
	var gotUA string
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotUA = r.Header.Get("User-Agent")
		_, _ = fmt.Fprint(w, fakeIndexHTML)
	}))
	defer ts.Close()

	c := newTestClient(ts)
	_, err := c.Editions(context.Background(), 0)
	if err != nil {
		t.Fatal(err)
	}
	if gotUA != DefaultConfig().UserAgent {
		t.Errorf("User-Agent = %q, want %q", gotUA, DefaultConfig().UserAgent)
	}
}

func TestEditionsParsesItems(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = fmt.Fprint(w, fakeIndexHTML)
	}))
	defer ts.Close()

	c := newTestClient(ts)
	editions, err := c.Editions(context.Background(), 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(editions) != 2 {
		t.Fatalf("want 2 editions, got %d", len(editions))
	}

	e0 := editions[0]
	if e0.Year != 2025 {
		t.Errorf("editions[0].Year = %d, want 2025", e0.Year)
	}
	if e0.Rank != 1 {
		t.Errorf("editions[0].Rank = %d, want 1", e0.Rank)
	}
	if !strings.Contains(e0.ProblemsURL, "2025.pdf") {
		t.Errorf("ProblemsURL = %q, want to contain 2025.pdf", e0.ProblemsURL)
	}
	if !strings.Contains(e0.SolutionsURL, "2025s.pdf") {
		t.Errorf("SolutionsURL = %q, want to contain 2025s.pdf", e0.SolutionsURL)
	}
	if !strings.Contains(e0.WinnersURL, "AnnouncementOfWinners2025.pdf") {
		t.Errorf("WinnersURL = %q, want to contain AnnouncementOfWinners2025.pdf", e0.WinnersURL)
	}
	if !strings.Contains(e0.ResultsURL, "putnam2025results.html") {
		t.Errorf("ResultsURL = %q, want to contain putnam2025results.html", e0.ResultsURL)
	}

	e1 := editions[1]
	if e1.Year != 2024 {
		t.Errorf("editions[1].Year = %d, want 2024", e1.Year)
	}
	if e1.Rank != 2 {
		t.Errorf("editions[1].Rank = %d, want 2", e1.Rank)
	}
}

func TestEditionsLimitRespected(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = fmt.Fprint(w, fakeIndexHTML)
	}))
	defer ts.Close()

	c := newTestClient(ts)
	editions, err := c.Editions(context.Background(), 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(editions) != 1 {
		t.Errorf("want 1 edition after limit, got %d", len(editions))
	}
	if editions[0].Year != 2025 {
		t.Errorf("editions[0].Year = %d, want 2025 (newest)", editions[0].Year)
	}
}

func TestEditionsRetriesOn503(t *testing.T) {
	var calls int32
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := atomic.AddInt32(&calls, 1)
		if n < 3 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		_, _ = fmt.Fprint(w, fakeIndexHTML)
	}))
	defer ts.Close()

	cfg := DefaultConfig()
	cfg.BaseURL = ts.URL
	cfg.Rate = 0
	cfg.Retries = 5
	c := NewClient(cfg)

	editions, err := c.Editions(context.Background(), 0)
	if err != nil {
		t.Fatalf("unexpected error after retries: %v", err)
	}
	if atomic.LoadInt32(&calls) != 3 {
		t.Errorf("server saw %d calls, want 3", calls)
	}
	if len(editions) != 2 {
		t.Errorf("want 2 editions, got %d", len(editions))
	}
}

func TestEditionsSortedDescending(t *testing.T) {
	const mixedHTML = `<!DOCTYPE html><html><body>
<a href="1985.pdf">1985 Problems</a>
<a href="2025.pdf">2025 Problems</a>
<a href="2024.pdf">2024 Problems</a>
</body></html>`

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = fmt.Fprint(w, mixedHTML)
	}))
	defer ts.Close()

	c := newTestClient(ts)
	editions, err := c.Editions(context.Background(), 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(editions) != 3 {
		t.Fatalf("want 3 editions, got %d", len(editions))
	}
	if editions[0].Year != 2025 {
		t.Errorf("editions[0].Year = %d, want 2025", editions[0].Year)
	}
	if editions[1].Year != 2024 {
		t.Errorf("editions[1].Year = %d, want 2024", editions[1].Year)
	}
	if editions[2].Year != 1985 {
		t.Errorf("editions[2].Year = %d, want 1985", editions[2].Year)
	}
}

func TestEditionsOnlyYearsWithProblems(t *testing.T) {
	const html = `<!DOCTYPE html><html><body>
<a href="2023s.pdf">2023 Solutions</a>
<a href="2025.pdf">2025 Problems</a>
</body></html>`

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = fmt.Fprint(w, html)
	}))
	defer ts.Close()

	c := newTestClient(ts)
	editions, err := c.Editions(context.Background(), 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(editions) != 1 {
		t.Fatalf("want 1 edition (only years with problems), got %d", len(editions))
	}
	if editions[0].Year != 2025 {
		t.Errorf("editions[0].Year = %d, want 2025", editions[0].Year)
	}
}

func TestEditionsNoSolutions(t *testing.T) {
	const html = `<!DOCTYPE html><html><body>
<a href="1985.pdf">1985 Problems</a>
</body></html>`

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = fmt.Fprint(w, html)
	}))
	defer ts.Close()

	c := newTestClient(ts)
	editions, err := c.Editions(context.Background(), 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(editions) != 1 {
		t.Fatalf("want 1 edition, got %d", len(editions))
	}
	if editions[0].SolutionsURL != "" {
		t.Errorf("SolutionsURL = %q, want empty", editions[0].SolutionsURL)
	}
}

func TestListFilterByYear(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = fmt.Fprint(w, fakeIndexHTML)
	}))
	defer ts.Close()

	c := newTestClient(ts)
	editions, err := c.List(context.Background(), 2025, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(editions) != 1 {
		t.Fatalf("want 1 edition for 2025, got %d", len(editions))
	}
	if editions[0].Year != 2025 {
		t.Errorf("Year = %d, want 2025", editions[0].Year)
	}
}

func TestEditionForYear_found(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = fmt.Fprint(w, fakeIndexHTML)
	}))
	defer ts.Close()

	c := newTestClient(ts)
	e, ok, err := c.EditionForYear(context.Background(), 2024)
	if err != nil {
		t.Fatal(err)
	}
	if !ok {
		t.Fatal("expected ok=true for year 2024")
	}
	if e.Year != 2024 {
		t.Errorf("Year = %d, want 2024", e.Year)
	}
}

func TestEditionForYear_notFound(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = fmt.Fprint(w, fakeIndexHTML)
	}))
	defer ts.Close()

	c := newTestClient(ts)
	_, ok, err := c.EditionForYear(context.Background(), 1900)
	if err != nil {
		t.Fatal(err)
	}
	if ok {
		t.Fatal("expected ok=false for year 1900 (not in fixture)")
	}
}

func TestProblems_bothParts(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = fmt.Fprint(w, fakeIndexHTML)
	}))
	defer ts.Close()

	c := newTestClient(ts)
	problems, err := c.Problems(context.Background(), 2025, "")
	if err != nil {
		t.Fatal(err)
	}
	// 2 parts x 6 problems = 12
	if len(problems) != 12 {
		t.Errorf("got %d problems, want 12 (2 parts x 6)", len(problems))
	}
	if problems[0].Part != "A" || problems[0].Number != 1 || problems[0].Code != "A1" {
		t.Errorf("problems[0] = %+v, want Part=A Number=1 Code=A1", problems[0])
	}
	if problems[6].Part != "B" || problems[6].Number != 1 || problems[6].Code != "B1" {
		t.Errorf("problems[6] = %+v, want Part=B Number=1 Code=B1", problems[6])
	}
}

func TestProblems_partA(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = fmt.Fprint(w, fakeIndexHTML)
	}))
	defer ts.Close()

	c := newTestClient(ts)
	problems, err := c.Problems(context.Background(), 2025, "A")
	if err != nil {
		t.Fatal(err)
	}
	if len(problems) != 6 {
		t.Errorf("got %d problems, want 6 for part A", len(problems))
	}
	for _, p := range problems {
		if p.Part != "A" {
			t.Errorf("got part %q, want A", p.Part)
		}
	}
}

func TestProblems_yearNotFound(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = fmt.Fprint(w, fakeIndexHTML)
	}))
	defer ts.Close()

	c := newTestClient(ts)
	_, err := c.Problems(context.Background(), 1900, "")
	if err == nil {
		t.Fatal("expected error for year 1900")
	}
}

func TestGetInfo(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = fmt.Fprint(w, fakeIndexHTML)
	}))
	defer ts.Close()

	c := newTestClient(ts)
	info, err := c.GetInfo(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if info.TotalEditions != 2 {
		t.Errorf("TotalEditions = %d, want 2", info.TotalEditions)
	}
	if info.MinYear != 2024 {
		t.Errorf("MinYear = %d, want 2024", info.MinYear)
	}
	if info.MaxYear != 2025 {
		t.Errorf("MaxYear = %d, want 2025", info.MaxYear)
	}
	if info.WithSolutions != 2 {
		t.Errorf("WithSolutions = %d, want 2", info.WithSolutions)
	}
}
