package sysproxy

import "testing"

func TestParseAndFormatServerIPv4AndIPv6(t *testing.T) {
	cases := []struct {
		input    string
		wantHost string
		wantPort string
		wantFmt  string
	}{
		{"127.0.0.1:7890", "127.0.0.1", "7890", "127.0.0.1:7890"},
		{"[::1]:7890", "::1", "7890", "[::1]:7890"},
		{"localhost:8080", "localhost", "8080", "localhost:8080"},
		{"  [::1]:7890  ", "::1", "7890", "[::1]:7890"},
		{"", "", "", ""},
		{"invalid", "", "", ""},
	}
	for _, tc := range cases {
		got := ParseServerString(tc.input)
		if got.host != tc.wantHost || got.port != tc.wantPort {
			t.Errorf("ParseServerString(%q) = {%q, %q}, want {%q, %q}", tc.input, got.host, got.port, tc.wantHost, tc.wantPort)
		}
		formatted := FormatServer(got.host, got.port)
		if formatted != tc.wantFmt {
			t.Errorf("FormatServer(%q, %q) = %q, want %q", got.host, got.port, formatted, tc.wantFmt)
		}
	}
}
