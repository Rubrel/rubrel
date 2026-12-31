package outbound

import (
	"io"
	"net/http"
	"time"
)

// Traces is the policy of exporting traces to the collector the operator names (ADR 0087): the
// operator's, with no redirect followed (spans are sent where the setting says), a short wait and an
// answer that is only looked at. Nothing is widened: a collector on an internal network or on another
// port than 80 and 443 needs RUBREL_OUTBOUND_NETWORKS or RUBREL_OUTBOUND_PORTS to allow it.
func Traces(operator Policy) Policy {
	operator.MaxRedirects, operator.Timeout, operator.MaxResponse = 0, 10*time.Second, 64<<10
	operator.Purpose = "traces"
	return operator
}

// HTTPClient gives the guard to a library that sends its requests with an *http.Client of the standard
// library. Every request is checked like one of Do (form, scheme, port, host, and the address connected
// to), no redirect beyond the policy's is followed, and the answer is cut at its limit.
func (c *Client) HTTPClient() *http.Client {
	return &http.Client{Transport: guarded{c}, Timeout: c.policy.Timeout, CheckRedirect: c.checkRedirect}
}

type guarded struct{ client *Client }

func (g guarded) RoundTrip(req *http.Request) (*http.Response, error) {
	if err := g.client.checkURL(req.URL); err != nil {
		if req.Body != nil {
			_ = req.Body.Close() // a RoundTripper closes the body, sent or not
		}
		return nil, err
	}
	res, err := g.client.http.Transport.RoundTrip(req)
	if err != nil {
		return nil, err
	}
	res.Body = struct {
		io.Reader
		io.Closer
	}{io.LimitReader(res.Body, g.client.policy.MaxResponse), res.Body}
	return res, nil
}
