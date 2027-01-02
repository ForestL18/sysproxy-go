//go:build darwin

package sysproxy

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

const darwinLaunchAgentLabel = "party.mihomo.sysproxy-guard"

func darwinLaunchAgentPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("获取用户主目录失败: %w", err)
	}
	return filepath.Join(home, "Library", "LaunchAgents", darwinLaunchAgentLabel+".plist"), nil
}

// InstallBootGuard writes a user LaunchAgent plist that runs on next GUI login.
// It intentionally does not invoke launchctl load so the guard is not executed immediately.
func InstallBootGuard(cfg BootGuardConfig) error {
	cfg, err := normalizeGuardConfig(cfg)
	if err != nil {
		return err
	}
	plistPath, err := darwinLaunchAgentPath()
	if err != nil {
		return err
	}

	programArgs := []string{
		cfg.Executable,
		"boot-guard",
	}
	if cfg.StateFile != "" {
		programArgs = append(programArgs, "--state-file", cfg.StateFile)
	}
	if cfg.LockFile != "" {
		programArgs = append(programArgs, "--lock-file", cfg.LockFile)
	}
	programArgs = append(programArgs, "--wait-party", cfg.WaitParty.String())

	var buf bytes.Buffer
	buf.WriteString(`<?xml version="1.0" encoding="UTF-8"?>` + "\n")
	buf.WriteString(`<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">` + "\n")
	buf.WriteString(`<plist version="1.0">` + "\n")
	buf.WriteString("<dict>\n")
	buf.WriteString("\t<key>Label</key>\n")
	buf.WriteString("\t<string>" + xmlEscape(darwinLaunchAgentLabel) + "</string>\n")
	buf.WriteString("\t<key>ProgramArguments</key>\n")
	buf.WriteString("\t<array>\n")
	for _, arg := range programArgs {
		buf.WriteString("\t\t<string>" + xmlEscape(arg) + "</string>\n")
	}
	buf.WriteString("\t</array>\n")
	buf.WriteString("\t<key>RunAtLoad</key>\n")
	buf.WriteString("\t<true/>\n")
	buf.WriteString("\t<key>LimitLoadToSessionType</key>\n")
	buf.WriteString("\t<string>Aqua</string>\n")
	buf.WriteString("</dict>\n")
	buf.WriteString("</plist>\n")

	return writeFileAtomic(plistPath, buf.Bytes(), 0o644)
}

// UninstallBootGuard removes the macOS LaunchAgent plist.
func UninstallBootGuard() error {
	plistPath, err := darwinLaunchAgentPath()
	if err != nil {
		return err
	}
	if err := os.Remove(plistPath); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("删除 macOS LaunchAgent 失败: %w", err)
	}
	return nil
}

// ShouldInstallBootGuard reports whether macOS should register a logon boot-guard.
func ShouldInstallBootGuard(_ *bool) bool {
	return true
}

// HasNativeAutoRunDisabled returns false on macOS to avoid triggering System Events
// Automation permission prompts at login.
func HasNativeAutoRunDisabled(_ string) bool {
	return false
}

func xmlEscape(s string) string {
	var buf bytes.Buffer
	_ = xml.EscapeText(&buf, []byte(s))
	return buf.String()
}
