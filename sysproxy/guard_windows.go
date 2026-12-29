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
	winRunKeyPath             = `Software\Microsoft\Windows\CurrentVersion\Run`
	winRunValueName           = "MihomoPartySysProxyGuard"
	winLegacyRunOnceKeyPath   = `Software\Microsoft\Windows\CurrentVersion\RunOnce`
	winLegacyRunOnceValueName = "MihomoPartyResetSysProxy"
)

func windowsConhostPath() string {
	systemRoot := strings.TrimSpace(os.Getenv("SystemRoot"))
	if systemRoot == "" {
		systemRoot = `C:\Windows`
	}
	return filepath.Join(systemRoot, "System32", "conhost.exe")
}

// InstallBootGuard registers sysproxy boot-guard under HKCU\...\Run so it is
// never consumed and lost by Windows 11's delayed Explorer RunOnce pass.
func InstallBootGuard(cfg BootGuardConfig) error {
	cfg, err := normalizeGuardConfig(cfg)
	if err != nil {
		return err
	}

	args := []string{
		quoteWinArg(windowsConhostPath()),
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
	cmdLine := strings.Join(args, " ")

	key, _, err := registry.CreateKey(registry.CURRENT_USER, winRunKeyPath, registry.SET_VALUE)
	if err != nil {
		return fmt.Errorf("打开 Windows Run 注册表键失败: %w", err)
	}
	defer key.Close()

	if err := key.SetStringValue(winRunValueName, cmdLine); err != nil {
		return fmt.Errorf("写入 Windows Run 守卫项失败: %w", err)
	}

	clearLegacyRunOnce()
	return nil
}

// UninstallBootGuard removes the HKCU\...\Run boot-guard entry and any legacy RunOnce entry.
func UninstallBootGuard() error {
	clearLegacyRunOnce()

	key, err := registry.OpenKey(registry.CURRENT_USER, winRunKeyPath, registry.SET_VALUE)
	if err != nil {
		if errors.Is(err, registry.ErrNotExist) {
			return nil
		}
		return fmt.Errorf("打开 Windows Run 注册表键失败: %w", err)
	}
	defer key.Close()

	if err := key.DeleteValue(winRunValueName); err != nil && !errors.Is(err, registry.ErrNotExist) {
		return fmt.Errorf("删除 Windows Run 守卫项失败: %w", err)
	}
	return nil
}

// HasNativeAutoRunDisabled returns false on Windows because querying elevated
// Task Scheduler tasks from a Medium IL logon process can return Access Denied.
func HasNativeAutoRunDisabled(_ string) bool {
	return false
}

func clearLegacyRunOnce() {
	key, err := registry.OpenKey(registry.CURRENT_USER, winLegacyRunOnceKeyPath, registry.SET_VALUE)
	if err != nil {
		return
	}
	defer key.Close()
	_ = key.DeleteValue(winLegacyRunOnceValueName)
}
