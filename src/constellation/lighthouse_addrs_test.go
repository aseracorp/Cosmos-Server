package constellation

// Tests for lighthouse address freshness.
//
// The scenario these protect: the nebula lighthouse is a VPS whose public
// address is reassigned most days, and nebula resolves the names it dials once,
// at tunnel start. The OpenWrt watchdog that patched over this restarted the
// whole Cosmos server on every change — twice for a single DNS blip, because it
// recorded the empty answer as a new address — and silently, because its logging
// was set to a level that suppressed its own log calls.

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// resetLighthouseState puts the package-level bookkeeping back to a cold start.
// Tests share it, so each one begins here; they must not run in parallel.
func resetLighthouseState(t *testing.T) {
	t.Helper()
	lighthouseMux.Lock()
	lighthouseAddresses = map[string]string{}
	lighthousePending = map[string]lhCandidate{}
	lighthouseLastBuild = time.Time{}
	lighthouseWatcherOn.Store(false)
	lighthouseMux.Unlock()
}

// --- lighthouseHosts ---

// A real nebula-temp.yml from the field: the private VPN IP under
// lighthouse.hosts, the public FQDN under static_host_map. Nebula dials both,
// so every name has to be watched; IPs need no watching.
const nebulaRealWorld = `lighthouse:
  am_lighthouse: false
  hosts:
  - 192.168.201.1
  interval: 10
static_host_map:
  192.168.201.1:
  - 192.168.10.216:4242
  - vpn.asera.joerg-teichmann.de:4242
  192.168.201.2: []
  192.168.201.3: []
`

func writeTempYML(t *testing.T, body string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "nebula-temp.yml")
	if err := os.WriteFile(p, []byte(body), 0600); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestLighthouseHostsFieldFile(t *testing.T) {
	got, err := lighthouseHosts(writeTempYML(t, nebulaRealWorld))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(got, ",") != "vpn.asera.joerg-teichmann.de" {
		t.Errorf("lighthouseHosts() = %v, want [vpn.asera.joerg-teichmann.de] — the FQDN is the entry that goes stale; private IPs are dialed directly", got)
	}
}

func TestLighthouseHostsSortedStableAcrossPasses(t *testing.T) {
	body := `lighthouse:
  am_lighthouse: false
  hosts:
  - b.example.com
  - a.example.com
static_host_map:
  192.168.201.1:
  - z.example.com:4242
  - y.example.com:4242
`
	p := writeTempYML(t, body)
	first, err := lighthouseHosts(p)
	if err != nil {
		t.Fatal(err)
	}
	want := "a.example.com,b.example.com,y.example.com,z.example.com"
	if strings.Join(first, ",") != want {
		t.Errorf("lighthouseHosts() = %v, want %s (the YAML map order is random and the list is compared across passes)", first, want)
	}
	for i := 0; i < 30; i++ {
		again, err := lighthouseHosts(p)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Join(again, ",") != strings.Join(first, ",") {
			t.Fatalf("pass %d = %v, earlier %v — unstable", i, again, first)
		}
	}
}

func TestLighthouseHostsSkipsIPv6Literal(t *testing.T) {
	got, err := lighthouseHosts(writeTempYML(t, `lighthouse:
  am_lighthouse: false
  hosts:
  - "[2a01:59f:90cb:4fea::1]:4242"
  - 192.168.201.1
static_host_map: {}
`))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 0 {
		t.Errorf("lighthouseHosts() = %v, want none (bracketed IPv6 and IPv4 are addresses, not names to watch)", got)
	}
}

func TestLighthouseHostsEmptyFile(t *testing.T) {
	got, err := lighthouseHosts(writeTempYML(t, "lighthouse:\n  am_lighthouse: false\nstatic_host_map: {}\n"))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 0 {
		t.Errorf("lighthouseHosts() = %v, want none", got)
	}
}

func TestLighthouseHostsMissingFileIsAnError(t *testing.T) {
	if _, err := lighthouseHosts(filepath.Join(t.TempDir(), "absent.yml")); err == nil {
		t.Error("want an error for a missing nebula-temp.yml (the first export has not run), got nil")
	}
}

func TestLighthouseHostsMalformedYAMLIsAnError(t *testing.T) {
	if _, err := lighthouseHosts(writeTempYML(t, "lighthouse: [this, is, not, a, mapping")); err == nil {
		t.Error("want an error for malformed YAML, got nil")
	}
}

// --- lhHost ---

func TestLHHost(t *testing.T) {
	cases := []struct{ in, want string }{
		{"vpn.example.com:4242", "vpn.example.com"},
		{"vpn.example.com", "vpn.example.com"},
		{"[2a01:59f::1]:4242", "2a01:59f::1"},
		{"2a01:59f::1", "2a01:59f::1"},
		{"  192.168.68.53:4242  ", "192.168.68.53"},
		{"", ""},
	}
	for _, c := range cases {
		if got := lhHost(c.in); got != c.want {
			t.Errorf("lhHost(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

// --- isDialableAddress ---

func TestIsDialableAddress(t *testing.T) {
	// Observed in the live static_host_map of the constellation, see ASERACORP.md.
	bad := []string{
		"192.0.0.2",          // IETF Protocol Assignments: every stack discards it
		"192.0.0.6",          // idem — both were in the map for months
		"127.0.0.1",          // loopback: not a peer's address
		"localhost",
		"0.0.0.0",
		"::1",
		"224.0.0.1",           // multicast
		"ff02::1",             // IPv6 multicast
		"169.254.5.5",         // link-local
		"fe80::e65f:1ff:fe0f:362a",
		"fd74:6572:6d6e:7573:c:bdef:543f:37ca", // ULA: not routable off its site
		"fdf7:2a37:e8c0::1",
		"",
	}
	for _, a := range bad {
		if _, ok := isDialableAddress(a); ok {
			t.Errorf("isDialableAddress(%q) = usable, want unusable", a)
		}
	}

	good := []string{
		"5.63.45.136",        // the lighthouse's public address
		"80.187.102.104",     // CGNAT public: inbound is blocked, the peer can still be reached outbound
		"100.104.84.133",     // tailnet (100.64/10)
		"192.168.68.53",      // LAN: peers on one LAN handshake directly (observed in nebula.log)
		"192.168.201.1",      // nebula VPN
		"10.0.0.5",
		"2a01:59f:90cb:4fea::1", // global IPv6
		"vpn.asera.joerg-teichmann.de", // a name is resolved at dial time
		"[2a01:59f::1]:4242",
	}
	for _, a := range good {
		if _, ok := isDialableAddress(a); !ok {
			t.Errorf("isDialableAddress(%q) = unusable, want usable", a)
		}
	}
}

// --- sanitizeAddressList ---

func TestSanitizeAddressListDropsTheUnreachable(t *testing.T) {
	// A device that reported exactly what the field carried in production.
	in := "192.0.0.2,192.0.0.6,80.187.102.104,fd74:6572:6d6e:7573::c,127.0.0.1,vpn.schlossborn.example.com"
	got, dropped := sanitizeAddressList(in)
	if got != "80.187.102.104,vpn.schlossborn.example.com" {
		t.Errorf("sanitizeAddressList() kept %q, want the public address and the hostname only", got)
	}
	if strings.Join(dropped, ",") != "192.0.0.2,192.0.0.6,fd74:6572:6d6e:7573::c,127.0.0.1" {
		t.Errorf("sanitizeAddressList() dropped %v, want the four unreachable entries named in order", dropped)
	}
}

func TestSanitizeAddressListAllGoodIsUntouched(t *testing.T) {
	in := " 5.63.45.136 , vpn.example.com ,"
	got, dropped := sanitizeAddressList(in)
	if got != "5.63.45.136,vpn.example.com" {
		t.Errorf("sanitizeAddressList() = %q, want trimmed entries kept in order", got)
	}
	if len(dropped) != 0 {
		t.Errorf("sanitizeAddressList() dropped %v, want nothing dropped", dropped)
	}
}

func TestSanitizeAddressListEmpty(t *testing.T) {
	for _, in := range []string{"", "   ", ",,,"} {
		got, dropped := sanitizeAddressList(in)
		if got != "" || len(dropped) != 0 {
			t.Errorf("sanitizeAddressList(%q) = (%q,%v), want (\"\",nil)", in, got, dropped)
		}
	}
}

func TestSanitizeAddressListEverythingUnreachable(t *testing.T) {
	got, dropped := sanitizeAddressList("192.0.0.2,127.0.0.1")
	if got != "" {
		t.Errorf("sanitizeAddressList() = %q, want empty", got)
	}
	if len(dropped) != 2 {
		t.Errorf("sanitizeAddressList() dropped %v, want both", dropped)
	}
}

// --- the decision rules ---

// scriptedResolver answers each pass from a prepared list, per name. "" models a
// DNS lookup that returned nothing — the case that cost the shipped watchdog two
// full Cosmos restarts per hiccup.
type scriptedResolver struct {
	t     *testing.T
	passes []map[string]string
	n     int
}

func (s *scriptedResolver) resolve(name string) string {
	return s.passes[s.n][name]
}

// advance moves to the next pass.
func (s *scriptedResolver) advance() {
	s.n++
	if s.n > len(s.passes) {
		s.t.Fatalf("resolver ran out of scripted passes (used %d of %d)", s.n, len(s.passes))
	}
}

func (s *scriptedResolver) run(names []string) bool {
	defer s.advance()
	return passLighthouseAddresses(s.resolve, names)
}

func passes(list ...map[string]string) []map[string]string { return list }

// The daily move: one sighting is not a change, the second is.
func TestDailyMoveRestartsOnSecondSighting(t *testing.T) {
	resetLighthouseState(t)
	names := []string{"vpn.asera.example.com"}
	r := &scriptedResolver{t: t, passes: passes(
		map[string]string{names[0]: "5.63.45.136"}, // adopted, tunnel built with it
		map[string]string{names[0]: "45.130.92.222"}, // moved, seen once: not yet
		map[string]string{names[0]: "45.130.92.222"}, // same again: rebuild
	)}
	if r.run(names) {
		t.Error("pass 1 (first sight) must not rebuild")
	}
	if r.run(names) {
		t.Error("pass 2: a single sighting must not rebuild — a name served from a pool would restart the tunnel every other cycle")
	}
	if !r.run(names) {
		t.Error("pass 3: a confirmed move must rebuild, this is the whole point")
	}
}

// The bug that caused the outage: an empty answer is a resolver that failed.
func TestDNSBlipIsNotAMove(t *testing.T) {
	resetLighthouseState(t)
	names := []string{"vpn.asera.example.com"}
	r := &scriptedResolver{t: t, passes: passes(
		map[string]string{names[0]: "5.63.45.136"},
		map[string]string{names[0]: ""}, // blip
		map[string]string{names[0]: ""}, // blip again
		map[string]string{names[0]: "5.63.45.136"}, // back
	)}
	for i := 0; i < 4; i++ {
		if r.run(names) {
			t.Fatalf("pass %d: a lookup that answered nothing must not rebuild the tunnel", i+1)
		}
	}
	if lighthouseAddresses[names[0]] != "5.63.45.136" {
		t.Errorf("address book = %q, want 5.63.45.136 kept across the blips", lighthouseAddresses[names[0]])
	}
}

// The shipped watchdog restarted Cosmos every other pass on a name served from a
// pool. Rebuilds are rate limited, so the worst case is one.
func TestFlappingNameCannotDriveARebuildLoop(t *testing.T) {
	resetLighthouseState(t)
	names := []string{"vpn.example.com"}
	r := &scriptedResolver{t: t, passes: passes(
		map[string]string{names[0]: "A"},
		map[string]string{names[0]: "B"},
		map[string]string{names[0]: "A"},
		map[string]string{names[0]: "B"},
		map[string]string{names[0]: "A"},
		map[string]string{names[0]: "B"},
	)}
	rebuilds := 0
	for i := 0; i < 6; i++ {
		if r.run(names) {
			rebuilds++
		}
	}
	if rebuilds != 0 {
		t.Errorf("flapping A/B/A/B with no rebuild history produced %d rebuilds, want 0 (nothing is ever confirmed)", rebuilds)
	}
}

// With a rebuild in the history, a flap must cost at most one rebuild: the gap
// blocks the second, and the candidate is not committed, so it cannot queue up.
func TestFlapAfterARebuildCostsOneRebuild(t *testing.T) {
	resetLighthouseState(t)
	names := []string{"vpn.example.com"}
	lighthouseMux.Lock()
	lighthouseAddresses[names[0]] = "A"
	lighthouseLastBuild = time.Now() // a rebuild just happened
	lighthouseMux.Unlock()

	r := &scriptedResolver{t: t, passes: passes(
		map[string]string{names[0]: "B"},
		map[string]string{names[0]: "B"}, // confirmed, but inside the gap
		map[string]string{names[0]: "A"},
		map[string]string{names[0]: "B"},
		map[string]string{names[0]: "B"},
	)}
	rebuilds := 0
	for i := 0; i < 5; i++ {
		if r.run(names) {
			rebuilds++
		}
	}
	if rebuilds > 1 {
		t.Errorf("flapping name caused %d rebuilds, want at most 1", rebuilds)
	}
}

// The gap expiring lets a genuinely settled move through — the rate limit is a
// brake, not a lockout.
func TestMoveAfterTheGapSettlesRebuilds(t *testing.T) {
	resetLighthouseState(t)
	names := []string{"vpn.example.com"}
	lighthouseMux.Lock()
	lighthouseAddresses[names[0]] = "A"
	lighthouseLastBuild = time.Now().Add(-lighthouseRebuildGap - time.Minute)
	lighthouseMux.Unlock()

	r := &scriptedResolver{t: t, passes: passes(
		map[string]string{names[0]: "B"},
		map[string]string{names[0]: "B"},
	)}
	r.run(names)
	if !r.run(names) {
		t.Error("a confirmed move, with the last rebuild outside the gap, must rebuild")
	}
	if lighthouseAddresses[names[0]] != "B" {
		t.Errorf("address book = %q, want B committed", lighthouseAddresses[names[0]])
	}
}

// A Cosmos start must not read as the lighthouse moving.
func TestFirstSightingAdoptsWithoutRebuild(t *testing.T) {
	resetLighthouseState(t)
	names := []string{"vpn.example.com"}
	if passLighthouseAddresses(func(string) string { return "5.63.45.136" }, names) {
		t.Error("first sighting adopted an address and must not rebuild")
	}
	if lighthouseAddresses[names[0]] != "5.63.45.136" {
		t.Errorf("address book = %q, want the first answer adopted", lighthouseAddresses[names[0]])
	}
}

// Two lighthouse names, one flapping, one genuinely moving: the flapper must not
// hide the real move, and the real move must not be blocked by it.
func TestIndependentNamesTrackIndependently(t *testing.T) {
	resetLighthouseState(t)
	names := []string{"a.example.com", "b.example.com"}
	r := &scriptedResolver{t: t, passes: passes(
		map[string]string{"a.example.com": "A1", "b.example.com": "B1"},
		map[string]string{"a.example.com": "A2", "b.example.com": "B1"}, // a moved, once
		map[string]string{"a.example.com": "A1", "b.example.com": "B2"}, // a back, b moved once
		map[string]string{"a.example.com": "A2", "b.example.com": "B2"}, // a once again, b confirmed
	)}
	for i := 0; i < 3; i++ {
		if r.run(names) {
			t.Fatalf("pass %d: nothing confirmed yet", i+1)
		}
	}
	if !r.run(names) {
		t.Error("b's confirmed move must rebuild even while a is flapping")
	}
	if lighthouseAddresses["b.example.com"] != "B2" {
		t.Errorf("b = %q, want B2", lighthouseAddresses["b.example.com"])
	}
	if lighthouseAddresses["a.example.com"] != "A1" {
		t.Errorf("a = %q, want the adopted A1 — a's sightings must not be committed", lighthouseAddresses["a.example.com"])
	}
}

// An empty name list is the pre-export state: no work, no rebuild.
func TestPassWithNoNames(t *testing.T) {
	resetLighthouseState(t)
	called := false
	if passLighthouseAddresses(func(string) string { called = true; return "1.2.3.4" }, nil) {
		t.Error("no names must mean no rebuild")
	}
	if called {
		t.Error("resolver must not be called with no names")
	}
}
