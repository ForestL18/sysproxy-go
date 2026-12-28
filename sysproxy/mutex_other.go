//go:build !windows

package sysproxy

import (
	"context"
	"time"
)

const (
	DefaultOwnerMutexName = `Local\MihomoPartySysProxyOwner`
	DefaultOpMutexName    = `Local\MihomoPartySysProxyOp`
)

// NamedMutex is a no-op stub on non-Windows platforms.
type NamedMutex struct{}

func AcquireNamedMutex(_ string, _ time.Duration) (*NamedMutex, bool, error) {
	return &NamedMutex{}, true, nil
}

func IsNamedMutexHeld(_ string) (bool, error) {
	return false, nil
}

func (m *NamedMutex) Release() {}

func HasScheduledTask(_ string) bool {
	return false
}

func WaitProcessExit(ctx context.Context, _ int) error {
	<-ctx.Done()
	return ctx.Err()
}
