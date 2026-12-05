package constellation

// Lighthouse address freshness.
//
// Nebula reaches its lighthouse through the addresses Cosmos writes into
// nebula-temp.yml, and it resolves and uses them once, when the tunnel starts.
// The lighthouse here is a VPS whose public address is reassigned most days, so
// for most of every day the tunnel points at an address that no longer belongs
// to it, and nothing in Cosmos notices. The only thing that ever fixed it was
// the OpenWrt watchdog /bin/lighthouseCheck, which forced a re-resolution the
// only way it knew how: restart the whole Cosmos server — web UI, proxy,
// everything — a few times a day, and twice for a single DNS hiccup, silently.
//
// This is the in-product replacement: re-resolve on a timer, and when an address
// has genuinely moved, restart nebula and nothing else.
//
// Two rules, both learned from that watchdog's failure mode:
//   - an address that failed to resolve is not a new address. Recording the
//     empty answer and restarting on the next good one is how one DNS hiccup
//     cost two full server restarts.
//   - one observation is not a change. A name served from a pool of addresses
//     rebuilds the tunnel every other cycle if a single sighting counts as a
//     move, and each rebuild produces the next sighting — forever.

import (
	"net"
	"os"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/azukaar/cosmos-server/src/utils"
	"gopkg.in/yaml.v2"
)

const (
	// lighthouseCheckInterval: the address moves about once a day; five minutes
	// is ample and costs a couple of DNS packets per pass.
	lighthouseCheckInterval = 5 * time.Minute

	// lighthouseConfirm: consecutive identical answers a new address needs before
	// the tunnel is rebuilt. 2 = one extra interval of proof.
	lighthouseConfirm = 2

	// lighthouseRebuildGap: minimum spacing between tunnel rebuilds caused by a
	// moving lighthouse. Bounds what a flapping name can do to a mesh.
	lighthouseRebuildGap = 30 * time.Minute
)

var (
	lighthouseWatcherOnce sync.Once
	lighthouseWatcherOn   atomic.Bool

	lighthouseMux       sync.Mutex
	lighthouseAddresses = map[string]string{}      // name -> address the tunnel was built with
	lighthousePending   = map[string]lhCandidate{} // name -> address seen, unconfirmed
	lighthouseLastBuild = time.Time{}
)

type lhCandidate struct {
	ip   string
	seen int
}

// InitLighthouseWatch enables the lighthouse address watcher, starting its
// goroutine once. Called from Constellation Init, so the bookkeeping resets with
// the tunnel: Init has just rebuilt nebula, which resolved every name it dials
// afresh, so what those names answer right now is what is deployed.
func InitLighthouseWatch() {
	// The address bookkeeping restarts with the tunnel: Init has just rebuilt
	// nebula, which resolved every name it dials afresh, so what those names
	// answer right now is what is deployed, and a Cosmos start must not read as
	// a move.
	//
	// lighthouseLastBuild is deliberately NOT reset here. Init runs at the end of
	// every rebuild, including the ones this watcher caused; clearing the
	// timestamp there would clear the one rate limit a flapping lighthouse is
	// subject to. A real process start gets the zero value from the runtime.
	lighthouseMux.Lock()
	lighthouseAddresses = map[string]string{}
	lighthousePending = map[string]lhCandidate{}
	lighthouseMux.Unlock()

	lighthouseWatcherOnce.Do(func() { go watchLighthouseAddresses() })
	lighthouseWatcherOn.Store(true)
}

// StopLighthouseWatch pauses the watcher while Constellation is down, so a
// half-torn-down tunnel is not rebuilt underneath a shutdown.
func StopLighthouseWatch() { lighthouseWatcherOn.Store(false) }

func watchLighthouseAddresses() {
	for {
		time.Sleep(lighthouseCheckInterval)
		if !lighthouseWatcherOn.Load() || !utils.GetMainConfig().ConstellationConfig.Enabled {
			continue
		}
		if me, err := GetCurrentDevice(); err == nil && me.IsLighthouse {
			continue // this box is the lighthouse: nothing to chase
		}
		if err := checkLighthouseAddresses(); err != nil {
			// nebula-temp.yml is exported at Init; before the first export there
			// is nothing to compare against, and a missing file is not an outage.
			utils.Debug("Constellation: lighthouse address check: " + err.Error())
		}
	}
}

// checkLighthouseAddresses re-resolves every hostname nebula dials and, once a
// new address is confirmed, re-exports the config and rebuilds the tunnel.
func checkLighthouseAddresses() error {
	names, err := lighthouseHosts(utils.CONFIGFOLDER + "nebula-temp.yml")
	if err != nil {
		return err
	}
	if len(names) == 0 {
		return nil
	}

	changed := passLighthouseAddresses(resolveLighthouse, names)

	if !changed {
		return nil
	}

	if err := ExportLighthouseFromDB(); err != nil {
		utils.Error("Constellation: refreshing lighthouse addresses failed", err)
		return err
	}
	lighthouseMux.Lock()
	lighthouseLastBuild = time.Now()
	lighthouseMux.Unlock()

	utils.Log("Constellation: lighthouse address changed, restarting nebula only")
	RestartNebula()
	return nil
}

// passLighthouseAddresses runs one check pass: resolve each name, feed the answer
// to the state machine, report whether the tunnel has to be rebuilt. The resolver
// is a parameter so the rules can be exercised without a network.
//
// The bookkeeping is guarded by this block only. RestartNebula runs unguarded on
// purpose: it ends in Init(), which calls InitLighthouseWatch, which takes this
// same lock - holding it across a restart deadlocks.
func passLighthouseAddresses(resolve func(string) string, names []string) bool {
	lighthouseMux.Lock()
	defer lighthouseMux.Unlock()

	move := false
	for _, name := range names {
		ip := resolve(name)
		if ip == "" {
			// A name that answers nothing is a resolver that failed, not a
			// lighthouse that vanished: keep what we have, change nothing.
			utils.Debug("Constellation: lighthouse " + name + " did not resolve, keeping the current address")
			continue
		}
		if observeLighthouse(name, ip, lighthouseAddresses, lighthousePending, lighthouseLastBuild) {
			move = true
		}
	}
	return move
}

// observeLighthouse applies one sighting of one lighthouse name, and reports
// whether the tunnel has to be rebuilt.
//
// accepted holds the address each name was at when the tunnel was last built;
// pending holds candidates seen but not yet confirmed. Both maps are mutated.
// lastBuild gates how soon after a rebuild the next one may happen.
func observeLighthouse(name, ip string, accepted map[string]string,
	pending map[string]lhCandidate, lastBuild time.Time) bool {
	current, known := accepted[name]
	switch {
	case !known:
		// First sight since the tunnel was built: that answer is deployed.
		accepted[name] = ip
		delete(pending, name)
		return false
	case ip == current:
		delete(pending, name)
		return false
	}

	c := pending[name]
	if c.ip == ip {
		c.seen++
	} else {
		c = lhCandidate{ip: ip, seen: 1}
	}
	pending[name] = c

	switch {
	case c.seen < lighthouseConfirm:
		utils.Debug("Constellation: lighthouse " + name + " answered " + ip + ", was " +
			current + " - watching (" + itoaLH(c.seen) + "/" + itoaLH(lighthouseConfirm) + ")")
		return false
	case !lastBuild.IsZero() && time.Since(lastBuild) < lighthouseRebuildGap:
		// The last rebuild has not had time to settle. Do not commit this
		// candidate, so the tunnel is rebuilt once - after the gap - and a name
		// that flaps between two addresses cannot drive a rebuild loop.
		utils.Debug("Constellation: lighthouse " + name + " moved to " + ip +
			", waiting for the last rebuild to settle")
		return false
	default:
		utils.Log("Constellation: lighthouse " + name + " moved " + current + " -> " + ip +
			" (" + itoaLH(c.seen) + " sightings)")
		accepted[name] = ip
		delete(pending, name)
		return true
	}
}

// lighthouseHosts lists every hostname nebula will dial: the hostname entries of
// lighthouse.hosts, and the hostname keys and destinations of static_host_map —
// the destination strings are what go stale. IP literals are skipped: nebula
// dials those directly and no re-resolution can help them.
//
// static_host_map is a YAML map, so its keys come back in random order; the list
// is sorted to keep the "did the set of names change" comparisons and the logs
// stable across passes.
func lighthouseHosts(path string) ([]string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var doc struct {
		Lighthouse struct {
			Hosts []string `yaml:"hosts"`
		} `yaml:"lighthouse"`
		// v2 decodes an untyped map as map[interface{}]interface{}, and the
		// destination list is untyped for the same reason.
		StaticHostMap map[interface{}][]interface{} `yaml:"static_host_map"`
	}
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return nil, err
	}

	seen := map[string]bool{}
	out := make([]string, 0, len(doc.Lighthouse.Hosts)+len(doc.StaticHostMap))
	add := func(hostPort string) {
		h := lhHost(hostPort)
		if h == "" || seen[h] || net.ParseIP(h) != nil {
			return
		}
		seen[h] = true
		out = append(out, h)
	}
	for _, h := range doc.Lighthouse.Hosts {
		add(h)
	}
	for k, v := range doc.StaticHostMap {
		if ks, ok := k.(string); ok {
			add(ks)
		}
		for _, d := range v {
			if ds, ok := d.(string); ok {
				add(ds)
			}
		}
	}
	sort.Strings(out)
	return out, nil
}

// lhHost strips a :port suffix and brackets around an IPv6 literal.
func lhHost(hostPort string) string {
	s := strings.TrimSpace(hostPort)
	if s == "" {
		return ""
	}
	if strings.HasPrefix(s, "[") {
		if i := strings.LastIndex(s, "]"); i > 0 {
			return s[1:i]
		}
		return strings.Trim(s, "[]")
	}
	// host:port. Only when there is exactly one colon: an IPv6 literal carries
	// several, and peeling its last group off turns "::1" into ":" and
	// "fd74:6572:6d6e:7573::c" into "...:" — unparsable, which the caller then
	// reads as a hostname and treats as reachable.
	if strings.Count(s, ":") == 1 {
		if i := strings.LastIndex(s, ":"); i > 0 {
			return s[:i]
		}
	}
	return s
}

// resolveLighthouse returns the address to dial host on. IPv4 is preferred:
// this deployment is DS-Lite and the client nodes have no global IPv6 route, so
// an AAAA-first answer is an address nebula cannot send to - the "sendto:
// address family not supported by protocol" handshake failures in nebula.log.
// IPv6 is used only when there is no IPv4 at all.
func resolveLighthouse(host string) string {
	if host == "" {
		return ""
	}
	ips, err := net.LookupHost(host)
	if err != nil || len(ips) == 0 {
		return ""
	}
	var first6 string
	for _, ip := range ips {
		if !strings.Contains(ip, ".") {
			if first6 == "" {
				first6 = ip
			}
			continue
		}
		if _, ok := isDialableAddress(ip); ok {
			return ip
		}
	}
	if first6 == "" {
		return ""
	}
	if _, ok := isDialableAddress(first6); ok {
		return first6
	}
	return ""
}

// --- address sanity ---

// isDialableAddress reports whether addr can be dialled as a nebula underlay
// destination from another network.
//
// Private space is deliberately ACCEPTED: peers on one LAN reach each other
// directly (the mesh's successful handshakes include 192.168.68.53:4242), so a
// LAN address is a real path. Rejected are the addresses the protocol itself
// forbids routing - those generate a handshake attempt that can only fail.
func isDialableAddress(addr string) (string, bool) {
	a := lhHost(addr)
	if a == "" {
		return "", false
	}
	if strings.EqualFold(a, "localhost") {
		return a, false
	}
	ip := net.ParseIP(a)
	if ip == nil {
		return a, true // a hostname: resolved at dial time, not judged here
	}
	if ip.IsLoopback() || ip.IsUnspecified() || ip.IsMulticast() ||
		ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() {
		return a, false
	}
	if v4 := ip.To4(); v4 != nil {
		// 192.0.0.0/24 - IETF Protocol Assignments. Every stack on the path
		// discards packets to it; entries here (192.0.0.2, 192.0.0.6) sat in
		// static_host_map for months emitting "network is unreachable".
		if v4[0] == 192 && v4[1] == 0 && v4[2] == 0 {
			return a, false
		}
		return a, true
	}
	// fd00::/8 - IPv6 Unique Local Address, by design not routable off its site
	// (fd74:6572:6d6e:7573::c..., fdf7:2a37:e8c0::... were in the map too).
	if len(a) > 2 && (a[0] == 'f' || a[0] == 'F') && (a[1] == 'd' || a[1] == 'D') {
		return a, false
	}
	return a, true
}

// sanitizeAddressList cleans a device's comma-separated public address list,
// dropping the entries no peer can dial. Exported to the callers that accept
// these lists from a connecting device (a node reports its own addresses, and
// the list is not validated anywhere on the way in), so the reason a device
// turned up unreachable is at least visible in the log.
func sanitizeAddressList(list string) (string, []string) {
	if list == "" {
		return "", nil
	}
	var kept, dropped []string
	for _, part := range strings.Split(list, ",") {
		p := strings.TrimSpace(part)
		if p == "" {
			continue
		}
		if _, ok := isDialableAddress(p); ok {
			kept = append(kept, p)
			continue
		}
		dropped = append(dropped, p)
	}
	return strings.Join(kept, ","), dropped
}

func itoaLH(i int) string {
	if i == 0 {
		return "0"
	}
	neg := i < 0
	if neg {
		i = -i
	}
	var b []byte
	for i > 0 {
		b = append([]byte{byte('0' + i%10)}, b...)
		i /= 10
	}
	if neg {
		return "-" + string(b)
	}
	return string(b)
}
