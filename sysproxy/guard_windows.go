//go:build windows

package sysproxy

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows/registry"
)

const (
	winRunOnceKeyPath         = `Software\Microsoft\Windows\CurrentVersion\RunOnce`
	winGuardValueName         = "MihomoPartySysProxyGuard"
	winLegacyRunKeyPath       = `Software\Microsoft\Windows\CurrentVersion\Run`
	winLegacyRunValueName     = "MihomoPartySysProxyGuard"
	winLegacyRunOnceValueName = "MihomoPartyResetSysProxy"
)

// ShouldInstallBootGuard reports whether Windows should register a logon boot-guard.
// Only install when Party auto-run is disabled or unknown; when Party auto-run is
// explicitly enabled, Party's own logon task takes over on next boot without adding
// an extra startup entry.
func ShouldInstallBootGuard(autoRun *bool) bool {
	return autoRun == nil || !*autoRun
}

func windowsConhostPath() string {
	systemRoot := strings.TrimSpace(os.Getenv("SystemRoot"))
	if systemRoot == "" {
		systemRoot = `C:\Windows`
	}
	return filepath.Join(systemRoot, "System32", "conhost.exe")
}

func buildWindowsBootGuardCommand(conhostPath string, cfg BootGuardConfig) string {
	args := []string{
		quoteWinArg(conhostPath),
		"--headless",
		quoteWinArg(cfg.Executable),
		"boot-guard",
	}
	if cfg.StateFile != "" {
		args = append(args, "--state-file", quoteWinArg(cfg.StateFile))
	}
	if cfg.LockFile != "" {
		args = append(args, "--lock-file", quoteWinArg(cfg.LockFile))
	}
	args = append(args, "--wait-party", cfg.WaitParty.String())
	return strings.Join(args, " ")
}

// InstallBootGuard registers sysproxy boot-guard under HKCU\...\RunOnce without the
// "!" prefix so Windows removes the value before executing the command, keeping it
// out of Task Manager / Settings Startup Apps while avoiding delete-after-run races.
func InstallBootGuard(cfg BootGuardConfig) error {
	cfg, err := normalizeGuardConfig(cfg)
	if err != nil {
		return err
	}

	cmdLine := buildWindowsBootGuardCommand(windowsConhostPath(), cfg)

	key, _, err := registry.CreateKey(registry.CURRENT_USER, winRunOnceKeyPath, registry.SET_VALUE)
	if err != nil {
		return fmt.Errorf("打开 Windows RunOnce 注册表键失败: %w", err)
	}
	defer key.Close()

	if err := key.SetStringValue(winGuardValueName, cmdLine); err != nil {
		return fmt.Errorf("写入 Windows RunOnce 守卫项失败: %w", err)
	}

	_ = deleteRegistryValueIfExists(winRunOnceKeyPath, winLegacyRunOnceValueName)
	_ = deleteRegistryValueIfExists(winLegacyRunKeyPath, winLegacyRunValueName)
	return nil
}

// UninstallBootGuard removes the HKCU\...\RunOnce boot-guard entry and any legacy
// Run / RunOnce entries.
func UninstallBootGuard() error {
	targets := []struct {
		keyPath   string
		valueName string
		label     string
	}{
		{winRunOnceKeyPath, winGuardValueName, "Windows RunOnce 守卫项"},
		{winRunOnceKeyPath, winLegacyRunOnceValueName, "旧版 Windows RunOnce 守卫项"},
		{winLegacyRunKeyPath, winLegacyRunValueName, "旧版 Windows Run 守卫项"},
	}

	var firstErr error
	for _, target := range targets {
		if err := deleteRegistryValueIfExists(target.keyPath, target.valueName); err != nil && firstErr == nil {
			firstErr = fmt.Errorf("删除%s失败: %w", target.label, err)
		}
	}
	return firstErr
}

// HasNativeAutoRunDisabled returns false on Windows because querying elevated
// Task Scheduler tasks from a Medium IL logon process can return Access Denied.
func HasNativeAutoRunDisabled(_ string) bool {
	return false
}

func deleteRegistryValueIfExists(keyPath, valueName string) error {
	key, err := registry.OpenKey(registry.CURRENT_USER, keyPath, registry.SET_VALUE)
	if err != nil {
		if errors.Is(err, registry.ErrNotExist) {
			return nil
		}
		return err
	}
	defer key.Close()

	if err := key.DeleteValue(valueName); err != nil && !errors.Is(err, registry.ErrNotExist) {
		return err
	}
	return nil
}
