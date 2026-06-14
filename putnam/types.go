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
