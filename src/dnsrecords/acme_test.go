package dnsrecords

import (
	"errors"
	"testing"

	"github.com/libdns/libdns"

	"github.com/azukaar/cosmos-server/src/utils"
)

// the way the certificates call it: the zone, and every zone of the server
func sweep(zones []utils.DNSZoneConfig, i int) {
	SweepStaleACMETXTs(zones[i], zones)
}

func txtRecord(name string, value string) libdns.Record {
	return libdns.TXT{Name: name, TTL: testTTL, Text: value}
}

// lego never writes a wildcard as a label
func TestACMEChallengeHost(t *testing.T) {
	cases := []struct {
		name string
		want string
	}{
		{"_acme-challenge", "example.com"},
		{"_acme-challenge.app", "app.example.com"},
		{"_acme-challenge.a.b", "a.b.example.com"},
		{"_acme-challenge.cluster", "cluster.example.com"},
		{"_acme-challenge.", "example.com"}, // absolute name of the provider apex
		{"_acme-challenge.*", ""},
		{"_acme-challenge.app.*", ""},
		{"_acme-challengeX.app", ""},
		{"app._acme-challenge", ""},
		{"@", ""},
		{"_cosmos-owner.app", ""},
	}
	for _, c := range cases {
		if got := acmeChallengeHost(c.name, "example.com"); got != c.want {
			t.Errorf("acmeChallengeHost(%q) = %q, want %q", c.name, got, c.want)
		}
	}
}

// the set of a zone that is not delegated on its own goes, everything else stays
func TestSweepClearsTheZoneInsideAParentZone(t *testing.T) {
	provider := &fakeProvider{zones: map[string][]libdns.Record{"example.com.": {
		txtRecord("_acme-challenge.cluster", "token-old"),
		txtRecord("_acme-challenge.node-1.cluster", "token"),
		txtRecord("_acme-challenge.*.cluster", "token"),
		// not this zone
		txtRecord("_acme-challenge.other", "token"),
		// the apex of the provider domain is the record of its owner
		txtRecord("_acme-challenge", "token-of-the-domain"),
		txtRecord("@", "v=spf1 -all"), txtRecord("_dmarc", "v=DMARC1;p=none"),
		a("cluster", "1.1.1.1"), a("node-1.cluster", "1.1.1.1"),
		a("theirs.cluster", "7.7.7.7"), ownedBy("theirs.cluster", "them"),
		ownedBy("cluster", "me"),
	}}}
	withFakeProvider(t, provider, map[string]string{"cluster.example.com": "example.com"})

	sweep([]utils.DNSZoneConfig{{Zone: "cluster.example.com", DNSChallengeProvider: "fake"}}, 0)

	expect(t, "swept", provider.zones["example.com."],
		"TXT _acme-challenge token-of-the-domain",
		"TXT _acme-challenge.other token",
		"TXT @ v=spf1 -all", "TXT _dmarc v=DMARC1;p=none",
		"A cluster 1.1.1.1", "A node-1.cluster 1.1.1.1",
		"A theirs.cluster 7.7.7.7",
		"TXT _cosmos-owner.theirs.cluster managed by cosmos them",
		"TXT _cosmos-owner.cluster managed by cosmos me",
	)
}

// a nested zone is not cleared by its parent, and its own zone clears it
func TestSweepOnlyTakesTheNamesOfItsZone(t *testing.T) {
	seed := func() map[string][]libdns.Record {
		return map[string][]libdns.Record{"example.com.": {
			txtRecord("_acme-challenge.cluster", "token-parent"),
			txtRecord("_acme-challenge.node-1.cluster", "token-child"),
		}}
	}
	zoneOf := map[string]string{
		"cluster.example.com": "example.com", "node-1.cluster.example.com": "example.com",
	}

	zones := []utils.DNSZoneConfig{
		{Zone: "cluster.example.com", DNSChallengeProvider: "fake"},
		{Zone: "node-1.cluster.example.com", DNSChallengeProvider: "fake"},
	}

	provider := &fakeProvider{zones: seed()}
	withFakeProvider(t, provider, zoneOf)
	sweep(zones, 0)
	expect(t, "the parent zone", provider.zones["example.com."],
		"TXT _acme-challenge.node-1.cluster token-child")

	provider = &fakeProvider{zones: seed()}
	withFakeProvider(t, provider, zoneOf)
	sweep(zones, 1)
	expect(t, "the nested zone", provider.zones["example.com."],
		"TXT _acme-challenge.cluster token-parent")
}

// a domain Cosmos owns outright: its whole ACME namespace is swept
func TestSweepClearsADomainThatIsItsOwnZone(t *testing.T) {
	provider := &fakeProvider{zones: map[string][]libdns.Record{"example.com.": {
		txtRecord("_acme-challenge", "token"),
		txtRecord("_acme-challenge.app", "token"),
		txtRecord("@", "v=spf1 -all"),
		a("app", "1.1.1.1"),
	}}}
	withFakeProvider(t, provider, map[string]string{"example.com": "example.com"})

	sweep([]utils.DNSZoneConfig{{Zone: "example.com", DNSChallengeProvider: "fake"}}, 0)

	expect(t, "swept", provider.zones["example.com."],
		"TXT @ v=spf1 -all", "A app 1.1.1.1")
}

// no provider failure may break the order, and the records stay as they were
func TestSweepIsBestEffort(t *testing.T) {
	// no record API for this provider
	sweep([]utils.DNSZoneConfig{{Zone: "cluster.example.com", DNSChallengeProvider: "nope"}}, 0)

	// the provider zone cannot be looked up
	provider := &fakeProvider{zones: map[string][]libdns.Record{"example.com.": {txtRecord("_acme-challenge.cluster", "token")}}}
	withFakeProvider(t, provider, nil)
	sweep([]utils.DNSZoneConfig{{Zone: "cluster.example.com", DNSChallengeProvider: "fake"}}, 0)
	if len(provider.zones["example.com."]) != 1 {
		t.Error("the records of the zone were touched when its provider zone is unknown")
	}

	// the provider cannot be reached
	provider = &fakeProvider{zones: map[string][]libdns.Record{"example.com.": {txtRecord("_acme-challenge.cluster", "token")}}, err: errors.New("unreachable")}
	withFakeProvider(t, provider, map[string]string{"cluster.example.com": "example.com"})
	sweep([]utils.DNSZoneConfig{{Zone: "cluster.example.com", DNSChallengeProvider: "fake"}}, 0)
	if len(provider.zones["example.com."]) != 1 {
		t.Error("the records of the zone were touched when the provider cannot be reached")
	}
}

// nothing to remove: no write
func TestSweepDoesNotWriteWhenThereIsNothingToRemove(t *testing.T) {
	provider := &fakeProvider{zones: map[string][]libdns.Record{"example.com.": {
		a("cluster", "1.1.1.1"), txtRecord("_dmarc", "v=DMARC1;p=none"),
	}}}
	withFakeProvider(t, provider, map[string]string{"cluster.example.com": "example.com"})

	sweep([]utils.DNSZoneConfig{{Zone: "cluster.example.com", DNSChallengeProvider: "fake"}}, 0)

	if provider.calls != 1 {
		t.Errorf("provider calls = %d, want 1 (the read): the zone has nothing to remove", provider.calls)
	}
}
