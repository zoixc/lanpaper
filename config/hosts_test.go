// SPDX-License-Identifier: MIT

package config

import "testing"

func TestHostAllowed(t *testing.T) {
	tests := []struct {
		name        string
		configured  string
		host        string
		wantAllowed bool
	}{
		{"unset list allows everything", "", "evil.example", true},
		{"unset list allows an empty host", "", "", true},
		{"exact match", "lanpaper.example", "lanpaper.example", true},
		{"bare entry matches any port", "lanpaper.example", "lanpaper.example:8080", true},
		{"entry with port requires that port", "lanpaper.example:8080", "lanpaper.example", false},
		{"entry with port matches that port", "lanpaper.example:8080", "lanpaper.example:8080", true},
		{"entry with port rejects another port", "lanpaper.example:8080", "lanpaper.example:9090", false},
		{"other host rejected", "lanpaper.example", "evil.example", false},
		{"case-insensitive", "LANPAPER.EXAMPLE", "lanpaper.example:8080", true},
		{"empty host rejected when configured", "lanpaper.example", "", false},
		{"ipv4 entry with port", "192.168.1.5", "192.168.1.5:8080", true},
		{"ipv4 entry rejects another address", "192.168.1.5", "192.168.1.6:8080", false},
		{"bracketed ipv6 entry", "[::1]", "::1", true},
		{"bracketed ipv6 entry with port", "[::1]", "[::1]:8080", true},
		// An entry that does not parse is dropped with a warning, and a list
		// left with no valid entries behaves like an unset one.
		{"invalid entry leaves the list open", "http://lanpaper.example", "lanpaper.example", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			Current = Config{AllowedHosts: splitList(tt.configured)}
			RefreshDerived()
			if got := HostAllowed(tt.host); got != tt.wantAllowed {
				t.Errorf("HostAllowed(%q) with ALLOWED_HOSTS=%q = %v, want %v",
					tt.host, tt.configured, got, tt.wantAllowed)
			}
		})
	}
}

func TestRefreshHostsDropsInvalidEntries(t *testing.T) {
	Current = Config{AllowedHosts: []string{"ok.example", "http://bad", "", "ok.example"}}
	RefreshDerived()
	if len(Current.AllowedHosts) != 1 || Current.AllowedHosts[0] != "ok.example" {
		t.Fatalf("accepted entries = %v, want only ok.example", Current.AllowedHosts)
	}
	if !HostAllowed("ok.example:8080") || HostAllowed("bad.example") {
		t.Fatal("normalised list does not match the accepted entries")
	}
}
