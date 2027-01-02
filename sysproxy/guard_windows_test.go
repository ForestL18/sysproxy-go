//go:build windows

package sysproxy

import (
	"testing"
	"time"
)

func TestWindowsShouldInstallBootGuard(t *testing.T) {
	bTrue := true
	bFalse := false

	if !ShouldInstallBootGuard(nil) {
		t.Fatalf("expected ShouldInstallBootGuard(nil) == true")
	}
	if !ShouldInstallBootGuard(&bFalse) {
		t.Fatalf("expected ShouldInstallBootGuard(false) == true")
	}
	if ShouldInstallBootGuard(&bTrue) {
		t.Fatalf("expected ShouldInstallBootGuard(true) == false")
	}
}

func TestBuildWindowsBootGuardCommand(t *testing.T) {
	cfg := BootGuardConfig{
		Executable: `C:\Program Files\Mihomo Party\resources\files\sysproxy.exe`,
		StateFile:  `C:\Users\Alice Smith\AppData\Roaming\mihomo-party\sysproxy-state.json`,
		LockFile:   `C:\Users\Alice Smith\AppData\Roaming\mihomo-party\sysproxy.lock`,
		WaitParty:  30 * time.Second,
	}

	got := buildWindowsBootGuardCommand(`C:\Windows\System32\conhost.exe`, cfg)
	want := `C:\Windows\System32\conhost.exe --headless "C:\Program Files\Mihomo Party\resources\files\sysproxy.exe" boot-guard --state-file "C:\Users\Alice Smith\AppData\Roaming\mihomo-party\sysproxy-state.json" --lock-file "C:\Users\Alice Smith\AppData\Roaming\mihomo-party\sysproxy.lock" --wait-party 30s`
	if got != want {
		t.Fatalf("buildWindowsBootGuardCommand() =\n%s\nwant:\n%s", got, want)
	}
}
