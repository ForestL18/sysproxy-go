//go:build !windows && !darwin && !linux

package sysproxy

func InstallBootGuard(_ BootGuardConfig) error {
	return nil
}

func UninstallBootGuard() error {
	return nil
}

func HasNativeAutoRunDisabled(_ string) bool {
	return false
}
