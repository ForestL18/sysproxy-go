//go:build !windows && !darwin && !linux

package sysproxy

func InstallBootGuard(_ BootGuardConfig) error {
	return nil
}

func UninstallBootGuard() error {
	return nil
}

func ShouldInstallBootGuard(_ *bool) bool {
	return false
}

func HasNativeAutoRunDisabled(_ string) bool {
	return false
}
