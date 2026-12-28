//go:build windows

package sysproxy

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"syscall"
	"time"

	"golang.org/x/sys/windows"
)

const (
	DefaultOwnerMutexName = `Local\MihomoPartySysProxyOwner`
	DefaultOpMutexName    = `Local\MihomoPartySysProxyOp`
)

// NamedMutex wraps a Windows kernel named mutex handle.
type NamedMutex struct {
	handle windows.Handle
	held   bool
}

// AcquireNamedMutex creates or opens a Windows named mutex and waits up to
// timeout to acquire ownership. If timeout is 0, it performs a non-blocking try.
// Returns (mutex, true, nil) when acquired, or (nil, false, nil) on timeout.
func AcquireNamedMutex(name string, timeout time.Duration) (*NamedMutex, bool, error) {
	if name == "" {
		return nil, true, nil
	}
	namePtr, err := windows.UTF16PtrFromString(name)
	if err != nil {
		return nil, false, fmt.Errorf("无效的互斥体名称 %q: %w", name, err)
	}
	handle, err := windows.CreateMutex(nil, false, namePtr)
	if handle == 0 {
		return nil, false, fmt.Errorf("创建互斥体 %q 失败: %w", name, err)
	}

	waitMs := uint32(windows.INFINITE)
	if timeout >= 0 {
		ms := timeout.Milliseconds()
		if ms < 0 {
			ms = 0
		}
		waitMs = uint32(ms)
	}

	status, waitErr := windows.WaitForSingleObject(handle, waitMs)
	switch status {
	case windows.WAIT_OBJECT_0, windows.WAIT_ABANDONED:
		return &NamedMutex{handle: handle, held: true}, true, nil
	case uint32(windows.WAIT_TIMEOUT):
		_ = windows.CloseHandle(handle)
		return nil, false, nil
	default:
		_ = windows.CloseHandle(handle)
		if waitErr != nil {
			return nil, false, fmt.Errorf("等待互斥体 %q 失败: %w", name, waitErr)
		}
		return nil, false, fmt.Errorf("等待互斥体 %q 返回未知状态: %d", name, status)
	}
}

// IsNamedMutexHeld reports whether another process currently holds the named mutex.
func IsNamedMutexHeld(name string) (bool, error) {
	if name == "" {
		return false, nil
	}
	m, acquired, err := AcquireNamedMutex(name, 0)
	if err != nil {
		return false, err
	}
	if !acquired {
		return true, nil
	}
	m.Release()
	return false, nil
}

// Release releases mutex ownership and closes the underlying kernel handle.
func (m *NamedMutex) Release() {
	if m == nil || m.handle == 0 {
		return
	}
	if m.held {
		_ = windows.ReleaseMutex(m.handle)
		m.held = false
	}
	_ = windows.CloseHandle(m.handle)
	m.handle = 0
}

// HasScheduledTask checks whether a Windows Task Scheduler task exists.
func HasScheduledTask(taskName string) bool {
	if taskName == "" {
		return false
	}
	cmd := exec.Command("schtasks.exe", "/query", "/tn", taskName)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	return cmd.Run() == nil
}

// WaitProcessExit blocks until the given PID exits or ctx is canceled.
func WaitProcessExit(ctx context.Context, pid int) error {
	if pid <= 0 {
		<-ctx.Done()
		return ctx.Err()
	}
	handle, err := windows.OpenProcess(windows.SYNCHRONIZE, false, uint32(pid))
	if err != nil {
		// Process already exited or inaccessible.
		return nil
	}
	defer windows.CloseHandle(handle)

	cancelEvent, err := windows.CreateEvent(nil, 0, 0, nil)
	if err != nil {
		return fmt.Errorf("创建父进程监听取消事件失败: %w", err)
	}
	defer windows.CloseHandle(cancelEvent)

	done := make(chan struct{})
	defer close(done)
	go func() {
		select {
		case <-ctx.Done():
			_ = windows.SetEvent(cancelEvent)
		case <-done:
		}
	}()

	handles := []windows.Handle{handle, cancelEvent}
	idx, err := windows.WaitForMultipleObjects(handles, false, windows.INFINITE)
	if err != nil {
		return fmt.Errorf("等待父进程 %d 退出失败: %w", pid, err)
	}
	if idx == windows.WAIT_OBJECT_0+1 {
		return ctx.Err()
	}
	if errors.Is(ctx.Err(), context.Canceled) {
		return ctx.Err()
	}
	return nil
}
