package utils

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

// A route whose Host came from a pasted Plex TCP URL ("0.0.0.0:32400") is a
// port wildcard: routerGen.go serves it as {host:[^:]+}:32400 and the socket
// proxy binds 0.0.0.0:32400. The hostname allowlist has to agree, or every
// real hostname reaching that listener through 443 is a 400 while the
// meaningless literal 0.0.0.0 is served.
func TestRouteHostPortWildcard(t *testing.T) {
	for routeHost, want := range map[string]string{
		"0.0.0.0:32400":       "32400", // what the UI writes for a TCP route
		":8603":               "8603",
		"plex.example.com:80": "", // a hostname with a port is not a wildcard
		"0.0.0.0":             "", // an address without a port is not a wildcard
		"plex.example.com":    "",
		"":                    "",
		"0.0.0.0:":            "",
	} {
		port, ok := RouteHostPortWildcard(routeHost)
		if want == "" {
			if ok {
				t.Errorf("RouteHostPortWildcard(%q) claimed a wildcard, port=%q", routeHost, port)
			}
			continue
		}
		if !ok || port != want {
			t.Errorf("RouteHostPortWildcard(%q) = %q, %v; want %q, true", routeHost, port, ok, want)
		}
	}
}

// Ensures the reported symptom: a TCP route does not lock the admin out.
func TestEnsureHostnamePortWildcardRoute(t *testing.T) {
	wildcard := ProxyRouteConfig{
		Name: "Plex TCP", UseHost: true, Host: "0.0.0.0:32400",
		Target: "tcp://Plex:32400", Mode: "SERVAPP",
	}
	withHostnamesConfig(t, "cluster.example.com", []ProxyRouteConfig{wildcard}, nil)
	// an IP in the Host header is only ever accepted on purpose
	denyIPs := func() {
		c := GetMainConfig()
		c.HTTPConfig.AllowHTTPLocalIPAccess = false
		LoadBaseMainConfig(c)
	}
	denyIPs()

	// the hook proxy normally installs; the reject path reports through it
	metrics := PushShieldMetrics
	PushShieldMetrics = func(string) {}
	t.Cleanup(func() { PushShieldMetrics = metrics })

	noop := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusOK) })

	for requestHost, want := range map[string]int{
		// 443 cannot strip the port a docker route mapping added, so a Plex
		// client hitting https://plex.example.com:32400 lands on 443
		"plex.example.com:32400":    http.StatusOK,
		"anything:32400":            http.StatusOK,
		"cluster.example.com":       http.StatusOK,
		"cluster.example.com:32400": http.StatusOK,
		// the wildcard entry has no hostname of its own, so it must not
		// whitelist the literal "0.0.0.0" either
		"0.0.0.0": http.StatusBadRequest,
		// still not a hostname anyone owns
		"attacker.example.net":   http.StatusBadRequest,
		"attacker.example:32401": http.StatusBadRequest,
	} {
		req := httptest.NewRequest("GET", "/cosmos-ui/", nil)
		req.Host = requestHost
		rec := httptest.NewRecorder()
		EnsureHostname(noop).ServeHTTP(rec, req)

		if rec.Code != want {
			t.Errorf("Host %q: got %d, want %d (%s)", requestHost, rec.Code, want, rec.Body.String())
		}
	}
}

// A route that really does own its hostname keeps its port requirement.
func TestEnsureHostnameNamedRouteKeepsPort(t *testing.T) {
	named := ProxyRouteConfig{
		Name: "plex", UseHost: true, Host: "plex.example.com:32400",
		Target: "http://Plex:32400", Mode: "SERVAPP",
	}
	withHostnamesConfig(t, "cluster.example.com", []ProxyRouteConfig{named}, nil)

	metrics := PushShieldMetrics
	PushShieldMetrics = func(string) {}
	t.Cleanup(func() { PushShieldMetrics = metrics })

	noop := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusOK) })

	for requestHost, want := range map[string]int{
		"plex.example.com:32400":  http.StatusOK,
		"other.example.com:32400": http.StatusBadRequest,
	} {
		req := httptest.NewRequest("GET", "/cosmos-ui/", nil)
		req.Host = requestHost
		rec := httptest.NewRecorder()
		EnsureHostname(noop).ServeHTTP(rec, req)

		if rec.Code != want {
			t.Errorf("Host %q: got %d, want %d", requestHost, rec.Code, want)
		}
	}
}
