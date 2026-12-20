// SPDX-License-Identifier: MIT

package config

import (
	"log"
	"net"
	"strings"
	"sync/atomic"
)

// maxAllowedHosts bounds the per-request linear scan over configured hosts,
// the same way CORS origins and publish keys are bounded.
const maxAllowedHosts = 64

// hostSet is the parsed form of ALLOWED_HOSTS: the request Host values the
// server answers. An empty set allows every host, so an installation that
// never sets the list behaves exactly as before. The list carries no secret
// and may live in config.json.
type hostSet struct {
	entries []string
}

var hostPtr atomic.Pointer[hostSet]

// refreshHosts re-parses AllowedHosts into the lock-free snapshot read on the
// request path, and normalises the setting to the entries that were accepted.
// Load calls it through validate(); tests that change Current call it again.
func refreshHosts() {
	set := &hostSet{}
	seen := make(map[string]bool, len(Current.AllowedHosts))
	for _, raw := range Current.AllowedHosts {
		if len(set.entries) >= maxAllowedHosts {
			log.Printf("Warning: ignoring ALLOWED_HOSTS entries beyond the %d host limit", maxAllowedHosts)
			break
		}
		entry, ok := normalizeHostEntry(raw)
		if !ok {
			log.Printf("Warning: ignoring invalid ALLOWED_HOSTS entry %q (expected host or host:port)", raw)
			continue
		}
		if seen[entry] {
			continue
		}
		seen[entry] = true
		set.entries = append(set.entries, entry)
	}
	accepted := make([]string, len(set.entries))
	copy(accepted, set.entries)
	Current.AllowedHosts = accepted
	hostPtr.Store(set)
}

// normalizeHostEntry canonicalises one ALLOWED_HOSTS entry: trimmed, lower
// case, no scheme or path, and a bracketed IPv6 literal without a port is
// stored bare so it also matches the "host:port" form of the Host header.
func normalizeHostEntry(raw string) (string, bool) {
	s := strings.ToLower(strings.TrimSpace(raw))
	if s == "" || strings.ContainsAny(s, "/?# @") || strings.Contains(s, "://") {
		return "", false
	}
	if strings.HasPrefix(s, "[") && strings.HasSuffix(s, "]") {
		s = s[1 : len(s)-1]
	}
	return s, true
}

// HostAllowed reports whether host — the Host header of a request — is on the
// ALLOWED_HOSTS list. Entries match case-insensitively: an entry with a port
// matches only that exact authority, a bare entry (hostname, IPv4 address or
// bracketless IPv6 address) matches any port. An unconfigured list allows
// every host. The check exists to close DNS rebinding: a page served from an
// attacker-controlled name that resolves to this server would otherwise read
// `local` links with the victim's own address.
func HostAllowed(host string) bool {
	set := hostPtr.Load()
	if set == nil || len(set.entries) == 0 {
		return true
	}
	h := strings.ToLower(strings.TrimSpace(host))
	hostname := h
	if hostOnly, _, err := net.SplitHostPort(h); err == nil {
		hostname = hostOnly
	}
	hostname = strings.TrimSuffix(strings.TrimPrefix(hostname, "["), "]")
	for _, entry := range set.entries {
		if entry == h || entry == hostname {
			return true
		}
	}
	return false
}
