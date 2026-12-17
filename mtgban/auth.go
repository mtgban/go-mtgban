package mtgban

import (
	"errors"
	"fmt"
	"net"
	"net/url"
	"strings"
)

// ErrMissingSecret is what an Authenticator answers for a secret it does not
// hold, wrapped with the name of the one that is missing.
var ErrMissingSecret = errors.New("missing secret")

// Authenticator hands a scraper the secrets it asks for by name: an API key,
// an app token, a signature. A scraper package names the secrets it needs as
// constants, spelled the way the environment variables that have always
// carried them are, so a caller reading the environment passes them through
// unchanged and a test hands a MapAuthenticator the same names. Where the
// secrets come from is the caller's business: this package reads no
// environment of its own.
type Authenticator interface {
	// Secret returns the named secret. One the authenticator does not hold
	// is an error wrapping ErrMissingSecret, and the scraper asking decides
	// whether it can do without it.
	Secret(name string) (string, error)
}

// MapAuthenticator holds secrets by name, for a test or for a caller that
// read them from a store of its own. An absent or empty entry is missing.
type MapAuthenticator map[string]string

// Secret implements Authenticator.
func (m MapAuthenticator) Secret(name string) (string, error) {
	value := m[name]
	if value == "" {
		return "", fmt.Errorf("%w: %s", ErrMissingSecret, name)
	}
	return value, nil
}

// Secret asks the options' authenticator for a secret the scraper cannot do
// without. Options carrying no authenticator hold nothing, and answer the
// way one lacking the secret does, so a scraper fails the same way whether
// its caller gave no authenticator or one without the secret.
func (o Options) Secret(name string) (string, error) {
	if o.Authenticator == nil {
		return "", fmt.Errorf("%w: %s", ErrMissingSecret, name)
	}
	return o.Authenticator.Secret(name)
}

// rotatingPort is the Oxylabs datacenter port that exits from another IP of
// the pool on every connection.
const rotatingPort = "8000"

// ProxyPool reads the OXYLAB_PROXY_POOL secret, the proxy a scraper sends its
// requests through to leave from many addresses, or nil where it is unset. It
// is one URL, http when it names no scheme and the rotating port when it
// names no port. An error never quotes it, since it holds the password.
func (o Options) ProxyPool() (*url.URL, error) {
	raw, err := o.Secret("OXYLAB_PROXY_POOL")
	if errors.Is(err, ErrMissingSecret) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, nil
	}
	if !strings.Contains(raw, "://") {
		raw = "http://" + raw
	}
	link, err := url.Parse(raw)
	if err != nil || link.Hostname() == "" {
		return nil, errors.New("OXYLAB_PROXY_POOL is not a proxy URL")
	}
	switch link.Scheme {
	case "http", "https", "socks4", "socks5", "socks5h":
	default:
		return nil, fmt.Errorf("OXYLAB_PROXY_POOL: unsupported scheme %q", link.Scheme)
	}
	if link.Port() == "" {
		link.Host = net.JoinHostPort(link.Hostname(), rotatingPort)
	}
	return link, nil
}
