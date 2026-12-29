package sysproxy

import (
	"path/filepath"
	"testing"
)

func TestGuardStateReadWriteRoundTrip(t *testing.T) {
	statePath := filepath.Join(t.TempDir(), "nested", "state.json")

	// Missing file returns empty state with exists=false.
	st, exists, err := ReadGuardState(statePath)
	if err != nil {
		t.Fatalf("ReadGuardState missing file error: %v", err)
	}
	if exists || st.BootID != "" || st.AutoRun != nil || st.ProxyEnabled {
		t.Fatalf("unexpected missing state: exists=%v st=%+v", exists, st)
	}

	ar := true
	if err := WriteGuardState(statePath, &GuardState{
		BootID:       "linux:abc-123",
		AutoRun:      &ar,
		ProxyEnabled: true,
	}); err != nil {
		t.Fatalf("WriteGuardState failed: %v", err)
	}

	got, exists, err := ReadGuardState(statePath)
	if err != nil || !exists {
		t.Fatalf("ReadGuardState after write: exists=%v err=%v", exists, err)
	}
	if got.BootID != "linux:abc-123" || got.AutoRun == nil || !*got.AutoRun || !got.ProxyEnabled || got.UpdatedAt == 0 {
		t.Fatalf("unexpected round-trip state: %+v", got)
	}
}
