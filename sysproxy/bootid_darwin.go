//go:build darwin

package sysproxy

import (
	"fmt"

	"golang.org/x/sys/unix"
)

// CurrentBootID returns a boot identifier derived from macOS kern.boottime.
func CurrentBootID() (string, error) {
	tv, err := unix.SysctlTimeval("kern.boottime")
	if err != nil {
		return "", fmt.Errorf("sysctl kern.boottime failed: %w", err)
	}
	return fmt.Sprintf("darwin:%d.%06d", tv.Sec, tv.Usec), nil
}
