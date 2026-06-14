package putnam

import (
	"testing"

	"github.com/tamnd/any-cli/kit"
)

// These tests are offline: they exercise the URI driver's pure string functions
// and the host wiring (mint, body, resolve), which need no network. The client's
// HTTP behaviour is covered in putnam_test.go.

func TestDomainInfo(t *testing.T) {
	info := Domain{}.Info()
	if info.Scheme != "putnam" {
		t.Errorf("Scheme = %q, want putnam", info.Scheme)
	}
	if len(info.Hosts) == 0 || info.Hosts[0] != Host {
		t.Errorf("Hosts = %v, want [%s]", info.Hosts, Host)
	}
	if info.Identity.Binary != "putnam" {
		t.Errorf("Identity.Binary = %q, want putnam", info.Identity.Binary)
	}
}

func TestClassify(t *testing.T) {
	typ, id, err := Domain{}.Classify("2025")
	if err != nil || typ != "edition" || id != "2025" {
		t.Errorf("Classify(2025) = (%q, %q, %v), want (edition, 2025, nil)", typ, id, err)
	}
}

func TestLocate(t *testing.T) {
	got, err := Domain{}.Locate("edition", "2025")
	want := BaseURL + "/2025.pdf"
	if err != nil || got != want {
		t.Errorf("Locate = (%q, %v), want (%q, nil)", got, err, want)
	}
}

// TestHostWiring mounts the driver in a kit Host and checks the domain is
// registered and discoverable.
func TestHostWiring(t *testing.T) {
	h, err := kit.Open()
	if err != nil {
		t.Fatal(err)
	}
	// The putnam domain must be registered via init().
	got, err := h.ResolveOn("putnam", "2025")
	if err != nil || got.String() != "putnam://edition/2025" {
		t.Errorf("ResolveOn = (%q, %v), want putnam://edition/2025", got.String(), err)
	}
}
