package sysproxy

import "testing"

func TestQuoteWinArg(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{`C:\Windows\System32\conhost.exe`, `"C:\Windows\System32\conhost.exe"`},
		{`C:\Program Files\Mihomo Party\`, `"C:\Program Files\Mihomo Party\\"`},
		{`a"b`, `"a\"b"`},
		{`a\"b`, `"a\\\"b"`},
		{`C:\dir\\`, `"C:\dir\\\\"`},
	}
	for _, tc := range cases {
		if got := quoteWinArg(tc.in); got != tc.want {
			t.Errorf("quoteWinArg(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}
