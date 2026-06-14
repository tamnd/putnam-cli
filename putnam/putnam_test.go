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
