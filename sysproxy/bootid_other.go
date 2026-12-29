//go:build !windows && !darwin && !linux

package sysproxy

import "fmt"

// CurrentBootID is unsupported on this platform.
func CurrentBootID() (string, error) {
	return "", fmt.Errorf("不支持的操作系统")
}
