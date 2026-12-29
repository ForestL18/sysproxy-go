//go:build linux

package sysproxy

import (
	"fmt"
	"os"
	"strings"
)

// CurrentBootID returns a boot identifier derived from /proc/sys/kernel/random/boot_id
// with fallback to btime from /proc/stat.
func CurrentBootID() (string, error) {
	if data, err := os.ReadFile("/proc/sys/kernel/random/boot_id"); err == nil {
		if id := strings.TrimSpace(string(data)); id != "" {
			return fmt.Sprintf("linux:%s", id), nil
		}
	}

	data, err := os.ReadFile("/proc/stat")
	if err != nil {
		return "", fmt.Errorf("读取 Linux boot_id 失败: %w", err)
	}
	for _, line := range strings.Split(string(data), "\n") {
		if strings.HasPrefix(line, "btime ") {
			fields := strings.Fields(line)
			if len(fields) >= 2 && fields[1] != "" {
				return fmt.Sprintf("linux:btime:%s", fields[1]), nil
			}
		}
	}
	return "", fmt.Errorf("无法从 /proc/stat 解析 btime")
}
