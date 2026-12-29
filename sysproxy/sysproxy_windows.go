//go:build windows

package sysproxy

import (
	"errors"
	"fmt"
	"runtime"
	"sync"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

const (
	INTERNET_OPTION_REFRESH                = 37
	INTERNET_OPTION_PROXY_SETTINGS_CHANGED = 39
	INTERNET_OPTION_PER_CONNECTION_OPTION  = 75

	INTERNET_PER_CONN_FLAGS          = 1
	INTERNET_PER_CONN_PROXY_SERVER   = 2
	INTERNET_PER_CONN_PROXY_BYPASS   = 3
	INTERNET_PER_CONN_AUTOCONFIG_URL = 4
	INTERNET_PER_CONN_FLAGS_UI       = 10

	PROXY_TYPE_DIRECT         = 1
	PROXY_TYPE_PROXY          = 2
	PROXY_TYPE_AUTO_PROXY_URL = 4

	internetSettingsRegistryPath = `Software\Microsoft\Windows\CurrentVersion\Internet Settings`
)

var (
	wininet                  = syscall.NewLazyDLL("wininet.dll")
	procInternetSetOptionW   = wininet.NewProc("InternetSetOptionW")
	procInternetQueryOptionW = wininet.NewProc("InternetQueryOptionW")
	kernel32Mem              = windows.NewLazySystemDLL("kernel32.dll")
	procGlobalFree           = kernel32Mem.NewProc("GlobalFree")
	procLstrlenW             = kernel32Mem.NewProc("lstrlenW")
	ntdllMem                 = windows.NewLazySystemDLL("ntdll.dll")
	procRtlMoveMemory        = ntdllMem.NewProc("RtlMoveMemory")
)

type (
	InternetPerConnOption struct {
		dwOption uint32
		dwValue  uintptr
	}

	InternetPerConnOptionList struct {
		dwSize        uint32
		pszConnection *uint16
		dwOptionCount uint32
		dwOptionError uint32
		pOptions      *InternetPerConnOption
	}
)

func refreshAndApplySettings(options []InternetPerConnOption, opt *Options) error {
	applyConn := func(name string) error {
		var pszConn *uint16
		if name != "" {
			ptr, err := syscall.UTF16PtrFromString(name)
			if err != nil {
				return err
			}
			pszConn = ptr
		}

		localOptions := make([]InternetPerConnOption, len(options))
		copy(localOptions, options)

		list := InternetPerConnOptionList{
			dwSize:        uint32(unsafe.Sizeof(InternetPerConnOptionList{})),
			pszConnection: pszConn,
			dwOptionCount: uint32(len(localOptions)),
			pOptions:      &localOptions[0],
		}

		ret, _, err := procInternetSetOptionW.Call(
			0,
			INTERNET_OPTION_PER_CONNECTION_OPTION,
			uintptr(unsafe.Pointer(&list)),
			unsafe.Sizeof(list))
		runtime.KeepAlive(pszConn)
		runtime.KeepAlive(localOptions)
		if ret == 0 {
			return fmt.Errorf("设置 %s 连接失败：%v", name, err)
		}
		return nil
	}

	// Explicit device or only-active-device: apply directly and fail on error.
	if opt != nil && opt.Device != "" {
		if err := applyConn(opt.Device); err != nil {
			return err
		}
		notifyWinInetChanged()
		return nil
	}
	if opt != nil && opt.OnlyActiveDevice {
		if err := applyConn(""); err != nil {
			return err
		}
		notifyWinInetChanged()
		return nil
	}

	// Default mode: apply LAN ("") FIRST so stale/broken dial-up or VPN entries
	// or a missing Connections key can never prevent LAN proxy updates.
	if err := applyConn(""); err != nil {
		return err
	}

	// Best-effort apply to any enumerated dial-up/VPN connections.
	if connectionNames, err := enumAllConnectionNames(); err == nil && len(connectionNames) > 0 {
		if resolveConcurrentApply(opt) {
			_ = applyConcurrent(connectionNames, applyConn)
		} else {
			for _, name := range connectionNames {
				_ = applyConn(name)
			}
		}
	}

	notifyWinInetChanged()
	return nil
}

func notifyWinInetChanged() {
	procInternetSetOptionW.Call(0, INTERNET_OPTION_PROXY_SETTINGS_CHANGED, 0, 0)
	procInternetSetOptionW.Call(0, INTERNET_OPTION_REFRESH, 0, 0)
}

func applyConcurrent(connectionNames []string, apply func(string) error) error {
	if len(connectionNames) == 0 {
		return nil
	}

	workerCount := min(len(connectionNames), 16)
	if workerCount <= 1 {
		for _, name := range connectionNames {
			if err := apply(name); err != nil {
				return err
			}
		}
		return nil
	}

	jobs := make(chan string, len(connectionNames))
	errCh := make(chan error, len(connectionNames))
	var wg sync.WaitGroup

	for range workerCount {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for name := range jobs {
				if err := apply(name); err != nil {
					errCh <- err
				}
			}
		}()
	}

	for _, name := range connectionNames {
		jobs <- name
	}
	close(jobs)

	wg.Wait()
	close(errCh)

	for err := range errCh {
		if err != nil {
			return err
		}
	}

	return nil
}

func DisableProxy(opt *Options) error {
	if useRegistrySettings(opt) {
		return disableProxyRegistry(opt)
	}

	return refreshAndApplySettings([]InternetPerConnOption{{
		dwOption: INTERNET_PER_CONN_FLAGS,
		dwValue:  PROXY_TYPE_DIRECT,
	}}, opt)
}

func SetProxy(opt *Options) error {
	if useRegistrySettings(opt) {
		return setProxyRegistry(opt)
	}

	proxy := ""
	bypass := ""
	bypassSet := false
	if opt != nil {
		proxy = opt.Proxy
		bypass = opt.Bypass
		bypassSet = opt.BypassSet
	}
	if proxy == "" || (!bypassSet && bypass == "") {
		config, err := QueryProxySettings(opt)
		if err != nil {
			return err
		}

		if proxy == "" {
			proxy = config.Proxy.Servers["http_server"]
		}
		if !bypassSet && bypass == "" {
			bypass = config.Proxy.Bypass
		}
	}
	if proxy == "" {
		return fmt.Errorf("代理服务器地址不能为空")
	}
	proxyPtr, err := syscall.UTF16PtrFromString(proxy)
	if err != nil {
		return err
	}
	bypassPtr, err := syscall.UTF16PtrFromString(bypass)
	if err != nil {
		return err
	}

	err = refreshAndApplySettings([]InternetPerConnOption{
		{dwOption: INTERNET_PER_CONN_FLAGS, dwValue: PROXY_TYPE_PROXY | PROXY_TYPE_DIRECT},
		{dwOption: INTERNET_PER_CONN_PROXY_SERVER, dwValue: uintptr(unsafe.Pointer(proxyPtr))},
		{dwOption: INTERNET_PER_CONN_PROXY_BYPASS, dwValue: uintptr(unsafe.Pointer(bypassPtr))},
	}, opt)
	runtime.KeepAlive(proxyPtr)
	runtime.KeepAlive(bypassPtr)
	return err
}

func SetPac(opt *Options) error {
	if useRegistrySettings(opt) {
		return setPacRegistry(opt)
	}

	pacUrl := ""
	if opt != nil {
		pacUrl = opt.PACURL
	}
	if pacUrl == "" {
		config, err := QueryProxySettings(opt)
		if err != nil {
			return err
		}
		pacUrl = config.PAC.URL
	}
	if pacUrl == "" {
		return fmt.Errorf("PAC 地址不能为空")
	}
	pacPtr, err := syscall.UTF16PtrFromString(pacUrl)
	if err != nil {
		return err
	}

	err = refreshAndApplySettings([]InternetPerConnOption{
		{dwOption: INTERNET_PER_CONN_FLAGS, dwValue: PROXY_TYPE_AUTO_PROXY_URL | PROXY_TYPE_DIRECT},
		{dwOption: INTERNET_PER_CONN_AUTOCONFIG_URL, dwValue: uintptr(unsafe.Pointer(pacPtr))},
	}, opt)
	runtime.KeepAlive(pacPtr)
	return err
}

func QueryProxySettings(opt *Options) (*ProxyConfig, error) {
	if useRegistrySettings(opt) {
		if err := validateRegistryTarget(opt); err != nil {
			return nil, err
		}
		return queryProxySettingsRegistry(opt)
	}

	_, _, _ = procInternetSetOptionW.Call(0, INTERNET_OPTION_REFRESH, 0, 0)

	var pszConn *uint16
	if opt != nil && opt.Device != "" {
		ptr, err := syscall.UTF16PtrFromString(opt.Device)
		if err != nil {
			return nil, err
		}
		pszConn = ptr
	}

	options := [4]InternetPerConnOption{
		{dwOption: INTERNET_PER_CONN_FLAGS_UI},
		{dwOption: INTERNET_PER_CONN_PROXY_SERVER},
		{dwOption: INTERNET_PER_CONN_PROXY_BYPASS},
		{dwOption: INTERNET_PER_CONN_AUTOCONFIG_URL},
	}

	list := InternetPerConnOptionList{
		dwSize:        uint32(unsafe.Sizeof(InternetPerConnOptionList{})),
		pszConnection: pszConn,
		dwOptionCount: 4,
		pOptions:      &options[0],
	}

	if ret, _, _ := procInternetQueryOptionW.Call(
		0,
		INTERNET_OPTION_PER_CONNECTION_OPTION,
		uintptr(unsafe.Pointer(&list)),
		uintptr(unsafe.Pointer(&list.dwSize))); ret == 0 {
		// Fallback to INTERNET_PER_CONN_FLAGS for older Windows versions.
		options[0].dwOption = INTERNET_PER_CONN_FLAGS
		list.dwSize = uint32(unsafe.Sizeof(InternetPerConnOptionList{}))
		if ret, _, err := procInternetQueryOptionW.Call(
			0,
			INTERNET_OPTION_PER_CONNECTION_OPTION,
			uintptr(unsafe.Pointer(&list)),
			uintptr(unsafe.Pointer(&list.dwSize))); ret == 0 {
			runtime.KeepAlive(pszConn)
			return nil, fmt.Errorf("查询失败：%v", err)
		}
	}
	runtime.KeepAlive(pszConn)

	defer func() {
		globalFree(options[1].dwValue)
		globalFree(options[2].dwValue)
		globalFree(options[3].dwValue)
	}()

	flags := uint32(options[0].dwValue)
	config := &ProxyConfig{}

	config.Proxy.Enable = (flags & PROXY_TYPE_PROXY) != 0
	config.Proxy.Servers = map[string]string{
		"http_server": getString(options[1].dwValue),
	}
	config.Proxy.Bypass = getString(options[2].dwValue)
	config.PAC.Enable = (flags & PROXY_TYPE_AUTO_PROXY_URL) != 0
	config.PAC.URL = getString(options[3].dwValue)

	return config, nil
}

func useRegistrySettings(opt *Options) bool {
	return opt != nil && (opt.UseRegistry || opt.UserSID != "")
}

func validateRegistryTarget(opt *Options) error {
	if opt != nil && opt.Device != "" {
		return fmt.Errorf("注册表模式不支持指定网络设备")
	}
	return nil
}

func disableProxyRegistry(opt *Options) error {
	if err := validateRegistryTarget(opt); err != nil {
		return err
	}

	key, err := openOptionsUserKey(internetSettingsRegistryPath, registry.SET_VALUE, opt)
	if err != nil {
		return err
	}
	defer key.Close()

	if err := key.SetDWordValue("ProxyEnable", 0); err != nil {
		return err
	}
	if err := key.SetDWordValue("AutoDetect", 0); err != nil {
		return err
	}
	if err := deleteRegistryValue(key, "AutoConfigURL"); err != nil {
		return err
	}
	if opt == nil || opt.UserSID == "" {
		notifyWinInetChanged()
	}
	return nil
}

func setProxyRegistry(opt *Options) error {
	if err := validateRegistryTarget(opt); err != nil {
		return err
	}

	proxy := ""
	bypass := ""
	bypassSet := false
	if opt != nil {
		proxy = opt.Proxy
		bypass = opt.Bypass
		bypassSet = opt.BypassSet
	}
	if proxy == "" || (!bypassSet && bypass == "") {
		config, err := queryProxySettingsRegistry(opt)
		if err != nil {
			return err
		}

		if proxy == "" {
			proxy = config.Proxy.Servers["http_server"]
		}
		if !bypassSet && bypass == "" {
			bypass = config.Proxy.Bypass
		}
	}
	if proxy == "" {
		return fmt.Errorf("代理服务器地址不能为空")
	}

	key, err := openOptionsUserKey(internetSettingsRegistryPath, registry.SET_VALUE, opt)
	if err != nil {
		return err
	}
	defer key.Close()

	if err := key.SetDWordValue("ProxyEnable", 1); err != nil {
		return err
	}
	if err := key.SetStringValue("ProxyServer", proxy); err != nil {
		return err
	}
	if err := key.SetStringValue("ProxyOverride", bypass); err != nil {
		return err
	}
	if err := key.SetDWordValue("AutoDetect", 0); err != nil {
		return err
	}
	if err := deleteRegistryValue(key, "AutoConfigURL"); err != nil {
		return err
	}
	if opt == nil || opt.UserSID == "" {
		notifyWinInetChanged()
	}
	return nil
}

func setPacRegistry(opt *Options) error {
	if err := validateRegistryTarget(opt); err != nil {
		return err
	}

	pacUrl := ""
	if opt != nil {
		pacUrl = opt.PACURL
	}
	if pacUrl == "" {
		config, err := queryProxySettingsRegistry(opt)
		if err != nil {
			return err
		}
		pacUrl = config.PAC.URL
	}
	if pacUrl == "" {
		return fmt.Errorf("PAC 地址不能为空")
	}

	key, err := openOptionsUserKey(internetSettingsRegistryPath, registry.SET_VALUE, opt)
	if err != nil {
		return err
	}
	defer key.Close()

	if err := key.SetDWordValue("ProxyEnable", 0); err != nil {
		return err
	}
	if err := key.SetDWordValue("AutoDetect", 0); err != nil {
		return err
	}
	if err := key.SetStringValue("AutoConfigURL", pacUrl); err != nil {
		return err
	}
	if opt == nil || opt.UserSID == "" {
		notifyWinInetChanged()
	}
	return nil
}

func queryProxySettingsRegistry(opt *Options) (*ProxyConfig, error) {
	key, err := openOptionsUserKey(internetSettingsRegistryPath, registry.READ, opt)
	if err != nil {
		return nil, err
	}
	defer key.Close()

	proxyEnable, err := readRegistryDWORD(key, "ProxyEnable")
	if err != nil {
		return nil, err
	}
	proxyServer, err := readRegistryString(key, "ProxyServer")
	if err != nil {
		return nil, err
	}
	proxyOverride, err := readRegistryString(key, "ProxyOverride")
	if err != nil {
		return nil, err
	}
	autoConfigURL, err := readRegistryString(key, "AutoConfigURL")
	if err != nil {
		return nil, err
	}

	config := &ProxyConfig{}
	config.Proxy.Enable = proxyEnable != 0
	config.Proxy.Servers = map[string]string{
		"http_server": proxyServer,
	}
	config.Proxy.Bypass = proxyOverride
	config.PAC.Enable = autoConfigURL != ""
	config.PAC.URL = autoConfigURL

	return config, nil
}

func readRegistryDWORD(key registry.Key, name string) (uint64, error) {
	value, _, err := key.GetIntegerValue(name)
	if errors.Is(err, registry.ErrNotExist) {
		return 0, nil
	}
	return value, err
}

func readRegistryString(key registry.Key, name string) (string, error) {
	value, _, err := key.GetStringValue(name)
	if errors.Is(err, registry.ErrNotExist) {
		return "", nil
	}
	return value, err
}

func deleteRegistryValue(key registry.Key, name string) error {
	err := key.DeleteValue(name)
	if errors.Is(err, registry.ErrNotExist) {
		return nil
	}
	return err
}

func getString(val uintptr) string {
	if val == 0 {
		return ""
	}
	n, _, _ := procLstrlenW.Call(val)
	if n == 0 {
		return ""
	}
	const maxUTF16Len = 1 << 20
	if n > maxUTF16Len {
		n = maxUTF16Len
	}
	buf := make([]uint16, n)
	_, _, _ = procRtlMoveMemory.Call(uintptr(unsafe.Pointer(&buf[0])), val, n*2)
	runtime.KeepAlive(buf)
	return windows.UTF16ToString(buf)
}

func globalFree(val uintptr) {
	if val == 0 {
		return
	}
	_, _, _ = procGlobalFree.Call(val)
}

func enumAllConnectionNames() ([]string, error) {
	key, err := openCurrentUserKey(`Software\Microsoft\Windows\CurrentVersion\Internet Settings\Connections`, registry.READ)
	if err != nil {
		if errors.Is(err, registry.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	defer key.Close()

	names, err := key.ReadValueNames(0)
	if err != nil {
		return nil, err
	}

	reserved := map[string]struct{}{
		"DefaultConnectionSettings": {},
		"SavedLegacySettings":       {},
	}

	filtered := make([]string, 0, len(names))
	for _, name := range names {
		if name == "" {
			continue
		}
		if _, ok := reserved[name]; ok {
			continue
		}
		filtered = append(filtered, name)
	}

	return filtered, nil
}
