//go:build windows

package sysproxy

import (
	"fmt"
	"os"
	"path/filepath"
	"time"

	"golang.org/x/sys/windows"
)

const fileLockPollInterval = 25 * time.Millisecond

// FileLock holds an exclusive OS file lock.
type FileLock struct {
	file *os.File
}

// AcquireFileLock opens or creates the lock file at path and acquires an
// exclusive non-blocking lock, polling until timeout elapses.
// If path is empty, it returns (nil, nil).
func AcquireFileLock(path string, timeout time.Duration) (*FileLock, error) {
	if path == "" {
		return nil, nil
	}
	if dir := filepath.Dir(path); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return nil, fmt.Errorf("创建锁文件目录失败: %w", err)
		}
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, fmt.Errorf("打开锁文件 %q 失败: %w", path, err)
	}

	deadline := time.Now().Add(timeout)
	for {
		var ol windows.Overlapped
		err := windows.LockFileEx(
			windows.Handle(f.Fd()),
			windows.LOCKFILE_EXCLUSIVE_LOCK|windows.LOCKFILE_FAIL_IMMEDIATELY,
			0,
			1,
			0,
			&ol,
		)
		if err == nil {
			return &FileLock{file: f}, nil
		}
		if timeout <= 0 || time.Now().After(deadline) {
			_ = f.Close()
			return nil, fmt.Errorf("获取文件锁 %q 超时: %w", path, err)
		}
		time.Sleep(fileLockPollInterval)
	}
}

// Release unlocks and closes the underlying file handle.
func (l *FileLock) Release() {
	if l == nil || l.file == nil {
		return
	}
	var ol windows.Overlapped
	_ = windows.UnlockFileEx(windows.Handle(l.file.Fd()), 0, 1, 0, &ol)
	_ = l.file.Close()
	l.file = nil
}
