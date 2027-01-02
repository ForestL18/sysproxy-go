package cmd

import (
	"context"
	"errors"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/UruhaLushia/sysproxy-go/sysproxy"
)

func boolPtr(v bool) *bool { return &v }

func TestParseFlags(t *testing.T) {
	if got, err := parseOptionalBool("auto"); err != nil || got != nil {
		t.Fatalf("parseOptionalBool(auto) = (%v, %v), want (nil, nil)", got, err)
	}
	if got, err := parseOptionalBool("true"); err != nil || got == nil || !*got {
		t.Fatalf("parseOptionalBool(true) = (%v, %v), want (true, nil)", got, err)
	}
	if got, err := parseOptionalBool("false"); err != nil || got == nil || *got {
		t.Fatalf("parseOptionalBool(false) = (%v, %v), want (false, nil)", got, err)
	}
	if _, err := parseOptionalBool("invalid"); err == nil {
		t.Fatalf("parseOptionalBool(invalid) expected error")
	}

	if got, err := parseRequiredBool("true"); err != nil || !got {
		t.Fatalf("parseRequiredBool(true) = (%v, %v), want (true, nil)", got, err)
	}
	if got, err := parseRequiredBool("false"); err != nil || got {
		t.Fatalf("parseRequiredBool(false) = (%v, %v), want (false, nil)", got, err)
	}
	if _, err := parseRequiredBool(""); err == nil {
		t.Fatalf("parseRequiredBool('') expected error")
	}
}

func TestBootGuardAutoRunDisabledOldBootDisablesAndUninstalls(t *testing.T) {
	dir := t.TempDir()
	sf := filepath.Join(dir, "state.json")
	lf := filepath.Join(dir, "sysproxy.lock")

	if err := sysproxy.WriteGuardState(sf, &sysproxy.GuardState{
		BootID:       "boot-old",
		AutoRun:      boolPtr(false),
		ProxyEnabled: true,
	}); err != nil {
		t.Fatal(err)
	}

	var disabled, uninstalled int32
	deps := bootGuardDeps{
		currentBootID:  func() (string, error) { return "boot-new", nil },
		disableProxy:   func(*sysproxy.Options) error { atomic.AddInt32(&disabled, 1); return nil },
		uninstallGuard: func() error { atomic.AddInt32(&uninstalled, 1); return nil },
		pollInterval:   10 * time.Millisecond,
		retryDelay:     5 * time.Millisecond,
		retryAttempts:  3,
	}

	if err := runBootGuard(context.Background(), &sysproxy.Options{}, sf, lf, 200*time.Millisecond, nil, "mihomo-party", deps); err != nil {
		t.Fatalf("runBootGuard failed: %v", err)
	}
	if disabled != 1 || uninstalled != 1 {
		t.Fatalf("got disabled=%d uninstalled=%d, want 1, 1", disabled, uninstalled)
	}
	st, ok, err := sysproxy.ReadGuardState(sf)
	if err != nil || !ok {
		t.Fatalf("ReadGuardState failed: ok=%v err=%v", ok, err)
	}
	if st.ProxyEnabled {
		t.Fatalf("expected ProxyEnabled=false after disable")
	}
}

func TestBootGuardAlreadyClaimedIsNoOp(t *testing.T) {
	dir := t.TempDir()
	sf := filepath.Join(dir, "state.json")
	lf := filepath.Join(dir, "sysproxy.lock")

	if err := sysproxy.WriteGuardState(sf, &sysproxy.GuardState{
		BootID:       "boot-current",
		AutoRun:      boolPtr(false),
		ProxyEnabled: true,
	}); err != nil {
		t.Fatal(err)
	}

	var disabled, uninstalled int32
	deps := bootGuardDeps{
		currentBootID:  func() (string, error) { return "boot-current", nil },
		disableProxy:   func(*sysproxy.Options) error { atomic.AddInt32(&disabled, 1); return nil },
		uninstallGuard: func() error { atomic.AddInt32(&uninstalled, 1); return nil },
		pollInterval:   10 * time.Millisecond,
		retryDelay:     5 * time.Millisecond,
		retryAttempts:  3,
	}

	if err := runBootGuard(context.Background(), &sysproxy.Options{}, sf, lf, 200*time.Millisecond, nil, "mihomo-party", deps); err != nil {
		t.Fatalf("runBootGuard failed: %v", err)
	}
	if disabled != 0 || uninstalled != 0 {
		t.Fatalf("expected no-op when claimed, got disabled=%d uninstalled=%d", disabled, uninstalled)
	}
}

func TestBootGuardAutoRunEnabledWaitsForClaim(t *testing.T) {
	dir := t.TempDir()
	sf := filepath.Join(dir, "state.json")
	lf := filepath.Join(dir, "sysproxy.lock")

	if err := sysproxy.WriteGuardState(sf, &sysproxy.GuardState{
		BootID:       "boot-old",
		AutoRun:      boolPtr(true),
		ProxyEnabled: true,
	}); err != nil {
		t.Fatal(err)
	}

	var disabled, uninstalled int32
	deps := bootGuardDeps{
		currentBootID:         func() (string, error) { return "boot-new", nil },
		disableProxy:          func(*sysproxy.Options) error { atomic.AddInt32(&disabled, 1); return nil },
		uninstallGuard:        func() error { atomic.AddInt32(&uninstalled, 1); return nil },
		nativeAutoRunDisabled: func(string) bool { return false },
		pollInterval:          15 * time.Millisecond,
		retryDelay:            5 * time.Millisecond,
		retryAttempts:         3,
	}

	go func() {
		time.Sleep(50 * time.Millisecond)
		_ = runClaim(sf, lf, nil, deps)
	}()

	if err := runBootGuard(context.Background(), &sysproxy.Options{}, sf, lf, 500*time.Millisecond, nil, "mihomo-party", deps); err != nil {
		t.Fatalf("runBootGuard failed: %v", err)
	}
	if disabled != 0 || uninstalled != 0 {
		t.Fatalf("expected claim to prevent disable, got disabled=%d uninstalled=%d", disabled, uninstalled)
	}
}

func TestBootGuardAutoRunEnabledTimeoutFailsSafe(t *testing.T) {
	dir := t.TempDir()
	sf := filepath.Join(dir, "state.json")
	lf := filepath.Join(dir, "sysproxy.lock")

	if err := sysproxy.WriteGuardState(sf, &sysproxy.GuardState{
		BootID:       "boot-old",
		AutoRun:      boolPtr(true),
		ProxyEnabled: true,
	}); err != nil {
		t.Fatal(err)
	}

	var disabled, uninstalled int32
	deps := bootGuardDeps{
		currentBootID:         func() (string, error) { return "boot-new", nil },
		disableProxy:          func(*sysproxy.Options) error { atomic.AddInt32(&disabled, 1); return nil },
		uninstallGuard:        func() error { atomic.AddInt32(&uninstalled, 1); return nil },
		nativeAutoRunDisabled: func(string) bool { return false },
		pollInterval:          15 * time.Millisecond,
		retryDelay:            5 * time.Millisecond,
		retryAttempts:         3,
	}

	if err := runBootGuard(context.Background(), &sysproxy.Options{}, sf, lf, 60*time.Millisecond, nil, "mihomo-party", deps); err != nil {
		t.Fatalf("runBootGuard failed: %v", err)
	}
	if disabled != 1 || uninstalled != 1 {
		t.Fatalf("expected timeout fail-safe disable, got disabled=%d uninstalled=%d", disabled, uninstalled)
	}
}

func TestBootGuardDisableFailureKeepsGuardInstalled(t *testing.T) {
	dir := t.TempDir()
	sf := filepath.Join(dir, "state.json")
	lf := filepath.Join(dir, "sysproxy.lock")

	if err := sysproxy.WriteGuardState(sf, &sysproxy.GuardState{
		BootID:       "boot-old",
		AutoRun:      boolPtr(false),
		ProxyEnabled: true,
	}); err != nil {
		t.Fatal(err)
	}

	var attempts, uninstalled int32
	deps := bootGuardDeps{
		currentBootID: func() (string, error) { return "boot-new", nil },
		disableProxy: func(*sysproxy.Options) error {
			atomic.AddInt32(&attempts, 1)
			return errors.New("desktop not ready")
		},
		uninstallGuard: func() error { atomic.AddInt32(&uninstalled, 1); return nil },
		pollInterval:   10 * time.Millisecond,
		retryDelay:     5 * time.Millisecond,
		retryAttempts:  3,
	}

	err := runBootGuard(context.Background(), &sysproxy.Options{}, sf, lf, 100*time.Millisecond, nil, "mihomo-party", deps)
	if err == nil {
		t.Fatalf("expected error when DisableProxy fails")
	}
	if attempts != 3 {
		t.Fatalf("expected 3 retry attempts, got %d", attempts)
	}
	if uninstalled != 0 {
		t.Fatalf("guard must NOT be uninstalled when DisableProxy fails")
	}
	st, _, err := sysproxy.ReadGuardState(sf)
	if err != nil {
		t.Fatal(err)
	}
	if !st.ProxyEnabled {
		t.Fatalf("ProxyEnabled must remain true when DisableProxy fails")
	}
}

func TestBootGuardExternalNativeAutoRunDeletedDisablesImmediately(t *testing.T) {
	dir := t.TempDir()
	sf := filepath.Join(dir, "state.json")
	lf := filepath.Join(dir, "sysproxy.lock")

	if err := sysproxy.WriteGuardState(sf, &sysproxy.GuardState{
		BootID:       "boot-old",
		AutoRun:      boolPtr(true),
		ProxyEnabled: true,
	}); err != nil {
		t.Fatal(err)
	}

	var disabled, uninstalled int32
	deps := bootGuardDeps{
		currentBootID:         func() (string, error) { return "boot-new", nil },
		disableProxy:          func(*sysproxy.Options) error { atomic.AddInt32(&disabled, 1); return nil },
		uninstallGuard:        func() error { atomic.AddInt32(&uninstalled, 1); return nil },
		nativeAutoRunDisabled: func(string) bool { return true },
		pollInterval:          10 * time.Millisecond,
		retryDelay:            5 * time.Millisecond,
		retryAttempts:         3,
	}

	start := time.Now()
	if err := runBootGuard(context.Background(), &sysproxy.Options{}, sf, lf, 5*time.Second, nil, "mihomo-party", deps); err != nil {
		t.Fatalf("runBootGuard failed: %v", err)
	}
	if time.Since(start) > time.Second {
		t.Fatalf("expected immediate disable without waiting when native autorun is deleted")
	}
	if disabled != 1 || uninstalled != 1 {
		t.Fatalf("got disabled=%d uninstalled=%d, want 1, 1", disabled, uninstalled)
	}
}

func TestClaimAndSetAutoRunSelfHealGuard(t *testing.T) {
	dir := t.TempDir()
	sf := filepath.Join(dir, "state.json")
	lf := filepath.Join(dir, "sysproxy.lock")

	var installed int32
	deps := bootGuardDeps{
		currentBootID: func() (string, error) { return "boot-1", nil },
		installGuard:  func(sysproxy.BootGuardConfig) error { atomic.AddInt32(&installed, 1); return nil },
		uninstallGuard: func() error {
			return nil
		},
	}

	if err := runClaim(sf, lf, boolPtr(true), deps); err != nil {
		t.Fatalf("runClaim failed: %v", err)
	}
	if err := markProxyStateWithDeps(true, sf, sysproxy.BootGuardConfig{StateFile: sf, LockFile: lf}, deps); err != nil {
		t.Fatalf("markProxyStateWithDeps failed: %v", err)
	}
	if installed != 1 {
		t.Fatalf("expected installGuard called once, got %d", installed)
	}

	// Disabling autorun while proxy is enabled should re-install/self-heal guard.
	if err := runSetAutoRun(sf, lf, false, sysproxy.BootGuardConfig{StateFile: sf, LockFile: lf}, deps); err != nil {
		t.Fatalf("runSetAutoRun failed: %v", err)
	}
	if installed != 2 {
		t.Fatalf("expected set-autorun to self-heal guard when ProxyEnabled=true, got %d", installed)
	}
	st, _, err := sysproxy.ReadGuardState(sf)
	if err != nil {
		t.Fatal(err)
	}
	if st.BootID != "boot-1" || st.AutoRun == nil || *st.AutoRun != false || !st.ProxyEnabled {
		t.Fatalf("unexpected state: %+v", st)
	}
}

func TestBootGuardSkipsDisableWhenStateAlreadyDisabled(t *testing.T) {
	dir := t.TempDir()
	sf := filepath.Join(dir, "state.json")
	lf := filepath.Join(dir, "sysproxy.lock")

	if err := sysproxy.WriteGuardState(sf, &sysproxy.GuardState{
		BootID:       "boot-old",
		AutoRun:      boolPtr(false),
		ProxyEnabled: false,
	}); err != nil {
		t.Fatal(err)
	}

	var disabled, uninstalled int32
	deps := bootGuardDeps{
		currentBootID:  func() (string, error) { return "boot-new", nil },
		disableProxy:   func(*sysproxy.Options) error { atomic.AddInt32(&disabled, 1); return nil },
		uninstallGuard: func() error { atomic.AddInt32(&uninstalled, 1); return nil },
		pollInterval:   10 * time.Millisecond,
		retryDelay:     5 * time.Millisecond,
		retryAttempts:  3,
	}

	if err := runBootGuard(context.Background(), &sysproxy.Options{}, sf, lf, 100*time.Millisecond, nil, "mihomo-party", deps); err != nil {
		t.Fatalf("runBootGuard failed: %v", err)
	}
	if disabled != 0 || uninstalled != 1 {
		t.Fatalf("expected disabled=0 uninstalled=1 for stale disabled state, got disabled=%d uninstalled=%d", disabled, uninstalled)
	}
}

func TestMarkProxyStateInstallGuardFailureDoesNotPersistEnabled(t *testing.T) {
	dir := t.TempDir()
	sf := filepath.Join(dir, "state.json")
	lf := filepath.Join(dir, "sysproxy.lock")

	if err := sysproxy.WriteGuardState(sf, &sysproxy.GuardState{
		BootID:       "boot-1",
		ProxyEnabled: false,
	}); err != nil {
		t.Fatal(err)
	}

	deps := bootGuardDeps{
		currentBootID: func() (string, error) { return "boot-1", nil },
		installGuard:  func(sysproxy.BootGuardConfig) error { return errors.New("blocked by AV") },
	}

	if err := markProxyStateWithDeps(true, sf, sysproxy.BootGuardConfig{StateFile: sf, LockFile: lf}, deps); err == nil {
		t.Fatalf("expected error when installGuard fails")
	}
	st, ok, err := sysproxy.ReadGuardState(sf)
	if err != nil || !ok {
		t.Fatalf("ReadGuardState failed: ok=%v err=%v", ok, err)
	}
	if st.ProxyEnabled {
		t.Fatalf("ProxyEnabled must stay false when installGuard fails")
	}
}

func TestWindowsConditionalGuardPolicyOnMarkAndSetAutoRun(t *testing.T) {
	dir := t.TempDir()
	sf := filepath.Join(dir, "state.json")
	lf := filepath.Join(dir, "sysproxy.lock")

	var installed, uninstalled int32
	winPolicy := func(ar *bool) bool {
		return ar == nil || !*ar
	}
	deps := bootGuardDeps{
		currentBootID:      func() (string, error) { return "boot-1", nil },
		installGuard:       func(sysproxy.BootGuardConfig) error { atomic.AddInt32(&installed, 1); return nil },
		uninstallGuard:     func() error { atomic.AddInt32(&uninstalled, 1); return nil },
		shouldInstallGuard: winPolicy,
	}
	cfg := sysproxy.BootGuardConfig{StateFile: sf, LockFile: lf}

	// AutoRun == nil -> installs guard.
	if err := markProxyStateWithDeps(true, sf, cfg, deps); err != nil {
		t.Fatalf("markProxyStateWithDeps(nil autorun) failed: %v", err)
	}
	if installed != 1 || uninstalled != 0 {
		t.Fatalf("expected installed=1 uninstalled=0 for nil autorun, got %d, %d", installed, uninstalled)
	}

	// Enabling autorun while proxy is enabled -> uninstalls guard.
	if err := runSetAutoRun(sf, lf, true, cfg, deps); err != nil {
		t.Fatalf("runSetAutoRun(true) failed: %v", err)
	}
	if installed != 1 || uninstalled != 1 {
		t.Fatalf("expected installed=1 uninstalled=1 after enabling autorun, got %d, %d", installed, uninstalled)
	}

	// Marking proxy enabled while AutoRun == true -> does not install guard, calls uninstallGuard, persists ProxyEnabled=true.
	if err := markProxyStateWithDeps(true, sf, cfg, deps); err != nil {
		t.Fatalf("markProxyStateWithDeps(autorun=true) failed: %v", err)
	}
	if installed != 1 || uninstalled != 2 {
		t.Fatalf("expected installed=1 uninstalled=2 for autorun=true, got %d, %d", installed, uninstalled)
	}
	st, ok, err := sysproxy.ReadGuardState(sf)
	if err != nil || !ok || !st.ProxyEnabled {
		t.Fatalf("expected ProxyEnabled=true persisted, got ok=%v err=%v st=%+v", ok, err, st)
	}

	// Disabling autorun while proxy is enabled -> installs guard.
	if err := runSetAutoRun(sf, lf, false, cfg, deps); err != nil {
		t.Fatalf("runSetAutoRun(false) failed: %v", err)
	}
	if installed != 2 || uninstalled != 2 {
		t.Fatalf("expected installed=2 uninstalled=2 after disabling autorun, got %d, %d", installed, uninstalled)
	}

	// Marking proxy enabled while AutoRun == false -> installs guard.
	if err := markProxyStateWithDeps(true, sf, cfg, deps); err != nil {
		t.Fatalf("markProxyStateWithDeps(autorun=false) failed: %v", err)
	}
	if installed != 3 || uninstalled != 2 {
		t.Fatalf("expected installed=3 uninstalled=2 for autorun=false, got %d, %d", installed, uninstalled)
	}

	// Marking proxy disabled -> uninstalls guard.
	if err := markProxyStateWithDeps(false, sf, cfg, deps); err != nil {
		t.Fatalf("markProxyStateWithDeps(false) failed: %v", err)
	}
	if installed != 3 || uninstalled != 3 {
		t.Fatalf("expected installed=3 uninstalled=3 after disabling proxy, got %d, %d", installed, uninstalled)
	}

	// Disabling autorun while proxy is disabled -> calls uninstallGuard, does NOT install guard.
	if err := runSetAutoRun(sf, lf, false, cfg, deps); err != nil {
		t.Fatalf("runSetAutoRun(false, proxy disabled) failed: %v", err)
	}
	if installed != 3 || uninstalled != 4 {
		t.Fatalf("expected installed=3 uninstalled=4 when proxy disabled, got %d, %d", installed, uninstalled)
	}
}

func TestRunEnsureGuardBranches(t *testing.T) {
	dir := t.TempDir()
	sf := filepath.Join(dir, "state.json")
	lf := filepath.Join(dir, "sysproxy.lock")

	var installed, uninstalled int32
	winPolicy := func(ar *bool) bool {
		return ar == nil || !*ar
	}
	deps := bootGuardDeps{
		installGuard:       func(sysproxy.BootGuardConfig) error { atomic.AddInt32(&installed, 1); return nil },
		uninstallGuard:     func() error { atomic.AddInt32(&uninstalled, 1); return nil },
		shouldInstallGuard: winPolicy,
	}
	cfg := sysproxy.BootGuardConfig{StateFile: sf, LockFile: lf}

	// Missing state file -> uninstall.
	if err := runEnsureGuard(sf, lf, cfg, deps); err != nil {
		t.Fatalf("runEnsureGuard(missing) failed: %v", err)
	}
	if installed != 0 || uninstalled != 1 {
		t.Fatalf("expected 0, 1 for missing state, got %d, %d", installed, uninstalled)
	}

	// ProxyEnabled=false -> uninstall.
	if err := sysproxy.WriteGuardState(sf, &sysproxy.GuardState{
		BootID:       "boot-1",
		AutoRun:      boolPtr(false),
		ProxyEnabled: false,
	}); err != nil {
		t.Fatal(err)
	}
	if err := runEnsureGuard(sf, lf, cfg, deps); err != nil {
		t.Fatalf("runEnsureGuard(disabled) failed: %v", err)
	}
	if installed != 0 || uninstalled != 2 {
		t.Fatalf("expected 0, 2 for disabled proxy, got %d, %d", installed, uninstalled)
	}

	// ProxyEnabled=true && AutoRun=true -> uninstall under Windows policy.
	if err := sysproxy.WriteGuardState(sf, &sysproxy.GuardState{
		BootID:       "boot-1",
		AutoRun:      boolPtr(true),
		ProxyEnabled: true,
	}); err != nil {
		t.Fatal(err)
	}
	if err := runEnsureGuard(sf, lf, cfg, deps); err != nil {
		t.Fatalf("runEnsureGuard(autorun=true) failed: %v", err)
	}
	if installed != 0 || uninstalled != 3 {
		t.Fatalf("expected 0, 3 for autorun=true, got %d, %d", installed, uninstalled)
	}

	// ProxyEnabled=true && AutoRun=false -> install.
	if err := sysproxy.WriteGuardState(sf, &sysproxy.GuardState{
		BootID:       "boot-1",
		AutoRun:      boolPtr(false),
		ProxyEnabled: true,
	}); err != nil {
		t.Fatal(err)
	}
	if err := runEnsureGuard(sf, lf, cfg, deps); err != nil {
		t.Fatalf("runEnsureGuard(autorun=false) failed: %v", err)
	}
	if installed != 1 || uninstalled != 3 {
		t.Fatalf("expected 1, 3 for autorun=false, got %d, %d", installed, uninstalled)
	}
}
