package sysproxy

import (
	"path/filepath"
	"testing"
	"time"
)

func TestAcquireFileLockMutualExclusion(t *testing.T) {
	lockPath := filepath.Join(t.TempDir(), "sub", "sysproxy.lock")

	lock1, err := AcquireFileLock(lockPath, time.Second)
	if err != nil {
		t.Fatalf("first AcquireFileLock failed: %v", err)
	}

	// Second non-blocking/short timeout acquisition must fail while lock1 is held.
	lock2, err := AcquireFileLock(lockPath, 80*time.Millisecond)
	if err == nil {
		lock2.Release()
		lock1.Release()
		t.Fatalf("expected second AcquireFileLock to fail while lock1 is held")
	}

	// Releasing lock1 allows a waiting acquirer to succeed.
	go func() {
		time.Sleep(60 * time.Millisecond)
		lock1.Release()
	}()

	lock3, err := AcquireFileLock(lockPath, time.Second)
	if err != nil {
		t.Fatalf("third AcquireFileLock should succeed after release: %v", err)
	}
	lock3.Release()
}

func TestAcquireFileLockEmptyPathIsNoOp(t *testing.T) {
	lock, err := AcquireFileLock("", time.Second)
	if err != nil || lock != nil {
		t.Fatalf("AcquireFileLock('') = (%v, %v), want (nil, nil)", lock, err)
	}
	lock.Release()
}
