package cmd

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/UruhaLushia/sysproxy-go/sysproxy"

	"github.com/spf13/cobra"
)

var (
	lockFile       string
	stateFile      string
	guardWait      time.Duration
	autoRunMode    string
	autoRunEnabled string
	autoRunDesktop string
	waitParty      time.Duration
)

const (
	defaultFileLockTimeout = 10 * time.Second
	defaultGuardWait       = 30 * time.Second
	bootGuardPollInterval  = 250 * time.Millisecond
	bootGuardRetryDelay    = 1 * time.Second
	bootGuardRetryAttempts = 3
)

type bootGuardDeps struct {
	currentBootID         func() (string, error)
	disableProxy          func(*sysproxy.Options) error
	installGuard          func(sysproxy.BootGuardConfig) error
	uninstallGuard        func() error
	shouldInstallGuard    func(*bool) bool
	nativeAutoRunDisabled func(string) bool
	pollInterval          time.Duration
	retryDelay            time.Duration
	retryAttempts         int
}

func defaultBootGuardDeps() bootGuardDeps {
	return bootGuardDeps{
		currentBootID:         sysproxy.CurrentBootID,
		disableProxy:          sysproxy.DisableProxy,
		installGuard:          sysproxy.InstallBootGuard,
		uninstallGuard:        sysproxy.UninstallBootGuard,
		shouldInstallGuard:    sysproxy.ShouldInstallBootGuard,
		nativeAutoRunDisabled: sysproxy.HasNativeAutoRunDisabled,
		pollInterval:          bootGuardPollInterval,
		retryDelay:            bootGuardRetryDelay,
		retryAttempts:         bootGuardRetryAttempts,
	}
}

func guardRequired(deps bootGuardDeps, autoRun *bool) bool {
	if deps.shouldInstallGuard == nil {
		return true
	}
	return deps.shouldInstallGuard(autoRun)
}

func callInstallGuard(deps bootGuardDeps, cfg sysproxy.BootGuardConfig) error {
	if deps.installGuard == nil {
		return nil
	}
	return deps.installGuard(cfg)
}

func callUninstallGuard(deps bootGuardDeps) error {
	if deps.uninstallGuard == nil {
		return nil
	}
	return deps.uninstallGuard()
}

func acquireFileLock() (*sysproxy.FileLock, error) {
	return sysproxy.AcquireFileLock(lockFile, defaultFileLockTimeout)
}

func currentBootGuardConfig() sysproxy.BootGuardConfig {
	wait := guardWait
	if wait <= 0 {
		wait = defaultGuardWait
	}
	return sysproxy.BootGuardConfig{
		StateFile:      stateFile,
		LockFile:       lockFile,
		WaitParty:      wait,
		AutoRunDesktop: autoRunDesktop,
	}
}

func markProxyState(enabled bool) error {
	return markProxyStateWithDeps(enabled, stateFile, currentBootGuardConfig(), defaultBootGuardDeps())
}

func markProxyStateWithDeps(enabled bool, sf string, cfg sysproxy.BootGuardConfig, deps bootGuardDeps) error {
	if sf == "" {
		return nil
	}
	state, _, err := sysproxy.ReadGuardState(sf)
	if err != nil {
		return err
	}
	if bootID, err := deps.currentBootID(); err == nil && bootID != "" {
		state.BootID = bootID
	}
	state.ProxyEnabled = enabled
	if enabled {
		if guardRequired(deps, state.AutoRun) {
			if err := callInstallGuard(deps, cfg); err != nil {
				return err
			}
		} else {
			if err := callUninstallGuard(deps); err != nil {
				return err
			}
		}
		return sysproxy.WriteGuardState(sf, state)
	}
	if err := sysproxy.WriteGuardState(sf, state); err != nil {
		return err
	}
	return callUninstallGuard(deps)
}

func parseOptionalBool(val string) (*bool, error) {
	switch strings.ToLower(strings.TrimSpace(val)) {
	case "", "auto", "none":
		return nil, nil
	case "true", "1", "on", "yes":
		b := true
		return &b, nil
	case "false", "0", "off", "no":
		b := false
		return &b, nil
	default:
		return nil, fmt.Errorf("无效的布尔取值 %q（支持 auto/true/false）", val)
	}
}

func parseRequiredBool(val string) (bool, error) {
	switch strings.ToLower(strings.TrimSpace(val)) {
	case "true", "1", "on", "yes":
		return true, nil
	case "false", "0", "off", "no":
		return false, nil
	default:
		return false, fmt.Errorf("无效的 --enabled 取值 %q（支持 true/false）", val)
	}
}

var claimCmd = &cobra.Command{
	Use:   "claim",
	Short: "声明 Party 已在当前开机会话中接管系统代理",
	RunE: func(cmd *cobra.Command, args []string) error {
		if stateFile == "" {
			return fmt.Errorf("claim 需要指定 --state-file")
		}
		autoRunOpt, err := parseOptionalBool(autoRunMode)
		if err != nil {
			return err
		}
		return runClaim(stateFile, lockFile, autoRunOpt, defaultBootGuardDeps())
	},
}

func runClaim(sf, lf string, autoRunOpt *bool, deps bootGuardDeps) error {
	lock, err := sysproxy.AcquireFileLock(lf, defaultFileLockTimeout)
	if err != nil {
		return err
	}
	defer lock.Release()

	bootID, err := deps.currentBootID()
	if err != nil {
		return err
	}
	state, _, err := sysproxy.ReadGuardState(sf)
	if err != nil {
		return err
	}
	state.BootID = bootID
	if autoRunOpt != nil {
		val := *autoRunOpt
		state.AutoRun = &val
	}
	return sysproxy.WriteGuardState(sf, state)
}

var setAutoRunCmd = &cobra.Command{
	Use:   "set-autorun",
	Short: "同步 Party 自启动状态到系统代理守卫状态文件",
	RunE: func(cmd *cobra.Command, args []string) error {
		if stateFile == "" {
			return fmt.Errorf("set-autorun 需要指定 --state-file")
		}
		enabled, err := parseRequiredBool(autoRunEnabled)
		if err != nil {
			return err
		}
		return runSetAutoRun(stateFile, lockFile, enabled, currentBootGuardConfig(), defaultBootGuardDeps())
	},
}

func runSetAutoRun(sf, lf string, enabled bool, cfg sysproxy.BootGuardConfig, deps bootGuardDeps) error {
	lock, err := sysproxy.AcquireFileLock(lf, defaultFileLockTimeout)
	if err != nil {
		return err
	}
	defer lock.Release()

	state, _, err := sysproxy.ReadGuardState(sf)
	if err != nil {
		return err
	}
	val := enabled
	state.AutoRun = &val
	if err := sysproxy.WriteGuardState(sf, state); err != nil {
		return err
	}
	if state.ProxyEnabled && guardRequired(deps, state.AutoRun) {
		return callInstallGuard(deps, cfg)
	}
	return callUninstallGuard(deps)
}

var ensureGuardCmd = &cobra.Command{
	Use:   "ensure-guard",
	Short: "按状态文件与当前平台策略同步开机守卫项（不修改系统代理）",
	RunE: func(cmd *cobra.Command, args []string) error {
		if stateFile == "" {
			return fmt.Errorf("ensure-guard 需要指定 --state-file")
		}
		return runEnsureGuard(stateFile, lockFile, currentBootGuardConfig(), defaultBootGuardDeps())
	},
}

func runEnsureGuard(sf, lf string, cfg sysproxy.BootGuardConfig, deps bootGuardDeps) error {
	lock, err := sysproxy.AcquireFileLock(lf, defaultFileLockTimeout)
	if err != nil {
		return err
	}
	defer lock.Release()

	state, exists, err := sysproxy.ReadGuardState(sf)
	if err != nil {
		return err
	}
	if exists && state.ProxyEnabled && guardRequired(deps, state.AutoRun) {
		return callInstallGuard(deps, cfg)
	}
	return callUninstallGuard(deps)
}

var bootGuardCmd = &cobra.Command{
	Use:   "boot-guard",
	Short: "开机系统代理状态协调：未自启时关闭系统代理；启用自启时等待 Party 接管或超时兜底关闭",
	RunE: func(cmd *cobra.Command, args []string) error {
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()

		opts, err := commandOptions()
		if err != nil {
			return err
		}
		autoRunOpt, err := parseOptionalBool(autoRunMode)
		if err != nil {
			return err
		}
		return runBootGuard(ctx, opts, stateFile, lockFile, waitParty, autoRunOpt, autoRunDesktop, defaultBootGuardDeps())
	},
}

func runBootGuard(
	ctx context.Context,
	opts *sysproxy.Options,
	sf string,
	lf string,
	wait time.Duration,
	autoRunOverride *bool,
	desktopName string,
	deps bootGuardDeps,
) error {
	if deps.pollInterval <= 0 {
		deps.pollInterval = bootGuardPollInterval
	}
	if deps.retryDelay <= 0 {
		deps.retryDelay = bootGuardRetryDelay
	}
	if deps.retryAttempts <= 0 {
		deps.retryAttempts = bootGuardRetryAttempts
	}

	currentBoot, err := deps.currentBootID()
	if err != nil {
		return err
	}

	lock, err := sysproxy.AcquireFileLock(lf, defaultFileLockTimeout)
	if err != nil {
		return err
	}

	state, exists, err := sysproxy.ReadGuardState(sf)
	if err != nil {
		lock.Release()
		return err
	}

	// Party already started and claimed this boot session.
	if state.BootID != "" && state.BootID == currentBoot {
		lock.Release()
		return nil
	}
	// Stale guard entry left over after proxy was already disabled: self-heal without
	// wiping another tool's system proxy.
	if exists && !state.ProxyEnabled {
		err := deps.uninstallGuard()
		lock.Release()
		return err
	}

	autoRun := resolveBootGuardAutoRun(autoRunOverride, state, desktopName, deps)
	if !autoRun {
		err := disableAndFinalize(ctx, opts, sf, state, deps)
		lock.Release()
		return err
	}

	// Auto-run is enabled: release lock and wait for Party to claim this boot session.
	lock.Release()

	if wait > 0 {
		deadline := time.NewTimer(wait)
		ticker := time.NewTicker(deps.pollInterval)
		defer deadline.Stop()
		defer ticker.Stop()

		for {
			select {
			case <-ctx.Done():
				return nil
			case <-deadline.C:
				goto afterWait
			case <-ticker.C:
				claimed, err := isBootClaimed(sf, lf, currentBoot)
				if err == nil && claimed {
					return nil
				}
			}
		}
	}

afterWait:
	lock, err = sysproxy.AcquireFileLock(lf, defaultFileLockTimeout)
	if err != nil {
		return err
	}
	defer lock.Release()

	state, exists, err = sysproxy.ReadGuardState(sf)
	if err != nil {
		return err
	}
	if state.BootID != "" && state.BootID == currentBoot {
		return nil
	}
	if exists && !state.ProxyEnabled {
		return deps.uninstallGuard()
	}
	return disableAndFinalize(ctx, opts, sf, state, deps)
}

func resolveBootGuardAutoRun(override *bool, state *sysproxy.GuardState, desktopName string, deps bootGuardDeps) bool {
	if override != nil {
		return *override
	}
	if state != nil && state.AutoRun != nil {
		if *state.AutoRun && deps.nativeAutoRunDisabled != nil && deps.nativeAutoRunDisabled(desktopName) {
			return false
		}
		return *state.AutoRun
	}
	return false
}

func isBootClaimed(sf, lf, currentBoot string) (bool, error) {
	lock, err := sysproxy.AcquireFileLock(lf, defaultFileLockTimeout)
	if err != nil {
		return false, err
	}
	defer lock.Release()

	state, _, err := sysproxy.ReadGuardState(sf)
	if err != nil {
		return false, err
	}
	return state.BootID != "" && state.BootID == currentBoot, nil
}

func disableAndFinalize(
	ctx context.Context,
	opts *sysproxy.Options,
	sf string,
	state *sysproxy.GuardState,
	deps bootGuardDeps,
) error {
	var lastErr error
	for attempt := 0; attempt < deps.retryAttempts; attempt++ {
		if err := deps.disableProxy(opts); err == nil {
			lastErr = nil
			break
		} else {
			lastErr = err
		}
		if attempt+1 < deps.retryAttempts {
			timer := time.NewTimer(deps.retryDelay)
			select {
			case <-ctx.Done():
				timer.Stop()
				return lastErr
			case <-timer.C:
			}
		}
	}
	if lastErr != nil {
		return lastErr
	}

	if sf != "" {
		if state == nil {
			state = &sysproxy.GuardState{}
		}
		state.ProxyEnabled = false
		if err := sysproxy.WriteGuardState(sf, state); err != nil {
			return err
		}
	}
	return callUninstallGuard(deps)
}

func init() {
	rootCmd.AddCommand(claimCmd)
	rootCmd.AddCommand(setAutoRunCmd)
	rootCmd.AddCommand(ensureGuardCmd)
	rootCmd.AddCommand(bootGuardCmd)

	rootCmd.PersistentFlags().StringVar(&lockFile, "lock-file", "", "跨进程互斥锁文件路径")
	rootCmd.PersistentFlags().StringVar(&stateFile, "state-file", "", "系统代理守卫状态文件路径")
	rootCmd.PersistentFlags().DurationVar(&guardWait, "guard-wait", defaultGuardWait, "开机守卫等待 Party 接管的默认最长时间")
	rootCmd.PersistentFlags().StringVar(&autoRunDesktop, "autorun-desktop", "mihomo-party", "Linux 下检测的 autostart .desktop 名称")

	claimCmd.Flags().StringVar(&autoRunMode, "autorun", "auto", "可选：同时更新自启动状态（auto/true/false）")

	setAutoRunCmd.Flags().StringVar(&autoRunEnabled, "enabled", "", "是否启用 Party 自启动（true/false）")

	bootGuardCmd.Flags().StringVar(&autoRunMode, "autorun", "auto", "是否启用了 Party 自启动：auto（读取状态文件）/ true / false")
	bootGuardCmd.Flags().DurationVar(&waitParty, "wait-party", defaultGuardWait, "启用自启动时等待 Party 接管的最长时间")
}
