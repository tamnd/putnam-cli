package putnam

// Edition represents one year of the Putnam Mathematical Competition.
type Edition struct {
	Rank         int    `json:"rank"          table:"RANK" kit:"id"`
	Year         int    `json:"year"          table:"YEAR"`
	ProblemsURL  string `json:"problems_url"  table:"PROBLEMS_URL"`
	SolutionsURL string `json:"solutions_url" table:"SOLUTIONS_URL"`
	WinnersURL   string `json:"winners_url"   table:"WINNERS_URL"`
	ResultsURL   string `json:"results_url"   table:"RESULTS_URL"`
}

// Problem is one problem derived from a Putnam edition.
// Problems are organized into two parts (A and B), each with 6 problems.
// The PDF covers all problems for that year; there is no per-problem URL.
type Problem struct {
	Year        int    `json:"year"`
	Part        string `json:"part"`        // "A" or "B"
	Number      int    `json:"number"`      // 1-6
	Code        string `json:"code"`        // e.g. "A3", "B5"
	ProblemsURL string `json:"problems_url"` // URL to the year's problems PDF
}

// Info summarises what years are available and how complete the archive is.
type Info struct {
	MinYear       int `json:"min_year"`
	MaxYear       int `json:"max_year"`
	TotalEditions int `json:"total_editions"`
	WithSolutions int `json:"with_solutions"`
	WithWinners   int `json:"with_winners"`
	WithResults   int `json:"with_results"`
}
