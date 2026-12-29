//go:build darwin

package sysproxy

import (
	"fmt"
	"strings"

	"golang.org/x/sys/unix"
)

// CurrentBootID returns a boot identifier derived from macOS kern.bootsessionuuid
// (invariant across NTP clock steps), falling back to integer-second kern.boottime.
func CurrentBootID() (string, error) {
	if raw, err := unix.Sysctl("kern.bootsessionuuid"); err == nil {
		if id := strings.TrimSpace(strings.TrimRight(raw, "\x00")); id != "" {
			return "darwin:uuid:" + id, nil
		}
	}
	tv, err := unix.SysctlTimeval("kern.boottime")
	if err != nil {
		return "", fmt.Errorf("sysctl kern.boottime failed: %w", err)
	}
	return fmt.Sprintf("darwin:boot:%d", tv.Sec), nil
}
