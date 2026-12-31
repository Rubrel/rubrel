package outbound

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"testing"
)

// answering is a server with a long answer and a redirect, and the port it listens on.
func answering(t *testing.T) (*httptest.Server, int, *int) {
	hits := new(int)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		*hits++
		if r.URL.Path == "/moved" {
			http.Redirect(w, r, "/elsewhere", http.StatusTemporaryRedirect)
			return
		}
		_, _ = io.WriteString(w, strings.Repeat("a", 100<<10))
	}))
	t.Cleanup(server.Close)
	u, err := url.Parse(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	port, err := strconv.Atoi(u.Port())
	if err != nil {
		t.Fatal(err)
	}
	return server, port, hits
}

// post sends through the client that a library would be given, and reads what it gets.
func post(t *testing.T, p Policy, address string) (status, read int, err error) {
	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, address, strings.NewReader("spans"))
	if err != nil {
		t.Fatal(err)
	}
	res, err := New(Traces(p)).HTTPClient().Do(req)
	if err != nil {
		return 0, 0, err
	}
	defer func() { _ = res.Body.Close() }()
	body, err := io.ReadAll(res.Body)
	return res.StatusCode, len(body), err
}

var loopbackNetworks = []netip.Prefix{netip.MustParsePrefix("127.0.0.0/8")}

// ADR 0087: the client handed to a library is the guard, not a way around it.
func TestTheHandedClientIsGuarded(t *testing.T) {
	server, port, hits := answering(t)
	for name, tc := range map[string]struct {
		policy Policy
		want   error
	}{
		"the strict policy refuses the port": {Policy{}, ErrPolicy},
		"and the loopback address":           {Policy{Ports: []int{port}}, ErrBlocked},
		"a host off the operator's list":     {Policy{Ports: []int{port}, Networks: loopbackNetworks, Hosts: []string{"collector.example"}}, ErrPolicy},
	} {
		if _, _, err := post(t, tc.policy, server.URL); !errors.Is(err, tc.want) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if *hits != 0 {
		t.Fatalf("%d requests left", *hits)
	}
}

func TestTheHandedClientCutsTheAnswerAndFollowsNoRedirect(t *testing.T) {
	server, port, hits := answering(t)
	allowed := Policy{Ports: []int{port}, Networks: loopbackNetworks}
	if _, read, err := post(t, allowed, server.URL); err != nil || read != 64<<10 {
		t.Errorf("read %d bytes, %v", read, err)
	}
	status, _, err := post(t, allowed, server.URL+"/moved")
	if err != nil || status != http.StatusTemporaryRedirect || *hits != 2 {
		t.Errorf("the redirect was followed: %d, %v, %d requests", status, err, *hits)
	}
}

// ADR 0098: a model's content travels over HTTPS, or over plain HTTP on the operator's own network.
func TestAIPolicies(t *testing.T) {
	server, port, hits := answering(t)
	operator := Policy{Ports: []int{443, port}}
	for name, c := range map[string]struct {
		policy  Policy
		address string
		want    error
	}{
		"plain HTTP to anywhere":        {AI(operator), "http://a.example", ErrPolicy},
		"HTTPS where HTTP is meant":     {LocalAI(operator), "https://a.example", ErrPolicy},
		"HTTP without a network":        {LocalAI(operator), server.URL, ErrPolicy},
		"HTTP to a public address":      {LocalAI(Policy{Ports: []int{port}, Networks: loopbackNetworks}), "http://1.1.1.1:" + strconv.Itoa(port), ErrPolicy},
		"HTTP to another private range": {LocalAI(Policy{Ports: []int{port}, Networks: loopbackNetworks}), "http://10.0.0.1:" + strconv.Itoa(port), ErrBlocked},
		"HTTP on the operator's own":    {LocalAI(Policy{Ports: []int{port}, Networks: loopbackNetworks}), server.URL, nil},
	} {
		if _, err := New(c.policy).Do(t.Context(), Request{URL: c.address}); !errors.Is(err, c.want) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if *hits != 1 {
		t.Errorf("%d requests left", *hits)
	}
}
