package dnsrecords

import (
	"reflect"
	"testing"

	"github.com/libdns/libdns"

	"github.com/azukaar/cosmos-server/src/utils"
)

// A pinned name is published at the pinned addresses alone: the address the
// cluster view derived for it (its public IP) is dropped, so the name answers
// where the LAN visitors can reach it.
func TestApplyPinsReplaces(t *testing.T) {
	zone := utils.DNSZoneConfig{
		Zone:          "example.com",
		ManageRecords: true,
		AddressPins:   map[string][]string{"home.example.com": {"192.168.1.50"}},
	}
	desired := Desired{"home.example.com": {"203.0.113.9"}, "other.example.com": {"203.0.113.9"}}
	applyPins(desired, []utils.DNSZoneConfig{zone}, 0)

	if want := []string{"192.168.1.50"}; !reflect.DeepEqual(desired["home.example.com"], want) {
		t.Errorf("home = %v, want %v", desired["home.example.com"], want)
	}
	if want := []string{"203.0.113.9"}; !reflect.DeepEqual(desired["other.example.com"], want) {
		t.Errorf("other = %v, want it untouched", desired["other.example.com"])
	}
}

// The zone name itself ("@"), the wildcard ("*"), upper case spellings, and two
// pins naming the same host — which answer at all of them, in config order.
func TestApplyPinsNames(t *testing.T) {
	zone := utils.DNSZoneConfig{
		Zone:        "example.com",
		AddressPins: map[string][]string{"@": {"10.0.0.1"}, "*": {"10.0.0.2"}, "Example.COM": {"10.0.0.3"}},
	}
	desired := Desired{"example.com": {"1.1.1.1"}, "*.example.com": {"2.2.2.2"}}
	applyPins(desired, []utils.DNSZoneConfig{zone}, 0)

	if want := []string{"10.0.0.2"}; !reflect.DeepEqual(desired["*.example.com"], want) {
		t.Errorf("wildcard = %v, want %v", desired["*.example.com"], want)
	}
	// "@" and "Example.COM" name one host, so both of their addresses answer
	if !reflect.DeepEqual(sorted(desired["example.com"]), []string{"10.0.0.1", "10.0.0.3"}) {
		t.Errorf("apex = %v, want both pins, sorted %v", desired["example.com"], sorted(desired["example.com"]))
	}
}

// Pins are scoped to their zone: a name owned by a more specific zone is left
// to that zone, and a pin naming a foreign domain is ignored.
func TestApplyPinsScoping(t *testing.T) {
	zones := []utils.DNSZoneConfig{
		{Zone: "example.com", AddressPins: map[string][]string{
			"x.lab.example.com":   {"10.0.0.1"},
			"elsewhere.other.org": {"10.0.0.2"},
			"app.example.com":     {"10.0.0.3"},
		}},
		{Zone: "lab.example.com"},
	}
	desired := Desired{"x.lab.example.com": {"1.1.1.1"}, "elsewhere.other.org": {"2.2.2.2"}, "app.example.com": {"3.3.3.3"}}
	applyPins(desired, zones, 0)

	if want := []string{"1.1.1.1"}; !reflect.DeepEqual(desired["x.lab.example.com"], want) {
		t.Errorf("sub-zone name = %v, want it left to its own zone", desired["x.lab.example.com"])
	}
	if want := []string{"2.2.2.2"}; !reflect.DeepEqual(desired["elsewhere.other.org"], want) {
		t.Errorf("foreign name = %v, want it untouched", desired["elsewhere.other.org"])
	}
	if want := []string{"10.0.0.3"}; !reflect.DeepEqual(desired["app.example.com"], want) {
		t.Errorf("own name = %v, want the pin", desired["app.example.com"])
	}
}

// Addresses that are not IPs never reach the provider; a pin of nothing usable
// keeps what was derived, so a typo cannot empty a record set.
func TestApplyPinsGarbage(t *testing.T) {
	zone := utils.DNSZoneConfig{Zone: "example.com", AddressPins: map[string][]string{
		"one.example.com":   {"not-an-ip", "10.0.0.1"},
		"two.example.com":   {"999.1.1.1"},
		"three.example.com": {""},
	}}
	desired := Desired{"one.example.com": {"1.1.1.1"}, "two.example.com": {"2.2.2.2"}, "three.example.com": {"3.3.3.3"}}
	applyPins(desired, []utils.DNSZoneConfig{zone}, 0)

	if want := []string{"10.0.0.1"}; !reflect.DeepEqual(desired["one.example.com"], want) {
		t.Errorf("one = %v, want the valid pin only", desired["one.example.com"])
	}
	for _, name := range []string{"two.example.com", "three.example.com"} {
		if len(desired[name]) != 1 {
			t.Errorf("%s = %v, want the derived address kept", name, desired[name])
		}
	}
}

// A pin goes through BuildDesired, and stops at its own zone.
func TestBuildDesiredPins(t *testing.T) {
	zones := []utils.DNSZoneConfig{
		{Zone: "example.com", ManageRecords: true, WildcardRecord: true, AddressPins: map[string][]string{"home.example.com": {"192.168.1.50"}}},
		{Zone: "lab.example.com", ManageRecords: true},
	}
	hosts := map[string][]string{
		"home.example.com":  {"192.168.1.50", "203.0.113.9"},
		"other.example.com": {"203.0.113.9"},
	}
	got := BuildDesired(zones, 0, hosts, []string{"203.0.113.9"})
	// other.example.com answers at the wildcard's addresses, so it needs no record
	want := Desired{
		"*.example.com":    {"203.0.113.9"},
		"home.example.com": {"192.168.1.50"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("example.com = %v, want %v", got, want)
	}

	got = BuildDesired(zones, 1, hosts, []string{"203.0.113.9"})
	if len(got) != 0 {
		t.Errorf("lab.example.com = %v, want nothing: the hosts are not its own", got)
	}
}

// The real pipeline, in the order Reconcile runs it: BuildDesired (pins) ->
// LimitWithdrawals -> applyPins. Slowing withdrawals down must not keep a public
// address on a pinned name, and the public addresses the name used to point at
// are taken out while the pin goes in — the set is never empty in between.
func TestPinsThroughWithdrawalLimit(t *testing.T) {
	actual := []libdns.Record{a("home", "203.0.113.9"), a("home", "203.0.113.10")}
	zones := []utils.DNSZoneConfig{{Zone: "example.com", ManageRecords: true, AddressPins: map[string][]string{"home.example.com": {"192.168.1.50"}}}}

	desired := BuildDesired(zones, 0, map[string][]string{"home.example.com": {"203.0.113.9"}}, nil)
	desired = LimitWithdrawals(desired, "example.com", actual)
	if len(desired["home.example.com"]) < 2 {
		t.Fatalf("home = %v, want the limiter to keep an old address for this pass", desired["home.example.com"])
	}
	applyPins(desired, zones, 0)
	if want := []string{"192.168.1.50"}; !reflect.DeepEqual(desired["home.example.com"], want) {
		t.Fatalf("home = %v, want the pin alone", desired["home.example.com"])
	}

	changes := Plan("example.com", desired, actual, DefaultTTL, true, "owner")
	withdrew := map[string]bool{}
	for _, r := range changes.Withdraw {
		withdrew[r.RR().Data] = true
	}
	if !withdrew["203.0.113.9"] || !withdrew["203.0.113.10"] {
		t.Errorf("withdrew %v, want both public addresses taken out", withdrew)
	}
	appended := []string{}
	for _, r := range changes.Append {
		if r.RR().Type == "A" {
			appended = append(appended, r.RR().Data)
		}
	}
	if len(appended) != 1 || appended[0] != "192.168.1.50" {
		t.Errorf("appended %v, want the pin added", appended)
	}
}
