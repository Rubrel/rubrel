// Package shared is the connection to Valkey, the store several Rubrel instances share (ADR 0018,
// ADR 0083): rate limits, lockouts and the page cache. Without it each instance keeps its own in memory.
//
// Valkey is infrastructure the operator names in the environment, like the database: its address is
// never chosen by content or by a user, so its connection is not an outgoing request in the sense of
// core/outbound (ADR 0077), and the client library opens it.
package shared

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"time"

	"github.com/valkey-io/valkey-go"
)

// Conn is a connection pool to one Valkey server. It is safe for concurrent use.
type Conn struct {
	// Client is the library's client, for the stores of this module that speak to Valkey.
	Client valkey.Client
}

// Open connects to the server at rawURL (valkey://[user:password@]host:port[/db], or rediss:// for TLS) and
// checks that it answers.
func Open(ctx context.Context, rawURL string) (*Conn, error) {
	if err := CheckURL(rawURL); err != nil {
		return nil, err
	}
	opts, err := valkey.ParseURL(rawURL)
	if err != nil {
		return nil, errURL
	}
	opts.DisableCache = true // the server-assisted client cache would duplicate the page cache in memory
	client, err := valkey.NewClient(opts)
	if err != nil {
		return nil, fmt.Errorf("valkey: cannot connect: %w", err)
	}
	c := &Conn{Client: client}
	if err := c.Ping(ctx); err != nil {
		c.Close()
		return nil, err
	}
	return c, nil
}

// CheckURL tells whether rawURL is one Open accepts, without connecting. The error never repeats the URL,
// which may carry a password.
func CheckURL(rawURL string) error {
	u, err := url.Parse(rawURL)
	if err != nil || (u.Scheme != "valkey" && u.Scheme != "redis" && u.Scheme != "valkeys" && u.Scheme != "rediss") || u.Host == "" {
		return errors.New("must be a URL such as valkey://host:6379 (rediss:// or valkeys:// for TLS)")
	}
	return nil
}

// errURL is what a URL the library refuses is reported as: its own message may repeat a password.
var errURL = errors.New("the URL is not one Valkey can be reached at (valkey://[user:password@]host:port[/db])")

// pingTimeout bounds a health check: a server that does not answer is as good as down.
const pingTimeout = 2 * time.Second

// Ping asks the server to answer.
func (c *Conn) Ping(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, pingTimeout)
	defer cancel()
	if err := c.Client.Do(ctx, c.Client.B().Ping().Build()).Error(); err != nil {
		return fmt.Errorf("valkey: %w", err)
	}
	return nil
}

// Close releases the connections.
func (c *Conn) Close() { c.Client.Close() }
