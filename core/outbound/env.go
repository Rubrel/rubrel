package outbound

import (
	"fmt"
	"net/netip"
	"strconv"
	"strings"
	"time"
)

// The environment variables of the operator's policy. They are the only way to widen it.
const (
	// HostsEnv lists the only hosts reached, separated by commas: a name, or *.name.
	HostsEnv = "RUBREL_OUTBOUND_HOSTS"
	// PortsEnv lists the ports allowed, separated by commas, in place of 80 and 443.
	PortsEnv = "RUBREL_OUTBOUND_PORTS"
	// NetworksEnv lists the internal ranges that may be reached, as CIDR blocks separated by commas.
	NetworksEnv = "RUBREL_OUTBOUND_NETWORKS"
)

// PolicyFromEnv reads the operator's policy; unset variables leave the strict default.
func PolicyFromEnv(getenv func(string) string) (Policy, error) {
	var p Policy
	for _, h := range split(getenv(HostsEnv)) {
		p.Hosts = append(p.Hosts, strings.ToLower(h))
	}
	for _, s := range split(getenv(PortsEnv)) {
		port, err := strconv.Atoi(s)
		if err != nil || port < 1 || port > 65535 {
			return Policy{}, fmt.Errorf("%s: %q is not a port", PortsEnv, s)
		}
		p.Ports = append(p.Ports, port)
	}
	for _, s := range split(getenv(NetworksEnv)) {
		prefix, err := netip.ParsePrefix(s)
		if err != nil {
			return Policy{}, fmt.Errorf("%s: %q is not a CIDR block", NetworksEnv, s)
		}
		p.Networks = append(p.Networks, prefix.Masked())
	}
	return p, nil
}

// Webhooks is the policy of a delivery: the operator's, with no redirect followed (a receiver that
// moves says so in its settings), a short wait and an answer that is only looked at.
func Webhooks(operator Policy) Policy {
	operator.MaxRedirects, operator.Timeout, operator.MaxResponse = 0, 10*time.Second, 4<<10
	operator.Purpose = "webhooks"
	return operator
}

// SignIn is the policy of talking to the single sign-on provider the operator names (ADR 0097): the operator's,
// over HTTPS only, with no redirect and a short wait. local allows HTTP too, for a provider on this machine
// that the operator's networks and ports let through.
func SignIn(operator Policy, local bool) Policy {
	operator.Schemes, operator.MaxRedirects, operator.Timeout, operator.MaxResponse = []string{"https"}, 0, 10*time.Second, 512<<10
	if local {
		operator.Schemes = append(operator.Schemes, "http")
	}
	return operator
}

// Embeds is the policy of asking a video's provider for its title (ADR 0102): HTTPS only, no redirect, a
// wait an editor accepts and a small answer. The addresses are fixed in the code.
func Embeds(operator Policy) Policy {
	operator.Schemes, operator.MaxRedirects, operator.Timeout, operator.MaxResponse = []string{"https"}, 0, 4*time.Second, 64<<10
	return operator
}

// Import is the policy of an import (ADR 0084): the operator's, with a few redirects (a site moves to
// its www or HTTPS address, and the guard checks each hop), a longer wait, and an answer read up to
// maxResponse bytes, which the caller sizes for a page of the REST API or for a file.
func Import(operator Policy, maxResponse int64) Policy {
	operator.MaxRedirects, operator.Timeout, operator.MaxResponse = 3, 30*time.Second, maxResponse
	operator.Purpose = "import"
	return operator
}

// AI is the policy of calls to an AI provider (ADR 0098): the operator's, with no redirect (a request
// carries content and a key, which go where the setting says), a long wait, since a model takes its time,
// and an answer of a few megabytes. HTTPS only: the content must not travel in the clear.
func AI(operator Policy) Policy {
	operator.Schemes = []string{"https"}
	operator.MaxRedirects, operator.Timeout, operator.MaxResponse = 0, 90*time.Second, 4<<20
	return operator
}

// LocalAI is the same for a model served on the operator's own network, over plain HTTP: only the
// addresses of RUBREL_OUTBOUND_NETWORKS are reached.
func LocalAI(operator Policy) Policy {
	operator = AI(operator)
	operator.Schemes, operator.OnlyNetworks = []string{"http"}, true
	return operator
}

func split(s string) []string {
	var out []string
	for _, part := range strings.Split(s, ",") {
		if part = strings.TrimSpace(part); part != "" {
			out = append(out, part)
		}
	}
	return out
}

// KeyDirectories is the policy of reading the key directory of an agent that signs its requests (ADR
// 0085): HTTPS only, no redirect, a short wait and a small answer. The address is a stranger's choice,
// so the operator's internal-address rules apply as to every request, and an operator who lists the
// hosts that may be reached limits the agents that can be verified to them.
func KeyDirectories(operator Policy) Policy {
	operator.Schemes, operator.MaxRedirects, operator.Timeout, operator.MaxResponse = []string{"https"}, 0, 3*time.Second, 64<<10
	operator.Purpose = "key_directories"
	return operator
}
