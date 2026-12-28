package cmd

import "testing"

func TestResolveAutoRunEnabled(t *testing.T) {
	tests := []struct {
		mode    string
		want    bool
		wantErr bool
	}{
		{mode: "true", want: true},
		{mode: "1", want: true},
		{mode: "on", want: true},
		{mode: "false", want: false},
		{mode: "0", want: false},
		{mode: "off", want: false},
		{mode: "invalid", wantErr: true},
	}

	for _, tc := range tests {
		got, err := resolveAutoRunEnabled(tc.mode, "")
		if tc.wantErr {
			if err == nil {
				t.Errorf("resolveAutoRunEnabled(%q) expected error, got nil", tc.mode)
			}
			continue
		}
		if err != nil {
			t.Errorf("resolveAutoRunEnabled(%q) unexpected error: %v", tc.mode, err)
			continue
		}
		if got != tc.want {
			t.Errorf("resolveAutoRunEnabled(%q) = %v, want %v", tc.mode, got, tc.want)
		}
	}
}

func TestResolveDesiredEnable(t *testing.T) {
	gotNone, err := resolveDesiredEnable("none")
	if err != nil || gotNone != nil {
		t.Fatalf("resolveDesiredEnable(none) = (%v, %v), want (nil, nil)", gotNone, err)
	}

	gotTrue, err := resolveDesiredEnable("true")
	if err != nil || gotTrue == nil || !*gotTrue {
		t.Fatalf("resolveDesiredEnable(true) = (%v, %v), want (true, nil)", gotTrue, err)
	}

	gotFalse, err := resolveDesiredEnable("false")
	if err != nil || gotFalse == nil || *gotFalse {
		t.Fatalf("resolveDesiredEnable(false) = (%v, %v), want (false, nil)", gotFalse, err)
	}

	if _, err := resolveDesiredEnable("bad"); err == nil {
		t.Fatalf("resolveDesiredEnable(bad) expected error, got nil")
	}
}
