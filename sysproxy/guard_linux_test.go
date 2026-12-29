//go:build linux

package sysproxy

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestLinuxBootGuardInstallUninstallAndAutoRunDetection(t *testing.T) {
	xdgDir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", xdgDir)

	cfg := BootGuardConfig{
		Executable:     `/opt/mihomo party/sysproxy`,
		StateFile:      filepath.Join(xdgDir, "state 100%.json"),
		LockFile:       filepath.Join(xdgDir, "sysproxy.lock"),
		WaitParty:      45 * time.Second,
		AutoRunDesktop: "mihomo-party",
	}

	if err := InstallBootGuard(cfg); err != nil {
		t.Fatalf("InstallBootGuard failed: %v", err)
	}

	desktopPath := filepath.Join(xdgDir, "autostart", linuxGuardDesktopName)
	data, err := os.ReadFile(desktopPath)
	if err != nil {
		t.Fatalf("expected desktop file at %s: %v", desktopPath, err)
	}
	content := string(data)
	if !strings.Contains(content, `NoDisplay=true`) {
		t.Fatalf("missing NoDisplay=true in %s", content)
	}
	if !strings.Contains(content, `"/opt/mihomo party/sysproxy"`) {
		t.Fatalf("expected quoted executable with space in %s", content)
	}
	if !strings.Contains(content, `state 100%%.json`) {
		t.Fatalf("expected escaped percent sign in %s", content)
	}

	// Initially mihomo-party.desktop does not exist -> native autorun disabled.
	if !HasNativeAutoRunDisabled("mihomo-party") {
		t.Fatalf("expected HasNativeAutoRunDisabled=true when mihomo-party.desktop absent")
	}
	partyDesktop := filepath.Join(xdgDir, "autostart", "mihomo-party.desktop")
	if err := os.WriteFile(partyDesktop, []byte("[Desktop Entry]\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if HasNativeAutoRunDisabled("mihomo-party") {
		t.Fatalf("expected HasNativeAutoRunDisabled=false when mihomo-party.desktop exists")
	}

	if err := UninstallBootGuard(); err != nil {
		t.Fatalf("UninstallBootGuard failed: %v", err)
	}
	if _, err := os.Stat(desktopPath); !os.IsNotExist(err) {
		t.Fatalf("expected guard desktop file removed, stat err=%v", err)
	}
	// Uninstall is idempotent.
	if err := UninstallBootGuard(); err != nil {
		t.Fatalf("second UninstallBootGuard failed: %v", err)
	}
}

func TestCurrentBootIDLinux(t *testing.T) {
	id, err := CurrentBootID()
	if err != nil {
		t.Fatalf("CurrentBootID failed: %v", err)
	}
	if !strings.HasPrefix(id, "linux:") || len(id) <= len("linux:") {
		t.Fatalf("unexpected Linux boot ID: %q", id)
	}
}
