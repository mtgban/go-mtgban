package mtgban

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/mtgban/go-mtgban/matcher"
)

// registryScraper is the scraper the registry tests build: it records what
// its constructor was handed and can be asked for one half.
type registryScraper struct {
	backend *matcher.Backend
	secret  string
	opts    Options
	config  ScraperOptions
}

func (registryScraper) Load(context.Context) error { return nil }
func (registryScraper) Info() ScraperInfo          { return ScraperInfo{Name: "Registry Test", Family: "RT"} }

func (s *registryScraper) SetConfig(config ScraperOptions) {
	s.config = config
}

// registryPlain is a scraper that cannot be asked for one half.
type registryPlain struct{}

func (registryPlain) Load(context.Context) error { return nil }
func (registryPlain) Info() ScraperInfo          { return ScraperInfo{Name: "Plain", Family: "RT"} }

// registryNoFamily is a scraper whose Info names no family.
type registryNoFamily struct{}

func (registryNoFamily) Load(context.Context) error { return nil }
func (registryNoFamily) Info() ScraperInfo          { return ScraperInfo{Name: "No Family"} }

func init() {
	Register("registry_test", []matcher.Game{matcher.GameMagic, matcher.GamePokemon},
		func(b *matcher.Backend, opts Options) (Scraper, error) {
			secret, err := opts.Secret("REGISTRY_TEST_SECRET")
			if err != nil {
				return nil, err
			}
			return &registryScraper{backend: b, secret: secret, opts: opts}, nil
		})
	Register("registry_plain", []matcher.Game{matcher.GameMagic},
		func(*matcher.Backend, Options) (Scraper, error) {
			return registryPlain{}, nil
		})
	Register("registry_nofamily", []matcher.Game{matcher.GamePokemon},
		func(*matcher.Backend, Options) (Scraper, error) {
			return registryNoFamily{}, nil
		})
}

func TestNewScraperBuildsTheRegisteredScraper(t *testing.T) {
	b := &matcher.Backend{Game: "magic"}
	logged := false
	scraper, err := NewScraper(b, "registry_test",
		WithAuthenticator(MapAuthenticator{"REGISTRY_TEST_SECRET": "hunter2"}),
		WithLogCallback(func(string, ...any) { logged = true }),
		WithMaxConcurrency(3),
		WithAffiliate("aff"),
		WithTargetEdition("LEA"),
		WithResource("bridge", map[int]int{1: 2}),
	)
	if err != nil {
		t.Fatal(err)
	}
	got, ok := scraper.(*registryScraper)
	if !ok {
		t.Fatalf("got %T", scraper)
	}
	if got.backend != b {
		t.Error("the constructor was not handed the datastore")
	}
	if got.secret != "hunter2" {
		t.Errorf("secret = %q", got.secret)
	}
	got.opts.LogCallback("")
	if !logged {
		t.Error("LogCallback was not passed through")
	}
	if got.opts.MaxConcurrency != 3 || got.opts.Affiliate != "aff" ||
		got.opts.TargetEdition != "LEA" {
		t.Errorf("options = %+v", got.opts)
	}
	bridge, err := Resource[map[int]int](got.opts, "bridge")
	if err != nil || bridge[1] != 2 {
		t.Errorf("bridge = %v, %v", bridge, err)
	}
	if got.config != (ScraperOptions{}) {
		t.Errorf("SetConfig was called with %+v for a scraper asked for both halves", got.config)
	}
}

func TestNewScraperRefusesWhatItCannotBuild(t *testing.T) {
	magic := &matcher.Backend{Game: "magic"}
	auth := WithAuthenticator(MapAuthenticator{"REGISTRY_TEST_SECRET": "x"})
	cases := []struct {
		name    string
		backend *matcher.Backend
		scraper string
		opts    []Option
		want    string
	}{
		{"nil datastore", nil, "registry_test", []Option{auth}, "needs a datastore"},
		{"unnamed game", &matcher.Backend{}, "registry_test", []Option{auth}, "names no game"},
		{"unknown game", &matcher.Backend{Game: "chess"}, "registry_test", []Option{auth}, `no scraper "registry_test" for chess`},
		{"capitalized game", &matcher.Backend{Game: "Magic"}, "registry_test", []Option{auth}, `no scraper "registry_test" for Magic`},
		{"unknown scraper", magic, "nope", []Option{auth}, `no scraper "nope" for magic (registered: registry_plain, registry_test)`},
		{"wrong game", &matcher.Backend{Game: "lorcana"}, "registry_test", []Option{auth}, `no scraper "registry_test" for lorcana`},
		{"no authenticator", magic, "registry_test", nil, "registry_test: missing secret: REGISTRY_TEST_SECRET"},
		{"authenticator without the secret", magic, "registry_test", []Option{WithAuthenticator(MapAuthenticator{})}, "registry_test: missing secret: REGISTRY_TEST_SECRET"},
		{"both halves", magic, "registry_test", []Option{auth, WithRetailOnly(), WithBuylistOnly()}, "leaves nothing to publish"},
		{"half of a plain scraper", magic, "registry_plain", []Option{WithRetailOnly()}, "asked for its retail alone, but does not implement"},
		{"no family", &matcher.Backend{Game: "pokemon"}, "registry_nofamily", nil, "registry_nofamily names no family"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := NewScraper(tc.backend, tc.scraper, tc.opts...)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err = %v, want %q", err, tc.want)
			}
		})
	}
}

func TestNewScraperConfiguresOneHalf(t *testing.T) {
	b := &matcher.Backend{Game: "pokemon"}
	auth := WithAuthenticator(MapAuthenticator{"REGISTRY_TEST_SECRET": "x"})
	cases := []struct {
		name string
		half Option
		want ScraperOptions
	}{
		{"buylist only", WithBuylistOnly(), ScraperOptions{DisableRetail: true}},
		{"retail only", WithRetailOnly(), ScraperOptions{DisableBuylist: true}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			scraper, err := NewScraper(b, "registry_test", auth, tc.half)
			if err != nil {
				t.Fatal(err)
			}
			got, ok := scraper.(*registryScraper)
			if !ok {
				t.Fatalf("got %T", scraper)
			}
			if got.config != tc.want {
				t.Errorf("config = %+v, want %+v", got.config, tc.want)
			}
		})
	}
}

func TestRegisteredListsAGameSortedAndRegisterRefusesTwice(t *testing.T) {
	names := Registered(matcher.GameMagic)
	if !strings.Contains(strings.Join(names, ","), "registry_plain,registry_test") {
		t.Errorf("Registered(Magic) = %v", names)
	}
	for _, name := range Registered(matcher.GamePokemon) {
		if name == "registry_plain" {
			t.Error("registry_plain was registered for Magic alone")
		}
	}
	defer func() {
		if recover() == nil {
			t.Error("registering a name twice for one game did not panic")
		}
	}()
	Register("registry_plain", []matcher.Game{matcher.GameMagic}, func(*matcher.Backend, Options) (Scraper, error) {
		return registryPlain{}, nil
	})
}

func TestAuthenticators(t *testing.T) {
	m := MapAuthenticator{"a": "1", "empty": ""}
	if got, err := m.Secret("a"); err != nil || got != "1" {
		t.Errorf("map secret = %q, %v", got, err)
	}
	if _, err := m.Secret("empty"); !errors.Is(err, ErrMissingSecret) {
		t.Errorf("empty map secret err = %v", err)
	}

	var opts Options
	WithAuthenticator(m).apply(&opts)
	if opts.Authenticator == nil {
		t.Fatal("WithAuthenticator set no authenticator")
	}
	if got, err := opts.Secret("a"); err != nil || got != "1" {
		t.Errorf("options secret = %q, %v", got, err)
	}
	// An authenticator that lacks the secret and no authenticator at all are
	// the same answer to the scraper asking.
	for _, absent := range []Options{{}, {Authenticator: MapAuthenticator{}}} {
		_, err := absent.Secret("REGISTRY_TEST_SECRET")
		if !errors.Is(err, ErrMissingSecret) ||
			!strings.Contains(err.Error(), "REGISTRY_TEST_SECRET") {
			t.Errorf("secret with authenticator %v = %v", absent.Authenticator, err)
		}
	}
}

func TestResourceTypes(t *testing.T) {
	var opts Options
	WithResource("skus", map[int]string{1: "a"}).apply(&opts)
	if got, err := Resource[map[int]string](opts, "skus"); err != nil || got[1] != "a" {
		t.Errorf("typed resource = %v, %v", got, err)
	}
	if got, err := Resource[map[int]string](opts, "absent"); err != nil || got != nil {
		t.Errorf("absent resource = %v, %v", got, err)
	}
	_, err := Resource[[]string](opts, "skus")
	if err == nil || !strings.Contains(err.Error(), "resource skus is a map[int]string, not a []string") {
		t.Errorf("mismatched resource err = %v", err)
	}
}

func TestProxyPool(t *testing.T) {
	pool := func(raw string) Options {
		return Options{Authenticator: MapAuthenticator{"OXYLAB_PROXY_POOL": raw}}
	}
	for raw, want := range map[string]string{
		" user-u:p@dc.example ":    "http://user-u:p@dc.example:8000",
		"socks5://dc.example:1080": "socks5://dc.example:1080",
	} {
		proxy, err := pool(raw).ProxyPool()
		if err != nil || proxy.String() != want {
			t.Errorf("%q gave %v, %v; want %s", raw, proxy, err, want)
		}
	}
	for _, unset := range []Options{{}, pool(""), pool(" ")} {
		proxy, err := unset.ProxyPool()
		if err != nil || proxy != nil {
			t.Errorf("no proxy gave %v, %v", proxy, err)
		}
	}
	for _, raw := range []string{"ftp://u:secret@dc.example", "http://u:secret@", "http://u:secret@dc.example:80%zz"} {
		_, err := pool(raw).ProxyPool()
		if err == nil || strings.Contains(err.Error(), "secret") {
			t.Errorf("%q gave %v, want a refusal without the password", raw, err)
		}
	}
}
