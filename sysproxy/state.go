package sysproxy

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// GuardState persists the system proxy ownership and auto-run state across reboots.
type GuardState struct {
	BootID       string `json:"boot_id,omitempty"`
	AutoRun      *bool  `json:"autorun,omitempty"`
	ProxyEnabled bool   `json:"proxy_enabled"`
	UpdatedAt    int64  `json:"updated_at"`
}

// BootGuardConfig configures how the OS-level logon boot-guard entry is registered.
type BootGuardConfig struct {
	Executable     string
	StateFile      string
	LockFile       string
	WaitParty      time.Duration
	AutoRunDesktop string
}

// ReadGuardState loads the persisted guard state file.
// Returns (&GuardState{}, false, nil) if the file does not exist or is empty.
func ReadGuardState(path string) (*GuardState, bool, error) {
	if path == "" {
		return &GuardState{}, false, nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return &GuardState{}, false, nil
		}
		return nil, false, fmt.Errorf("读取状态文件 %q 失败: %w", path, err)
	}
	if strings.TrimSpace(string(data)) == "" {
		return &GuardState{}, false, nil
	}
	var state GuardState
	if err := json.Unmarshal(data, &state); err != nil {
		return nil, false, fmt.Errorf("解析状态文件 %q 失败: %w", path, err)
	}
	return &state, true, nil
}

// WriteGuardState atomically writes state as JSON via a temporary file + rename.
func WriteGuardState(path string, state *GuardState) error {
	if path == "" {
		return fmt.Errorf("状态文件路径不能为空")
	}
	if state == nil {
		state = &GuardState{}
	}
	copied := *state
	copied.UpdatedAt = time.Now().Unix()

	data, err := json.MarshalIndent(copied, "", "  ")
	if err != nil {
		return fmt.Errorf("序列化状态文件失败: %w", err)
	}
	data = append(data, '\n')

	return writeFileAtomic(path, data, 0o600)
}

func writeFileAtomic(path string, data []byte, perm os.FileMode) error {
	dir := filepath.Dir(path)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("创建目录 %q 失败: %w", dir, err)
		}
	}

	tmp, err := os.CreateTemp(dir, ".sysproxy-tmp-*")
	if err != nil {
		return fmt.Errorf("创建临时文件失败: %w", err)
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()

	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("写入临时文件失败: %w", err)
	}
	if err := tmp.Chmod(perm); err != nil {
		// Best effort on platforms like Windows.
		_ = err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("刷新临时文件失败: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("关闭临时文件失败: %w", err)
	}
	if err := os.Rename(tmpPath, path); err != nil {
		return fmt.Errorf("替换目标文件 %q 失败: %w", path, err)
	}
	cleanup = false
	return nil
}

func normalizeGuardConfig(cfg BootGuardConfig) (BootGuardConfig, error) {
	if cfg.Executable == "" {
		exe, err := os.Executable()
		if err != nil {
			return cfg, fmt.Errorf("获取当前可执行文件路径失败: %w", err)
		}
		cfg.Executable = exe
	}
	if cfg.WaitParty <= 0 {
		cfg.WaitParty = 30 * time.Second
	}
	return cfg, nil
}
