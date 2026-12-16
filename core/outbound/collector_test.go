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

// ADR 0087: the client handed to a library is the guard, not a way around it.
func TestTheHandedClientIsGuarded(t *testing.T) {
	hits := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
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
	post := func(p Policy, address string) (*http.Response, error) {
		req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, address, strings.NewReader("spans"))
		if err != nil {
			t.Fatal(err)
		}
		return New(Traces(p)).HTTPClient().Do(req)
	}
	loopback := []netip.Prefix{netip.MustParsePrefix("127.0.0.0/8")}
	for name, tc := range map[string]struct {
		policy Policy
		want   error
	}{
		"the strict policy refuses the port": {Policy{}, ErrPolicy},
		"and the loopback address":           {Policy{Ports: []int{port}}, ErrBlocked},
		"a host off the operator's list":     {Policy{Ports: []int{port}, Networks: loopback, Hosts: []string{"collector.example"}}, ErrPolicy},
	} {
		res, err := post(tc.policy, server.URL)
		if res != nil {
			_ = res.Body.Close()
		}
		if !errors.Is(err, tc.want) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if hits != 0 {
		t.Fatalf("%d requests left", hits)
	}
	allowed := Policy{Ports: []int{port}, Networks: loopback}
	res, err := post(allowed, server.URL)
	if err != nil {
		t.Fatal(err)
	}
	body, err := io.ReadAll(res.Body)
	_ = res.Body.Close()
	if err != nil || len(body) != 64<<10 {
		t.Errorf("read %d bytes, %v", len(body), err)
	}
	if res, err = post(allowed, server.URL+"/moved"); err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()
	if res.StatusCode != http.StatusTemporaryRedirect || hits != 2 {
		t.Errorf("the redirect was followed: %d, %d requests", res.StatusCode, hits)
	}
}
