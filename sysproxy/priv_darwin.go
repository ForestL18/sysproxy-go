//go:build darwin

package sysproxy

import (
	"fmt"
	"os"
	"runtime"
	"sync"
	"syscall"
)

var (
	privMu    sync.Mutex
	realUID   int
	savedRoot bool
)

// DropPrivilegesOnStart drops effective UID from root to the real user when
// running as a setuid-root binary on macOS, so all user-owned state, lock, and
// LaunchAgent files are written strictly with the real user's privileges.
func DropPrivilegesOnStart() {
	uid := os.Getuid()
	euid := os.Geteuid()
	realUID = uid
	if euid == 0 && uid != 0 {
		if err := syscall.Seteuid(uid); err == nil {
			savedRoot = true
		}
	}
}

// withNetworksetupPrivilege temporarily re-elevates euid to 0 on macOS (when
// launched as setuid-root) strictly for /usr/sbin/networksetup invocations.
func withNetworksetupPrivilege(fn func() error) error {
	if !savedRoot {
		return fn()
	}
	privMu.Lock()
	defer privMu.Unlock()

	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	if err := syscall.Seteuid(0); err != nil {
		return fmt.Errorf("提升 networksetup 权限失败：%w", err)
	}
	defer func() {
		_ = syscall.Seteuid(realUID)
	}()
	return fn()
}
