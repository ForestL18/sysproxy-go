//go:build windows

package sysproxy

import (
	"testing"
	"unsafe"
)

func TestSystemTimeOfDayInformationSize(t *testing.T) {
	if got := unsafe.Sizeof(systemTimeOfDayInformation{}); got != 48 {
		t.Fatalf("sizeof(systemTimeOfDayInformation) = %d, want 48", got)
	}
}
