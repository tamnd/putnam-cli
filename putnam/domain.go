package putnam

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/tamnd/any-cli/kit"
	"github.com/tamnd/any-cli/kit/errs"
)

// domain.go exposes the Putnam archive as a kit Domain: a driver that a
// multi-domain host (ant) enables with a single blank import,
//
//	import _ "github.com/tamnd/putnam-cli/putnam"
//
// The same Domain also builds the standalone putnam binary (see cli.NewApp).
func init() { kit.Register(Domain{}) }

// Domain is the Putnam archive driver. It carries no state.
type Domain struct{}

// Info describes the scheme, the hostnames a pasted link is matched against,
// and the identity reused for the binary's help and version.
func (Domain) Info() kit.DomainInfo {
	return kit.DomainInfo{
		Scheme: "putnam",
		Hosts:  []string{Host},
		Identity: kit.Identity{
			Binary: "putnam",
			Short:  "Browse Putnam Competition archives from the command line",
			Long: `putnam reads public competition data from kskedlaya.org/putnam-archive/ over
plain HTTPS, shapes it into clean records, and prints output that pipes into
the rest of your tools. No API key, no login, nothing to run alongside it.

Commands:
  list       List all Putnam editions (newest first)
  exam       List problems for a specific year (optionally filtered by --part A|B)
  export     Export all problems for a year (or all years)
  info       Show archive statistics`,
			Site: Host,
			Repo: "https://github.com/tamnd/putnam-cli",
		},
	}
}

// Register installs the client factory and every Putnam operation onto app.
func (Domain) Register(app *kit.App) {
	app.SetClient(newClient)

	kit.Handle(app, kit.OpMeta{Name: "list", Group: "read", List: true,
		Summary: "List all Putnam editions"}, listEditions)

	kit.Handle(app, kit.OpMeta{Name: "exam", Group: "read", List: true,
		Summary: "List problems for a specific year",
		Args:    []kit.Arg{{Name: "year", Help: "competition year, e.g. 2023"}}}, examProblems)

	kit.Handle(app, kit.OpMeta{Name: "export", Group: "read", List: true,
		Summary: "Export all problems for a year (or all years)"}, exportProblems)

	kit.Handle(app, kit.OpMeta{Name: "info", Group: "read", Single: true,
		Summary: "Show archive statistics"}, getInfo)
}

// newClient builds the Client from the host-resolved config.
func newClient(_ context.Context, cfg kit.Config) (any, error) {
	dcfg := DefaultConfig()
	if cfg.UserAgent != "" {
		dcfg.UserAgent = cfg.UserAgent
	}
	if cfg.Rate > 0 {
		dcfg.Rate = cfg.Rate
	}
	if cfg.Retries > 0 {
		dcfg.Retries = cfg.Retries
	}
	if cfg.Timeout > 0 {
		dcfg.Timeout = cfg.Timeout
	}
	return NewClient(dcfg), nil
}

// --- list ---

type listEditionsIn struct {
	Year   int     `kit:"flag"        help:"filter to a specific year (0 = all)"`
	Limit  int     `kit:"flag,inherit" help:"max results (0 = no limit)"`
	Client *Client `kit:"inject"`
}

func listEditions(ctx context.Context, in listEditionsIn, emit func(*Edition) error) error {
	editions, err := in.Client.List(ctx, in.Year, in.Limit)
	if err != nil {
		return mapErr(err)
	}
	for i := range editions {
		if err := emit(&editions[i]); err != nil {
			return err
		}
	}
	return nil
}

// --- exam ---

type examProblemsIn struct {
	Year   int     `kit:"arg"    help:"competition year, e.g. 2023"`
	Part   string  `kit:"flag"   help:"part A or B (empty = both)"`
	Client *Client `kit:"inject"`
}

func examProblems(ctx context.Context, in examProblemsIn, emit func(*Problem) error) error {
	if in.Year <= 0 {
		return errs.Usage("year must be a positive integer, e.g. 2023")
	}
	part := strings.ToUpper(in.Part)
	if part != "" && part != "A" && part != "B" {
		return errs.Usage("--part must be A or B")
	}
	problems, err := in.Client.Problems(ctx, in.Year, part)
	if err != nil {
		return mapErr(err)
	}
	for i := range problems {
		if err := emit(&problems[i]); err != nil {
			return err
		}
	}
	return nil
}

// --- export ---

type exportProblemsIn struct {
	Year   int     `kit:"flag"   help:"export problems for a specific year (0 = all years)"`
	Client *Client `kit:"inject"`
}

func exportProblems(ctx context.Context, in exportProblemsIn, emit func(*Problem) error) error {
	if in.Year > 0 {
		problems, err := in.Client.Problems(ctx, in.Year, "")
		if err != nil {
			return mapErr(err)
		}
		for i := range problems {
			if err := emit(&problems[i]); err != nil {
				return err
			}
		}
		return nil
	}
	// All years.
	editions, err := in.Client.Editions(ctx, 0)
	if err != nil {
		return mapErr(err)
	}
	for _, e := range editions {
		for _, p := range []string{"A", "B"} {
			for n := 1; n <= 6; n++ {
				prob := &Problem{
					Year:        e.Year,
					Part:        p,
					Number:      n,
					Code:        fmt.Sprintf("%s%d", p, n),
					ProblemsURL: e.ProblemsURL,
				}
				if err := emit(prob); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

// --- info ---

type getInfoIn struct {
	Client *Client `kit:"inject"`
}

func getInfo(ctx context.Context, in getInfoIn, emit func(*Info) error) error {
	info, err := in.Client.GetInfo(ctx)
	if err != nil {
		return mapErr(err)
	}
	return emit(&info)
}

// Classify turns any accepted input into the canonical (type, id).
func (Domain) Classify(input string) (uriType, id string, err error) {
	input = strings.TrimSpace(input)
	if _, err2 := strconv.Atoi(input); err2 == nil {
		return "edition", input, nil
	}
	// Accept "2023/A3" style.
	parts := strings.SplitN(input, "/", 2)
	if len(parts) == 2 {
		if _, err2 := strconv.Atoi(parts[0]); err2 == nil {
			return "problem", input, nil
		}
	}
	return "", "", errs.Usage("cannot classify %q: use a year (e.g. 2023) or year/code (e.g. 2023/A3)", input)
}

// Locate is the inverse: the live https URL for a (type, id).
func (Domain) Locate(uriType, id string) (string, error) {
	switch uriType {
	case "edition":
		return fmt.Sprintf("%s/%s.pdf", BaseURL, id), nil
	case "problem":
		return fmt.Sprintf("putnam://problem/%s", id), nil
	default:
		return "", errs.Usage("putnam has no resource type %q", uriType)
	}
}

// mapErr converts errors to kit kinds.
func mapErr(err error) error {
	return err
}
