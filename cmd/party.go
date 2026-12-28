package cmd

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"strings"
	"time"

	"github.com/UruhaLushia/sysproxy-go/sysproxy"

	"github.com/spf13/cobra"
)

var (
	ownerMutexName string
	opMutexName    string
	autoRunMode    string
	autoRunTask    string
	waitParty      time.Duration
	parentPID      int
	holdWatch      bool
	desiredEnable  string
)

const (
	defaultOpMutexTimeout = 10 * time.Second
	bootGuardPollInterval = 200 * time.Millisecond
)

func acquireOpMutex() (*sysproxy.NamedMutex, error) {
	if opMutexName == "" {
		return nil, nil
	}
	m, acquired, err := sysproxy.AcquireNamedMutex(opMutexName, defaultOpMutexTimeout)
	if err != nil {
		return nil, err
	}
	if !acquired {
		return nil, fmt.Errorf("获取操作互斥锁 %q 超时", opMutexName)
	}
	return m, nil
}

func resolveAutoRunEnabled(mode string, taskName string) (bool, error) {
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case "", "auto":
		return sysproxy.HasScheduledTask(taskName), nil
	case "true", "1", "on", "yes":
		return true, nil
	case "false", "0", "off", "no":
		return false, nil
	default:
		return false, fmt.Errorf("无效的 --autorun 取值 %q（支持 auto/true/false）", mode)
	}
}

func resolveDesiredEnable(val string) (*bool, error) {
	switch strings.ToLower(strings.TrimSpace(val)) {
	case "", "none":
		return nil, nil
	case "true", "1", "on", "yes":
		b := true
		return &b, nil
	case "false", "0", "off", "no":
		b := false
		return &b, nil
	default:
		return nil, fmt.Errorf("无效的 --desired-enable 取值 %q（支持 none/true/false）", val)
	}
}

var holdCmd = &cobra.Command{
	Use:   "hold",
	Short: "持有系统代理所有权互斥锁（可选同时监听系统代理变更与父进程存活）",
	RunE: func(cmd *cobra.Command, args []string) error {
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
		defer stop()

		owner, acquired, err := sysproxy.AcquireNamedMutex(ownerMutexName, 0)
		if err != nil {
			return err
		}
		if !acquired {
			return fmt.Errorf("所有权互斥锁 %q 已被其他进程持有", ownerMutexName)
		}
		defer owner.Release()

		fmt.Println("ready")

		runCtx, cancelRun := context.WithCancel(ctx)
		defer cancelRun()

		if parentPID > 0 {
			go func() {
				_ = sysproxy.WaitProcessExit(runCtx, parentPID)
				cancelRun()
			}()
		}

		if !holdWatch {
			<-runCtx.Done()
			return nil
		}

		if !cmd.Flags().Changed("op-mutex") && opMutexName == "" {
			opMutexName = sysproxy.DefaultOpMutexName
		}

		opts, err := commandOptions()
		if err != nil {
			return err
		}
		for {
			if err := sysproxy.WaitProxySettingsChange(runCtx, opts); err != nil {
				if errors.Is(err, context.Canceled) {
					return nil
				}
				return err
			}
			fmt.Println("update")
		}
	},
}

var bootGuardCmd = &cobra.Command{
	Use:   "boot-guard",
	Short: "开机系统代理状态协调：未自启时关闭系统代理；启用自启时等待 Party 接管或按配置状态同步",
	RunE: func(cmd *cobra.Command, args []string) error {
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
		defer stop()

		opts, err := commandOptions()
		if err != nil {
			return err
		}
		opts.Proxy = server
		opts.Bypass = bypass
		opts.PACURL = pacUrl

		autoRun, err := resolveAutoRunEnabled(autoRunMode, autoRunTask)
		if err != nil {
			return err
		}
		desired, err := resolveDesiredEnable(desiredEnable)
		if err != nil {
			return err
		}

		// Case 1: Party auto-start is disabled -> disable system proxy unless Party
		// was already started manually by the user and holds the owner mutex.
		if !autoRun {
			return disableIfNoOwner(opts)
		}

		// Case 2: Party auto-start is enabled.
		// Wait briefly for Party to acquire the owner mutex so we never race with
		// a delayed Task Scheduler logon trigger.
		if waitParty > 0 {
			deadline := time.NewTimer(waitParty)
			ticker := time.NewTicker(bootGuardPollInterval)
			defer deadline.Stop()
			defer ticker.Stop()

			for {
				held, err := sysproxy.IsNamedMutexHeld(ownerMutexName)
				if err == nil && held {
					return nil
				}
				select {
				case <-ctx.Done():
					return nil
				case <-deadline.C:
					goto afterWait
				case <-ticker.C:
				}
			}
		}

	afterWait:
		held, err := sysproxy.IsNamedMutexHeld(ownerMutexName)
		if err == nil && held {
			return nil
		}

		// If caller explicitly provided Party's last button state (--desired-enable),
		// apply that state under op-mutex; otherwise fail-safe by disabling proxy.
		if desired != nil && *desired {
			opLock, err := acquireOpMutex()
			if err != nil {
				return err
			}
			defer opLock.Release()
			if held, err := sysproxy.IsNamedMutexHeld(ownerMutexName); err == nil && held {
				return nil
			}
			if opts.PACURL != "" {
				return sysproxy.SetPac(opts)
			}
			if opts.Proxy != "" {
				return setProxy(ctx, opts)
			}
		}

		return disableIfNoOwner(opts)
	},
}

func disableIfNoOwner(opts *sysproxy.Options) error {
	opLock, err := acquireOpMutex()
	if err != nil {
		return err
	}
	defer opLock.Release()

	held, err := sysproxy.IsNamedMutexHeld(ownerMutexName)
	if err == nil && held {
		return nil
	}
	return sysproxy.DisableProxy(opts)
}

func init() {
	rootCmd.AddCommand(holdCmd)
	rootCmd.AddCommand(bootGuardCmd)

	rootCmd.PersistentFlags().StringVar(&opMutexName, "op-mutex", "", "Windows 操作互斥体名称（用于串行化代理读写）")

	holdCmd.Flags().StringVar(&ownerMutexName, "owner-mutex", sysproxy.DefaultOwnerMutexName, "Windows 所有权互斥体名称")
	holdCmd.Flags().IntVar(&parentPID, "parent-pid", 0, "监听父进程 PID，父进程退出时自动释放互斥锁并退出")
	holdCmd.Flags().BoolVar(&holdWatch, "watch", false, "持锁期间同时监听系统代理变更并输出 update")

	bootGuardCmd.Flags().StringVar(&ownerMutexName, "owner-mutex", sysproxy.DefaultOwnerMutexName, "Windows 所有权互斥体名称")
	bootGuardCmd.Flags().StringVar(&autoRunMode, "autorun", "auto", "是否启用了 Party 自启动：auto（检测计划任务）/ true / false")
	bootGuardCmd.Flags().StringVar(&autoRunTask, "autorun-task", "mihomo-party", "auto 模式下检测的 Windows 计划任务名称")
	bootGuardCmd.Flags().DurationVar(&waitParty, "wait-party", 15*time.Second, "启用自启动时等待 Party 接管的最长时间")
	bootGuardCmd.Flags().StringVar(&desiredEnable, "desired-enable", "none", "可选：Party 之前的系统代理按钮状态（none / true / false）")
	bootGuardCmd.Flags().StringVarP(&server, "server", "s", "", "代理服务器地址（配合 --desired-enable=true）")
	bootGuardCmd.Flags().StringVarP(&bypass, "bypass", "b", "", "绕过地址（配合 --desired-enable=true）")
	bootGuardCmd.Flags().StringVarP(&pacUrl, "url", "u", "", "PAC 地址（配合 --desired-enable=true）")
	bootGuardCmd.Flags().BoolVar(&waitServer, "wait-server", false, "设置系统代理前一直等待代理服务器可用")
}
