package dnsrecords

// lego removes only the ACME TXT values it wrote itself, so an order that fails
// leaves its token at the provider. The next order appends beside it, and Let's
// Encrypt wants the single token it computed:
//
//	403 unauthorized :: Incorrect TXT record "…" (and 1 more) found at …
//
// which fails that order too, and its cleanup does not run either: the zone is
// locked out until the record is deleted by hand. lego's own propagation check
// never sees this, it passes on the first matching value.
//
// A zone that is not delegated on its own writes the challenges of its apex, its
// wildcard and every hostname to one label of the provider zone
// (_acme-challenge.cluster for the zone cluster.example.com inside example.com):
// lego strips the "*" of a wildcard, so apex and wildcard share the name, and a
// zone can only be cleaned as a set. deSEC makes a leftover last an hour, TTL
// 3600 (desec.defaultTTL), and no provider of Cosmos asks for less.

import (
	"context"
	"strconv"
	"strings"
	"time"

	"github.com/libdns/libdns"

	"github.com/azukaar/cosmos-server/src/utils"
)

const acmeChallengeLabel = "_acme-challenge"

// a sweep runs on the way to a certificate, it must not be what delays one
const acmeSweepTimeout = 2 * time.Minute

func init() {
	utils.SweepACMETXTs = SweepStaleACMETXTs
}

// SweepStaleACMETXTs deletes the ACME challenge TXT records of a zone. It runs
// before an order: what the last run left behind is what this one fails on.
//
// zones is every zone of the server. A record belongs to the deepest zone its
// hostname falls under, so a nested zone keeps its records when its parent is
// swept. The apex of the provider zone is never swept, as it cannot be told
// apart from the ACME record the owner of that domain keeps there; a domain
// Cosmos owns outright is its own provider zone, and its whole ACME namespace is
// swept.
//
// Every failure costs a log line and nothing else, and the order that follows is
// no worse off. The caller holds dnsChallengeEnvLock, so no issuance of this
// server is writing in the zone at the same time.
func SweepStaleACMETXTs(zone utils.DNSZoneConfig, zones []utils.DNSZoneConfig) {
	provider, err := New(zone)
	if err != nil {
		return
	}

	providerZone, err := findProviderZone(zone)
	if err != nil {
		utils.Warn("ACME: the DNS zone of " + zone.Zone + " could not be looked up, its old challenge records were left alone: " + err.Error())
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), acmeSweepTimeout)
	defer cancel()

	libdnsZone := providerZone + "."
	records, err := provider.Provider.GetRecords(ctx, libdnsZone)
	if err != nil {
		utils.Warn("ACME: the records of " + providerZone + " could not be read, the old challenge records of " + zone.Zone + " were left alone: " + err.Error())
		return
	}

	self := utils.FindZone(zones, zone.Zone)
	if self == -1 {
		return
	}

	stale := []libdns.Record{}
	for _, record := range records {
		rr := record.RR()
		if rr.Type != "TXT" {
			continue
		}
		name := strings.ToLower(rr.Name)
		if name == "" {
			name = "@"
		}
		if host := acmeChallengeHost(name, providerZone); host != "" && utils.FindZone(zones, host) == self {
			stale = append(stale, record)
		}
	}
	if len(stale) == 0 {
		return
	}

	if _, err := provider.Provider.DeleteRecords(ctx, libdnsZone, stale); err != nil {
		utils.Warn("ACME: the old challenge records of " + providerZone + " could not be removed: " + err.Error())
		return
	}
	utils.Log("ACME: removed " + strconv.Itoa(len(stale)) + " old ACME TXT record(s) of " + zone.Zone + " from " + providerZone)
}

// acmeChallengeHost is the hostname a challenge record of the provider zone
// answers for, fully qualified: _acme-challenge.app in the zone example.com is
// app.example.com, and the bare _acme-challenge is the provider zone itself. ""
// for a record that is not a challenge, and for a spelled-out wildcard label:
// lego hands a wildcard to its provider without the "*", it never writes one.
func acmeChallengeHost(name, providerZone string) string {
	name = strings.TrimSuffix(name, ".")
	if name == acmeChallengeLabel {
		return zoneName(providerZone)
	}
	if !strings.HasPrefix(name, acmeChallengeLabel+".") {
		return ""
	}
	host := strings.TrimPrefix(name, acmeChallengeLabel+".")
	if host == "" || host == "*" || strings.HasSuffix(host, ".*") {
		return ""
	}
	return host + "." + zoneName(providerZone)
}
