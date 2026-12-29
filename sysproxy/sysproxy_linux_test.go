//go:build linux

package sysproxy

import "testing"

func TestParseGnomeIgnoreHosts(t *testing.T) {
	cases := []struct {
		raw  string
		want string
	}{
		{"@as []\n", ""},
		{"[]\n", ""},
		{"['localhost', '127.0.0.0/8', '::1']\n", "localhost,127.0.0.0/8,::1"},
		{"@as ['localhost']\n", "localhost"},
	}
	for _, tc := range cases {
		if got := parseGnomeIgnoreHosts(tc.raw); got != tc.want {
			t.Errorf("parseGnomeIgnoreHosts(%q) = %q, want %q", tc.raw, got, tc.want)
		}
	}
}

func TestParseKDEProxyServer(t *testing.T) {
	cases := []struct {
		raw  string
		want string
	}{
		{"http://127.0.0.1 7890", "127.0.0.1:7890"},
		{"https://127.0.0.1 7890", "127.0.0.1:7890"},
		{"socks5://127.0.0.1 7891", "127.0.0.1:7891"},
		{"socks://::1 7890", "[::1]:7890"},
		{"ftp://proxy.local 2121", "proxy.local:2121"},
		{"", ""},
	}
	for _, tc := range cases {
		if got := parseKDEProxyServer(tc.raw); got != tc.want {
			t.Errorf("parseKDEProxyServer(%q) = %q, want %q", tc.raw, got, tc.want)
		}
	}
}
