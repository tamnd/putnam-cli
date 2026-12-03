// Package putnam is the library behind the putnam command line:
// the HTTP client, request shaping, and typed data models for the
// Putnam Competition archive at kskedlaya.org/putnam-archive/.
//
// The Client sets a real User-Agent, paces requests so a busy session stays
// polite, and retries transient failures (429 and 5xx) with exponential backoff.
package putnam

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"sort"
	"strconv"
	"time"

	"golang.org/x/net/html"
)

// DefaultUserAgent identifies the client to the site.
const DefaultUserAgent = "Mozilla/5.0 (compatible; putnam-cli/dev; +https://github.com/tamnd/putnam-cli)"

// Host is the site this client talks to, and the host the URI driver in
// domain.go claims.
const Host = "kskedlaya.org"

// BaseURL is the root every request is built from.
const BaseURL = "https://kskedlaya.org/putnam-archive"

// Config holds all tunable parameters for the client.
type Config struct {
	BaseURL   string
	UserAgent string
	Rate      time.Duration
	Timeout   time.Duration
	Retries   int
}

// DefaultConfig returns a Config with sensible defaults: 300 ms between
// requests, 30 s timeout, 3 retries.
func DefaultConfig() Config {
	return Config{
		BaseURL:   BaseURL,
		UserAgent: DefaultUserAgent,
		Rate:      300 * time.Millisecond,
		Timeout:   30 * time.Second,
		Retries:   3,
	}
}

// Client talks to kskedlaya.org/putnam-archive/ over HTTP.
type Client struct {
	cfg  Config
	http *http.Client
	last time.Time
}

// NewClient returns a Client configured with cfg.
func NewClient(cfg Config) *Client {
	return &Client{
		cfg:  cfg,
		http: &http.Client{Timeout: cfg.Timeout},
	}
}

var (
	reProblems  = regexp.MustCompile(`^(\d{4})\.pdf$`)
	reSolutions = regexp.MustCompile(`^(\d{4})s\.pdf$`)
	reWinners   = regexp.MustCompile(`^AnnouncementOfWinners(\d{4})\.pdf$`)
	reResults   = regexp.MustCompile(`^putnam(\d{4})results\.html$`)
)

// Editions fetches all Putnam editions by parsing the archive index page.
// Results are sorted descending by year (newest first). limit <= 0 means no limit.
func (c *Client) Editions(ctx context.Context, limit int) ([]Edition, error) {
	url := c.cfg.BaseURL + "/"
	body, err := c.get(ctx, url)
	if err != nil {
		return nil, err
	}
	editions, err := parseEditions(body, c.cfg.BaseURL)
	if err != nil {
		return nil, err
	}
	if limit > 0 && len(editions) > limit {
		editions = editions[:limit]
	}
	return editions, nil
}

// editionData holds per-year URL fields collected while parsing.
type editionData struct {
	problemsURL  string
	solutionsURL string
	winnersURL   string
	resultsURL   string
}

// parseEditions extracts edition records from the archive index HTML page.
// It walks all <a href="..."> links and matches each href against the four
// known file patterns. Only years that have a problems PDF become Edition records.
func parseEditions(body []byte, baseURL string) ([]Edition, error) {
	doc, err := html.Parse(bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("parse html: %w", err)
	}

	byYear := make(map[int]*editionData)

	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.ElementNode && n.Data == "a" {
			for _, a := range n.Attr {
				if a.Key == "href" {
					collectHref(a.Val, baseURL, byYear)
				}
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(doc)

	// Only keep years that have a problems URL.
	var years []int
	for y, d := range byYear {
		if d.problemsURL != "" {
			years = append(years, y)
		}
	}
	// Sort descending (newest first).
	sort.Sort(sort.Reverse(sort.IntSlice(years)))

	editions := make([]Edition, len(years))
	for i, y := range years {
		d := byYear[y]
		editions[i] = Edition{
			Rank:         i + 1,
			Year:         y,
			ProblemsURL:  d.problemsURL,
			SolutionsURL: d.solutionsURL,
			WinnersURL:   d.winnersURL,
			ResultsURL:   d.resultsURL,
		}
	}
	return editions, nil
}

// collectHref matches one href value against the four patterns and stores
// the absolute URL in byYear.
func collectHref(href, baseURL string, byYear map[int]*editionData) {
	absURL := baseURL + "/" + href

	if m := reProblems.FindStringSubmatch(href); m != nil {
		y, _ := strconv.Atoi(m[1])
		ensure(byYear, y).problemsURL = absURL
		return
	}
	if m := reSolutions.FindStringSubmatch(href); m != nil {
		y, _ := strconv.Atoi(m[1])
		ensure(byYear, y).solutionsURL = absURL
		return
	}
	if m := reWinners.FindStringSubmatch(href); m != nil {
		y, _ := strconv.Atoi(m[1])
		ensure(byYear, y).winnersURL = absURL
		return
	}
	if m := reResults.FindStringSubmatch(href); m != nil {
		y, _ := strconv.Atoi(m[1])
		ensure(byYear, y).resultsURL = absURL
		return
	}
}

// ensure returns the editionData for year y, creating it if needed.
func ensure(m map[int]*editionData, y int) *editionData {
	if m[y] == nil {
		m[y] = &editionData{}
	}
	return m[y]
}

// get fetches url with retry/backoff logic.
func (c *Client) get(ctx context.Context, url string) ([]byte, error) {
	var lastErr error
	for attempt := 0; attempt <= c.cfg.Retries; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(backoff(attempt)):
			}
		}
		body, retry, err := c.do(ctx, url)
		if err == nil {
			return body, nil
		}
		lastErr = err
		if !retry {
			return nil, err
		}
	}
	return nil, fmt.Errorf("get %s: %w", url, lastErr)
}

func (c *Client) do(ctx context.Context, url string) ([]byte, bool, error) {
	c.pace()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, false, err
	}
	req.Header.Set("User-Agent", c.cfg.UserAgent)

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, true, err
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500 {
		return nil, true, fmt.Errorf("http %d", resp.StatusCode)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, false, fmt.Errorf("http %d", resp.StatusCode)
	}
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, true, err
	}
	return b, false, nil
}

// pace blocks until at least Rate has passed since the previous request.
func (c *Client) pace() {
	if c.cfg.Rate <= 0 {
		return
	}
	if wait := c.cfg.Rate - time.Since(c.last); wait > 0 {
		time.Sleep(wait)
	}
	c.last = time.Now()
}

// List is an alias for Editions, renamed for the new command surface.
func (c *Client) List(ctx context.Context, year int, limit int) ([]Edition, error) {
	all, err := c.Editions(ctx, 0)
	if err != nil {
		return nil, err
	}
	var result []Edition
	rank := 0
	for _, e := range all {
		if year > 0 && e.Year != year {
			continue
		}
		rank++
		e.Rank = rank
		result = append(result, e)
		if limit > 0 && len(result) >= limit {
			break
		}
	}
	return result, nil
}

// EditionForYear returns the Edition for a specific year, or an error if not found.
func (c *Client) EditionForYear(ctx context.Context, year int) (Edition, bool, error) {
	editions, err := c.Editions(ctx, 0)
	if err != nil {
		return Edition{}, false, err
	}
	for _, e := range editions {
		if e.Year == year {
			return e, true, nil
		}
	}
	return Edition{}, false, nil
}

// Problems returns all problems for a given year and optional part filter.
// Each Putnam exam has two parts (A and B), each with 6 problems.
// part can be "A", "B", or "" for all.
func (c *Client) Problems(ctx context.Context, year int, part string) ([]Problem, error) {
	e, ok, err := c.EditionForYear(ctx, year)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, fmt.Errorf("no Putnam edition found for year %d", year)
	}

	var problems []Problem
	for _, p := range []string{"A", "B"} {
		if part != "" && p != part {
			continue
		}
		for n := 1; n <= 6; n++ {
			problems = append(problems, Problem{
				Year:        year,
				Part:        p,
				Number:      n,
				Code:        fmt.Sprintf("%s%d", p, n),
				ProblemsURL: e.ProblemsURL,
			})
		}
	}
	return problems, nil
}

// GetInfo returns aggregate statistics about the archive.
func (c *Client) GetInfo(ctx context.Context) (Info, error) {
	editions, err := c.Editions(ctx, 0)
	if err != nil {
		return Info{}, err
	}
	if len(editions) == 0 {
		return Info{}, nil
	}
	info := Info{
		MinYear:       editions[len(editions)-1].Year, // sorted descending
		MaxYear:       editions[0].Year,
		TotalEditions: len(editions),
	}
	for _, e := range editions {
		if e.SolutionsURL != "" {
			info.WithSolutions++
		}
		if e.WinnersURL != "" {
			info.WithWinners++
		}
		if e.ResultsURL != "" {
			info.WithResults++
		}
	}
	return info, nil
}

func backoff(attempt int) time.Duration {
	d := time.Duration(attempt) * 500 * time.Millisecond
	if d > 5*time.Second {
		return 5 * time.Second
	}
	return d
}
