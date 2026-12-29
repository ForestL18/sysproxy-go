//go:build windows

package sysproxy

import (
	"fmt"
	"unsafe"

	"golang.org/x/sys/windows"
)

const systemTimeOfDayInformationClass = 3

type systemTimeOfDayInformation struct {
	BootTime      int64
	CurrentTime   int64
	TimeZoneBias  int64
	TimeZoneId    uint32
	Reserved      uint32
	BootTimeBias  uint64
	SleepTimeBias uint64
}

var (
	ntdll                        = windows.NewLazySystemDLL("ntdll.dll")
	procNtQuerySystemInformation = ntdll.NewProc("NtQuerySystemInformation")
	kernel32Boot                 = windows.NewLazySystemDLL("kernel32.dll")
	procProcessIdToSessionId     = kernel32Boot.NewProc("ProcessIdToSessionId")
)

// CurrentBootID returns a boot-and-logon-session identifier that is identical
// across Medium IL and High IL processes, invariant across NTP clock updates,
// and changes on every reboot or Windows user session re-logon.
func CurrentBootID() (string, error) {
	var info systemTimeOfDayInformation
	var retLen uint32
	status, _, _ := procNtQuerySystemInformation.Call(
		uintptr(systemTimeOfDayInformationClass),
		uintptr(unsafe.Pointer(&info)),
		unsafe.Sizeof(info),
		uintptr(unsafe.Pointer(&retLen)),
	)
	if status != 0 {
		return "", fmt.Errorf("NtQuerySystemInformation(SystemTimeOfDayInformation) failed: 0x%x", uint32(status))
	}

	var sessionID uint32
	pid := windows.GetCurrentProcessId()
	if ret, _, callErr := procProcessIdToSessionId.Call(
		uintptr(pid),
		uintptr(unsafe.Pointer(&sessionID)),
	); ret == 0 {
		return "", fmt.Errorf("ProcessIdToSessionId failed: %w", callErr)
	}

	bootBase := info.BootTime - int64(info.BootTimeBias)
	return fmt.Sprintf("win:%d:%d", bootBase, sessionID), nil
}
