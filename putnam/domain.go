package putnam

import (
	"context"
	"fmt"

	"github.com/tamnd/any-cli/kit"
)

// domain.go exposes the Putnam archive as a kit Domain: a driver that a
// multi-domain host (ant) enables with a single blank import,
//
//	import _ "github.com/tamnd/putnam-cli/putnam"
//
// exactly as a database/sql program enables a driver with `import _
// "github.com/lib/pq"`. The init below registers it; the host then
// dereferences putnam:// URIs by routing to the operations Register installs.
// The same Domain also builds the standalone putnam binary (see cli.NewApp),
// so the binary and a host share one source of truth.
func init() { kit.Register(Domain{}) }

// Domain is the Putnam archive driver. It carries no state; the per-run client
// is built by the factory Register hands kit.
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
the rest of your tools. No API key, no login, nothing to run alongside it.`,
			Site: Host,
			Repo: "https://github.com/tamnd/putnam-cli",
		},
	}
}

// Register installs the client factory and every Putnam operation onto app.
func (Domain) Register(app *kit.App) {
	app.SetClient(newClient)

	// List all editions.
	kit.Handle(app, kit.OpMeta{Name: "editions", Group: "read", List: true,
		Summary: "List all Putnam editions", URIType: "edition"}, listEditions)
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

// --- input structs ---

type editionsIn struct {
	Limit  int     `kit:"flag,inherit" help:"max results"`
	Client *Client `kit:"inject"`
}

// --- handlers ---

func listEditions(ctx context.Context, in editionsIn, emit func(*Edition) error) error {
	editions, err := in.Client.Editions(ctx, in.Limit)
	if err != nil {
		return err
	}
	for i := range editions {
		if err := emit(&editions[i]); err != nil {
			return err
		}
	}
	return nil
}

// --- Resolver ---

// Classify turns any accepted input into the canonical (type, id).
func (Domain) Classify(input string) (uriType, id string, err error) {
	return "edition", input, nil
}

// Locate is the inverse: the live https URL for a (type, id).
func (Domain) Locate(uriType, id string) (string, error) {
	switch uriType {
	case "edition":
		return fmt.Sprintf("%s/%s.pdf", BaseURL, id), nil
	default:
		return "", fmt.Errorf("putnam has no resource type %q", uriType)
	}
}
