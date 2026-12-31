package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/rubrel/rubrel/core/ai"
	"github.com/rubrel/rubrel/core/outbound"
	"github.com/rubrel/rubrel/core/shared"
)

// Operation of the server (ADR 0083).
const (
	// logFormatEnv is "json" or "text". By default text on a terminal, json anywhere else: a log collector
	// reads json.
	logFormatEnv = "RUBREL_LOG_FORMAT"
	// logLevelEnv is debug, info, warn or error (default info).
	logLevelEnv = "RUBREL_LOG_LEVEL"
	// accessLogEnv is "on" (default) or "off": one structured line per request.
	accessLogEnv = "RUBREL_ACCESS_LOG"
	// drainDelayEnv is how long the instance keeps answering, with /ready at 503, after a stop signal and
	// before it closes its listener: the time a load balancer needs to take it out. Default 0, which is
	// right for one instance; the container image sets 5s.
	drainDelayEnv = "RUBREL_DRAIN_DELAY"
	// shutdownTimeoutEnv is how long requests in flight may take to finish after that (default 30s: an
	// upload of a large file is one).
	shutdownTimeoutEnv = "RUBREL_SHUTDOWN_TIMEOUT"
)

// durationEnv reads an optional duration such as "5s", from zero to ten minutes.
func durationEnv(getenv func(string) string, name string, fallback time.Duration) (time.Duration, error) {
	raw := getenv(name)
	if raw == "" {
		return fallback, nil
	}
	d, err := time.ParseDuration(raw)
	if err != nil || d < 0 || d > 10*time.Minute {
		return 0, fmt.Errorf("%s must be a duration from 0s to 10m, such as 5s, not %q", name, raw)
	}
	return d, nil
}

// listenAddr is where the server listens.
func listenAddr(getenv func(string) string) string {
	if addr := getenv(addrEnv); addr != "" {
		return addr
	}
	return defaultAddr
}

// checkConfig reads the whole configuration the way the server will, without connecting to anything, and
// reports every mistake at once: an operator fixes the environment in one go, not one restart per variable.
// A mistake names its variable and never repeats a value that may be a secret. It is what `rubrel check`
// runs, and what `rubrel serve` runs first.
func checkConfig(getenv func(string) string) error {
	var problems []error
	add := func(err error) {
		if err != nil {
			problems = append(problems, err)
		}
	}
	addr := listenAddr(getenv)
	if _, _, err := net.SplitHostPort(addr); err != nil {
		add(fmt.Errorf("%s must be host:port, such as 0.0.0.0:8080, not %q", addrEnv, addr))
	}
	_, err := openAccess(getenv(unauthenticatedEnv), addr)
	add(err)
	add(checkDatabaseURL(getenv(databaseURLEnv)))
	if raw := getenv(valkeyURLEnv); raw != "" {
		if err := shared.CheckURL(raw); err != nil {
			add(fmt.Errorf("%s: %w", valkeyURLEnv, err))
		}
	}
	_, err = trustedProxies(getenv)
	add(err)
	_, err = readMediaConfig(getenv)
	add(err)
	_, err = searchRate(getenv(searchRateEnv))
	add(err)
	_, _, err = readRetention(getenv)
	add(err)
	_, err = publicAddress(getenv(siteURLEnv))
	add(err)
	add(checkOrigin(webauthnOriginEnv, getenv(webauthnOriginEnv)))
	_, err = totpSealer(getenv)
	add(err)
	_, err = ssoConfig(getenv)
	add(err)
	add(checkRenderer(getenv))
	if mcp := getenv(mcpEnv); mcp != "" && mcp != "on" {
		add(fmt.Errorf("%s must be empty or on, not %q", mcpEnv, mcp))
	}
	_, err = outbound.PolicyFromEnv(getenv)
	add(err)
	if err == nil { // tracing is checked against that policy
		_, err = readTracing(getenv)
		add(err)
	}
	_, err = ai.EnvKeysFrom(getenv)
	add(err)
	add(checkOperation(getenv))
	add(checkMetrics(getenv))
	return errors.Join(problems...)
}

// checkDatabaseURL checks the shape of the URL without echoing it: it holds a password.
func checkDatabaseURL(raw string) error {
	if raw == "" {
		return fmt.Errorf("%s is not set", databaseURLEnv)
	}
	if u, err := url.Parse(raw); err != nil || (u.Scheme != "postgres" && u.Scheme != "postgresql") || u.Host == "" && u.Query().Get("host") == "" {
		return fmt.Errorf("%s must be a PostgreSQL URL such as postgres://user:password@host:5432/rubrel", databaseURLEnv)
	}
	return nil
}

// checkOrigin checks that an optional setting is an origin: a scheme and a host.
func checkOrigin(name, raw string) error {
	if raw == "" {
		return nil
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil || strings.Trim(u.Path, "/") != "" || u.RawQuery != "" {
		return fmt.Errorf("%s must be an origin such as https://cms.example.org, not %q", name, raw)
	}
	return nil
}

// checkRenderer checks the settings of the theme and its renderers.
func checkRenderer(getenv func(string) string) error {
	var problems []error
	for _, name := range []string{processesEnv, queueEnv} {
		_, err := intEnv(getenv, name)
		problems = append(problems, err)
	}
	if engine := getenv(engineEnv); engine != "" && engine != "debug" && engine != "templ" {
		problems = append(problems, fmt.Errorf("%s must be empty, templ, or debug in local development (%s=allow), not %q", engineEnv, unauthenticatedEnv, engine))
	}
	if engine := getenv(engineEnv); engine != "" && getenv(themeDirEnv) == "" {
		problems = append(problems, fmt.Errorf("%s needs %s", engineEnv, themeDirEnv))
	}
	return errors.Join(problems...)
}

// checkOperation checks the settings of logs and shutdown.
func checkOperation(getenv func(string) string) error {
	_, _, err := logSettings(getenv)
	_, drainErr := durationEnv(getenv, drainDelayEnv, 0)
	_, timeoutErr := durationEnv(getenv, shutdownTimeoutEnv, 0)
	var access error
	if v := getenv(accessLogEnv); v != "" && v != "on" && v != "off" {
		access = fmt.Errorf("%s must be on or off, not %q", accessLogEnv, v)
	}
	return errors.Join(err, drainErr, timeoutErr, access)
}

// fileSuffix marks a variable whose value is in a file: RUBREL_DATABASE_URL_FILE=/run/secrets/db, as Docker
// and Kubernetes mount secrets. The variable itself, when set, wins.
const fileSuffix = "_FILE"

// newGetenv reads the environment, with the values that live in files. A file that cannot be read is an
// error that names the variable and the path, never the content.
func newGetenv(environ []string) (func(string) string, error) {
	vars := map[string]string{}
	var files []string
	for _, kv := range environ {
		name, value, _ := strings.Cut(kv, "=")
		if strings.HasPrefix(name, "RUBREL_") && strings.HasSuffix(name, fileSuffix) && value != "" {
			files = append(files, name)
		}
		vars[name] = value
	}
	var problems []error
	for _, name := range files {
		target := strings.TrimSuffix(name, fileSuffix)
		if vars[target] != "" {
			continue
		}
		content, err := os.ReadFile(vars[name])
		if err != nil {
			problems = append(problems, fmt.Errorf("%s: %s cannot be read", name, vars[name]))
			continue
		}
		vars[target] = strings.TrimRight(string(content), "\r\n")
	}
	return func(name string) string { return vars[name] }, errors.Join(problems...)
}

// searchRate reads RUBREL_SEARCH_RATE: searches a minute, 0 for no limit.
func searchRate(raw string) (int, error) {
	if raw == "" {
		return defaultSearchRate, nil
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n < 0 {
		return 0, fmt.Errorf("%s must be a number of searches a minute, 0 for no limit, not %q", searchRateEnv, raw)
	}
	return n, nil
}

// probe is `rubrel health`: the health check of a container, which carries no curl. With "ready" it asks
// whether the instance may be sent requests, otherwise whether it is alive.
func probe(ctx context.Context, args []string, getenv func(string) string) error {
	path := "/health"
	switch {
	case len(args) == 1 && args[0] == "ready":
		path = "/ready"
	case len(args) > 0:
		return errors.New("usage: rubrel health [ready]")
	}
	return outbound.Probe(ctx, listenAddr(getenv), path)
}

// checkCommand is `rubrel check`.
func checkCommand(args []string, getenv func(string) string, stdout io.Writer) error {
	if len(args) > 0 {
		return errors.New("usage: rubrel check")
	}
	if err := checkConfig(getenv); err != nil {
		return fmt.Errorf("the configuration is not valid:\n%w", err)
	}
	_, err := fmt.Fprintln(stdout, "The configuration is valid.")
	return err
}
