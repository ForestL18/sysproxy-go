//go:build linux

package sysproxy

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const linuxGuardDesktopName = "mihomo-party-sysproxy-guard.desktop"

func linuxAutostartDir() (string, error) {
	if xdg := strings.TrimSpace(os.Getenv("XDG_CONFIG_HOME")); xdg != "" {
		return filepath.Join(xdg, "autostart"), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("获取用户主目录失败: %w", err)
	}
	return filepath.Join(home, ".config", "autostart"), nil
}

func linuxGuardDesktopPath() (string, error) {
	dir, err := linuxAutostartDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, linuxGuardDesktopName), nil
}

// HasLinuxAutoRunDesktop reports whether <appName>.desktop exists in the user's
// XDG autostart directory.
func HasLinuxAutoRunDesktop(appName string) bool {
	if strings.TrimSpace(appName) == "" {
		appName = "mihomo-party"
	}
	dir, err := linuxAutostartDir()
	if err != nil {
		return false
	}
	_, err = os.Stat(filepath.Join(dir, appName+".desktop"))
	return err == nil
}

// ShouldInstallBootGuard reports whether Linux should register a logon boot-guard.
func ShouldInstallBootGuard(_ *bool) bool {
	return true
}

// HasNativeAutoRunDisabled checks whether the Linux autostart .desktop entry
// for appName is absent.
func HasNativeAutoRunDisabled(appName string) bool {
	return !HasLinuxAutoRunDesktop(appName)
}

// InstallBootGuard writes an XDG autostart .desktop entry for boot-guard.
func InstallBootGuard(cfg BootGuardConfig) error {
	cfg, err := normalizeGuardConfig(cfg)
	if err != nil {
		return err
	}
	desktopPath, err := linuxGuardDesktopPath()
	if err != nil {
		return err
	}

	args := []string{
		cfg.Executable,
		"boot-guard",
	}
	if cfg.StateFile != "" {
		args = append(args, "--state-file", cfg.StateFile)
	}
	if cfg.LockFile != "" {
		args = append(args, "--lock-file", cfg.LockFile)
	}
	args = append(args, "--wait-party", cfg.WaitParty.String())
	if cfg.AutoRunDesktop != "" {
		args = append(args, "--autorun-desktop", cfg.AutoRunDesktop)
	}

	escapedArgs := make([]string, len(args))
	for i, arg := range args {
		escapedArgs[i] = escapeDesktopExecArg(arg)
	}

	content := strings.Join([]string{
		"[Desktop Entry]",
		"Type=Application",
		"Version=1.0",
		"Name=Mihomo Party System Proxy Boot Guard",
		"Exec=" + strings.Join(escapedArgs, " "),
		"Terminal=false",
		"NoDisplay=true",
		"X-GNOME-Autostart-enabled=true",
		"",
	}, "\n")

	return writeFileAtomic(desktopPath, []byte(content), 0o644)
}

// UninstallBootGuard removes the XDG autostart .desktop entry.
func UninstallBootGuard() error {
	desktopPath, err := linuxGuardDesktopPath()
	if err != nil {
		return err
	}
	if err := os.Remove(desktopPath); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("删除 Linux autostart 守卫项失败: %w", err)
	}
	return nil
}

// escapeDesktopExecArg quotes and escapes an argument for a freedesktop Exec= line.
func escapeDesktopExecArg(arg string) string {
	// Field codes in Desktop Entry Exec= use '%' which must be doubled.
	escaped := strings.ReplaceAll(arg, "%", "%%")
	needsQuote := escaped == "" || strings.ContainsAny(escaped, " \t\n\"'\\><~|&;$*?#()`")
	if !needsQuote {
		return escaped
	}
	var b strings.Builder
	b.Grow(len(escaped) + 4)
	b.WriteByte('"')
	for i := 0; i < len(escaped); i++ {
		ch := escaped[i]
		switch ch {
		case '"', '`', '$', '\\':
			// Inside double quotes in Desktop Entry Exec=, backslash escapes ", `, $, \.
			// Additionally, string values in .desktop files interpret backslash escapes,
			// so escape backslashes cleanly.
			b.WriteByte('\\')
			b.WriteByte(ch)
		default:
			b.WriteByte(ch)
		}
	}
	b.WriteByte('"')
	return b.String()
}
